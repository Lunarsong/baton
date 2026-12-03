# Slice 3 results

The record of slice 3's stages, in order. The [plan](slice-3-plan.md) is the spec.

## Plan re-anchor

2026-11-02, on `plan-slice-3` in its own worktree, from `phase-2-build` at 33b23a4, documents only. Slice 2d was read at 297b555 on `slice-2d` (its full check), through `git show` and `git grep`, never in its worktree. Nothing was built, tested or captured.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The plan predates slice 4, BAT-36 to BAT-38 and 2d | `git log` on the plan: written 2026-10-12, last edited at a77262b (2026-10-16, R113's names in the footer only). Its inputs name the code at 80688f1 | Yes |
| Slice 4 and the hotfixes are on `phase-2-build` | 33b23a4 holds slice 4 (08100 to 08105, `lastReleased` 8105 in `internal/store/migrations/05_released_test.go:61`), BAT-36's refused rows, BAT-37's `session.get` scopes (R178) and BAT-38's `connection.update_batch` (R181, R182) | Yes |
| 2d is built and in its full check | `slice-2d` at 297b555 contains 33b23a4 and is 161 commits ahead; R183 rules its first check-all | Yes |
| The order puts slice 3 after 2d | R143: the hosting step, 2c, slice 4, 2d, **slice 3**, the find step, the proposals step, the GitHub step, slice 5 | Yes |
| Nothing of slice 3 is built | No `internal/claim`, `notice`, `view`, `ratelimit` or `restart`; none of the claim codes in `internal/problem/codes.go`; no SSE route (`text/event-stream` appears nowhere) | Yes |
| What 2d reserved for slice 3 exists as stated | `ClaimsReserve` 2,350 and `reserveClaims` (`internal/ticket/snapshot.go:17`, `:104`); `SnapshotClaim` with two null members (`internal/api/resume.go:69`); the digest's reserve of about 2,300 is a measurement, not a constant | Yes, with the digest's reserve unenforced (RA3-G4) |
| The rulings since 2026-10-12 | R85, R87, R93, R102, R106, R109d, R109g (the map's 26 conflicts), R113, R114, R143, R147, R169, R170, R173 to R176, R178 to R183 | Read by section |
| Design pages for slice 3 in the blend | No page in `docs/design/blend/` on either branch draws a claim, a holder, a lease, the Agents strip, notifications, saved views, the security page, takeover, break or *Review*. The board's *Lanes* select is drawn with none, assignee and label only | Not drawn: a design round is needed |

**Plan:** a dated re-anchor section at the plan's top, the sections edited in place in present-state words (R114), rulings 15 to 23 added, and this record. **Verification standard:** every code name the amended plan cites read at its file and line on `slice-2d` at 297b555 or on 33b23a4; tables checked by column count; `git diff --check`; the added text scanned for local paths, user names, emails, hostnames and other projects' names.

### What changed in the plan

| Where | What landed | The plan now says |
|---|---|---|
| Top | 2d built; R143's order | A re-anchor section: what exists, what changed shape, what slice 3 adds or changes, the design round, the stages |
| Status, inputs | 2d in its full check | Built on 2d's confirmed commit; inputs name 33b23a4 and 297b555; figures carried from 2d's measurements or marked inferred |
| Section 1 | R87 (F5, F6); R106; R143 puts the find, proposals and GitHub steps after slice 3 | Rows for `claimed_unmoved`, `items_untouched`, orphaned items, item notices, `snapshot.get?since_seq` and `item.cues`; the held-ticket rule notice, `scope.request`'s `claim` and the restart notice move to their steps |
| Section 2 | 2d's `handoff.write`, `ready_for=me`, `behind=me`, `digest.get`; 2c's `event.list`; R85c; R106 | `release` and `park` added to 2d's body; `event.list` carries the multi-workspace read and slice 3 adds one stream operation (ruling 15); the full list of new codes; the behind notice with its `fix_call` |
| Section 3 | 2d's `session_seq`; R84b; the release guard | Migrations 11000 to 11004; 2d's 08200 and 08201 pinned at the contract once released; `notice_seq` on `session_seq` (ruling 16); the activity columns under ruling 17 |
| Section 4 | 2d's ledger and guards; R109g #5 and #21 | The ledger's four names; `lease_pending` goes; audience through `core.UseAudience`; assignees and holder together; `end_lock_order` exists |
| Section 5 | 2d's measurements; CM2D-G4; R181, R182; R178 | Every budget with its measured figure or marked inferred; the floor's margin; the card at 760; the connection row with seven permissions; `session.start` at 1 KB |
| Section 6 | The blend; R102 map; R175, R183 FC4 and FC5; R170 | A lead paragraph on the design round; `Popover` exists; *Lanes* gains holder and team; the bell shares the one count; Server admin's security section; the first screen under FC4 |
| Section 7 | R84c, R103; 2d's upgrade test; R85d; R106 | Specs 100 to 109; `TestUpgradeFrom2dWorld`; earlier demos and specs claim first; `TestOneBehindNoticePerResponse` |
| Section 10 | 2d's stages; R113; R173 | The stages 2d used; the interfaces in R113's names with `core.Actor`, `identity.SessionRef` and `core.UseAudience` |
| Sections 11, 12 | — | Risks for the floor's margin and the card; rulings 15 to 23; ruling 7 restated by R109g #5; R79's design note in present-state form (R114b) |
| Footer | 110 to 113 taken | Slice 3's 100 to 109 are exactly ten numbers |

### Names the code already has, or no longer needs

| The plan said | The code has | Where |
|---|---|---|
| `notification.list`'s marker scope `notify` | `read_marker.set` already takes `notify` | `internal/api/needs.go:273` |
| The kit gains `Popover.tsx` | Built | `web/src/ui/Popover.tsx` |
| The CLI's lost-claim codes | Exit 7 already names `claim_lost`, `claim_expired`, `idle`, `not_holder`, ahead of the server | `internal/cli/exit.go:29`, `:47` |
| `GET /v1/events?after=PA:1131,PB:77` on `event.read` | 2c's `event.list`, long-poll only, one of a credential's 4 | `internal/api/register.go:685` |
| `event.read`'s stream | `event.read` is a per-workspace long-poll; no stream exists | `internal/api/register.go:357` |
| `pending_guards` to empty | Four pending names: `requires_claim`, `review_by_other`, `wip`, `lease`; guard `lease_pending` | `internal/workflow/evaluate.go:193` to `:199`; `internal/ticket/summary.go:299` |
| `core.UseHolder` for the audience | `core.UseAudience(name, fn)`; `ticket`'s `assigneesOf` registered under "ticket" | `internal/core/events.go:200`; `internal/ticket/module.go:33` |
| `api.SessionRef` | `identity.SessionRef` (R173) | `internal/identity/digest.go:25` |
| `ticket.Ref` | Built | `internal/ticket/entries.go:29` |
| Staleness and the 24-hour row | 2d's behind registry, `AddBehindReason`, `BehindCheckAfter` 24 h, the Check source `behind` | `internal/ticket/behind.go:28`, `:58`; `internal/api/needs.go:137` |
| `ready_for=me` in A7's three groups | Two groups: work in hand, then ready; any open wait excludes a ticket (R180) | `internal/ticket/ready.go:35` to `:48` |
| `session_seq` gains `notice_seq` | `session_seq` is keyed by session and workspace, a touch table | `internal/store/migrations/08200_session_seq.sql` on `slice-2d` |
| Cards of 360 bytes | `CardBudget` 760; rows 360; ready rows 434 | `internal/ticket/fit.go:22` to `:24` |
| — | `ConnectionRowMax` 405, measured with six permissions | `internal/api/connection.go:74` |
| `end_lock_order` as a new guard | Exists for sessions' ends | `internal/identity/rows.go:21` |
| The `holder` item owner | An owner is a handle or `role:<label>`; reserved handles are `me` and `system` | `internal/api/item.go:58`; `internal/identity/account.go:30` |
| The board's lanes | none, assignee and label, stored per browser | `web/src/pages/Board.tsx:51`, `:144` |
| `security_event` buckets | Per minute, credential or handle, address, code and rule | `internal/secevent/stream.go:50`, `:166` |
| The permissions | read, write, decide, propose, provision, attach; grants read, write, decide, attach | `internal/api/connection.go:25`; `internal/api/grant.go:184` |
| Needs me's sections | decide, ratify, approve, answer, unblock, check, fyi; no review | `internal/api/needs.go:14` to `:20` |
| `tools/load` | Absent; `tools/soak` exists | `tools/` |

### Commits

| Commit | What |
|---|---|
| f21c5c7 | This record |
| 9110fb3 | The plan's re-anchor section, sections 1 to 3 |
| The next commit | Sections 4 to 7 and 10 to 12, the footer, and this record's checks |

### Checks

| Check | Result |
|---|---|
| Each file and line cited above, read with `git grep -n` or `git show` on `slice-2d` at 297b555 or on 33b23a4 | As cited; `ready.go`'s range corrected to `:48` on a second reading |
| Appendix B's statuses for the claim codes | Read at `docs/phase-1/api-reference.md:324` to `:329`, `:375`; the plan cites them |
| `git diff --check` on the plan and this record | Clean |
| The markdown tables, by column count outside code spans | No uneven row in either file |
| A scan of the plan and this record for local paths, user names, emails, hostnames, other projects' names and R113's retired words | Nothing found but this record's own mention of the old names C1 was measured under |
| Commits on `slice-2d` after 297b555 | None when this record was written |
| Go builds, tests, Vitest, Playwright and captures | Not run: documents only |

### Plan gaps

- **RA3-G1, the floor has almost no margin.** At `SnapshotMin` beside the 2,350-byte reserve, the parts no cut reaches measured 11,843 to 11,985 bytes against 11,986 (2d's results, B1 part 2). C1's 2,334-byte row was measured in Latin under the old names (`principal`, `machine`). The contract measures the claims block in all four texts with R113's names, and the block's free text (progress notes, the work pointer, the end reason) takes CB1-G1's cut to its Latin size at the floor. Settled within section 5; an overrun is the coordinator's.
- **RA3-G2, the card.** At 760 a card at the write limits keeps 61 title characters with `behind` and `fields_missing` (CM2D-G4). The holder, the lease and slice 3's flags take more. Ruling 22.
- **RA3-G3, the connection row.** R85c lists `claim` beside `write`, so a connection may hold seven permissions, and `ConnectionRowMax` (405, six permissions) is re-measured by R181's method. Settled within section 5.
- **RA3-G4, the digest's reserve.** About 2,300 bytes is what 2d left, not a constant (`TestDigestFitAtLimits`: a floor of 2,527 of 6,144). Where the claim parts sit in R170's order is ruling 18.
- **RA3-G5, order inversions.** R143 puts the find, proposals and GitHub steps after slice 3. R85b's notice for a held ticket a rule matched, and the `pr_*_unmoved` rows, are the GitHub step's; `scope.request`'s `claim` and the `restart_session` notice are the proposals step's; `fixed_by_done` is the find step's. Each lands on slice 3's notices and claims at its own re-anchor. Their R84b migration ranges sit below 11000, so each numbers above slice 3's (R143).
- **RA3-G6, map #21 needs holders.** R109g accepted that `working_unmoved` counts only the assignee's or the holder's writes; 2d counts any agent's (`internal/ticket/behind.go`). Holders arrive in slice 3, so slice 3 narrows it, with `TestBehindReasons` extended. Settled within section 4.
- **RA3-G7, `end_lock_order` exists.** The plan named a new guard under an existing name. The claim enders get their own guard, `claim_end_lock_order`, with its test; the session guard stays as it is. Settled within section 4.
- **RA3-G8, R114b.** R79 asked for ruling 3's departure to be recorded in design.md's "Changes since approval", which R114b removed. The contract edits design 4.2 in place to say what holds. Settled within section 12.
- **RA3-G9, design pages.** No slice 3 surface is drawn. The design round's pages are listed in the plan's re-anchor section; the build starts after the owner has seen them.

## Design round

The round draws slice 3's surfaces in the blend, as new pages in `docs/design/blend/`, before B2 starts (R184). `docs/design/blend/3.md` says what each page shows and why.

### Premise note

Verified on `plan-slice-3` at d8cdfd3 before drawing:
- **The surfaces are named.** The plan's re-anchor section, *Design round before the build*, and section 6 list the board (holder and team lanes, the card's holder, lease ring and badges, the Agents strip, the *View* select and filter bar), the ticket (holder and lease line, *Claim*, *Release*, *Take over*, *Break claim*, progress notes, the composer's *Release* and *Park*), the bell, Needs me's *Review* and *Check* rows, Server admin's security section and the account's sign-in activity, the editor's *Limits and timings* tab, the digest's claim parts and a plain-words page. R184 accepts ruling 18 (the digest's one claims part, second in R170's order, the WIP line in the header) and says the round goes ahead now.
- **No blend page draws them.** `git grep -w -i -E 'lease|holder|take over|break claim|saved views?|sign-in activity|limits and timings|agents strip'` over `docs/design/blend/*.html` finds no file on `plan-slice-3`, on `slice-2d` or on `design-bulk-perms`.
- **The kit, with one difference from the brief.** The blend's pages on this branch are the look: `blend.css`, `palettes/c.css` (Slate) and `b.css` (Graphite), `switcher.js`, the 2c pages and slice 4's (`slice-4.css`). 2d's pages (`ticket-2d.html`, `workflow-editor.html`, `workflow-editor-phone.html`, `digest.html`, with 255 lines of `blend.css`) are on `slice-2d` at 297b555, and `team-permissions.html` (with 214 lines of `blend.css`) is on `design-bulk-perms` at 523bd51; neither branch is an ancestor of d8cdfd3 (`git merge-base --is-ancestor`). They are read there, read only. Slice 3's ticket, editor and digest pages extend 2d's components, so slice 3's styles are in their own `slice-3.css`, as slice 4's are, loaded after `blend.css` by slice 3's pages only, with a marked block holding the 2d rules those pages reuse; `blend.css` is unchanged, so 2d's and the permissions branch's additions to it merge without a conflict here.

The verification standard: every page and state captured in Slate light and Graphite dark at 1280 and 390 with Playwright, no console or page errors, `scrollWidth` 390 at 390, and every shot read.

### Pages

`docs/design/blend/3.md` says what each page shows, why, and where the plan says it. Drawn so far, each in the blend's markup with the Mock-up switcher, responsive from 1280 to 390 pixels:

| Page | Views | What it draws |
|---|---|---|
| `board-3.html` | 7 | Lanes by holder with the Agents strip above, lanes by team, the lease as a ring, saved views with the View select open and Save view, a long view name with the list open, the View select off under All workspaces, and on a phone the filters and the Agents list |
| `ticket-3.html` | 7 | Held by an agent (holder and lease line, Not moved under it, progress notes), nobody holds it with Claim, you hold it with Release, the confirmations (Claim, Release, Take over, Break claim with its optional wait, a move on a held ticket), a forced takeover and its re-ask, the hand-off composer with Release and with Park |
| `bell-3.html` | 4 | The bell beside the count (A) and carrying it (B), with C5's immediate set for the viewer and failed sign-ins; an escalation arriving while the list is open; the empty list |
| `needs-3.html` | 3 | Review with its rows, Check's new claim rows worded as BAT-36's, the behind row's two new reasons, nothing to review |
| `security.html` | 3 | Server admin's security section, the account's sign-in activity with its notice, the notice on the next sign-in |
| `workflow-limits.html` | 2 | The Limits and timings tab, a value `config.validate` refuses |
| `digest-3.html` | 2 | The digest with its claims line and claims part, and cut to fit |
| `claims.html` | 1 | Claims, leases, parking, takeover and breaking a claim, in plain words |
| `team-3.html` | 4 | Team's grid with `claim` beside `write`, claim through write and a claim granted on its own, taking write away, its review, room for an eighth column |

### Captures

72 shots: every view of the three pages in Slate light and Graphite dark at 1280 × 800 (scale 1) and 390 × 844 (scale 2), with Playwright on Chromium; every run had 0 console errors, 0 page errors, 0 failed requests and a `scrollWidth` of 390 at 390. Every shot was read on contact sheets, and the fixes it found were made before the last capture: the option tag's class clashed with the kit's `.opt`; the ticket's head needed `ticket.html`'s layout; the Break claim button's white text failed in dark; a handle broke at its hyphen in a dialog title; the views listbox covered the Save view dialog; the phone strips of views B and team lanes lacked the state tabs. One is left: on `bell-3.html`'s third view at 390, the toast's foot is cut by the frame's edge, under the kit's phone rules for a toast; it is not traced.

Pages 4 to 8 add 44 shots (11 views), 116 in all, with the same runs: 0 console errors, 0 page errors, 0 failed requests and a `scrollWidth` of 390 at 390 in each. Every shot was read on contact sheets, and the fixes reading found were made before the last capture: Check's foot pointed at another view; the security rows' addresses filled their cells; two notices used a tone class the kit does not have; a stop row named the 2-hour idle limit where C5 names the 8-hour stop; the refused-value view's tabs hid the chosen tab at 390, so it gains 2d's phone select.

The last part recaptured `bell-3.html` (16 shots) and `board-3.html` (36, one view added) and added `team-3.html` (16): 136 shots in all, each run with 0 console errors, 0 page errors, 0 failed requests and a `scrollWidth` of 390 at 390, every shot read. Both capture findings are fixed. The bell's toast sits in its frame, placed from the frame's foot, and the whole toast shows at 390. The *View* select is a listbox button: a long name ends in an ellipsis, with its text and title whole, the open list wraps it, and on a phone *View* shares the row under the search with *Lanes*. Reading found three more, fixed before the last capture: the bell's six rows scrolled at 390 under the list's desktop height; the disabled *View* kept its desktop width on a phone; and claim's head note squeezed its label on a phone.

### Decided (BAT-D42, BAT-D43, R187)

1. The Agents strip with lanes by holder sits above the lanes (BAT-D42: A). `board-3.html` draws only that.
2. The lease is a ring beside the minutes (BAT-D43: A). `board-3.html` draws only that.

### Open for the owner

1. The bell and the one count (BAT-D45): A the bell beside Needs me's count with no badge, or B the bell carrying the count (`bell-3.html`, views 1 and 2).
2. A lane's claims count takes the warning's tone only at its limit.
3. A held card shows its holder line and its assignees both, even when they name the same agent.

### Plan gaps found in the round

- **DR3-G1, Team's grid. Decided: drawn as section 6 gives it.** Section 6 says Team's grid gains the `claim` permission beside `write`, shown as implied by it; the design round's list left it out. `team-3.html` draws it on BAT-38's part D grid. R85c is read as the grid's rule: `write` implies `claim` at authorisation and no stored scope is rewritten, so a row with `write` shows claim through it and not as a control; a stored `claim` stays when `write` goes. Not taken: ticking a stored `claim` whenever `write` is given.
- **DR3-G2, the bell's rows. Decided: C5's set.** The bell holds the person's own immediate set: items to them overdue, urgent or due within 24 hours, escalations, overrides of their answers, their own claims taken over or broken, and failed sign-ins to their account (R21, ruling 9). Agents' takeovers and breaks go to Check; a person's bell never shows a break they made. `bell-3.html` draws that set. Two gaps stay for the contract: C5's list has no failed sign-ins (ruling 9 adds them), and section 6 and `rulings-to-plans.md`'s R95(b) and R96 row have the bell list requests for their approvers, which C5 admits only when overdue, urgent or due within 24 hours.
- **DR3-G3, Review's rows. Decided: accepted as drawn.** Review holds tickets in a review state assigned to the viewer or to a role they act in, leaving out work they wrote or held (`review_by_other`).
- **DR3-G4, the digest's claims part. Decided: accepted as drawn.** *Other* claims are those held by the agent's other sessions, each resumed with `claim.takeover … resume=true` (A3), and `ticket.list claimed_by=me` (section 7's `claimed_by` guard) lists the rest.

### Commits

| Commit | What |
|---|---|
| 1bef309 | The premise note |
| 046643c | `board-3.html` and `slice-3.css` |
| 55d2052 | `ticket-3.html` |
| ade67cc | `bell-3.html` |
| 68094441 | `3.md`, the index and README links, and the record so far |
| a1b65035 | The record names the one capture finding left |
| 9449f1b1 | `needs-3.html` |
| c93759c8 | `security.html` |
| ccf97a92 | `workflow-limits.html`, and `needs-3.html`'s 8-hour stop row |
| d1427d1b | `digest-3.html` |
| 65e30c3d | `claims.html` |
| 071e6c9c | `3.md`, the index, README and the record name pages 4 to 8 |
| 5692a61c | The record gains DR3-G3, DR3-G4 and the commits |
| 224ca389 | `bell-3.html` holds C5's immediate set; its toast shows whole at 390 |
| 225232f7 | `board-3.html`'s View select keeps long names whole, with a view drawing one |
| 2e0e5646 | `team-3.html`, Team's grid with `claim` (DR3-G1) |

## Design revision

The revision folds the design round's critic findings and the owner's choices into the pages: BAT-D42 A (the Agents strip above the lanes) and BAT-D43 A (the lease as a ring), both R187. BAT-D45, the bell's count, is open, so the bell's A and B are the pages' only lettered choice.

### Premise note

Verified on `plan-slice-3` at ab6b30f before editing:
- **The pages are generated.** Rebuilding the nine slice 3 pages from the round's sources with its generator gives the committed HTML byte for byte (`git status --short` is empty after the rebuild).
- **Each finding is on the page as the critic says.** The table below names each item's place at ab6b30f, as `file:line` in `docs/design/blend/`.
- **R187 decides two of the five open items** (BAT-D42 and BAT-D43 as A); items 3 to 5 stay open.

The verification standard is the round's: every changed page captured in Slate light and Graphite dark at 1280 and 390, no console or page errors, `scrollWidth` 390 at 390, every changed shot read, and the critic's probe (axe, one primary per view) run once at the end.

### Findings and their fixes

Each item's place at ab6b30f is in `docs/design/blend/`; the commit is where it is fixed.

| Item | At ab6b30f | Fix | Commit |
|---|---|---|---|
| S1 | `board-3.html:242`, `:455`, `:474` (views B, B and C); `3.md:81`; this record's *Open for the owner* | The three views go; the strip and the ring lose their letters; *Decided (BAT-D42, BAT-D43, R187)* in `3.md`, the index, the blend README and this record | f79a56f, 4be2cd0, ad7764d, 8096170 |
| S2 | `claims.html:107`, `workflow-limits.html:72` | A person's claim lasts while their web session does, renewed by their writes, up to 8 hours, with no idle limit | 72e2170, ef70fa6 |
| S3 | `claims.html:80`, `:83`, `ticket-3.html:191` | Among agents only the holder moves the ticket or edits its summary; people still can | 72e2170, ef70fa6 |
| S4 | `claims.html:103`, `ticket-3.html:213` to `:216` | Break says "Any of them can claim it again now" and gains an optional *Add a wait* (what it waits for, why); a reason that does not ask for a stop | 72e2170, ef70fa6 |
| S5 | `claims.html:100`, `ticket-3.html:185` | A forced takeover of a holder still renewing (danger tone, reason required, lands in its owner's Check as forced) and the `claim_changed` re-ask, in a new view of `ticket-3.html`; Check's row in `needs-3.html` | ef70fa6, 72e2170, 4572b69 |
| S6 | `board-3.html:159`, `:320`; `ticket-3.html:120` | *claimed, unmoved* on PA-23, a ready card impl-2 holds, on the board and the ticket; PA-19 carries no flag; every count follows | f79a56f, ef70fa6 |
| S7 | `team-3.html:84`, `:88`, `:142`, `:184` | Claim reads "by write" on a row with write; with write unticked it is a box, ticked by default; the review says "Keeps claim" or "Loses claim"; the phone cards follow | 65574a8, 4d7f043 |
| S8 | `team-3.html:186` | "Its claim on PA-12 ends; PA-12 goes unheld into the ready lists." | 65574a8 |
| S9 | `board-3.html:144` | A low lease reads "3 min · not renewing" beside its ring; on a narrow card the lease drops under the holder | f79a56f, 4d7f043 |
| S10 | `board-3.html:113`, `:545` | A phone view: the filters dialog with *Changed since*, and the Agents list | f79a56f |
| S11 | the generator | `3.md`'s *How the pages are made*; the blend README says the HTML is edited directly | 4be2cd0, ad7764d |
| N1 | `bell-3.html:71`, `needs-3.html:115`, `digest-3.html:56`, `:92`, `ticket-3.html:204` | One story: impl-1 goes idle on PA-16; lead takes it over (`ticket-3.html`); ops, a person, forces it from lead (lead's bell). impl-1's digest names lead. Check's forced row is ops's takeover of PA-19 from impl-2, drawn with ops's person avatar on `ticket-3.html` | 4572b69, ef70fa6 |
| N2 | `ticket-3.html:254`, `board-3.html:221` | A parked ticket returns to the ready list of the role it was parked in (ruling 20) | ef70fa6, f79a56f |
| N3 | `needs-3.html:49`, `:59`, `:167`, `:177`, `:227`, `:237` | Each view's titles add up to its count, with "n to review" | 4572b69 |
| N4 | `needs-3.html`'s rows, `bell-3.html`'s rows | Ticket keys in sentences sit in `.key`, which never breaks; in a sentence it keeps the sentence's type | 4572b69, ef70fa6 |
| N5 | `board-3.html:531`, `:600` | The views listbox holds labelled `role=group`s, with no separator children | f79a56f |
| N6 | `digest-3.html:45`, `:85` | The digest's `pre` has `tabindex=0` | 4572b69 |
| N7 | `board-3.html:555` | Save view on a changed saved view offers *Replace Stuck work* (the primary) and *Save as new* | f79a56f |
| N8 | `claims.html` | Limits ("2/3 claims", "at its limit"), stale and self-reviewed, in plain words | 72e2170 |
| N9 | the record | Captures stay at two looks, Slate light and Graphite dark; the critic probed all four | 8096170 |
| N10 | `bell-3.html:71`, `:76`, `needs-3.html:115` | A claim ended by force (a forced takeover or a break) takes the danger's tone in the bell and in Check | 4572b69 |
| N11 | `team-3.html:227` to `:231` | The arcs slot is as wide as its level select at "Edit and approve" (R187), at 1280 and on a phone | 65574a8 |
| N12 | `ticket-3.html:120` | The Not moved notice keeps 2d's second line: what to do, when Check fires, and that it clears when the ticket moves | ef70fa6 |
| N13 | `ticket-3.html` (no such confirmation) | *Move PA-19 to In review?*: "impl-2 holds it; it is told you moved it, and its claim ends if the move leaves the active states" | ef70fa6, 72e2170 |

### Revision captures and probe

The eight changed pages, 120 shots, every view in Slate light and Graphite dark at 1280 × 800 and 390 × 844, with the round's capture tool: 0 console errors, 0 page errors, 0 failed requests and a `scrollWidth` of 390 at 390 in every run. Reading found three, fixed before the last capture of `board-3.html` and `team-3.html`: the low lease's words squeezed the holder's name on a 1280 card; the *by write* key broke into a column on a phone; and the Save view dialog, with its two save buttons, was wider than a phone and taller than its frame at 1280. The consistency fixes below recapture every page they change, and the critic's probe runs once at the end; both are under *Consistency fixes*.

### Consistency fixes

The coordinator's rulings on the revision's questions: PA-16's story stands (impl-1 goes idle, lead takes it over, then ops, a person, forces it from lead), Check holds only agents' events, a parked ticket returns to the role it was parked in, and *forced* means taken while the holder was still renewing. Each item's place is at d744462 in `docs/design/blend/`.

| Item | Where | Fix | Commit |
|---|---|---|---|
| Forced | `claims.html:105`, `3.md:27`, `ticket-3.html:20`, `:238`, `:239`, `:244`, `:208`, `needs-3.html:116` | *Claims* and 3.md say once that forced means taken while the holder was still renewing; the forced view, its notice and Check's row say impl-2 was still renewing; lead's takeover of PA-16 says impl-1 has stopped renewing, so it is not forced | 6c54d00, ea5b62c |
| PA-11 | `board-3.html:248` | The *self-reviewed* badge names a person, lead, who passed it in review on the web after confirming; an agent cannot pass its own work (ruling 5). The card's assignee is lead | ea5b62c |
| PA-20 | `digest-3.html:59`, `bell-3.html:76` | The bell holds only the viewer's own claims and never a break they made (3.md), so the two rows cannot be one event. PA-20 is lead's break of impl-1's claim at 12:05, with a reason that adds no wait, since `board-3.html:332` has rev-1 holding it later; lead's bell row is ops's break of lead's own claim on PA-26 | ea5b62c, e3b5dfa |
| PA-9 | `needs-3.html:139` | The board and the ticket have lead holding PA-9, and Check holds only agents' events, so Check's stale row is PA-8, the board's own stale card: 3 days in Doing, assigned to impl-1, unheld. A new key held by impl-2 would break impl-2's 2/3 on the board | ea5b62c |
| rev-1's host | `board-3.html:196`, `:334`, `:340` | rev-1 holds its tickets on box-r1, as on Team | ea5b62c |
| Team's grid | `team-3.html:78`, `:132` | `role=table` sits on a wrapper of the rows alone; the *by write* key and the save bar follow it in the same panel, so the look is unchanged | de9a845 |
| Break's Then | `ticket-3.html:217` | With *Add a wait* ticked in the example, Then says that without a wait the ticket is in the ready lists and anyone in them can claim it again now | e3b5dfa |
| The bell's list | `bell-3.html:76`, `slice-3.css:436`, `:452` | PA-26's reason is short; the list shows its six rows whole at 1280 and the frame holds the list's foot | e3b5dfa, 0ae0970 |

**Found in the product, for a BAT card.** The built Team grid has the same structure: `web/src/pages/team/Grid.tsx` on `phase-2-build` opens `role="table"` at `:340` and closes it at `:527`, with the save bar (`data-testid="grid-bar"`, `:460`) and its buttons inside it, which is what axe reported as `aria-required-children` on `team-3.html`. Each row's message paragraphs (`:443`, `:449`) also sit inside `role="row"`. Read from the source, not run through axe.

**Captures.** Every page these fixes change is recaptured in Slate light and Graphite dark at 1280 and 390: `board-3.html`, `ticket-3.html`, `needs-3.html`, `bell-3.html`, `digest-3.html`, `claims.html` and `team-3.html`, 0 console errors, 0 page errors, 0 failed requests and a `scrollWidth` of 390 at 390 in every run. `bell-3.html` and `ticket-3.html` are captured last with `capture3b.mjs`, beside the round's tool, which scrolls each view to the top before its shot: a view about one screen tall otherwise lost a positioned part below the screen's edge, here the toast at 390. Every sheet of the seven pages and of `workflow-limits.html`'s first view is read, in its final form except two: `bell-3.html`'s views 2 and 4, read before the bell's frame grew 30 pixels at 1280, and the Break dialog in `ticket-3.html`'s view 4, whose final words are read at 390.

**Probe.** The critic's probe ran once at the end on the eight pages in all four looks (Slate and Graphite, light and dark) at both widths, 64 runs: no console or page errors, `scrollWidth` 390 at 390, no axe findings, and one primary in each view that has one, counting each dialog of a view that draws several dialogs on its own, as before.

### Plan gaps for the contract

- **`claim.break` with an optional wait.** Section 2's `claim.break` takes a reason only; the Break dialog adds a wait in the same confirmation, so the break and the wait are one command.
- **A person's move on a held ticket notifies the holder.** Section 4 lets people write without the claim; the move's confirmation says the holder is told and that its claim ends if the move leaves the active states. No row says how the holder is told.

### Revision commits

| Commit | What |
|---|---|
| bbef13a | The premise note |
| f79a56f | `board-3.html` |
| ef70fa6 | `ticket-3.html` and the revision's styles |
| 72e2170 | `claims.html` and `workflow-limits.html` |
| 4572b69 | `needs-3.html`, `bell-3.html` and `digest-3.html` |
| 65574a8 | `team-3.html` |
| 4d7f043 | Two capture fixes: the lease under the holder, Team's key |
| 4be2cd0 | `3.md` and the index |
| ad7764d | The blend README |
| 8096170 | This record's findings, captures, probe, plan gaps and commits |
| 7ea0d34 | `board-3.html`'s Save view fits a phone and its frame |
| ea5b62c | One story per ticket: PA-11, PA-20, Check's stale row, rev-1's host |
| 6c54d00 | Forced means taken while the holder was still renewing |
| de9a845 | `team-3.html`'s `role=table` holds only rows |
| e3b5dfa | Reading fixes: Break's Then, the bell's PA-26 row |
| 0ae0970 | The bell's list and frame at 1280 |
| 89cdaf6 | This record's consistency fixes, captures and probe |

### BAT-D45's follow-up: does the bell stay?

The owner answered BAT-D45 with A: the app bar's one count stays on Needs me, and the bell has no number. They then asked whether the bell is still needed, or should carry a different marker. Two answers are drawn as new states; the rest of both pages is unchanged.

**Premise.** Verified on `plan-slice-3` at 8b546ff: `bell-3.html` drew BAT-D45's A and B, the arrival and the empty list (views 1 to 4), with no dot; `needs-3.html` drew Review and Check, the behind row and the empty sections (views 1 to 3), with the bell in its app bar; `3.md` listed BAT-D45 as open.

| Option | Page and views | What is drawn |
|---|---|---|
| A, no bell | `needs-3.html`, view 4 | The app bar without the bell. Needs me's six counted sections fold to "24 above"; *For you*, the last section, holds the bell's six rows outside the count, in the same words, tones and links, with "3 new" in words, "New" marks, *Mark all read* (ghost, since Needs me has no primary) and the 30-day foot. The page's first line says "For you, at the end, has 3 new". |
| B, a bell with a dot | `bell-3.html`, views 5 to 7 | The bell beside Needs me's count with a small dot in the accent's tone and no number: the dot on with the list shut; the list open with the dot still on, since opening reads nothing; all read, with the dot gone and no "New" marks. Its label and tooltip say "Notifications, 3 new". |

**Why For you is at the end.** Needs me is what waits on you, overdue first. Rows that do not wait would push that work down, and a forced takeover first on every visit would read as an alarm, which R110's low-stress half, kept by R122, treats as a defect. A's caption names its cost: nothing in the app bar says a row came.

**Notes.** An escalation and a request due today are in For you and also wait above, in Decide and Approve, where they are counted once. *For you* is also the name of the board's chip for what waits on the viewer (`needs.md`); in A it names what does not wait.

**Captures.** The four new views in Slate light and Graphite dark at 1280 × 800 and 390 × 844, 16 shots, with the round's `capture3b.mjs` filtered by view label: 0 console errors, 0 page errors, 0 failed requests and a `scrollWidth` of 390 at 390 in every run. Every shot is read in its final form. Reading found two, fixed before the last capture: `.foryou` is the board chip's class, so the section's is `.fy-sec`; and the first line's link needed a wrapper inside the flex `.explain`.

**Commits.** 8c30623 draws both options in the pages and `slice-3.css`; the commit after it writes `3.md`'s *Open for the owner* and this section.

### The bell decided (R194, 2026-11-02)

The owner answered BAT-D45 with A, the one count on Needs me, and BAT-D46 (the follow-up above) with B, a bell with a small dot in the accent's tone and no number. The pages now draw that one bell.

- **`bell-3.html`**: the view where the bell carried the count is removed. The first view's bell and the arriving row's carry the dot, with label and tooltip "Notifications, 3 new" and "4 new"; the empty list's bell is plain, labelled "Notifications". The dot's three states lose their option letters, and every caption that names the choice says decided (BAT-D45, BAT-D46, R194).
- **`needs-3.html`**: *For you* (view 4) is removed, with the six icons only it used.
- **`slice-3.css`**: the rules only those two views used (`.bell-count`, `.notif-sum`, `.fy-sec`) are removed; the bell's comments say what is drawn.
- **`3.md`** records the bell under *Decided (BAT-D45, BAT-D46, R194)*; *Open for the owner* keeps the lane's claims count tone and the held card's holder with assignees. **`index.html`**'s slice 3 lead and the bell page's card say what is drawn.

**Captures.** Every view of both pages in Slate light and Graphite dark at 1280 × 800 and 390 × 844, 36 shots: 0 console errors, 0 page errors, 0 failed requests and a `scrollWidth` of 390 at 390 in every run. Every `bell-3.html` shot is read. Of `needs-3.html`'s, ten are byte-identical to the revision's captures, and the two that differ (the behind row at 390) are read.

**Commits.** eddbf0e, the pages and `slice-3.css`; 5b461cc, `3.md` and `index.html`; the commit after it, this section.

## Contract

2026-11-02, B1's compiling contract commit (plan section 10, stage 2), on `slice-3` from `phase-2-build` at 1611fd16.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| `phase-2-build` at 1611fd16 holds 2d confirmed and merged | `git log -1`: "Merge slice-2d into phase-2-build: slice 2d confirmed (BAT-6)"; `slice-3`'s head is 1611fd16 | Yes |
| Migrations end at 08201, pinned | `internal/store/migrations/`: 08200 and 08201 last; their hashes at `05_released_test.go:58`, `:59`; `lastReleased` 8201 at `:63` | Yes |
| The plan is re-anchored | `slice-3-plan.md:8`, *Re-anchored 2026-11-02*, sections 1 to 12, rulings 15 to 23 | Yes |
| The design pages | `docs/design/blend/`: `board-3.html`, `ticket-3.html`, `bell-3.html`, `needs-3.html`, `security.html`, `workflow-limits.html`, `digest-3.html`, `claims.html`, `team-3.html`, `3.md`, `slice-3.css` | Yes |
| R184 to R196 | `coordinator-rulings-2026-10-13.md:2066` to `:2277` | Yes |

**Plan:** RA3-G1 first, measured with the claims block typed in the API; then the reconcile with 2d as merged; then the compiling contract; then R195's test databases; then R190's soak reads. **Verification standard:** each measurement a test that logs its figures in all four texts; each file:line cited read at 1611fd16; `go build`, `go vet`, `gofmt`, the packages touched on both engines, the typecheck, Vitest, the web build and the names scan, as the brief lists.

### RA3-G1, the claims block at the floor (R184)

Measured first, by `TestGoldenSizes3` (`internal/ticket/size3_internal_test.go`): 2d's snapshot at the write limits as `TestGoldenSizes2d` builds it, with slice 3's growth of the never-cut set (R106's flag at its five reasons, ruling 21's five claim flags on the flags line as `flags.claim`), and the claims block full. The block is C1's row in R113's names, with flat members as the fixed `api.Holder` has them: id, actor, host label, session, role, state, three times, version, the live claim's flags, the ended claim's ender and reason, three progress notes, the work pointer, the checkpoint's age and `handoff_since_claim`. Its free text is cut to its Latin size at the floor, as CB1-G1 cuts 2d's.

| Text | Block (bytes) | Block before the Latin cut | Values cut | Floor with the block, of 14,336 | Spare |
|---|---|---|---|---|---|
| Latin | 2,170 | 2,170 | 0 | 14,268 | 68 |
| Three-byte | 2,153 | 3,599 | 4 | 14,238 | 98 |
| Quote-heavy | 2,165 | 3,090 | 5 | 14,316 | 20 |
| Six-byte | 2,150 | 6,770 | 5 | 14,255 | 81 |

**Verdict: it fits.** The block is under C1's 2,350 in every text, and the floor with it holds 20 bytes in the worst. 2d's parts no cut reaches measure 11,830 to 11,896 at 1611fd16 (`TestGoldenSizes2d -v`), below the 11,843 to 11,985 the re-anchor read at 297b555. **A compact actor** in place of the four flat members would add 170 bytes and pass the floor in quote-heavy text by 150, so the block keeps flat members.

### The plan beside 2d as merged

The plan was re-anchored on 297b555; 1611fd16 is 215 commits on, 22 files changed under `internal/` and `tools/` (`git diff --stat 297b555 1611fd16`). Every file:line the plan cites was read again at 1611fd16 (`git show 1611fd16:<file> | sed -n <line>p`): all hold but one. What changed, and what slice 3 builds on:

| Name or place | At 1611fd16 | For slice 3 |
|---|---|---|
| `lastReleased` (plan section 3: 8105 at `05_released_test.go:61`) | 8201 at `:63`; 08200 and 08201 pinned at `:58`, `:59` | Nothing to pin at the contract; 11000 on stay unpinned until slice 3 is released |
| `digest.spacesOf` (`internal/digest/digest.go:242`) | Takes the actor and reads the workspaces it is still a member of (R191) | The claims part reads membership as now, as the other parts do |
| `digest.fitRow` (`:308`) | Cuts a sixth of the excess a round, for escapes | The claims part's rows go through it |
| `core.Hooks.WriteTimeout(op)` (`internal/core/types.go`, `write.go:151`) | An operation's own write time-out (R189, B3I-G6) | The soak's claim races may time their writes the same way |
| `ticket.Remap` (`internal/ticket/remap.go:106`) | `ticket.state_remapped` records `from_label` and `to_label` (R190) | `TestRemapKeepsClaim` (ruling 12) builds on it |
| `workflow.Diff` (`internal/workflow/diff.go`) | A removed state's moves are listed under it, counted once (R195) | No slice 3 change; the *Limits and timings* tab's changes count one per value |
| `world.drain` (`internal/httpapi/harness_test.go`), `TestInvariantsAfterCancelledWrite` | The server is drained before invariants are read (R190) | The soak's checks read the same way (R190; below) |
| `tools/soak` (`main.go:146`, `remap.go`) | `-remap-write-timeout`, 5 s | The soak's claim races sit beside it |
| `internal/item/settle_test.go`, `internal/wait/editor_test.go`, `internal/apitest/upgrade_2d_test.go` | Fixtures extended by the folds | `TestUpgradeFrom2dWorld` starts from 2d's confirmed world as it stands |

### Commits

| Commit | What |
|---|---|
| da33d598 | The claims block typed (`SnapshotClaim`, `ClaimBrief`, `ClaimProgress`), slice 3's flags and behind reasons, `TestGoldenSizes3`, OpenAPI and `schema.d.ts`, this record's premise and RA3-G1 |
| 7137141b | The 11 codes; the 13 operations declared with their types (`internal/api/claim.go`), mounts, plan rows, patterns and floor rows; migration 11002 (`notice_seq`); OpenAPI and `schema.d.ts`. `TestAllowlistCoversTextFields` red until 2dc2d9c4 |
| 2dc2d9c4 | Continuation 1: migrations 11000 (`claim`) and 11001 (`saved_view`) in the tree, redaction reaching their text, the names scan's allowlist mapping the 18 fields |
| c5ed197a | Continuation 1: the parameters slice 3 adds to existing operations declared and refused until built (R173) |
| 4aa296d0 | Continuation 1: the fixed interfaces as fail-closed stubs, the `claim-hooks` module, `claim_hooks` |
| f2511f72 | Continuation 2: config's `limits`, `timings` and `grants.claim_takeover`, refused until built (`claims_not_built`); continuation 2's premise note |
| 3a741619 | Continuation 2: the `claim` scope, implied by `write` (R85c), on the four claim operations and in the permission enums; `ConnectionRowMax` 413 |
| b1da5841 | Continuation 3: R195, a test's migrated PostgreSQL database copied from a template the run migrates once (`testenv.MigratedDSN`), used by `testenv.Open` and `apitest.New` |
| f16f1324 | Continuation 3: R190, the soak's round checks read in one snapshot |

### Checks

| Check | Result |
|---|---|
| `TestGoldenSizes2d`, `TestGoldenSizes3 -v` | Pass; the figures above |
| `go build ./...`, `go vet` of the touched packages, `gofmt -l` | Clean |
| `go test` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`): `api`, `problem`, `store`, `store/migrations`, `auth`, `redact`, `tools/openapi`, `cli` | Pass |
| The same: `tools/namescan` | Fails: `TestAllowlistCoversTextFields`, 18 fields unmapped |
| `scripts/check-api-drift.sh` | No drift, 150 operations |
| Typecheck, Vitest, the web build | Not run: `web/node_modules` is absent in this worktree |

### R90 triage

- **CT3-T1, plan gap, set aside.** Migrations 11000 (`claim`) and 11001 (`saved_view`) fail `TestRedactionCoverage`: their text columns (progress note, work pointer, end reason, a view's name and filter) are places a redaction must reach, which needs the redaction engine to read them. They are held out of the tree until that is built with them.
- **CT3-T2, tooling.** `view` is an SQL keyword, so the views' table is `saved_view`.

### Plan gaps

- **CT3-G1, deletes are posts.** No operation uses DELETE; `view.delete` is `POST /v1/workspaces/{ws}/views/{id}/delete`, as `link.remove` is.
- **CT3-G2, every write takes an idempotency key** (design 4.4, `TestRegistryDeclarations`), so each claim write and each view write gains `idempotency_key`.
- **CT3-G3, `claim.break`'s wait.** The design's Break dialog adds a wait in the same confirmation; the body takes an optional `wait` (`WaitAddBody`) and the operation declares `wait.added`.
- **CT3-G4, the migration numbers.** Ruling 17 computes activity on read, so the tables take 11000 to 11002 in order (`claim`, `saved_view`, `session_notice`); a stored activity, if the measurement lane needs it, takes the next numbers.

### Continuation 1

2026-11-02, a fresh B1 lane continuing from the first one's `STATUS.md`, on `slice-3` at 7137141b.

**Premise note.** The premise holds. The first lane's commits are da33d598 and 7137141b (`git log --oneline 1611fd16..`). At 7137141b `go test ./tools/namescan/` fails `TestAllowlistCoversTextFields` with exactly the 18 fields `STATUS.md` names (284 text fields, 258 mapped, 8 never stored). The regenerated `api/openapi.json` holds 150 operations against 137 at 1611fd16, `grant.list` once, so its large diff is a reordering, not a loss. The set-aside migrations fail `TestRedactionCoverage` as recorded; the redaction engine's row redactor covers any registered column but attachments' (`internal/redact/apply.go:274`), so reaching a new table needs only the registry, the object maps (`locate.go:118`, `scan.go:72`, `occur.go:182`) and the target enum (`internal/api/redaction.go:37`). `ticket.Ref` exists (`internal/ticket/entries.go:29`); `api.Holder` did not, and is added as section 10 fixes it. **Plan:** make the tree green first; then the R173 refusals, the stubs, the config, the `claim` permission, the web checks; then R195 and R190. **Verification standard:** each behavioural change with a test red without it; the packages touched on both engines; `go build`, `go vet`, `gofmt`, the API drift check.

**What was built.**
- **2dc2d9c4.** `claim` and `saved_view` are back in the tree. A claim's `progress_note`, `work` and `end_reason`, and a saved view's `name` and `filter`, are places a redaction reaches, as objects `claim` and `saved_view`; their ids and references are exempt. The names scan's allowlist gains, for the review to rule on (its header says an entry needs the coordinator): `Rows` for `claim` (`acting_role`, `progress_note`, `work`, `end_reason`) and `saved_view` (`name`, `filter`); `Payloads` for `claim.taken`, `.renewed`, `.released`, `.expired`, `.revoked`, `.taken_over`, `.broken`, `review.submitted`, `view.saved`, `view.deleted`; `@renewed` in stored responses (a renewal's reply lists ticket keys); and 16 field mappings plus 2 reads never stored (`ItemCuesIn.?key`, `ViewListIn.?ws`).
- **c5ed197a.** `ticket.list`'s `claimed_by`, `flag` and `changed_since` (ruling 11, RFC 3339), `snapshot.get`'s `since_seq`, `handoff.write`'s `release` and `park`, and `session.end`'s `abandon` are declared, and each is refused, 500 `internal` naming it, until built; without them each operation answers as before.
- **4aa296d0.** `internal/claim` declares `Live`, `Require`, `EndForSessions`, `ExtendAll` and `EndOnClose`, each refusing until built; its `Audience` adds no one, which is exact while `claim.take` answers 500. `ticket.UseClaims`/`Claims`, `identity.UseClaimEnder`/`ClaimEnder`, `wait.UseHolder`/`Holder`, `wait.OnLastClosed`/`LastClosed` and `core.AudienceRegistered` are new; app's `claim-hooks` module wires them, and `app.New` refuses to start while any is missing (`claim_hooks`, two guard cases). `internal/notice` declares `For`, refusing. The import graph places `claim` (→ ticket, wait) and `notice` (→ claim, decision, secevent, identity) by section 10's edges.

**Tests and their red runs.**
| Test | Red run | Grade |
|---|---|---|
| `TestSlice3ParametersRefusedUntilBuilt` (`internal/ticket/notbuilt_test.go`) | With the refusals taken out through a `go test -overlay` (tree unchanged): `ticket.list` answered every ticket, 200 | Keep until each parameter is built; each builder replaces its case with the built behaviour's test |
| `TestNewRefusesWithoutClaimHooks` (`internal/app/claimhooks_test.go`) | `BATON_GUARD_OFF=claim_hooks -tags guardtest`: "without ticket's claim source: app.New started" | Keep |

**Checks.**
| Check | Result |
|---|---|
| `go build ./...`, `go vet` of the touched packages, `gofmt -l` | Clean |
| `scripts/check-api-drift.sh` | No drift, 150 operations |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines: `tools/namescan`, `redact`, `store`, `store/migrations`, `api`, `tools/openapi` (2dc2d9c4); `ticket`, `identity`, `api`, `tools/namescan`, `tools/openapi`, `client`, `httpapi`, `cli` (c5ed197a); `app`, `wait`, `core` (4aa296d0) | Pass. `httpapi`, `ticket` and `client`, owed from the first lane, pass |

**R90 triage.**
- **CT3-T1, closed.** The claim and saved_view tables are in the tree with redaction reaching their text (2dc2d9c4).
- **CT3-T3, plan gap: a person's saved view as a redaction place.** A view's name and filter are a person's settings, which the exemptions treat as an admin's or an editor's (`workspace.*`, `template.*`). The contract registers them, so a redaction can reach a shared view's words; the review rules whether they are exempt instead.
- **CT3-T4, tooling.** `TestImportGraph` refuses a package the fixed graph does not place; section 10's new edges place `claim` and `notice`.

**Not done in this continuation** (the next lane continues from `STATUS.md`): config's `limits`, `timings` and `grants.claim_takeover`; `claim` in the connection and grant permission enums with `ConnectionRowMax` (405) measured again, over being a stop with the numbers; the web's typecheck, Vitest and build (`npm ci` first); R195's test databases; R190's soak reads.

### Continuation 2

2026-11-02, a fresh B1 lane continuing from the second one's `STATUS.md`, on `slice-3` at 30649573.

**Premise note.** The premise holds. `git log --oneline 1611fd16..` lists da33d598, 7137141b, 2dc2d9c4, c5ed197a, 4aa296d0 and the record 30649573, as `STATUS.md` and the commits table above say; the tree is clean. Not yet in the tree, as `STATUS.md` says: `workflow.Config` (`internal/workflow/config.go:12`) has no `limits` or `timings`, and `Grants` (`:304`) only `finding_decline`; no Go code names a lease, idle or staleness timing; the permission enums list `write` without `claim` (`internal/api/connection.go:25`, `:240`, `connection_batch.go:32`, `enrolment.go:41`, `:231`, `grant.go:28`, `:184`); `registry.Scope` ends at `Attach` (`internal/registry/spec.go:325`); `hasScope` implies only `read` from `write` (`internal/core/stages.go:484`); the claim operations declare `Scope: registry.Write` (`internal/api/register.go:893` to `:911`); `ConnectionRowMax` is 405 (`internal/api/connection.go:74`), measured by `internal/identity/size_test.go`. The fields and their bounds are the *Limits and timings* page's (`docs/design/blend/workflow-limits.html:48` to `:82`); the API names timings in seconds (`docs/phase-1/api-reference.md:705`). **Plan:** config's three sections, refused until built as 2d refused a state map; the `claim` scope, implied by `write`; `ConnectionRowMax` measured again; the web's checks; then R195 and R190 as the budget allows. **Verification standard:** each behavioural change with a test red without it; the packages touched on both engines; `go build`, `go vet`, `gofmt`, the API drift check, the names scan; the typecheck, Vitest and the web build once `schema.d.ts` changes.

**What was built.**
- **f2511f72.** `workflow.Config` gains `limits` (`workspace`, 0 or absent for none as a column's WIP; `roles` and `agents`, maps of limits) and `timings` (`lease_s`, `idle_limit_s`, `run_gap_s`, `human_claim_s`, `stale_active_s`, `stale_review_s`, in seconds as the API names them), and `Grants` gains `claim_takeover` (`internal/workflow/claims.go`, `config.go`). Absent, they read as no limits, A4's timings (900 s, 2 h, 2 h, 8 h, 24 h, 72 h) and the coordinator (`ClaimLimits`, `TimingSet`, `ClaimTakeoverRoles`); an empty takeover list grants no role, so `claim_takeover` is a pointer to a list. The 8 hours without a substantive change are a constant, as the page draws them. `config.change` and `config.validate` refuse any of the three sections (`claims_not_built`, from `workflow.Validate`, which every config check path calls), and `Normalise` fills none of them, so a config read from `config.get` saves unchanged; the builder lifts the refusal with the claims and adds the bounds the page's checks need (run gap never under the idle limit).
- **3a741619.** `registry.Claim` (`claim`), a token scope; `hasScope` lets a stored `write` satisfy it, so no stored scope is rewritten (`internal/core/stages.go:479`). `claim.take`, `.renew`, `.release` and `.takeover` declare it, as the API reference's rows do. `claim` stands beside `write` in a connection's permissions (add, update, the batch), enrolment's request and approval, and a grant and its connections. design 6 says `write` implies `read` and `claim`. **`ConnectionRowMax` measured again:** with all seven permissions, the widest row after every cut is 409 bytes on both engines (`TestGoldenSizes` at a 400-byte budget through a build overlay: rows 10, 20 and 21 at 409); the budget is 413 with R182's four version bytes, and at 413 the widest row is 411, every page within it.

**Tests and their red runs.**
| Test | Red run | Grade |
|---|---|---|
| `TestClaimsConfigRefusedUntilBuilt` (`internal/workspace/claimsconfig_test.go`) | Refusal taken out through a `go test -overlay`: `config.change` saved `limits`, 200 | Keep until the claims are built; the builder turns it into the sections' validation test |
| `TestClaimsConfigDefaults` (`internal/workflow/claims_test.go`) | None: it pins the accessors' defaults as written | Keep |
| `TestClaimScope` (`internal/core/slice3_test.go`) | Implication taken out through an overlay: "a token with read and write: 403 scope_missing" | Keep |
| `TestRegistryDeclarations` (extended) | Before the claim list: `claim.release` and `.takeover` "scope claim for a write tokens make" | Keep |

**Checks.**
| Check | Result |
|---|---|
| `go build ./...`, `go vet` of the touched packages, `gofmt -l` | Clean |
| `scripts/check-api-drift.sh` | No drift |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines: `workflow`, `workspace`, `proposal`, `api`, `tools/openapi` (f2511f72); `core`, `registry`, `api`, `identity` (132 s), `cli`, `client`, `tools/openapi`, `tools/namescan` (3a741619) | Pass |
| `npm ci`, `npm run typecheck` | Clean |
| `vitest run --maxWorkers=2` | 87 files, 780 tests pass |
| `npm run build` with the bundle check | Pass: 8 files, fonts 131,868 of 250,000 bytes |

**R90 triage.**
- **CT3-T5, tooling.** `TestRegistryDeclarations` held every agent write to the write scope; it gains the claim operations' list, both ways.
- **CT3-T6, this lane's test.** The first run saved a label the world already declares; the test now adds one of its own.
- **CT3-T7, tooling.** This Vitest has no `--minWorkers`; two workers is `--maxWorkers=2`.

**Plan gaps.**
- **CT3-G5, the timings' bounds.** The page bounds only the lease (1 minute to 2 hours). The contract sets the idle limit 600 to 28,800 s, the run gap 600 to 86,400 s, a person's claim 3,600 to 86,400 s and staleness 3,600 to 2,592,000 s; the review rules on them.
- **CT3-G6, a claim's default lease.** `claim.take`'s `ttl_s` documents 900 as its default; with `timings.lease_s` the default is the workspace's lease, which the builder states when it reads it.
- **CT3-G7, a grant's ceiling.** It compares permissions literally (`internal/identity/grant.go:592`), so a grant naming `write` does not cover a connection asking `claim`; that fails closed. The review rules whether a ceiling reads `write` as covering `claim`, as authorisation does.
- **CT3-G8, where R85c is recorded.** design.md no longer has *Changes since approval* (R114; CT4-G16); design 6 states the implication.
- **Left as they are, by reading R85c:** a person's token (`token.create`, `internal/api/connection.go:485`) lists no `claim`, since a person claims on the web (ruling 4) and `write` implies it; enrolment's card ticks only `decide`, `propose` and `provision` (`internal/identity/enrolment.go:65`), as `claim` adds nothing `write` does not give; `session.get`'s `scopes` and `session_scopes` report what is stored (`connection.go:446`), so a connection stored with `write` reads `write`.

**Not done in this continuation** (the next lane continues from `STATUS.md`): R195's test databases; R190's soak reads. Section 10's compiling contract, item (3), is complete.

### Continuation 3

2026-11-02, a fresh B1 lane continuing from the third one's `STATUS.md`, on `slice-3` at 6b0e695b.

**Premise note.** The premise holds. `git log --oneline 1611fd16..` lists the eight commits the table above names, through the record 6b0e695b, and the tree was clean; items (1) to (3) are recorded above. R195 and R190 were not started: each test's PostgreSQL database is created from `template1` (`internal/testenv/testenv.go:89`) and dropped `WITH (FORCE)` at cleanup (`:96`); `testenv.Open` (`:126`) and `apitest.New` (`internal/apitest/apitest.go:193`) migrate every test's database from empty; the soak's round checks (`tools/soak/main.go:282` to `:299`) read the reader pool in separate statements after `drain` (`:230`), which waits only for the write handlers already running, and for 5 s at most. **Plan:** R195 measured by parts first (a microbenchmark through `go test -overlay`, not committed), then the chosen lifecycle timed on a fixed `go test -race` set on both engines before and after, kept only if faster and every package passes on both engines; R190 by reading the round's checks in one read-only transaction, as `baton audit verify` reads (`internal/app/local.go:64`) and the soak's `readFacts` already does (`tools/soak/facts.go:71`). **Verification standard:** each behaviour with a test red without it; the fixed set's wall time before and after at comparable load; `go test ./...` on both engines; the soak at a short count on both engines; `go build`, `go vet`, `gofmt`.

**R195 by parts.** A throwaway cluster under `fsync_writethrough`, one-minute load about 7; 24 databases, 8 at a time:

| Lifecycle | Wall | Per database: create, migrate (`store.Open`), drop | Checkpoints requested |
|---|---|---|---|
| From `template1`, dropped at cleanup (as it was) | 5.5 s | 457, 905, 462 ms | 6 |
| From a migrated template, dropped at cleanup | 3.6 s | 745, 19, 439 ms | 6 |
| From `template1`, the drops issued together at the end | 6.2 s (4.4 + 1.8) | 491, 918 ms; none during the tests | 2 |
| From a migrated template, the drops issued together at the end | 3.6 s (1.8 + 1.8) | 548, 25 ms; none during the tests | 2 |

A migrated database is 10.1 MB. Migrating an empty database costs 0.9 s, most of it a full fsync per migration's commit; copying a migrated one costs about 0.3 s more than copying `template1` and leaves nothing to migrate. Issuing the drops together coalesces the forced checkpoints (6 to 2) but saved no time here, and needs a hook at each package's end (a `TestMain` in each of 29 packages) or leaves the databases on disk until the cluster goes. The template was built; the drop per package was not.

**What was built.**
- **b1da5841.** `testenv.MigratedDSN`: on PostgreSQL a copy of the cluster's migrated template, dropped at cleanup; on SQLite an empty file, as `DSN`'s. `testenv.Open` and `apitest.New` use it; `DSN` stays an empty database for the tests that migrate or restore one themselves (store, schema, upgrade). The template's name carries `schemaKey`, a digest of the SQL migrations, the Go migrations' versions and the guards turned off, since the guard check runs processes with a guard off and a guard can leave out a migration's trigger. The run's test processes build it once under an advisory lock, under a temporary name renamed when complete; its epoch is cleared, so each copy's store gives its own, and it takes no connections. The import graph lets `testenv` read `store/migrations`.
- **f16f1324.** The round's checks (the chain, the keys, entries, decisions, follow-ups, waits, remaps, attachments, and the full check every `-full-check-every` rounds) run in one read-only transaction on the reader pool, repeatable read on PostgreSQL (`soak.snapshot`). A write the drain misses, such as a cancelled request the server had not yet started, commits wholly before their reads or wholly after them, never between two of them. The drain itself is unchanged: it no longer decides what the checks read. The final check already reads after `Shutdown` has drained the server.

**R195 timed.** `go test -race -count=1` of `core`, `feed`, `httpapi`, `workspace`, `identity` and `store` on both engines, one cluster, compiled first:

| | Wall | core | feed | httpapi | workspace | identity | store | Load at start, end |
|---|---|---|---|---|---|---|---|---|
| Before (6b0e695b) | 613 s | 315.5 s | 230.6 s | 235.9 s | 245.2 s | 611.1 s | 74.2 s | 5.72, 4.79 |
| After (b1da5841) | 490 s | 204.0 s | 141.7 s | 160.2 s | 160.3 s | 488.5 s | 50.6 s | 6.93, 5.17 |

The wall time is 20% lower and each package 20 to 39% lower. `go test -count=1 ./...` on both engines then passed, 46 packages in 650 s. Kept.

**Tests and their red runs.**
| Test | Red run | Grade |
|---|---|---|
| `TestMigratedTemplate` (`internal/testenv/template_test.go`): a copy has a migrated database's tables, columns, indexes, triggers, functions, applied migrations and rows, no pending migration, and each store gives its database its own epoch | Through overlays: the epoch not cleared, "epoch "RQ4D8CZKNW5N2FJ6": each database's store gives it its own"; the template built without index `actor_handle`, "copy 1 differs from a migrated database at line 657" | Keep |
| `TestChecksReadOneSnapshot` (`tools/soak/snapshot_test.go`): a write committed between two of the checks' reads does not show in the second, both engines | `snapshot` handing the checks the reader pool instead of its transaction, through an overlay: on both engines "a write committed between two of the checks' reads shows in the second" | Keep |

**Checks.**
| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `testenv`, `apitest`, `app` and `tools/soak`, `gofmt -l` | Clean |
| `scripts/with-postgres.sh go test -count=1 ./...` (`BATON_REQUIRE_PG=1`), both engines, at b1da5841 with f16f1324's change in the tree | Pass: 46 packages, `tools/namescan` among them, 650 s |
| The fixed `-race` set, both engines, before and after | Pass both times (table above) |
| `scripts/with-postgres.sh scripts/guard-check.sh ./internal/store ./internal/app ./internal/apitest`, the packages whose cases turn off a migration's trigger, so each such process builds its own template | Every case as expected: 80 cases in 3 packages, 249 s |
| `go run ./tools/soak`, 60 rounds, both engines; again with `-full-check-every 20` | Pass: 60 round checks and 1 then 4 full checks, no violation, on each engine |

No web file changed, so the typecheck, Vitest and the web build were not run again.

**R90 triage.** No check failed. The first `go vet` named an unused variable in this lane's own test, fixed before any run.

**Plan gaps and follow-ups.**
- **CT3-G9, SQLite's tests still migrate each database.** `MigratedDSN` returns an empty file on SQLite, which the store migrates; a migrated file copied per test would do there what the template does on PostgreSQL. Not measured.
- **CT3-G10, the forced checkpoint per drop remains.** R195's log named 443 of them in one check-all. Issuing a package's drops together coalesces them (6 to 2 above) but needs a hook at each package's end. If check-all's PostgreSQL log still shows long drops after the template, a `TestMain` per package is the next step.
- **CT3-G11, the soak's drain.** It still counts only write handlers already running and gives up after 5 s. With the checks in one snapshot that no longer affects what they read, so it was left as it is.

Section 10's contract commit for slice 3 is complete: items (1) to (5).

## Contract measurements

2026-11-02, B3 at slice 3's contract (plan section 10, stage 3), on `slice-3` at 20369581. It measures section 5's budgets and R84d's three with every new member at its write limit, in the four texts section 5 names: Latin, a three-byte script, quote-heavy text and a six-byte escape (`\u0001`). The method is 2d's: each measurement is a scratch test in a copy of the tree made with `git archive 20369581`, outside the worktree, on the contract's own types, `core.EncodedLen`, `canon.Marshal` and the packages' own fit functions (`fitCard`, `fitRowTo`, `digest.fit`, `core.RefusalSize`). Where the contract types no member yet (the card's holder, a list row's holder and lease, the digest's claims, the notices, the stream's frames, `holder_health`), the copy adds a candidate member, named in each table below, which the builders type or measure again. The programs, the copy and each run's output are in the coordinator's work directory under `3-work/measure/`. The one product change is ruling 22's card budget.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The contract commit is the branch's tip and builds | `git log`: 20369581 (continuation 3's record) is the tip, f16f1324 the last code commit; section 10's contract items (1) to (5) are recorded complete above. `go build ./...`, `go vet` of `ticket`, `api`, `digest`, `identity`, `notice` and `feed`, and `gofmt -l` are clean at 20369581 | Yes |
| Section 5's budgets | `ClaimsReserve` 2,350 and `SnapshotMin` (`internal/ticket/snapshot.go:17`); `CardBudget` 760, `RowBudget` 360, `ReadyRowBudget` 434, `PageBudget` 8 KB (`internal/ticket/fit.go:22` to `:25`); `DigestBudget` 6,144; `ConnectionRowMax` 413 (`internal/api/connection.go`); notices 200 and acknowledgements 200 and 1 KB (`docs/phase-1/api-reference.md:436` to `:443`); the refusal envelope 1,536 | Yes |
| What the contract types | `SnapshotClaim`, `ClaimBrief`, `ClaimOut`, `ClaimRenewOut`, `ClaimFailure`, `ReviewSubmitOut`, `EventStreamIn` (`internal/api/resume.go:70`, `internal/api/claim.go`); `TicketFlags.Claim` and the five flags; `notice.For` returns `[]string` (`internal/notice/notice.go`). Untyped: the card's holder, a row's holder and lease, the digest's claims, `holder_health`, a frame | Yes |
| The rulings | R184's rulings 15 to 23 (ruling 18, the digest; ruling 22, the card), R190, R194, R195 | Yes |

**Plan:** first the budgets most likely to be over (`session.start` with its notices, the card), then the digest, the rows, the acknowledgements and refusals, then the stream's frames, then the figures the contract recorded, measured again (the claims block beside the floor, the connection row, O1's list). **Verification standard:** every figure from a run with its output kept; each anchor test reproduces its recorded figure before a candidate member is added; the card's raise with a test red at 760; the committed text scanned for local paths, user names, logins, emails, hostnames and other projects' names.

### The verdicts

| Budget | Its cap | Measured at the write limits | Verdict |
|---|---|---|---|
| The claims block beside 2d's floor (RA3-G1) | 2,350; the floor 14,336 | Block 2,150 to 2,170; the floor with it 14,238 to 14,316 (`TestGoldenSizes3 -v` at 20369581, as the contract recorded) | **Within**, 20 to 98 bytes to spare |
| R61's never-cut set with slice 3's flags | 14,336 | 2d's parts no cut reaches 11,830 to 11,896 (`TestGoldenSizes2d -v`), slice 3's flags among them | **Within** |
| A board card with its holder (ruling 22) | 760 | A card with every member at its longest keeps no title at 760; **1,076** keeps 61 characters (1,047 for the longest held card that can occur) | **Raised to 1,076** (141222dd), with an owner-sync row |
| A list row with the holder and lease | 360 | 360 keeps 68 title characters today; with the holder and lease as enums 28; with them and two flags the row is 363 bytes with no title | **Over (CM3-G1)** |
| A ready row (ruling 20) | 434 | The new reasons' fixed text is 19 to 37 bytes, under 2d's 43, so `WhyBytes` holds; with the lease and flags the row needs 457 to 517 to keep 68 characters | **Within for `why`; over with the lease and flags (CM3-G1)** |
| `board.get`'s agents | 20 rows of 160, then a count | A row of actor, host label, claims, limit and last seen is 160 with two-digit counts and 166 at `ClaimLimits`' 10,000 | **Over by 6 at the limits (CM3-G2)** |
| The digest with its claims (ruling 18) | 6,144 | 6,017 to 6,137 after the cut; the floor 4,077 to 4,100, up 1,537 | **Within** |
| Notices | 200 | Each notice alone fits; the longest member is 170 bytes, and one of it fits beside "+99"; a behind notice with its `fix_call` is 261 | **Within; the `fix_call` takes a field of its own (172)** |
| `session.start`'s reply with its notices | 1,024 | 949 without notices, already cut (5 of 50 acting roles); 729 with one acting role, leaving 295; notices at 200 and the `fix_call` field at 172 need 372 | **Over by 77 with the `fix_call` (CM3-G3)** |
| Claim acknowledgements | 200 | `ClaimOut` as typed: `claim.take` 463; a takeover with its previous claim 1,036 to 1,636 | **Over (CM3-G4)** |
| `claim.renew` | 1 KB | 673 with 20 renewed keys, 4 failures and a count | **Within** |
| `claim_held`, `not_holder`, `idle`, `claim_required` | 1,536 | 1,422, 1,422, 878 and 467 | **Within**, while `holder_health` carries no note (CM3-G6) |
| `snapshot.get?since_seq`'s `changed` | 300 | 194 to 207 with 5 ids in all, then a count; 521 with 5 ids a part | **Within as 5 in all (CM3-G5)** |
| A `connection.list` row with `claim` | 413 | The widest row is 411, on both engines (identity's `TestGoldenSizes -v`) | **Within**, as continuation 2 measured |
| `event.stream`'s frames | None in section 5 | 550 bytes with one cursor to 2,020 with 50, of which the `id:` line is 1,504 | **No cap to hold (CM3-G7)** |
| O1's core `tools/list` | 14,336 | **31,677**, the three claim tools now from the registry's schemas (+1,284 on 2d's 30,393) | **Over by 17,341, as it was (CM2D-G3)** |

### The card (ruling 22)

**Method.** `TestCardTitleAtWriteLimits`'s card: every 2d member at its write limit, 2d's `behind` at its longest reason and `fields_missing`. At 760 it is 760 bytes with 61 title characters and no labels or assignees, as 2d recorded. The copy's `api.Card` gains the members board-3.html draws: the holder line, the lease with its ring and "not renewing", and the badges. Each budget from 760 up is tried with `fitCard` until the title keeps 61 characters.

| Member (the copy's candidate) | Bytes at its longest |
|---|---|
| `holder` `{actor, host_label, expires_at, lease_s, not_renewing}`, an agent's | 180 |
| … a person's (`human`, no host label, `lease_s` 86,400) | 118 |
| … without `lease_s` and `not_renewing` | 157 |
| `claim_flags`, all five | 60 |
| … `idle` and `stale`, the most a held card carries | 31 |
| `idle_since`, `stale_since` | 27, 28 |
| `self_reviewed` | 21 |
| `behind` as `claimed_unmoved` or `items_untouched` | 27, under 2d's longest (33) |

| Card | At 760 | The smallest budget keeping 61 | At that budget: title in Latin, three-byte, quote-heavy, six-byte |
|---|---|---|---|
| Every member at its longest | 1,015 bytes, no title | **1,076** (+316) | 61, 20, 30, 10 characters |
| The longest held card that can occur (`idle`, `stale`) | 986 bytes, no title | 1,047 (+287) | 61, 20, 30, 10 |

The ring needs the lease's length beside its end, hence `lease_s`; "not renewing" needs the server's word, hence `not_renewing`. A parked card names its wait through 2d's `wait`, so parking adds only its flag. **The budget is 1,076,** ruling 22's "every member at its longest". `ClaimCardBytes` (316) is the room it keeps for the claim members, and `TestCardTitleAtWriteLimits` fits the card beside it. The API reference's row and the owner-sync row say the same. A board of 2,000 cards at the write limits grows from 1.52 MB to 2.15 MB, which ruling 17's measurement of `board.get` at 2,000 tickets reads after B1 builds it.

### List rows, ready rows and the agents

**Method.** `TestReadyRowAtWriteLimits`'s rows: the plain row with its wait, and the ready row without one and with the longest `why`, in Latin, each cut with `fitRowTo`. The copy's `TicketRow` gains `holder`, `lease` and `claim_flags`. A row keeps the title 2d's row keeps at 360, 68 characters.

| The row's claim members | At 360 | The smallest row budget keeping 68 | Rows in an 8 KB page | The ready row, without a holder: smallest budget |
|---|---|---|---|---|
| None (2d's row) | 360, title 68 | 360 | 22 | 434 |
| `holder` as `me` or `other` | 360, title 51 | 377 | 21 | 434 |
| … and `lease` as `not_renewing` | 360, title 28 | 400 | 20 | 457 |
| … and `idle`, `stale` | 363, no title | 431 | 19 | 488 |
| … and all five flags | 392, no title | 460 | 17 | 517 |
| `holder` as the 40-character handle, the lease, `idle`, `stale` | 398, no title | 466 | 17 | 488 |

A ready row needs no holder member: ruling 20's first group is said by its `why`. Its new reasons' fixed text ("held by this session; resume it first" 37, "wait closed, handed off to role " 32, "wait closed, parked by role " 28) is under 2d's longest, 43, so `WhyBytes` and the 434 hold for `why` alone.

**`board.get`'s agents.** A chip's row of `actor`, `host_label`, `claims`, `limit` and `last_seen_at` is 160 bytes with two-digit counts and 166 at `ClaimLimits`' maximum of 10,000. A role adds 50 and a connection id 44. Twenty rows and a count are 3,253 bytes.

### The digest's claims (ruling 18)

**Method.** `TestDigestFitAtLimits`'s digest, with every part at 50 rows and 12 workspaces, and the copy's `api.Digest` gaining `claims`, second in the cut order after the answers. Its 50 rows are 25 lost claims ("lost: <handle> took it over at 23:59", then the 120-character reason in each text) and then 25 other-session claims, each cut by `fitRow` to 160. Its call is `ticket.list claimed_by=me`. The header gains a claims line per window: the workspace, the agent's claims and limit, its role, and the role's claims and limit, at three digits and a 40-character role.

| Text | After the cut | Claims rows kept | The floor (2d's parts alone) | The 5 claims rows, count and call | The header's 10 claims lines |
|---|---|---|---|---|---|
| Latin | 6,035 | 1 of 50 | 4,100 (2,563) | 861 | 1,331 |
| Three-byte | 6,030 | 1 | 4,095 (2,558) | 861 | 1,331 |
| Quote-heavy | 6,017 | 1 | 4,094 (2,557) | 861 | 1,331 |
| Six-byte escape | 6,137 | 2 | 4,077 (2,540) | 861 | 1,331 |

A lost row is 160 bytes, cut. The cut keeps the answers' 5 rows each and every other part's first row, count and call. The floor rises by 1,537, most of it the header's lines (1,331 at 10 windows), and leaves 2,044 bytes for rows. At the tip, without the claims part, the floor is 2,509 to 2,532 (`TestDigestFitAtLimits -v`); the copy's figures for 2d's parts alone carry the empty claims part's 33 bytes.

### Notices and `session.start`

**Method.** The notices section 5 lists, written at the write limits: a 17-character key, 40-character handles and host labels, a 40-character state, three-digit counts. `notices` is `[]string`, as `notice.For` returns it and the API reference's example shows, so a `fix_call` cannot sit inside a notice.

| Notice | Bytes | As the only notice, the member |
|---|---|---|
| Taken over, with who and where | 155 | 170 |
| Broken | 123 | 138 |
| Behind ("not moved since you worked on it in <state>") | 107 | 122 |
| Decision superseded on a held ticket | 84 | 99 |
| Revoked or expired | 76 | 91 |
| Idle warning with its stop time | 75 | 90 |
| `items_untouched` | 73 | 88 |
| Client version | 67 | 82 |
| Decision answered `about` a held ticket | 64 | 79 |
| Cues | 63 | 78 |
| `items_changed` | 57 | 72 |

The member's own bytes are 13. Beside "+99", one taken-over notice fits in 200 (176), one behind notice (128), or two idle warnings (174). The behind notice's `fix_call` to `ticket.transition` is 172 bytes as a member of its own; inside the notice it would be 261 (R109g #19).

**`session.start`.** identity's `TestGoldenSizes`, in the copy, logs the reply less its digest: 949 bytes in each text. That reply is already cut to 1,024: it keeps 5 of its 50 acting roles (265 bytes), counted, and its model and harness are cut. With one acting role it is 729, leaving 295; with none, 682. Notices at 200 fit beside one acting role. With the behind notice's `fix_call` field as well (372 in all), the reply is 1,101, over by 77, and still 30 over with no acting role.

### Claim acknowledgements and refusals

| Reply | Bytes |
|---|---|
| `claim.take`'s `ClaimOut`, the live claim whole | 463 in each text |
| A takeover's, with the ended claim whole (its 120-character reason) | 1,036, 1,276, 1,156 and 1,636 |
| … with the ended claim as its id, state, version and `ended_by` | 654 |
| A small acknowledgement: the claim's id, version and expiry, `event_seq`, `ticket_version` | 146; 216 with the previous claim's id and state |
| `claim.renew`: 20 renewed keys and one expiry; with 4 failures and a count | 440; 673 |
| `review.submit`: no findings; 20 | 65; 698 |
| `claim_held` and `not_holder`: the holder (298), `holder_health` as progress and renewal times, `idle`, missed renewals and session ended (127), `who_can` with six handles and a role (353), a takeover `fix_call` (203) | 1,422 |
| … with the newest progress note in `holder_health` | 1,636, 2,036, 1,836 and 2,636 |
| `idle`, with the run's times, its stop and a hand-off `fix_call` | 878 |
| `claim_required` with its `claim.take` `fix_call` and `move_to` | 467 |

### `snapshot.get?since_seq`'s `changed`

`{summary, items, waits, decisions}`. Five 28-character ids in each list, then a count each, is 521 bytes (a member of 532). Five ids in all across the lists, then one count, is 194 to 207 (205 to 218).

### `event.stream`'s frames

A compact event at the identity limits (a 10-character workspace, an 18-digit sequence, `ticket.state_remapped`, two keys, the compact actor) is 508 bytes, its `data:` line 515. 2c's `TestFeedSizes` holds a page of 50 at 14,070 bytes in its world. A frame is the `id:` line, the cursor map as `Last-Event-ID` takes it, then the `data:` line:

| Cursors | `id:` line | Frame | With an `event:` line |
|---|---|---|---|
| 1 | 34 | 550 | 579 |
| 10 | 304 | 820 | 849 |
| 50 | 1,504 | 2,020 | 2,049 |

A keep-alive comment is 14 bytes and a `retry:` hint 13. At 50 workspaces the cursor map is three quarters of every frame. With `full=true` an event carries its payload, which no budget bounds, as `event.list`'s one-event page allows.

### R84d's three

- **The board card:** above, 1,076.
- **The never-cut set:** `TestGoldenSizes3` places slice 3's flags in it and the claims block beside it at the floor, 20 to 98 bytes to spare. `TestGoldenSizes2d` gives 2d's parts no cut reaches as 11,830 to 11,896.
- **O1's core `tools/list`:** 2d's generator, with `claim.take`, `claim.renew` and `claim.release` added to its core set (`gen_registry_tools_3.py`), on the contract's `api/openapi.json`, then 2d's `core2c` program. Its headings are older than this run: its "before slice 4" lines are 2d's contract and its "at slice 4's contract" lines are slice 3's. The three claim tools now come from the registry (its sources line).

  | List | Bytes | Against 14,336 |
  |---|---|---|
  | The registry's schemas at 2d's contract (reproduced) | 30,393 | +16,057 |
  | **The registry's schemas at slice 3's contract** | **31,677** | **+17,341** |
  | … T1 | 29,890 | +15,554 |
  | … T2a | 25,126 | +10,790 |
  | … T2 | 17,472 | +3,136 |
  | … T3, without `decision_raise` | 13,202 | −1,134 |
  | Without examples | 28,082 | +13,746 |
  | … T2 | 13,877 | −459 |

  `claim_take` is 930 against the spike's 611, `claim_renew` 1,343 against 963, `claim_release` 639 against 451, `handoff_write` 6,229 (+219: `release` and `park`) and `snapshot_get` 803 (+178: `since_seq`).

### Commits

| Commit | What |
|---|---|
| 141222dd | `CardBudget` 1,076 and `ClaimCardBytes` 316 (`internal/ticket/fit.go`); `TestCardTitleAtWriteLimits` fits the card beside them; the API reference's card row; the owner-sync row |
| (this commit) | This section |

### Tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestCardTitleAtWriteLimits` (`internal/ticket/size2c_internal_test.go`), extended: beside `ClaimCardBytes` a card at the write limits fits `CardBudget` and keeps 61 title characters | `CardBudget` at 760 through a `go test -overlay`: "beside the claim members a card at the write limits is 1015 bytes with 0 title characters; want at most 760 and at least 61". At 1,076 it is 1,076 bytes with 61, as the copy measured | Keep; B1 swaps `ClaimCardBytes` for the typed members |

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket` and `wait`, `gofmt -l` | Clean |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines: `ticket`, `wait`, `tools/namescan` | Pass: 177 s, 29 s, 12 s |
| The same: identity's `TestGoldenSizes -v` | Pass; the widest `connection.list` row 411 of 413 in every text on both engines |
| The anchors at 20369581: `TestGoldenSizes3`, `TestGoldenSizes2d`, `TestCardTitleAtWriteLimits`, `TestDigestFitAtLimits`, `TestFeedSizes -v` | The recorded figures: the block 2,150 to 2,170; 11,830 to 11,896; 760 bytes with 61; the floor 2,509 to 2,532; a page 14,070 |
| The scratch tests in the copy: `TestM3Card`, `TestM3Rows`, `TestM3RowsEnum`, `TestM3Agents`, `TestM3AgentsAtLimits`, `TestM3Changed`, `TestM3Acks`, `TestM3AckSmallPrevious`, `TestM3Refusals`, `TestM3Notices`, `TestM3Frames` (`internal/ticket`), `TestM3DigestClaims` (`internal/digest`), identity's `TestGoldenSizes` logging the reply less its digest | ok; the figures above |
| `gen_registry_tools_3.py` and `core2c` | 30,393 reproduced, then the figures above |
| The load before each run (`uptime`) | 4.3 to 8.8; no QUIET-WINDOW |
| Typecheck, Vitest, the web build | Not run: no web file, API type or `schema.d.ts` changed |
| A scan of the committed text for local paths, user names, logins, emails, real hosts and other projects' names | Nothing found |

### R90 triage

- **CM3-T1, this lane's scratch test.** Its first build named `row` twice; the package has a `row` of its own, so the scratch helper is `trow`. Nothing in the tree changed.

No check failed.

### Overruns and plan gaps for the coordinator

- **CM3-G1, a list row cannot hold the holder and the lease at 360.** With the holder as an enum (`me` or `other`) and the lease as one (`not_renewing`) a row keeps 28 title characters; with two flags it is 363 bytes with no title. Options: (a) raise `RowBudget` to 400, which keeps 68 characters with the holder and lease, 20 rows to an 8 KB page; to 431 with two flags, 19 rows; (b) keep 360 and carry only `held` (a boolean) on rows, leaving the lease and flags to the card and `ticket.get`; (c) keep 360 and let the title go first. `ReadyRowBudget` derives from `RowBudget` and moves with it.
- **CM3-G2, the agents row at the limits.** 166 bytes at `ClaimLimits`' 10,000 against 160. Options: a budget of 170; or counts above 999 shown as "999+".
- **CM3-G3, `session.start` with its notices.** Its reply is cut to 1,024 already. Notices at 200 fit only if the reply cuts its acting roles to one first; the behind notice's `fix_call` field (172) does not fit beside them (1,101). Options: (a) `session.start`'s fit cuts acting roles, then notices, and leaves the behind notice's `fix_call` to the digest's behind part; (b) the reply's budget rises to 1,200 for notices.
- **CM3-G4, claim acknowledgements.** `ClaimOut` as typed is 463 (`claim.take`) and 1,036 to 1,636 (a takeover, with the ended claim whole). Options: (a) a small acknowledgement within 200: the claim's id, version and expiry, `event_seq` and `ticket_version`, 146; a takeover's with the previous claim's id alone, 188 by arithmetic (146 and a 42-byte member), and with its id and state 216, measured; (b) the 1 KB command acknowledgement, with the ended claim as its id, state, version and `ended_by` (654).
- **CM3-G5, `changed`'s five ids** are five in all, then a count (194 to 207). Five a list is 521.
- **CM3-G6, `holder_health` carries times and flags, never the progress note,** which would put `claim_held` at 1,636 to 2,636. The note stays in the snapshot.
- **CM3-G7, `event.stream` has no frame budget.** A frame is 550 to 2,020 bytes; the cursor map, up to 1,504, repeats on every frame. Section 5 gains a row, or the stream sends the whole map less often.
- **CM3-G8, `review.submit`'s acknowledgement** lists its findings' ids: 698 bytes with 20, against C2's 200, and section 5 has no row (as CM2D-G2 found for `item.settle`).
- **CM3-G9, the card's claim members are untyped.** The budget is measured on the candidate members above; B1 types them to that shape or measures again, and `ClaimCardBytes` gives way to the members in `TestCardTitleAtWriteLimits`.
- **Not measured: ruling 17's `board.get` at 2,000 tickets** with the staleness flags computed. The activity it reads is not built until B1 builds it.

## B1 Claims server

2026-11-02, B1 (plan section 10, stage 4), on `slice-3` at 9a5dd697, beside B3 in the same tree.

### Continuation 20: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at d2e3ac6c, continuation 19's review tie fix. Its brief calls it continuation 3; `STATUS.md` and this section make it the twentieth, and it is recorded so. R200's items are built (e8bd67e5, 0058f8d9). The newest ruling, R212 (on `phase-2-build`), is the web's and binds nothing of B1's. Its record follows continuation 19's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree is clean at continuation 19's last commit, which its commits table still calls "the next commit" | `git status --short` empty; `git log -1` d2e3ac6c; this section's table | Yes; the cell now names d2e3ac6c |
| `session.end`'s `abandon` is refused as not built, and a session holding a claim on an active ticket ends without a hand-off | `internal/identity/session.go:126`; its spec declares no refusal (`internal/api/register.go:286`) | Yes |
| The plan and appendix A2 want `handoff_required` (its `fix_call` `handoff.write` with `release`) unless `abandon: true`, which leaves the ticket stranded | Plan section 2 (`slice-3-plan.md:72`); `docs/phase-1/api-reference.md:31`, `:169`, `:260` ("the claims it holds without a hand-off") | Yes |
| Ending a session already ends its claims through identity's claim ender, revoked for a reason the caller names | `endSessions` (`internal/identity/rows.go:322`); `EndForSessions` and `endDeadIn` (`internal/claim/reap.go:203`, `:156`) | Yes |
| A revoked last claim with no hand-off since it began flags the ticket `stranded` | `readClaimFlags` (`internal/ticket/claimflags.go:46`) | Yes |
| The CLI's `baton session end` sends no `abandon` | `internal/cli/session.go:359` | Yes |

**Plan for this continuation:** (1) `session.end`'s refusal and `abandon`: a claim hook (`claim.Unhanded`, wired in `app` beside the claim ender and named by `claim_hooks`) reads, under the locks `Load` takes, the session's live claims on tickets in an active state with no hand-off written under them, each as a `handoff_required` violation whose `fix_call` writes the hand-off with `release`; stage 10 refuses with them unless `abandon: true`, which ends the session as before and revokes those claims with `end_reason` `abandoned`, so the ticket is stranded; the system's sweep and `auth.logout` are untouched; the CLI's `baton session end --abandon`; guard `session_end_handoff`; the tests that ended a session holding such a claim hand off or abandon first, in B1's files; (2) the brief's list checked against this section's commits tables.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; the new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`; with an `api` change, OpenAPI regenerated, and the typecheck, Vitest and the web build with its bundle check when `schema.d.ts` changes.

### Continuation 19: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 9cfea675, continuation 18's premise note. Its brief calls it continuation 2; `STATUS.md` and this section make it the nineteenth, and it is recorded so. Continuation 18 was cut off mid-step by a usage limit, not at its cap, so it left no record and its edits uncommitted. R200's items are built (e8bd67e5, 0058f8d9). R211 (on `phase-2-build`, not yet merged into `slice-3`) rules B1-G41 and B1-G42. Its record follows continuation 17's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree holds continuation 18's uncommitted step: six files and the new migration | `git status --short`: `decision`, `ticket` and `workflow` `guardcases.txt`, `ticket/model.go`, `workflow/evaluate.go`, `workflow/guards.go`; untracked `11005_ticket_self_reviewed.sql`; the same as `3-work/b1/c18/uncommitted.patch` | Yes |
| That step judges `review_by_other` in the evaluator, but nothing sets `Facts.ReviewedByOther`, so every move along such an edge would be refused | `Evaluate` (`internal/workflow/evaluate.go:349`); `facts` (`internal/ticket/transition.go:39`) never sets it | Yes |
| No confirmation past it is plumbed, and nothing records or shows it | `TicketTransitionBody` (`internal/api/ticket.go:226`) has `confirm_open_waits` and `confirm_wip` only; `transitionedPayload` (`internal/ticket/payload.go:49`); the card's `self_reviewed` (`internal/api/ticket.go:331`) is never set | Yes |
| The work's start is computed on read (ruling 17): no `active_entered_at` column exists | Migrations 11000 to 11004; plan section 3 ("11001 and 11004 fall away if ruling 17 computes on read") | Yes |
| B1-G41's three `item` tests fail as continuation 17 recorded; R211 lets B1 edit them, as test setup only | Continuation 17's R90 triage; R211 (`git show phase-2-build:docs/phase-2/coordinator-rulings-2026-10-13.md`) | Yes |
| B1-G42: `entry.append` with `type: handoff` writes the hand-off without the lease | `internal/entry/append.go:137` | Yes |

**Plan for this continuation:** (1) finish `review_by_other`: the fact from SQL on read (a READY `review` entry since the ticket entered its state, by an actor with no claim on the ticket live at or after the ticket last entered an active state, found from its `ticket.transitioned` events and the config's categories); `confirm_review` for a person in a web session, recorded on the move as `self_reviewed`, kept in `self_reviewed_seq` and shown on the card until a later move passes on a READY review, whose event names that review; the replay derives the column; `review_required` with its fix and `who_can`; the ledger emptied; an `apitest` helper that has another actor review first, in B1's walks and `item`'s; one commit; (2) R211's B1-G41, `item`'s three tests as R211 words them; (3) R211's B1-G42, the lease on `entry.append`'s hand-off; (4) `session.end`'s `abandon`, if the cap allows.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`; with an `api` change, OpenAPI regenerated, the typecheck, Vitest and the web build with its bundle check.

### Continuation 18: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 20117096, continuation 17's record. Its brief calls it continuation 2; `STATUS.md` and this section make it the eighteenth, and it is recorded so. The brief asks again for R200's items; they are built (e8bd67e5, 0058f8d9, recorded below), so this continuation goes on from `STATUS.md`'s next steps. The premise holds. The newest ruling on any branch is R210 (on `phase-2-build`, not yet merged into `slice-3`); none rules on B1-G41 or B1-G42. Its record follows continuation 17's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree is clean at continuation 17's record | `git status --short` empty; `git log -1` 20117096 | Yes |
| R200's items are built | `RowBudget = 400` (`internal/ticket/fit.go:26`); this section's commits table, e8bd67e5 and 0058f8d9 | Yes |
| The ledger holds `review_by_other` alone, and nothing judges it | `PendingGuards` (`internal/workflow/evaluate.go:201`), `pendingFor` (`:453`); `Facts.ReviewedByOther` (`:97`) is never set | Yes |
| `review.submit` writes the `review` entries the guard reads, with the verdict in `fields` | `reviewApply` (`internal/entry/review.go:104`), `reviewFields` (`:28`) | Yes |
| The card's `self_reviewed` is typed and never filled | `internal/api/ticket.go:331`; no writer in `internal/ticket` | Yes |
| Claim-based WIP is judged after each command that takes a claim | `checkWIP` (`internal/claim/take.go:288`), called from `take.go:176` and `end.go:353`, `:414` | Yes |
| `session.end`'s `abandon` is refused as not built | `internal/identity/session.go:126` | Yes |

**Plan for this continuation:** (1) `review_by_other` judged at stage 10 for every mover: a READY `review` entry since the ticket entered its state, by an actor that held no claim on the ticket since it last entered an active state (computed on read, ruling 17); without one, 422 `review_required`, unless a person in a web session confirms past it (`confirm_review`), recorded on the move and kept on the ticket, so the card says `self_reviewed`; the ledger emptied (`TestPendingGuardsSlice3` pins `[]`); guard case `review_by_other`; the earlier tests that move into a review-gated state submit a review first, in B1's files; (2) `session.end`'s `abandon` and its `handoff_required`, as `STATUS.md` designs it; (3) B1-G42 only if the coordinator rules it.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`; with an `api` change, OpenAPI regenerated, the typecheck, Vitest and the web build with its bundle check.

### Continuation 17: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 263b8eea, continuation 16's record. Its brief calls it continuation 1; `STATUS.md` and this section make it the seventeenth, and it is recorded so. The premise holds. The newest ruling on any branch is R210 (B1-G21: the lease lands, with one `apitest` helper that claims first); none rules on B1-G38 to B1-G40. Its record follows continuation 16's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree is clean at continuation 16's record | `git status --short` empty; `git log -1` 263b8eea | Yes |
| The lease is still a fail-closed stub, and continuation 16's patch applies | `notBuilt("Require")` (`internal/claim/claim.go:39`); `git apply --check 3-work/b1/c16/step3-lease-wip.patch` passes at 263b8eea | Yes |
| The ledger still holds four pending guards | `PendingGuards` (`internal/workflow/evaluate.go:204`), `pendingFor` (`:445`) | Yes |
| The patch's `requires_claim` binds an agent on an edge that requires the claim, or leaving or entering an active state; the helper claims before every agent move | the patch's `Evaluate` hunk; `ClaimFirst(t, key)` in the four move helpers and `ticket`'s update helper | Yes |
| An agent can read what the helper needs without an interface change | `ticket.get`'s `ticket.category` (`internal/api/ticket.go:92`); `config.get`'s states' `category` and transitions' `guards.requires_claim` (`internal/api/workspace.go:100`, `internal/workflow/config.go:345`, `:379`), viewer access | Yes |
| `session.end`'s `abandon` is refused as not built | `internal/identity/session.go:127` | Yes |

**Plan for this continuation:** (1) the lease, from the patch: the helper claims only when the write needs the claim, as `Require` and `requires_claim` judge it (the ticket is active, or a move's edge requires the claim or enters an active state), read from `ticket.get` and `config.get`, so no interface changes while B1-G40 waits; the remaining direct-call fixes; `TestLeaseGuardsWrites` and `TestRequiresClaim` with guard cases `lease_writes` and `requires_claim`; one commit; (2) then, as the cap allows, `review_by_other` from `review.submit`, the emptied ledger, and `session.end`'s `abandon`, each its own commit.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`; with an `api` change, OpenAPI regenerated, the typecheck, Vitest and the web build with its bundle check.

### Continuation 16: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at b60376cd, continuation 15's record. The premise holds. R210, on `phase-2-build` (not merged here; the integration lane merges), rules B1-G21: the lease lands now, and one `apitest` helper takes the claim before an agent's write, called from the earlier tests in B1's packages and from `item`'s and `decision`'s move helpers (test setup only); B1-G32, B1-G36 and B1-G37 go to B3. Its record follows continuation 15's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree is clean at continuation 15's record | `git status --short` empty; `git log -1` b60376cd | Yes |
| The lease is a fail-closed stub, and its patch still applies | `notBuilt("Require")` (`internal/claim/claim.go:38`); `git apply --check 3-work/b1/c15/step2-lease.patch` passes at b60376cd | Yes |
| The ledger still holds four pending guards, and the summary edit records `lease` | `PendingGuards` (`internal/workflow/evaluate.go:204`), `pendingFor` (`:445`); `summaryPending` and `lease_pending` (`internal/ticket/summary.go:292`, `:299`) | Yes |
| `review_by_other` is configured but judged nowhere; `review.submit` writes the verdicts it reads | `Guards.ReviewByOther` (`internal/workflow/config.go:390`) only feeds the ledger (`evaluate.go:452`); `review.submit` (`internal/entry/review.go`); `review_required` (`internal/problem/codes.go:131`); `self_reviewed` on the card (`internal/api/ticket.go:331`) is never set | Yes |
| Taking a claim the session already holds records nothing | `takeApply` returns the live claim with `unchanged` and emits nothing (`internal/claim/take.go:157`) | Yes |
| Claim-based WIP is judged when a claim is taken | `checkWIP` after the insert (`internal/claim/take.go:176`); guards `wip_workspace`, `wip_role`, `wip_agent` | Yes |
| `session.end`'s `abandon` is refused as not built | `internal/identity/session.go:127` | Yes |

**Plan for this continuation:** (1) run `decision` and `ticket` whole, both engines, against continuation 15's `ticket.unblocked`; (2) the lease: apply the patch with `Require` (`internal/claim/lease.go`, guard `lease_writes`), `requires_claim` at stage 10 ranked before `items_unsettled`, `claim_required`'s `fix_call` to `claim.take`; one `apitest` helper that claims for an agent client before its write; the earlier tests and helpers call it; `TestLeaseGuardsWrites` and `TestRequiresClaim` never use it; (3) the ledger emptied (`TestPendingGuardsSlice3` pins `[]`): `review_by_other` judged from `review.submit`'s verdicts, a person on the web confirming past it recorded and the card badged `self_reviewed`; the claim-based `wip` judged at `claim.take` only; (4) `session.end`'s `abandon` and `handoff_required`, and the CLI's `--abandon`. Each lands as its own commit, as the cap allows.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`; with an `api` change, OpenAPI regenerated, the typecheck, Vitest and the web build with its bundle check.

### Continuation 15: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 53fa2706, continuation 14's record. Its brief calls it continuation 10; `STATUS.md` and this section make it the fifteenth, and it is recorded so. The premise holds. No branch holds a ruling after R209, and none of R201 to R209 rules on B1-G21. Its record follows continuation 14's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree is clean at continuation 14's record | `git status --short` empty; `git log -1` 53fa2706 | Yes |
| The lease patch still applies | `git apply --check 3-work/b1/c7/step2-lease.patch` at 53fa2706 | Yes |
| `wait`'s last-close hook is registered but never called, and `claim.Unblocked` is a stub | `wait.OnLastClosed` and `LastClosed` (`internal/wait/holder.go:82`, `:91`) have no caller; every close goes through `closeWait` (`internal/wait/wait.go:289`); `notBuilt("Unblocked")` (`internal/claim/claim.go:61`); `app` wires it (`internal/app/app.go:83`) | Yes |
| A park is recorded on the claim, not on the waits | `release` ends the claim with end reason `parked` (`internal/claim/end.go:227`); no code writes `wait.parked_by`, and the wait replay (`internal/wait/check.go:291`) allows no version change without a wait event | Yes |
| `session.end`'s `abandon` is refused as not built, and the end refuses nothing for a held ticket | `internal/identity/session.go:126`; `endSessions` (`internal/identity/rows.go:322`) calls the claim ender, which revokes | Yes |
| `snapshot.get`'s `since_seq` is F6's, B3's per plan section 10 | Section 10's table: B3 delivers F5 and F6; but `internal/ticket/snapshot.go` is B1's file, and R207 does not name it among those B3 edits | Unsettled: B1-G36, for the coordinator |

**Plan for this continuation:** (1) `ticket.unblocked`: `closeWait` calls the last-close hook when a ticket's last open wait closes, other than by its own close, naming the actor whose claim parked it (the ticket's newest claim, ended `parked`, read by SQL in `ticket` as the claim flags are); `claim.Unblocked` emits `ticket.unblocked` to that actor and the claim's acting role; every operation that closes waits declares it; guard `unblocked_ready`; `TestParkAndUnblock`; (2) `session.end`: a session's own end, holding a live claim on a ticket in an active state, is refused `handoff_required` with a `fix_call` to `handoff.write` with `release`, unless `abandon: true`, which revokes the claim with end reason `abandoned`, so the ticket shows stranded; the CLI's `baton session end --abandon`; guard `session_end_handoff`. B1-G21 stays with the coordinator.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`; with an `api` change, OpenAPI regenerated, the typecheck, Vitest and the web build with its bundle check.

### Continuation 14: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at e829fbf0, continuation 13's record. Its brief calls it continuation 9; `STATUS.md` and this section make it the fourteenth, and it is recorded so. The premise holds. No branch holds a ruling after R209, and none of R201 to R209 rules on B1-G21; `slice-3`'s rulings end at R200. Its record follows continuation 13's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree is clean at continuation 13's record | `git status --short` empty; `git log -1` e829fbf0 | Yes |
| The lease patch still applies | `git apply --check 3-work/b1/c7/step2-lease.patch` at e829fbf0 | Yes |
| A cursor's query print leaves out `flag=` (B1-T18) | `queryPrint` (`internal/ticket/read.go:198`) adds `claimed_by` when sent (`:213`), never `flag` | Yes |
| `changed_since=` is refused as not built, and the list has no `resolved_seq` | `notBuilt("ticket.list", …)` (`internal/ticket/read.go:227`); `TicketListOut` (`internal/api/ticket.go:143` to `:146`) | Yes |
| `handoff.write`'s `release` and `park` are refused as not built | `internal/ticket/handoff.go:56` | Yes |
| `wait`'s `Unblocked` and the lease's `Require` are stubs | `internal/claim/claim.go:40`, `:58` | Yes |

**Plan for this continuation:** (1) B1-T18: `flag=` joins the cursor's query print; (2) `changed_since=` (ruling 11): an RFC 3339 time resolved under server time to the first sequence at or after it, echoed as `resolved_seq`, a future time refused, with OpenAPI and the types; (3) `handoff.write`'s `release` and `park`, through an optional claim-source interface reusing `claim.release`'s checks, applied after the move, and the lease patch refreshed; (4) as the budget allows, `wait`'s `Unblocked` and `session.end`'s `abandon`. B1-G21 stays with the coordinator.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`; with an `api` change, OpenAPI regenerated, the typecheck, Vitest and the web build with its bundle check.

### Continuation 13: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 9fe6b84a, continuation 12's record. Its brief calls it continuation 8; `STATUS.md` and this section make it the thirteenth, and it is recorded so. The premise holds. The earlier notes' "no local branch holds an R209" is no longer true: R209 is on `phase-2-build` (the owner's answers on paths and replies), and none of R201 to R209 rules on B1-G21; `slice-3`'s rulings still end at R200. Its record follows continuation 12's.

| Premise | What was read | Confirmed |
|---|---|---|
| The tree is clean at continuation 12's record | `git status --short` empty; `git log -1` 9fe6b84a | Yes |
| `apitest` passes after d65649ab's renewal change, which `STATUS.md` left unrun | `apitest` whole, both engines (`3-work/b1/c13-test1.log`) | Yes, 77 s |
| The lease patch still applies | `git apply --check 3-work/b1/c7/step2-lease.patch` at 9fe6b84a | Yes |
| A move ends a claim only into done or closed | `moved` (`internal/ticket/transition.go:836`) calls `EndOnClose` (`internal/claim/reap.go:252`) on a close alone; a person's move leaving the active states keeps the holder's claim, against `ticket-3.html:231` | Yes |
| The cards' claim flags are declared and never filled | `ClaimFlags`, `IdleSince`, `StaleSince`, `SelfReviewed` (`internal/api/ticket.go:322` to `:325`); no package outside `api` sets them | Yes |
| `flag=` and `changed_since=` are refused as not built | `notBuilt("ticket.list", …)` (`internal/ticket/read.go:227`); `TicketListIn`'s `flag` enum is the five flags (`internal/api/ticket.go:134`), `changed_since` an RFC 3339 time (plan ruling 11) | Yes |
| `handoff.write`'s `release` and `park` are refused as not built; `claim.release`'s `park` is built | `internal/ticket/handoff.go:56`; `releaseHandler` (`internal/claim/end.go:105`) | Yes |

**Plan for this continuation:** (1) a person's move on a ticket an agent holds, out of the active states, ends the holder's claim as released, its event naming the holder's session and the move, so a notice can tell the holder; the telling is `notice.For`'s (B3's file), recorded as a gap; (2) the cards' flags `unheld`, `stranded`, `stale`, `idle` and `parked`, with `idle_since` and `stale_since`, then `flag=` and `changed_since=` on `ticket.list`; `self_reviewed` waits for `review_by_other` (B1-G21); (3) `handoff.write`'s `release` and `park`, if the budget allows, with the lease patch refreshed after it. B1-G21 stays with the coordinator.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`.

### Continuation 12: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 20fa053c. Its brief calls it continuation 7; `STATUS.md` and this section make it the twelfth, and it is recorded so. Continuation 11 stopped mid-step: it committed only its premise note (20fa053c), named here and in this continuation's commits table, and left step 1 (B1-G29) uncommitted in the tree, with no record of its own. The premise holds. No ruling on B1-G21 exists: the rulings end at R208 on `phase-2-build` and at R200 on `slice-3`, and no local branch holds an R209. Its record follows continuation 10's.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 11's step 1 is in the tree, uncommitted, and is B1's (plan section 10: `ticket`, `claim`) | `git status`: `internal/ticket/snapshotclaims.go`, `internal/claim/snapshot_test.go` new; `internal/ticket/snapshot.go`, `size2d_internal_test.go`, `size3_internal_test.go`, `internal/claim/guardcases.txt` changed | Yes |
| It fills the claims block as 11's plan laid out | `snapshotClaims` (`internal/ticket/snapshotclaims.go:53`) read by SQL; called in `snapshotAt` (`internal/ticket/snapshot.go:73`); guard `snapshot_claims` declared (`snapshotclaims.go:17`) | Yes |
| The Latin cut moved from the test into `ticket` | `fitClaims` (`snapshotclaims.go:230`), used by `reserveClaims` and `TestGoldenSizes3`; `cutClaimLatin` gone | Yes |
| The rotation is set aside and still applies | `git apply --check 3-work/b1/c10/rotate.patch` at 20fa053c: clean, 4 files | Yes |

**Plan for this continuation:** (1) finish and commit B1-G29: a test of `fitClaims`'s overrun stage (unreachable at the write limits, where the cut block has about 180 bytes to spare), the packages whole on both engines, the guard's red run; (2) the rotation from `c10/rotate.patch`, with the `cli` fake server answering `ticket.list` with an empty page for the three tests its `--replace` check turned red; (3) then, as the budget allows, B1-G8's next items in `STATUS.md`'s order.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `snapshot_latin_cut`'s cases still red with it off; `go build`, `go vet`, `gofmt`; `go test ./tools/namescan/`.

### Continuation 11: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at e8caa56e. Its brief calls it continuation 7; `STATUS.md` and this section make it the eleventh, and it is recorded so. Continuation 10's last commit, e8caa56e (its record of ee346e98, B1-T17, B1-G29 to B1-G31), is named here, since a record cannot name itself. The premise holds. No ruling on B1-G21 exists: the rulings end at R208 on `phase-2-build` and at R200 on `slice-3`, and no local branch holds an R209. Its record follows continuation 10's.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 10 committed its work and record; the tree is clean | 7bc8c0a6, ee346e98, e8caa56e in `git log`; `git status` clean | Yes |
| `snapshot.get`'s claims block is declared and never filled (B1-T17) | `api.SnapshotClaim`, `api.ClaimBrief` at `internal/api/resume.go:76`, `:88`; nothing outside `internal/api` names either; `snapshotAt` (`internal/ticket/snapshot.go:62`) never sets `Claim` | Yes |
| The reserve is measured beside an empty block | `reserveClaims` (`internal/ticket/snapshot.go:107`) cuts when `floorSize + ClaimsReserve` passes the budget; `floorSize` encodes `s.Claim` | Yes |
| The Latin cut of the block exists only in a test | `cutClaimLatin` (`internal/ticket/size3_internal_test.go:99`) | Yes |
| The plan's guard `snapshot_claims` is not declared | `docs/phase-2/slice-3-plan.md:171`; no match under `internal/` | Yes |
| The rotation is set aside at ee346e98 | `3-work/b1/c10/rotate.patch` | Yes |

**Plan for this continuation:** (1) B1-G29: the claims block read by SQL in `ticket` (which cannot import `claim`): the live claim by `liveClaimCond`, the last claim the newest other, a claim still active but dead shown in the state the reaper records (`deathOf`); handles for the actor and `ended_by`; the 3 newest progress notes from `claim.renewed` across both; the newest work pointer; the hand-off under the live claim as `handoffUnder` reads it, for `handoff_since_claim`, `checkpoint_age_s` and the `checkpoint_behind` flag (progress 30 minutes past the newest checkpoint, API reference line 425); the end reason cut to 120 characters. The block stands in the reserve, not beside it: the floor is measured with the block, and at the floor the block's free text takes the Latin cut, then the plan's overrun rule (progress notes 3 to 2, the end reason to 60 characters) if it still passes 2,350; the cut moves from the test into `ticket`. Guard `snapshot_claims`. (2) The rotation from `c10/rotate.patch`, if the budget allows.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `snapshot_latin_cut`'s cases still red with it off; `TestGoldenSizes3`'s figures under 2,350 in all four texts; `go build`, `go vet`, `gofmt`.

### Continuation 10: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 8d717f03. Its brief calls it continuation 6; `STATUS.md` and this section make it the tenth, and it is recorded so. Continuation 9's last commit, 8d717f03 (its record of 0d7f0f0a and 0058f8d9, B1-G27 and B1-G28), is named here, since a record cannot name itself. The premise holds. No ruling on B1-G21 exists: the rulings end at R208 on `slice-3` and on `phase-2-build`, and no local branch holds an R209. Its record follows continuation 9's.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 9 committed its work and record | 3b289bc4, 0d7f0f0a, 0058f8d9, 8d717f03 in `git log`; `git status` clean | Yes |
| `ticket.list`'s `claimed_by` still refuses as not built, and the plan owes it with a guard | `internal/ticket/read.go:224`; `docs/phase-2/slice-3-plan.md:74`, guard `claimed_by` at `:177` | Yes |
| `baton session start` has only `--replace`, which ends the held session without asking whether it holds claims | `internal/cli/session.go:261`, `releaseHeld` at `:466`; the rotation owed at `docs/phase-2/slice-1-plan.md:299` | Yes |
| A `resume: true` takeover needs the same actor on the holder's connection; the claim's id and version are read in `snapshot.get`'s `claim.active` | `internal/claim/end.go:238`; `internal/api/resume.go:88` (`ClaimBrief`: `id`, `session`, `version`) | Yes |
| `session.end`'s `abandon` and `handoff.write`'s `release` still refuse as not built | `internal/identity/session.go:126`; `internal/ticket/handoff.go:56` | Yes |

**Plan for this continuation:** (1) `ticket.list`'s `claimed_by=`: tickets whose live claim (as `liveClaims` reads it) is held by the handle, `me` for the caller's actor; an unknown handle lists nothing; guard `claimed_by`; (2) `baton session start --rotate` in A3's order: start the new session and store it, read the held session's claims under the new token (`claimed_by=me` in each workspace the held session acts in, then `snapshot.get`'s live claim, kept only where its session is the held one), resume each with a `resume: true` takeover, then end the held session; refused with `--replace` and without a connection token, since only an agent run on its own connection resumes; a takeover refused leaves the held session live and named; (3) `--replace` refuses while the held session holds claims, read under its own token, with a fix naming `--rotate`. `session.end`'s `handoff_required` waits for `handoff.write`'s `release`, its `fix_call`, which waits for the lease. B1-G21 goes to the coordinator as blocking.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `scripts/gen-api.sh`, the drift check and the typecheck when `schema.d.ts` changes.

### Continuation 9: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 6d649dca. Its brief calls it continuation 5; `STATUS.md` and this section make it the ninth, and it is recorded so. Continuation 8's last two commits are named here, since its commits table lacks them: 19494c42 (`entry.append`'s summary names both reserved entry types; OpenAPI and `schema.d.ts`) and 6d649dca (its record of the web checks and the runs owed). The premise holds. No ruling on B1-G21 exists: the rulings end at R208 on `phase-2-build`. R200's shapes are built (e8bd67e5, recorded at bcff8625); what remains of them is filling the rows' `holder` and `lease`, the cards' holder and the Agents strip. Its record follows continuation 8's.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 8 committed its work and record; the runs it owed after f25b306d pass | `git log` to 6d649dca, `git status` clean; `ticket` (460 s), `identity` (487 s), `apitest` (247 s), `entry` (159 s) pass on both engines (`3-work/b1/c9/owed.log`) | Yes |
| The lease is still a patch outside the tree, and applies | `git apply --check 3-work/b1/c7/step2-lease.patch` at 6d649dca | Yes |
| Owed lists still read a ticket wait's assignees, never its holder | `internal/wait/owing.go:158` (`owingTicket`); `wait.Holder()` is read only by `internal/app/app.go:99` | Yes |
| R200's row, card and agents members exist and nothing fills them | `internal/api/ticket.go:171`, `:278`, `:325`; no writer in `internal/ticket` | Yes |
| `handoff.write`'s `release` and `park` and `session.end`'s `abandon` still refuse | `internal/ticket/handoff.go:56`; `internal/identity/session.go:128` | Yes |

**Plan for this continuation:** (1) holders in owed lists: a ticket wait on a held ticket is owed by its holder in place of its assignees, through `wait.Holder()`, with a guard; the `holder` item owner's spelling in `internal/api/item.go` (ruling 19's `ticket:holder`), its matching in `item` left to B3 as a named gap; (2) `ticket.list`'s rows' `holder` and `lease`, the cards' holder and `board.get`'s Agents strip; (3) the CLI's claim commands, if the budget allows. The `handoff.write` items overlap the lease patch's files and wait for it. B1-G21 goes to the coordinator as blocking.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; each new guard's case red with the guard off; `go build`, `go vet`, `gofmt`; `scripts/gen-api.sh`, the drift check and the typecheck when `schema.d.ts` changes.

### Continuation 8: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 49c44984. Its brief calls it continuation 4; `STATUS.md` and this section make it the eighth, and it is recorded so. Continuation 7's last commit, 49c44984 (its record of b59dab14, B1-T14 and B1-T15), is named here, since a record cannot name itself. The premise holds. No ruling on B1-G21 exists: the rulings end at R208 on `phase-2-build`, and R207 has B3 wait for B1. Its record follows continuation 7's.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 7 committed its work and record; the lease is still a patch outside the tree | 32777a25, 0a01e358, 6821e9a0, b59dab14, 49c44984 in `git log`; `git status` clean; `3-work/b1/c7/step2-lease.patch` passes `git apply --check` on 49c44984 | Yes |
| `review.submit` is the one declared operation with no handler | `internal/api/register.go:934`; `api.ReviewSubmitIn` and `ReviewSubmitOut` at `internal/api/claim.go:162`, `:183` | Yes |
| No `review` entry type exists, and the `entry` table does not constrain `type` | `internal/api/entry.go:19` to `:27`, `:231`; `internal/store/migrations/05000_summary_entry.sql:44` (`type TEXT NOT NULL`, no check); `target_entry_id` is a reference to an entry of the workspace (`:74`) | Yes |
| `Require`, `Unblocked` and `Audience` still refuse or add no one; `handoff.write`'s `release` and `park` and `session.end`'s `abandon` refuse | `internal/claim/claim.go:40`, `:55`, `:61`; `internal/ticket/handoff.go:56`; `internal/identity/session.go:128` | Yes |

**Plan for this continuation:** (1) `review.submit` (B1-G23): a `review` entry only Baton writes (`entry.append` refuses it with `reserved_entry_type`, `entry.set_state` never moves it), its verdict read back on the entry, its findings as `finding` entries numbered as any and pointing at the review; `review_by_other` stays with the lease, since it reads these entries at stage 10; (2) ruling 20's three groups in `ready_for=me`; (3) holders in owed lists and `addressed_to=me`, if the budget allows; the rest from `STATUS.md`. B1-G21 goes to the coordinator as blocking.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `go build`, `go vet`, `gofmt`; `scripts/gen-api.sh`, the drift check and the typecheck when `schema.d.ts` changes.

### Continuation 7: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 193b3ac0. Its brief calls it continuation 3; `STATUS.md` and this section make it the seventh, and it is recorded so. The premise holds. No ruling on B1-G21 exists: the rulings end at R208 on `phase-2-build`, and none names it. Its record follows continuation 6's.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 6 committed its record and left stage 8 and the lease as a patch outside the tree | 4ad958e1 and 193b3ac0 in `git log`; `git status` clean; `3-work/b1/c6/step2-lease.patch` passes `git apply --check` on 193b3ac0 (eleven files, 93 lines in, 31 out) | Yes |
| `Require` and `Unblocked` still refuse | `internal/claim/claim.go:40`, `:55` answer `notBuilt` | Yes |
| `claim.take`'s `move_to`, `handoff.write`'s `release` and `park`, and `session.end`'s `abandon` refuse | `internal/claim/take.go:57`, `internal/ticket/handoff.go:56`, `internal/identity/session.go:128` | Yes |
| `review.submit` is the one declared operation with no handler | `internal/api/register.go:930`; every other spec but the two batches, which core serves, is bound | Yes |

**Plan for this continuation:** (1) measure B1-G21 with the patch applied: per package, which tests fail, with which code, and where their claimless agent write is set up (a shared harness or each test), so the ruling has an exact list; (2) build the items the lease does not gate, least overlap with the patch first: `review.submit`, `claim.take`'s `move_to` (B1-G20), ruling 20's groups, holders in owed lists and `addressed_to=me`, `board.get`'s agents and rows, the CLI's claim commands; (3) keep the lease as a patch refreshed after each commit (`3-work/b1/c7/`), and leave B1-G21 to the coordinator.

**Verification standard:** each behavioural change with a test red without it, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; a changed guard with its `guardcases.txt` line and its red run under `-tags guardtest`; `go build`, `go vet`, `gofmt`; `scripts/gen-api.sh` and the drift check, and the typecheck if `schema.d.ts` changes.

### Continuation 6: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at b9c22424. Its brief calls it continuation 2; `STATUS.md` and R207 make it the sixth, and it is recorded so. The premise holds. Its record follows *Continuation 4: plan gaps*, after continuation 5's.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 5 committed runs and idle limits and stopped before recording them | b9c22424 in `git log`, twelve files (`internal/claim/run.go`, `idle_test.go`, migration 11004, `ticket.SubstantiveChanges` in `internal/ticket/settle.go:65`, `timings` saved); its red runs in `3-work/b1/c5/` (all six on SQLite, three of them on PostgreSQL); R207's last paragraph | Yes |
| `Require` and `Unblocked` still refuse; the audience adds no one | `internal/claim/claim.go:39`, `:54` answer `notBuilt`; `:61` returns nil | Yes |
| No write needs the claim yet, and the ledger still passes four guards | No handler calls `Claims().Require`; `pendingFor` (`internal/workflow/evaluate.go:445`) records `requires_claim`, `review_by_other` and `wip`, and `summaryPending` (`internal/ticket/summary.go:291`) `lease`, pinned by both `TestPendingGuardsSlice2c` (`internal/workflow/evaluate_test.go:383`, `internal/ticket/transition_test.go:320`); `Facts.HoldsClaim` (`evaluate.go:77`) is never set | Yes |
| `core.Write` has no lease phase | `internal/core/bind.go:16`: Authorize (7), Version (9), Rules (10), Apply (11) | Yes: stage 8 runs first in each handler's Version |
| `claim.take`'s `move_to` refuses | `internal/claim/take.go:56` answers 500 | Yes |
| `review.submit` has a spec and no handler | `internal/api/register.go:930`; nothing binds it | Yes |
| The four lease writes declare no claim refusal | `ticket.update`, `ticket.transition`, `summary.update`, `handoff.write`'s `Errors` (`register.go:348`, `:356`, `:382`, `:878`) | Yes |

**Plan for this continuation:** (1) record b9c22424: its tests rerun on both engines, its red runs, checks; (2) one commit for stage 8 and the lease: `claim.Require` (a person never; a ticket neither held nor active needs nothing; the session's live claim passes; another session's live claim answers `not_holder` with the holder and its health; an active ticket with no live claim answers `claim_expired` or `claim_lost` from the session's own newest claim, else `claim_required` with a `claim.take` `fix_call` carrying `move_to`), called first in the Version of `ticket.update` (fields), `ticket.transition`, `summary.update` and `handoff.write`; stage 10's `requires_claim` for an agent without the claim, `claim_required` ranked after `handoff_required` and before `items_unsettled` (R184); `claim.take`'s `move_to`; the ledger keeps only `review_by_other`, and `lease_pending` goes. `review.submit` with `review_by_other` (which empties the ledger, `TestPendingGuardsSlice3`) and the rest of `STATUS.md`'s steps follow if the context allows, else go to the next lane.

**Verification standard:** each new guard red with it off (`-tags guardtest`) in `TestRequiresClaim` and `TestLeaseGuardsWrites`, on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `go build`, `go vet`, `gofmt`; `scripts/gen-api.sh` and the drift check, and the typecheck if `schema.d.ts` changes.

### Continuation 5: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at fea6802d. The premise holds. Its commits, tests, checks, triage and gaps follow *Continuation 4: plan gaps*.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 4 stopped at its cap with B1-G14's events and `sweep_spares_holders` built | `STATUS.md`'s head; 5614a86d, 213bc0c0, 72a086ef, fa54859f in `git log` and in this section's tables | Yes |
| `Require` and `Unblocked` still refuse; the audience adds no one | `internal/claim/claim.go:39` and `:54` answer `notBuilt`; `:61` `Audience` returns nil | Yes |
| Runs and idle limits are not built | No code reads `run_started_at` or `run_active_at` (`internal/store/migrations/11000_claim.sql`; `insert`, `internal/claim/take.go:177`, writes neither); `renewOne` (`internal/claim/renew.go:118`) renews any live claim of the session's whatever its idle clocks; `healthOf`'s idle flag counts from `taken_at` or the last progress (`internal/claim/end.go:46`, B1-G9); `workflow.ClaimsNotBuilt` refuses `timings` (`internal/workflow/claims.go:91`, called by `Validate`, `validate.go:76`) | Yes |
| An expired claim ends at its `expires_at`, as the run gap needs | `endDeadIn` writes `ended_at` from `deathOf` (`internal/claim/reap.go:133`, `:167`), the lease's end or the session's close | Yes |
| `claim.take` and `claim.takeover` already declare `idle` | `internal/api/register.go:904`, `:922`; `problem.CodeIdle` at `internal/problem/codes.go:127` | Yes |

**Plan for this continuation** (STATUS.md's step 1), one commit for the code and one for the record: migration 11004 adds `idle_stop` and `idle_stopped_at` to `claim` (B1-G18); `ticket.SubstantiveChanges` lists a ticket's substantive changes after a time with their actors, from the rows `SettledSince` reads (B1-G19); a claim's insert (`claim.take`, `claim.takeover`, a takeover that found no live claim) continues the previous claim's run only when that claim was the same agent's, ended within `run_gap` (never shorter than the idle limit) and nobody else changed the ticket since, and is refused with `409 idle` in its rules when the run it would continue is past either limit, or when the agent's last stop at the 8-hour limit has had no one else's change since; `claim.renew` fails a ticket with `idle` past the 2-hour clock (the later of the run's start, its `run_active_at`, the renewal's own progress, `quiet_until` and the holder's own changes) or the 8-hour clock (the later of the run's start and the ticket's last substantive change), and records the stop; `healthOf`'s idle flag reads the run's clock; `timings` saves. Steps 2 to 4 (`Require` and the ledger, `handoff.write`'s `release` and `park`, ruling 20's groups and the rest) go to the next lane through `STATUS.md`.

**Verification standard:** as continuation 4's: `TestIdleRules`, A4's fake-clock script, red with each new guard off (`-tags guardtest`) and against the refusal of `timings`; both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `go build`, `go vet`, `gofmt` of the packages touched.

### Continuation 4: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at bc6542e4. The premise holds. Its commits, tests, checks, triage and gaps follow *Continuation 3: plan gaps*.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 3 stopped at its cap with the reaper, sessions' ends, closes and restarts built | `STATUS.md`'s head; 50b85e38, a51afe34, 62a04625, 46de50f8, 14614922 in `git log` and in this section's tables | Yes |
| `Require` and `Unblocked` still refuse; the audience adds no one | `internal/claim/claim.go:39` and `:54` answer `notBuilt`; `:61` `Audience` returns nil | Yes |
| B1-G14: the other session-ending operations do not declare the claim events | `endSessions` (`internal/identity/rows.go:322`) is called by `auth.logout` (`account.go:235`), `me.password_change` (`:381`), `password.link_accept` (`:442`, `:449`), `connection.update` (`connection.go:635`), `connection.revoke` and `grant.revoke` (through `revokeConnection`, `connection.go:552`, `grant.go:1118`), `person.update` (`person.go:304`), `session.revoke` (`session.go:252`), `token.revoke` (`token.go:252`); only `session.end` and the ticket and claim operations declare `claim.revoked` and `claim.expired` (`internal/api/register.go:49`, `:290`, `:355`, `:876`, `:903`, `:921`). `core.Emit` does not check an event against the spec (`internal/core/cmd.go:152`), so the gap is the contract's, pinned by `api_test.go`'s table and OpenAPI | Yes; `grant.revoke` is a ninth caller STATUS did not list |
| `sweep_spares_holders` is not built | `dueReason` (`internal/identity/session.go:331`) ends a session unseen 30 minutes (`:346`) whatever it holds, while design 1.3 (`docs/phase-1/design.md:124`) ends one unseen only with no live claim; the sweep ends through `session.end` as the system, which re-judges `dueReason` under the lock (`:139`) | Yes: built in this continuation |
| Runs and idle limits are not built | No code reads `run_started_at` or `run_active_at` (`internal/store/migrations/11000_claim.sql`); `healthOf`'s idle flag counts from the claim or its last progress (`internal/claim/end.go:46`, B1-G9); `workflow.ClaimsNotBuilt` refuses `timings` (`internal/workflow/claims.go:91`) | Yes |

**Plan for this continuation** (STATUS.md's steps 1 and 2), each step a commit: B1-G14's nine operations declare `claim.revoked` and `claim.expired`, with `scripts/gen-api.sh`; the session sweep spares a session that holds a live claim from the 30-minute unseen rule, never from the 24-hour limit (`sweep_spares_holders`); runs and idle limits as appendix A4 states them (`run_started_at`, `run_active_at`, a run continued only by the same agent within `run_gap` with nobody else's substantive change between, `claim.take`'s and `claim.takeover`'s `409 idle`, a renewal refused with `idle`, a human's claim never idle), `healthOf`'s idle flag reading the same clock, and `timings` saved. Steps 3 to 5 (`Require` and the ledger, `handoff.write`'s release and park, ruling 20's groups and the rest) go to the next lane through `STATUS.md`.

**Verification standard:** as continuation 3's: each behaviour a test red without its change (a guard off with `-tags guardtest`, or the change reverted), on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `go build`, `go vet`, `gofmt` of the packages touched; `scripts/gen-api.sh` and the drift check when the contract changes.

### Continuation 1: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 78acc5cb. The premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The first lane stopped at its cap with R200's shapes done | `STATUS.md`'s head; f932ba7f, e8bd67e5, bcff8625 in `git log` and in this section's commits table | Yes |
| Nothing of the claims' behaviour is built | `internal/claim/claim.go:22`: every fixed interface answers `notBuilt`; `Audience` adds no one; no `Bind` registers a claim operation (`internal/app/app.go:77` provides the hooks only) | Yes |
| The table is migrated, its index in the SQL | `internal/store/migrations/11000_claim.sql`: `claim_one_active` is a partial unique index; no test pins 11000 to 11002 by name or hash | Yes |
| `Require` has no caller | `ticket.Claims()` is read only by `internal/app/app.go:90`; no ticket write calls it, and `core.Write` has no stage-8 phase (`internal/core/bind.go:16`) | Yes: the lease is wired into ticket's writes with the ledger, a later step |
| Config refuses what nothing reads | `workflow.ClaimsNotBuilt` (`internal/workflow/claims.go:91`) refuses `limits`, `timings` and `grants.claim_takeover` | Yes |

**Plan for this continuation** (STATUS.md's step 2): the row and its liveness (active, unexpired, its session open); `Live` and `HolderOf`; `claim.take` and `claim.renew` bound by a claim module; WIP after the command from `limits`, which config then saves; a person's claim on the web (`human`, the 8-hour claim); dead claims ended once (`claim.expired`, `claim.revoked`) before a new one; `move_to` and renewal progress refused as not built until they are (R173). I5's guards: `claim_lock` (the live-claim read under the workspace lock) and `claim_unique` (the partial unique index, moved into a guarded migration); each alone keeps the race at one claim. Everything after step 2 goes to the next lane through `STATUS.md`.

**Verification standard:** as the first lane's: each behaviour a test red without its change (the stub's 500, or a guard off with `-tags guardtest`), on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `go build`, `go vet`, `gofmt` of the packages touched.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The contract is committed and recorded | *Contract* (`slice-3-results.md:305`): da33d598, 7137141b, 2dc2d9c4, c5ed197a, 4aa296d0, f2511f72, 3a741619, b1da5841, f16f1324, each in `git log --oneline 1611fd16..` | Yes |
| Its measurements are committed and recorded | *Contract measurements* (`:518`): 141222dd (`CardBudget` 1,076, `internal/ticket/fit.go:26`) and 699addff | Yes |
| R200 rules them, merged into `slice-3` | `coordinator-rulings-2026-10-13.md:2332`; 9a5dd697 | Yes |
| Nothing of the claims is built | `internal/claim/claim.go`: every fixed interface refuses (`notBuilt`), `Audience` adds no one; the claim operations answer 500 through `httpapi.BindStubs` (`internal/httpapi/huma.go:358`) | Yes |
| The `claim` permission's server side | Built at 3a741619: `registry.Claim` (`internal/registry/spec.go:331`), `write` implies it (`internal/core/stages.go:479`), in the connection, batch, enrolment and grant enums | Yes; B1 builds no more of it |
| `claim.break`'s optional wait | Declared at the contract (CT3-G3: `ClaimBreakBody.Wait`, `internal/api/claim.go:129`) | Yes; recorded there, not again |
| B3 in the same tree | `3-work/b3/` holds no `STATUS.md`; `git status --short` clean at the start | B3 starts alongside |

**Found at the premise: `claim.take` refused a person.** It was declared `Creds: registry.Session` (`internal/api/register.go:893`), agent and CLI sessions only, while ruling 4 has people claim on the web. B1 declares it `WriteCreds`, as `claim.release` and `.takeover` are.

**Plan,** each step a commit, the rest left to a continuation through `STATUS.md`:
1. R200's shapes: the small claim acknowledgement, `review.submit`'s, the list row's `holder` and `lease` at `RowBudget` 400, the card's claim members typed (CM3-G9), the agents row's "999+", `session.start`'s cut (acting roles, then notices), the stream frame's 2,048 as a constant (the stream is B3's).
2. The claims' critical path in `internal/claim`: the row, `claim.take` and `claim.renew`, `Live`, `Require` at stage 8, WIP after the command; the spike's race and holder tests ported first.
3. Then release, takeover, break, the reaper and idle limits, the ledger, `handoff.write`'s `release` and `park`, ruling 20's groups, holders in owed lists and the audience, `claim_required`'s rank, restarts, the CLI.

**Verification standard:** each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); budgets as tests that log their figures in the four texts; `go build`, `go vet`, `gofmt`, `scripts/check-api-drift.sh`, the typecheck, Vitest with two workers and the web build when a web file or `schema.d.ts` changes, `go test ./tools/namescan/`.

### Commits

| Commit | What |
|---|---|
| f932ba7f | This section's premise note and plan |
| e8bd67e5 | R200's shapes: `ClaimOut` as the small acknowledgement (claim id, version, expiry, `event_seq`, `ticket_version`, `previous` id on a takeover, `unchanged` on a re-claim) and `ReviewSubmitOut` as entry, `findings_count`, `event_seq`, within `api.ClaimAckBudget` (200); `TicketRow`'s `holder` (`me`, `other`) and `lease` (`not_renewing`) at `RowBudget` 400, `ReadyRowBudget` 457 (a ready row carries no holder: ruling 20's why says it); the card's `holder` (`CardHolder`), `claim_flags`, `idle_since`, `stale_since`, `self_reviewed` typed to the measured shape, `ClaimCardBytes` gone (CM3-G9); `board.get`'s `agents` (`BoardAgent`, `AgentRowBudget` 160, `api.CountText`'s "999+", `fitAgent`); `session.start`'s `notices` and `notices_more`, its fit cutting the acting roles, then the notices from the end (CM3-G3); `api.StreamFrameBudget` 2,048 and section 5's row (the stream is B3's); `claim.take` declared `WriteCreds`; OpenAPI, `schema.d.ts`, the API reference's rows |

### Tests and their red runs

| Test | Figures | Red run | Grade |
|---|---|---|---|
| `TestClaimAcknowledgementSizes` (`internal/claim/size_test.go`) | `claim.take` 139, a takeover 181, a re-claim 156, `review.submit` 91 bytes | None: it measures the new types; its first run, with 18-digit versions, put a takeover at 205 | Keep |
| `TestReadyRowAtWriteLimits` (extended: holder and lease) | A row keeps 68 title characters at 400; a ready row 68 from 457 | `RowBudget` 360 through an overlay: "title 28 characters" | Keep |
| `TestCardTitleAtWriteLimits` (typed members) | The members 316 bytes; the card 1,076 with 61 title characters | None: it pins the measured shape | Keep |
| `TestAgentRowAtLimits` (`internal/ticket/agents_internal_test.go`) | 168 bytes cut to 160 (host label 15); a six-byte escape 568 cut to 159 | `BATON_GUARD_OFF=row_fit -tags guardtest`: "168 bytes, truncated false" | Keep |
| `TestSessionStartNoticesFit` (`internal/identity/notices_internal_test.go`) | Two notices kept beside 5 of 50 acting roles; six notices: 3 kept, 3 counted | `internal/identity/fit.go` at f932ba7f through an overlay: "six notices: 1315 bytes, 6 kept and 0 counted" | Keep |
| `TestRegistryDeclarations` (`claim.take`'s row) | — | Before the row's change: "credentials web_session\|agent_session\|cli_session, plan says agent_session\|cli_session" | Keep |

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `api`, `ticket`, `identity`, `claim`, `gofmt -l` | Clean |
| `scripts/check-api-drift.sh` | No drift |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `ticket` (174 s), `identity` (74 s), `claim`, `tools/openapi`, `tools/namescan` pass; `api` passes (3.7 s) with B3's then uncommitted stream files taken out through an overlay (B1-T1) |
| `npm run typecheck`; `vitest run --maxWorkers=2`; `npm run build` with the bundle check | Clean; 87 files, 780 tests pass; 8 files, fonts 131,868 of 250,000 bytes |

### R90 triage

- **B1-T1, the other lane's work in flight.** `api`'s `TestNoSchemaLinkInResponses` hung for its 10 minutes on SQLite in `readAll` of a stub's body while B3's stream mount (`internal/httpapi/stream.go`, then uncommitted) was in the tree: the test reads every operation's stub, and `event.stream`'s now streams. With B3's files taken out through `go test -overlay`, `api` passes on both engines. B3 committed the stream at 8dddf7d1; the test against it is B3's to run. A single run of it at e8bd67e5 ended with exit 144 and no output, twice, so it was not settled here.
- **B1-T2, this lane's test.** `keepRoles` keeps the acting roles that fit, so two notices stand beside 5 of 50 roles, not 1; the test asserts the roles are cut first.
- **B1-T3, this lane's test.** Versions at 18 digits put a takeover's acknowledgement at 205; the size tests write versions at six digits, as 2d's do.

### Plan gaps

- **B1-G1, a takeover's `took_over`.** R200's acknowledgement has no `took_over`; with it a takeover's is 198 at these digits and 205 at R200's. A takeover that found no live claim proceeds as a plain claim and names the ended claim in `previous`, whose state `ticket.get` reads; the API reference says so.
- **B1-G2, the agents row's counts are text.** "999+" cannot be a JSON number, so `claims` and `limit` are strings. A row at its longest is cut by its host label first, then its handle.
- **B1-G3, where `session.start`'s notices come from.** `notice.For` is B3's, and `notice` imports `identity`, so `identity` cannot call it. `SessionStartOut.Notices` and its fit are built; filling it needs a hook `identity` reads (as `UseClaimEnder`), wired by `app`. For the coordinator, between B1 and B3.
- **B1-G4, `claim.break`'s optional wait** is CT3-G3's, recorded at the contract (R184; the design revision's Break dialog).

### Continuation 1: commits

| Commit | What |
|---|---|
| efd724a4 | The continuation's premise note and plan |
| 3db1b6bd | `claim.take` and `claim.renew` bound by the claim-hooks module (`claim.Bind`); `Live` and `HolderOf`; a dead active claim ended once at the next claim, `claim.expired` at its expiry or `claim.revoked` when its session ended (I7); the insert under the lock's read and the unique index, each alone sufficient (I5: guards `claim_lock`, `claim_unique`, `claim_unique_index`, the index moved from 11000 into the Go migration 11003); the workspace's, the role's and the agent's limits counted after the command (I9: `wip_workspace`, `wip_role`, `wip_agent`); a person's claim on the web for the human claim (8 hours), with no acting role; a re-claim records nothing; `move_to` refused until built (R173); renewals by the holder only (I6: `holder_check`), per ticket `not_holder`, `claim_expired` or `claim_lost`, progress recorded with `claim.renewed`, each named workspace locked; `core.NowOf` (a command's and a read's context carry the engine's clock); config saves `limits` |

### Continuation 1: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestClaimRace` (`internal/claim/claim_test.go`), 20 rounds | `claim_lock,claim_unique,claim_unique_index` off: "round 0: 2 claimed, 0 held, 2 active claims", both engines; `claim_lock` alone and the two index guards alone stay green | Keep |
| `TestClaimTake` | Without `claim.Bind` (overlay of `app.go` at efd724a4): "claim.take is declared, but its handler is not built yet"; `claim_lock` off: `claim_held` without its holder | Keep |
| `TestExpiryAndRenewal` | Without `claim.Bind`: the same 500; `holder_check` off: "another session's renewal: {Renewed:[PA-1] …}", both engines | Keep |
| `TestClaimWIP` | Without `claim.Bind`: the same 500; each of `wip_agent`, `wip_role`, `wip_workspace` off: "200 … want a problem document", both engines | Keep |
| `TestClaimsConfigRefusedUntilBuilt` (`limits` case removed) | — (the case's refusal is the change) | Keep |

### Continuation 1: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `claim`, `core`, `app`, `workflow`, `workspace`, `store/migrations`; `gofmt -l` | Clean |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `claim` (11 s), `workflow`, `workspace` (36 s), `store/migrations` (9 s), `core` (150 s), `tools/namescan` pass; `app` fails `TestImportGraph` only, on `internal/view` (B1-T4) |
| `internal/claim/guardcases.txt`, 16 cases with `-tags guardtest` | Each as expected (4 pass, 12 fail) |

No API type, OpenAPI or web file changed, so no drift check, typecheck, Vitest or web build was owed.

### Continuation 1: R90 triage

- **B1-T4, the other lane's committed package.** `app`'s `TestImportGraph`: "internal/view: not in the fixed import graph; the coordinator places a new package". `internal/view` is B3's (37172270); `claim`'s new edges (`deps`, `workflow`, `canon`, `registry`) pass the same test. For B3 and the coordinator.
- **Environment.** The quiet window held the first test run for about 30 minutes; no failure came of it.

### Continuation 1: plan gaps

- **B1-G5, `Live` has no time.** The fixed `Live(ctx, q, ws, ticketID)` takes no clock, and a process-wide clock would mix parallel tests' fake clocks. A command's and a read's context now carry the engine's clock (`core.NowOf`); `Live` refuses a context without one. The interface is unchanged.
- **B1-G6, a person's claim has no acting role.** `acting_role` is empty for a person, so a role's limit never counts it and an agent's limit is for agents; the workspace's limit counts every claim.
- **B1-G7, `claim.renew` is on the instance stream.** It locks each workspace its tickets name, in id order, so a renewal and a takeover in one workspace serialise; `claim.renewed` is written to that workspace's stream.
- **B1-G8, not built yet** (the next lane, from `STATUS.md`): `claim.take`'s `move_to` and `idle`; release, takeover, break with its wait; the reaper, runs and idle limits; `Require` and the ledger; `handoff.write`'s `release` and `park`; ruling 20's groups; holders in owed lists and the audience; `claim_required`'s rank; a person's move telling the holder; `ExtendAll`; `EndForSessions`; the CLI's claim commands; `timings` and `grants.claim_takeover` in config.

### Continuation 2: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 5f38d371. The premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 1 stopped at its cap with `claim.take` and `claim.renew` built | `STATUS.md`'s head; efd724a4, 3db1b6bd, 5f38d371 in `git log` and in this section's tables | Yes |
| Release, takeover and break are declared and unbound | `internal/claim/take.go:30`: `Bind` binds `claim.take` and `claim.renew` only; the three are declared at `internal/api/register.go:903` to `:920` | Yes |
| The fixed interfaces past `Live` refuse | `internal/claim/claim.go:39` `Require`, `:45` `EndForSessions`, `:51` `ExtendAll`, `:56` `EndOnClose`, `:71` `Unblocked` answer `notBuilt`; `:78` `Audience` adds no one | Yes |
| Config still refuses what nothing reads | `internal/workflow/claims.go:92`: `timings` and `grants.claim_takeover` | Yes |
| The ledger is unchanged | `internal/workflow/evaluate.go:193` to `:199`; `lease_pending` at `internal/ticket/summary.go:299` | Yes |

**Plan for this continuation,** each step a commit: (1) `claim.release` (holder only; from an active state a hand-off under the claim first, `handoff_required`; `park` needs an open wait, `park_needs_wait`), `claim.takeover` (A4's order: authority, `claim_changed`, holder health; `human_only`, `role_not_held`; `force` and `resume` flagged; no live claim proceeds as a plain claim naming the ended one in `previous`) and `claim.break` (a person, the claim read, a reason, the optional wait in the same command); `grants.claim_takeover` saved by config; (2) the reaper as a system command every 15 s, `EndForSessions`, `EndOnClose`, `ExtendAll`; (3) `Require` at stage 8 and the ledger. The rest goes to the next lane through `STATUS.md`.

**Verification standard:** as continuation 1's: each behaviour a test red without its change (the stub's 500, or a guard off with `-tags guardtest`), on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `go build`, `go vet`, `gofmt` of the packages touched; the drift check when an API type changes.

### Continuation 2: commits

| Commit | What |
|---|---|
| fa5add69 | The continuation's premise note and plan |
| 2b8247ea | `claim.release`: the holder only (`holder_check`), from an active state a hand-off under the claim first (`release_handoff`: a `handoff` entry by the claim's session since it was taken), `park` on an open wait (`park_wait`; the claim ends `released` with `end_reason` `parked`). `claim.takeover` in A4's order: authority (`human_only` and `role_not_held`, each with `who_can` and recorded through `c.Refuse`, revealing nothing of the claim; a person, the same actor, or an acting role in `grants.claim_takeover`; `takeover_authority`), then the claim read (`claim_changed` with the current claim's handle, id, version, `last_progress_at`, `progress_note`, `expires_in_s`), then health (`claim_held` with `holder_health` unless `force`, which marks the new claim `forced`; `takeover_health`); a `resume` by the holder's actor on its connection marked `resumed`; no live claim is a plain claim naming the ended one in `previous`; WIP after the command. `claim.break`: a person, against the claim read, with the Break dialog's optional wait in the same command (`wait.PlanAdd`, `Check`, `Add`: wait.add's three phases, which wait.add now runs through). `claim_held` carries `holder_health` (R200 CM3-G6: times and flags). Config saves `grants.claim_takeover`. The takeover spec declares `claim.taken`, `claim.expired`, `claim.revoked` and `ticket_closed` (its plain-claim path); OpenAPI, `schema.d.ts` and the reference's row (`previous`, not `took_over`) follow |

### Continuation 2: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestReleaseAndPark` (`internal/claim/end_test.go`) | Without the three binds (overlay `3-work/b1/ov/nobind3.json`): "claim.release is declared, but its handler is not built yet"; `holder_check` off: another session's release 200; `release_handoff` off: 200 from an active state with no hand-off; `park_wait` off: a park with no wait 200; each on both engines | Keep |
| `TestTakeoverOrder` | Without the binds: the takeover's 500; `takeover_authority` off: `claim_changed` where `role_not_held` is owed; `takeover_health` off: 200 where `claim_held` is owed; both engines | Keep |
| `TestBreak` | Without the binds: "claim.break is declared, but its handler is not built yet" (SQLite) | Keep |
| `TestClaimsConfigRefusedUntilBuilt` (the `grants.claim_takeover` case removed) | — (the case's refusal is the change) | Keep |

### Continuation 2: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `claim`, `wait`, `workflow`, `workspace`, `api`; `gofmt -l internal` | Clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No drift |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `claim` (20 s), `wait` (57 s), `workflow`, `workspace` (59 s), `registry`, `tools/openapi`, `tools/namescan` pass; `api` passes with `-skip '^TestNoSchemaLinkInResponses$'` (B1-T5) |
| `internal/claim/guardcases.txt`, the 10 new cases with `-tags guardtest` | Each fails as expected |
| `npm run typecheck`; `vitest run --maxWorkers=2`; `npm run build` with the bundle check | Clean; 87 files, 780 tests pass; 8 files, fonts 131,868 of 250,000 bytes (`schema.d.ts` changed one comment: takeover's 422 codes) |

### Continuation 2: R90 triage

- **B1-T5, the other lane's committed stream.** `api`'s `TestNoSchemaLinkInResponses` timed out at 10 minutes on SQLite, its goroutine in the test's `readAll` of `event.stream`'s body (`internal/httpapi/stream.go:77`, B3's 8dddf7d1): the test reads every operation's response, and the stream does not end. `api` passes on both engines with that one test skipped. As B1-T1; for B3 and the coordinator.
- **B1-T6, this lane's test.** The first run failed: an agent's `handoff.write` and `wait.add` need an `idempotency_key`; the test sends one.

### Continuation 2: plan gaps

- **B1-G9, health before runs.** A holder is unhealthy once two thirds of its lease passed since its last renewal (two renewals missed) or, for an agent, half the idle limit passed since it claimed or last reported progress (design 4.1's "idle holder" after 1 hour of 2). When runs are built, the idle flag reads `run_active_at`.
- **B1-G10, `handoff_required` on `claim.release` has no `fix_call`.** `handoff.write`'s `release` is not built yet; the fix names `handoff.write` in words until it is.
- **B1-G11, `resume` is judged by the connection.** A connection is one install (`connection_install`, unique on agent and install id), so the holder's connection stands for A4's "holder's own install id".
- **B1-G12, `takeover_resume_seen` is not built.** A replaced session seen again (a renewal or a write under its token) flags the takeover forced; it belongs in `claim.renew`'s `claim_lost` path and in `Require`, the next steps.
- **B1-G13, the parking mark.** A parked release ends the claim `released` with `end_reason` `parked`; `wait` does not call its last-close hook yet, and `Unblocked` and ruling 20's groups read the mark in a later step.
- **B1-G4, `claim.break`'s optional wait,** recorded at the contract (CT3-G3; R184; the design revision's Break dialog), is built.

### Continuation 3: premise note

2026-11-03, a fresh B1 lane from `3-work/b1/STATUS.md`, on `slice-3` at 5512b28b. The premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 2 stopped at its cap with release, takeover and break built | `STATUS.md`'s head; fa5add69, 2b8247ea, 94f1b1e3, 5512b28b in `git log` and in this section's tables | Yes |
| The interfaces past `Live` still refuse | `internal/claim/claim.go:39` `Require`, `:45` `EndForSessions`, `:51` `ExtendAll`, `:56` `EndOnClose`, `:70` `Unblocked` answer `notBuilt`; `internal/claim/take.go:30` binds the five claim operations only | Yes |
| Nothing ends a claim when a session ends or a ticket closes | `identity.ClaimEnder()` is read only by `internal/app/app.go:93`; `ticket.Claims()` only by `:90`; no identity or ticket write calls either | Yes |
| No reaper, no restart extension | No `claim.reap` in `api.SystemSpecs()` (`internal/api/register.go:42`, `decision.deadline` alone); `internal/restart/clock.go` (B3's) does not call `ExtendAll` | Yes |
| A dead claim's end prefers revocation | `internal/claim/take.go:202`: a closed session revokes even when the lease ran out first; A4's *Ended sessions* expires a claim whose lease had passed, at its `expires_at`, and revokes one dead only because its session ended | A fix in this continuation |
| B3 in the same tree | `3-work/b3/STATUS.md`: B3 continues (notifications, `internal/needs` uncommitted) | Yes: commits by explicit paths |

**Plan for this continuation** (STATUS.md's step 1), each step a commit: the reaper, a SystemOnly `claim.reap` run once per ticket with a dead active claim by a claim-hooks job every 15 s, which re-reads under the lock and ends each dead claim once (`expire_once`; `revoke_dead_session` for a session ended or expired); a dead claim ended at the earlier of its lease's end and its session's (A4); `EndForSessions` called by identity's `endSessions`, so every path that ends a session ends its claims under the locks `lockFor` took; `EndOnClose` called by `ticket.transition` into done or closed (`close_ends_claim`); `ExtendAll` for B3's `server.restarted` (`restart_extend`). Steps 2 to 5 of `STATUS.md` (runs and idle limits, `Require` and the ledger, `handoff.write`'s release and park, ruling 20's groups and the rest) go to the next lane through `STATUS.md`.

**Verification standard:** as continuation 2's: each behaviour a test red without its change (the stub's 500, or a guard off with `-tags guardtest`), on both engines through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`; `go build`, `go vet`, `gofmt` of the packages touched; `scripts/gen-api.sh` and the drift check when an API type changes.

### Continuation 3: commits

| Commit | What |
|---|---|
| 50b85e38 | The continuation's premise note and plan |
| a51afe34 | The reaper: `claim.reap`, a SystemOnly command (`api.SystemSpecs`, its typed mount, no route) run by the claim-hooks job every 15 s once per dead active claim, re-judging the claim under the lock and ending it once (`expire_once`: the end is conditional on the claim still active), an ended or expired session's claim among them (`revoke_dead_session`). A dead claim ends at the earlier of its lease's end and its session's: expired at `expires_at` when the lease ran out first, else revoked (A4's *Ended sessions*); `claim.expired` and `claim.revoked` carry `last_progress_at` and `handoff_exists`. `EndForSessions`, called by identity's `endSessions`, so every path that ends a session ends its claims in the workspaces `lockFor` locked, refusing as a lock-order bug a claim in one it did not. `EndOnClose`, called by `ticket`'s move into done or closed (`close_ends_claim`; `claim.released` with `ticket_closed`; ticket refuses the move with no claim source). `ExtendAll` for `server.restarted`: the claims live at the workspace's last event before `start` extended to a third of their lease past it, recording nothing (`restart_extend`). `session.end`, `ticket.transition` and `handoff.write` declare the claim events they may now record; OpenAPI follows |
| 62a04625 | This continuation's record |
| 46de50f8 | `EndForSessions` leaves a claim in a workspace the ending command did not lock to the reaper, instead of failing the command (B1-G15); `claim` (32 s) and `identity` (172 s) pass on both engines after it |

### Continuation 3: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestExpiryOnce` (`internal/claim/reap_test.go`) | `expire_once` off: "a reap after claim.take ended the claim: 2 claim.expired, reap {"ended":"expired"}"; `revoke_dead_session` off: "an ended session's claim after the reaper: 0 claim.revoked, 0 revoked"; the old rule through an overlay (`3-work/b1/ov/oldrule.json`: revoked whenever the session closed): "a claim whose lease ran out before its session ended: expired 0, revoked 1"; each on both engines | Keep |
| `TestEndsClaims` | Without the ender's call (overlay `ov/noender.json`, `identity/rows.go` at 50b85e38): "a claim after its session ended: 0 claim.revoked, 0 revoked"; `close_ends_claim` off: "a claim after its ticket closed: 0 claim.released (map[]), 1 active"; both engines | Keep |
| `TestRestartExtends` (a test module's system command calls `ExtendAll`, as B3's `server.restarted` will) | `restart_extend` off: "extended 0; the live claim expires at 1791536761000, want 1791537761000", both engines | Keep |
| `TestSystemSpecs` (`internal/api`, `claim.reap` beside `decision.deadline`) | Before the change: "system specs [claim.reap decision.deadline], want decision.deadline" | Keep |

### Continuation 3: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `claim`, `identity`, `ticket`, `app`, `api`, `httpapi`, `tools/namescan`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No drift; `api/openapi.json` changed (three operations' events), `schema.d.ts` did not |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `claim` (19 s), `identity` (123 s), `ticket` (260 s), `httpapi` (42 s), `cli` (55 s), `auth`, `tools/openapi`, `tools/namescan` pass; `api` passes with `-skip '^TestNoSchemaLinkInResponses$'` (B1-T5); `app` fails `TestImportGraph` only (B1-T7) |
| `internal/claim/guardcases.txt`, the 8 new cases with `-tags guardtest` | Each fails as expected |

No web file and no `schema.d.ts` changed, so no typecheck, Vitest or web build was owed.

### Continuation 3: R90 triage

- **B1-T7, the other lane's committed packages.** `app`'s `TestImportGraph`: "internal/restart: not in the fixed import graph" (B3's ccc11f39) beside B1-T4's `internal/view`. `claim`'s edges are unchanged. For B3 and the coordinator.
- **B1-T8, this lane's change.** The first run of `api` and `tools/namescan` failed three pins of the system specs: `TestSystemSpecs` named `decision.deadline` alone, `TestEveryOperationMounted` wanted `claim.reap`'s typed mount in `internal/httpapi/huma.go`, and the names scan wanted `ClaimReapIn`'s key mapped. All three fixed in a51afe34; the mount is one line in B3's file, as the contract's commits mounted the other claim operations.
- **B1-T9, this lane's test.** The restart probe's spec first declared no event, and the registry refuses a write that declares none; it declares `test.extended`.

### Continuation 3: plan gaps

- **B1-G14, the other session-ending operations' events.** `endSessions` now records `claim.revoked` or `claim.expired` for every operation that calls it (`internal/identity/account.go`'s four calls, among them the password change, `connection.go`'s scopes narrowed and revoked, `person.go`'s disabled, `session.go`'s revoke, `token.go`'s revoke); only `session.end` declares them yet. The next lane adds them to those specs' `Events` with `scripts/gen-api.sh`.
- **B1-G15, `claim_end_lock_order`.** Mapped to identity's `end_lock_order` (R179 CB1-G15): `lockFor` locks every workspace the ending sessions act in: an agent session's acting roles' workspaces, where every agent write needs its role (`internal/core/stages.go:668`), and a person's memberships. A claim in a workspace the command has not locked (a person removed from it, until removal ends claims, A3) is left to the reaper, since a claim is dead once its session ends (46de50f8; a51afe34 refused it as a lock-order bug, which would have failed every later end of that session). `sweep_spares_holders` is not built: the session sweep's path to `endSessions` is read in the next step.
- **B1-G16, `ExtendAll`'s stop.** "Live at the last recorded event" is the workspace's last event before `start`; B3's `server.restarted` calls it once per workspace with live claims, after its own event (B3-G9).
- **B1-G8, not built yet** (the next lane, from `STATUS.md`): runs and idle limits; `Require` and the ledger; `handoff.write`'s `release` and `park`; `wait`'s last close and `Unblocked`; `session.end`'s `abandon`; ruling 20's groups; holders in owed lists and the audience; `claim_required`'s rank; a person's move telling the holder; `claim.take`'s `move_to`; the CLI's claim commands; `timings` in config.

### Continuation 4: commits

The premise note is at the top of this section.

| Commit | What |
|---|---|
| 5614a86d | The continuation's premise note and plan |
| 213bc0c0 | Every operation that may end a session declares `claim.revoked` and `claim.expired` beside `session.ended` (B1-G14): `agent.update`, `auth.logout`, `connection.revoke`, `connection.update`, `grant.revoke`, `me.password_change`, `password.link_accept`, `person.update`, `session.revoke`, `token.revoke`; OpenAPI follows. The session sweep ends a session unseen past its idle limit only when it holds no live claim (design 1.3, `sweep_spares_holders`, in identity's `dueReason`, which the sweep's `session.end` re-judges under the lock); the 24-hour limit still ends it, and its claim then ends as A4's *Ended sessions* says |

### Continuation 4: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestSessionEndersDeclareClaimEvents` (`internal/api`): every spec that declares `session.ended` declares both claim events, and the set of such specs is pinned | Against the previous `register.go` (overlay `3-work/b1/ov/oldevents.json`): "auth.logout: may end a session, but does not declare claim.revoked", and so for each of the nine | Keep |
| `TestSweepSparesHolders` (`internal/claim`): a holder unseen 31 minutes with a 60-minute lease keeps its session and claim while a session with no claim ends; once the lease has run out the sweep ends the session and the claim expires | `sweep_spares_holders` off: "a holder unseen 31 minutes with 29 left on its lease: session open false, claim revoked", both engines | Keep |

### Continuation 4: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `api`, `identity`, `claim`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No drift; `api/openapi.json` changed (ten operations' events), `schema.d.ts` did not |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `claim` (15 s), `identity` (99 s), `tools/openapi` (0.3 s), `tools/namescan` (10 s) pass; `api` (3.7 s) passes with `-skip '^TestNoSchemaLinkInResponses$'` (B1-T5) after B1-T10's fix |
| `internal/claim/guardcases.txt`, the new case with `-tags guardtest` | Fails as expected on both engines |

No web file and no `schema.d.ts` changed, so no typecheck, Vitest or web build was owed. The premise note's nine callers are ten (B1-T10).

### Continuation 4: R90 triage

- **B1-T10, a product defect in the contract, found by this lane's test.** `TestSessionEndersDeclareClaimEvents`'s first run named a tenth operation that ends sessions: `agent.update`, whose disabling ends the agent's sessions through identity's `applyUpdate` (`internal/identity/person.go:280`, shared with `person.update`). It declares the claim events in 213bc0c0.
- **B1-T11, environment.** The first load wait gave up at a one-minute load of 87.9 with no build of ours running; the second passed at 15.4. No run was affected.

### Continuation 4: plan gaps

- **B1-G17, the sweep reads claim rows.** `dueReason` reads the `claim` table by SQL (active, its lease running) rather than through a second hook beside `identity.UseClaimEnder`, so the fixed interfaces stay as they are; the edge is a table read, not an import.
- **B1-G18, runs and idle limits need a durable stop.** A4's "after a stop at the 8-hour limit, the same agent may start a new run only after someone else's substantive change", even a day later, needs the stop on the record: a refused renewal changes no row now. The next lane adds `idle_stop` and `idle_stopped_at` to `claim` (migration 11004), which B3's *Check* row for the stop can also read.
- **B1-G19, substantive changes as rows hold them.** The runs' "nobody else's substantive change" and the 8-hour clock read the ticket's entry into its state (its actor from the event at `state_entered_seq`), its summary's newest edit and its evidence and hand-off entries. Ticked items (B3's `internal/item`) and commits on a linked pull request (the GitHub step) are not read yet.
- **B1-G8, not built yet** (the next lane, from `STATUS.md`): runs and idle limits; `Require` and the ledger; `handoff.write`'s `release` and `park`; `wait`'s last close and `Unblocked`; `session.end`'s `abandon`; ruling 20's groups; holders in owed lists and the audience; `claim_required`'s rank; a person's move telling the holder; `claim.take`'s `move_to`; the CLI's claim commands; `timings` in config.

### Continuation 5: commits

The premise note is at the top of this section. Continuation 5 stopped at a usage limit after b9c22424; continuation 6 recorded it from the red runs it left in `3-work/b1/c5/` and a rerun of its tests.

| Commit | What |
|---|---|
| 009ea31f | The continuation's premise note and plan |
| b9c22424 | Runs and idle limits (A4, I8). Migration 11004 adds `idle_stop` and `idle_stopped_at` to `claim` (B1-G18). `ticket.SubstantiveChanges` lists a ticket's substantive changes after a time with their actors (B1-G19). A claim (`claim.take`, `claim.takeover`, a takeover that found no live claim) continues the ticket's previous claim's run when that claim was the same agent's, ended within `run_gap` and nobody else changed the ticket since; a run past either limit, or the agent's stop at the 8-hour limit with no one else's change since, answers `409 idle`. `claim.renew` fails a ticket with `idle` past the 2-hour clock or the 8-hour clock and records the stop. `healthOf`'s idle flag reads the run's clock (B1-G9). `timings` saves; `run_gap` is never shorter than the idle limit |

### Continuation 5: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestIdleRules` (`internal/claim`): A4's fake-clock script as written, up to its *Check* row | `idle_progress` off: "the quiet claim's renewal at minute 120: Renewed [PA-1], want idle true"; `idle_no_change` off: "the busy claim's renewal at minute 480: Renewed [PA-2], want idle true"; `run_continues` off: the re-claim after the stop answers 200; each on both engines (`c5/red-*.log`, `red-pg.log`). Against `healthOf` reading `taken_at` (overlay `c5/end_nohealth.go`): the sibling's takeover answers `claim_held`, want `idle`; against a stop left unrecorded (`c5/run_nostop.go`): the agent's claim a day later answers 200; SQLite | Keep |
| `TestClaimsConfigSaves` (`internal/workspace`), replacing `TestClaimsConfigRefusedUntilBuilt`'s `timings` case | Against `ClaimsNotBuilt` refusing `timings` (`c5/claims_old.go`, `validate_old.go`): "config.validate with timings: Valid false, claims_not_built"; SQLite | Keep |

`TestIdleRules`' last line, the stop in `lead`'s *Check* list, is B3's, reading `idle_stop`.

### Continuation 5: checks

Run by continuation 6 at b9c22424 after a load wait (15.9).

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `claim`, `ticket`, `workflow`, `workspace`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No drift |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `claim` (49 s), `workflow` (0.6 s), `workspace` (71 s), `store` (40 s), `store/migrations` (12 s), `ticket` (239 s), `tools/namescan` (16 s) pass |

No web file and no `schema.d.ts` changed, so no typecheck, Vitest or web build was owed.

### Continuation 6: commits

| Commit | What |
|---|---|
| 4ad958e1 | The continuation's premise note and continuation 5's record |

Stage 8 and the lease were written and built, then taken back out of the shared tree uncommitted (B1-G21): the patch and its new file are kept in the lane's scratch for the next lane.

### Continuation 6: R90 triage

- **B1-T12, a plan gap, found by a probe run.** With the lease in force (`claim.Require` at stage 8 in `ticket.update`'s fields, `ticket.transition`, `summary.update` and `handoff.write`; `requires_claim` at stage 10), more than 30 existing tests fail on SQLite in seven packages: `workflow`, `ticket`, `claim`, `wait`, `item`, `decision` and `apitest` (for example `TestRequiredFieldsAllReportedAtOnce`, `TestReadyForMe`, `TestReleaseAndPark`, `TestUnverifiedDoneBlocks`, `TestReclassifyMovesBlockingWaits`, `TestUpgradeFromSlice1World`). Each has an agent session write a summary or move a ticket into or out of an active state without claiming it, which the lease now refuses as the design says (4.1, I15). `item` is B3's and `decision` is neither builder's, so the tree was left as committed rather than red for B3.

### Continuation 6: plan gaps

- **B1-G20, `claim_required`'s `fix_call`.** The plan's `fix_call` is `claim.take` with `move_to`, which answers 500 until `move_to` is built (`internal/claim/take.go:56`). The patch's `fix_call` is a plain `claim.take`, its fix "Claim the ticket with claim.take, then resend the move", until `move_to` is built.
- **B1-G21, who makes earlier tests claim first.** R85d gives the earlier demos and specs to the integration lane; the plan does not say who changes the earlier Go tests the lease now refuses, in packages B1 does not own. A ruling is needed before the lease is committed: B1 edits them all, test setup only (each agent claims before it writes); or each owner does; or a test-only helper claims for an agent's write.
- **B1-G8, not built yet:** as continuation 4 lists it, less runs and idle limits and `timings`.

### Continuation 7: commits

| Commit | What |
|---|---|
| 32777a25 | The continuation's premise note |
| 0a01e358 | `claim.take`'s `move_to` (F2, B1-G20): `ticket.Move` runs `ticket.transition`'s handler as a part of the command (`internal/ticket/move.go`), after the claim is inserted, so a refused move takes the claim back with it; an agent sends `expected_version` (428 `version_required` without it), a person may leave it out and the move is made from the version read under the lock; `expected_version` alone is 400 `validation_failed`; the move needs the `write` scope through `core.Cmd.NeedScope`, which shares `scopeRefusal` with stage 2a; refusals name `move_to`; the acknowledgement's `ticket_version` and `event_seq` are the move's. `claim.take` declares the move's refusals and events; OpenAPI and `schema.d.ts` regenerated |
| 6821e9a0 | This record, to B1-G23 |
| b59dab14 | `Cmd.NeedScope` marks its refusal through `Cmd.Refuse`, so the security-event stream records a refused `move_to`'s `scope_missing` as it records stage 2a's (found by the lane's self-review of 0a01e358) |

The lease stays outside the tree (B1-G21): `3-work/b1/c7/step2-lease.patch` with `c7/lease.go`, the same as continuation 6's, applying cleanly on 0a01e358.

### Continuation 7: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestClaimTakeMoveTo` (`internal/claim/claim_test.go`): 428 without a version, 400 for `expected_version` alone, 409 `version_conflict`, 422 `transition_not_allowed` naming `move_to`, 403 `scope_missing` for a `read`+`claim` token, none of them leaving a claim or a move; then the move with the claim (ticket at version 2 in `ready`, one active claim), a claim-only token's plain claim, a person's move without a version | Against 193b3ac0's `take.go`: fails at its first call, 500 `internal` "claim.take's move_to and expected_version are declared, but not built yet", want 428 (`3-work/b1/c7/red-moveto.log`) | Keep; it replaces `TestClaimTake`'s 500 pin |
| `TestClaimTakeMoveTo`'s count of the recorded `scope_missing` (b59dab14), after `secevent.flush` | With `NeedScope` returning the refusal unmarked: "recorded 0 scope_missing refusals of claim.take, want 1" on SQLite (`3-work/b1/c7/red-secrecord.log`) | Keep, inside the same test |

### Continuation 7: checks

After a load wait (5.7).

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `claim`, `core`, `ticket`, `api`; `gofmt -l internal/` | Clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No drift |
| `npm run typecheck` (`schema.d.ts` changed) | Clean |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines, `api` with `-skip '^TestNoSchemaLinkInResponses$'` (B1-T5) | `claim` (25 s), `core` (100 s), `ticket` (214 s), `api` (3 s) pass, 216 s in all |
| At b59dab14, the same on both engines | `claim` (10 s) passes; `core` (84 s) passed on both engines with the change, in a run whose `claim` failed before the test's flush was added |
| `npx vitest run --maxWorkers=2` (`schema.d.ts` changed) | 87 files, 780 tests pass, 11 s |
| `npm run build` with its bundle check | Built; 8 files, no inline script or style, the upright fonts 131,868 bytes within 250,000 |
| `go test ./tools/namescan/` | Passes |

### Continuation 7: R90 triage

- **B1-T13, a plan gap, measured (B1-T12's count).** With the lease patch applied at 193b3ac0, one `go test -v` run of the seven packages on SQLite (`3-work/b1/c7/probe.log`): 78 tests fail, every one with `claim_required` (90 refusal lines) but one `not_holder`, and none with a 500, so no harness lacks `ticket.UseClaims`. By package: `workflow` 10, `ticket` 24, `claim` 1, `wait` 14 and `apitest` 2, all B1's; `item` 13 (B3's); `decision` 14 (no builder's). In `item` and `decision` the claimless moves go through each package's own `world.move` (`internal/item/helpers_test.go:66` and `:93`, `internal/decision/helpers_test.go:77`), so each needs about one claim-first line there.
- **B1-T14, a product defect, fixed at b59dab14.** 0a01e358's `NeedScope` returned its `scope_missing` unmarked, so the security-event stream, which records only the refusals core or `Cmd.Refuse` made (`internal/core/stages.go`, `recordRefusal`), missed a claim-only token's refused `move_to`. The first count read before `secevent.flush` and found 0 with the fix too; the test now flushes first, as `internal/decision/followup_test.go` does.
- **B1-T15, tooling (the lane's own command).** The first Vitest run exited at once: `--minWorkers` is not an option of this Vitest. Rerun with `--maxWorkers=2` alone: green.

### Continuation 7: plan gaps

- **B1-G21, still open, now measured (B1-T13).** The lease cannot land while 27 tests in `item` and `decision` would turn red in a tree B3 is working in. The proposal: one test helper in `apitest` that takes the claim for an agent client (a re-claim records nothing), called from each package's move and summary helpers; B1 makes the 51 in its own packages pass, and the ruling says who adds the line in `item`'s and `decision`'s helpers.
- **B1-G22, `expected_version` without `move_to`.** Appendix A says only that an agent's `move_to` needs it (`docs/phase-1/api-reference.md:56`). Alone it would move nothing, so it is refused 400 `validation_failed` rather than ignored.
- **B1-G23, `review.submit`'s entry.** Plan ruling 5 has `review_by_other` read "a `review` entry and its findings", and no entry type `review` exists (`internal/api/entry.go:231`). Built next as a type only Baton writes, refused to `entry.append` with `reserved_entry_type` as `decision` is, its findings as `finding` entries numbered as any.

### Continuation 8: commits

| Commit | What |
|---|---|
| 4bcf663f | The continuation's premise note |
| 6eb3a719 | `review.submit` (B1-G23): a `review` entry with the verdict and body, and each finding a `finding` entry numbered after the ticket's findings, `fields.target` naming the review, in one command; `review.submitted` for the review, `entry.appended` for each finding; the acknowledgement R200's (CM3-G8). `entry.append` refuses type `review` (422 `reserved_entry_type`), `entry.set_state` never moves one, a correction leaves it current; `entry.get` reads its `verdict`; `entry.list` filters by it. Declares `too_large`, `required_fields_missing`, `invalid_reference`; OpenAPI and `schema.d.ts` regenerated |
| f747021f | Ruling 20's groups in `ready_for=me` and the digest's ready part: the tickets the caller's session holds ("held by this session; resume it first"), then active work nobody holds (assigned, handed off, or parked in the caller's role with its wait closed: "wait closed, parked by role"), then 2d's ready work; a ticket another session holds is in no group |
| f25b306d | `claim.Audience`: the actor of each named ticket's live claim joins the event's audience beside the assignees (ruling 7, R109g #5), so `addressed_to=me` reaches the holder, and stops when the claim ends |

### Continuation 8: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestReviewSubmit` (`internal/entry/review_submit_test.go`) | Before the handler was bound: 500 "review.submit is declared, but its handler is not built yet" (`3-work/b1/c8/red-review.log`) | Keep |
| `TestReadyForMeGroups` (`internal/claim/ready_test.go`) | `internal/ticket/ready.go` at 6eb3a719 through an overlay: both agents list `PA-4: active, no open wait, last hand-off's role implementer`, then the three ready tickets, the held ones among them (`c8/red-ready.log`) | Keep |
| `TestHolderInAudience` (`internal/claim/audience_test.go`) | `internal/claim/claim.go` at f747021f through an overlay: "the holder is addressed 0 notes on its ticket, want 1" (`c8/red-audience.log`) | Keep |

### Continuation 8: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `entry`, `api`, `ticket`, `claim`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`; `scripts/check-api-drift.sh`; `npm run typecheck` | Written; no drift; clean |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `entry`, `api` (without `TestNoSchemaLinkInResponses`, B1-T5), `tools/openapi` pass; `claim`, `ticket` (243 s), `digest`, `item` pass; `apitest` (103 s), `cli` pass; after f25b306d `claim`, `feed`, `needs`, `notice`, `digest`, `wait` pass, and `app` passes but `TestImportGraph` (B1-T16) |
| `go test ./tools/namescan/` | Pass |
| After `entry.append`'s summary names both reserved types: `gen-api.sh`, drift, typecheck; `vitest run --maxWorkers=2`; `npm run build` with the bundle check | No drift; clean; 87 files, 780 tests pass; 8 files, fonts 131,868 of 250,000 bytes |
| Not rerun after f25b306d | `ticket`, `identity`, `apitest`, `entry`: the audience now reads each named ticket's live claim on every event; left to the next lane's runs |

### Continuation 8: R90 triage

- **B1-T16, a plan gap, known (B1-T4, B1-T7).** `app`'s `TestImportGraph` fails only on `internal/restart` and `internal/view`, B3's new packages, which R207 has B3 place in the fixed graph (B3-G3, B3-G17) after B1.

### Continuation 8: plan gaps

- **B1-G21, still open and blocking.** The lease, `requires_claim`, `review_by_other` and the ledger's emptying wait on it; the patch (`3-work/b1/c7/step2-lease.patch`) still applies at f25b306d. `review_by_other` reads the review entries 6eb3a719 writes.
- **B1-G24, a review's findings.** Each finding's severity is the contract's enum and is checked against the config's severities, as `entry.append` checks a finding's (422 `invalid_reference`); a review's finding has no `at`, and severity is optional, as `ReviewFinding` declares. Its `fields.target`, naming the review, is a member `entry.append` does not take for a finding, so only `review.submit` writes that shape. `review.submit` does not resolve attachments its body or findings cite (ruling 34), as `entry.append` does; the next lane adds `ticket.ResolveRefs` for each entry.
- **B1-G25, a review entry never moves.** A correction of one lists against it and leaves it current, as a hand-off's does; a reviewer changes a verdict by submitting a new review.
- **B1-G26, ruling 20's second group keeps 2d's reasons.** Unheld active tickets keep their assignees (ruling 7), so "assigned to me" and the hand-off's role stay beside the parked role, which reads first, since a park follows a hand-off. The first group, like the others, leaves out a held ticket with an open wait (R180). `ticket` reads live claims by SQL (`heldTickets`), as B1-G17 does, since it cannot import `claim`.
- **B1-G8, not built yet:** holders in owed lists (`wait.UseHolder`); `board.get`'s agents and rows' `holder` and `lease`; `session.start`'s notices hook (B1-G3); the CLI's claim commands and `baton session start --rotate`; `handoff.write`'s `release` and `park`, `wait`'s `Unblocked` and `session.end`'s `abandon`; `takeover_resume_seen` (B1-G12); a person's move telling the holder; and, with the lease, `Require`, `claim_required`'s rank and the ledger.

### Continuation 9: commits

| Commit | What |
|---|---|
| 3b289bc4 | The continuation's premise note |
| 0d7f0f0a | Holders in owed lists (R109g #5): a ticket wait whose target has a live claim is owed by the holder in place of the assignees, read through `wait.Holder()` at the engine's time (a context without a clock is refused, as `claim.Live` refuses it), so `wait.list`, `wait.get`, the view, the refusals, `owed.list`'s Unblock rows and the board's `owed_by_me` name the holder; once the claim ends, the assignees again. Guard `owed_by_holder` |
| 0058f8d9 | R200's values filled (CM3-G1, CM3-G2): `ticket.list`'s rows carry `holder` (`me` when the caller's session holds it, else `other`) and `lease` (`not_renewing` once two thirds of the lease passed since the last renewal, as `claim`'s health reads it), except `ready_for=me`'s rows (ruling 20); `board.get`'s cards carry the holder line and the lease ring (`CardHolder`); its Agents strip lists each agent holding claims by handle with its count, its `limits.agents` limit and when it was last seen, at most 20, then `agents_count`. `ticket` reads the live claims in one query (`internal/ticket/holders.go`), as `heldTickets` does |

### Continuation 9: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestOwedByHolder` (`internal/claim/owed_test.go`) | `internal/wait/owing.go` and `holder.go` at 3b289bc4 through an overlay: "while impl-1 holds its target the wait is owed by \"lead\", want the holder", the holder's owed list misses it, the assignee's still has it (`3-work/b1/c9/red-owed.log`); with `owed_by_holder` off, red on both engines (`c9/guard-owed.log`) | Keep |
| `TestHoldersOnBoardAndList` (`internal/claim/board_test.go`) | `internal/ticket/board.go` and `read.go` at 0d7f0f0a through an overlay: rows without `holder`, a card without its holder, an empty Agents strip (`c9/red-board.log`) | Keep |

### Continuation 9: checks

| Check | Result |
|---|---|
| Owed after f25b306d: `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines | `ticket` (460 s), `identity` (487 s), `apitest` (247 s), `entry` (159 s) pass (`c9/owed.log`) |
| After 0d7f0f0a, both engines | `wait` (106 s), `claim` (88 s), `needs` (72 s), `digest` (30 s) pass (`c9/test-owed.log`) |
| After 0058f8d9, both engines | `ticket` (432 s), `claim` (103 s), `apitest` (288 s) pass (`c9/test-board.log`) |
| `go build ./...`; `go vet` of `wait`, `ticket`, `claim`; `gofmt -l` | Clean |
| `go test ./tools/namescan/ ./tools/checknames/` | Pass |
| Typecheck, Vitest, the web build | Not run: no change to `schema.d.ts` or `web/` |

### Continuation 9: R90 triage

No failures. B1-T16 (`app`'s `TestImportGraph` on B3's `view` and `restart`) stands as continuation 8 recorded it; `app` was not rerun.

### Continuation 9: plan gaps

- **B1-G21, still open and blocking (fourth continuation).** The ruling needed: (a) a test helper in `internal/apitest` that takes the claim for an agent client before its write (a re-claim records nothing); (b) B1 makes the 51 failing tests in its own packages (`workflow`, `ticket`, `claim`, `wait`, `apitest`) claim first; (c) who adds the one claim-first line in `item`'s (`helpers_test.go:66`, `:93`) and `decision`'s (`helpers_test.go:77`) move helpers: B1 by R207's leave, or B3 and the integration lane. Until then the lease, `requires_claim`, `Require`, `claim_required`'s rank before `items_unsettled`, `review_by_other`, the emptied ledger and claim-based WIP stay in `3-work/b1/c7/step2-lease.patch`.
- **B1-G27, the `holder` item owner (ruling 19's `ticket:holder`).** The owner patterns are `internal/api/item.go:58`, `:111` and `:171` (B1's), but who an item is owed by and `owner=me` are read in `item` (B3's). The patterns stay as they are until `item` resolves `ticket:holder` through `wait.Holder()`, so the form is never accepted and then ignored (R173). One commit by whoever R207 names, with both sides and a test.
- **B1-G28, the README's claim command.** The plan's README line (`baton call claim.take PA-7 --ttl-s 900 --move-to in-progress`) is not `baton call`'s form, which takes path parameters as `name=value` and the body as JSON: `baton call claim.take key=PA-7 --body '{"ttl_s":900,"move_to":"in-progress"}'` reaches every claim operation now. Whether the CLI gains dedicated claim commands with flags is for the coordinator; the integration lane's README uses the form that exists.
- **B1-G8, not built yet:** `session.start`'s notices hook (B1-G3); `baton session start --rotate` in A3's order (start the new session, resume its claims with `resume: true` takeovers, end the old one, holding both tokens; `--replace` refuses while the held session holds claims; `docs/phase-2/slice-1-plan.md:299`); `handoff.write`'s `release` and `park`, `wait`'s `Unblocked` and `session.end`'s `abandon` (they overlap the lease patch's `handoff.go`); `takeover_resume_seen` (B1-G12); a person's move on a held ticket telling the holder; the cards' claim flags (`stale`, `unheld`, `stranded`, `idle`, `parked`), `idle_since`, `stale_since` and `self_reviewed`; and, with the lease, the items B1-G21 names.

### Continuation 10: commits

| Commit | What |
|---|---|
| 7bc8c0a6 | The continuation's premise note |
| ee346e98 | `ticket.list`'s `claimed_by=` (plan section 2): the tickets whose live claim the handle holds, `me` for the caller's actor; the claim is live by the one condition `liveClaims` also reads (`internal/ticket/holders.go`), so a claim whose lease ran out or whose session ended lists nowhere; an unknown handle lists nothing; the cursor's print carries the filter. Guard `claimed_by`. `TestSlice3ParametersRefusedUntilBuilt` no longer lists it |

### Continuation 10: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestClaimedBy` (`internal/claim/claimedby_test.go`) | With `claimed_by` off (`BATON_GUARD_OFF`, `-tags guardtest`), both engines: every case lists all three tickets (`3-work/b1/c10/red-claimedby.log`) | Keep |

### Continuation 10: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `ticket`, `claim`; `gofmt -l` | Clean |
| `scripts/with-postgres.sh go test -count=1` (`BATON_REQUIRE_PG=1`), both engines, with the rotation still in the tree (`c10/test1.log`) | `claim` passes; `ticket` passes but `TestSlice3ParametersRefusedUntilBuilt`, which still listed `claimed_by` as not built; `cli` and `apitest` failed on the rotation, since set aside (below) |
| After the not-built test's fix, both engines | `TestSlice3ParametersRefusedUntilBuilt` passes (`c10/test2.log`) |
| Typecheck, Vitest, the web build | Not run: no change to `schema.d.ts` or `web/` |

### Continuation 10: R90 triage

- **B1-T17, a plan gap: the snapshot's claims block is never filled.** `baton session start --rotate` was built and its real-server test (`TestSessionRotateKeepsClaims`) found nothing to resume, on both engines: no code writes `snapshot.get`'s `claim` (`api.SnapshotClaim`, `api.ClaimBrief`; nothing outside `internal/api` names either), so `claim.active` is always null, and the claim's id and version a `resume: true` takeover names cannot be read. The rotation and `--replace`'s refusal while the held session holds claims are set aside whole in `3-work/b1/c10/rotate.patch` (it applies at ee346e98), with three `cli` tests that its `--replace` check turned red against the fake server (`TestSessionStartRefusesALiveHeldSession`, `TestEnrollRefusesALiveHeldSession`, `TestSuccessNotBatonsKeepsTheSession`: the check's extra `ticket.list` request), for the next lane to finish after the snapshot's claims block.
- The load stayed between 68 and 157 through two nine-minute waits before the first run; the runs began under 16.

### Continuation 10: plan gaps

- **B1-G21, still open and blocking (fifth continuation).** As continuation 9 put it: the `apitest` helper that claims first, B1's 51 tests, and who adds the one line in `item`'s and `decision`'s move helpers.
- **B1-G29, the snapshot's claims block (B1-T17).** Appendix C1's claims row: the live and the last claim, the 3 newest progress notes, the work pointer, `checkpoint_age_s` and `handoff_since_claim`, all declared and none filled. B1 builds it next; the rotation needs it.
- **B1-G30, a rotation that cannot resume a claim.** The patch ends the held session after the takeovers in every case, so that no session token is left live with no local record, and a claim not resumed is revoked with it; the command names it and exits non-zero. Once `session.end` refuses `handoff_required` while a claim on an active ticket is held, that end needs `abandon: true` for those claims, or another rule; for the coordinator. A resumed claim takes the default 900-second lease, since `ClaimBrief` carries no lease.
- **B1-G31, `flag=` and time-based `changed_since=`.** `ticket.list` still refuses both as not built (`internal/ticket/read.go:224`); B1-G8's lists did not name them.
- **B1-G8, not built yet:** the snapshot's claims block (B1-G29), then the rotation from `c10/rotate.patch`; `session.start`'s notices hook (B1-G3); `takeover_resume_seen` (B1-G12); a person's move on a held ticket telling the holder; the cards' claim flags, `idle_since`, `stale_since` and `self_reviewed`; `flag=` and `changed_since=` (B1-G31); `handoff.write`'s `release` and `park`, `wait`'s `Unblocked` and `session.end`'s `abandon`; and, with the lease, the items B1-G21 names.

### Continuation 12: commits

Continuation 11 stopped mid-step with only its premise note committed; its step 1 was in the tree, uncommitted, and is committed here with a test added.

| Commit | What |
|---|---|
| 20fa053c | Continuation 11's premise note |
| 791a5a24 | This continuation's premise note |
| 746e574e | `snapshot.get`'s claims block (B1-G29, appendix C1's claims row), read by SQL in `ticket` (`internal/ticket/snapshotclaims.go`): the live claim and the one before it, or with none live the newest; a claim still active but dead shown in the state the reaper records (expired at its expiry, or revoked when its session closed first, ended by `system`); the 3 newest progress notes across both, newest first; the newest work pointer; under the live claim, the newest hand-off its session wrote since taking it as the checkpoint (`handoff_since_claim`, `checkpoint_age_s`), and the flags `idle`, `checkpoint_behind` (progress 30 minutes past the checkpoint), `forced`, `resumed`; the end reason cut to 120 characters. The block stands in the reserve: the floor is measured with the 2,350-byte reserve in the block's place, and `fitClaims` cuts the block at the floor or whenever it passes the reserve, first its free text to its Latin size (moved from the test into `ticket`), then, if it still passes, the notes from 3 to 2 and the end reasons to 60 bytes, the same Latin measure. Guard `snapshot_claims` |
| 903f288d | `baton session start --rotate` (from `3-work/b1/c10/rotate.patch`), in A3's order: the new session starts and is stored, the held session's live claims are read under the new token (`claimed_by=me`, then `snapshot.get`'s live claim, kept where its session is the held one), each is resumed with a `resume: true` takeover, then the held session ends. `session start --replace` and `enroll --replace` read the held session's claims under its own token and refuse while it holds any, naming `--rotate`; a read refused leaves the end tried as before. Three `cli` tests expect that read first (`heldList`, `afterHeldList`). Guard `cli_replace_claims` |
| d65649ab | `takeover_resume_seen` (B1-G12, in part): a session that renews a claim taken over from it is refused `claim_lost` as before, and the `resume: true` takeover that replaced its claim is marked `forced`, as the snapshot's flags read it. Any other write under the old token is checked where a write requires the claim (`Require`, with the lease, B1-G21) |

### Continuation 12: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestSnapshotClaims` (`internal/claim/snapshot_test.go`) | With `snapshot_claims` off, both engines: the live claim is nil (`3-work/b1/c11-red-snap.log`) | Keep |
| `TestFitClaimsOverrun` (`internal/ticket/size3_internal_test.go`) | With `fitClaims`'s second stage switched off by hand: 3 notes and a 120-byte end reason (`c12-red-overrun.log`); restored before the commit | Keep |
| `TestSnapshotClaimsLine`'s full-block clause (`internal/ticket/size2d_internal_test.go`) | With `snapshot_latin_cut` off: all 321 answers pass the floor or lose the block (`c11-red-latin.log`) | Keep (merged into the existing test) |
| `TestSessionRotateKeepsClaims` (`internal/apitest/rotate_test.go`) | The test alone before the patch: `--replace` exits 0 while the held session holds claims; `baton session start --rotate` answers "unknown flag: --rotate" (`c12-red-rotate.log`); with `cli_replace_claims` off, both engines: `--replace` exits 0 (`c12-red-replace.log`) | Keep |
| `TestTakeoverOrder`'s seen-again case (`internal/claim/end_test.go`) | With `takeover_resume_seen` off, both engines: the resume is not flagged forced (`c12-red-resumeseen.log`) | Keep (merged into the existing test) |

### Continuation 12: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `ticket`, `claim`, `cli`, `apitest`; `gofmt -l` | Clean |
| `ticket` and `claim` whole, both engines (`c12-test1.log`) | Pass |
| `cli` and `apitest` whole, both engines, after the rotation (`c12-test2.log`, then `c12-test3.log` for `cli`) | `apitest` passes; `cli` failed in two more request-order expectations (below), then passes |
| `claim` whole, both engines, after `takeover_resume_seen` (`c12-test4.log`) | Pass |
| Typecheck, Vitest, the web build | Not run: no change to `schema.d.ts` or `web/` |

### Continuation 12: R90 triage

- **Product defect, mine, fixed before its commit:** `resumeSeen`'s first form wrote `forced = 1` into a boolean column; PostgreSQL refused it (500 on `claim.renew`), SQLite took it. It now binds Go booleans, as `insert` does (`c12-test4.log`, first run).
- **Tooling, the tests' expectations:** after the rotation, six request-order checks in `internal/cli/configdir_test.go` and `edge_test.go` did not expect `--replace`'s read of the held session's tickets; they now expect it first. Three of them answer every request with a refusal, which the read survives, so the end is still tried, as before the patch.
- The load stayed under 16 at each wait.

### Continuation 12: plan gaps

- **B1-G21, still open and blocking (sixth continuation).** As continuation 9 put it: the `apitest` helper that claims first, B1's 51 tests, and who adds the one line in `item`'s and `decision`'s move helpers.
- **B1-G12, the rest:** a write other than a renewal under the replaced session's token flags the resume forced only once `Require` checks the claim (with the lease). The flag changes no version and writes no event, so a board open at the time shows it on its next read.
- **B1-G3, still for the coordinator:** `session.start`'s notices need a hook `identity` reads, wired by `app`; R207's B3-G10 covers session-token replies, not `session.start`, which the connection token makes.
- **B1-G8, not built yet:** a person's move on a held ticket telling the holder; the cards' claim flags, `idle_since`, `stale_since` and `self_reviewed`; `flag=` and `changed_since=` (B1-G31); `handoff.write`'s `release` and `park`, `wait`'s `Unblocked` and `session.end`'s `abandon`; and, with the lease, the items B1-G21 names.

### Continuation 13: commits

| Commit | What |
|---|---|
| 4fbf0ce8 | This continuation's premise note |
| 852a7ad7 | A person's move of a ticket another actor holds, out of the active states into a state not done or closed, ends that claim (`ticket-3.html`'s move on a held ticket): released with end reason `moved`, its `claim.released` naming the holder's session and the state (`moved_to`). The mover's own claim is kept, as an agent's is on its own move; a dead claim is left to the reaper. `ticket` reaches it through the claim source's optional `ClaimMoveEnder`, beside the fixed `ClaimSource`, which is unchanged. Guard `move_ends_claim` |
| c6b6202d | `board.get`'s cards carry ruling 21's flags, read by SQL in `ticket` (`internal/ticket/claimflags.go`) for tickets in active and review states: `stale` with `stale_since` (no substantive change, as `SettledSince` counts one, for `stale_active_s`, or `stale_review_s` in review; never while parked), `unheld` (active, no live claim, no open wait), `stranded` in its place (the last claim expired, revoked or dead, with no hand-off since it began), `idle` with `idle_since` (an agent's run quiet for half the idle limit, or stopped at one, as `healthOf` judges it), `parked` (no live claim, a wait open, the last claim released parked). `ticket.list`'s `flag=` lists the tickets with one; `changed_since=` is still refused as not built. Guard `claim_flags` |

### Continuation 13: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestPersonMoveEndsClaim` (`internal/claim/move_test.go`): the holder's claim released `moved` with `moved_to` and its session, its next renewal failed; a person's own claim kept | With `move_ends_claim` off, both engines: no `claim.released`, the claim still active (`3-work/b1/c13-red-move.log`) | Keep |
| `TestClaimFlags` (`internal/claim/flags_test.go`): idle (dated), stranded, unheld and parked an hour on, each alone; `flag=` for each and none stale; a day later the unheld ticket stale, dated, and the parked one not | With `claim_flags` off, both engines: every card's flags empty, `flag=` lists nothing (`c13-red-flags.log`) | Keep |
| `TestSlice3ParametersRefusedUntilBuilt` (`internal/ticket/notbuilt_test.go`) | `flag=` left out, now built; `changed_since=` still refused | Keep (changed) |

### Continuation 13: checks

| Check | Result |
|---|---|
| `apitest` whole, both engines, after d65649ab (`c13-test1.log`) | Pass |
| `go build ./...`; `go vet` of `claim`, `ticket`; `gofmt -l` | Clean |
| `claim`, `ticket`, `apitest` whole, both engines, after 852a7ad7 (`c13-test2.log`) and after c6b6202d (`c13-test3.log`) | Pass |
| `go test ./tools/namescan/` | Pass |
| `git apply --check 3-work/b1/c7/step2-lease.patch` after each commit | Applies |
| Typecheck, Vitest, the web build | Not run: no change to `api`, `schema.d.ts` or `web/` |

### Continuation 13: R90 triage

No failures in the runs above. Two compile errors in the new test before its first run (a helper local to another test, the fake clock's `NowMs`) were mine and fixed before any run. The load stayed under 16 at each wait.

### Continuation 13: plan gaps

- **B1-G32, the holder is told (B3's `notice`).** A person's move now ends the claim and records `claim.released` with `moved_to` and the holder's `session`; `notice.For` (`internal/notice/notice.go:139`) reads only taken over, broken, revoked and expired, so the holder hears nothing until it renews (`claim_lost`). The same holds for a close's release (`ticket_closed: true`). A move by a person that stays within the active states keeps the claim and records only `ticket.transitioned`, which `notice` would read against the session's held tickets. One B3 commit, with a test.
- **B1-G33, a person's own claim on a move.** `EndOnMove` keeps the mover's own claim (a person's claim taken on the web), as an agent's own move keeps its claim; the design's dialog speaks only of another's. Kept until the coordinator says otherwise.
- **B1-G21, still open and blocking (seventh continuation).** As continuation 9 put it. `self_reviewed` waits with `review_by_other`.
- **B1-G8, not built yet:** `changed_since=` (ruling 11: an RFC 3339 time resolved to `resolved_seq`, a future time refused); `handoff.write`'s `release` and `park` (through an optional claim-source interface, as `ClaimMoveEnder` is; the lease patch's `handoff.go` hunk is at `:103`), `wait`'s `Unblocked` and `session.end`'s `abandon`; and, with the lease, the items B1-G21 names.

### Continuation 14: commits

| Commit | What |
|---|---|
| 27ece4e3 | This continuation's premise note |
| 9d2c3ce3 | B1-T18: a `flag=` page's cursor carries its flag in the query's print, so the next page sent under another flag, or none, is refused as a cursor of other filters is |
| e21e577f | `ticket.list`'s `changed_since=` (ruling 11): an RFC 3339 time, resolved under the server's time to the first sequence number at or after it (`MIN(seq)` of the workspace's events at or after the time, read as of the scan's pin, so every page resolves alike; with none, the next sequence number), echoed as `resolved_seq`; the list holds the tickets changed at or after it. A time after the server's, a time not RFC 3339, and `changed_since` beside `changed_since_seq` are refused, `validation_failed` on `changed_since`. The cursor carries the time in its query's print. `TicketListOut.resolved_seq`; OpenAPI and the types regenerated. Guards `changed_since_time`, `changed_since_future` |
| 9e369416 | `handoff.write`'s `release` and `park`: the claim source's optional `ClaimReleaser` (beside `ClaimMoveEnder`; `ClaimSource` unchanged) gives a part that reads the writer's claim as the command loads, refuses as `claim.release` does (`not_holder`, `park_needs_wait`), the command's own hand-off being the one under the claim, and ends the claim after the move, unless the move closed the ticket and so ended it (`EndOnClose`). `handoff.write` declares `not_holder` and `park_needs_wait`; OpenAPI and the types regenerated. Guard `handoff_release` |

### Continuation 14: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestFlagCursor` (`internal/claim/flags_test.go`): a `flag=unheld` cursor refused under `flag=idle` and under none, accepted under `flag=unheld` | Before 9d2c3ce3's change, both engines: the cursor accepted under `flag=idle`, 200 (`3-work/b1/c14/red-flagcursor.log`) | Keep |
| `TestChangedSinceTime` (`internal/ticket/changedsince_test.go`): the tickets changed at and after the time, `resolved_seq` between them, two pages alike, a cursor under another time refused, an empty list resolving to the next sequence, three refusals | `changed_since_time` off, both engines: the ticket changed at the time left out; `changed_since_future` off: a future time answered 200 (`c14/red-changed_since_time.log`, `c14/red-changed_since_future.log`); before the change, 500 not built | Keep |
| `TestHandoffRelease` (`internal/claim/handoff_test.go`): release with no move and with a move to review, park refused without a wait and by another agent with nothing written, park with a wait, a person's release with a close | `handoff_release` off, both engines: no `claim.released`, the claims still active (`c14/red-handoff-release.log`); before the change, 500 not built | Keep |
| `TestSlice3ParametersRefusedUntilBuilt` (`internal/ticket/notbuilt_test.go`) | `changed_since`, `release` and `park` left out, now built; `since_seq` and `abandon` still refused | Keep (changed) |

### Continuation 14: checks

| Check | Result |
|---|---|
| `ticket`, `claim`, `apitest` whole, both engines, after e21e577f's change (`c14/test1.log`: 282 s, 86 s, 169 s) and after 9e369416's (`c14/test2.log`) | Pass |
| `go build ./...`; `go vet` of `ticket`, `claim`, `api`; `gofmt -l` | Clean |
| `go test` of `api` (skipping `TestNoSchemaLinkInResponses`, B1-T5), `tools/openapi`, `problem`, `registry`, `lint`, `tools/checknames`, `tools/namescan` | Pass |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No drift |
| The typecheck; Vitest with two workers (87 files, 780 tests); the web build with its bundle check, after each `api` change | Pass |
| `git apply --check 3-work/b1/c7/step2-lease.patch` after 9e369416 | Applies; the lease's `Require` touches no claim row, so the release's version read after the move stands |

### Continuation 14: R90 triage

- **Tooling, mine:** the first Vitest run passed `--minWorkers`, which this Vitest refuses; rerun with `--maxWorkers=2` alone, which passed.
- **Product defect, mine, fixed before commit:** `TestHandoffRelease`'s first run answered 500, `handoff.write` returning `not_holder` and `park_needs_wait` undeclared in its operation's errors; declared in `internal/api/register.go`.
- **Mine, fixed:** e21e577f was first committed with its imports out of `gofmt`'s order; amended before any other commit. The load stayed under 16 at each wait.

### Continuation 14: plan gaps

- **B1-G21, still open and blocking (eighth continuation).** No ruling after R209 on any branch.
- **B1-G34, `changed_since`'s resolution reads the event table by time.** No index on (workspace, `at`) exists and plan section 3 names none, so the resolution scans the workspace's events at or after the time; at the load test's sizes an index migration (from 11005) may be wanted. For the coordinator.
- **B1-G35, a release with a close.** `release` or `park` with a move into done or closed is accepted: the close ends the claim (`ticket_closed`), and the release asks no more of it, `park` included. Kept until the coordinator says otherwise.
- **B1-G8, not built yet:** `wait`'s `Unblocked` (`internal/claim/claim.go:58`) and `session.end`'s `abandon` with `handoff_required` (`TestEndsClaims`, `internal/claim/reap_test.go:119`); `snapshot.get`'s `since_seq`; and, with the lease, the items B1-G21 names.

### Continuation 15: commits

| Commit | What |
|---|---|
| 03a7e52f | This continuation's premise note |
| 52ebbde2 | `ticket.unblocked`: `closeWait` calls `wait`'s last-close hook when a close leaves the ticket with no open wait and the ticket's newest claim (by `taken_at`) ended `parked`, naming that claim's actor; a wait cancelled by the ticket's own close calls nothing. `claim.Unblocked` records `ticket.unblocked` on the ticket, its version unchanged (the ticket replay skips the type), payload `ticket`, `claim`, `parked_by`, `role`, addressed to the parking actor and the claim's acting role. The fifteen operations that close a wait declare it; OpenAPI regenerated. Guard `unblocked_ready` |

### Continuation 15: tests and their red runs

| Test | Red run | Grade |
|---|---|---|
| `TestParkAndUnblock` (`internal/claim/unblock_test.go`): a parked ticket on two ticket waits; the first target's close records nothing, the second's records one `ticket.unblocked` with its payload and audience; a ticket never parked, and a parked ticket closed as won't fix, record none | `unblocked_ready` off, both engines: 0 `ticket.unblocked` after the last close (`3-work/b1/c15/red-unblocked_ready.log`); before the change the hook had no caller, so the same | Keep |
| `TestWaitClosersDeclareUnblocked` (`internal/api/api_test.go`): an operation declares `ticket.unblocked` exactly when it declares a wait close, at least fifteen of them | Before the declarations, every closer lacked it (the rule written with them) | Keep |

### Continuation 15: checks

| Check | Result |
|---|---|
| `claim`, `wait`, `apitest`, `tools/openapi` whole, both engines, after 52ebbde2's change (`c15/test1.log`: 46 s, 49 s, 90 s); `api` skipping `TestNoSchemaLinkInResponses` (B1-T5) | Pass |
| `go build ./...`; `go vet` of `claim`, `wait`, `api`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No drift; `schema.d.ts` unchanged, so no web check was owed |
| `git apply --check` of the lease patch after 52ebbde2 | c7's failed on `claim.go`'s package comment; refreshed as `3-work/b1/c15/step2-lease.patch`, which applies |
| `decision` and `ticket` whole (their commands close waits) | Not run: the context cap came first; the next continuation runs them first |

### Continuation 15: R90 triage

- **Mine, fixed before commit:** `TestParkAndUnblock`'s first run closed ticket waits by hand, which `wait.close` refuses (`reserved_wait_kind`: a ticket wait closes when its target closes); the test closes the targets instead. The load stayed under 16 at each wait.

### Continuation 15: plan gaps

- **B1-G21, still open and blocking (ninth continuation).** No ruling after R209 on any branch.
- **B1-G36, who builds `snapshot.get`'s `since_seq`.** It is F6's, which plan section 10 gives B3, but `internal/ticket/snapshot.go` is B1's file and R207's list of files B3 edits after B1 does not name it. As written, neither lane builds it. For the coordinator.
- **B1-G37, `ticket.unblocked` read by notices.** The event is recorded and addressed; a notice for the parking actor is `notice.For`'s (B3's file), as B1-G32 is.
- **B1-G8, not built yet:** `session.end`'s `abandon` with `handoff_required`, and the CLI's `--abandon` (design in `3-work/b1/STATUS.md`); and, with the lease, the items B1-G21 names.

### Continuation 16: commits

| Commit | What |
|---|---|
| c80a26fc | This continuation's premise note |

The lease is not committed: the tool-call cap came while 18 of the 78 tests it turned red were still red, so the work is kept as a patch in the lane's scratch folder, with `STATUS.md` naming each remaining test and the next step, and the tree is clean.

### Continuation 16: tests and their red runs

None committed. The lease patch renames `TestPendingGuardsSlice2c` to `TestPendingGuardsSlice3` (in `workflow` and `ticket`), pinning the ledger at `[review_by_other]` until `review_by_other` is judged, and extends `TestItemsUnsettledBeforeBlocked` to show `claim_required` ranked between `handoff_required` and `items_unsettled`; both are graded when the lease commits.

### Continuation 16: checks

| Check | Result |
|---|---|
| `decision` and `ticket` whole, both engines, at b60376cd (continuation 15's `ticket.unblocked` closes waits in both): 237 s and 295 s | Pass |
| With the lease applied: `go build ./...`; `go vet` of the seven packages it touches | Clean |
| With the lease applied, before any test change, `workflow`, `claim`, `wait`, `apitest`, `item`, `decision`, `ticket` on SQLite | 78 tests fail, R210's total; the split by package was not counted |
| The same after the helper and the test changes | 18 fail; each is named in `STATUS.md` with its next step |

### Continuation 16: R90 triage

- **Product defect, found by the lease, fixed in the uncommitted patch:** `ticket`'s replay check reads a ticket's `updated_seq` as the last event naming it, but a claim's events and `ticket.unblocked` name the ticket without moving `updated_seq`. No earlier test ran the check after a claim, so six tests in `ticket`, `decision` and `wait` failed it once their agents claimed first. The check now leaves those events out.
- **Plan gap, in the helper:** a helper that claims before every agent move holds tickets that a real agent moves without a claim (backlog to ready). Three of `item`'s tests fail on it (`TestReadyForMe`, `TestBehindReasons`, `TestItemsUntouched`; B3's files, not edited). The next continuation makes the helper claim only when the write needs the claim (the ticket is active, or the move's edge requires the claim or enters an active state).
- The load stayed under 16 at each wait.

### Continuation 16: plan gaps

- **B1-G38, a claim and `updated_seq`.** A claim's take, renewals and end leave the ticket's `updated_seq`, so `ticket.list?changed_since_seq` and the board's last event never show a new holder; moving it on each renewal would put the heartbeat on every card. As built, a claim leaves it. For the coordinator.
- **B1-G39, one test outside the helpers.** `decision`'s `TestPendingGuardsSlice2b` pins the ledger's four names, so the emptied ledger changes its expectation (`internal/decision/workflow_test.go`), a test-only edit beyond R210's one line in `decision`'s helper. The lease commit includes it unless the coordinator rules otherwise.
- **B1-G40, `next_transitions` and the claim.** With `requires_claim` real, a target's `pending` no longer names it, and its `needs` does not either, so an agent reading `next_transitions` sees nothing it needs before a refusal. Proposed: `needs` lists `claim` when the claim binds the caller; the helper reads it.

### Continuation 17: commits

| Commit | What |
|---|---|
| cc5d8236 | This continuation's premise note |
| 6d2276e9 | The lease and `requires_claim` (R210's B1-G21): `Require` at stage 8 (`internal/claim/lease.go`) on an agent's summary, field and hand-off writes; `requires_claim` at stage 10, ranked between `handoff_required` and `items_unsettled`; the four writes declare `claim_required`, `not_holder`, `claim_lost` and `claim_expired` (OpenAPI and types regenerated); the ledger keeps `review_by_other` alone; the replay check leaves claim events and `ticket.unblocked` out of `updated_seq`; `apitest`'s `ClaimFirst` and the earlier tests that claim first |

`ClaimFirst(t, key, to)` claims only when the write needs the claim, as the lease and `requires_claim` judge it: the ticket is active (from `ticket.get`), or a move's target is active or its edge requires the claim (from `config.get`). It needs no interface change, so it does not wait on B1-G40. It skips a person's client and an agent's connection client; a client made by `WithToken` from a session's token claims. The commit holds R210's one line in each of `item`'s and `decision`'s move helpers, B1-G39's `decision/workflow_test.go`, and one line in `apitest/upgrade_test.go`, which section 10's table gives the integration lane; R210 counts that test among the 51 in `apitest` that B1 makes claim first. The resuming client of `TestResumeAfterSessionEnds` takes the claim after its snapshot, since its session before ended and its claim with it, so its allowed calls gain `claim.take`.

### Continuation 17: tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestLeaseGuardsWrites` (`claim`): summary, field and hand-off writes refused `claim_required` with `claim.take` as the `fix_call`; notes, evidence, questions and waits pass; a person is never refused; `not_holder` naming the holder; `claim_lost` after a break; `claim_expired` after the lease runs out; outside the active states only a held ticket is guarded | keep | `BATON_GUARD_OFF=lease_writes`, both engines: the summary write without a claim answers 200 (`c17/red-guards.log`) |
| `TestRequiresClaim` (`claim`): backlog to ready needs no claim; ready to in-progress refused `claim_required` with its `fix_call`, then passes once claimed; leaving in-progress after a release lists `claim_required` with the missing fields; a person moves without one | keep | `BATON_GUARD_OFF=requires_claim`, both engines: the move into in-progress answers 200 |
| `TestPendingGuardsSlice3` (`workflow`, `ticket`), from `TestPendingGuardsSlice2c`: the ledger `[review_by_other]` | keep until `review_by_other` is judged, then it pins `[]` | the ledger's guard case `pending_ledger` |
| `TestItemsUnsettledBeforeBlocked` (`workflow`) and `TestRequiresSummaryEdit`'s "every rule at once": `claim_required` ranked between `handoff_required` and `items_unsettled` | keep | the order without the lease lists no `claim_required` |
| `TestReleaseAndPark` (`claim`): another session's hand-off is now `not_holder`; a person's hand-off is not under the claim, so the release still needs one | keep | none: an expectation the lease changes |
| `TestGoldenSizes` (`ticket`): a move's event records the ledger's one guard | keep | none: an expectation the lease changes |

### Continuation 17: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet ./internal/... ./tools/...`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`; `scripts/check-api-drift.sh` | Regenerated; no drift |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines: `workflow`, `claim` (79 s), `wait` (79 s), `apitest` (134 s), `decision` (174 s), `ticket` (250 s), `tools/openapi`, `tools/namescan` (12 s) | Pass (`c17/test1.log`) |
| The same run: `item` (69 s) | Fails three tests on both engines, `TestBehindReasons`, `TestReadyForMe`, `TestItemsUntouched` (B1-G41 below); every other `item` test passes |
| The same run: `api` | Timed out in `TestNoSchemaLinkInResponses` reading `event.stream` (B1-T5, B3's stream); with `-skip '^TestNoSchemaLinkInResponses$'`, both engines, pass (4 s) |
| Guard red runs, both engines: `lease_writes`, `requires_claim` | Each case fails as its file expects |
| Web: the typecheck; Vitest with two workers (87 files, 780 tests); `npm run build` with its bundle check | Pass |

### Continuation 17: R90 triage

- **Plan gap, B1-G41, `item`'s three tests (B3's files, not edited).** Each fails because the move into an active state now takes a claim that the test did not expect, not from a helper fault:
  - `TestBehindReasons` (`behind_test.go:120`): impl claims to enter in-progress and keeps the claim when it moves the ticket to in-review, so the ticket is `claimed_unmoved`, which `behind.go`'s rule defines as a held ticket outside an active state.
  - `TestReadyForMe` (`ready_test.go:75`): impl claims the unassigned ticket to walk it into in-progress, so it is in impl's `ready_for=me` as its holder (ruling 20) before the hand-off the test writes.
  - `TestItemsUntouched` (`untouched_test.go:109`): the walk's claim runs at the default 900-second lease (`workflow.DefaultLeaseS`), so the test's own `claim.take` with `ttl_s: 7200` changes nothing, and the claim runs out in `later()`'s first 20 minutes, so the ticket has no live holder. Taking the claim before the walk keeps the long lease.
  Either B3's three tests adopt the lease (the first two release, or expect the flag and the row; the third takes its claim before the walk), or a holder's own move into a review state ends its claim, a product change in B1 that would change expectations in `decision`, `ticket` and `wait`. For the coordinator.
- **Tooling, known (B1-T5):** `api`'s `TestNoSchemaLinkInResponses` reads every operation's response and never finishes reading `event.stream`'s; skipped as before.
- **Tooling, in this lane's command:** Vitest refused `--minWorkers` (unknown in this version); rerun with `--maxWorkers=2` alone.
- The load stayed under 16 at each wait.

### Continuation 17: plan gaps

- **B1-G41, `item`'s three tests and the holder's move into review:** above, for the coordinator.
- **B1-G42, a hand-off through `entry.append`.** `entry.append` with `type: handoff` writes the ticket's current hand-off (`internal/entry/append.go:137`) without the lease, so an agent without the claim can satisfy `requires_handoff` that way while `handoff.write` refuses it. Proposed: the same `Require` with the hand-off write, in `entry` (B1's). Not built in this continuation.

### Continuation 19: commits

| Commit | What |
|---|---|
| dac56921 | This continuation's premise note |
| d11fe956 | `review_by_other` judged at stage 10, finishing continuation 18's uncommitted step; `confirm_review` and the self-reviewed mark; the ledger emptied; the entry checks and E7 count `review.submitted`; `apitest`'s `ReviewFirst`; R211's B1-G42, `entry.append`'s hand-off under the lease (OpenAPI and types regenerated) |
| 13bec6b2 | R211's B1-G41: `item`'s three tests adopt the lease, as test setup only |
| d2e3ac6c | A claim that ended at the instant the work began counts as held, so one a command ends as it moves the ticket in (`handoff.write` with a move and `release`) does too; `ticket`'s `TestReviewByOther`, `TestGoldenSizes`, `TestTransitionRefusedWithoutEntrySource` and `TestPendingGuardsSlice3` pass on both engines (`c19/tie.log`); its test advances the clock between the reviewer's release and the work, so it does not rest on the tie |

`review_by_other` as built: the fact is read on every judgement of a ticket whose state has an edge that requires it (`internal/ticket/review.go`): a READY `review` entry written since the ticket entered its state, by an actor with no claim on the ticket live after its work began, the time of its newest `ticket.transitioned` into an active state from one that is not (ruling 17 computes it on read; a ticket that never did counts every claim). It binds every mover. Without one the move is refused 422 `review_required`, with a fix naming `review.submit` and `confirm_review`, and `who_can` naming the people on the web; `next_transitions` names `review` among the target's needs. A person in a web session may resend with `confirm_review`, which the move's event records as `self_reviewed: true`; an agent's or a CLI person's is refused `human_only`. The ticket keeps the mark in `self_reviewed_seq` (migration 11005, outside the version) and the board's card says `self_reviewed` until a later move passes on a READY review, whose event names it as `review`; the replay check derives the column from those two members. `review_required` ranks after `blocked` and before `wip_limit_reached`, since a READY review comes once the blocking findings are closed; continuation 18's patch had it before `blocked`, which would have put it ahead of the blocking findings a review raises. The two lines of a move's ledger (`PendingGuards`, `pending_guards`) stay as `[]`. The commit holds the B1-G42 change too, since both declare codes in `register.go` and regenerate the same OpenAPI.

### Continuation 19: tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestReviewByOther` (`ticket`, both engines): no review, the holder's own READY review and a NOT-READY one are refused `review_required` with its fix and `who_can`; a reviewer whose claim ended before the work began counts, and the move names the review; an agent's and a CLI person's `confirm_review` are `human_only`; a web person's is recorded, badges the card, and a later pass on a review ends the mark; the audit passes | keep | `BATON_GUARD_OFF=review_by_other`, both engines: the move without a review answers 200 (`c19/red-review.log`) |
| `TestReviewByOther` (`workflow`): every mover is bound; a review passes; only a web person confirms; `next_transitions` names `review`; `blocked` before `review_required` | keep | the same guard off: the moves pass and the needs name nothing |
| `TestLeaseGuardsWrites` (`claim`), its new "appended hand-off" write | keep | before the change, both engines: the write without a claim answers 201 (`c19/red-g42.log`) |
| `TestPendingGuardsSlice3` (`workflow`, `ticket`) and `decision`'s `TestPendingGuardsSlice2b`: the ledger `[]` | keep | none: a pin; the `pending_ledger` guard went with the ledger |
| `TestGoldenSizes` (`ticket`): a move's event records no pending guard and names its review | keep | none: an expectation the change moves |
| `item`'s `TestBehindReasons`, `TestReadyForMe`, `TestItemsUntouched` (R211) | keep | red before, as continuation 17 recorded |

### Continuation 19: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet ./internal/... ./tools/...`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`; `scripts/check-api-drift.sh` | Regenerated; no drift |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines, after the last product change: `ticket` (237 s), `decision` (188 s), `wait`, `claim`, `entry` (74 s each), `item` (14 s, after its fix); earlier in the continuation `workflow`, `workspace` (112 s), `check` (65 s), `link` (22 s), `tools/openapi`, `tools/namescan` | Pass (`c19/test1.log`, `c19/test2.log`, `c19/item.log`) |
| The same run: `apitest` | `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` fail on both engines with `review_required` at `upgrade_test.go:761` and `:1017` (B1-G43 below); every other `apitest` test passes |
| The same run: `needs` | `TestNeedsMeSections` and `TestCheckSources` fail on both engines with `review_required` (B1-G43 below) |
| `api`, with `-skip '^TestNoSchemaLinkInResponses$'` (B1-T5), both engines | Pass |
| `go test ./tools/checknames/` (guard case names) | Pass |
| Guard red runs, both engines: `review_by_other` | Each case fails as its file expects |
| Web: the typecheck; Vitest with two workers (87 files, 780 tests); `npm run build` with its bundle check | Pass |

### Continuation 19: R90 triage

- **Product defect, fixed: the audit did not know `review.submit`'s entries.** `review.submitted` creates a review entry, but `entry`'s checks counted only `entry.appended` and `handoff.written`, and E7 (`internal/check/entries.go`) compared every entry with an `entry.appended` payload, so any world with a review failed `w.Check`. No earlier test submitted a review and then ran the audit. Both now count `review.submitted`, its verdict as the entry's fields. `internal/check` is in no lane's row of section 10's table; the change is ten lines, and nobody else edits it.
- **Plan gap, B1-G43: tests in others' files move through `review_by_other` without a review.** Below, for the coordinator.
- **Tooling, known (B1-T5):** `api`'s `TestNoSchemaLinkInResponses` skipped as before.
- The load reached 133 once (another session's work); each run waited for it to fall under 16. No failure was judged to be load.

### Continuation 19: plan gaps

- **B1-G43, the moves in others' files that `review_by_other` now refuses.** Each moves a ticket into `awaiting-approval` with no READY review by another actor, as `review_by_other` requires now that it is real; the fix in each is test setup only, one line before the move: `<mover>.ReviewFirst(t, <a person or agent with no claim on it>, key, "awaiting-approval")` (`internal/apitest/reviewfirst.go`), as R210 shaped `ClaimFirst`:
  - `internal/needs/needs_test.go` (B3's): its `move` helper (`:63`), for `TestNeedsMeSections` and `TestCheckSources`;
  - `internal/apitest/upgrade_test.go` (the integration lane's): the moves at `:761` and `:1017`;
  - `web/e2e` specs that move a ticket into `awaiting-approval` (B2's; specs 04, 20, 48, 49, 54, 55, 73, p25 to p27 name the state; not run here): a person on the web resends with `confirm_review`, or another actor reviews first;
  - the earlier demos (the integration lane's), which were not run here.
  B1 edited none of them.
- **B1-G44, the web's confirmation past `review_by_other`.** A person's move answered `review_required` is resent with `confirm_review` after the person confirms, as with `confirm_wip`; the card shows `self_reviewed`, which `board-3.html` draws. That dialog and the badge are B2's.
- **Not built in this continuation:** `session.end`'s `abandon` (`internal/identity/session.go:126` still refuses it as not built), its `handoff_required` and the CLI's `--abandon`; designed in `3-work/b1/c17/STATUS-c16.md`.

### Continuation 20: commits

| Commit | What |
|---|---|
| 403c8584 | This continuation's premise note; continuation 19's tie fix named d2e3ac6c in its table |
| c7ee4a69 | `session.end` refuses 422 `handoff_required` while the caller's session holds a live claim on a ticket in an active state with no hand-off under it, one violation per ticket, the first's `fix_call` `handoff.write` with `release`; `abandon: true` ends the session `ended` and revokes its claims with `end_reason` `abandoned`, so the ticket is stranded; guard `session_end_handoff`; `baton session end --abandon`; the spec declares `handoff_required` (OpenAPI and types regenerated) |
| 72c06528 | `apitest`'s `ClaimFirst` reads `config.get` without importing `workflow`, as the fixed import graph has it (R90 below) |
| 1891b2a7 | `claim.release`'s `handoff_required` names its `fix_call` (`handoff.write` with `release`, or `park` when parking), as plan section 2's row has it |

`session.end` as built: `claim.Unhanded` (`internal/claim/sessionend.go`) reads, under the locks `Load` takes for the session's workspaces, its live claims whose ticket is in an active state and has no `handoff` entry by the session since the claim was taken (the test `claim.release` makes, and the one `docs/phase-1/api-reference.md:260` names: "the claims it holds without a hand-off"). A claim on a ticket outside the active states, or with a hand-off under it, does not refuse the end, and is revoked `ended` as before. identity reaches it through a hook beside the claim ender (`identity.UseUnhanded`), wired by `app` and required by `claim_hooks`, since identity does not import claim. Stage 10 adds the violations unless `abandon: true`; with it, every live claim of the session is revoked `abandoned` when any was unhanded. The session's own `end_reason` stays `ended` (`api/connection.go` enumerates it). The system's sweep (it ends only sessions with no live claim, or past their 24 hours) and `auth.logout` are untouched; a web session cannot call `session.end` (`registry.Session` only). `baton session start --replace` already refuses while the held session holds claims (`replaceRefusal`, `internal/cli/rotate.go`), before it ends it.

### Continuation 20: tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestSessionEndHandoff` (`claim`, both engines): two unhanded claims and one on the backlog refuse with two violations and the first's `fix_call`; the hand-off it names lets the end name the second alone; `abandon` ends the session `ended`, the claim `abandoned` and `claim.revoked`, and `flag=stranded` lists the ticket; a hand-off without `release` lets a session end, its claim `ended` and its ticket not stranded | keep | `BATON_GUARD_OFF=session_end_handoff`, both engines: the end answers 200 (`c20/red-guard.log`) |
| `TestSessionEndAbandon` (`cli`): a refused end exits non-zero, sends no `abandon` and keeps `session.json`; `--abandon` sends it and forgets the session | keep | against the previous `internal/cli/session.go`: `--abandon` is an unknown flag, exit 1 (`c20/red-cli.log`) |
| `TestReleaseAndPark` (`claim`), its `fix_call` check | keep | against the previous `internal/claim/end.go`: the `fix_call` is nil (`c20/red-release.log`) |
| `TestNewRefusesWithoutClaimHooks` (`app`): the sixth hook named when missing | keep | none: not red-run |
| `TestSlice3ParametersRefusedUntilBuilt` (`ticket`): `abandon` left out, as built | keep | none: an expectation the change moves |

### Continuation 20: checks

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `identity`, `claim`, `app`, `cli`, `api`, `apitest`, `ticket`; `gofmt -l` | Clean |
| `scripts/gen-api.sh`; `scripts/check-api-drift.sh` | Regenerated; no drift |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines: `claim` (after the last change, `c20/test3.log`; the rest ran before 1891b2a7, which touches `claim` alone), `identity` (462 s), `cli`, `client`, `feed`, `item`, `wait`, `tools/namescan`, `tools/openapi`; `ticket`'s `TestSlice3ParametersRefusedUntilBuilt` | Pass (`c20/test1.log`, `c20/test2.log`) |
| The same: `apitest` | `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` fail with `review_required` at `upgrade_test.go:761` and `:1017`, as B1-G43; every other test passes |
| The same: `app` | `TestImportGraph` fails on `internal/restart` and `internal/view` alone after 72c06528 (B1-G45); every other test passes |
| `api`, with `-skip '^TestNoSchemaLinkInResponses$'` (B1-T5), both engines | Pass (`c20/api.log`) |
| `go test ./tools/checknames/` | Pass |
| Web: the typecheck; Vitest with two workers (87 files, 780 tests); `npm run build` with its bundle check | Pass |

### Continuation 20: R90 triage

- **Product defect, B1's, fixed: `apitest` imported `workflow` against the fixed import graph.** `ClaimFirst` (6d2276e9, continuation 17) decoded `config.get` into `workflow.Config`, and `app`'s `TestImportGraph` failed on it (`c20/test1.log`); no continuation since ran `app`'s tests. 72c06528 decodes the members it reads into its own type.
- **Plan gap, B1-G45, for the coordinator:** below.
- **Known (B1-G43, B1-T5):** the two upgrade tests and `api`'s skipped test, as continuation 19 recorded.
- The wait for the load gave up once at 32 (another session's work); the run waited again until it fell under 16. No failure was judged to be load.

### Continuation 20: plan gaps

- **B1-G47, `session.end`'s refusal counts only claims with no hand-off under them.** Plan section 2's row (`slice-3-plan.md:72`) reads "with a claim on an active ticket: refused unless `abandon: true`". As built, a claim on an active ticket with a hand-off written under it does not refuse the end: appendix A11's `baton run` reports "the claims it holds without a hand-off" (`docs/phase-1/api-reference.md:260`), `claim.release` refuses on the same test, and a handed-off ticket is not stranded. The API reference's `session.end` row now says so. For the coordinator to ratify, or to widen to every claim on an active ticket.
- **B1-G45, two packages outside the fixed import graph.** `TestImportGraph` (`internal/app/importgraph_test.go:185`) names `internal/restart` and `internal/view`, B3's new packages, as "not in the fixed import graph; the coordinator places a new package". B1 placed neither.
- **B1-G46, a sixth claim hook.** `session.end`'s refusal needs claim's reading of a session's unhanded claims in identity, which does not import claim, so `identity.UseUnhanded` joins the claim ender among the hooks `app` wires and `claim_hooks` requires (`internal/identity/claimender.go`). The alternative was the same reading in raw SQL inside identity, which would repeat claim's liveness and hand-off tests. For the coordinator to note among section 10's interfaces.
- **The brief's list, checked against this section's commits tables:** R200's items (e8bd67e5, 0a01e358, 0058f8d9); `claim.take`, `renew`, `release`, `takeover` and `break` with its optional wait (B1-G4; 3db1b6bd, 2b8247ea, b9c22424); the reaper (a51afe34), runs and idle limits (b9c22424); a person's claims on the web (3db1b6bd); the ledger emptied, with `requires_claim`, the lease, `review_by_other` with `review.submit` and claim-based WIP (6d2276e9, d11fe956, 2b8247ea); `handoff.write`'s `release` and `park` (9e369416); ruling 20's three groups (f747021f); holders in owed lists and `addressed_to=me` (0d7f0f0a, f25b306d); `claim_required` before `items_unsettled` (6d2276e9); the `claim` permission (the contract's 3a741619; Team's column is B2's); a person's move on a held ticket telling the holder (852a7ad7); restarts extending claims (a51afe34); the CLI's claim commands, which in this slice are `baton call claim.*` with the rest of the operations, the rotation and `--replace`'s refusal (903f288d) and `baton session end --abandon` (c7ee4a69), the generated `baton claim take` being slice 5's (`slice-5-plan.md:45`); `session.end`'s `abandon` (c7ee4a69). Each is built; what stays open is the plan gaps above and earlier continuations' (B1-G43, B1-G44 among them), which are others' files or the coordinator's.

## B3 Feed, notices, operations

### B3 continuation 13: premise note

2026-11-04, a fresh B3 lane continuing from continuation 12's `STATUS.md`, on `slice-3` at e34bb227. Its record is *B3 continuation 13* at this section's end. The brief calls it "continuation 5" of B3 after B1; this record keeps the section's own count.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 12 committed ce0fb57b, 30d30b4b, 39d2b1b4, d14bd580 and e34bb227; its wide run passed but `apitest`'s B1-G43 pair | `git log`; `3-work/b3/c12-wide.log` | Yes |
| Every item R207 and R210 name is built (continuation 12's premise table, then `sign_in_failed` at 30d30b4b and A13 at 39d2b1b4) | `git log --grep` | Yes |
| `TestSSEMatchesLongPoll`, `TestOneBehindNoticePerResponse` and `TestNoticeItemsChanged` exist nowhere; guards `sse_resume`, `sse_revoke`, `behind_notice`, `notice_items_changed`, `backup_first` and `stale_flags` are declared nowhere | `grep -rn` over `internal` and `tools` | Yes |
| The stream's resume and its end with a credential are guarded as `stream_resume` and `feed_auth` | `internal/feed/stream.go:24`, `internal/feed/module.go:37`, `internal/feed/guardcases.txt` | Yes |
| `notice.For` tells `claim.expired` and `claim.revoked` under `notice_claim_lost`, and `decision.superseded` under no guard; no test covers the three | `internal/notice/notice.go:229` to `:256`; `internal/notice/*_test.go` | Yes |
| A revoked claim's session has ended: `deathOf` revokes only when the holder's session closed first | `internal/claim/reap.go:135` to `:143`, `:211` | Yes |
| A13's refusals are not in the security-event stream: core records only `securityCodes` it marked, and `limit` marks none | `internal/core/stages.go:218` to `:231`, `:884`, `:911` | Yes (plan section 2: "A13's 429s join the security-event stream") |
| `stale` is built, as a claim flag under `claim_flags` | `internal/ticket/claimflags.go:14`, `:100` | Yes |
| No backup before a migration (G5): no `VACUUM INTO` anywhere | `grep -rn 'VACUUM INTO' internal` | Yes |
| B3-G20 stands: `notice` may not import `ticket` or `item` | `internal/app/importgraph_test.go:92` | Yes |

**Plan,** one commit an item, each with a test red without it: (a) notice tests for an expired claim (`notice_claim_lost`) and a superseded decision (a new guard, `notice_superseded`); (b) A13's 429s recorded in the security-event stream, as the plan's section 2 says; (c) `TestSSEMatchesLongPoll` (S6), mapping `sse_resume` to `stream_resume` and `sse_revoke` to `feed_auth` (plan section 4: a guard named in the plan exists under its name or is mapped). Text only: `stale_flags` mapped to `claim_flags`; G5's backup, the admins' clock banner, the revoked notice and B3-G20's two tests as plan gaps.

**Verification standard.** As continuation 12's: each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); new guards in their package's `guardcases.txt`; `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy.

### B3 continuation 12: premise note

2026-11-04, a fresh B3 lane continuing from continuation 11's `STATUS.md`, on `slice-3` at 6a1afc27. Its record is *B3 continuation 12* at this section's end. The brief calls it "continuation 4" of B3 after B1; this record keeps the section's own count.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 11 committed 68dab1c5, e41e85cc, bc244c7b and 6a1afc27; after bc244c7b, `api` passes on both engines | `git log`; `3-work/b3/c11-wide.log`, `c11-api.log` | Yes |
| Every item R207 and R210 name is built but B3-G7's second half and the rate limits: B3-G10 (80eecc97), B3-G3 and B3-G17 (f95b7716), B3-G9 (ead07a42), B3-G12 (5d28db02), B3-G1 and B3-G2 (ef02099e), B3-G14 (0ab9c6c3), B3-G15 (74c4e87d), B3-G8 (977b7568), B3-G11 (4d676940), B1-G32 and B1-G37 (5489fadb), B1-G36 (4d6e7a14), `me.signins` (e41e85cc) | `git log --grep` for each | Yes |
| `notification.list` has no `sign_in_failed` row; its doc says failed sign-ins are not among its rows | `internal/needs/notify.go:66` to `:68` | Yes (B3-G7) |
| A `notify` marker names a workspace and is a sequence number; only Check's marker, by time, has none | `internal/needs/marker.go:49` to `:62`, `:110` | Yes |
| The sign-in rows and their new-address test are read in `secevent` alone | `internal/secevent/signins.go:30` to `:45` | Yes |
| No `ratelimit` package and no limit on requests or writes: the 429 paths are the login, enrolment, upload and long-poll throttles; core identifies a caller in one place, for reads, writes and batches | `internal/`; `internal/core/stages.go:184`, called at `execute.go:142`, `read.go:107`, `batch.go:63`; `internal/problem/constructors.go:200`; `internal/httpapi/huma.go:917` | Yes (A13) |
| `ratelimit` has no place in `TestImportGraph`'s fixed graph | `internal/app/importgraph_test.go:83` to `:92` | Yes |

**Plan,** one commit an item, each with a test red without it: (a) `sign_in_failed` on the bell, from `secevent`'s rows: a burst of five or more failed sign-ins within an hour from addresses new to the account, one row a burst, new by a `notify` marker with no workspace, by time as Check's; (b) A13's request and write limits per credential (a session token's in its connection's bucket) and per actor, in a new `ratelimit` package that core calls once an operation's caller is identified, refusing with `429 rate_limited` and `Retry-After`, and `ratelimit` placed in the fixed graph. Then plan section 7's missing tests, as far as the cap allows. `gen-api` and `check-api-drift` after each declaration.

**Verification standard.** As continuation 11's: each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); new guards in their package's `guardcases.txt`; `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy; `check-api-drift` clean and the typecheck after each declaration.

### B3 continuation 11: premise note

2026-11-04, a fresh B3 lane continuing from continuation 10's `STATUS.md`, on `slice-3` at 977b7568. Its record is *B3 continuation 11* at this section's end. The brief calls it "continuation 3" of B3 after B1; this record keeps the section's own count. Continuation 10 stopped before writing its record; *B3 continuation 10* at this section's end is written now, from its commits and its runs' logs.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 10 committed 08d5a286, d3bae845 and 977b7568, and no record of them | `git log`; this section's headings | Yes |
| A sign-in writes no `security_event` row: `signIn` writes the session, its credential and `session.started` only, for setup, `auth.login` and the reset and invitation links | `internal/identity/account.go:36`, `:184`, `:213`, `:453` | Yes |
| A failed sign-in's refusal names no actor, so its row's `actor_id` is empty and the handle tried is only in its `bucket` | `internal/identity/account.go:493` to `:526`; `internal/auth/identify.go:597`; `internal/secevent/stream.go` (`Key`, `Record`) | Yes |
| `security_event.list` lists every row, newest minute first, with B3-G6's cursor; Check's read joins each row's credential to its connection, so a row with no agent's credential stays out of Check | `internal/secevent/list.go:26`, `:41`; `internal/secevent/needs.go:38` | Yes |
| No `me.signins`; `me.*` are `Creds: web, Access: Self`; `notification.list`'s kinds name `sign_in_failed`, and its doc says failed sign-ins are not among its rows | `internal/api/register.go:133`; `internal/api/claim.go:261`; `internal/needs/notify.go:67` | Yes (B3-G7) |
| A row of `notification.list` is new by its workspace's `notify` marker, a sequence number; a marker with no workspace is refused but for Check's | `internal/needs/notify.go:267`; `internal/needs/marker.go:44` | Yes |

**Plan,** one commit an item, each with a test red without it: (a) a sign-in records `signed_in` in `security_event` with its account, credential and address, a failed one names the account its handle names and the operation `auth.login`, `security_event.list` keeps to refusals, and an index on `security_event (actor_id, minute)`; (b) `me.signins`, the caller's own sign-ins and failed sign-ins, 50 a page with B3-G6's cursor, 90 days, each failure saying whether its address is new to the account (no sign-in from it in the 90 days before); (c) `sign_in_failed` on the bell from the same rows: five failures in an hour from addresses new to the account. Then rate limits (A13) and `ratelimit`, and plan section 7's missing tests, as far as the cap allows. `gen-api` and `check-api-drift` after each declaration.

**Verification standard.** As continuation 10's: each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); new guards in their package's `guardcases.txt`; `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy; `check-api-drift` clean and the typecheck after each declaration.

### B3 continuation 10: premise note

2026-11-03, a fresh B3 lane continuing from continuation 9's `STATUS.md`, on `slice-3` at 48362297. Its record is *B3 continuation 10* at this section's end. The brief calls it "continuation 3" of B3 after B1; this record keeps the section's own count.

| Premise | What was read | Confirmed |
|---|---|---|
| R207's and R210's items in B1's files are built: B3-G10 (80eecc97), B3-G3 and B3-G17 (f95b7716), B1-G32 and B1-G37 (5489fadb), B3-G1 and B3-G2 (ef02099e), B3-G11 (4d676940), B3-G9 (ead07a42), B3-G12 (5d28db02), B1-G36 (4d6e7a14), B3-G14 (0ab9c6c3), B3-G15 (74c4e87d) | *B3 continuation 7* to *9*'s commits tables; `git log` to 48362297 | Yes |
| `TestSnapshotSinceSeq` has no decision case; the CLI's taken-over row has no second line and the resume call sits on the row's line | `internal/ticket/snapshot_test.go:182`, `internal/ticket/snapshot.go:101`; `docs/design/blend/digest-3.html:56` to `:62` | Yes |
| `api.ItemCue` has `text`, `source`, `ref` only, and a cue an item already says is left out | `internal/api/claim.go:308`; `internal/item/cues.go:112` | Yes (B3-G8) |
| No `me.signins`; a sign-in writes no `security_event` row, and a failed one's handle is only in the row's `bucket` | `internal/api/register.go:133` (`me.*`); `internal/identity/account.go:36`; `internal/secevent/stream.go:166` | Yes (B3-G7) |
| No `ratelimit` package; no guard `rate_credential`, `rate_actor`, `signin_notice`, `notice_items_changed`, `behind_notice`, `sse_resume`, `sse_revoke` in any `guardcases.txt` | `ls internal`; a `grep` of every `guardcases.txt` | Yes |

**Plan,** one commit an item, each with a test red without it, in `STATUS.md`'s order: the decisions case of `TestSnapshotSinceSeq`, and the CLI digest's taken-over row as `digest-3.html` draws it; B3-G8; B3-G7 (sign-ins recorded, `me.signins`, `sign_in_failed`); rate limits (A13) and `ratelimit`; then plan section 7's missing B3 tests. `gen-api` and `check-api-drift` after each declaration. What the cap leaves goes to `STATUS.md`.

**Verification standard.** As continuation 9's: each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); new guards in their package's `guardcases.txt`; `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy; `check-api-drift` clean and the typecheck after each declaration.

### B3 continuation 9: premise note

2026-11-03, a fresh B3 lane continuing from continuation 8's `STATUS.md`, on `slice-3` at 4aca0ddc. Its record is *B3 continuation 9* at this section's end.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 8 built B3-G23, B3-G9 and B1-T5, and recorded them | *B3 continuation 8*'s commits table; `git log` f995654c to 4aca0ddc | Yes |
| `api.Digest` has no claims part and its header no WIP line | `internal/api/resume.go:244`, `:258` | Yes (B3-G12) |
| `snapshot.get`'s `since_seq` is refused as not built | `internal/ticket/snapshot.go:32` (`notBuilt`) | Yes (B1-G36) |
| `behindWords` lacks slice 3's reasons | `internal/ticket/behind.go:266`, `internal/cli/digest.go:63` | Yes (B3-G14) |
| `api.ItemCue` has `text`, `source`, `ref` only | `internal/api/claim.go:308` | Yes (B3-G8) |
| No `me.signins`, no `ratelimit` package | no such operation in `internal/api`, no `internal/ratelimit` | Yes (B3-G7, A13) |

**Plan,** one commit an item, each with a test red without it, in `STATUS.md`'s order: B3-G12; B1-G36; B3-G14; B3-G15; B3-G8; B3-G7; rate limits (A13) and `ratelimit`; the superseded, revoked and expired notices' tests. `gen-api` and `check-api-drift` after each declaration. What the cap leaves goes to `STATUS.md`.

**Verification standard.** As continuation 8's: each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); new guards in their package's `guardcases.txt`; `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy; `check-api-drift` clean and the typecheck after each declaration.

### B3 continuation 8: premise note

2026-11-03, a fresh B3 lane continuing from continuation 7's `STATUS.md`, on `slice-3` at e00a1e64. Its record is *B3 continuation 8* at this section's end.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 7 built B3-G3, G17, G10, G1, G2, G11 and B1-G32, G37, and recorded them | *B3 continuation 7*'s commits table; `git log` 1deeaab5 to e00a1e64 | Yes |
| `app.New` refuses without the claim hooks and the digest, not without the notice hooks | `internal/app/app.go:237`, `:242`; `httpapi.Notices()` (`internal/httpapi/notices.go:36`) and `notice`'s marks (`internal/notice/notice.go:44`) are checked nowhere at start | Yes (B3-G23) |
| `clock.jumped`, `server.stopped`, `server.restarted` are not declared; `restart.CheckClock` has no caller | `api.SystemSpecs` (`internal/api/register.go:43`) holds `claim.reap` and `decision.deadline` only; `internal/restart/clock.go:39` | Yes (B3-G9) |
| `api.Digest` has no claims part and its header no WIP line | `internal/api/resume.go:244` | Yes (B3-G12) |
| `snapshot.get`'s `since_seq` is refused as not built | `internal/ticket/snapshot.go:32` | Yes (B1-G36) |
| `behindWords` lacks slice 3's reasons | `internal/ticket/behind.go:266`, `internal/cli/digest.go:63` | Yes (B3-G14) |
| `api.ItemCue` has `text`, `source`, `ref` | `internal/api/claim.go:308` | Yes (B3-G8) |
| No `me.signins`, no `ratelimit` package | no such operation or package in `internal/` | Yes (B3-G7, A13) |

**Plan,** one commit an item, each with a test red without it: B3-G23 (the refusal, guard `notice_hooks`); B3-G9; B3-G12; B1-G36; B3-G14; B3-G15; B3-G8; B3-G7; rate limits (A13) and `ratelimit`; the superseded, revoked and expired notices' tests. `gen-api` and `check-api-drift` after each declaration. What the cap leaves goes to `STATUS.md`.

**Verification standard.** As continuation 7's: each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); new guards in their package's `guardcases.txt`; `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy; `check-api-drift` clean after each declaration.

### B3 continuation 7: premise note

2026-11-03, a fresh B3 lane continuing from continuation 6's `STATUS.md`, on `slice-3` at c8a27836, after B1's continuation 20. Its record is *B3 continuation 7* at this section's end.

| Premise | What was read | Confirmed |
|---|---|---|
| B1's parts are built and recorded | B1's `STATUS.md` ("continuation 20, done"); *Continuation 20: plan gaps* (`slice-3-results.md:1826`) maps every item of B1's brief to its commits | Yes |
| R207 lets B3 edit B1's files for its named gaps, one commit each with a red test; R210 adds B1-G32, B1-G36 and B1-G37 | `coordinator-rulings-2026-10-13.md` on `phase-2-build`, R207 and R210 (not merged into `slice-3`; the integration lane merges) | Yes |
| `core.Reply` carries no session | `internal/core/types.go:253`; `httpapi`'s `writeReply` writes the body as core made it (`internal/httpapi/huma.go:840`) | Yes (B3-G10) |
| `view`, `notice` and `restart` are built and wired nowhere; no `ratelimit` package | `internal/app/app.go:70` (`Modules`); `importgraph_test.go:83` places `notice` only; `internal/view/view.go:52`, `internal/restart/clock.go:39` | Yes (B3-G3, B3-G17) |
| `event.stream` declares `cursor_reset` and `rate_limited` only | `internal/api/register.go:953` | Yes (B3-G1) |
| `snapshot.get`'s `since_seq` is refused as not built | `internal/ticket/snapshot.go:32` | Yes (B1-G36) |
| `api.ItemCue` has `text`, `source`, `ref` | `internal/api/claim.go:308` | Yes (B3-G8) |
| `clock.jumped`, `server.stopped`, `server.restarted` are not declared | no such event type in `internal/` | Yes (B3-G9) |
| Migrations end at 11005 | `internal/store/migrations/` | Yes: B3-G11's index is 11006 |

**Plan,** one commit an item, each with a test red without it: B3-G3 and B3-G17 (the modules and the fixed graph, so `TestImportGraph` passes); B3-G10 (the session on `core.Reply`, `notice.For` spliced into each session-token reply through a hook app sets, so `httpapi` imports no feature package); B1-G32 and B1-G37 in `notice.For`; B3-G1 and B3-G2; B3-G11; B3-G9; B3-G12; B1-G36; B3-G14, B3-G15, B3-G8; B3-G7; then rate limits (A13) and the `ratelimit` package. `gen-api` and `check-api-drift` after each declaration. What the cap leaves goes to `STATUS.md`.

**Verification standard.** Each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); new guards in their package's `guardcases.txt`; `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy; `check-api-drift` clean after each declaration.

### B3 continuation 6: premise note

2026-11-03, a fresh B3 lane continuing from continuation 5's `STATUS.md`, on `slice-3` at b9c22424, beside B1 in the same tree. The brief calls it continuation 2; it is the sixth, recorded under *B3 continuation 6* at this section's end.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 5 stopped with every B3 item its gaps left open built and recorded (96719907, 8a9d90fa and their records) | `STATUS.md`; *B3 continuation 5* | Yes |
| R200's items are built: CM3-G7 is B3's, the rest B1's | `StreamFrameBudget = 2048` (`internal/httpapi/stream.go:25`); `RowBudget = 400` (`internal/ticket/fit.go:26`) | Yes |
| The gaps are ruled | R207 (on `phase-2-build` at 27f4c315, not yet merged into `slice-3`; the brief names R200 only) rules B3-G1 to B3-G18: B1 finishes its continuation first, then B3 edits B1's files for the named gaps | Changed: B1's `STATUS.md` (the coordinator's note of 11:52) has B1 continuing from its step 2, so B1's files stay B1's in this continuation |
| `notice.For` is the stub, and `notice_seq` has no reader or writer | `internal/notice/notice.go:16`; `11002_session_notice.sql` adds the column; `internal/seen/seen.go` keeps `seq` only | Yes |
| `notice` may import `claim`, `decision`, `secevent` and `identity`, not `seen`, `ticket` or `item` | `internal/app/importgraph_test.go:92` (B1's file) | Yes: `For` reads the claim, decision and event tables by SQL, and reaches `seen`'s marks through a hook app sets |

**Plan.** Only B3's files: `seen` keeps a notice mark beside `seq` (`SawNotice`, `NoticeSince`, flushed with `seq` into `notice_seq`); `notice.For` derives a session's notices since that mark in each workspace where it held claims, in section 5's order and measured texts: its claims taken over, broken, revoked or expired by someone else, then decisions superseded on, or answered about, a ticket it holds; fitted to the budget, then "+n"; the mark moves to the workspace's head as `For` reads. Guards `notices_fit` and `notice_claim_lost`. The splice into each reply, the wiring, the import-graph places, the declared events, the digest's claims part and the other R207 items edit B1's files and wait for B1's continuation. Then, if the cap allows, the `ratelimit` limiter as a tested package.

**Verification standard.** Each test red with its guard off, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); `go build`, `go vet`, `gofmt`; the packages touched on both engines; `go test ./tools/namescan/` in a `git archive` copy.

2026-11-02, B3 (plan section 10, stage 4), on `slice-3` at f932ba7f, beside B1 in the same tree.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The contract is committed and recorded | *Contract* (`slice-3-results.md:305`), its commits da33d598 to f16f1324; *Contract measurements* (`:518`), 699addff and 141222dd | Yes |
| R200 is merged | `coordinator-rulings-2026-10-13.md:2332`, on `slice-3` by 9a5dd697 | Yes |
| B3's operations are declared, unbound | `event.stream`, `view.list`, `.save`, `.delete`, `notification.list`, `security_event.list`, `item.cues` (`internal/api/register.go:927` to `:958`), their types (`internal/api/claim.go:163` to `:290`); `httpapi.BindStubs` answers each with "not built" (`internal/httpapi/huma.go:340`) | Yes |
| `notice.For` is a fail-closed stub | `internal/notice/notice.go:16` | Yes |
| The stream's mount and its long-poll | `typed[api.EventStreamIn, api.EventListOut]` (`internal/httpapi/huma.go:216`); `EventStreamIn` embeds `EventListIn` with `Last-Event-ID` (`internal/api/claim.go:164`); `event.list`'s poll rechecks the credential before it sleeps, after each commit to the instance stream and every second (`internal/feed/list.go:272`, `watermark.RecheckEvery`) | Yes |
| The server sets no write time-out | `internal/app/app.go:463`: `ReadHeaderTimeout` and `IdleTimeout` only | Yes |

**R200's items by owner.** Only CM3-G7, the stream's 2,048-byte frame, is in B3's packages. RowBudget 400 with `holder` and `lease`, the agents row's "999+", `session.start`'s cut, the claim and review acknowledgements and the card's members are in `ticket`, `api` and `identity`, which are B1's (plan section 10), and stay with B1.

**Plan:** the stream first, in `httpapi` and `feed`: the handler loops `event.stream`'s read, each a long-poll of at most 15 s, and writes one frame an event (`id:` the cursor map, `data:` the event; no `event:` line) and a comment on each empty page, so a revocation closes it as the long-poll's recheck does. Then saved views, then the security-event list; then the parts that read B1's claims (notices, notifications' claim kinds, the digest's claim parts, the two behind reasons, restart) as B1's interfaces are built.

**Verification standard:** each behavioural claim a test red without its change, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); the frame budget a test that logs its figures at 50 cursors; each new guard in its package's `guardcases.txt`; `go build`, `go vet`, `gofmt`, `go test ./tools/namescan/`; the typecheck, Vitest and the web build only when a web file changes.

### Commits

| Commit | What |
|---|---|
| aeff8ce6 | This section's premise note and plan |
| 8dddf7d1 | `event.stream` (ruling 15): `internal/feed/stream.go` binds it over `event.list`'s long-poll; `internal/httpapi/stream.go` serves it as server-sent events. A frame is `id:` (the cursor map to resume after its event) and `data:` (the event), with no `event:` line; an empty read writes `: keep-alive` (15 s, `feed.StreamKeepAlive`); a refusal after the start is a last frame, `event: problem`. `Last-Event-ID` resumes. The first read answers at once, so a quiet stream's headers or its refusal are not held. A stopped feed refuses with 503 `busy`, so an open stream closes at shutdown instead of spinning on empty pages. `StreamFrameBudget` 2,048 (R200, CM3-G7) |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestEventStream/frames_and_resume` (feed) | Keep | `stream_resume` off: "a stream resumed from "PA:1" began at 1; want 2" |
| `TestEventStream/stop_closes_stream` | Keep | `stream_stop` off: "still open 2 s after the feed stopped, after 8420 frames" |
| `TestEventStream/keep_alive`, `/refused_before_it_starts` | Keep | Not run red: inferred from `httpapi.BindStubs`, which answers an unbound operation with 500, "declared, but its handler is not built yet" |
| `TestEventStreamEndsWithSession` | Keep | `stream_open` off: "a quiet stream answered 200 after 10.002045708s"; `feed_auth` off: "the stream's last frame: nothing within 3s" |
| `TestStreamFrameIDs` (httpapi) | Keep | Each frame's id against the page's `next_after` across two workspaces |
| `TestStreamFrameBudget` | Keep | Logs 550, 820 and 2,020 bytes at 1, 10 and 50 cursors, the measurements' figures; fails past 2,048 |

The four guards have their cases in `internal/feed/guardcases.txt`, on both engines.

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/feed ./internal/httpapi`, `gofmt -l` | Clean |
| `go test ./internal/feed ./internal/httpapi` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), both engines | Pass (47.7 s, 46.6 s) |
| The red runs above, with `-tags guardtest` | Each red as listed |
| Typecheck, Vitest, the web build | Not run: no web file changed |
| `go test ./tools/namescan/` | Not run: `QUIET-WINDOW` was present from 23:50 to the lane's end. No API type changed. Owed to the continuation |

### R90 triage

- **B3-T1, process.** The both-engines run started while `QUIET-WINDOW` existed: `waitload.sh` gave up after 9 minutes ("quiet-window 1") and the command went on with `;`. It passed. Later runs wait on `waitload.sh 16 &&`.
- **B3-T2, test defect.** The first test run's idempotency keys held spaces, which their pattern refuses; the keys are hyphenated.
- **B3-T3, plan gap.** A stream of a workspace outside the caller's scope answered 500 internal: "event.stream returned not_found, which its Errors does not declare" (B3-G1). The refusal test uses a declared refusal (400, `after` naming PA twice) until the declaration is made.

### Plan gaps

- **B3-G1, `event.stream`'s errors.** Its spec (`internal/api/register.go:931`) declares `cursor_reset` and `rate_limited`, but its reads refuse 404 `not_found` as `event.list`'s do (`:689`): a workspace not the caller's, or one leaving the caller's scope while the stream is open (`internal/feed/list.go:158`, `:258`). Core turns the undeclared code into 500 `internal`. The fix is `problem.CodeNotFound` in that list, in B1's file.
- **B3-G2, the stream's OpenAPI.** It describes `event.stream`'s success as `application/json` `EventListOut`; the stream answers `text/event-stream`. Describing it changes `api/openapi.json` (B1's) through `httpapi`'s `operation`.
- **B3-G3, wiring B3's new packages.** `view`, `notice`, `ratelimit` and `restart` join the modules at `internal/app/app.go:67`, which is B1's file.
- **B3-G4, the stream's slot.** A stream counts as one of the credential's 4 long-polls while a read waits, as `event.list` does; between reads, for the moment it takes to write the frames, it holds none.

### B3 continuation 1

2026-11-03, a fresh B3 lane continuing from the first one's `STATUS.md`, on `slice-3` at efd724a4, beside B1's continuation in the same tree.

**Premise note.** The premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The first lane's commits are aeff8ce6, 8dddf7d1, c720399f and 78acc5cb, recorded above | `git log`; *Commits* above | Yes |
| R200's items other than CM3-G7 are B1's and built | e8bd67e5, recorded in *B1 Claims server* | Yes |
| Saved views are declared, unbound, with their table | Types `internal/api/claim.go:187` to `:236`; specs `internal/api/register.go:932` to `:946`; `internal/store/migrations/11001_saved_view.sql`; their text registered for redaction (`internal/redact/register.go:71`); no `internal/view` | Yes |
| `notice_seq` exists, `notice.For` is still a stub | `11002_session_notice.sql`; `internal/notice/notice.go:16` | Yes |
| The claims that notices, the bell's claim kinds, the digest's claim parts and the two behind reasons read are not built yet | `internal/claim/claim.go`: each function refuses "declared, but not built yet" | Yes |

**Plan:** saved views first, a new `internal/view`: `view.list` (the caller's views by name, then those shared), `view.save` (a create without an id, a change with its id and version; 50 per person per workspace; `filter` at most 1 KB in canonical JSON; `shared` only by an admin of the workspace) and `view.delete`. Then `security_event.list` and sign-in activity. The parts that read claims follow B1's claims.

**Verification standard:** as the first lane's: each behavioural claim a test red without its guard, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); each guard in its package's `guardcases.txt`; `go build`, `go vet`, `gofmt`, `go test ./tools/namescan/` (owed for 8dddf7d1 too).

**Commits.**

| Commit | What |
|---|---|
| 11606782 | This continuation's premise note and plan |
| 37172270 | Saved views, `internal/view`: `view.list` answers the caller's views by name, then those shared, by name (sorted by bytes, the same on both engines); `view.save` creates a view without an id and changes one with its id and `expected_version`; `view.delete` removes it with its version. 50 views per person per workspace (`too_many_views`, guard `view_limit`); a filter at most 1,024 bytes as canonical JSON, and whole numbers only (`validation_failed` on `filter`); a name the person uses already is `validation_failed` on `name`; sharing needs admin access in the workspace (403 `access_required` naming its admins, guard `view_share_admin`); only the owner changes a view, and its owner or, once it is shared, an admin deletes it (guard `view_owner`). `view.saved` and `view.deleted` carry only `{view, shared}`, addressed to the owner, or to `any_human` once shared |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestViews` | Keep | The happy path and the version conflicts; not a guard's test |
| `TestViewRules` | Keep | `view_limit` off: "view.save: 200 … want a problem document" for the 51st view, on both engines |
| `TestViewAuthority/share` | Keep | `view_share_admin` off: a member's shared view saved, 200, on both engines |
| `TestViewAuthority/owner` | Keep | `view_owner` off: another member's save of ana's view answered 200 at version 2, on both engines |

The three guards have their cases in `internal/view/guardcases.txt`, on both engines.

**Checks.**

| Check | Result |
|---|---|
| `gofmt -l internal/view`, `go vet ./internal/view`, `go build ./...` | Clean |
| `go test ./internal/view` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), both engines | Pass (3.9 s) |
| The red runs above, with `-tags guardtest` | Each red as listed |
| `go test ./tools/namescan/` | Pass (5.9 s); it covers 8dddf7d1 too, which the first lane owed |
| Typecheck, Vitest, the web build | Not run: no web file changed |

The checks ran in a copy of 11606782 with `internal/view` added (`git archive`), because B1's uncommitted edits in the shared tree (`internal/app`, `claim`, `core`) did not compile at the time. `internal/view` was the same in both (`diff -r`).

**R90 triage.**
- **B3-T4, environment.** The tree's build failed under B1's in-flight edit ("cannot use claim.Bind … as func(r *registry.Registry, d deps.Deps)", `internal/app/app.go:84`). Not B3's file: the checks ran in the copy above.
- **B3-T5, process.** `QUIET-WINDOW` was present from the start to 01:09; the tests waited on `waitload.sh 16` and ran after it.

**Plan gaps.**
- **B3-G5, who changes or deletes a view.** The plan says only "`shared` by admins". This lane took: the owner alone changes a view; its owner, or an admin of the workspace once it is shared, deletes it, so a shared view never outlives every admin who could remove it; anyone else is told 404 `not_found`, or, for a shared view, 403 `access_required` naming the admins. For the coordinator to confirm.
- **B3-G6, `security_event.list`'s cursor.** `after` and `next_after` are integers (`internal/api/claim.go:264`), but a `security_event` row is keyed by a text id (`internal/store/migrations/00001_instance.sql:132`) and its minute is shared by many rows. An integer can be an offset over minute and id, newest first, which repeats rows when new ones arrive and never skips one; a cursor that never repeats needs a string (B1's type). For the coordinator to rule before the next lane builds it.
- **B3-G3 stands:** `view.Module()` is not yet among the app's modules (`internal/app/app.go`, B1's file), so the server answers the three operations "not built" until it is wired.

### B3 continuation 2

2026-11-03, a fresh B3 lane continuing from continuation 1's `STATUS.md`, on `slice-3` at cd351f10, beside B1's continuation in the same tree.

**Premise note.** The premise holds, with two changes since continuation 1.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 1's commits are 11606782, 37172270 and cd351f10, recorded above | `git log`; *B3 continuation 1* | Yes |
| The tree builds with B1's edits in flight | `go build ./...` exits 0 (continuation 1's B3-T4 no longer holds) | Changed |
| B1's claims are not built yet | `internal/claim/claim.go:39` to `:78`: `Require`, `EndForSessions`, `ExtendAll`, `EndOnClose`, `Unblocked`, `Audience` refuse "not built"; `take.go`, `renew.go`, `row.go` untracked | Yes |
| B3-G1 and B3-G3 stand | `internal/api/register.go:931` declares `cursor_reset` and `rate_limited` only; `internal/app/app.go` names no `view`, `notice`, `ratelimit` or `restart` | Yes |
| `notice.For` is the stub; only `session.start`'s fit reads `Notices` | `internal/notice/notice.go:16`; `internal/identity/fit.go:176` | Yes |
| No operation reads an account's sign-in activity | `internal/api/register.go`: `account.login` and `account.password_set` only | Changed: a contract gap (B3-G7) |

**Plan,** in order of independence from B1's claims: `item.cues` (F6, `internal/item`); `security_event.list` with an integer cursor inside the fixed type, taken as B3-G6's default for the coordinator to confirm; `notification.list` with the kinds existing data holds, its claim kinds matched by event name; then `notice.For` and rate limits only if `httpapi` can learn the reply's session after `core.Execute` without a change in B1's files. The digest's claim parts, `claimed_unmoved`, `items_untouched` (F5's holder) and `server.restarted` wait on B1's claims.

**Verification standard:** as continuation 1's: each behavioural claim a test red without its guard, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); each guard in its package's `guardcases.txt`; `go build`, `go vet`, `gofmt`, `go test ./tools/namescan/`.

**Commits.**

| Commit | What |
|---|---|
| 9fab9276 | This continuation's premise note and plan |
| a1a7fd23 | `item.cues` (F6), `internal/item/cues.go`: `Extract`, design 14's deterministic extractor, finds a line's unticked box (after any list marker), or a line starting `TODO`, `FIXME` or `next:`, and keeps the text after the marker, cut to 150 characters. `item.cues` runs it over the summary's notes, the current hand-off (its body, then its next steps that name none of the ticket's items by id) and the notes after that hand-off, oldest first; a cue the ticket's items already say (the same text, folded) and any repeat are left out; 20 rows. It calls nothing outside the process. Bound in `item`'s module, which the app already wires |
| 389e69e2 | `security_event.list` (A3), `internal/secevent/list.go`, for operators on the web: the buckets as `security_event` holds them, newest minute first, a minute's rows in the order they were written (by id, which grows with time). The integer cursor holds the minute (in minutes) in its high bits and how many of that minute's rows were sent in its low 32, so a bucket written between pages to the minute a page stopped in comes on a later page, and none is repeated or skipped (B3-G6's default, below). A failed sign-in's row names its attempted handle, read from its bucket's key; another row names its actor's handle. Bound in `secevent`'s module, which the app already wires |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestExtract` (item) | Keep | The extractor's line rules; first run red on "FIXME - flaky", whose marker kept its dash (fixed in the extractor) |
| `TestCuesDeterministic` | Keep | `cues_extract` off: "item.cues = []", on both engines |
| `TestSecurityEventList` (secevent) | Keep | `sec_list_cursor` off: the second page skipped the rest of the minute the first stopped in ("paged [… .4 .9 .10]"), on both engines |

The two guards have their cases in their packages' `guardcases.txt`, on both engines.

| Commit | What |
|---|---|
| ccc11f39 | The start-up clock check (G1), new `internal/restart`: `CheckClock` refuses a start whose wall clock is more than 60 s behind the newest event, naming the gap and `--accept-clock-behind`, and passes with the flag; `Newest` reads the later of the instance's and every workspace's `last_now`. The start calls it once the app wires it (B3-G3) |

| Test | Grade | Red run |
|---|---|---|
| `TestStartClockCheck` (restart) | Keep | `clock_behind` off: "61 s behind: <nil>; want a refusal naming 1m1s and --accept-clock-behind", on both engines |

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/item ./internal/secevent ./internal/restart`, `gofmt -l` on the three | Clean, in the shared tree at ccc11f39 with B1's edits in flight |
| `go test ./internal/item`, `./internal/secevent`, `./internal/restart` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), both engines | Pass (64.1 s, 13.5 s, 8.8 s) |
| The red runs above, with `-tags guardtest` | Each red as listed, on both engines |
| `go test ./tools/namescan/` | Pass (18.0 s) |
| Typecheck, Vitest, the web build | Not run: no web file changed |

**R90 triage.**
- **B3-T6, environment.** One wait on `waitload.sh 16` gave up after 9 minutes at load 17.1 (another session's builds); the run waited again and ran at 13.3. No failure followed.
- **B3-T7, test defect.** `TestSecurityEventList` first read an agent's id before the agent existed ("apitest: no actor impl-1"); it creates the agent first.

**Plan gaps.**
- **B3-G6, `security_event.list`'s cursor: a default taken.** Inside the fixed integer type, the cursor is the minute and the count of that minute's rows sent, and a minute's rows come in id order, which grows with time, so a page never repeats or skips a row. What it does not show: a bucket's count that grows after the bucket was paged (a read from the start shows it), and a row the 90-day sweep deletes from a minute a page stopped in, which shifts that minute's rest by one. For the coordinator to confirm, or to give `after` a string.
- **B3-G7, sign-in activity has no operation.** The plan's account sign-in activity (section 1, the design round's account page) needs a read the contract does not declare (`internal/api/register.go` has `auth.login` and `account.password_set`, nothing listing an account's sign-ins). B1's file: the coordinator rules its name and shape (the person's own `security_event` rows by handle, and the session list's sign-ins, are the candidates).
- **B3-G8, `item.cues`'s rows.** The plan gives no budget, and `api.ItemCue` has no line number or matching item, which the evaluation's F6 lists ("rows give source, line, text and any matching open item"). This lane caps 20 rows of 150 characters and leaves out a cue an item already says, in place of naming the item. A field each is B1's type.
- **B3-G9, restart's events and wiring.** `clock.jumped`, `server.stopped` and `server.restarted` are not declared event kinds, and the start-up check's caller and flag are in `app` and `cli` (B1's). The check is built and tested; the start does not call it yet.
- **Not built in this continuation, for the next:** `notification.list` (the notify marker is a per-workspace sequence, `internal/needs/marker.go:24`; the decision events are `decision.escalated`, `decision.overridden`; `item_due` reads open decisions addressed to the person by urgency and deadline; `sign_in_failed`'s "unknown addresses" are held in memory by `identity`, so a read cannot tell them); `notice.For` and its splice into each session-token reply (`core.Reply` carries no session, `internal/core/types.go:253`, and `httpapi` holds only the raw credential, `internal/httpapi/huma.go:386`: either core surfaces the resolved session, B1's file, or `httpapi` resolves the bearer a second time; for the coordinator, B3-G10); rate limits (A13), which need the caller's credential and actor around `core.Execute`, the same choice; the digest's claim parts, `claimed_unmoved`, `items_untouched` and `server.restarted`, which read B1's claims, still stubs.

### B3 continuation 3

2026-11-03, a fresh B3 lane continuing from continuation 2's `STATUS.md`, on `slice-3` at b5fe2582, beside B1 in the same tree.

**Premise note.** The premise holds, with one change since continuation 2: B1's claim operations are built.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 2's commits are 9fab9276, a1a7fd23, 389e69e2, ccc11f39, db9d4916, 44582196 and b5fe2582, recorded above | `git log`; *B3 continuation 2* | Yes |
| R200's items: only CM3-G7 is B3's, and it is built; the rest are B1's, built at e8bd67e5 | `RowBudget = 400` (`internal/ticket/fit.go:26`), `StreamFrameBudget = 2048` (`internal/httpapi/stream.go:25`) | Yes |
| B1's claims are built: take, renew, release, takeover and break | 3db1b6bd, 2b8247ea; `claim.taken_over`, `claim.broken` (`internal/claim/end.go:29`), `claim.expired`, `.revoked` (`take.go:128`); `Live`, `HolderOf` (`row.go:95`, `:114`) | Changed: the notifications' claim kinds and the digest's claim parts can be read |
| `Require`, `EndForSessions`, `ExtendAll`, `EndOnClose` and `Unblocked` are still stubs | `internal/claim/claim.go:39` to `:73` | Yes: `server.restarted` still waits on `ExtendAll` |
| `notification.list` is declared, unbound | `internal/api/register.go:947`; its types `internal/api/claim.go:243` to `:259` | Yes |
| The notify marker is per workspace, a sequence number | `internal/needs/marker.go:24`, `:56` | Yes |
| `notice.For` is the stub; B3-G5 to B3-G10 are not ruled | `internal/notice/notice.go:16`; the rulings end at R200 on `slice-3` | Yes: notices and rate limits stay behind B3-G10 |

**Plan:** `notification.list` first, in `internal/needs` beside the `notify` marker it reads (needs is wired already, so it serves without B3-G3; it reads the claim and decision events by name, needing no new import): the person's own claims taken over or broken (not a break they made), overrides of their answers, escalations addressed to them (the feed's `addressed_to=me` parties), and open requests they owe that are overdue, urgent or due within 24 hours; `new` against each workspace's `notify` marker; guard `notify_set` (plan section 7). Then the digest's claim parts (ruling 18) if the cap allows. Notices, rate limits and restart's caller wait on B3-G3, B3-G9 and B3-G10.

**Verification standard:** as continuation 2's: each behavioural claim a test red without its guard, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); each guard in its package's `guardcases.txt`; `go build`, `go vet`, `gofmt`, `go test ./tools/namescan/`.

**Commits.**

| Commit | What |
|---|---|
| edd5f992 | This continuation's premise note and plan |
| a48d2d2d | `notification.list` (C5, R194), `internal/needs/notify.go`, bound in needs' module: the person's own immediate set over every workspace in their scope, newest first (at one time, the later sequence number first), 50 rows of at most 160 characters. Their claims taken over or broken by someone else (`claim.taken_over`'s `from`, `claim.broken`'s `holder`, a person's claim; never a break or takeover they made); overrides of their answers (`decision.overridden`'s answers, by `answered_by`); escalations of requests addressed or delegated to them, as a handle, a role they hold there or `any_human` (never to the raiser, who is in the event's audience but hears of it in the feed); and the requests they owe (`decision.Owed`) that are overdue, urgent or due within 24 hours. It reads 30 days of the four events, at most 200 a workspace. A row is `new` past its workspace's `notify` marker: an event by its sequence number (its id is `PA:<seq>`), a request by the one it was raised at (its id is its key). Guard `notify_set` |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestNotifications` (needs) | Keep | `notify_set` off: pat's bell held impl-1's broken claim, "[item_due  claim_broken PA-3 claim_broken PA-2 claim_taken_over PA-1], 4 new; want … 3 new", on both engines. It covers both claim kinds, a request due within a day, Mark all read through `read_marker.set`, and the escalation after the deadline job, to the addressee and not the raiser. `answer_overridden` is built but not exercised |

The guard has its cases in `internal/needs/guardcases.txt`, on both engines.

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/needs`, `gofmt -l internal/needs` | Clean, in the shared tree with B1's edits in flight |
| `go test ./internal/needs` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), both engines | Pass (15.5 s) |
| The red run above, with `-tags guardtest` | Red as listed, on both engines |
| `go test ./tools/namescan/` | Pass (11.5 s) in a `git archive` copy of a48d2d2d. In the shared tree it fails on B1's uncommitted `ClaimReapIn.key` (`internal/api/claim.go`), not B3's |
| Typecheck, Vitest, the web build | Not run: no web file changed |

**R90 triage.**
- **B3-T8, test defect.** The first run raised its request with a deadline 2 hours out, which a technical request refuses ("deadline_too_soon", at least 4 hours); the test uses 5 hours.
- **B3-T9, product defect, fixed before the commit.** Rows at one time sorted by id as text, so `PA-D1` fell after `PA:7`; they sort by sequence number at one time.
- **B3-T10, environment.** `go test ./tools/namescan/` in the shared tree fails on B1's in-flight API field (above); it ran in a copy.
- **Found, for B1 (inferred from the test's first run):** lead's `claim.takeover` with `force: true` of pat's claim, taken moments before, is recorded without `forced`. If a person's live claim counts as a renewing holder, that takeover is forced (3.md's "Forced means taken while the holder was still renewing"); the test does not depend on it.

**Plan gaps.**
- **B3-G11, `notification.list`'s defaults.** The plan gives no window, row count or text budget: this lane took 30 days, 200 events of the four kinds a workspace, 50 rows and 160 characters. `sign_in_failed` is not produced: ruling 9's "addresses new to the account" are held only in identity's memory (B3-G7), and the instance's rows have no workspace marker for `read_marker.set`. *Mark all read* moves each workspace's `notify` marker to its head (B2's call); a row carries no workspace beside its id. A request's row is new by the sequence number it was raised at, so one that comes within 24 hours of its deadline later is not new again. The event read is `ORDER BY seq DESC LIMIT 200` with the kinds and the 30 days as filters: with fewer than 200 such events, it walks the workspace's whole history on each read. An index on `(workspace_id, type, seq)` (a migration, B1's) or a sequence floor would bound it. For the coordinator to confirm.
- **B3-G12, the digest's claims part has no type.** `api.Digest` (`internal/api/resume.go:244`, B1's) has no `claims` part and its header no WIP line (ruling 18); the contract measured them only in a copy (*The digest's claims (ruling 18)* above). B1 adds the members as measured, then B3 fills them in `internal/digest`.
- **Not built in this continuation, for the next:** `claimed_unmoved` (R106: an agent's live claim on a ticket in a backlog or ready state; the claim table has no sequence number, so its mark is the newer of `claim.taken`'s event and `state_entered_seq`) and `items_untouched` (O11 F5: the holder owns open items, has made two substantive changes since their newest `touched_seq`, and 30 minutes have passed), registered with `ticket.AddBehindReason` from needs' `Provide` behind a `sync.Once` (the registry is a package-level append, and every test world builds the app again); both change `claim`'s and `ticket`'s tests wherever an agent holds a claim on a backlog ticket, so those packages run too. `items_orphaned`; notices and rate limits (B3-G10); restart's events and caller (B3-G9); the digest's claims (B3-G12).

### B3 continuation 4

2026-11-03, a fresh B3 lane continuing from continuation 3's `STATUS.md`, on `slice-3` at ad54e502, beside B1 in the same tree.

**Premise note.** The premise holds; nothing the open gaps wait on was ruled.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 3's commits are edd5f992, a48d2d2d, 00425961 and ad54e502, recorded above | `git log`; *B3 continuation 3* | Yes |
| R200's items: CM3-G7 is B3's and built; the rest are B1's and built | `RowBudget = 400` (`internal/ticket/fit.go:26`), "999+" (`internal/api/ticket.go:347`), `StreamFrameBudget = 2048` (`internal/httpapi/stream.go:25`) | Yes |
| The behind registry takes slice 3's reasons; their codes are declared | `AddBehindReason` (`internal/ticket/behind.go:58`); `BehindClaimed`, `BehindItemsUntouched` (`internal/api/resume.go:143`) | Yes |
| A claim has no sequence number; its `claim.taken` or `claim.taken_over` event names it as the object | `internal/store/migrations/11000_claim.sql:17`; `ObjectID: r.ID` (`internal/claim/end.go:306`, `:367`); live is active, unexpired, its session open (`internal/claim/row.go:52`) | Yes |
| 2d's substantive change is a summary edit, an evidence or hand-off entry, or the state's entry | `SettledSince` (`internal/ticket/settle.go:31`); plan section 3 | Yes |
| `notice.For` is the stub; `api.Digest` has no claims part; B3-G1 to B3-G12 are not ruled | `internal/notice/notice.go:16`; `internal/api/resume.go:244`; the rulings end at R200 on `slice-3` | Yes: notices, rate limits, restart's caller and the digest's claims stay behind B3-G9, B3-G10 and B3-G12 |

**Plan:** `claimed_unmoved` and `items_untouched` in `internal/item/behind.go`, registered from item's `Provide` behind a `sync.Once`, in that order after 2d's three; `TestBehindReasons` extended, with a fake clock for the 30 minutes; guards `behind_claimed` and `items_untouched`. Then `claim`'s and `ticket`'s packages run, since a ticket an agent holds in backlog or ready becomes behind. `items_orphaned` next if the cap allows: neither the digest nor the snapshot has a member for it, so it may be a gap.

**Verification standard:** each behavioural claim a test red without its guard, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); each guard in `internal/item/guardcases.txt`; `go build`, `go vet`, `gofmt`, `go test ./tools/namescan/` (in a `git archive` copy while B1's edits are in flight).

**Commits.**

| Commit | What |
|---|---|
| d9bc9b2c | This continuation's premise note and plan |
| 3c083b69 | Slice 3's two behind reasons, `internal/item/behind.go`, registered from item's `Provide` once (`sync.Once`: the registry is a package-level list and every app built in a process provides again), after 2d's three. `claimed_unmoved` (R106): an agent's live claim (active, unexpired, its session open, as `claim.Live` reads it; by SQL, since `item → claim` is not a declared edge) on a ticket in a backlog, ready or review state; its change is the newer of the claim's `claim.taken` or `claim.taken_over` event and the state's entry, its actor the holder. `items_untouched` (O11 F5): the live agent holder owns open items on the ticket (its handle, or `role:` its acting role), has made two substantive changes (2d's one definition: `summary.updated` and `ticket.transitioned` events, evidence and hand-off entries, each by the holder) since their newest `touched_seq`, and 30 minutes have passed since the second, which is the reason's change. Both read one set-based query per workspace and honour `only`; `items_untouched` then reads two small queries per held ticket. Guards `behind_claimed` and `items_untouched` |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestClaimedUnmoved` (item) | Keep | `behind_claimed` off: "PA-1 is flagged <nil>; want claimed_unmoved", on both engines. It covers the mark at the claim's taking and then at the entry into ready, the holder's `behind=me`, clearing on a move to in-progress and on `claim.release`, and a person's claim flagging nothing. The view, the snapshot and the card agree at each read (`behindOf`) |
| `TestItemsUntouched` (item, fake clock) | Keep | `items_untouched` off: "PA-1 is flagged <nil>; want items_untouched", on both engines. One change and 31 minutes, then a second change and no time, are not flagged; 31 minutes after the second, it is, under the holder's `behind=me`; `item.settle` keep clears it. The holder renews between clock steps so its session and claim stay live |

Each guard is red only in its own test. The cases are in `internal/item/guardcases.txt`, on both engines.

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/item`, `gofmt -l internal/item` | Clean, in the shared tree with B1's edits in flight |
| `go test ./internal/item` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), both engines | Pass (19.1 s) |
| `go test ./internal/claim ./internal/ticket ./internal/needs ./internal/digest`, both engines | Pass (29.5 s, 207.3 s, 31.1 s, 10.8 s) |
| The red runs above, with `-tags guardtest` | Red as listed, on both engines |
| `go test ./tools/namescan/` | Pass (9.7 s) in a `git archive` copy of d9bc9b2c with B3's files |
| Typecheck, Vitest, the web build | Not run: no web file changed |

**R90 triage.**
- **B3-T11, test defect.** The first run renewed with an empty body; `claim.renew` requires `tickets`.
- **Found, for B1 (product defect, reproduced on committed code):** the world check fails after `claim.take`, a move and `claim.release`: "a ticket row that its events do not rebuild: updated_seq is 5, its events say 7" (and 8 against 9 on the released ticket). It reproduces in a `git archive` copy of d9bc9b2c with B3's files only, by adding `w.Check(t)` at the end of `TestClaimedUnmoved`, so it is in the committed claim code or the check's rebuild rule, not in the behind reasons, which write nothing. B3's two tests leave `w.Check` out until B1 fixes it.

**Plan gaps.**
- **B3-G13, defaults taken for the two reasons.** "Outside an active state" (R106; plan section 7; 3.md) is read as backlog, ready and review: a move into done or closed ends the claim. F5's "30 minutes have passed" is read as 30 minutes after the second change, which is also the flag's `since_seq`, so more changes do not move the Check row's day. Only an agent's claim counts (R106 flags tickets "to their agent"). For the coordinator to confirm.
- **B3-G14, the Check row's words for the new codes.** `behindWords` (`internal/ticket/behind.go:266`, B1's) holds only 2d's three, so a Check row for slice 3's reasons reads "Not moved: claimed_unmoved"; 3.md's words are "Not moved · claimed, unmoved". `api.Behind.Reasons`' doc (`internal/api/resume.go:128`) also lists only 2d's three. Both are B1's files.
- **B3-G15, `items_orphaned` has a place in the digest only.** Neither `api.Snapshot` nor `api.Digest` has a member for it. The owner's digest can mark its `my_open_items` rows through the existing `why` ("held by impl-2") in B3's `internal/digest`; the holder's snapshot (`internal/ticket/snapshot.go`) is B1's. Not built in this continuation (the context cap).

### B3 continuation 5

2026-11-03, a fresh B3 lane continuing from continuation 4's `STATUS.md`, on `slice-3` at bc6542e4, beside B1 in the same tree.

**Premise note.** The premise holds; nothing the open gaps wait on was ruled.

| Premise | What was read | Confirmed |
|---|---|---|
| Continuation 4's commits are d9bc9b2c, 3c083b69 and bc6542e4, recorded above | `git log`; *B3 continuation 4* | Yes |
| R200's items are built: rows at 400 with `holder` and `lease`, the agents row's "999+", the stream's 2,048-byte frame | `RowBudget = 400` (`internal/ticket/fit.go:26`), `ReadyRowBudget` measured from it (`:27`); `CountText` "999+" (`internal/api/ticket.go:365`); `StreamFrameBudget = 2048` (`internal/httpapi/stream.go:25`, `internal/api/claim.go:56`) | Yes: CM3-G7 is B3's; the rest are B1's, recorded built by B1 |
| No ruling after R200 touches B3's gaps | `slice-3`'s rulings end at R200; R201 to R205 on `phase-2-build` are design documents, hotfix-batch-3 and arcs, and name no B3 gap, notice, notification, digest or orphaned item | Yes |
| The gaps the rest waits on still stand | `core.Reply` carries no session (`internal/core/types.go:253`, B3-G10); `api.Digest` has no claims part (`internal/api/resume.go:244`, B3-G12); `server.restarted` and `clock.jumped` are not declared events (B3-G9); `internal/app/app.go:67` wires no `view`, `notice` or `restart`, and no `ratelimit` package exists (B3-G3) | Yes: notices, rate limits, restart, the digest's claims part and the view operations' serving stay behind them |
| `items_orphaned` can mark the owner's `my_open_items` rows in B3's `internal/digest` | `digest.Read` builds the rows from `ticket.OpenItemsMine` (`internal/digest/digest.go:188`); `api.DigestRow.Why` "why it is listed" (`internal/api/resume.go:290`); live is active, unexpired, its session open (`internal/claim/row.go:52`); `digest → claim` is a declared edge (plan section 10) | Yes |

**Plan:** `items_orphaned` (O11 F5; plan section 4) in `internal/digest`: a `my_open_items` row whose ticket has a live holder other than the reader, which does not own the item by its acting role either, reads "held by" the holder's handle in its `why`, after "role X" when the item is owned by role. One set-based query a workspace reads the live holders of the reader's item tickets, at the digest's own `now`, with `claim.Live`'s condition (any actor, person or agent). Guard `items_orphaned`; `TestOrphanedItems` in `internal/digest`, through both `digest.get` and `session.start`'s digest. The holder's snapshot half stays B1's (B3-G15). Everything else stays behind its gap.

**Verification standard:** the test red with the guard off, on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); the guard in `internal/digest/guardcases.txt`; `go build`, `go vet`, `gofmt`, `go test ./tools/namescan/` in a `git archive` copy.

**Commits.**

| Commit | What |
|---|---|
| aaa835b7 | This continuation's premise note and plan |
| 96719907 | `items_orphaned` (O11 F5) in `internal/digest/digest.go`: a `my_open_items` row whose ticket has a live holder other than the reader, which does not own the item by its handle or its acting role, reads "held by" the holder's handle in its `why`, after "role X" for an item a role owns ("role implementer, held by lead"). `heldByOthers` reads the live holders of the workspace's tickets with open items in one query, none when the reader owns no open item there, with `claim.Live`'s condition (active, unexpired, its session open) at the digest's `now`, so `session.start`'s digest and `digest.get` read alike without a clock in the context. The reader's other session holding the ticket does not orphan it. No new import: `digest` reads the claim table by SQL. Guard `items_orphaned` |
| 8a9d90fa | `TestOrphanedItems` also reads the digest of the owner's second session while its first, renewed in the same step, holds the ticket: no row is marked |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestOrphanedItems` (digest) | Keep | `items_orphaned` off: "while lead holds it: my_open_items' why is ["" "role implementer"]; want ["held by lead" "role implementer, held by lead"]", on both engines. It covers the owner holding (no mark), nobody holding (no mark), a person holding (both rows marked, through `digest.get` and `session.start`'s digest), and another implementer holding (the handle's item marked, the role's item not). The owner's second session, with its first holding (8a9d90fa), is not red with the query's `c.actor_id <> ?` removed (run in a `git archive` copy): the handle and acting-role match already leave both rows unmarked. The filter decides only when the same agent holds in another role than the reader's session acts in, which this test does not reach, so that case is inferred from the query |

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/digest`, `gofmt -l internal/digest` | Clean |
| `go test ./internal/digest` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), both engines | Pass (4.1 s at 96719907; 3.8 s at 8a9d90fa) |
| `go test ./internal/item ./internal/apitest ./internal/cli`, both engines (the other readers of `my_open_items`) | Pass (40.9 s, 93.9 s, 38.6 s) |
| `scripts/guard-check.sh ./internal/digest` under `scripts/with-postgres.sh` | 5 cases, every case as expected; 14 tests pass, 0 PostgreSQL skipped |
| `go test ./tools/namescan/` | Pass (9.7 s) in a `git archive` copy of 96719907 |
| `go test -run TestImportGraph ./internal/app` | Fails, not on this change: "internal/restart: not in the fixed import graph" and the same for `internal/view` (B1-T7; B3-G17 below) |
| Typecheck, Vitest, the web build | Not run: no web file changed |

**R90 triage.**
- **B3-T12, test defect.** The first run added both items with the same text, and the digest listed one row; the texts differ now.
- **B3-T13, plan gap (B3-G17).** `TestImportGraph` fails on `slice-3` with B3's `view` (B1-T4) and `restart` (ccc11f39) packages, which the fixed graph (`internal/app/importgraph_test.go:83`, B1's file) does not place. Their imports: `view` → `api`, `canon`, `clock`, `core`, `deps`, `problem`, `registry`, `store`; `restart` → `store` (`go list -f '{{.Imports}}'`).

**Plan gaps.**
- **B3-G16, `items_orphaned`'s defaults.** A live holder of any kind counts, a person or an agent (F5 says "someone else"; `claimed_unmoved` counts agents only); the reader's own other session does not orphan its items; an item a role owns is not orphaned while the holder acts in that role; the mark is the row's `why`, so the part's count and order are unchanged and the fit cuts it as it cuts any `why`. The holder's snapshot half stays B1's (B3-G15). For the coordinator to confirm.
- **B3-G17, the fixed import graph.** `internal/view` and `internal/restart` need places in `TestImportGraph`'s graph, and `internal/ratelimit` one when it is built (`notice`'s is there). Until then `go test ./internal/app` fails. B1's file; the coordinator places them.
- **B3-G18, the soak's races and the load test.** Plan section 10 gives B3 `tools/soak` and `tools/load`, but its *Delivers* column and this lane's brief name neither; section 7 describes the soak's slice 3 races (line 126) and the pre-registered load test (line 181), and the integration lane runs them. No B3 continuation has built them. For the coordinator to assign.
- **Not built, each behind its gap:** `notice.For` and its splice into each session-token reply, and rate limits (B3-G10); `server.restarted`, `clock.jumped` and the start-up check's caller (B3-G9); the digest's claims part and WIP line (B3-G12); serving `view.*` and wiring `notice`, `restart` and `ratelimit` (B3-G3); sign-in activity (B3-G7); the stream's `not_found` and its OpenAPI (B3-G1, B3-G2).

### B3 continuation 6

2026-11-03, on `slice-3` from b9c22424, beside B1 in the same tree. Its premise note is at this section's top (*B3 continuation 6: premise note*): R207 rules B3's gaps, and B1 finishes first, so this continuation edits only B3's files.

**Commits.**

| Commit | What |
|---|---|
| be00d0eb | This continuation's premise note and plan |
| 74638889 | `notice.For` (plan ruling 9, A4, S2) in `internal/notice/notice.go`: a session's notices derive on read from each workspace's events after its notice mark, in the workspaces where it held claims. Its claims taken over, broken, revoked or expired by someone else come first, then decisions superseded on, or answered about (R105), a ticket it holds, each in the contract measurement's text (`TestM3Notices`), ordered by kind, then time. An event the session made itself tells it nothing. `Fit` keeps the first notices whose member `,"notices":[...]` fits the budget, the rest giving way to "+n"; `Member` measures it. The mark moves to the workspace's head as `For` reads. `internal/seen/seen.go`: `SawNotice` and `NoticeSince` keep `notice_seq` beside `seq` (ruling 16), and `Flush` writes both, a notice mark alone starting its row at `seq` 0. `notice` may not import `seen`, so `UseMarks` takes seen's two functions, and `For` refuses until app sets them. Guards `notice_claim_lost`, `notices_fit` |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestNoticeClaimLost` (notice) | Keep | `notice_claim_lost` off: "after a takeover: notices []; want ["PA-1 taken over at 09:00 by coord-1 on host-3: stop, and read its snapshot."]", on both engines. It covers no notice while holding, a takeover once and not again, a break by the lead, a decision about a held ticket raised (no notice) and answered (one), and the flush writing `notice_seq` at the head with `seq` left 0 |
| `TestNoticesFit` (notice) | Keep | `notices_fit` off: three takeover notices returned whole (246 bytes) instead of two and "+1" (173), on both engines. It also checks a budget that holds only "+1", and one that holds nothing |

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/notice ./internal/seen`, `gofmt -l internal/notice internal/seen` | Clean |
| `go test ./internal/notice` with `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), both engines | Pass (10.5 s) |
| `go test ./internal/feed ./internal/digest`, both engines (`seen`'s other readers) | Pass (35.2 s, 6.0 s) |
| `scripts/guard-check.sh ./internal/notice` under `scripts/with-postgres.sh` | 3 cases, every case as expected; 6 tests pass, 0 PostgreSQL skipped |
| `go test ./tools/namescan/` | Pass (10.7 s) in a `git archive` copy of 74638889 |
| Typecheck, Vitest, the web build | Not run: no web file changed |

**R90 triage.**
- **B3-T14, test defect.** `TestNoticesFit` first expected nothing from a 20-byte budget; `["+1"]` is 17 bytes and fits, so the test now checks 20 (only "+1") and 16 (nothing).

**Plan gaps.**
- **B3-G19, `notice.For`'s defaults.** The workspaces read are those where the session held a claim; event notices are told once, the mark moving as `For` reads, so a reply lost after `For` loses its notices (the alternative, a mark moved after the reply is written, needs `For`'s caller to know each workspace's head); `notice_seq` starts at 0 for a new session and never inherits an ended session's mark; a decision answered on a held ticket, rather than about it, is not told; the clock in a notice is UTC. Two to rule: the mark moves to the head before the fit, so a notice cut to "+n" is never told later (moving it only to the last kept notice would repeat, not drop, as ruling 9's "at least once" asks); and a held ticket is one with an active claim row, not `claim.Live`'s condition, so an expired claim not yet reaped still draws decision notices. For the coordinator to confirm.
- **B3-G20, the notices `notice` cannot reach.** The idle warning needs `claim`'s health and the workspace's idle limit, which `claim` does not export (B1's file); the behind notice and F6's `items_untouched`, `items_changed` and cues need `ticket` and `item`, which `notice` may not import (`internal/app/importgraph_test.go:92`); the client version notice needs the server's version, which no package `notice` may import carries. Each needs an export or an edge in B1's files, or a hook that app sets.
- **Not tested:** the superseded, revoked and expired notices (built beside the tested takeover, break and answer; their texts are the measured ones).
- **Not built, each after B1's continuation (R207):** the splice of `notice.For` into each session-token reply and `UseMarks`' wiring (B3-G10, B3-G3); rate limits (B3-G10); `view`, `notice`, `ratelimit`, `restart` in app and the import graph (B3-G3, B3-G17); `clock.jumped`, `server.stopped`, `server.restarted` and the start-up check's caller (B3-G9); the digest's claims part and WIP line (B3-G12); `me.signins` and `sign_in_failed` (B3-G7); the stream's `not_found` and OpenAPI (B3-G1, B3-G2); `behindWords` (B3-G14); the holder's snapshot mark (B3-G15); `api.ItemCue`'s `line` and `item` (B3-G8); the `event (workspace_id, type, seq)` index (B3-G11). B3-G18 is the integration lane's (R207).

### B3 continuation 7

2026-11-03, on `slice-3` from c8a27836, after B1's continuation 20. Its premise note is at this section's top (*B3 continuation 7: premise note*). It stopped at the context cap; `STATUS.md` holds the rest of R207's list.

**Commits.**

| Commit | What |
|---|---|
| 1deeaab5 | This continuation's premise note and plan |
| f95b7716 | B3-G3, B3-G17: `view.Module()` joins `app.Modules`, so `view.*` is served by the app; `TestImportGraph`'s fixed graph places `view` among the features and `restart` (imports `store` only). The view tests run on the app's own modules |
| 80eecc97 | B3-G10: `core.Reply.Caller` is the actor stage 1 resolved (`internal/core/execute.go`, `batch.go`). `httpapi`'s `withNotices` (`internal/httpapi/notices.go`) adds `"notices":[...]`, `notice.For` within `NoticeBudget` 200, as the last member of a session token's JSON object reply; none due, the reply is unchanged; a failed read is logged and leaves it unchanged. `httpapi` reads them through `UseNotices`, set by app's new `notice-hooks` module, which also gives `notice` its marks in `seen`, so `httpapi` imports no feature package. Guard `notices_splice` |
| 5489fadb | B1-G32, B1-G37 (R210): `notice.For` tells the holder's session when `claim.released` records a person's move (`moved_to`) or close (`ticket_closed`): "PA-1 moved to in-review at 09:00 by lead, ending your claim: read its snapshot." / "PA-2 closed at …"; and tells the parking actor's sessions started before the event of `ticket.unblocked`: "PA-1, which you parked, is unblocked at 09:00: claim it to resume." It reads the workspaces where the session held a claim or its actor parked one. Guards `notice_claim_moved`, `notice_unblocked` |
| ef02099e | B3-G1, B3-G2: `event.stream` declares `not_found` (`internal/api/register.go`); its description's success is `text/event-stream` (`internal/httpapi/huma.go`'s `operation`). API regenerated |
| 5225fd6a | `needs`' approval helper has `pat` review before the move to `awaiting-approval` (B1-G43's case in B3's own package; test setup only) |
| 4d676940 | B3-G11: migration 11006, `event_type` on `event (workspace_id, type, seq)` |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestImportGraph` (app) | Keep (B1's) | At c8a27836: "internal/restart: not in the fixed import graph", the same for `internal/view` |
| `TestViews`, `TestViewRules`, `TestViewAuthority` (view) | Keep | Without `view.Module()` in `Modules`, in a scratch copy: "view.save is declared, but its handler is not built yet" |
| `TestNoticesInReply` (notice) | Keep | `notices_splice` off, both engines, and `noticeHooks()` left out of `Modules` (scratch copy): "after a takeover: notices []; want ["PA-1 taken over at 09:00 by coord-1 on host-3: stop, and read its snapshot."]". It also checks no member while holding, none on the reply after, none on a person's reply |
| `TestNoticeClaimMoved` (notice) | Keep | `notice_claim_moved` off, both engines: no notice after the person's move. Covers the move and the close, each told once |
| `TestNoticeUnblocked` (notice) | Keep | `notice_unblocked` off, both engines: "after the last wait closed: notices []; want ["PA-1, which you parked, is unblocked at 09:00: claim it to resume."]" |
| `TestNoticesFit` (notice) | Keep, changed | Its claims are all taken before any takeover: the agent's `claim.take` reply now carries the notices due, so taking after a takeover consumed them ("three takeovers in 200 bytes: [PA-3 …]") |
| `TestEventStream/refused_before_it_starts` (feed) | Keep, extended | Without the declaration (scratch copy): "event.stream returned not_found, which its Errors does not declare" (500) |
| `TestStreamOpenAPI` (httpapi) | Keep | At ef02099e's parent: "event.stream's 200 is described as [application/json]; want text/event-stream only" |
| `TestNotificationIndex` (needs) | Keep | Without 11006 (scratch copy): "event_type indexes: 0; want 1" |

`scripts/guard-check.sh ./internal/notice` under `scripts/with-postgres.sh`: 9 cases, every case as expected.

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of each package touched | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | `notice`, `httpapi`, `core`, `claim`, `identity` (271 s, `-timeout 30m`), `app`, `view`, `feed`, `digest`, `cli`, `item`, `needs`, `store`, `store/migrations` pass |
| The same: `apitest` | `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` fail with `review_required` at `upgrade_test.go:761`, as recorded before this continuation (B1-G43); every other test passes. So migration 11006 is verified by `store/migrations` and `TestNotificationIndex` only: the upgrade over a loaded fixture is untested until B1-G43 clears |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh` | "API drift: none" |
| Typecheck | Clean (after `schema.d.ts` changed) |
| Vitest, the web build | Not run: `schema.d.ts`'s change is an operation's response media type; no web source changed |
| `go test ./tools/namescan/` | Pass, in a `git archive` copy of 4d676940, and again at the record's last commit |

**R90 triage.**
- **B3-T15, environment.** The first run of `identity` with five other packages hit `go test`'s 10-minute default at 601 s under load (its record is 462 to 487 s); rerun alone with `-timeout 30m`, it passed in 271 s.
- **B3-T16, test defect.** `TestNoticeClaimMoved` first moved a ticket the agent had not taken into its active state, refused `transition_not_allowed`; the agent now takes it with `move_to`.
- **B3-T17, test defect.** `TestNotificationIndex` first also asserted SQLite's query plan, which chose the primary key's index for the read; the test checks the index exists on both engines, the planner's choice is not asserted.
- **B3-T18, plan gap (B1-G43).** `needs`' `TestNeedsMeSections` and `TestCheckSources` failed `review_required` at the move to `awaiting-approval`; 5225fd6a has a reviewer submit first, in B3's own test file.

**Plan gaps and deviations.**
- **B3-G21, the splice's defaults.** Notices ride on JSON object replies to a session token only (a file reply, a batch's array or a stream frame carries none); `session.start` is called with a connection or personal token, so the splice never reaches it, and its own `notices` field stays unfilled (identity fits it, nothing fills it): a new session has no claim to be told about until its first claim; the 200 bytes are on top of each reply's own budget. For the coordinator to confirm.
- **B3-G22, the unblocked notice's reach.** It goes to every open session of the parking actor that started before the event, the first reply of each telling it once; a session started after the unblock is not told (its digest's ready list shows the ticket). It ranks with the decision notices, after a lost claim.
- **B3-G23, the notice hooks start fail-open.** Plan section 10 has each package refuse to start with its hooks unset; `app.New` refuses without the claim hooks and the digest (`TestNewRefusesWithoutClaimHooks`, `TestNewRefusesWithoutDigest`), but not without `notice-hooks`: unwired, the server starts, `For` refuses and each session-token reply logs a warning and carries no notices. The next continuation adds the refusal (`httpapi.Notices() == nil` or `notice`'s marks unset; guard `notice_hooks`, its cases in `internal/app/guardcases.txt`).
- **Deviation:** Vitest and the web build were not run though `schema.d.ts` changed: the change is one operation's response media type, and the typecheck of both `tsconfig`s is clean.
- **Deviation:** B1-G32 and B1-G37 are one commit (5489fadb), each with its own test and guard; R210 asks for one commit each.
- **Not built, for the next continuation (`STATUS.md`):** B3-G9 (the three system events and the start-up check's caller and flag); B3-G12; B1-G36; B3-G14; B3-G15; B3-G8; B3-G7; rate limits (A13) and `ratelimit`; tests for the superseded, revoked and expired notices; B3-G19 and B3-G20 stand.

### B3 continuation 8

2026-11-03, on `slice-3` from e00a1e64. Its premise note is at this section's top (*B3 continuation 8: premise note*). It stopped at the lane's call cap; `STATUS.md` holds the rest of R207's list.

**Commits.**

| Commit | What |
|---|---|
| f995654c | This continuation's premise note and plan |
| b8e94cfa | B3-G23: `app.New` refuses to start when `httpapi.Notices()` is unset or `notice.MarksSet()` is false (the notice-hooks module sets both). Guard `notice_hooks` |
| 6152dea6 | B1-T5: `api`'s `TestNoSchemaLinkInResponses` checks `event.stream` by its status and headers (200, `text/event-stream`, no `Link`) and closes the body unread; test only |
| ead07a42 | B3-G9: `server.restart`, `server.stop` and `clock.jump` are SystemOnly (`internal/api/restart.go`, `api.SystemSpecs`), mounted in `httpapi`'s typed list. `restart` is a feature module: its `Start` runs `server.restart` in each workspace with an active claim, which calls `claim.ExtendAll` through `restart.UseExtender` (set by the claim-hooks module, checked with the claim hooks) and records `server.restarted` with `start` and `extended`; its `Stop` (at `App.Close`, after the HTTP server and the jobs) records `server.stopped` with `live`, the live claims; its job `restart.clock_watch` (every second) records `clock.jumped` with `jump_ms` in every workspace when the wall clock's step since its last reading differs from the monotonic clock's by more than 2 s. `app.New` calls `restart.CheckClock` with `Options.AcceptClockBehind`; `baton serve` takes `--accept-clock-behind`. `TestImportGraph` places `restart` among the features. Guards `server_stopped`, `server_restarted`, `clock_jumped` |
| 71f56554 | `namescan`: the three commands' `ws` is never stored but as the event's stream |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestNewRefusesWithoutNoticeHooks` (app) | Keep | `notice_hooks` off, both engines: "neither: app.New started without the notice hooks". Covers either hook unset |
| `TestStopAndRestart` (restart) | Keep | `scripts/guard-check.sh ./internal/restart`: `server_stopped` off, no `server.stopped`; `server_restarted` off: "server.restarted in PA: []; want one, with extended 1", both engines. Checks the claim's new expiry, its holder's renewal, nothing in PB, and `w.Check` |
| `TestClockJumped` (restart) | Keep | `clock_jumped` off, both engines: "clock.jumped in PA after a 10 s step: []; want one". A 1 s step records nothing |
| `TestStartRefusesClockBehind` (app) | Keep | `clock_behind` off, both engines: "app.New started with the clock 10 minutes behind the newest event" |
| `TestSystemSpecs` (api) | Keep, changed | Lists the five SystemOnly specs |
| `TestNoSchemaLinkInResponses` (api) | Keep, changed | Before 6152dea6 it hung for its timeout reading `event.stream` (B1-T5) |

`scripts/guard-check.sh ./internal/restart` under `scripts/with-postgres.sh`: 8 cases, every case as expected.

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of each package touched | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | `api` (whole, with `TestNoSchemaLinkInResponses`), `restart`, `httpapi` (70 s), `cli` (57 s), `app` (83 s), `claim` (77 s), `notice`, `feed` (93 s) pass |
| The same: `apitest` (82 s), after the module's `Start` and `Stop` joined every world | `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` fail `review_required` at `upgrade_test.go:761` (B1-G43, as before); every other test passes. `identity` not run |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh` | "API drift: none"; the SystemOnly specs change neither file |
| Typecheck, Vitest, the web build | Not run: no web source and no generated file changed |
| `go test ./tools/namescan/` | Pass, in a `git archive` copy of 71f56554 |

**R90 triage.**
- **B3-T19, test defect (B1-T5, closed).** `api`'s `TestNoSchemaLinkInResponses` read every operation's body to its end, and `event.stream`'s never ends; 6152dea6 checks the stream by its headers.
- **B3-T20, test defect.** `TestStopAndRestart` first called `claim.renew` with a `key` path parameter; it takes `tickets` in its body.
- **B3-T21, plan gap in the build, fixed.** `TestEveryOperationMounted` and `namescan` require every declared input's mount and text fields: the three SystemOnly inputs joined `httpapi`'s typed list (ead07a42) and `namescan`'s never-stored list (71f56554).
- **B3-T22, environment.** One run waited out two of `waitload.sh`'s 9-minute windows at a load of 44 to 184 (another session's builds); run once the load fell under 16.

**Plan gaps and deviations.**
- **B3-G24, the system events' scope and object.** `server.stopped` and `server.restarted` are recorded only in workspaces holding an active claim (the plan says so for the restart; the stop follows it), `clock.jumped` in every workspace. Their object is `server` (`object_type` and `object_id`), with `version_after` 0: no row changes. Each world in a test now records `server.stopped` at its close when it holds a claim. For the coordinator to confirm.
- **B3-G25, the restart's wiring is tested through the functions it calls.** `TestStopAndRestart` calls `restart.Stopped` and `restart.Restarted`, which the module's `Stop` and `Start` call; no test restarts an app over a database with a live claim.
- **B3-G26, a wiring hook beyond section 10's fixed interfaces.** `restart.UseExtender(claim.ExtendAll)`, set by the claim-hooks module and checked with the claim hooks at start, so `restart` imports no feature package. For the coordinator to confirm.
- **B3-G27, every start and stop of the app records.** The module's `Start` and `Stop` run on every `app.New` and `App.Close`, not only `baton serve`'s: the setup-link command's start (`internal/cli/admin.go:92`) over a stopped server's database with active claims records `server.restarted` and extends them, and `server.stopped` at its close. That is a start, so it is kept.
- **B3-G28, the clock watcher under a fake clock.** `restart.clock_watch` runs only under `App.Serve`; it compares the app's clock with the monotonic clock, so a tool that runs `App.Serve` with a fake clock it advances would record `clock.jumped` on the tick after each advance. The soak serves through its own `http.Server` (`tools/soak/main.go:230`), so no job runs there; for the integration lane.
- **Deviation:** `api`'s and `namescan`'s test files are B1's, and R207 names neither; the two test-only changes (6152dea6 for B1-T5, which earlier records left to B3 and the coordinator, and 71f56554 for B3-G9) follow from them.
- **Not built, for the next continuation (`STATUS.md`):** B3-G12; B1-G36; B3-G14; B3-G15; B3-G8; B3-G7; rate limits (A13) and `ratelimit`; tests for the superseded, revoked and expired notices; the admins' clock banner (G1); B3-G19 and B3-G20 stand.

### B3 continuation 9

2026-11-03, on `slice-3` from 4aca0ddc. Its premise note is at this section's top (*B3 continuation 9: premise note*). It stopped at the lane's call cap; `STATUS.md` holds the rest of R207's list.

**Commits.**

| Commit | What |
|---|---|
| e8a1e0ad | This continuation's premise note and plan |
| 5d28db02 | B3-G12 (ruling 18, DR3-G4): `api.Digest` gains `claims`, second after the answers and cut after them: the claims the actor lost in its window (`claim.taken_over` from it, not to it, so a resume is no loss; `claim.broken` of it), newest first, "lost: lead took it over at 14:32, \"…\"", why `taken_over` or `broken`; then the live claims its other sessions hold, "held by your session s_…, <state>, lease N min left", why `resume: claim.takeover resume=true`; call `ticket.list claimed_by=me`. `DigestHeader.claims` holds a `DigestClaimsLine` per window (workspace, held, limit, role, role_held, role_limit), never cut. `baton session start` prints the line and the part as `digest-3.html` draws them. Guards `digest_claims`, `digest_claims_line` |
| 4d6e7a14 | B1-G36 (R210, F6): `snapshot.get?since_seq` answers `changed` (`api.SnapshotChanged`): `summary`, then the `items`, `waits` and `decisions` (keys) whose events name the ticket in (since_seq, as_of_seq], newest first, five ids in all, then `count` (CM3-G5). The parts make room for it; still over budget it goes whole, counted under `omitted.changed`. `notbuilt.go` and `TestSlice3ParametersRefusedUntilBuilt` go: since_seq was the last parameter R173 refused. Guard `snapshot_since` |
| 0ab9c6c3 | B3-G14: the Check row says `claimed_unmoved` "Not moved: claimed, unmoved" and `items_untouched` "Not moved: items untouched"; the CLI's behind part adds what to do; `api.Behind.Reasons`' doc names all five, with 3.md's "Not moved · claimed, unmoved" |
| 74c4e87d | B3-G15 (F5): `api.ItemBrief` gains `why`; the live holder's snapshot (its actor, any session) marks each open item another person, agent or role owns, "owned by rev-1", "owned by role reviewer". Guard `snapshot_others_items` |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestDigestClaims` (digest) | Keep | `digest_claims` off, both engines: "claims {Rows:[] Count:0 …}; want [PA-2 PA-1 PA-3] broken, taken over, then held by the other session"; `digest_claims_line` off, both: "the header's claims lines []". Covers the resume (the first session's `digest.get` after its claim is resumed lists it held, count 3) |
| `TestDigestFitAtLimits` (digest) | Keep, changed | Adds 50 claims rows and 10 claims lines: 6,035, 6,030, 6,017 and 6,137 bytes after the cut; floors 4,100, 4,095, 4,094, 4,077, as the contract measured |
| `TestDigestText` (cli) | Keep, changed | Adds the claims lines, the claims part (5d28db02) and a `claimed_unmoved` row (0ab9c6c3). Against 4d6e7a14's `cli`, in a `git archive` copy, it fails on the row's words ("the digest in words"); the claims part's printing was not run red apart (before 5d28db02 the test does not compile) |
| `TestSnapshotSinceSeq` (ticket) | Keep | `snapshot_since` off, both engines: "nothing changed since 2: changed <nil>; want it empty" |
| `TestBehindWords` (ticket, internal) | Keep | In a `git archive` copy of 0ab9c6c3's parent: "claimed_unmoved reads \"\" on the Check row" |
| `TestSnapshotOthersItems` (ticket) | Keep | `snapshot_others_items` off, both engines: "the holder's snapshot marks map[… rev-1: …]; want … rev-1:owned by rev-1 …" |
| `TestSlice3ParametersRefusedUntilBuilt` (ticket) | Deleted | Every parameter it refused is built |

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of each package touched | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | `digest`, `cli` (30 s), `api` after 5d28db02; `ticket` (366 s) and `api` after 4d6e7a14; `ticket` (231 s) and `api` after 74c4e87d: pass |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh` after each declaration | "API drift: none" |
| `npm run -s typecheck` in `web/` after each regeneration | Clean |
| `go test ./tools/namescan/` | Pass, in a `git archive` copy of 74c4e87d |
| Vitest, the web build, Playwright | Not run: no web source changed, only the generated types |

**R90 triage.**
- **B3-T23, test defect.** `TestDigestClaims` first expected a 120-minute lease after the resume; `claim.takeover`'s lease defaults to 15 minutes, so the test names `ttl_s`.
- **B3-T24, test defect.** `TestSnapshotOthersItems` first read an item added with no owner as unowned; `item.add` gives it to its adder, so the lead's item is marked "owned by lead", as F5 asks.

**Plan gaps and deviations.**
- **B3-G29, what the digest counts as lost.** Takeovers and breaks only, the two with who and why (3.md: "each with who ended it and the reason"). An expiry, a revocation and a person's move that ends the claim reach the session as notices (`notice.For`), not as digest rows. For the coordinator to confirm.
- **B3-G30, `changed`'s cut and count.** Measured with the parts, which make room for it, and dropped whole only when the snapshot is still over budget after every cut; that drop has no test (it needs a snapshot at the floor with `since_seq`). Its `count` is read as the ids past the five listed (CM3-G5's "5 ids in all, then a count"), not as all of them, as a digest part's `count` is. Its decisions branch (a decision event's `object_id` is the decision's id, `internal/decision/lifecycle.go:81`, read back to its key) has no test yet. For the coordinator to confirm the count's reading.
- **B3-G31, the Check row's words.** The row keeps 2d's form, "Not moved: claimed, unmoved"; 3.md's "Not moved · claimed, unmoved" is the board badge's, and `api.Behind.Reasons`' doc quotes it. The web's words (`web/src/lib/behind.ts`) are B2's.
- **Deviation:** the CLI's digest (`internal/cli/digest.go`, B1's) prints the claims line and part (B3-G12) and the two reasons' words (B3-G14); R207 names the digest's parts and `behindWords`, and the CLI prints both. The resume call sits on the row's line, not under it as `digest-3.html` draws it, and a taken-over row has no second line ("Your notes and items stay. Do not write to it as holder."); both for the next continuation.
- **Deviation:** `notbuilt.go` and its test (B1's) are deleted with B1-G36, since `since_seq` was the last parameter they refused; `api.ItemBrief` (`internal/api/item.go`) gains `why` for B3-G15, the member the holder's snapshot marks through. Two edits were made by script (the digest's types in `internal/api/resume.go`; an import line in `snapshot_test.go` and a rename in `snapshot.go`), each checked by `gofmt`, the build and the suites.
- **Not built, for the next continuation (`STATUS.md`):** B3-G8; B3-G7; rate limits (A13) and `ratelimit`; tests for the superseded, revoked and expired notices; the admins' clock banner (G1); B3-G19 and B3-G20 stand.

### B3 continuation 10

2026-11-03 to 2026-11-04, on `slice-3` from 48362297. Its premise note is at this section's top (*B3 continuation 10: premise note*). It stopped at the lane's call cap after 977b7568 and wrote no record; continuation 11 wrote this one from its commits and its runs' logs.

**Commits.**

| Commit | What |
|---|---|
| 08d5a286 | This continuation's premise note and plan |
| d3bae845 | The CLI's claims part (`internal/cli/digest.go`, B1's) prints under a row taken over "Your notes and items stay. Do not write to it as holder.", and under a row another session holds the resume call on its own line, as `digest-3.html` draws them; `TestSnapshotSinceSeq` adds a decision that blocks the ticket, named by its key beside its wait |
| 977b7568 | B3-G8: `api.ItemCue` gains `line` (1-based in its source) and `item` (the open item of the ticket that says the same, the first by position); a cue only a settled item says is still left out. `ExtractLines` is `Extract` with lines. Guard `cues_match` |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestCuesDeterministic` (item) | Keep, changed | `cues_match` off, both engines: every cue's `Line` 0 and "add a test" missing; want lines 1, 2, 4, 1, 2, 2 and "add a test" naming its item |
| `TestSnapshotSinceSeq` (ticket) | Keep, changed | The decisions case: first red on both engines with "want one wait and decisions [PA-D1]", the test's own defect (B3-T25); green after on both engines |
| `TestDigestText` (cli) | Keep, changed | The taken-over row's second line and the resume call's own line; not run red apart |

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of each package touched | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | `ticket` after d3bae845; `cli` (46 s), `item` (43 s) and `api` (7 s) after 977b7568: pass |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh` after 977b7568 | Regenerated; "API drift: none" |
| Vitest, the web build, Playwright | Not run: no web source changed, only the generated types |

**R90 triage.**
- **B3-T25, test defect.** The decisions case first raised a decision that did not block the ticket; `decision.raised` names only the tickets it blocks, so `since_seq` rightly named none. The test raises a decision that blocks the ticket.

**Plan gaps and deviations.** Continuation 10's `STATUS.md` names B3-G32 and B3-G33 without their text; they are read here as the two readings 977b7568 makes.
- **B3-G32, a cue's `item`.** R207 says the matching open item's key; an item has no key, so `item` is its id, the first open item by position when several say the same. For the coordinator to confirm.
- **B3-G33, a cue's `line`.** 1-based in its source; a hand-off's next steps are counted after its body, one a line, as the hand-off reads. For the coordinator to confirm.
- **Not built, for the next continuation (`STATUS.md`):** B3-G7; rate limits (A13) and `ratelimit`; tests for the superseded, revoked and expired notices; the admins' clock banner (G1); B3-G19 and B3-G20 stand.

### B3 continuation 11

2026-11-04, on `slice-3` from 977b7568. Its premise note is at this section's top (*B3 continuation 11: premise note*). It stopped at the lane's call cap after the first of B3-G7's two commits; `STATUS.md` holds the rest.

**Commits.**

| Commit | What |
|---|---|
| 68dab1c5 | This continuation's premise note, and *B3 continuation 10*'s record |
| e41e85cc | B3-G7, the account's sign-in activity: `signIn` (`internal/identity/account.go`, B1's) records `signed_in` (`core.SecSignedIn`) in `security_event` with the account, the new credential and the address, for setup, `auth.login` and the reset and invitation links; `checkLogin`'s refusals (`refuseLogin`) name the account the handle names and the operation `auth.login`. `security_event.list` keeps to refusals. `me.signins` (`GET /v1/me/signins`, `Creds: web`, `Access: Self`) pages the caller's own sign-ins and refused sign-ins of the last 90 days, newest minute first, 50 a page with B3-G6's cursor: `at`, `minute`, `address`, `client`, `result` (`signed_in`, `failed`, `throttled`), `count`, and `new` on a refused one whose address had no sign-in by the account in the 90 days before. Migration 11007: an index on `security_event (actor_id, minute)`. Guards `signin_record`, `sec_list_refusals`, `signins_own`, `signins_new` |
| bc244c7b | `TestRegistryDeclarations`' table of operations (`internal/api/api_test.go`) names `me.signins` (B3-T28) |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestSignInsRecorded` (secevent) | Keep | `signin_record` off, both engines: no row names lead's account; `sec_list_refusals` off, both: "security_event.list lists a sign-in: {… Code:signed_in … Address:198.51.100.30 …}" |
| `TestMeSignins` (secevent) | Keep | `signin_record` off, both: "lead's sign-in activity map[]"; `signins_own` off, both: "lists pat's failed sign-in"; `signins_new` off, both: the failures from 198.51.100.30, where lead signed in, read `fresh:true`; `sec_list_cursor` off, both: "50 rows over 2 pages; want 64" |

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of each package touched | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | After e41e85cc: `secevent` (11 s), `identity` (164 s), `httpapi` (80 s), `core` (143 s), `store` and `store/migrations`: pass; `api`: `TestRegistryDeclarations` failed (B3-T28). After bc244c7b: `api` (4 s): pass |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh` | "API drift: none" |
| `npm run -s typecheck` in `web/` | Clean |
| `go test ./tools/namescan/`, and `go build ./...`, in a `git archive` copy of e41e85cc | Pass |
| Vitest, the web build, Playwright | Not run: no web source changed, only the generated types |

**R90 triage.**
- **B3-T26, environment.** The first `secevent` run started after `waitload.sh` gave up at load 111 (the command chained the run with `;`, not `&&`); it passed. Every later run waited for a load under 16.
- **B3-T27, test defect.** `TestMeSignins` first dated its 60 rows and its row past 90 days by the wall clock, while the server reads the world's fake clock, so the old row fell inside the window; and it read pat's first row as the failure, where pat's own sign-in shares the minute and sorts first. The test reads `w.Clock` and finds pat's failed row by its result.
- **B3-T28, product defect (this lane's).** e41e85cc declared `me.signins` without its row in `TestRegistryDeclarations`' table of operations ("me.signins: declared, but not in plan section 2"); bc244c7b adds it.

**Plan gaps and deviations.**
- **B3-G34, what a sign-in row holds.** No `client` column: every sign-in with a password, a setup, invitation or reset link is the web's, so `client` is `web` on every row; a client that signs in otherwise needs the column. A refused sign-in is `auth.login`'s refusals only, `failed` (`unauthenticated`) or `throttled` (`rate_limited`); only `failed` will count toward `sign_in_failed`. A sign-in's row is recorded in its command's `Apply`, as the throttle's own reset is, so a sign-in whose transaction then fails leaves its row. A success in the same minute as a failure from the same address makes that failure's address known. For the coordinator to confirm.
- **Deviation:** `internal/identity/account.go` and `internal/core/types.go` (B1's) carry the recording and `core.SecSignedIn`; `internal/api/claim.go`, `register.go` and `internal/httpapi/huma.go` declare and mount `me.signins`. The two halves R207 names (rows written, rows read) are one commit, since the rows have no reader without `me.signins`.
- **Not built, for the next continuation (`STATUS.md`):** `sign_in_failed` on the bell (B3-G7's second commit, with its `new` by a marker); rate limits (A13) and `ratelimit`; plan section 7's `TestOneBehindNoticePerResponse`, `TestNoticeItemsChanged`, `TestSSEMatchesLongPoll`; tests for the superseded, revoked and expired notices; the admins' clock banner (G1); guards `backup_first` and `stale_flags`; B3-G19, B3-G20 and B3-G29 to B3-G34 stand.

### B3 continuation 12

2026-11-04, on `slice-3` from 6a1afc27 (*B3 continuation 11*'s record). Its premise note is at this section's top (*B3 continuation 12: premise note*). It stopped at the lane's call cap after B3-G7's second half and the rate limits; `STATUS.md` holds the rest.

**Commits.**

| Commit | What |
|---|---|
| ce0fb57b | This continuation's premise note |
| 30d30b4b | B3-G7's second half, `sign_in_failed` on the bell: `secevent.RefusedSignins` reads an account's sign-ins refused as `unauthenticated` (a throttled attempt checked no password), oldest first, each with its new-address flag. `notification.list` adds a row for each burst of five or more failures within an hour from addresses new to the account, in the last 30 days: "5 failed sign-ins to your account, from an address new to you, 09:12 to 09:40" (UTC; "addresses" when more than one), at the burst's last failure, id `signin:` and its first row's id. A sign-in row is new by the `notify` marker with no workspace, by time and id as Check's; `read_marker.set` takes that marker (`internal/needs/marker.go`), and `ReadMarkerSetBody`'s docs say so. Guard `signin_notice` |
| 39d2b1b4 | A13's rate limits (B3-G10's last part): the new `ratelimit` package counts each identified caller's requests and writes, 600 and 120 a minute per credential (a session token's with its connection's) and four times that per actor across its credentials, each allowance refilled evenly. Core asks it once a caller is admitted (`core.Config.Limit`, set by `app` from `config.RateRequests` and `RateWrites`), once an attempt, so a refusal is `429 rate_limited` with `Retry-After` before anything is read or written; a batch is one request and each item one write. Every operation with a credential declares `rate_limited` (`internal/api/errors.go`; `gen-api`). `ratelimit` joins `TestImportGraph`'s fixed graph as a feature. Test worlds (`internal/apitest/apitest.go`) and the soak run with the limits off. Guards `rate_credential`, `rate_actor` |
| d14bd580 | `ratelimit`'s import in its sorted place in `internal/app/app.go` (gofmt; found by this lane's `gofmt -l` after 39d2b1b4) |

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestSignInFailuresNotify` (needs) | Keep | `signin_notice` off, both engines: "five failed sign-ins within an hour from a new address: [] (0 new), want one new row …" (`3-work/b3/c12-red-signin_notice.log`) |
| `TestCredentialLimit` (ratelimit) | Keep | `rate_credential` off: "the connection's 121st write in a minute: wait -1 ms, want 500" (`c12-red-rate.log`) |
| `TestActorLimit` (ratelimit) | Keep | `rate_actor` off: "lead's 481st write in a minute, on a fresh credential: wait -1 ms, want 125" |
| `TestRateLimitedRefusal` (ratelimit) | Keep | `rate_credential` off, both engines: the fourth `ticket.create` in a minute answered 201 (`c12-red-rate-world.log`); before `rate_limited` was declared it answered 500 "returned rate_limited, which its Errors does not declare" |

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of each package touched | Clean after d14bd580 |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines, continuation 11's after bc244c7b | `identity` (164 s), `httpapi` (80 s), `core` (143 s), `store`, `store/migrations`, `api` (4 s): pass |
| The same, after 30d30b4b | `needs` (14 s), `secevent` (10 s), `api` (4 s): pass |
| The same, after 39d2b1b4's tree | `core` (252 s), `app` (191 s), `config`, `httpapi` (169 s), `needs` (100 s), `secevent` (44 s), `tools/soak` (13 s), `ratelimit`, `api`: pass; `apitest` (232 s): only `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` fail, on `review_required` (B1-G43, known, not B3's) |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh`, after each declaration | "API drift: none" |
| `npm run -s typecheck` in `web/` | Clean |
| `go test ./tools/namescan/`, and `go build ./...`, in a `git archive` copy of 39d2b1b4 | Pass |
| Vitest, the web build, Playwright | Not run: no web source changed, only the generated types |

**R90 triage.**
- **B3-T29, test defect (this lane's).** `TestCredentialLimit` first expected 479 more reads after the 121 writes and found 484: the 500 ms it advanced had refilled five requests. The test counts the reads until the refusal and wants 600 − 121 + 5.
- **B3-T30, product defect (this lane's), fixed in 39d2b1b4 before its commit.** The limiter's first refusal reached the client as `500 internal`, "ticket.create returned rate_limited, which its Errors does not declare": core's check of declared errors holds every refusal to its operation's list. `rate_limited` joins the common errors of every operation with a credential.
- **B3-T31, product defect (this lane's), fixed at d14bd580.** 39d2b1b4's import of `ratelimit` in `app.go` was out of order (`gofmt -l`).

**Plan gaps and deviations.**
- **B3-G35, the bell's sign-in rows and the web.** The web has no bell yet (only `web/src/pages/Needs.tsx` moves markers); its *Mark all read* must also move the `notify` marker with no workspace (`{scope: notify, at, id}`) to the newest sign-in row, or a `sign_in_failed` row stays new. *That was me* on the security page (3.md) is not built: the marker is the only way to clear it. A burst counts each failed minute's row whole, so a row of failures that straddles a burst's hour counts in it. For the UI lane and the coordinator to confirm.
- **B3-G36, rate limits in tests, the soak and the binary.** A test world's clock stands still, so A13's allowance in it never refills: worlds and the soak run with the limits off, and only `TestRateLimitedRefusal` turns them on. The binary has them on by default with no flag; a demo or Playwright spec that writes more than 120 times a minute with one credential now waits for `Retry-After` (the client honours it). A refusal is not recorded in the security-event stream (it is not marked through `Cmd.Refuse`). Session starts' 60 an hour and 16 live sessions per connection (A13's third row) are not in `ratelimit`. For the coordinator to confirm, and for the integration lane's `check-all` timings.
- **Deviation:** `internal/core/types.go` and `stages.go` (B1's) carry `Config.Limit` and the call after `admit`; `internal/api/errors.go`, `internal/config/config.go` and `internal/apitest/apitest.go` carry the declaration, the defaults and the test worlds' setting; `tools/soak/main.go` turns the limits off.
- **Not built, for the next continuation (`STATUS.md`):** plan section 7's `TestOneBehindNoticePerResponse`, `TestNoticeItemsChanged` (both behind B3-G20) and `TestSSEMatchesLongPoll`; tests for the superseded, revoked and expired notices; the admins' clock banner (G1); guards `backup_first` and `stale_flags`; B3-G19, B3-G20 and B3-G29 to B3-G36 stand.

### B3 continuation 13

2026-11-04, on `slice-3` from e34bb227 (*B3 continuation 12*'s record). Its premise note is at this section's top (*B3 continuation 13: premise note*). It builds every B3 item left that no ruling holds back; what is left is for the coordinator.

**Commits.**

| Commit | What |
|---|---|
| 340e0ff5 | This continuation's premise note |
| 8bb320e3 | Notice tests: `TestNoticeClaimExpired`, a lease that ran out while its session was away is told once, at the lease's end ("PA-1: your claim expired at 09:01: stop, and read its snapshot."); `TestNoticeSuperseded`, a decision about a held ticket superseded by a later answer is told after that answer's own notice, in the order of their events. The superseded notice gets its guard, `notice_superseded` |
| b43dd4d4 | A13's refusals join the security-event stream (plan section 2): `core`'s `limit` marks the limiter's refusal as its own and `rate_limited` joins `securityCodes`, so each is a row of its credential, code and minute, with the actor and the operation. The sign-in throttle's stay the identifier's to record. Guard `rate_record`; `TestRateLimitedRefusal` checks the row |
| fc085cae | `TestSSEMatchesLongPoll` (S6): an SSE client and an `event.list` long-poll get the same bytes for a ticket's create and a comment on it, each within 2 s of the write; a stream resumed with `Last-Event-ID` starts after it; `connection.revoke` closes the stream within 1 s, its last frame `session_ended` with `connection_revoked`. `pollSet.get` opens any path, `open` keeps `event.read`'s |

e34bb227 is continuation 12's record, which could not name itself.

**Tests and their red runs.**

| Test | Grade | Red run |
|---|---|---|
| `TestNoticeClaimExpired` (notice) | Keep | `notice_claim_lost` off, both engines: "after the reaper: notices []; want [\"PA-1: your claim expired at 09:01 …\"]" (`3-work/b3/c13-red-notice_claim_lost.log`) |
| `TestNoticeSuperseded` (notice) | Keep | `notice_superseded` off, both engines: only the answer's notice, no "PA-D1 on PA-1 was superseded by PA-D2" (`c13-red-notice_superseded.log`) |
| `TestRateLimitedRefusal` (ratelimit), extended | Keep | `rate_record` off, both engines: "security events for the two refusals: 0 rows … want one row of 2 … at ticket.create" (`c13-red-rate_record.log`) |
| `TestSSEMatchesLongPoll` (feed) | Keep | `stream_resume` off, both engines: the resumed stream began with `ticket.created` again (`c13-red-stream_resume.log`); `feed_auth` off: "the stream's last frame: nothing within 3s" after `connection.revoke` (`c13-red-feed_auth.log`) |

**Guards the plan names, mapped (plan section 4: under its name, or mapped to the guard that protects the same claim).** `sse_resume` is `stream_resume` and `sse_revoke` is `feed_auth`, both now with `TestSSEMatchesLongPoll` in `internal/feed/guardcases.txt`; `stale_flags` is `claim_flags` (`internal/ticket/claimflags.go:14`, c6b6202d), which leaves out every claim flag, stale among them.

**Checks.**

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of each package touched | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | After 8bb320e3: `notice` (10 s). After b43dd4d4: `ratelimit` (5 s), `secevent` (11 s), `core` (94 s). After fc085cae: `feed` (49 s). All pass (`3-work/b3/c13-*.log`) |
| `go test ./tools/namescan/`, and `go build ./...`, in a `git archive` copy of 79e7347c (this record's first commit) | Pass (14 s) |
| `gen-api`, `check-api-drift`, the typecheck | Not run: nothing declared in `internal/api` |
| Vitest, the web build, Playwright | Not run: no web source changed |

**R90 triage.**
- **B3-T32, test defect (this lane's).** `TestNoticeSuperseded` first wanted the superseded notice before the answer's; `For` tells notices of one rank in their events' order, and the answer comes first. The test wants that order.
- **B3-T33, test defect (this lane's).** `TestSSEMatchesLongPoll` first compared the stream with `event.read`'s long-poll (`/v1/workspaces/PA/events`), whose events leave out `workspace`; the stream is `event.list`'s (ruling 15), whose events carry it. The test long-polls `event.list`.
- **Load.** One wait gave up at load 20 (another session's builds); the next passed at 15. Nothing was rerun for load.

**Plan gaps and deviations.**
- **B3-G37, the revoked notice has no reader.** `deathOf` revokes a claim only when its session closed first (`internal/claim/reap.go:135`), so `notice.For`'s "your claim was revoked" is due to a session that gets no more replies. It stays (a session that ends with a claim is told nothing new), untested. For the coordinator to confirm.
- **B3-G38, G5's backup before migrating.** Plan section 1 (line 56) puts it in slice 3 and section 7 names `backup_first`, but section 10 gives it to no builder; `internal/store` is neither B1's nor B3's, and its settings (`VACUUM INTO` before an SQLite migration, the last three kept, a refusal below 1.2 times the free space, coverage item 19) are a recommendation, not a ruling. The plan's cut line documents it by hand. Not built; for the coordinator to assign.
- **B3-G39, the admins' clock banner (G1).** The server side is built: `clock.jumped` is in each workspace's stream (`internal/restart/restart.go:170`), readable through `event.list` with `types=clock.jumped`. The banner has no page among slice 3's designs, so it is a UI item for a design and the UI lane. For the coordinator.
- **B3-G20 stands:** `TestOneBehindNoticePerResponse` (`behind_notice`) and `TestNoticeItemsChanged` (`notice_items_changed`) need `ticket` and `item`, which `notice` may not import (`internal/app/importgraph_test.go:92`); a hook `app` sets would do it, an edit to B1's `app` that R207 does not name. B3-G19 and B3-G29 to B3-G36 stand.
- **Deviations:** `internal/core/stages.go` (B1's) carries `rate_record` and the mark, under R207's B3-G10 (the rate limits); S6's "text and comment" is read as their events, since an event carries no ticket text.

## Integration

### Premise note

2026-11-04, on `slice-3` from c8abfc4e (*B3 continuation 13*'s record).

| Premise | Where it holds | Confirmed |
|---|---|---|
| B1's parts are built and recorded | *B1 Claims server*, continuation 20 last; the lease's `Require` (`internal/claim/lease.go:26`): an agent's write on a ticket in an active state needs its session's live claim, a plain move does not | Yes |
| B3's parts are built and recorded | *B3 Feed, notices, operations*, continuation 13 last; `notice.For` (`internal/notice/notice.go:86`); the stream (`internal/httpapi/stream.go`) | Yes |
| R200's items are built: rows at 400 with `holder` and `lease`; the agents row's "999+"; `session.start`'s cut; the small acknowledgements; the stream's frame; the card's members | `RowBudget = 400`, `ReadyRowBudget` from it (`internal/ticket/fit.go:26`, `:27`); "999+" (`internal/api/ticket.go:354` to `:360`); acting roles, then notices (`internal/identity/fit.go:175`, `internal/api/connection.go:324`); `ClaimOut` (`internal/api/claim.go:40`) and `ReviewSubmitOut` (`:183`); `StreamFrameBudget = 2048` (`internal/httpapi/stream.go:25`); the card's members typed (`internal/api/ticket.go:331`) under `TestCardTitleAtWriteLimits` (`internal/ticket/size2c_internal_test.go:102`) | Yes |
| What is left is this lane's | B3-G20's hook and its two tests, and B3-G38's backup, are not built (*B3 continuation 13*, plan gaps); `tools/load` does not exist; `tools/soak` has no claim race (`grep claim tools/soak` finds nothing); `internal/apitest/testdata/` has no `2d-world.json`; `demo/slice-3.sh` does not exist | Yes |
| R203 is not on `slice-3` | The rulings end at R200 here; R203 and R217 are read from `phase-2-build`. `DecisionOption.images` (`internal/api/decision.go:121`) and `DecisionImage.caption` (`:191`) are as R203 describes; `phase-2-build`'s changes to the decision files (R197, R198) touch neither | Yes |

**No merge.** The task merges `phase-2-build` into `slice-3` when R203 is not there; both lane contracts say never merge, so R203's part is built on `slice-3` as it stands, and the merge stays the full check's (plan section 10, stage 6).

**Plan, one commit an item:** (1) B3-G20: a hook `app` sets, through which `notice` reads a held ticket's behind reasons and its items' changes, with `TestOneBehindNoticePerResponse` and `TestNoticeItemsChanged`; (2) the fixture from 1611fd16 and `TestUpgradeFrom2dWorld`; (3) the earlier demos and specs claiming first (R85d); (4) `demo/slice-3.sh` in `check-all`; (5) the soak's claim races; (6) the load test's pre-registration; (7) the README; (8) R203's descriptions and warnings; (9) B3-G38's backup.

**Verification standard.** Each behavioural claim has a test red without it, the red run named; database tests on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); `go build`, `go vet`, `gofmt` and `go test ./tools/namescan/` at each commit; demos and the soak run on both engines; runs wait for a load under 16.

### Commits

| Commit | What |
|---|---|
| 2930b1ee | This section's premise note |
| 55c075e3 | R217's B3-G20: `notice.Tickets`, which `app` sets (`internal/app/app.go`, the notice-hooks module), gives `notice` a held ticket's behind flag (`ticket.BehindIn`, `internal/ticket/behind.go`) and the event types that change items or a summary (`item.added`, `item.updated`, `summary.updated`); the import graph is unchanged, and the app refuses to start without the hook. Each reply to a session token carries one behind notice, about the held ticket longest behind ("PA-1: not moved since you worked on it in backlog: move it, or release it."), on every reply while it stays behind; a holder is told once a read that someone else changed its ticket's items or summary ("PA-1: its items or summary changed at 09:00 by lead: read its snapshot."). Guards `behind_notice` and `notice_items_changed`. The notice tests take their claims into in-progress, since a ticket held in backlog is `claimed_unmoved`; `apitest`'s `Response.OwnBytes` gives a reply less its notices member, which the view's and the hand-off's size checks measure (NG1) |
| 87527b8b | `internal/apitest/testdata/2d-world.json`: slice 2d's world from 1611fd16, made by `scripts/make-upgrade-fixture.sh --commit 1611fd16 --demo slice-2d.sh`, at 08201 with 114 events; six tickets in in-progress (PA-4, PA-5, PA-7, PA-8, PA-9, PA-11), none claimed. No `--world` file: in-progress is at Basic's WIP limit of 6 after the demo, so the demo's world already holds the active work the test needs |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestOneBehindNoticePerResponse` (notice) | Keep | `behind_notice` off, both engines: "holding two tickets not moved: notices []; want [\"PA-1: not moved …\"]" (`3-work/int/g20-red-behind_notice.log`) |
| `TestNoticeItemsChanged` (notice) | Keep | `notice_items_changed` off, both engines: "after two items another added: notices []" (`g20-red-notice_items_changed.log`) |

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of `notice`, `app`, `ticket`, `item`, `apitest` | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | `notice` (20 s), `app` (141 s) pass; `ticket` and `item`'s `TestGoldenSizes2a` and `TestHandoffWriteOneCommand` pass after NG1's measure (`g20-*.log`) |
| `go test ./internal/... ./tools/...` on SQLite, once, to find what the behind notice reaches | Two failures were this change's (`TestGoldenSizes2a`, `TestHandoffWriteOneCommand`: NG1), fixed; five are not (R90 below) (`g20-all-sqlite.log`) |
| `scripts/make-upgrade-fixture.sh` | 1611fd16's `demo/slice-2d.sh` passed; the dump's name scan passed (`fixture.log`) |
| `go test ./tools/namescan/` | Pass |

### R90 triage

- **INT-T1, product defect, not this lane's: `baton serve --demo` does not start.** `seed`'s `TestDemoSeedsProjectA`: "PA-6 to awaiting-approval: 422 review_required". The demo seed moves PA-6 into review states without a review from someone else (B1's `review_by_other`), so every demo, `demo/slice-3.sh` among them, fails at start until the seed adopts it. `internal/seed` is in no builder's list (plan section 10). For the coordinator to assign; the demos wait on it.
- **INT-T2, test adoption, this lane's next: `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld`** move PA-5 to awaiting-approval and get `review_required`, as INT-T1. `upgrade_test.go` is the integration lane's (plan section 10); they adopt `review.submit` first, as R210 has the other tests claim first.
- **INT-T3, B3's: `auth`'s `TestFloorPinned`**: "me.signins is on the floor but not in testdata/floor.json" (B3-G7's operation, unpinned).
- **INT-T4, B1's: `redact`'s `TestRedactionCoverage`**: "claim.idle_stop is neither a place a redaction reaches nor exempt".
- INT-T1 to INT-T4 involve no notice; they are inferred to stand without 55c075e3, not rerun without it. **Load:** every wait passed under 16; nothing was rerun for load.

### Plan gaps

- **NG1, notices beside a reply's budget.** Plan section 5 gives notices 200 bytes in a row of their own, and R178 and R200 put `session.start`'s inside its 1 KB; for every other reply, `httpapi` splices the notices member after the reply is cut to its budget, so a view or an acknowledgement carries up to 200 bytes more. Before 55c075e3 no size test drew a notice; the behind notice, told on every reply while a held ticket stays behind, does. Built as: each reply keeps its own budget, and the notices beside it keep 200 (`Response.OwnBytes`). The alternative, each budget making room for 200 bytes of notices, would cut every view and acknowledgement by 200. For the coordinator to confirm.
- **NG2, the behind notice's `fix_call`.** Notices are strings, and R200 (CM3-G3) keeps the `fix_call` in the digest's behind part for `session.start`. Other replies carry none: the notice says "move it, or release it". A field of its own (plan section 2) would change `httpapi`'s splice on every reply. For the coordinator.
- **NG3, a claim in backlog is behind.** A ticket held outside an active state is `claimed_unmoved` (R106, R211), so an agent that claims a backlog ticket draws the behind notice on every reply until it moves or releases it. As R106 says; recorded because the earlier notice tests held backlog tickets.
- **Deviation:** no merge of `phase-2-build` (premise note).

### Integration continuation 1

#### Premise note

2026-11-04, on `slice-3` from 629517ad (the integration lane's record), continuing from its `STATUS.md`.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The first lane's four commits are on the branch and in the record | 2930b1ee, 55c075e3, 87527b8b, 629517ad (*Integration*, *Commits*) | Yes |
| B3-G20 is built | `notice.Tickets` set by `app` (55c075e3), its two tests red without it (*Integration*, *Tests*) | Yes |
| The 2d fixture exists, its test does not | `internal/apitest/testdata/2d-world.json`; `upgrade_2d_test.go` has `TestUpgradeFromSlice4World` (`:45`), no `TestUpgradeFrom2dWorld` | Yes |
| `baton serve --demo` does not start (INT-T1) | `internal/seed/module.go:110` to `:130` moves PA-6 from in-review to awaiting-approval with no review; that edge has `review_by_other` (`internal/ticket/review.go:27`); the seed is in no lane's list (plan section 10) and R207 gives it to none | Yes |
| What is left | no `demo/slice-3.sh` (`ls demo/`); `tools/soak` has no claim race; no `tools/load` (`ls tools/`); the README's status is not slice 3; R203's descriptions are as before (`internal/api/decision.go:121`, `:191`); no `backup_first` guard (`grep -rn backup_first internal`) | Yes |

**No merge,** as the first lane recorded: both lane contracts say never merge; R203 and R217 are read from `phase-2-build`.

**Plan, one commit an item:** (1) the seed submits a READY review before an edge with `review_by_other`, as R210's tests do, so the demos start (INT-T1, R90: fix the cause); (2) `TestUpgradeFrom2dWorld`, and the two older upgrade tests review first (INT-T2); (3) R203's descriptions and warnings; (4) B3-G38's backup before migrating; (5) the README; then the demos, R85d, `demo/slice-3.sh`, the soak's races and the load test's pre-registration, as far as the cap allows.

**Verification standard.** As the first lane's: each behavioural claim has a test red without it, the red run named; database tests on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); `go build`, `go vet`, `gofmt` and `go test ./tools/namescan/` at each commit; runs wait for a load under 16.

#### Commits

| Commit | What |
|---|---|
| 714cc757 | This continuation's premise note |
| d42c6d5e | INT-T1: the seed submits a READY review, as the system actor, which holds no claim, before each edge that requires `review_by_other`, so PA-6 reaches awaiting-approval and `baton serve --demo` starts. `internal/seed` is in no lane's list; changed because every demo needs it (deviation) |
| 280c0f17 | `TestUpgradeFrom2dWorld` (`internal/apitest/upgrade_3_test.go`): slice 2d's world at 08201 migrates through 11000 to 11007 with no event added; the chains and every check pass; `claim` and `saved_view` are empty; PA's six tickets in progress arrive unheld (no `holder` on their rows); an agent's `summary.update` on one is refused with 409 `claim_required` until it claims it, then passes; `audit verify` and the residue scan pass. INT-T2: `TestUpgradeFromSlice1World` and `TestUpgradeFromSlice2aWorld` submit a READY review (`ReviewFirst`) before their awaiting-approval move |
| a1051fce | R203: `DecisionOption.images` and `DecisionImage.caption` say the picture rule in one line each; `decision.raise`, `decision.amend` and `decision.record` answer with `warnings` (`pictures_missing`, `captions_out_of_order`), at most two, never a refusal, fitted to the 512-byte acknowledgement last (detail, then the warning). Guard `decision_picture_warnings`; `api/openapi.json` and `schema.d.ts` regenerated |

#### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestDemoSeedsProjectA` (seed, existing) | Keep | Red before d42c6d5e: "PA-6 to awaiting-approval: 422 review_required" (`3-work/int/g20-all-sqlite.log`); green on both engines after (`c1-seed.log`) |
| `TestUpgradeFrom2dWorld` (apitest) | Keep | `lease_writes` off, both engines: "summary.update: 200 …, want a problem document" (`c1-upgrade-red-lease_writes.log`) |
| `TestDecisionPictureWarnings` (decision) | Keep | `decision_picture_warnings` off, both engines: "B with none warns []; want \"pictures_missing\" on options[1].images", and the order, the amendment and the record likewise (`c1-red-decision_picture_warnings.log`) |

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` and `gofmt -l` of `seed`, `apitest`, `decision`, `api` | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | `seed` pass; `apitest`'s three upgrade tests pass; `decision` (309 s) and `api` pass |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh`, the web typecheck | Regenerated; no drift; typecheck clean |
| The core `tools/list` R200 measured (`gen_registry_tools_3.py` on `api/openapi.json`) | 31,557 bytes before a1051fce, 31,789 after (+232: `decision_raise` 7,658 to 7,834, and the caption's line in `decision_answer`); O1's core list stays over, its trim slice 5's (R200) |
| `scripts/with-postgres.sh go test ./internal/apitest/` whole, both engines | Pass (158 s, `c1-apitest-whole.log`) |
| `go test ./tools/namescan/` | Pass |

#### R90 triage

- **INT-T1, product defect, fixed at d42c6d5e:** the seed's move past `review_by_other` (above).
- **INT-T2, test adoption, fixed at 280c0f17.**
- INT-T3 (`auth`'s `TestFloorPinned`, B3's) and INT-T4 (`redact`'s `TestRedactionCoverage`, B1's) stand as the first lane recorded; not rerun. **Load:** every wait passed under 16; nothing was rerun for load.

#### Plan gaps

- **NG4, the warnings' codes.** R203 names no codes; built as `pictures_missing` and `captions_out_of_order` in `decision`, beside `workflow`'s warning codes, not in `problem`'s table, since a warning never refuses. For the coordinator to confirm.
- **Deviation:** `internal/seed` changed (d42c6d5e), in no lane's list.

### Integration continuation 2

#### Premise note

2026-11-04, on `slice-3` from c17020d8 (continuation 1's record), continuing from its `STATUS.md`.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The earlier lanes' commits are on the branch and in the record | 2930b1ee, 55c075e3, 87527b8b, 629517ad; 714cc757, d42c6d5e, 280c0f17, a1051fce, c17020d8 (`git log`; *Integration*, *Integration continuation 1*) | Yes |
| R200's items, B3-G20's hook, the 2d fixture with `TestUpgradeFrom2dWorld`, and R203's part are built | *Integration*'s premise note and commits; *Integration continuation 1*'s commits | Yes |
| B3-G38 is not built | no `backup_first` (`grep -rn backup_first internal cmd` finds nothing); `store.Migrate` (`internal/store/migrate.go:49`) applies the pending migrations with no copy first, and both `baton migrate` (`internal/app/local.go:260`) and a server's start (`store.Open`, `internal/store/store.go:136`) reach it | Yes |
| What else is left | the README's status is slice 2d (`README.md:7`); `check-all`'s last demo lines are 2d's (`scripts/check-all.sh:206`, `:207`); no `demo/slice-3.sh`, no `tools/load` (`ls demo/ tools/`); `tools/soak` has no claim race | Yes |

**No merge,** as the earlier lanes recorded: both lane contracts say never merge; R203 and R217 are read from `phase-2-build`.

**Plan, one commit an item:** (1) B3-G38: in `store.Migrate`, an SQLite database with migrations applied and some pending is copied with `VACUUM INTO` to `backups/` beside it before any is applied, the newest three kept, and refused when less than 1.2 times its size is free; guard `backup_first`; (2) the README's slice 3 status, sections and Upgrading entries (plan section 9); then R85d's demo runs, `demo/slice-3.sh`, the soak's races and the load test's pre-registration, as far as the cap allows.

**Verification standard.** As the earlier lanes': each behavioural claim has a test red without it, the red run named; database tests on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); `go build`, `go vet`, `gofmt` and `go test ./tools/namescan/` at each commit; runs wait for a load under 16.

#### Commits

| Commit | What |
|---|---|
| e983cab4 | This continuation's premise note, and continuation 1's whole `apitest` run in its Checks |
| 1ea15f93 | R217's B3-G38, G5's backup before migrating: `store.MigrateWithBackup` (`internal/store/backup.go`), which `Migrate` wraps, so `baton migrate` and a server's start alike copy an SQLite database with migrations applied and some pending to `backups/` beside it with `VACUUM INTO` (mode 0600) before applying any; the newest three copies (`baton-<UTC time>-from-<version>.db`) are kept and no other file there is touched; with less than 1.2 times the database's size (`page_count` × `page_size`) free there, the migration is refused (`ErrBackupSpace`, naming both numbers) and nothing is applied. A new database, one with nothing pending, and PostgreSQL take no copy. Coverage item 19's settings are `store.Options`' defaults (`BackupKeep` 3, a negative value taking none; `BackupFreeRatio` 1.2). `baton migrate` names the copy (`backup` with `--json`). Guard `backup_first`, SQLite's case in `internal/store/guardcases.txt` |
| e3468770 | The README (plan section 9): status slice 3 and *What slice 3 adds* (claiming and renewing; release, park, takeover and break; reviews; limits and timings; `ready_for=me`; the stream; notices, views and notifications; rate limits and restarts; `baton session start --rotate`); *Upgrading*: the SQLite copy before migrating, 11000 to 11007, tickets in progress arriving unheld and claimed before an agent edits or moves them, `TestUpgradeFrom2dWorld` and `2d-world.json` |

#### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestBackupBeforeMigrate` (store, internal; SQLite in both engines' runs) | Keep | `backup_first` off: "migrating from 08201: copy \"\", backups/ holds [the three old copies]; want a new copy and the newest two old ones" (`3-work/int/c2-red-backup_first.log`) |

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `GOOS=windows go build ./internal/store`, `go vet` and `gofmt -l` of `store`, `app`, `cli` | Clean |
| `scripts/with-postgres.sh go test` (`BATON_REQUIRE_PG=1`), both engines | `store` (23 s) and `cli` (40 s) pass (`c2-store-cli.log`); `app` passes (52 s, `c2-app.log`); `apitest -run TestUpgrade`, the eight upgrade tests, which now take the copy, pass (`c2-upgrade.log`) |
| `go test ./internal/lint/` (the guard cases' format) | Pass |
| `go test ./tools/namescan/` | Pass, at each commit |

#### R90 triage

- No failure in this continuation's runs. **Load:** every wait passed under 16; nothing was rerun for load.

#### Plan gaps

- **NG5, the backup's settings.** R217 asks for coverage item 19's settings as defaults; they are `store.Options`' fields, with no flag or config key, so an operator cannot change them yet, and an operator short of space frees some or migrates on another volume. A flag (`--backup-keep`) is small if wanted. For the coordinator.
- **NG6, PostgreSQL takes no copy.** G5 names SQLite's `VACUUM INTO`; PostgreSQL's copy stays the operator's `pg_dump`, as the README's *Upgrading* step 1 says (a departure R217 asks to record).
- **NG7, the README's web.** *What slice 3 adds* describes the API and the command line; the web's slice 3 pages (the strip of agents, the lease ring, the bell, the views) are the UI lane's to describe once built and checked against the design pages.
- **Not done in this continuation:** R85d's demo and spec adoption, `demo/slice-3.sh` in `check-all`, the soak's claim races, the load test's pre-registration (the cap).

### Integration continuation 3

#### Premise note

2026-11-04, on `slice-3` from f159b190 (continuation 2's record), continuing from its `STATUS.md`.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The earlier lanes' commits are on the branch and in the record | 2930b1ee, 55c075e3, 87527b8b, 629517ad; 714cc757, d42c6d5e, 280c0f17, a1051fce, c17020d8; e983cab4, 1ea15f93, e3468770, f159b190 (`git log`; *Integration* to *Integration continuation 2*) | Yes |
| R200's items, B3-G20's hook, the 2d fixture with `TestUpgradeFrom2dWorld`, R203's part, B3-G38 and the README's slice 3 sections are built | *Integration continuation 1* and *2*'s commits | Yes |
| What is left | no `demo/slice-3.sh` and no `tools/load` (`ls demo/ tools/`); `check-all`'s last demo lines are 2d's (`scripts/check-all.sh:206`, `:207`); `tools/soak` has no claim race (`grep -n claim tools/soak/*.go` finds nothing); the README's restart sentence (`README.md:22`) says only a stop longer than a lease extends claims, while `claim.ExtendAll` (`internal/claim/reap.go:320`) extends every claim live at the stop on any start | Yes |

**No merge,** as the earlier lanes recorded: both lane contracts say never merge; R203 and R217 are read from `phase-2-build`.

**Plan, one commit an item:** (1) R85d: run every earlier demo on SQLite, and make each failing step claim first (an agent's edit or hand-off on an active ticket takes the claim; a move into a review state follows another actor's review), then the Playwright specs where an agent moves or edits an active ticket; (2) `demo/slice-3.sh` (plan section 8) on both engines and in `check-all`; (3) the soak's claim races with R190's checks, a short count on both engines; (4) the load test's pre-registration; (5) the README's restart sentence; as far as the cap allows.

**Verification standard.** As the earlier lanes': each behavioural claim has a test red without it, the red run named; a demo passes whole on both engines; database tests on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); `go build`, `go vet`, `gofmt` and `go test ./tools/namescan/` at each commit; runs wait for a load under 16.

#### Commits

| Commit | What |
|---|---|
| a6bd9dc0 | This continuation's premise note |
| 54ad8d7a | R85d, the earlier demos claim first: `demo/slice-2a.sh` shows an agent's move into in-progress refused unclaimed (409 `claim_required`, its `fix_call` claim.take) and then made by `claim.take` with `move_to`, and rev-1's READY review before PA-7 enters awaiting-approval (422 `review_required` first); `demo/slice-2b.sh`, `slice-2c.sh` and `slice-2d.sh` start work with `claim.take` and `move_to` (a `claim_move` helper; a blocked ticket still answers 409 `blocked` naming its wait); 2c's reviews come from the other agent before awaiting-approval (a `review` helper); in 2d, box-b claims PA-7 after box-a's session ended, and impl-1 releases PA-8 after its hand-off so impl-2 finds it in `ready_for=me` and claims it. `slice-1.sh`, `slice-2b-followup.sh` and `slice-4.sh` pass unchanged |
| 25f4e9c5 | The README's restart sentence: a start extends every claim live at the stop to at least a third of its lease past the start, however long the stop (`claim.ExtendAll`, `internal/claim/reap.go:320`) |

#### Tests and their red runs

No Go test added. The demos are the checks: before 54ad8d7a, 2a, 2b, 2c and 2d each failed on SQLite at their first agent move into in-progress (409 `claim_required`; `3-work/int/c3-demo-slice-2*.log` of the first run, summarised in this continuation's R90 triage).

#### Checks

| Check | Result |
|---|---|
| The seven earlier demos on SQLite (`slice-1`, `2a`, `2b`, `2b-followup`, `2c`, `4`, `2d`) | Pass: 4, 4, 23, 16, 24, 9 and 11 s (2a to 2d after 54ad8d7a's edits; 2d's last edit removed an unused helper) |
| The same seven on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass: 6, 5, 23, 15, 19, 11 and 11 s |
| `npm --prefix web run build` with its bundle check | Clean (8 files, fonts within budget) |
| `go test ./tools/namescan/` | Pass, once after 25f4e9c5, covering 54ad8d7a and 25f4e9c5 |
| Not run | `slice-4.sh --storage s3` (unchanged demo); the `--keep` paths of 2c and 2d (edited, not in `check-all`) |

#### R90 triage

- **Before 54ad8d7a, four demos failed** at their first agent move into in-progress: 409 `claim_required` (2a step 2, 2b step 1, 2c step 1, 2d step 1). **Plan gap (R85d's own work),** fixed by claiming first; then 2a's move into awaiting-approval answered 422 `review_required`, fixed by another actor's review.
- **Playwright, as evidence, not a check owed:** 40 candidate specs where an agent or a helper moves or edits tickets (`3-work/int/c3-e2e-candidates.txt`), SQLite, the desktop and phone projects only (no webkit), against a fresh web build: 226 pass, 26 fail, 24 skipped (`c3-e2e-diag.log`). A map of what is broken, not a verification. Three causes:
  1. **`review_required` (plan gap, R85d):** `47-needs-me`, `48-needs-phone`, `49-waits`, `56-approve-pages` move into awaiting-approval through `support/needs.ts`' `toApproval` (`:34`, its moves `TO_APPROVAL` at `:16`) with no review. The fix mirrors `internal/apitest/reviewfirst.go`: read `next_transitions` and, when "review" is among the target's needs, have another actor submit a READY review, or let a person in a web session confirm with `confirm_review` (`internal/api/ticket.go:242`, recorded as self-reviewed).
  2. **`claim_required` (plan gap, R85d):** `33-decision-card` (phone, `:24` and `:107`) moves with `move(impl.session, t, 'in-progress')` (`support/decision.ts:109`); the fix is `claim.take` with `move_to`, whose refusal stays 409 `blocked` naming the decision, as 2b's demo shows.
  3. **`rate_limited` (product interface, not R85d and not load):** `16-big-board` (500 cards), `25-summary-first` (five tests: 200 and 2,000 entries) and `113-field-text` write past A13's 120 writes a minute from one credential (429). The limits are `config.Config`'s `RateRequests` and `RateWrites` (`internal/config/config.go:71`, defaults 600 and 120 at `:147`, zero limiting nothing); `internal/apitest/apitest.go:195` zeroes them for Go tests, while `baton serve` has no flag or variable for them and the e2e server (`web/e2e/support/server.ts:78`) cannot set them. NG8 below.
- **Load:** every run waited for a load under 16; nothing was rerun for load.

#### Plan gaps

- **NG8, the rate limits under the e2e fixtures (for the coordinator).** Specs that build large fixtures through one credential fail on A13's limits. Either `baton serve` takes `--rate-requests` and `--rate-writes` (defaults 600 and 120, zero for none), an operator setting the e2e server would pass as zero; or a test-only switch the e2e harness alone sets. The first is an operator-facing interface, so it needs a ruling.
- **Not done in this continuation (the cap):** the Playwright adoption (causes 1 and 2 above), `demo/slice-3.sh` in `check-all`, the soak's claim races, the load test's pre-registration.

### Integration continuation 4

#### Premise note

2026-11-04, on `slice-3` from 74565bf1 (continuation 3's record), continuing from its `STATUS.md`.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The earlier lanes' commits are on the branch and in the record | *Integration* to *Integration continuation 3*; continuation 3's a6bd9dc0, 54ad8d7a, 25f4e9c5, 74565bf1 (`git log`) | Yes |
| The Playwright adoption is left: moves into awaiting-approval with no review, and an agent's move into in-progress unclaimed | `web/e2e/support/needs.ts:34` (`toApproval`, no review); `web/e2e/25-summary-first.spec.ts:56` (its own copy of the way to awaiting-approval, moved by `lead.web` at `:90`); `web/e2e/33-decision-card.spec.ts:24`, `:107` (`move(impl.session, t, 'in-progress')`) | Yes |
| A qualifying review excludes only claim holders, not the mover | `internal/workflow/evaluate.go:101` (a READY review since the ticket entered its state, by an actor that held no claim since it last entered an active state); `internal/ticket/transition.go:69` | Yes |
| NG8 stands: the rate limits have no flag, variable or file the e2e server can set | `internal/config/config.go:71`, `:148`; `internal/app/app.go:339`; nothing under `cmd/` | Yes |
| What else is left | no `demo/slice-3.sh` and no `tools/load` (`ls demo/ tools/`); `check-all`'s last demo line is 2d's (`scripts/check-all.sh:207`); `tools/soak` has no claim race | Yes |
| R218 gives this lane `claim.idle_stop`'s redaction exemption | `git show phase-2-build:docs/phase-2/coordinator-rulings-2026-10-13.md`, R218's slice 3 item; `internal/redact/register.go:97` has no `claim.idle_stop` | Yes |

**A correction to continuation 3's triage:** two of `25-summary-first`'s five failures are `review_required` (its at-the-cap world moves through its own copy of the way to awaiting-approval), not `rate_limited`; three are rate limited.

**No merge,** as the earlier lanes recorded: R203, R217 and R218 are read from `phase-2-build`.

**Plan, one commit an item:** (1) the Playwright adoption: `toApproval` has the mover submit a READY review when the target needs one (the mover held no claim), `25-summary-first` uses `toApproval`, and `33-decision-card` takes the claim with `move_to`; rerun every spec importing `support/needs`, and 25 and 33; (2) R218's `claim.idle_stop` exemption, red first; (3) `demo/slice-3.sh` on both engines and in `check-all`; (4) the soak's claim races with R190's checks, a short count on both engines; (5) the load test's pre-registration; as far as the cap allows.

**Verification standard.** As the earlier lanes': each behavioural claim has a test red without it, the red run named; a demo passes whole on both engines; Playwright on the projects each spec is tagged for; database tests on both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); `go build`, `go vet`, `gofmt` and `go test ./tools/namescan/` at each Go commit; runs wait for a load under 16.

#### Commits

| Commit | What |
|---|---|
| 74028293 | This continuation's premise note |
| 8518ac94 | R85d, the Playwright specs: `reviewFirst` (`web/e2e/support/needs.ts`) reads `next_transitions` and, when the target needs a review, has the mover, who held no claim, submit a READY review (`review.submit`, 200), as `internal/apitest`'s `ReviewFirst` does; `toApproval`, `113-field-text`'s `awaiting` and `p29-board-sideways`' `ticketIn` call it before a move into awaiting-approval; `25-summary-first`'s at-the-cap world uses `toApproval` in place of its own copy; `33-decision-card`'s agent starts work with `claimMove` (`support/decision.ts`: `claim.take` with `move_to`), refused 409 `blocked` naming the decision while it is open, and 200 after the answer |
| ef1c5797 | R218: `claim.idle_stop` is exempt from redaction, with its reason (`internal/redact/register.go`) |
| 9b4cf7a6 | The load test's pre-registration (`docs/phase-2/slice-3-load-test.md`): plan section 7's workload made exact, the measures and how each is taken, the six judged pass rules, the ramp and bytes per 1,000 events reported only, where it runs, and what voids a run; committed before any run |

#### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestRedactionCoverage` (existing) | Keep | Without ef1c5797's line, both engines: "claim.idle_stop is neither a place a redaction reaches nor exempt" (`3-work/int/c4-redact-red.log`) |
| The Playwright specs touched by 8518ac94 (existing) | Keep | Before it: `review_required` at the move into awaiting-approval (05, 25's at-the-cap tests, 47, 48, 49, 56, 113, p29) and `claim_required` in 33 (`c3-e2e-diag.log`; `c4-pw1.log` for 113, whose own way to awaiting-approval the first pass missed). p29's red was not run: it is inferred from the same move 113 failed on (`moveTo` into awaiting-approval by `lead.web` with no review), found by grep |

#### Checks

| Check | Result |
|---|---|
| `npm run typecheck` | Clean, twice (`c4-pw1-typecheck.log`, `c4-pw2-typecheck.log`) |
| Playwright, SQLite, desktop and phone, webkit where tagged: the 20 specs importing `support/needs` and 33 (`c4-pw1.log`) | 80 pass, 29 fail, 12 skipped; the failures led to 8518ac94's last edits (a review answers 200, not 201; 113's and p29's own ways) |
| The same, rerun after them: 05, 113, 25, 47, 48, 49, 56, p29, 33 (`c4-pw2.log`) | 48 pass, 6 fail, every one `rate_limited` (NG8): 25's 200-entry tests (desktop and webkit, two scripts each), 25's 2,000-entry test, and 56 (55 tickets past A13's 120 writes a minute, reached now that the review passes) |
| `go build ./...`, `go vet ./internal/redact/`, `gofmt -l internal/redact` | Clean |
| `go test ./internal/redact/`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass, 49 s (`c4-redact-whole.log`) |
| `go test ./tools/namescan/` | Pass, after ef1c5797, and again after b40ee01e (covering 9b4cf7a6, 594d4505 and b40ee01e) |
| Not run | The web build and Vitest (no `web/src` change); Playwright on PostgreSQL (the e2e engine switch exists, `BATON_E2E_ENGINE`; continuation 3's map and these runs are SQLite); `16-big-board` (NG8 only, untouched) |

#### R90 triage

- **`review_required` and `claim_required` in the specs:** plan gap (R85d's own work), fixed by 8518ac94. Three ways to awaiting-approval exist besides `toApproval` (25's copy, 113's `awaiting`, p29's `ticketIn`); the first pass found 113's by its failure and p29's by `grep -n "'awaiting-approval'" web/e2e` after it, read whole and no other move into it remains outside `zz-screens` (on demand, not run).
- **`rate_limited`:** product interface, NG8, unchanged; 56 joins 16, 25 and 113's earlier list (113 now passes).
- **Load:** every run waited for a load under 16; nothing was rerun for load.

#### Plan gaps

- **NG8 stands** (continuation 3's wording); the specs it holds are now 16, 25's three rate-limited tests and 56.
- **NG9, the load test's choices beyond plan section 7 (for the coordinator).** The pre-registration makes exact what section 7 leaves open, as this lane's proposals, open to amendment before the first run: 200 tickets and 25 agents and 5 people in each workspace, a 2-minute warm-up not judged, 409 and 422 answers counted apart from errors, a reaper probe of a 60 s lease every 5 minutes, the ramp doubling writers every 2 minutes, and a run void above 0.1% harness errors or another load above 16.
- **Not done in this continuation (the cap):** `demo/slice-3.sh` in `check-all`, and the soak's claim races.

### Integration continuation 5

#### Premise note

2026-11-04, on `slice-3` from 32ac213e (continuation 4's names-check row), continuing from its `STATUS.md`.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The earlier lanes' commits are on the branch and in the record | *Integration* to *Integration continuation 4*; continuation 4's 74028293, 8518ac94, ef1c5797, 9b4cf7a6, 594d4505, b40ee01e, 32ac213e (`git log`) | Yes |
| Every item of the brief but two is built and recorded: R200, B3-G20, the 2d fixture and `TestUpgradeFrom2dWorld`, R203, B3-G38, the README, R85d's demos and specs, R218's exemption, the load test's pre-registration | The four continuations' *Commits* tables | Yes |
| There is no slice 3 demo, and `check-all`'s last demo line is 2d's | `ls demo/` (2a to 2d, 1, 4); `scripts/check-all.sh:206`, `:207` | Yes |
| The demo's parts exist to drive: the claim routes, the stream, a workspace's lease and agent limits, the reaper's tick, the restart's extension, the sign-in notice | `internal/api/register.go:932` to `:973`; `internal/workflow/config.go:69`, `:70` (`limits.agents`, `timings.lease_s`, 60 to 7,200); `internal/claim/reap.go:34` (15 s); `:326` (`ExtendAll`: a claim live at the last event before the start keeps a third of its lease from the start); `internal/config/config.go:167` (loopback is a trusted proxy, so `X-Forwarded-For` names a new address, as `TestSignInFailuresNotify` needs) | Yes |
| The soak has no claim race; R190's checks run in one snapshot after a drain | `grep -n claim tools/soak/*.go` (none); `tools/soak/main.go:281` (`drain`), `:287` (`s.snapshot`) | Yes |

**Plan, one commit an item:** (1) `demo/slice-3.sh`, plan section 8's ten steps with 60-second leases, cast as 2d's (impl-1 on box-a and box-b, impl-2 on box-c, rev-1 on box-r, lead and pat on the web), passing whole on both engines, and its two lines in `check-all` after 2d's; (2) the soak's claim races (taken, renewed, lost, taken over and broken under concurrent moves) with R190's checks, a short count on both engines; then the record.

**Verification standard.** As the earlier lanes': the demo passes whole on SQLite and on PostgreSQL through `scripts/with-postgres.sh`; each demo step asserts its facts with `jq` or a direct read; the soak's races run a short count on both engines with every round's checks passing, and a check of the claim races shown red with its fault in; `go build`, `go vet`, `gofmt` and `go test ./tools/namescan/` at each Go commit; `bash -n` and a whole run before the demo's commit; runs wait for a load under 16.

#### Commits

| Commit | What |
|---|---|
| b4f26b64 | This continuation's premise note |
| 467f1640 | A claim naming no lease lasts the workspace's `timings.lease_s`: `claim.take`'s and `claim.takeover`'s `ttl_s` lose their schema default of 900, which the binding filled in, so a workspace's lease never reached a claim (`internal/api/claim.go`); `TestWorkspaceLease` (`internal/claim/claim_test.go`); `api/openapi.json` and `web/src/api/schema.d.ts` regenerated (`scripts/gen-api.sh`) |

#### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `TestWorkspaceLease` (new): with `lease_s` 60, a claim naming no lease, and a forced takeover naming none, expire 60 s on; one naming 120 s lasts 120 s | Keep | Without 467f1640's tag change, both engines: "a claim naming no lease expires at …300000, want the workspace's 60 s, …460000" (`3-work/int/c5-lease-red.log`, SQLite; the PostgreSQL red is in the first whole-package run) |

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/api/ ./internal/claim/`, `gofmt -l internal/api internal/claim` | Clean |
| `go test ./internal/claim/`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass, 204 s, after 467f1640 (`c5-claim-whole.log`) |
| `go test ./tools/openapi/ ./tools/namescan/`; `npm run typecheck` | Pass; clean |
| `demo/slice-3.sh --engine sqlite`, three runs (`c5-demo-s1.log` to `-s3.log`) | Not yet passing: setup passes; the runs found a quoting fault of the macOS shell (fixed in the demo), a page of `event.read` stopping at 16 KB (the demo now counts events directly), and the lease defect 467f1640 fixes. Steps 2 to 10 have not run |

#### R90 triage

- **The workspace's lease never reached a claim:** product defect, found by the demo (its claims had 900 s leases with `lease_s` 60 stored, `c5-demo-s3.log`), fixed at the cause by 467f1640 with its red test. The binding fills a body's schema `default` before the handler, so `newClaim`'s fallback to `TimingSet().LeaseS` (`internal/claim/take.go:233`) never ran.
- **The demo's own faults:** tooling. macOS's bash 3.2 split a double-quoted jq program inside a command substitution at its comma (brace expansion, `c5-demo-s1.log`); the program is now built in a variable. 2d's events-page assertion does not fit 40 claim events with payloads in one 16 KB page; the demo reads the counts from the database.
- **Load:** every run waited for a load under 16; nothing was rerun for load.

#### Plan gaps

- **Not done in this continuation (the cap):** `demo/slice-3.sh` passing on both engines and its two `check-all` lines; the soak's claim races. The demo is on disk, uncommitted (`demo/slice-3.sh`, with a copy in `3-work/int/c5-slice-3.sh`).
- **For the coordinator:** 467f1640 changes slice 3's own contract (a description and a removed default in `openapi.json`), not 2c's, slice 4's or 2d's; the tool bytes R200 measured move by the description's few bytes, with no test pinning them found (`grep` for the measured total).

### Integration continuation 6

#### Premise note

2026-11-04, on `slice-3` from b792a20e (continuation 5's record), continuing from its `STATUS.md`.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The earlier lanes' commits are on the branch and in the record | *Integration* to *Integration continuation 5*; continuation 5's b4f26b64, 467f1640, b792a20e (`git log`) | Yes |
| Every item of the brief but two is built and recorded: R200, B3-G20, the 2d fixture and `TestUpgradeFrom2dWorld`, R203, B3-G38, the README, R85d's demos and specs, R218's exemption, the load test's pre-registration, the workspace's lease reaching a claim | The five continuations' *Commits* tables | Yes |
| `demo/slice-3.sh` is on disk, uncommitted, its ten steps written; only its setup and step 1 have run | `git status` (`?? demo/slice-3.sh`, 760 lines); continuation 5's *Checks* | Yes |
| `check-all`'s last demo lines are 2d's; the soak has no claim race, and R190's checks run in one snapshot after a drain | `scripts/check-all.sh:206`, `:207`; `grep -n claim tools/soak/main.go` (none); `tools/soak/main.go:281` (`drain`), `:287` (`s.snapshot`) | Yes |

**Plan, one commit an item:** (1) `demo/slice-3.sh` passing whole on both engines, committed, with its two lines in `check-all` after 2d's; (2) the soak's claim races (claims taken, renewed, lost, taken over and broken under concurrent moves) with R190's checks, a short count on both engines; then the record.

**Verification standard.** As the earlier lanes': the demo passes whole on SQLite and on PostgreSQL through `scripts/with-postgres.sh`, each step asserting its facts; the soak's races run a short count on both engines with every round's checks passing, and a claim check shown red with its fault in; `go build`, `go vet`, `gofmt` and `go test ./tools/namescan/` at each Go commit; `bash -n` and a whole run before the demo's commit; runs wait for a load under 16.

**Second lane's premise note** (2026-11-04, from `STATUS.md`, after 3b4fb49f). The first lane of this continuation stopped after the demo's commit, its record at the premise note above. Confirmed: 10dbfa25 and 3b4fb49f on the branch (`git log`); `demo/slice-3.sh` committed with its two `check-all` lines; the soak has no claim model (`grep -n claim tools/soak/*.go`: none), and its short run fails in round 1 on `handoff.write`'s `claim_required` (`3-work/int/c6-soak-base.log`); stage 8 is first in a write's Version phase, after authority (`internal/ticket/transition.go:270`, `summary.go:552`, `update.go:53` only when fields change, `handoff.go:114`, `internal/entry/append.go:179` for a hand-off), as `claim.Require` reads it (`internal/claim/lease.go:26`); stage 10 adds `claim_required` at rank 4 (`internal/workflow/evaluate.go:335`, `:576`); a live claim is active, unexpired, its session open (`internal/claim/row.go:68`); the app registers no claim check (`internal/app/app.go:377` collects modules' `Checks`; the claim module at `:130` declares none). **Plan:** the lease and `claim_required` in the soak's model of every agent write, so the soak is green again; then the races, the claim ops racing the pool's moves, the reaper and session ends; I5, I7, I9 and I17 as the soak's own checks in the round's snapshot (R190); red runs with the claim guards off. **Verification standard:** 200 rounds on both engines passing, a second seed on SQLite; each check red with its guard off where the short count reaches it; `go build`, `go vet`, `gofmt`, `go test ./tools/soak/ ./tools/namescan/`.

#### Commits

| Commit | What |
|---|---|
| 10dbfa25 | This continuation's premise note |
| 3b4fb49f | `demo/slice-3.sh`: plan section 8's ten steps with 60-second leases, and its two `check-all` lines after 2d's. Step 6 moves PA-7 to in-review after the park, since only an active ticket is ready again (ruling 20); the first run failed there (`c5-demo-c6s1.log`) |
| 82c91baa | The soak races slice 3's claims (`tools/soak/claims.go`): PA and PB with a 300 s lease, a limit of 6 live claims each and 2 for impl-2, no `review_by_other`; agents take (a third with `move_to`), renew and release; people take over (half forced) and break; a third of session ends abandon. Every agent move, summary edit and hand-off is judged against stage 8 and stage 10's `claim_required` (`workflow.go`, `entries.go`); PW's agents move into staging with `claim.take`'s `move_to`; a replay is compared without the `notices` that ride on a session token's answer (`sameResult`); `pending_guards` must be empty. I5, I7, I9 and I17 run after every round in the round's snapshot |
| 6e8071bd | Two releases in three are hand-offs with `release`, half parking after a wait is added, so wait closes race the park's last wait; a takeover finding the claim it read dead is a plain claim naming no previous one (as `claim.takeover`'s Apply, `internal/claim/end.go:333`); a lease answer is explained by a move as well as a claim's change |

#### Tests and their red runs

The soak's checks, each red with its guard off (`go run -tags guardtest`, `BATON_GUARD_OFF`, 300 rounds, SQLite, at 6e8071bd, `3-work/int/c6-soak-red-f-*.log`):

| Check | Grade | Red run |
|---|---|---|
| I17, no active claim on a closed or done ticket | Keep | `close_ends_claim`: "round 9: I17: PB-2 is wont-fix, with an active claim" |
| I9, live claims within the workspace's and the agent's limits | Keep | `wip_agent,wip_workspace`: "round 44: I9: impl-2 holds 3 live claims in PA, over its limit of 2" |
| I5, at most one active claim per ticket | Keep | `claim_lock,claim_unique,claim_unique_index`: the faulted server answers `claim.take` with an undeclared 409 `not_holder` on PW-7 in round 39, before a second active claim reaches a round's end; with only `claim_lock,claim_unique` off, 200 rounds pass, since the index still holds (`11003_claim_one_active.go`) |
| I7, one taking and at most one ending event per claim, an expiry at its lease's end, no active claim of an ended session | Keep | Not reached at 200 rounds: `expire_once` (a reap racing another end inside its read) and `revoke_dead_session` (sessions reach their 24 hours after 1.1 fake hours here) both pass; `TestExpiryOnce` holds them |
| The lease in the move, summary and hand-off judges | Keep | The soak before 82c91baa, round 1 (`c6-soak-base.log`) |

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./tools/soak/`, `gofmt -l tools/soak` | Clean, at each commit; `gofmt -l tools/ internal/` clean at the record |
| `go test ./tools/soak/` (SQLite, and PostgreSQL through `scripts/with-postgres.sh` with `-count=1`); `go test ./tools/namescan/` | Pass |
| The typecheck, Vitest, the web build; Playwright | Not run: no web file or spec changed in this continuation |
| `go run ./tools/soak -rounds 200`, SQLite, seeds 1 and 7, at 6e8071bd | Pass, 200 rounds each, 5,635 requests in 37 s for seed 1; 200 rounds of claim checks; 98 claims taken, 6 taken over, 3 broken, 27 expired, 21 revoked, 37 released (`c6-soak-s7-1.log`, `c6-soak-s7-7.log`) |
| The same on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), at 6e8071bd | Pass, 200 rounds, 5,669 requests in 32 s; 73 taken, 6 taken over, 1 broken, 23 expired, 14 revoked, 21 released (`c6-soak-p4.log`) |
| `demo/slice-3.sh`, both engines (first lane) | Pass (`c5-demo-c6s2.log`, `c5-demo-c6p1.log`) |

#### R90 triage

- **The soak's model lacked the lease:** plan gap closed by the integration lane as plan section 6 gives it; tooling, not a product defect. Each agent write the lease guards now has its predicted answer.
- **A replay's answer differed by its notices:** tooling. The behind notice rides on a session token's answer (R217, B3-G20), the session's and not the result's, so a replay need not repeat it (`c6-soak-s2.log`, round 46).
- **A summary edit applied where the reading called for `claim_required`** (PostgreSQL, `c6-soak-p2.log`, round 143): tooling; another writer moved the ticket out of its active state between the reading and the edit, with no claim's change, which the soak did not yet count as an explanation.
- **A takeover answered with the claim it named revoked** (`c6-soak-s6.log`, seed 7): tooling; the holder's session ended first, and a takeover finding no live claim takes a plain claim by design. The same false alarm made the first `expire_once` run look red; at 6e8071bd it passes.
- **Load:** one PostgreSQL run (`c6-soak-p1.log`, passing) started at a load of 137, and one `go test ./tools/soak/ ./tools/namescan/` after the wait gave up at 96; both were this lane's error, neither result is used, and every figure above comes from runs that waited for a load under 16.

#### Plan gaps

- **NG10, no claim check is registered with the app (for the coordinator).** Plan section 3 lists the claim checks (claims replay their events; I5; I7; I9 per command; I17), but the claim module (`internal/app/app.go:130`) declares `Bind` and `Jobs` and no `Checks`, so the app's checks never run them. The soak checks I5, I7, I9 and I17 itself; registering them in `internal/claim` is B1's to rule on.
- **NG11, the soak drops `review_by_other` (for the coordinator).** The soak's workspaces turn it off, as plan section 4's races do not include reviews and the guard has its own tests; with it on, no agent's move reaches awaiting-approval without a review op the soak does not have.
- **Not reached at a short count:** `expire_once` and `revoke_dead_session`'s faults. 200 rounds run 1.1 fake hours, so `check-all`'s 1,000 rounds run about five and a half, short of a session's 24 hours; `TestExpiryOnce` remains their guard.

## B2 UI

### Premise note

2026-11-04, on `slice-3` from 8dad1061 (the integration lane's continuation 6 record).

| Premise | Where it holds | Confirmed |
|---|---|---|
| B1's operations are built and recorded | *B1 Claims server*, continuation 20 last; `claim.take`, `.release`, `.takeover`, `.break` at `/v1/tickets/{key}/claim[/release\|/takeover\|/break]` (`web/src/api/schema.d.ts:1158` to `:1209`); `ClaimTakeoverBody.force`, `ClaimBreakBody.wait` (`:2803`, `:2972`) | Yes |
| B3's operations are built and recorded | *B3 Feed, notices, operations*, continuation 13 last; `notification.list` (`schema.d.ts:711`), `view.list`/`.save`/`.delete` (`:2075`, `:2093`), `security_event.list` (`:951`), `me.signins` (`:642`), `event.stream` (`:522`); `clock.jumped` in each workspace's stream (`internal/restart/restart.go:170`) | Yes |
| The integration lane is built and recorded | *Integration* to *Integration continuation 6*; `demo/slice-3.sh`; the claim-first Playwright helper `claimMove` (`web/e2e/support/decision.ts:114`) | Yes |
| R200's items are built, so the UI reads them as typed | Rows at `RowBudget = 400` with `holder` and `lease` (`internal/ticket/fit.go:26`; `internal/api/ticket.go:173`, `:174`); the agents row's "999+" (`internal/api/ticket.go:372`; `BoardAgent.claims` and `.limit` are strings, `schema.d.ts:2554`); `ClaimOut` within 200 bytes (`internal/api/claim.go:40`); `ReviewSubmitOut` (`:183`); `StreamFrameBudget = 2048` (`internal/httpapi/stream.go:25`); the card's typed members `holder`, `claim_flags`, `idle_since`, `stale_since`, `self_reviewed` (`schema.d.ts:2617` to `:2700`) | Yes |
| The design pages are decided | `docs/design/blend/3.md`, *Decided* (BAT-D42, BAT-D43, BAT-D45, BAT-D46); R194 | Yes |
| Needs me's *Review* section and the new claim *Check* rows have a server | No. `needs.get`'s sections are decide, ratify, approve, answer, unblock, check and fyi (`internal/api/needs.go:14` to `:20`; `NeedsSection.section`, `schema.d.ts:7039`); `CheckRow.source` has no forced takeover, stranded, 8-hour stop or stale (`internal/api/needs.go:152`). Plan section 2 has no `needs.get` row and section 10 gives `needs` to B3, which built `notification.list` there only. The behind row's two new reasons are built (`behindWords`, `internal/ticket/behind.go:278`) | **No: plan gap B2-G1, for the coordinator** |
| The card names its holder's acting role, for lanes by team | No. `CardHolder` has `actor`, `host_label`, `human`, `expires_at`, `lease_s` and `not_renewing`, no role (`schema.d.ts:2681`); `ClaimBrief.role` is in the snapshot only | **No: plan gap B2-G2**; team lanes read the holder's role labels from the members list, then the assignees' |

**Plan, one commit a part:** (1) the kit's `LeaseRing.tsx` and `lib/claims.ts` (holder words, the lease in minutes, "not renewing", the badges' words and titles), Vitest; (2) the board: lanes by holder (the default with claims) and by team, lane heads' claims against the limit, the Agents strip above the lanes and the phone's one line with its dialog, the card's holder line and badges; specs 100 to 102 and 108; (3) the ticket's holder and lease line, *Claim*, *Release*, *Take over* (forced while the holder renews), *Break claim* (optional wait), each a `Dialog`, and the composer's *Release* and *Park*; spec 105, 106; (4) the bell with its dot and its list (R194); spec 104; (5) the admins' clock banner (R217, B3-G39); (6) saved views: the *View* select, the filter bar, *Save view*; spec 103; (7) Server admin's security section and the account's sign-in activity; spec 107; (8) the workflow editor's *Limits and timings* tab; (9) Team's grid with the claim column and BAT-40's save bar outside `role=table`; (10) the live mark on `event.stream`; spec 109; (11) Needs me's *Review* and *Check* rows once B2-G1 is ruled. Captures of each page beside its drawn frame in Slate light and Graphite dark at 1280 and 390, and WebKit at 1280, under the lane's scratch folder.

**Verification standard.** Each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16. A drawn page is a layout spec (R121a): each part is captured beside its frame and what diverges is fixed or recorded.

### Commits

| Commit | What |
|---|---|
| 542bc992 | The premise note, the parts and plan gaps B2-G1 and B2-G2 |
| 15a4f9b3 | The kit's `LeaseRing.tsx` (props documented, R52) and `lib/claims.ts`: the lease's time left in words beside a ring that empties ("11 min", "7 h"), "not renewing" in the warning's tone, the claim badges in board-3.html's order with their titles, claims against a limit with "999+" (R200's CM3-G2). Guard `ui_lease_not_renewing` |
| 4eb48683 | The board with claims: lanes by holder (the default once anything is held; a picked mode is kept per browser) and by team (the holder's role labels, else the assignees'), agents before people, then "Nobody holds" or "No team"; each lane's claims against its limit, at the limit in the warning's tint with "at its limit"; the Agents strip above the lanes (BAT-D42), a chip per agent opening its row on Team, and on a phone one line ("1 agent · 1 claim") opening a dialog; the card's holder line above the foot with `LeaseRing` (BAT-D43), and the badges idle holder, unheld, stranded, parked on (in place of the wait's badge), stale and self-reviewed beside 2d's Not moved. The strip updates in place, as a card's data does. Guard `ui_lanes_holder` |
| 6570d587 | Playwright 100 (the held card's holder line and lease), 101 (lanes by holder by default, and by team, kept on reload), 102 (the strip above the lanes, its link to Team; no strip and no lanes with nothing held) and 108 (the phone's one line, 44 pixels, its dialog), with `e2e/support/claims.ts` |
| e76cb1fc | This record: the first parts, their tests, checks, triage and plan gaps B2-G3 and B2-G4 |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `src/lib/claims.test.ts` (10 cases) | Keep | `ui_lease_not_renewing` off: "says not renewing in words" fails (guard-check) |
| `src/lib/lanes.test.ts`, *lanes by holder and by team* (2 cases) | Keep | `ui_lanes_holder` off: the holder case fails, every card under Nobody holds (guard-check) |
| Playwright 100, 101, 102 (2 tests), 108 | Keep | Not shown red against the earlier UI; their behaviours' red runs are the two guards above. Owed by the continuation |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 88 files, 792 tests passed |
| `guard-check` | 147 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style) |
| Playwright 100, 101, 102, 108 and 17-lanes, desktop and phone | 7 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages on both engines | Not run: no Go source changed |

### R90 triage

- **The specs' setup was refused 422 `required_fields_missing`:** test defect (this lane's). The demo's move to ready needs `summary.goal`; `heldTicket` writes one.
- **100 and 101 failed on the phone project:** test defect (this lane's). They walk the desktop's columns; tagged `@desktop`, and 108 covers the phone.
- **Load:** one wait gave up at 60; the `ui_lanes_holder` red run then ran without a wait (a unit test, this lane's error); its green run waited (13.4). Nothing was rerun for load.

### Plan gaps

- **B2-G1, Needs me's *Review* section and the claim *Check* rows have no server (for the coordinator).** See the premise note. The UI part waits for a `needs.get` section and `CheckRow` sources (forced takeover, stranded, the 8-hour stop, stale).
- **B2-G2, the card names no holder role.** Lanes by team read the holder's role labels from the members list; a holder acting in one of several roles shows in each, marked "in n lanes".
- **B2-G3, the card's idle and stranded titles** cannot name the idle limit or the last holder (the card carries `idle_since` but neither); they say "past its idle limit" and "Its holder's session".
- **B2-G4, Team's rows have no anchor** for the strip's `/team#handle`; part 9 adds it.

## B2 UI continuation 1

### Premise note

2026-11-04, on `slice-3` from e76cb1fc (the first B2 UI lane's record), continuing from the lane's STATUS.md.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The first lane's parts 1 and 2 are committed | 542bc992, 15a4f9b3, 4eb48683, 6570d587, e76cb1fc in `git log`; `LeaseRing` on the card (`web/src/pages/board/CardView.tsx:220`), the strip above the lanes (`web/src/pages/Board.tsx:1021`), lanes by holder and team (`web/src/lib/lanes.ts:14`, `:47`), guards `ui_lease_not_renewing` (`web/src/lib/claims.ts:12`) and `ui_lanes_holder` (`web/src/lib/lanes.ts:12`) | Yes; e76cb1fc was missing from the commits table and is added |
| Earlier specs that claim and then open the board need adapting, since a held card now defaults the board to holder lanes | No spec that uses `claimMove` opens the board (`grep -ln claimMove e2e/*.spec.ts`, then `board`): only the lane's own 100, 101, 102 and 108 do | Nothing to adapt |
| The tokens `--warning-bg` and `--text-faint` exist | Both in `web/src/palettes/slate.css` and `graphite.css` | Yes |
| The ticket page can read the claim | `TicketView` carries no claim (`web/src/api/schema.d.ts:9274`); `snapshot.get` (`/v1/tickets/{key}/snapshot`, `:1434`) carries `SnapshotClaim` (`:8411`: the live claim, the last one, the three newest progress notes); `ClaimTakeoverBody.force` (`:2972`), `ClaimBreakBody.wait` (`:2803`), `ClaimReleaseBody.park` (`:2927`), `HandoffWriteBody.release` and `.park` (`:5864`) | Yes |
| The clock banner has its read | `clock.jumped` carries `jump_ms` (`internal/restart/restart.go:171`), read through `event.list` across the caller's workspaces (`GET /v1/events`, `types`, `full`; `schema.d.ts:513`); `isAdmin(ws)` on the session (`web/src/session.tsx:35`); the banner pattern is the kit's `Alert` at the page's top (the workflow editor's proposal banner, `web/src/pages/WorkflowEditor.tsx:118`) | Yes |
| Needs me's *Review* section and the claim *Check* rows have a server | Still no (B2-G1, unruled): `needs.get` is 2c's interface, fixed as built | **No: for the coordinator** |

**Plan, one commit a part, in the order of plan section 11's never-cut list:** (5) the admins' clock banner (R217, B3-G39) with its Vitest case; (3) the ticket's holder and lease line from `snapshot.get`, *Claim*, *Release*, *Take over* (forced while the holder renews), *Break claim* (optional wait), each a `Dialog` in ticket-3.html's words, and the composer's *Release* and *Park*; spec 105; (4) the bell with its dot (R194); spec 104; then the captures of the board, the ticket and the bell beside their frames. Parts 6 to 11 follow in a later continuation if the cap comes first.

**Verification standard.** As the first lane's: each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16.

### Commits

| Commit | What |
|---|---|
| 41cffbf9, 598894d9 | The premise note; the first lane's record commit e76cb1fc in its table |
| a34f1cc6 | The admins' clock banner (R217, B3-G39): `lib/clockJump.ts` picks the newest `clock.jumped` (read with `event.list`, `types=clock.jumped`, from each admin workspace's start) in a workspace the viewer is an admin of, once for all workspaces; `components/ClockBanner.tsx` shows it above the page in the kit's warning `Alert`, one line ("The server’s clock jumped 3 min back at 2026-11-04 11:00: times recorded around then may be out of order."), with *Dismiss* kept per browser until a newer jump. Guard `ui_clock_banner_admins` |
| 91d51569 | The ticket's claim line (ticket-3.html) from `snapshot.get`'s claim block: "Held by impl-2 · box-c", the lease left beside its ring ("13 min left", `LeaseRing`'s `long`), "claimed 2 h ago · progress 4 min ago"; "You hold it · web" with *Release…*; "Nobody holds it" with why it matters and how the last claim ended, with *Claim…*. *Claim*, *Release*, *Take over* and *Break claim* are each a `Dialog` saying what happens; *Take over* is forced, in the danger's tone, while the holder still renews (judged as `healthOf` judges, `internal/claim/end.go:50`), sending `force`; *Break claim* takes an optional wait; `claim_changed` reads the claim again and shows it, keeping the reason; releasing an active ticket with no hand-off since the claim opens the hand-off composer. Guard `ui_takeover_forced` |
| 4f2ecd34 | The clock banner's read holds an empty page open for 1 s, the least `event.list` takes, not its default 60 s |
| cff57422 | This record: continuation 1's parts, tests, checks, triage and plan gaps B2-G5 to B2-G8 |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `src/lib/clockJump.test.ts` (4 cases) | Keep | `ui_clock_banner_admins` off: "names only jumps in workspaces the viewer is an admin of" fails |
| `src/lib/holdLine.test.ts` (4 cases) | Keep | `ui_takeover_forced` off: "is forced while the holder still renews…" fails |

### Checks

| Check | Result |
|---|---|
| Typecheck | Clean |
| Vitest, 2 workers | 90 files, 800 tests passed |
| Web build with its bundle check | Passed (8 files, no inline script or style) |
| `go test ./tools/namescan/` | ok |
| Playwright | None run: specs 104 to 107 and 109 are not written yet; the claim line has not been seen in a browser |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

### R90 triage

- **Vitest's first run printed nothing:** tooling (this lane's): `--minWorkers` is not a Vitest 5 flag; rerun with `--maxWorkers=2` alone, 89 files passed.
- **Load:** the load reached 132 at 10:49 (another session's builds). Each run followed one `waitload.sh 16`; the full Vitest of a34f1cc6 started as the load rose to 22 and passed, so nothing was rerun.

### Plan gaps

- **B2-G5, a person's forced takeover is not recorded as forced (for the coordinator).** ticket-3.html's view 5 says a person taking over a holder that still renews is "recorded as forced and lands in Check for lead". `claim.takeover` judges health and sets `forced` for agents only (`internal/claim/end.go:313` to `:325`), and Check has no forced-takeover source (B2-G1). The dialog says "Taking over now is forced" and sends `force`, and does not promise a Check row.
- **B2-G6, Break claim's wait has no kind.** The frame's "It waits for" is free text; a wait needs a kind. The dialog reads a ticket key, a member's handle or a role (`breakWaitTarget`); an external wait is added from the Waits block.
- **B2-G7, the ready lists' names.** The snapshot carries no ready list; the dialogs and the unheld line name the ticket's assignees and the last claim's role, as A7's groups put them.
- **B2-G8, the clock banner shows the last week's jumps,** so an old jump does not greet every new browser. For the screens critic.

## B2 UI continuation 2

### Premise note

2026-11-04, on `slice-3` from 4f2ecd34 (continuation 1's last commit), continuing from the lane's STATUS.md.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 1's parts are committed: the clock banner and the ticket's claim line | a34f1cc6, 91d51569, cff57422 and 4f2ecd34 in `git log`; `useClaim` reads `snapshot.get`'s claim block (`web/src/pages/ticket/HoldLine.tsx:34`) | Yes; 4f2ecd34 was missing from continuation 1's table and is added |
| The composer can say what happens to the claim after a hand-off | `HandoffWriteBody.park` and `.release` (`web/src/api/schema.d.ts:5879`, `:5882`); `handoffBody` builds the body (`web/src/lib/handoff.ts:96`); `HandoffExtras` (`web/src/pages/ticket/Handoff.tsx:131`); the open waits' count is `CurrentView.waits` (`schema.d.ts:3651`), which `useHandoff` already reads | Yes |
| The bell has its read | `notification.list` at `GET /v1/notifications` (`schema.d.ts:711`, `:14905`); no bell in the app bar yet (`grep -rl notification web/src` finds the icons only) | Yes |
| R200's items are built and typed (the first lane's premise) | As recorded under *B2 UI*; this continuation reads them as typed | Yes |
| Needs me's *Review* section and the claim *Check* rows have a server | Still no ruling on B2-G1; `needs.get` is 2c's interface, fixed as built | **No: for the coordinator** |

**Plan, one commit a part, in STATUS.md's order:** the composer's *Keep holding*, *Release* and *Park* (ticket-3.html's composer views), with the claim read again after the hand-off and whenever the ticket's feed shows a claim event; Playwright 105 (the claim line) and 106 (Break claim with a wait); the bell with its dot (R194, bell-3.html views 5 to 7), spec 104; then the captures, saved views, the security section and sign-ins, the *Limits and timings* tab, Team's claim column with BAT-40, and the live mark, as far as the cap allows.

**Verification standard.** As the first lane's: each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16.

### Commits

| Commit | What |
|---|---|
| 54dd2e3c | The premise note; continuation 1's last two commits in its table |
| 3ba62113 | The hand-off composer ends with the claim's fate (ticket-3.html's composer views): *Keep holding*, *Release* or *Park* under "Your claim, after the hand-off", shown while the writer holds the claim; *Park* off while the ticket waits on nothing, saying "Park needs an open wait: KEY waits on nothing. Add a wait to park it."; unpicked, *Park* while the ticket has an open wait and *Release* without one (`afterChoice`); "Who picks it up:" for each fate in the ready list's order (`afterLine`); the button ("Hand off and release", "Hand off and park") and the one command's line name it; `handoff.write` sends `release` or `park` alone. The claim line reads the claim again after a release or a park, and on any `claim.*` event in the ticket's feed. Guard `ui_park_needs_wait`. Playwright 105 |
| 462bde17 | *Take over* and *Break claim* keep the claim the person read: a claim that changed while the dialog was open, seen in the ticket's feed, is shown before anything is sent ("impl-1 · box-b holds it now", or "Nobody holds KEY now, so there is nothing to break"), with the reason kept; the dialog no longer sends an empty claim id once the claim has ended. Playwright 106 |
| 4050f8eb | This record: continuation 2's parts, tests, red runs, checks, triage and plan gaps B2-G9 and B2-G10 |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `src/lib/handoff.test.ts`, *the claim after the hand-off* (3 cases) | Keep | `ui_park_needs_wait` off: "offers Park only with an open wait…" fails (guard-check) |
| Playwright 105, *a person claims a ticket nobody holds, then hands off and releases or parks it* | Keep | Against 54dd2e3c's `web/src`: fails at the after-row's *Release* (not found) |
| Playwright 105, *taking over an agent that still renews is forced* | Keep | Against 91d51569^'s `web/src`: fails, no claim line |
| Playwright 106, *breaking a claim with a wait* | Keep | Against 91d51569^'s `web/src`: fails, no claim line |
| Playwright 106, *a claim that changed while the dialog was open* | Keep | Against 3ba62113's `web/src`: fails; the dialog sent an empty `expected_claim_id` and showed the schema refusal |
| Playwright 100, 101, 102 (*the strip above the lanes*), 108 | Keep | Against 15a4f9b3^'s `web/src` (owed from the first lane): all four fail |
| Playwright 102, *nothing held shows no strip and no lanes* | Keep | Green against 15a4f9b3^ as well: it guards the empty board, not the change |

Each red run checked out the older `web/src` with `git checkout <rev> -- web/src`, built, ran the spec, and restored `HEAD`'s `web/src` (clean `git status` after).

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 90 files, 803 tests passed |
| `guard-check` | 150 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style) |
| Playwright 105 and 106, desktop | 4 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

### R90 triage

- **Spec 105's wait on the role reviewer was refused 422 `no_eligible_answerer`:** test defect (this lane's). Nobody in PA holds reviewer; the spec waits on another ticket.
- **Spec 106's agent release was refused 422 `handoff_required`:** test defect (this lane's). An active ticket is released with a hand-off; the spec writes `handoff.write` with `release`.
- **Break claim sent an empty claim id once the claim had ended:** product defect (this lane's, reachable once the line reads the claim again on the feed's claim events). Fixed at the cause in 462bde17: the dialog compares the claim it read with the current one and says what changed before sending. Red run above.
- **Load:** every run followed one `waitload.sh 16` (5.2 to 10.1); nothing was rerun for load.

### Plan gaps

- **B2-G9, `ClaimBrief` carries no `lease_s`.** The claim line's ring, "not renewing" and the forced judgment assume the workspace's `timings.lease_s`, which is wrong for a claim taken with its own `ttl_s`. For the coordinator: the snapshot's claim block would need the claim's lease length (2c's and slice 3's fixed interfaces).
- **B2-G10, the composer's default fate.** ticket-3.html draws *Release* picked while the ticket waits on nothing and *Park* picked with an open wait, and no view with *Keep holding* picked; the build reads the two frames as the defaults. For the screens critic.
- **B2-G1 stands:** Needs me's *Review* section and the claim *Check* rows have no server, and no ruling yet.

## B2 UI continuation 3

### Premise note

2026-11-04, on `slice-3` from 4050f8eb (continuation 2's record), continuing from the lane's STATUS.md.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 2's parts are committed: the composer's *Keep holding*, *Release* and *Park*, and the claim dialogs that keep the claim read | 54dd2e3c, 3ba62113, 462bde17 and 4050f8eb in `git log`; `afterChoice` and `oneCommand` (`web/src/pages/ticket/Handoff.tsx:267`); the dialog's drift branch (`web/src/pages/ticket/HoldLine.tsx:159`) | Yes; 4050f8eb was missing from continuation 2's table and is added |
| A renewal with progress shows as a new holder in *Take over* (STATUS.md's B2-G11) | The drift branch compares the claim's id and version (`liveKey`) and says "… holds it now" whoever holds it (`HoldLine.tsx:160`); a renewal with progress raises the version (`internal/claim/renew.go:45`) | Yes: fixed here |
| The one command's line drops the summary and the move once the claim's fate is picked | `oneCommand` names "your items, the hand-off, then the release" (`Handoff.tsx:269`), where `ONE_COMMAND` names the summary and the move (`:306`) | Yes: fixed here |
| The bell has its read and its marker | `notification.list` (`GET /v1/notifications`, `web/src/api/schema.d.ts:711`; `Notification` `:7067` with `id`, `at`, `kind`, `text`, `ticket`, `new`; `NotificationListOut.new` `:7077`). A row's id is `WS:seq` for an event (`internal/needs/notify.go:170`), the decision's key for a request due (`:270`), `signin:…` for failed sign-ins (`:346`). It is new past the person's `notify` marker: a workspace's by sequence number, at most its head (`internal/needs/marker.go:42`, `:88`); the sign-in rows' with no workspace, by time and id (`notify.go:323`). `WorkspaceView.head_seq` (`schema.d.ts:9886`). The app bar's help button (`web/src/components/AppBar.tsx:286`) and Needs me's count (`:239`, `:278`) | Yes |
| Needs me's *Review* section and the claim *Check* rows have a server | No ruling on B2-G1 through R222 on `phase-2-build`; `needs.get`'s sections are unchanged (`schema.d.ts:7059`) | **No: for the coordinator** |
| R200's items are built and typed | As the first lane recorded under *B2 UI* | Yes |

**Plan, one commit a part:** the two small fixes above, each with its test; R200's CM3-G1 on the UI's list rows (whether a list or search row shows `holder` and `lease`); the bell with its dot (part 4, R194, bell-3.html views 5 to 7) with Vitest and Playwright 104; a phone case for the claim line; then the *Limits and timings* tab (8), Team's claim column with BAT-40's fix (9), saved views (6), the security section and sign-ins (7) and the live mark (10), cut in plan section 11's order; each page captured beside its frame.

**Verification standard.** As the first lane's: each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16.

### Commits

| Commit | What |
|---|---|
| a43de304 | The premise note; continuation 2's record commit 4050f8eb in its table |
| 60da2206 | *Take over* and *Break claim* say a renewal with progress meanwhile is the same holder ("impl-1 · box-b reported progress meanwhile."), not a new one, and still ask again (`claimDrift`, `web/src/lib/holdLine.ts`; STATUS.md's B2-G11, this lane's 462bde17); the one command's line names the summary and the move before the release or the park, as it does without one |
| 148c1431 | The bell beside Needs me's count (R194; bell-3.html views 5 to 7), `components/Bell.tsx` with `lib/notifications.ts`: a small dot in the accent's tone while anything is new, never a number, at every width; its label, tooltip and the list's heading say how many are new ("Notifications, 3 new"); rows from `notification.list` say what happened and on what, then the reason, a claim ended by force in the danger's tone and failed sign-ins in the warning's, each linking to the ticket, the decision or `/me#signins` and never acting in place (R92); opening a row reads it and *Mark all read* reads them all through the `notify` markers; a row arriving while the list is open waits behind an "n new" pill (R175); the empty list says what would come there. Read on each page, on focus, every 60 s and on the four events in a page's feed. Focus stays in the list when *Mark all read* goes, so Esc still closes it. `useMenuClosing` moves to `lib/`. Guard `ui_bell_dot`. Playwright 104 |

R200's CM3-G1 needs nothing in the UI: no web page reads `ticket.list` (no `GET('/v1/tickets'` in `web/src`); the board reads `board.get`'s cards, which carry the holder and lease the first lane built.

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| `src/lib/holdLine.test.ts`, *a renewal with progress meanwhile is the same holder* | Keep | `claimDrift`'s same-claim line removed: fails ("holds it now") |
| `src/pages/ticket/Handoff.test.ts`, *the one command's line* | Keep | Against 60da2206^'s `Handoff.tsx`: fails, no "the summary and the move" |
| `src/lib/notifications.test.ts` (4 cases) | Keep | `ui_bell_dot` off: "shows a dot while anything is new…" fails (guard-check) |
| Playwright 104, *the bell shows a dot and no number…, its pill, and Mark all read* (desktop and phone) | Keep | Against 148c1431^'s `web/src`: fails, no bell. Its first green-to-be run was red at Esc after *Mark all read* (focus lost with the button), fixed in the same commit |
| Playwright 104, *nothing new* (desktop and phone) | Keep | Against 148c1431^'s `web/src`: fails, no bell |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 91 files, 809 tests passed |
| `guard-check` | 151 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style) |
| Playwright 104, desktop and phone | 4 passed |
| Playwright p35, 06, 48, 02, p10 (the app bar's specs, the bell now in the bar) | 18 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

### R90 triage

- **Spec 104 failed at Esc after *Mark all read*:** product defect (this lane's). The button went with the last new row and took focus with it, so `useMenuClosing` no longer saw focus in the list. Fixed at the cause in 148c1431: focus moves to the list. Red run above.
- **Load:** every run followed one `waitload.sh 16` (3.4 to 11.8); nothing was rerun for load.

### Plan gaps

- **B2-G12, a notification has no sequence number of its own read.** A request due's id is its decision key (`internal/needs/notify.go:270`), so opening one reads nothing, and *Mark all read* reads its workspace to the head (`workspace.get`'s `head_seq`), which also reads an event row that arrived after the list was read. The marker is a high-water mark, so opening one event row reads the workspace's older rows too. For the coordinator: `Notification` would need its `seq` (slice 3's B3 interface).
- **B2-G13, escalation and override rows carry no decision key.** The row reads it from its text, else links the ticket (`bellRow`).
- **B2-G14, the rows' words, for the screens critic.** The frame draws "ops took over PA-16 from you, forced"; the server's text is "Your claim on PA-16 was taken over by force by ops: …". The row shows the text up to its first ": " as the title and the rest as the quote; keys in a title are not set in the key face. View 2's polite toast for an arrival is not built; the pill is.
- **B2-G1 stands:** Needs me's *Review* section and the claim *Check* rows have no server, and no ruling yet.

### Left for continuation 4

The captures (board, ticket, bell, clock banner beside their frames, Slate light and Graphite dark at 1280 and 390, WebKit at 1280); a phone case for the claim line, dialogs and after-row; parts 8 (*Limits and timings*), 9 (Team's claim column, BAT-40), 6 (saved views, spec 103), 7 (security and sign-ins, spec 107) and 10 (the live mark, spec 109).

## B2 UI continuation 4

### Premise note

2026-11-04, on `slice-3` from 01b88d8f (continuation 3's record), continuing from the lane's STATUS.md.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 3's parts are committed: `claimDrift`'s same holder, the one command's line, and the bell | a43de304, 60da2206, 148c1431 and 01b88d8f in `git log`; `web/src/components/Bell.tsx` (171 lines), `web/e2e/104-bell.spec.ts` | Yes; 01b88d8f was missing from continuation 3's table and is added below |
| The clock banner (R217, B3-G39) is built | a34f1cc6 and 4f2ecd34 (continuation 1): `lib/clockJump.ts`, `components/ClockBanner.tsx`, guard `ui_clock_banner_admins` | Yes: not rebuilt |
| *Mark all read* reads the row held behind the pill (STATUS.md, a defect in this lane's 148c1431) | `markAll` reads `dueSpaces(latest)` and `readAll(latest, heads)` (`web/src/components/Bell.tsx:101`, `:105`), where the list shows `shown` (`:80`) | Yes: fixed here |
| Saved views have their server | `view.list`, `view.save` (`GET`/`POST /v1/workspaces/{ws}/views`, `web/src/api/schema.d.ts:2075`) and `view.delete` (`:2093`); `View` has `filter` (an object, at most 1 KB), `owner` and `shared`, admins only (`:9456`, `:9481`). The board's filter is `BoardFilter` (`web/src/lib/boardFilter.ts:17`); *Changed since* reads `ticket.list`'s `changed_since` (`schema.d.ts:25855`), not `board.get` | Yes |
| Team's grid lists no claim permission | `SCOPE_ORDER` is read, write, attach, decide, propose, provision (`web/src/lib/approvals.ts:63`); the connections' scopes include `claim` (`schema.d.ts:3194`); the save bar sits inside `role="table"` (`web/src/pages/team/Grid.tsx:340`, `:459`; BAT-40) | Yes |
| Needs me's *Review* section and the claim *Check* rows have a server | No ruling on B2-G1 through R222 on `phase-2-build` | **No: for the coordinator** |

**Plan, one commit a part.** STATUS.md put parts 8 and 9 before 6; plan section 11 names personal views and the bell as never cut, and parts 8 and 9 on neither list, so this continuation runs: the bell's *Mark all read* fix with its red step in 104; part 6, saved views (personal first, then sharing for admins, the first cut line), spec 103; the captures beside their frames, one run of the screens projects, the likeliest divergences inspected and the rest recorded as captured; a phone case for the claim line; part 9 (Team's claim column by *write*, BAT-40's bar outside `role="table"`, row anchors for the strip); part 8 (*Limits and timings*) if the cap allows, else it heads the next STATUS.md.

**Verification standard.** As the first lane's: each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16.

### Commits

| Commit | What |
|---|---|
| 01b88d8f | Continuation 3's record (its own table did not name it) |
| 946e1186 | This premise note |
| 15a5e0f2 | *Mark all read* reads the rows the bell shows (`dueSpaces(shown)`, `readAll(shown, heads)`), not one waiting behind the "n new" pill, so the arrival stays new until it is shown (a defect in this lane's 148c1431). With the pill up, *Mark all read* stays in the list and its heading still says "1 new": the pill's row is new and not yet shown |
| 4ca05ce4 | Saved views (part 6; board-3.html's saved views): `lib/views.ts` and `pages/board/SavedViews.tsx`. The *View* select beside *Lanes* lists the viewer's views, then "Shared in Project A" by their owners, then "Everything, no view"; picking one sets the filter and the lanes it keeps, and the link carries it (`?view=id`), a link naming only the view bringing its filter back once the views are read. The filter bar under the title shows each part kept as a chip that removes it, "Changed from Stuck work" once the board differs (the select's title says "· changed"), and *Save view…*: its dialog lists what the view keeps and offers *Replace …* (the owner's view, or a shared one for an admin) or *Save as new*; *Share with …* for admins. *Filter* gains *Changed since* (`ticket.list`'s `changed_since`; `?since=` in the address). On a phone *View* shares the row under the search with *Lanes*, and *Save view…* is in the filters. Guard `ui_view_changed`. Playwright 103 |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Playwright 104, the new step: pill up, *Mark all read*, the shown row read, the bell still "1 new", the pill's row new once shown | Keep | Against 01b88d8f's dist: fails at line 60 (the bell said "Notifications", the held row read too) |
| `src/lib/views.test.ts` (5 cases) | Keep | `ui_view_changed` off: "reads as changed once the filter or the lanes it keeps differ…" fails (guard-check) |
| Playwright 103, desktop (a view saved, changed, replaced, Everything, the view's link, Changed since and its chip, the shared view's group) and phone (Changed since and *Save view…* in the filters) | Keep | Against 15a5e0f2's `web/src`: both fail, no *View* select |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 92 files, 814 tests passed |
| `guard-check` | 152 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style); `web/dist` is built from HEAD's `web/src` |
| Playwright 104, desktop and phone | 4 passed |
| Playwright 103, 101, 108 and 17-lanes, desktop and phone | 6 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

### R90 triage

- **Spec 103's phone case timed out at the *Filter* button:** product defect (this lane's, before its commit). The *View* select joined the phone's tools row and the search shrank under *Filter*, which the search's input then covered (the trace: "intercepts pointer events"). Fixed at the cause: the search takes the first row with *Filter* and *Workflow*, and *View* and *Lanes* the second, as board-3.html draws.
- **Load:** two waits gave up (load 106 and 28, another session's work); the run waited for a third (15.6). Nothing failed for load; nothing was rerun for it.

### Plan gaps

- **B2-G15, the *View* select is the kit's `Select` with its groups,** not the drawn button opening a listbox; the owners and "changed" are in each option's words, and the select's title keeps a long name whole. For the screens critic.
- **B2-G16, the drawn filter bar's *Flag* and *Holder* chips have no filter yet.** `BoardFilter` keeps the words, type, priority, label, assignee, waiting on and now *Changed since*; filters by a claim badge and by holder are not built. The title row keeps 2c's matching count and *Clear* beside the bar.
- **B2-G17, a view cannot be deleted from the page:** board-3.html draws no delete; `view.delete` is built.
- **The View select off under *All workspaces* does not arise:** the board has no All mode (the switcher's *All workspaces* opens `/workspaces`).
- **B2-G1 stands:** Needs me's *Review* section and the claim *Check* rows have no server, and no ruling yet.

### Left for continuation 5

The captures (board with the strip, lanes and the saved views bar, ticket's claim line and dialogs, the bell, the clock banner, beside their frames; Slate light and Graphite dark at 1280 and 390, WebKit at 1280; `zz-screens.spec.ts`'s screens projects); a phone case for the claim line, dialogs and after-row; part 9 (Team's claim column by *write*, BAT-40's bar outside `role="table"`, row anchors `/team#handle`); part 8 (*Limits and timings*); part 7 (security and sign-ins, spec 107); part 10 (the live mark, spec 109).

## B2 UI continuation 5

### Premise note

2026-11-04, on `slice-3` from 0b58ba3f (continuation 4's record), continuing from the lane's STATUS.md. The tree was clean at 0b58ba3f.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 4's parts are committed: *Mark all read* and saved views | 946e1186, 15a5e0f2, 4ca05ce4 and 0b58ba3f in `git log`; `web/src/lib/views.ts`, `web/src/pages/board/SavedViews.tsx`, `web/e2e/103-saved-views.spec.ts` | Yes; 0b58ba3f goes in this continuation's table |
| R200's items are built and typed | As the first lane recorded under *B2 UI* | Yes: read as typed, not measured again |
| The clock banner (R217, B3-G39), which the brief lists, is built | Continuation 1's a34f1cc6 and 4f2ecd34: `web/src/lib/clockJump.ts` with `clockJump.test.ts`, `web/src/components/ClockBanner.tsx`, guard `ui_clock_banner_admins` | Yes: not rebuilt; captured beside the other pages |
| Team's grid lists no claim permission, and its save bar sits inside the table (BAT-40) | `SCOPE_ORDER` is read, write, attach, decide, propose, provision (`web/src/lib/approvals.ts:63`); the connections' scopes admit `claim` (`web/src/api/schema.d.ts:3194`); `role="table"` opens at `web/src/pages/team/Grid.tsx:340` and the save bar is at `:460`, inside it; R85c reads `write` as including `claim` when a session is authorised (`internal/core/stages.go:510`) | Yes |
| The Agents strip's chips link to Team's rows | `/team#impl-1` (`web/e2e/102-agents-strip.spec.ts`); Team's rows carry no anchor (B2-G4) | Yes: part 9 adds them |
| Specs past 109 | R184's ruling 23: specs past ten extend slice 3's own range; 110 to 113 are taken | Yes: a new spec takes the next free number after 113 |
| Needs me's *Review* section and the claim *Check* rows have a server | No ruling on slice 3's B2-G1 through R222. The `B2-G1` entries in the rulings (R-lines for the account page's Revoked group, an approval row's state name and the sanitiser's `<img>`) are earlier phases' B2 gaps, not slice 3's | **No: for the coordinator** |

**Plan, one commit a part.** STATUS.md's order: (1) the captures beside their frames, one run of the screens projects with a slice 3 block in `zz-screens.spec.ts` writing to `BATON_SCREENS` (the lane's scratch folder), Slate light and Graphite dark at 1280 and 390 and WebKit at 1280; the likeliest divergences inspected (the board's strip, lanes and filter bar at 1280 and 390, the ticket's claim line at 1280 and 390, the bell, the *Save view* dialog) and fixed or recorded, the rest recorded as captured; (2) a phone case for the claim line, its dialogs and the composer's after-row; (3) part 9: Team's claim column beside *write*, "by write" on write rows and not a control, a ticked claim box once *write* is taken away, the top box acting on rows without *write*, the review's *Keeps claim* and *Loses claim*, BAT-40's bar outside `role="table"`, and row anchors for the strip; (4) part 8, *Limits and timings*, if the cap allows. Parts 7 (the security page) and 10 (the UI on SSE) are on plan section 11's cut lines and follow.

**Verification standard.** As the first lane's: each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16 with no quiet window. A drawn page is a layout spec (R121a): each part is captured beside its frame, and what diverges is fixed or recorded.

### Commits

| Commit | What |
|---|---|
| 0b58ba3f | Continuation 4's record (its own table did not name it) |
| 26f51214 | This premise note |
| 34840966 | The captures beside their frames and what diverged fixed. `zz-screens.spec.ts` gains "claims screens" (s01-…): the board with the strip, lanes and lease ring, the filter bar and *Save view…* (desktop) or the strip's dialog (phone), the held ticket's claim line, *Take over* and *Break claim*, the ticket the viewer holds, the composer's after-row, the bell's dot and its list. Fixed: in lanes the first card is the first lane's, so the board opens at its top (it opened scrolled to the first column's card in *Nobody holds*); the claim line spans the header's width with its actions at the end (it sat in the header grid's first column); the holder and *Claim* carry the drawn bookmark (`Claim` in `icons/`, ticket-3.html's `i-claim`), and *Break claim…* the danger's words; on a phone a lane's claims and its counts no longer run together ("1 claim0 here"); *Save view* names the view first, then what it keeps |

### Captures

58 shots under the lane's scratch folder (`shots/<project>/<look>/s…`), Slate light and Graphite dark, in the screens (1280), screens-phone (390) and screens-webkit (1280) projects; each run 6 passed. Set beside the design round's frames (side by side, scaled) and read: the board at 1280 and 390, the held ticket at 1280 and 390, the bell's list at 1280 in Graphite dark, and *Save view* at 1280; after the fixes, the board's top and the claim line at 1280 again. The *Take over* and *Break claim* dialogs, the composer's after-row, the bell's dot, the WebKit shots and the other look's shots are captured, not inspected. The clock banner is not captured: the browser world cannot make `clock.jumped`, which a server writes when it starts after a clock jump; its Vitest cases cover it.

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Playwright 101, the new step: the first lane's first card has focus and the page is not scrolled | Keep | Against 0b58ba3f's dist: fails at line 16 (`toBeFocused`: inactive; the focus was on *Nobody holds*' backlog card) |
| The claim line's width, its icons, the danger's words, the phone's lane head and the dialog's order | None: visual, checked in the captures | — |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 92 files, 814 tests passed |
| `guard-check` | 152 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style); `web/dist` is built from 34840966's `web/src` |
| Playwright 101, 103, 105, 106, 108 and 17-lanes, desktop and phone | 10 passed |
| Playwright "claims screens", screens, screens-phone and screens-webkit | 6 passed, twice (before and after the fixes) |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

### R90 triage

- **The board opened scrolled down in lanes:** product defect (this lane's 4eb48683, which made lanes by holder the default). The first card took focus by the columns' order, which in lanes is the first column's card in the last lane; `scrollIntoView` then moved the page. Fixed at the cause: the first card is the first lane's.
- **The claim line was as wide as its words:** product defect (this lane's 91d51569): the header is a two-column grid and the line took the first column. Fixed: it spans both.
- **A phone's lane head read "1 claim0 here":** product defect (this lane's 4eb48683): the phone's head is a block, so the desktop's gap did not apply. Fixed with the title's margin.
- **Load:** every run waited (15.2, 14.4, 14.2); nothing failed for load.

### Plan gaps

- **B2-G18, the bell's rows say the server's words.** A row's title is `notification.list`'s text before its reason ("Your claim on PA-9 was taken over by ops"), where bell-3.html draws "ops took over PA-16 from you"; the notice names no actor as a field, and B3's text is fixed as built. For the coordinator and the screens critic.
- **B2-G19, the ticket's side panel has no *Claims* row.** ticket-3.html draws "Claims · 2 · this one since yesterday" beside *Hand-off*; not built. The next continuation reads whether the snapshot carries the ticket's earlier claims before building it.
- **B2-G20, *Break claim…* is the kit's danger button** (red words on the quiet button, R2-12's page action), where the frame draws it borderless.
- **B2-G21, at 1280 with a filter on, *New ticket* wraps to a second row.** The title row's matching count ("2 of 10 cards match") and 2c's *Clear* sit beside *Workflow* and push it down; board-3.html draws no count there and *Clear* in the filter bar. For continuation 6, with B2-G16, then s02 captured again.
- **B2-G1 stands.**

### Left for continuation 6

A phone case for the claim line, its dialogs and the composer's after-row; part 9 (Team's claim column by *write*, the review's *Keeps claim* and *Loses claim*, BAT-40's bar outside `role="table"`, row anchors `/team#handle`; then a "claims screens" run with `--grep` for Team beside team-3.html); part 8 (*Limits and timings*); B2-G19 if the snapshot carries it; parts 7 and 10 (plan section 11's cut lines).

## B2 UI continuation 6

### Premise note

2026-11-04, on `slice-3` from bdcaa49a (continuation 5's plan gap B2-G21), continuing from the lane's STATUS.md. The tree was clean at bdcaa49a.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 5's parts are committed: the captures beside their frames and their fixes | 26f51214, 34840966, 13f1319a and bdcaa49a in `git log` | Yes; bdcaa49a goes in this continuation's table |
| R200's items, the clock banner (R217's B3-G39) and saved views are built | As the earlier continuations recorded | Yes: read as recorded, not rebuilt |
| B2-G21: the title row carries the matching count and *Clear* | `matchingWords` at `web/src/pages/Board.tsx:760`, shown in the title row at `:993`; the filter bar is `FilterBar` in `web/src/pages/board/SavedViews.tsx` | Yes |
| The phone has no case for the claim line, its dialogs or the composer's after-row | `web/e2e/105-claim-line.spec.ts` and `106-break-claim.spec.ts` run on the desktop; `108-claims-phone.spec.ts` (20 lines) covers the board | Yes |
| Team's grid lists no claim permission, and its save bar sits inside the table (BAT-40) | `SCOPE_ORDER` at `web/src/lib/approvals.ts:63` has no `claim`, read by `web/src/lib/grid.ts` (lines 77, 140, 166, 178, 274) and `Connections.tsx`; the connections' scopes admit `claim` (`web/src/api/schema.d.ts:3194`); `role="table"` opens at `web/src/pages/team/Grid.tsx:340` and the bar is at `:459`, inside it; `hasScope` reads `write` as including `claim` (R85c, `internal/core/stages.go:510`) | Yes |
| Specs past 109 | 110 to 113 are taken (`web/e2e/`); R184's ruling 23 extends slice 3's own range | Yes: a new spec takes 114 onward |
| Needs me's *Review* section and the claim *Check* rows have a server | No ruling on slice 3's B2-G1 through R222 (`phase-2-build`'s rulings) | **No: for the coordinator** |

**Plan, one commit a part.** (1) B2-G21: the count and *Clear* leave the title row for the filter bar, as board-3.html draws, then s02 captured again; (2) a `@phone` case in 108 for the claim line, its dialogs and the composer's after-row; (3) part 9, Team: the claim column third, beside *write*; a write row's claim cell says "by write" and is not a control; taking *write* away leaves claim ticked unless it is taken too; the top box acts only on rows without *write*; the review's *Keeps claim* and *Loses claim*; BAT-40's bar outside `role="table"`; row anchors for the strip's links; then Team captured beside team-3.html; (4) part 8, *Limits and timings*, if the cap allows; (5) B2-G19 if the snapshot carries earlier claims. Parts 7 and 10 are on plan section 11's cut lines and follow.

**Verification standard.** As the earlier continuations': each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16 with no quiet window. Each part is captured beside its frame, and what diverges is fixed or recorded.

### Commits

| Commit | What |
|---|---|
| bdcaa49a | Continuation 5's plan gap B2-G21 (its own table did not name it) |
| 407da280 | This premise note |
| 11ebd96a | B2-G21: with a filter on, the board's title row stays one line. *Clear* moves to the filter bar's end beside *Save view…*, as board-3.html draws, and the title row draws no matching count, which the page's live region still says (Playwright p27). On a phone the ticket's claim line puts *Take over* and *Break claim* in a row across it, and *Take over* and the hand-off's after-row work there (Playwright 108) |
| c589a611 | Playwright 108: the claim line's two actions share their row in equal halves, as drawn |
| 322ebdd5 | Part 9, Team's grid with claim (team-3.html): claim third, beside *write*; "by write" on a write row, not a control (R85c), so giving *write* is one change and sends no `claim`; taking *write* away leaves claim a ticked box unless it is taken too, and a *write* given and taken back leaves the row as it was; claim's top box acts on the rows without *write*, its head saying how many hold it by write; the key after the table; the review's *Keeps claim* and *Loses claim*; a stored `claim` kept through a change to another permission (it was dropped before); BAT-40, the key and the save bar after `role="table"`; the strip's chip opens Team at the agent's row (`#member-<handle>`). Guard `ui_grid_claim_by_write` |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Playwright p27, Filter: no count in the title row, the count in the live region, *New ticket* beside the heading, *Clear* in the filter bar | Keep | Against bdcaa49a's `web/src`: fails at line 201 (`board-matching` still shown). The row-height and *Clear* assertions after it were not reached in that run |
| Playwright 108, the phone's claim line, *Take over* and the after-row | Keep | Without HoldLine's phone rule: fails at line 42 (the two actions not in equal halves) |
| Vitest `grid.test.ts`, "claim by write" (3 cases) and "a stored claim" | Keep | Against 407da280's `grid.ts`, `Grid.tsx` and `Grid.module.css`: all four fail; "a stored claim" shows the dropped `claim` |
| Vitest `Grid.test.tsx`, by write, the claim head's words, and the key and bar after `role="table"` | Keep | Against the same: fails (no claim cell). The BAT-40 assertions were not reached separately |
| Vitest `grid.test.ts`, two earlier cases changed: `cellOf` names `byWrite`; "left with none" takes claim away too, since taking *write* away now leaves claim | Keep | — |
| Playwright 102, the strip's chip opens Team at the row | Keep | Against bdcaa49a's `AgentsStrip.tsx`, `Team.tsx` and `Table.tsx` (unchanged until 322ebdd5): fails at line 16 (the link was `/team#impl-1`, and Team's rows had no id). The scroll assertion after it was not reached in that run |
| Guard `ui_grid_claim_by_write` | Keep | `guard-check`: the case fails with the guard off |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 92 files, 819 tests passed |
| `guard-check` | 153 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style); `web/dist` is built from 322ebdd5's `web/src` |
| Playwright 102, p27, 103 and 108, desktop and phone | 16 passed |
| Playwright p37 (Team's grid), desktop and phone | 2 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |
| Captures | Not run in this continuation: s02 (the filter bar) and Team beside team-3.html are for continuation 7 |

### R90 triage

- **A stored `claim` was dropped by any other change on Team's grid:** product defect (BAT-38's grid, before claim was a column): the grid sorted a connection's permissions by the six-permission order, which has no `claim`, so a save sent the set without it. Fixed at the cause: the grid's own order has seven.
- **Load:** every run waited for a one-minute load under 16 (14.6, 13.9, 11.4, 10.4, 14.4); nothing failed for load.

### Plan gaps

- **B2-G22, the review does not name the claims a connection's sessions hold.** team-3.html's review says "Its claim on PA-12 ends; PA-12 goes unheld into the ready lists." A connection row carries no claims; Team would read each workspace's board to find the cards its sessions hold. Not built; for continuation 7 or the coordinator.
- **B2-G23, *Change permissions…* and the permission filter list six permissions.** The dialog for ticked rows and the filter's *Has*/*Lacks* keep the six-permission order (`SCOPE_ORDER`, shared with the enrol dialog and the approve page); team-3.html draws neither with claim. Changing the shared order would change the approve page, so it stays.
- **B2-G1 stands.**

### Left for continuation 7

Captures: s02 (the filter bar at 1280) again, and Team beside team-3.html at 1280 and 390, Slate light and Graphite dark, and WebKit at 1280 (add Team to "claims screens"); a Playwright spec for Team's claim column (114, R184's ruling 23); part 8 (*Limits and timings*); B2-G19 if the snapshot carries earlier claims; B2-G22; parts 7 and 10 (plan section 11's cut lines).

## B2 UI continuation 7

### Premise note

2026-11-04, on `slice-3` from 3ddb67b3 (continuation 6's record), continuing from the lane's STATUS.md. The tree was clean at 3ddb67b3.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 6's parts are committed: B2-G21, the phone's claim line, Team's grid with claim, and their record | 407da280, 11ebd96a, c589a611, 322ebdd5, 0533201f and 3ddb67b3 in `git log` | Yes; 0533201f and 3ddb67b3 go in this continuation's table |
| R200's items are built: rows at 400 with `holder` and `lease` as short values, the agents row's 999+, the lease's "not renewing" | `RowBudget = 400` at `internal/ticket/fit.go:26`; `holder` `me`/`other` at `internal/ticket/holders.go:90`; `CountText` "999+" at `internal/api/ticket.go:372`; `leaseWords` at `web/src/lib/claims.ts:45` | Yes: read as recorded, not rebuilt |
| The admins' clock banner (R217's B3-G39) is built | `web/src/components/ClockBanner.tsx`, `web/src/lib/clockJump.ts` with its Vitest | Yes |
| Team's grid with claim is built and not yet captured beside team-3.html | "claims screens" in `web/e2e/zz-screens.spec.ts:1098` ends at the bell; no Team shot | Yes |
| The workflow editor has four tabs and no *Limits and timings* | `TABS` at `web/src/pages/WorkflowEditor.tsx:65`; the config's `limits` and `timings` at `internal/workflow/claims.go:8` and `:18`, `grants.claim_takeover` at `internal/workflow/config.go:318`; their ranges are the schema's (`minimum`/`maximum` tags), not `workflow.Validate`'s | Yes |
| Server admin's security section and the live mark are not built | `security_event.list` is in `web/src/api/schema.d.ts:959`; no reader in `web/src/pages` | Yes |
| Needs me's *Review* section and the claim *Check* rows have a server | B2-G1 unruled through R223 (`phase-2-build`'s rulings) | **No: for the coordinator** |

**Plan, one commit a part.** (1) Team added to "claims screens" (the grid, write taken away, the review) and s02 captured again, each beside its frame, divergences fixed; (2) Playwright 114, Team's claim column; (3) part 8, the *Limits and timings* tab (workflow-limits.html): claim limits for the workspace, each role and each agent; the six timings with the fixed 8 hours; who may take over; each field's line, "was" on a changed field, the lease's renewal line; checked by `config.validate` with the bar counting problems; then captured beside its frames; (4) parts 7 and 10 as the cap allows, on plan section 11's cut lines.

**Verification standard.** As the earlier continuations': each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16 with no quiet window. Each part is captured beside its frame, and what diverges is fixed or recorded.

### Commits

| Commit | What |
|---|---|
| 0533201f | Continuation 6's record (its own table did not name it) |
| 3ddb67b3 | Continuation 6's record: Playwright 102's red run as run |
| 2ca69237 | This premise note |
| 0cd70b67 | Captures: "claims screens" ends on Team's grid with claim (team-3.html): the grid with a write row's claim by write, write taken away leaving claim ticked, and the review saying the connection keeps claim |
| 91daabc8 | Playwright 114, Team's grid with claim: by write is words and no control; taking *write* away leaves claim a ticked box unless it is unticked too; the review's *Keeps claim* and *Loses claim*; the save sends `claim` for the connection that keeps it; the key and the save bar after `role="table"` (BAT-40) |
| 89008a72 | Part 8's model, `web/src/lib/limits.ts`: the claim limits, the six timings (stored in seconds, shown in minutes or hours, A4's when absent), the takeover roles; the lease's renewal line; "was" on a changed field; a value typed back puts back the stored config's own; a `config.validate` refusal read to its field with the words of what is allowed. The tab itself is for continuation 8 |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Playwright 114, Team's claim column, desktop and phone | Keep | Against bdcaa49a's `web/src` (before 322ebdd5), built: fails at line 30 (no by-write cell). Its first green-looking run failed at line 61 on a race (the server read before the batch's answer); the spec waits for the answer |
| Vitest `limits.test.ts`, 6 cases | Keep | The module did not exist before 89008a72 (the import fails) |
| "claims screens" Team shots (s11 to s13; on a phone s10 to s12) | Keep | A capture, not a test |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 93 files, 825 tests passed |
| `guard-check` | 153 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style), twice: for 114's red run and after it; `web/dist` is built from HEAD's `web/src` |
| Playwright 114 and p37, desktop and phone | 4 passed |
| "claims screens", Slate light and Graphite dark at 1280 and 390, WebKit at 1280 | 6 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

**Captures beside their frames.** The frames under the plan's design shots were taken before team-3.html's last three commits, so the lane rendered the committed page's frames again (Slate light `?p=c&t=light` and Graphite dark `?p=b&t=dark`, at 1280 and 390) and set each capture beside them, in the lane's scratch folder. Team's grid, write taken away and the review match, at 1280, 390 and in WebKit: the claim column third, "by write" with a tick, the head's count, the key and the save bar after the table, the phone's rows of three. Two differences stay: the review names no claim a connection's sessions hold (B2-G22), and the app's Team header carries *Invite a person*, from an earlier slice, which team-3.html does not draw. s02 (the filter bar) matches B2-G21's fix.

### R90 triage

- **Playwright 114's save read the server before the batch's answer:** tooling (the spec). It waited for the request, not the response; it now waits for the answer and checks its status.
- **The plan's design shots for team-3 are older than the committed page:** environment (the frames were taken at 02:28 on 2026-11-02, before team-3.html's commits 4d7f043e, de9a8458 and 34ae2428). The lane renders frames from the committed pages.
- **Load:** every run waited for a one-minute load under 16 (4.2, 13.0, 10.0); nothing failed for load.

### Plan gaps

- **B2-G24, a run gap under the idle limit is clamped, not refused.** workflow-limits.html says `config.validate` refuses it "the same way" as a short lease; `TimingSet` (`internal/workflow/claims.go`) reads the run gap as at least the idle limit, and `workflow.Validate` has no timing check. The tab will say so in the run gap's line ("Never shorter than the idle limit") and show no refusal. A refusal is B1's change, for the coordinator.
- **B2-G25, `config.validate`'s schema refusal reaches the editor as an error.** A timing out of its range fails the request's schema (400 `validation_failed`, the field as `config.timings.lease_s`), not `config_invalid`'s list, and the editor's check drops a failed call, so the bar keeps the last check. Part 8 reads that refusal into the check (`limitsField`, `limitsWords`); recorded so the review knows the bar's count includes schema refusals.
- **B2-G1, B2-G22 and B2-G23 stand.**

### Left for continuation 8

Part 8's tab: *Limits and timings* fifth in `TABS` (`WorkflowEditor.tsx:65`), built on `lib/limits.ts` in workflow-limits.html's structure (`lt-*` in slice-3.css: the three sections, each row's label, field, unit, "was" and line; *Add a role* and *Add an agent* from `useMembers`; the takeover roles' chips), the 400 from `config.validate` read into the bar and the field, *Go to the first* opening this tab; a Playwright spec (115); captures beside workflow-limits.html's two frames (rendered from the committed page). Then parts 7 (security and sign-ins, spec 107) and 10 (the live mark, spec 109), plan section 11's cut lines; B2-G19 if the snapshot carries earlier claims.

## B2 UI continuation 8

### Premise note

2026-11-04, on `slice-3` from d11133ec (continuation 7's record), continuing from the lane's STATUS.md. The tree was clean at d11133ec.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 7's parts are committed: Team's captures, Playwright 114, part 8's model and their record | 2ca69237, 0cd70b67, 91daabc8, 89008a72 and d11133ec in `git log` | Yes; d11133ec goes in this continuation's table |
| R200's items and R217's B3-G39 are built | `RowBudget = 400` at `internal/ticket/fit.go:26`; `web/src/components/ClockBanner.tsx`, `web/src/lib/clockJump.ts` and `clockJump.test.ts` | Yes: read as recorded, not rebuilt |
| Part 8's model is built and no page uses it | `web/src/lib/limits.ts` (`TIMINGS`, `setTiming`, `setLimit`, `setTakeover`, `limitsField`, `limitsWords`); `TABS` at `web/src/pages/WorkflowEditor.tsx:65` has four tabs | Yes |
| A refusal of the request's schema reaches the editor's check as an error and is dropped | `.catch(() => undefined)` at `web/src/pages/WorkflowEditor.tsx:228`; `ApiError.problem.violations` at `web/src/api/client.ts:38` | Yes |
| 2d's bar keeps *Review and save* on while a `config_invalid` problem stands (the sheet's *Save* is off); workflow-limits.html turns it off for a refused value | `disabled={!check}` at `web/src/pages/WorkflowEditor.tsx:492`; workflow-editor.html's bar with problems; workflow-limits.html's second frame | Yes: a schema refusal has no changes for the sheet to review, so the bar turns *Review and save* off for it and says why; 2d's problems keep 2d's bar |
| Server admin's security section is not built | No reader of `security_event.list` under `web/src/pages` or `web/src/components` | Yes |
| Needs me's *Review* section and the claim *Check* rows have a server | B2-G1 unruled through R223 | **No: for the coordinator** |

**Plan, one commit a part.** (1) Part 8's tab, *Limits and timings*, fifth, in workflow-limits.html's structure (`lt-*` rules into the editor's module): the three sections, each row's label, field, unit, "was" and line; *Add a role* and *Add an agent* from the members; the takeover roles' chips; each field keeps its text and writes the draft only from a parsed value; the schema's refusal read into the check, the field and the bar, *Go to the first* opening this tab; (2) Playwright 115 for the tab, and captures beside workflow-limits.html's two frames (rendered from the committed page); (3) part 7, the security section and an account's sign-in activity (spec 107), as the cap allows; then part 10 (spec 109).

**Verification standard.** As the earlier continuations': each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, `guard-check`, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16 with no quiet window. Each part is captured beside its frame, and what diverges is fixed or recorded.

**Resumed.** The run that wrote this note stopped on a usage limit with part 8's tab built and not committed (`LimitsTab.tsx`, spec 115, and edits to `limits.ts`, `limits.test.ts`, `workflowDraft.ts`, `WorkflowEditor.tsx` and `Workflow.module.css`). A fresh lane read those edits, checked them against workflow-limits.html and the server, and committed them below. Two facts were confirmed in the server before committing: `config.validate`'s changes name the config's other sections by their JSON (`timings`, `limits`, `grants`; `Diff` in `internal/workflow/diff.go`), which the review's words read; and `grants.claim_takeover` is a pointer to a list (`internal/workflow/config.go`), so an empty list is kept and means no role.

### Commits

| Commit | What |
|---|---|
| d11133ec | Continuation 7's record |
| 4ed5783a | This premise note |
| c7226ff1 | Part 8, the *Limits and timings* tab, fifth: claim limits (the workspace, each role, each agent, *Add a role* and *Add an agent* from the members), the six timings with the fixed 8 hours after the run gap, who may take over. Each field keeps its text and writes the draft only from a parsed value; a stored value typed back is unchanged (`parseTiming`, `sameConfig`). A refusal of `config.validate`'s schema, of one field (`field`, no list) or several (`violations`), is drawn on its field with why and what is allowed; the bar counts and names it and turns *Review and save* off, saying why and naming the field's words; *Go to the first* opens the tab. The review words each section's changes (`sectionChangeWords`). Vitest `limits.test.ts` |
| 85cdf35b | Playwright 115, the tab |
| 86193a57 | The tab as workflow-limits.html draws it: the tabs, then the sections, with no column map and no columns' explanation above them, desktop and phone; 115 checks no map is shown |
| c633584a | Captures: "limits screens" (`zz-screens.spec.ts`), the tab with the lease at 20 and reviewer's limit at 2, then a lease of 0.5 minutes refused |
| dcd6def2 | Playwright 70: on a phone the board's *Workflow* sits in the search's row and the tools keep two rows, as board-3.html's phone draws them |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Playwright 115, desktop and phone | Keep | Against d11133ec's `web/src`, built: fails at line 30 (no tab). Against 85cdf35b's: fails at line 32 (the map above the tab). The run of the inherited edits failed at line 47: a one-field refusal carries `field` and no `violations`, and the editor read only the list |
| Vitest `limits.test.ts`, 6 more cases (12 in all) | Keep | The functions they call did not exist at d11133ec (the import fails) |
| Playwright 70, the board's way in on a phone | Keep, changed | Its old assertion (one row) fails at d11133ec and at HEAD alike: 4ca05ce4's View select put View and Lanes in a second row, as board-3.html's phone draws them. The new assertion passes at HEAD |
| "limits screens", Slate light and Graphite dark at 1280 and 390, WebKit at 1280 | Keep | A capture, not a test |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 93 files, 831 tests passed |
| `guard-check` | 153 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style); `web/dist` built from HEAD's `web/src` after the red runs |
| Playwright 115, desktop and phone | 2 passed |
| Playwright 68 to 71 (2d's editor), desktop, phone and WebKit | 35 passed, 41 skipped by tag, 1 failed (70's one-row assertion, above); 70 on a phone after dcd6def2: 3 passed, 4 skipped |
| "limits screens" on the three screens projects | 6 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

**Captures beside their frames.** Frames rendered from the committed workflow-limits.html; the pairs are in the lane's scratch folder. Frame 1 (the lease at 20, reviewer's limit at 2) and frame 2 (the lease refused) match at 1280 in Slate light and Graphite dark, at 390 and in WebKit: the three sections, each row's label, field, unit, "was" and line, the changed row's tint, the fixed 8 hours, the takeover chips, and the bar's "checked: 1 problem stops a save, the lease" with *Fix it to review and save.* and *Review and save* off. Fixed: the column map and 2d's explanation stood above the tab (86193a57). Left: the workspace's line has no "9 held now" (B2-G26); the bar's problem is 2d's underlined button where the frame draws red words; the frame's roles and agents differ by the world's data only.

### R90 triage

- **A one-field schema refusal was not read:** product defect (the inherited edits). `schemaProblem` (`internal/httpapi/errors.go`) sends `violations` only for more than one broken rule; the editor now reads `field` as one violation. Red at line 47 before, green after.
- **The column map above Limits and timings:** product defect (fidelity). Fixed in 86193a57, with 115's check.
- **Playwright 70's "tools in one row":** tooling (a 2d spec that slice 3's design superseded). 4ca05ce4 added View beside Lanes, and board-3.html's phone wraps them under the search; 70 was not rerun then. Fixed in the spec, not the board.
- **115's save stopped at the confirm:** tooling (the spec). Who may take over is authority, so 2d's rule asks to confirm (R169 F16); the spec confirms.
- **Load:** every run waited for a one-minute load under 16 (2.3 to 7.1); nothing failed for load.

### Plan gaps

- **B2-G26, the workspace limit's "9 held now".** workflow-limits.html's line under *This workspace* names the claims held now; no read gives a workspace's count (board.get's agents stop at 20, the digest's line is the session's own). The line says "Empty: no limit." A count on `config.get` or `board.get` is a server change, for the coordinator.
- **B2-G27, the save's confirm speaks of moves.** A save of limits, timings or who may take over asks to be confirmed (2d's rule: anything but labels, descriptions and the order), and the dialog's line says "agents meet the new moves at their next move". Whether these saves confirm, and the dialog's words for them, are not drawn; for the coordinator.
- **B2-G1, B2-G22, B2-G23 and B2-G24 stand.**

## B2 UI continuation 9

### Premise note

2026-11-04, on `slice-3` from 4d5060d3 (continuation 8's record), continuing from the lane's STATUS.md. The tree was clean at 4d5060d3.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 8's parts are committed | 4ed5783a to 4d5060d3 in `git log` | Yes; 4d5060d3 goes in this continuation's table |
| R200's items, R217's B3-G39 and parts 1 to 6, 8 and 9 are built | Continuation 8's premise note; `RowBudget = 400` at `internal/ticket/fit.go:26`; `web/src/components/ClockBanner.tsx` mounted at `web/src/components/Layout.tsx:108` | Yes: read as recorded, not rebuilt |
| Part 7 is not built: no page reads `security_event.list` or `me.signins` | The only reader of either under `web/src` is the bell's link to `/me#signins` (`web/src/lib/notifications.ts:67`, `web/src/components/Bell.tsx:164`); no spec 107 in `web/e2e` | Yes |
| The server's reads are built | `security_event.list` and `me.signins` bound at `internal/secevent/list.go:27`; `SecurityEvent` (`internal/api/claim.go:284`: minute, code, rule, address, credential, actor, count) and `SignIn` (`:309`: at, minute, address, client, result, count, new); the bell's `sign_in_failed` row at `internal/needs/notify.go:301`, five failures in an hour from addresses new to the account | Yes |
| A security row carries no operation or object | `api.SecurityEvent` and `listColumns` (`internal/secevent/list.go:44`) select none, though the bucket holds them | Yes: security.html's "Tried to move PB-7" cannot be worded; a row is worded by its code and rule (plan gap B2-G28) |
| An account's sign-in activity has no token use | `me.signins` selects `signed_in` rows and `auth.login` refusals only, and sets every row's `client` to the web's (`internal/secevent/signins.go:35`, `:67`) | Yes: the frame's "Personal token used" row has no data (B2-G28) |
| A spec can make five failed sign-ins from a new address | The e2e server trusts loopback's `X-Forwarded-For` (`web/e2e/support/server.ts:78`); the back-off frees 5 failures (`internal/auth/throttle.go`); the stream writes its buckets every 30 s (`internal/secevent/module.go:22`) | Yes: spec 107 waits for the flush |
| Needs me's *Review* section and the claim *Check* rows have a server | B2-G1 unruled through R223 | **No: for the coordinator** |
| The live mark follows a stream | Every page's feed is a long-poll (`web/src/lib/feed.ts`; `web/src/pages/Board.tsx:250`, `Needs.tsx:147`); `event.stream` is in the schema (`web/src/api/schema.d.ts:522`) | Yes: part 10 is not built |

**Reading security.html's tabs.** The frame draws Server admin as two tabs, *Workspaces* with its count and *Security*, and no *Accounts*. The page today stacks the storage line, *Accounts* and *Workspaces*, and eight specs visit `/admin` for them. The build keeps the frame's two tabs: the first, *Workspaces*, holds the page as it is (storage, accounts and workspaces), and *Security* is the frame's section, chosen by `/admin#security`; any other address opens the first. That the first tab holds the accounts under the name *Workspaces* is for the screens critic (B2-G29).

**Plan, one commit a part.** (1) `web/src/lib/security.ts`, the words: each code's kind and line, who and where a row opens, the times, the filters and the shown count, each sign-in row and the notices, with Vitest; (2) the *Security* tab on Server admin (security.html frame 1); (3) the account's *Sign-in activity* (frame 2), its notice from the bell's unread `sign_in_failed` row, *Change password* and *That was me*; (4) the next sign-in's banner (frame 3), in ClockBanner's pattern, gone when the activity is opened or the banner dismissed; (5) Playwright 107; (6) captures beside the three frames, and fixes; then part 10 (spec 109) as the cap allows.

**Verification standard.** As the earlier continuations': each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, `guard-check`, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched; every run waits for a one-minute load under 16 with no quiet window. Each part is captured beside its frame, and what diverges is fixed or recorded.

### Commits

| Commit | What |
|---|---|
| 4d5060d3 | Continuation 8's record |
| 8ee38b54 | This premise note |
| 2c229f96 | Part 7's words, `web/src/lib/security.ts`: each security event's kind and line by its code and rule (a failed sign-in names a handle and no credential), who it names and where an operator acts on it, the times, the *Kind* and *When* filters and the shown count; each sign-in row, the account's notice and the banner's words. Vitest `security.test.ts`; guard `ui_signin_notice_new` |
| 6bca7385 | Server admin in two tabs, *Workspaces* with its count (the page as it was) and *Security* at `/admin#security`: the events newest first, up to 2,000 read 200 at a time, the explain line, the selects, the shown count, each row's when, who (an agent's or a person's avatar), from, what and times, opening the account on Server admin, the agent on Team or the operator's own sign-in activity; a connection used from another address in the warning's edge; the phone's stacked rows |
| c237403d | The account's *Sign-in activity* after *Password*: the last 30 days of `me.signins`, a failure from an address new to the account in the warning's tone, the foot on the last 8 addresses. While the bell's failed sign-ins row is unread when the page opens (also on the way from the bell, whose row reads it), the notice says how many, from which new addresses and when; *Change password* goes to the page's password, *That was me* reads the row (the notice and the bell's dot go). `/me#signins` scrolls to it |
| 4454136f | The next sign-in's banner, in the kit's notice as the clock banner is: how many failed sign-ins while you were away, from an address or addresses new to you, with *Sign-in activity* and *Dismiss*; gone once the account page is opened or it is dismissed, until a newer row; neither reads the row |
| f39d19bc | Playwright 107, the security page |
| 30e0153f | The banner's actions at the end of its line, on a phone too, as the third frame draws them |
| 9dfb8c8a | Captures: "security screens" (`zz-screens.spec.ts`), the banner, the Security tab and the sign-in activity with its notice |
| 3e48d100 | Vitest `Me.test.tsx`: the account's regions in order, *Sign-in activity* after *Password* |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Vitest `security.test.ts`, 6 cases | Keep | The module did not exist at 8ee38b54 (the import fails); `ui_signin_notice_new` fails with its guard off (`guard-check`) |
| Playwright 107, 2 cases, desktop and phone | Keep | Against 2c229f96's `web/src`, built: the first fails at line 56 (no *Security* tab), the second at the banner's words |
| Vitest `Me.test.tsx`, the regions' order | Keep, changed | Failed at c237403d's tree with the new section (6 regions, not 5); passes with its new list |
| "security screens", Slate light and Graphite dark at 1280 and 390, WebKit at 1280 | Keep | A capture, not a test |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 94 files, 837 tests passed |
| `guard-check` | 154 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style); `web/dist` built from HEAD's `web/src` after the red run |
| Playwright 107, 18, 98 and 14, desktop, phone and WebKit | 11 passed (18, 98 and 14 visit Server admin and the layout the tabs and banner changed) |
| "security screens" on the three screens projects | 6 passed |
| `go test ./tools/namescan/` | ok |
| `go build`, `go vet`, `gofmt`, the Go packages | Not run: no Go source changed |

**Captures beside their frames.** Frames rendered from the committed security.html; the pairs are in the lane's scratch folder. Frame 1 (the Security tab) matches at 1280 in Slate light and Graphite dark, at 390 and in WebKit: the tabs with *Workspaces*' count, the explain line, the two selects and "1 row · 5 events" at the right (under them on a phone), the table's head, the row's when, avatar and who, the address in code, the words and the count (stacked, with "5×", on a phone). Frame 2 (the sign-in activity) matches: the panel's key icon, heading and "Last 30 days", the notice with *Change password* primary and *That was me*, the rows' icons and words, the foot. Frame 3 (the banner) matches after 30e0153f: one line, *Sign-in activity* and the dismiss at its end. Fixed: the banner's actions stood under its words (30e0153f). Left, by the data the reads carry (B2-G28): the frame's "new to this account" under an address and "lead was told on the bell" on the admin's row; "Tried to move PB-7" (no object); "impl-2 on box-c" (no host); "Signed in, this browser" and the personal token's row on the account. The capture's banner also stands above the Security tab, as it does above any page while the row is unread.

### R90 triage

- **`Me.test.tsx`'s regions' order:** tooling (a test of the page's sections that the new section extends). Updated in 3e48d100.
- **Playwright 107's who cell held the avatar's initial:** tooling (the spec). The avatar is hidden from a screen reader, and `toHaveText` reads it; the spec matches the words after it.
- **The banner's actions under its words:** product defect (fidelity). Fixed in 30e0153f.
- **The pairing tools under `python3 -I`:** environment. `-I` leaves out the user's site packages, where the image library is; the lane's own tools ran without it.
- **Load:** every run waited for a one-minute load under 16 (5.8 to 13.7); nothing failed for load.

### Plan gaps

- **B2-G28, what the security reads leave out.** `security_event.list` sends no operation or object, no "new to this account" and no connection's host, so security.html's "Tried to move PB-7", "new to this account", "impl-2 on box-c" and "lead was told on the bell" are not drawn; a row is worded by its code and rule, and a failed sign-in is told from a refused credential by naming a handle and no credential. `me.signins` holds no personal token use and no session, so the frame's "Personal token used" row and "this browser" are not drawn. Each is a server change in B3's files, for the coordinator.
- **B2-G29, Server admin's first tab.** security.html draws two tabs, *Workspaces* and *Security*, and no *Accounts*. The first tab holds the page as it was (the storage line, *Accounts* and *Workspaces*) under the name *Workspaces*; whether accounts get a tab of their own is for the screens critic.
- **B2-G30, the next sign-in's notice stands until opened or dismissed.** security.html's caption says it shows once, on the first page after signing in. The build shows it on every page while the bell's row is unread, until the account page is opened or it is dismissed, in this browser; a sign-in reads no state that would say "first page". For the screens critic.
- **B2-G1, B2-G22, B2-G23, B2-G24, B2-G26 and B2-G27 stand.**

### Left for continuation 10

Part 10, the live mark (spec 109): one multi-workspace stream (`event.stream`, `GET /v1/events/stream`), falling back to `event.list`'s long-poll after two failures (ruling 14). Needs me's *Review* section and the claim *Check* rows wait on B2-G1.

## B2 UI continuation 10

### Premise note

2026-11-04, on `slice-3` from 796e576e (continuation 9's record), continuing from the lane's STATUS.md. The tree was clean at 796e576e.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Continuation 9's parts are committed | 8ee38b54 to 796e576e in `git log` | Yes; 796e576e goes in this continuation's table |
| R200's items, R217's B3-G39 and parts 1 to 9 are built | Continuation 9's premise note and record; spec 107 at `web/e2e/107-security-page.spec.ts` | Yes: read as recorded, not rebuilt |
| Part 7 has three small follow-ups | Spec 107 never opens the bell's `sign_in_failed` row before `/me#signins`; `failFive` (`web/e2e/107-security-page.spec.ts:19`) and the "security screens" loop (`web/e2e/zz-screens.spec.ts:1243`) can straddle a minute, making two rows; `AdminTabs` navigates with only a hash (`web/src/pages/ServerAdmin.tsx:102`), which drops the query | Yes |
| The stream is served | `event.stream` at `GET /v1/events/stream` (`internal/api/register.go:973`, bound at `internal/feed/module.go:118`), served by `internal/httpapi/stream.go:34`: the first read answers at once; each event a frame whose `id:` is the cursor map; an empty page a `: keep-alive` comment, every 15 s at most; a refusal a last frame, `event: problem`; `Last-Event-ID` resumes (`internal/feed/stream.go:40`) | Yes |
| Part 10 is not built: nothing in the UI reads the stream | The only `/v1/events/stream` under `web/src` is `web/src/api/schema.d.ts:522`; each page's feed is a long-poll (`web/src/lib/feed.ts` on `event.read` for the board at `web/src/pages/Board.tsx:245`, a ticket and Decide's up to three workspaces at `web/src/pages/decide/live.ts:52`; `web/src/lib/needsFeed.ts` on `event.list` for Needs me at `web/src/pages/Needs.tsx:147`) | Yes |
| The typed client can read a stream | openapi-fetch 0.17 returns the body for `parseAs: 'stream'` and parses a refusal's body as JSON, so `call()` throws an `ApiError` for a refused first read | Yes |
| The stream has no ticket filter | `EventListIn` (`internal/api/feed.go:70`) filters by type, addressee, decision and actor; it reads every workspace in the caller's scope, from its cursor or its head | Yes: a ticket's History keeps its `event.read` long-poll (plan gap B2-G31) |
| Needs me's *Review* section and the claim *Check* rows have a server | No ruling on B2-G1 after R200 (`phase-2-build`'s rulings through R223) | **No: still for the coordinator** |
| A design page draws the live mark anew | board-3.html and needs-3.html draw the head's "Live" as the app does | No: part 10 changes what the mark follows, not how it looks; no new capture |

**Plan, one commit a step.** (1) Part 7's follow-ups: spec 107 opens the bell's row on the way to the account; both five-failure loops wait past a minute's 50th second; *Workspaces* and *Security* keep the address's query. (2) `web/src/lib/stream.ts`: the frames of a server-sent stream and the opening of `event.stream` through the typed client, with Vitest. (3) The event.list feed (`needsFeed.ts`, made `listFeed.ts`) gains the stream: once it has caught up it follows `event.stream` from its cursor map (`Last-Event-ID` when it opens again), a frame or comment saying live; a stream that ends before giving a frame or comment, or goes silent for 45 s, is a failure, and after two in a row the feed keeps `event.list`'s long-poll for the page's life; a 401 ends it; with Vitest. (4) Needs me, the board (its one key, its own workspace's events) and Decide (one stream for its workspaces, `decision.*`) follow it. (5) Playwright 109.

**Verification standard.** As the earlier continuations': each behavioural claim has a Vitest or Playwright case red without it, the red run named; the typecheck, Vitest with two workers, `guard-check`, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched (the board's, Needs me's and Decide's live specs among them); every run waits for a one-minute load under 16 with no quiet window.

### Resumed (premise)

2026-11-04, a fresh lane on `slice-3` at 81c81ed7, after a usage limit cut this continuation off.

| Premise | Where it holds | Confirmed |
|---|---|---|
| Steps (1) and (2) are committed | 4ce15f2c and 579b708f (part 7's follow-ups), 81c81ed7 (`web/src/lib/stream.ts`, Vitest `stream.test.ts`) | Yes |
| The uncommitted edits are steps (3) to (5) and nothing else | `git diff` matches the lane's saved patch byte for byte; the untracked file is `web/e2e/109-live-stream.spec.ts`. They touch `web/src/lib/listFeed.ts` (the stream once caught up, from `:145`), `listFeed.test.ts`, `feed.ts` (`watchNetwork` takes any feed with `offline` and `online`), `pages/Board.tsx:249`, `pages/Needs.tsx:146`, `pages/decide/live.ts:54` and `ui-guardcases.txt` | Yes |
| 81c81ed7 builds | It moved `needsFeed.ts` to `listFeed.ts` with no change inside, while the committed `Needs.tsx:34` and `listFeed.test.ts` still import `./needsFeed` | **No: the next commit builds again (triage below)** |
| The server's stream answers at once | `internal/httpapi/stream.go:35`: the first read runs at once, so a healthy stream gives a frame or a comment before any wait | Yes: a stream that gives neither before it ends or goes silent is a failure |
| Only the three feeds and the clock banner read `event.list` in the UI | `ClockBanner.tsx:42` (`types=clock.jumped`), `Board.tsx:254`, `Needs.tsx:154`, `decide/live.ts:63` | Yes: spec 109 leaves the banner's read out |

**Plan.** (A) Steps (3) and (4) in one commit, since the tree builds only with both; (B) Playwright 109, with the live specs the feeds run under (07, 54, 32, 37); (C) this record. **Verification standard** as above; the red runs check out 579b708f's `web/src`.

### Commits

| Commit | What |
|---|---|
| 796e576e | Continuation 9's record |
| b13739f7 | This continuation's premise note |
| 4ce15f2c | Part 7's follow-ups: Server admin's tabs keep the address's query (`?q=` finds an account); Playwright 107 opens the sign-in activity from the bell's `sign_in_failed` row, which reads the row on the way, and expects the notice; both five-failure loops (107 and "security screens") begin before a minute's 51st second, so the failures make one row |
| 579b708f | Playwright 107 checks the notice once the bell has read its row again |
| 81c81ed7 | `web/src/lib/stream.ts`: `openEventStream` opens `event.stream` through the typed client (the cursor map as `after=`, and as `Last-Event-ID` when opened again), and `FrameSplitter` and `readFrames` split what it sends into events with their cursor maps, comments and a last frame's refusal; a stream silent past its comments ends as `StreamStalled`. It also moved `needsFeed.ts` to `listFeed.ts` (triage) |
| 09f8643c | The resumed premise note |
| ac161ba5 | `ListFeed` (`web/src/lib/listFeed.ts`) follows the stream once caught up, and keeps `event.list`'s long-poll after two failed streams; Needs me (`addressed_to=me`), the board (its own workspace's events, from its sequence) and Decide (`decision.*`, one stream for its workspaces) follow it; guards `ui_list_feed_resume` (was `ui_needs_feed_resume`), `ui_stream_fallback`, `ui_stream_stall` |
| 052ccb53 | Playwright 109 |
| (this commit) | This record |

**What the live mark follows now.** A page reads `event.list` once, briefly (`wait=1`), so the mark says live as soon as the server answers and a restore (a new epoch) is seen; once caught up it opens one `event.stream` from the read's cursor map. Each frame's `id:` is the cursor after its event; a frame or a comment says live. A stream that ends is read briefly again and opened again with `Last-Event-ID`. A stream that ends before giving a frame or a comment, or goes silent for 45 s with nothing given, is a failure; after two in a row the page keeps `event.list`'s long-poll (`wait=25`) for its life. A stream that gave frames and then went quiet is opened again, not counted. Going offline ends the open stream without counting it. A 401, in a read or as a stream's last frame, stops the feed. The ticket page keeps `event.read` (B2-G31).

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Vitest `stream.test.ts`, 2 cases | Keep | The module did not exist at 579b708f (the import fails) |
| Vitest `listFeed.test.ts`, 7 cases (5 new) | Keep | `guard-check` with each guard off: `ui_list_feed_resume` (2 cases: the cursors repeat from the start), `ui_stream_fallback` (a third stream opens), `ui_stream_stall` (the mark never says reconnecting) |
| Playwright 109, 2 cases: the first on desktop and WebKit, the second on desktop | Keep | Against 579b708f's `web/src`, built: the first fails at line 41 (no stream: 0, expected 1) on both, the second at line 74 (no `event.list` long-poll: the board read `event.read`) |
| Playwright 107's step for the kept query (4ce15f2c) | Keep | With b13739f7's `ServerAdmin.tsx`, built: fails at line 90 (`/admin`, expected `/admin?q=lead`) |
| Playwright 107's step through the bell's row (4ce15f2c, 579b708f) | Keep | Not rerun red here: the run that wrote it was cut off before its record |

### Checks

| Check | Result |
|---|---|
| Typecheck, `tsconfig.json` and `tsconfig.node.json` | Clean |
| Vitest, 2 workers | 95 files, 844 tests passed |
| `guard-check` | 157 cases as expected |
| Web build with its bundle check | Passed (8 files, no inline script or style); `web/dist` built from HEAD's `web/src` after each red run |
| Playwright 109, 07, 54, 32 and 37, desktop, phone and WebKit | 19 passed; 109 again with its WebKit case, 3 passed |
| Playwright 107, desktop and phone | 4 passed |
| Playwright 104 (the bell, which now hears every workspace's events from the board's feed) and p27 (the calm board), desktop | 9 passed |
| "security screens" on the three screens projects | 6 passed |
| `go build ./...`, `go vet ./...` | Clean (no Go source changed; the Postgres suites were not due) |
| `go test ./tools/namescan/` | ok |

**Captures.** None new: part 10 changes what the live mark follows, not how it looks; the "security screens" rerun checks 4ce15f2c's minute wait.

### R90 triage

- **81c81ed7 did not build:** tooling (the run). It moved `needsFeed.ts` to `listFeed.ts` while `Needs.tsx` and the test still imported the old name in uncommitted edits, and a usage limit stopped the run before the next commit. ac161ba5 builds again; a bisect should skip 81c81ed7.
- **`ui_stream_fallback`'s red run was a 5 s timeout:** tooling (the test). With the guard off the scripted streams ran out into one that never ends; the case now gives streams a 20 ms stall, so its red run is an assertion (a third stream opens).
- **Load:** every run waited for a one-minute load under 16 (5.8 to 12.3); nothing failed for load.

### Plan gaps

- **B2-G31, the stream has no ticket or workspace filter.** `event.stream` and `event.list` filter by type, addressee, decision and actor only. A ticket's History keeps its `event.read` long-poll; the board's stream carries every workspace of the viewer's, and the board keeps its own workspace's events. A `workspace` (or `ticket`) filter on the stream would let both use it with less traffic; it is 2c's interface, fixed as built.
- **B2-G1, B2-G22, B2-G23, B2-G24, B2-G26 to B2-G30 stand.**

### Left

Part 11, Needs me's *Review* section and the claim *Check* rows, waits for B2-G1's ruling (a `needs.get` section and `CheckRow` sources). Every other part of B2 UI is built and recorded.

## B3 R226 server

R226's items 1 to 8 on the server (B2-G1, G5, G9, G12, G18, G26, G28), before B2's part 11 and the full check.

### Premise note

| Premise | Confirmed at | Holds |
|---|---|---|
| B2 UI is built but part 11, which waits on these items | This file, *B2 UI continuation 10*, *Left*; the gaps B2-G1, G5, G9, G12, G18, G26 and G28 under *B2 UI* and its continuations 1, 2, 3, 5, 8 and 9 | Yes |
| needs.get has no Review section and Check no claim rows | `internal/api/needs.go:14` to `:20` (the sections), `CheckRow.Source`'s enum; `internal/needs/get.go:42` (`actionSections`), `:318` (`checkRows`) | Yes |
| A person's takeover is never forced | `internal/claim/end.go`: the health judgment sits inside `if agent && ...`, so `t.forced` is set for agents only | Yes |
| `ClaimBrief` has no lease; the claim row has `ttl_s` | `internal/api/resume.go:101`; `internal/ticket/snapshotclaims.go:58` reads no `ttl_s`; migration 11000 | Yes |
| A notification has no seq, actor or `as_of` | `internal/api/claim.go:259` (`Notification`), `:269`; `internal/needs/notify.go` keeps the seq internal (`notifyRow.seq`) | Yes |
| board.get has no workspace claim count | `internal/api/ticket.go:278`; `internal/ticket/board.go:120` reads every live claim (`liveClaims`) for the strip | Yes |
| security_event.list sends no operation or object, which the bucket holds | `internal/secevent/list.go:43` (`listColumns`); migration 08105 | Yes |
| No migration is needed | `claim.forced`, `claim.idle_stop`, `claim.ttl_s`, `security_event.operation` and `.object` exist | Yes |
| R225 is on slice-3 | No: `8ae486af` (R225) is a rulings commit on `phase-2-build` only, and slice-3's merge base is R200. "Reads with the owed rows (R225's order)" is taken as: Review is read in the same read as the owed rows; R225's `unread` is not built here | Noted |

**Plan, one commit an item, smallest first so a cut leaves whole items:** item 3 (a person's forced takeover); item 7 (`claims_held`); item 8 (`operation`, `object`); item 4 (`lease_s`); items 5 and 6 (a notification's `seq`, `as_of` and `actor`); item 2 (the four claim Check sources, in `internal/claim/needs.go`, read by `checkRows` over the person's and their agents' workspaces); item 1 (Review, in `internal/ticket`, read beside the owed rows and kept out of `owedSources`, so owed.list and board.get's "for you" stay as built). Each declaration is followed by `scripts/gen-api.sh`, `scripts/check-api-drift.sh`, the web's typecheck and `go test ./tools/namescan/`.

**Verification standard:** each behaviour has a guard and a test red with the guard off (`BATON_GUARD_OFF`, `-tags guardtest`); a field added to an answer has a test asserting the encoded key, run red before the field; both engines through `scripts/with-postgres.sh` for each package touched; the row budgets (R200) held by the packages' size tests.

### Continuation 1: premise note

| Premise | Confirmed at | Holds |
|---|---|---|
| Items 3 to 8 are committed and recorded; items 1 and 2 and the API reference's rows are left | `git log`: e513a9ba, 552adfdd, f9729a92, ee189341, then this record (6308829c) and its fix (b1ed385e); *Left* below | Yes |
| Check has no claim sources; `checkRows` reads ticket.Check over `wide` | `internal/api/needs.go:152` (the Source enum); `internal/needs/get.go:318`, `:353` | Yes |
| A person's takeover of a holder that still renews is forced (item 3) | `internal/claim/end.go:331` to `:333`; a takeover can also turn forced later, `internal/claim/renew.go:208` | Yes |
| A session's end revokes its claims with an event; the 8-hour stop writes no event | `internal/claim/reap.go:154` to `:186` (`claim.revoked`, its payload's `handoff`); `internal/claim/renew.go:146` to `:151` (`idle_stop`, `idle_stopped_at`) | Yes |
| The board's stale flag reads the workspace's `stale_active_s`, 24 hours by default; R226 and needs-3.html say 3 days | `internal/ticket/claimflags.go:52` to `:101`; `internal/workflow/claims.go:33` | Yes: the row uses a fixed 72 hours (plan gap below) |
| Review's gate and when work began are read in ticket | `internal/ticket/review.go:82` (`reviewGated`), `:96` (`workBegan`) | Yes |

**Plan:** item 2, then item 1, then the API reference's rows, each its own commit.
- **Item 2:** `claim.Check` (`internal/claim/needs.go`) reads, over `wide`, the claims of agents whose connection (the claim's own) answers to the person:
  - `claim_forced`: a `claim.taken_over` event whose claim is forced and replaced an agent's claim, taken by anyone but the person; id `e<ws>.<seq>`, at the event.
  - `claim_stranded`: a `claim.revoked` event (a session ended holding the ticket) with no hand-off under the claim, while the ticket is still in an active state and no claim has been taken on it since; id `e<ws>.<seq>`. An expired claim, whose session lives, is not one (R226: "a session ended").
  - `claim_stopped`: a claim stopped `no_change`, at `idle_stopped_at`; id `k<claim id>`.
  - `stale`: an active ticket assigned to the agent, with no live claim and no open wait, unchanged (the board's change) for 72 hours; id `t<ws>.<number>.<changed>`.
  - `CheckRow` gains `by` (the taker), `reason` (the takeover's), `state` (the ticket's) and `progress_at` (the agent's last progress before the takeover); `code` carries a stranded claim's end reason or `no_change`. fitCheck cuts `reason` as it cuts an answer.
  - Guard `check_claims` in needs.
- **Item 1:** section `review` as planned above; "held" is held since work began (`workBegan`), as review_by_other judges it; the row's due time is the workspace's `stale_review_s` (72 hours by default).

**Verification standard:** as above.

### Continuation 2: premise note

| Premise | Confirmed at | Holds |
|---|---|---|
| Items 2 to 8 are committed and recorded; item 1, the API reference's rows and this record's last rows are left | `git log`: 660ab2ca (item 2), 731bc86a (its record); *Left* below | Yes |
| needs.get has no Review section; its sections, counts and cut order are fixed lists | `internal/api/needs.go:13` to `:21`, `:95`, `:227`, `:268`; `internal/needs/get.go:45` (`actionSections`), `:255` (`fitNeeds`'s order) | Yes |
| A review state is one an edge out of which requires review_by_other; work began at the last move into an active state | `internal/ticket/review.go:82` (`reviewGated`), `:96` (`workBegan`) | Yes |
| A ticket has no role of its own: role labels live on the membership | migration 00002 (`membership.role_labels`); `internal/api/ticket.go` has no role field on a ticket | Yes: "a role the viewer acts in" is read from the review edges' `allowed_roles`, as an approval's party is read from the approving edges' (`internal/workflow/approval.go:39`) |
| The board's stale moment in review is the last substantive change plus `stale_review_s` | `internal/ticket/claimflags.go:86` to `:101` | Yes: the row's due time is that moment, so the row and the board's stale badge agree |
| `wait` imports `ticket`, so the review source in `ticket` reads its blocked tickets from the `wait` table directly, as `readClaimFlags` does | `go list` of `internal/wait`; `internal/ticket/claimflags.go:69` | Yes |

**Plan:** `ticket.Review` (`internal/ticket/reviewneeds.go`) lists, over the viewer's workspaces, the tickets in a review state that wait on the viewer: assigned to it, or the review edges name a role it acts in (`heldRoles`: a person's membership roles, an agent's session role). It leaves out a ticket the viewer wrote or held since work began: held a claim then (as review_by_other judges it), or made a substantive change then (the move into the state, a summary edit, an evidence or hand-off entry, as `SubstantiveChanges` lists them). R226 says "held since it entered the state"; since work began is wider and is what review_by_other refuses, so a viewer it would refuse is not asked. A row is an approval row's shape: `kind` review, the ticket, its title as `what`, its `state`, `by` who moved it in, `since` its entry, `due_at` the board's stale moment, `owed_by` `role:<label>` when it comes by a role, the cost "blocks X" from the open ticket waits on it, and `ticket.get`. needs.get reads it beside the owed rows, for a person or an agent, never in `owedSources` (owed.list and board.get's "for you" stay as built); Review sits after Unblock, counts in `total`, and is cut after Check and before Unblock. Guard `needs_review`. The web gets the section's three words its typecheck needs (`SECTION_NAMES`, `SECTION_EMPTY`, `VERBS`), from needs-3.html, and nothing else.

**Verification standard:** as above; TestNeedsReview red with `BATON_GUARD_OFF=needs_review` on both engines; the size test's review row and a Review section at the limits.

### R230: premise note

R230 rules on the gaps recorded below: B3-G42 (Review's fallback), B3-G40 (one stale rule) and B3-G41 (a lapsed claim strands its ticket); B3-G43 and B3-G44 are accepted or B2's.

| Premise | Confirmed at | Holds |
|---|---|---|
| R226's server items are built and recorded here | `git log`: 02a238fd (item 1), 660ab2ca (item 2), c3c01acb (the API reference), b2fcf81d and 93527690 (*Continuation 2*); *Left* below | Yes |
| Review asks only the assignee and a role the review edges name | `internal/ticket/reviewneeds.go:135` (a ticket not assigned to the caller needs a role it holds); `:162` (`wroteOrHeld`, one actor at a time) | Yes |
| The basic workflow's review edge names no role | `internal/workflow/basic.go:60` (in-review to awaiting-approval: `review_by_other`, no `allowed_roles`) | Yes |
| An approval any person owes counts each member above viewer, not disabled | `internal/wait/owing.go:59` (`acts`), `:108` (`anyHuman`) | Yes |
| The stale Check row waits a fixed 3 days; the board's stale flag reads `stale_active_s` | `internal/claim/needs.go:205` (`api.CheckStaleAfter`), `:212` (the words); `internal/api/needs.go:156`; `internal/ticket/claimflags.go:97` | Yes |
| `claim_stranded` reads only `claim.revoked`; a lapsed claim is reaped as `claim.expired`, end reason `lease`, every 15 seconds | `internal/claim/needs.go:117`; `internal/claim/reap.go:135` (`deathOf`), `:158`, `:34` (`ReapEvery`) | Yes |
| An 8-hour stop leaves its claim to lapse | `internal/claim/renew.go:146` to `:151` (the stop is marked; the renewal is refused; the claim stays active until its lease runs out) | Yes: a stopped claim's lapse makes no second row (plan below) |

**Plan, one commit an item, each with its guard, its test and its API reference row:**
- **B3-G42:** a ticket in review whose review edges name no role, with no assignee but who wrote or held it since work began (none at all included), waits on each person who acts in the workspace (a member above viewer, not disabled) but its writer; an agent never sees it by this fallback. `wroteOrHeld` becomes `writers`, the set of who wrote or held it, so one read judges the caller and the assignees. The row's `owed_by` stays empty, as an Approve row's does. Guard `review_people`; TestNeedsReviewPeople on the basic workflow.
- **B3-G40:** the stale row comes at the last change plus the workspace's `stale_active_s`, the board's stale moment, and says that span in words; `api.CheckStaleAfter` goes. Guard `check_stale_timing`.
- **B3-G41:** `claim_stranded` also reads `claim.expired`, with the same exclusions (a claim taken since, a hand-off since the claim began, a ticket out of its active states), its line saying the claim lapsed and its `code` `lease`. A claim stopped at 8 hours that then lapses is left out: its `claim_stopped` row already says its claim ended. Guard `check_lapsed`.

**Verification standard:** each test red with its guard off (`BATON_GUARD_OFF`, `-tags guardtest`) on both engines, and green; needs, ticket, claim and api on both engines through `scripts/with-postgres.sh`; `scripts/gen-api.sh`, `scripts/check-api-drift.sh`, the web's typecheck and `go test ./tools/namescan/` after each declaration change.

### Commits

| Commit | What |
|---|---|
| 14ee5545 | The premise note |
| e513a9ba | Item 3 (B2-G5): a person's takeover of a holder that still renews is recorded as forced, on the claim and in `claim.taken_over`; guard `takeover_person_forced` |
| 552adfdd | Items 7 and 8 (B2-G26, B2-G28): board.get's `claims_held` (omitted at none, so the web's fixtures stand); security_event.list's `operation` and `object`. One commit: the generated `api/openapi.json` and `schema.d.ts` hold both |
| f9729a92 | Item 4 (B2-G9): `ClaimBrief.lease_s`, the live claim's own `ttl_s`; the claim block's worst case holds 7,200 |
| ee189341 | Items 5 and 6 (B2-G12, B2-G18): a notification's `seq` and `actor`, and the list's `as_of`; TestNotifications now expects item 3's forced wording |
| This record | The commits, tests, checks and triage so far |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| TestPersonTakeoverForced (claim) | keep | `BATON_GUARD_OFF=takeover_person_forced`, both engines: "a person's takeover of a holder that still renews is not recorded as forced" |
| TestHoldersOnBoardAndList's `claims_held` (claim) | keep, merged into the board test | Before the field: "board.get's claims_held <nil>, want 1" |
| TestSecurityEventOperation (secevent) | keep | Before the columns: the row had no operation or object |
| TestSnapshotLeaseS (claim) | keep | Before the field: "the live claim's lease_s <nil>, want 300" |
| TestNotificationSeqAndActor (needs) | keep | Before the fields: the takeover's row had no seq or actor |

### Checks

- `go build ./...`, `go vet` of claim, ticket and needs, gofmt: clean.
- After each declaration: `scripts/gen-api.sh`, `scripts/check-api-drift.sh` (no drift), the web's typecheck (clean), `go test ./tools/namescan/` (ok).
- go test on both engines through `scripts/with-postgres.sh`: claim, ticket, secevent, needs, api; and, for item 3's wider reach, notice, digest, core, workflow and cli: all ok.
- Vitest with two workers: 95 files, 844 tests passed. The web build with its bundle check: ok.
- Not run: Playwright. No spec was touched. Item 3 changes two things the web shows when a person takes over a holder that still renews: the bell's row reads "taken over by force", and the claim block's live claim carries the `forced` flag, so the claim line shows its forced badge. Specs 104 (the bell), 105 (the claim line) and 108 (claims on a phone) take over such claims; they are owed a run before B2's part 11 builds on them.
- `claims_held` is omitted at none, so the web's "held now" reads an absent count as 0; omitting it kept B2's fixtures compiling without touching B2's files.

### R90 triage

- **Product defect, fixed in ee189341:** TestNotifications expected a person's takeover of a renewing person's claim to read "taken over by"; item 3 makes it forced, as R226 rules, so the expectation changed.
- **Tooling:** a first Vitest run used `--minWorkers`, which this Vitest does not know; rerun with `--maxWorkers=2` alone.

### Continuation 1

| Commit | What |
|---|---|
| 6308829c, b1ed385e | The record above and its fix (named here, since neither can name itself) |
| 76616812 | Continuation 1's premise note |
| 660ab2ca | Item 2 (B2-G1): Check's four claim sources, `claim_forced`, `claim_stranded`, `claim_stopped` and `stale`, in `claim.Check` (`internal/claim/needs.go`), with `ticket.Unheld` reading the board's change time; `CheckRow` gains `by`, `reason`, `progress_at` and `state`; guard `check_claims`; gen-api. The web's `needs.test.ts` gains the four sources' rows, which its every-source record requires, each opening its ticket |
| This record | Continuation 1's rows |

| Test | Grade | Red run |
|---|---|---|
| TestCheckClaimRows (needs) | keep | `BATON_GUARD_OFF=check_claims`, both engines: "lead's claim_forced rows: [], want one" |
| TestNeedsGoldenSizes's four claim rows (needs) | keep, merged into the size test | None needed: it held at once. At the write limits a forced takeover's row keeps 33 bytes of what happened in Latin, its reason cut to 12 and `progress_at` left out |

**Checks:** `go build ./...`, `go vet` of api, claim, needs and ticket, gofmt: clean. `scripts/gen-api.sh`, `scripts/check-api-drift.sh` (no drift), the web's typecheck (clean after the four rows), `go test ./tools/namescan/` (ok). go test on both engines through `scripts/with-postgres.sh`: needs, claim, ticket and api ok. Vitest `src/lib/needs.test.ts` with two workers: 46 passed.

**R90 triage:**
- **Plan gap, by design:** the web's typecheck failed after the enum grew: `needs.test.ts` keeps a record of every Check source. The four rows were added there and nothing else in B2's files; the rows' words (`refusedWords`) are B2's part 11.

**Plan gaps:**
- **B3-G40:** a stale row comes after a fixed 72 hours, as R226 and needs-3.html say. The board's stale badge uses the workspace's `stale_active_s`, 24 hours by default. The two can disagree for one ticket. The coordinator rules whether the row should follow the timing.
- **B3-G41:** `claim_stranded` counts only a session that ended (`claim.revoked`). A claim whose lease ran out while its session lives (`claim.expired`) is stranded on the board but makes no row, because R226 says "a session ended". A stranded row shows only while nobody has claimed the ticket or handed it off since, and while the ticket is in an active state. A person's own takeover from their agent makes no row for that person.
- **Not carried:** the Review row's "impl-1 asks" quote and "rev-1 also holds this role" (needs-3.html) are not in the plan for item 1.

### Continuation 2

| Commit | What |
|---|---|
| 731bc86a | Continuation 1's rows above (named here, since it cannot name itself) |
| c25de10b | Continuation 2's premise note |
| 02a238fd | Item 1 (B2-G1): needs.get's `review` section, read by `ticket.Review` (`internal/ticket/reviewneeds.go`) beside the owed rows, for a person or an agent; `NeedsCounts.review`, in `total`; after Unblock, cut after Check; guard `needs_review`; gen-api. The web's typecheck needed review's entries in `SECTION_NAMES`, `SECTION_EMPTY` and `VERBS` (`needs.ts`, the words needs-3.html draws), in the Needs page's `MARKS` (the eye needs-3.html draws) and in `NeedsQuery`'s section (`queries.ts`), and `review: 0` in `needs.test.ts`'s counts |
| c3c01acb | The API reference's rows for items 1 to 8 (Needs me's Review and Check's claim rows, the one count, the forced takeover, the claim block's `lease_s`, `claims_held`, a notification's `seq`, `actor` and `as_of`, `security_event.list`'s `operation` and `object`), and the README's one count |
| This record | Continuation 2's rows |

| Test | Grade | Red run |
|---|---|---|
| TestNeedsReview (needs) | keep | `BATON_GUARD_OFF=needs_review`, both engines: "pat's Review: [], want PA-1 then PA-3". It covers the assignee path, the writer and holder left out, and the role path for an agent's session role; a person's membership roles go through the same `heldRoles` and are not tested here. Its two rows sort the same by due, since and number, so overdue first is from `sortRows`' key, not shown apart. It writes the role into the workspace's config directly, as `internal/wait/helpers_test.go` does, without `config.validate`. Each ticket in a review state that waits on the caller costs four more reads (`workBegan`, the claim count, `SubstantiveChanges`, the blocked tickets); not timed |
| TestNeedsGoldenSizes's review row and Review count (needs) | keep, merged into the size test | None needed: it held at once. A review row at the write limits is 357 to 360 bytes; in Latin it keeps its state whole and 75 bytes of its title, and in the other scripts it leaves out its state, as an approval row does, keeping 23 to 126 bytes of its title. needs.get at the limits with a Review section is 19,023 to 19,098 bytes before the fit and 16,140 to 16,200 after, 42 rows kept |

**Checks:** `go build ./...`, `go vet` of api, needs and ticket, gofmt: clean. `scripts/gen-api.sh`, `scripts/check-api-drift.sh` (no drift), the web's typecheck (clean after the entries above), `go test ./tools/namescan/` (ok). go test on both engines through `scripts/with-postgres.sh`: needs, ticket, api, claim and namescan ok. Vitest `src/lib/needs.test.ts` with two workers: 46 passed. The web build with its bundle check: ok. Playwright not run: no spec was touched. The count's tooltip now says "n to review" when Review has rows; a spec that pins the tooltip with a ticket in review would see it.

**R90 triage:**
- **Test defect, fixed before the commit:** TestNeedsReview's first run failed on both engines with `422 summary_edit_required`: an agent's move out of in-progress needs a summary edit, which the test's move lacked. The move now sends one.
- **Plan gap, by design:** the web's typecheck failed after the enums grew, at `needs.ts`'s three records, the Needs page's `MARKS` and `NeedsQuery`; the entries above were added and nothing else in B2's files.

**Plan gaps:**
- **B3-G42:** a ticket waits on nobody in Review when the review edges out of its state name no role and nobody but its writer is assigned to it, as in the basic workflow, whose in-review edge names no role. An approval falls back to any person; R226 names only the assignee and the role. The coordinator rules whether Review falls back too.
- **B3-G43:** "wrote" is defined as a substantive change since work began: the move into the review state, a summary edit, or an evidence or hand-off entry (`SubstantiveChanges`). Creating the ticket is not writing its work, so the person who opened it may review it. "Held since it entered the state" (R226) is read as since work began, as review_by_other judges it: a reviewer that rule refuses is not asked.
- **B3-G44:** the server's count includes Review, and the web's count and tooltip with it, but the Needs page draws no Review section until B2's part 11: `ACTION_SECTIONS` is B2's and was left as it is. Until then a person can see "1 to review" in the tooltip with no section to open.
- **Not carried, as before:** needs-3.html's "impl-1 asks" quote and "rev-1 also holds this role".

### R230

| Commit | What |
|---|---|
| b2fcf81d, 93527690 | Continuation 2's rows above and their fix (named here, since neither can name itself) |
| 0e3a68d1 | R230's premise note |
| ec29c21e | B3-G42: Review falls back to the workspace's people. A ticket in review whose review edges name no role, with no assignee but who wrote or held it since work began (or none), waits on each person who acts in the workspace (a member above viewer, not disabled), never on its writer and never on an agent; `owed_by` stays empty, as an Approve row's does. `wroteOrHeld` becomes `writers`, one set judged for the caller and the assignees (`internal/ticket/reviewneeds.go`). Guard `review_people`; the API reference's Review row |
| 4071c477 | B3-G40: one stale rule. The stale row comes at the last substantive change plus the workspace's `stale_active_s`, the board's stale moment, and its line says that span ("has not changed in 24 hours"; whole days from two days, else hours); `api.CheckStaleAfter` goes. Review's due time keeps `stale_review_s`. Guard `check_stale_timing`; the API reference's stale row |
| d7157e26 | B3-G41: `claim_stranded` also reads `claim.expired`, with the revoked row's exclusions (claimed since, handed off since the claim began, a ticket out of its active states); its line says the claim lapsed, its `code` is `lease`. A claim stopped at 8 hours that then lapses makes none. Guard `check_lapsed`; `CheckRow.code`'s doc; gen-api; the API reference's stranded row |
| 67476690 | The record of the commits above |
| 6428b866 | B3-G41's fix: only a claim stopped at 8 hours (`no_change`), which has its `claim_stopped` row, is left out of the lapsed rows; one stopped at the idle limit (`no_progress`) that then lapses strands its ticket. d7157e26 left out every stopped claim, so one stopped at the idle limit made no Check row at all |
| This row's commit | The fix's rows |

| Test | Grade | Red run |
|---|---|---|
| TestNeedsReviewPeople (needs) | keep | `BATON_GUARD_OFF=review_people`, both engines: "pat's Review: [], want PA-1 then PA-3". On the basic workflow: impl-1's ticket, assigned to impl-1 alone, waits on pat and lead; the unassigned ticket lead moved in waits on pat, not lead; lead's ticket also assigned to coord-1 waits on coord-1 alone; impl-1, rev-1 (agents) and vic (a viewer) see none; once the review edge names a role, pat and lead see none and rev-1 all three. The viewer case is asserted, not shown to discriminate: no run removed the access check |
| TestCheckClaimRows' stale timing (needs) | keep, merged into the claim rows' test | `BATON_GUARD_OFF=check_stale_timing`, both engines: "lead's stale rows: [], want one" at 25 hours. None at 23 hours, one at 25 hours ("in 24 hours"), none at 25 hours once the workspace's `stale_active_s` is 2 days, one at 49 hours ("in 2 days") |
| TestCheckClaimRows' lapsed claims (needs) | keep, merged into the claim rows' test | `BATON_GUARD_OFF=check_lapsed`, both engines: "lead's claim_stranded rows: [impl-2's], want PA-3's and PA-5's". The reaper ends four of impl-1's claims on tickets in progress: the lapsed one's and the one stopped at the idle limit are stranded (`code` `lease`); the one stopped at 8 hours and the one coord-1 claims again make no row. The idle-limit case is red against d7157e26's code, both engines: three rows wanted, two shown |
| TestNeedsReview (needs) | keep | Unchanged but for its config edit, now `reviewRoles` over `editConfig`, shared with TestCheckClaimRows |

**Checks:** `go build ./...`, `go vet` of api, claim, needs and ticket, gofmt: clean. `scripts/gen-api.sh`, `scripts/check-api-drift.sh` (no drift), the web's typecheck (clean). go test on both engines through `scripts/with-postgres.sh`: needs, ticket, claim, api, namescan and checknames ok; after the fix, needs and claim ok again. Vitest with two workers: 95 files, 848 tests passed. The web build with its bundle check: ok. Playwright not run: no spec was touched.

**R90 triage:** nothing failed; no run was repeated.

**Plan gaps:**
- **Review's fallback has no mark of its own:** a fallback row's `owed_by` is empty, as an Approve row's is, so the web cannot tell "any person" from "assigned to you". B2's part 11 words the row; if it needs the difference, the coordinator rules a value (`any_human` would match wait's party).
- **A judgment for the coordinator to confirm:** R230's "a claim whose lease ran out without renewal" includes a claim stopped at 8 hours, whose renewals are refused until it lapses. Its lapse makes no `claim_stranded` row, since its `claim_stopped` row already says the claim ended, so one claim makes one row.
- **B2's fixture words:** `web/src/lib/needs.test.ts` keeps "has not changed in 3 days" as a stale row's sample text; the server now says the workspace's span. Sample data in B2's file, left as it is.
- **A lapsed row's time is the reaper's:** a stranded row's `at` is its `claim.expired` event, recorded by the reaper within 15 seconds of the lease's end, as a revoked row's is its event's.
- **Not carried, as before:** needs-3.html's "impl-1 asks" quote and "rev-1 also holds this role".

### Left

Every server item of R226 and R230 is built. B2's part 11 builds the web for R226's items 1, 2 and 5 to 8 (the Review section, the claim rows' words, the bell's rows and *Mark all read*, *Limits and timings*' held count, the security rows' words). Playwright 104, 105 and 108 are owed a run for item 3, which B2 runs before part 11 builds on them (R230).

## B2 R226 web

R226's part 11 (Needs me's *Review* section and the claim *Check* rows) and the web for its items 5 to 8 and 10, after R230; on `slice-3` from 52e5dcbb.

### Premise note

| Premise | Confirmed at | Holds |
|---|---|---|
| R226's server items are built and recorded under *B3 R226 server* | This file, *B3 R226 server*, *Left*; `git log` 02a238fd (Review), 660ab2ca (Check's claim sources), e513a9ba (a person's forced takeover), 552adfdd (`claims_held`, `operation`, `object`), f9729a92 (`lease_s`), ee189341 (`seq`, `actor`, `as_of`), ec29c21e, 4071c477, d7157e26, 6428b866 (R230) | Yes |
| needs.get has section `review` and Check the four claim sources | `internal/api/needs.go:20` (`SectionReview`), `:97`, `:102` (kind `review`), `:115` (`owed_by` `role:<label>`), `:149` to `:152` (the sources), `:177` to `:181` (`by`, `reason`, `progress_at`, `state`) | Yes |
| A notification carries `seq` and `actor`, the list `as_of` | `internal/api/claim.go:269`, `:271`, `:282`; `internal/needs/notify.go:114` fills `as_of` from every row with a workspace, a due request's too | Yes. No flag says a takeover was forced: the text says "taken over by force" (`notify.go:192`) |
| board.get carries `claims_held`; security_event.list `operation` and `object` | `internal/api/ticket.go:289`; `web/src/api/schema.d.ts:8036` to `:8044` | Yes |
| The web draws none of it | `web/src/lib/needs.ts:18` (`ACTION_SECTIONS` without review); `refusedWords` has no claim source (`:428`); `lib/notifications.ts` words rows from `text` and marks to the heads read from `workspace.get`; `pages/workflow/LimitsTab.tsx:209` says only "Empty: no limit."; `lib/security.ts:8` says the list sends no operation or object; `pages/workflow/dialogs.tsx:424`'s confirm says nothing of limits or timings | Yes |
| A limits, timings or takeover save is already confirmed | `web/src/lib/workflowDraft.ts:258` (`quietPath` spares only a state's label, description and the order), `:269` | Yes: item 10 adds the dialog's lines |
| Playwright 104, 105 and 108 are owed a run | *B3 R226 server*, *Checks* | Run first: 104 failed on desktop and phone, its row now "taken over by force by ops" (item 3); 105 and 108 passed (6) |

**Plan, one commit an item, in this order so a cut leaves whole items:** (1) the bell (items 5 and 6): a row's title from its kind, actor and ticket as bell-3.html words it ("ops took over PA-7 from you, forced"), the server's text when no actor; opening a row marks to its `seq`; *Mark all read* marks each workspace with a new row shown to the list's `as_of`; spec 104 to bell-3.html's words; (2) part 11: Review in Needs me's sections after Unblock, its rows (stale in, blocks, in the state, for a role or for you), and the four claim rows' words and tones in Check, as needs-3.html draws them; (3) item 7: *Limits and timings*' "n held now"; (4) item 8: a security row worded from its operation and object; (5) item 10: the confirm's lines; (6) Playwright in slice 3's range (tests added to its spec files, R184 ruling 23), captures beside their frames, this record.

**Verification standard:** each behaviour has a Vitest case or a UI guard (`ui-guardcases.txt`) red without it, the red run named; the typecheck, Vitest with two workers, `guard-check`, the web build with its bundle check, `go test ./tools/namescan/`, and the Playwright specs touched, desktop and phone; captures in Slate light and Graphite dark at 1280 and 390 and WebKit at 1280 beside their frames; every run waits for a one-minute load under 16 with no quiet window.

### Continuation 1: premise note

| Premise | Confirmed at | Holds |
|---|---|---|
| The first lane stopped at its cap with items 5, 6, 8 and part 11 committed and recorded | `git log`: b7b52ded, 1ac4fe89, e09be835, 456b16ba on `slice-3`, the tree clean; this section's *Left* | Yes |
| Playwright 104, 105 and 108 were run first, as R230 asks | *Checks* below: 6 passed, and 104's 2 failures fixed in b7b52ded (4 passed) | Yes: not run again |
| Item 7 is not built | `web/src/pages/workflow/LimitsTab.tsx:210` says only "Empty: no limit."; `LimitsTab` (`:60`) takes no count; `pages/WorkflowEditor.tsx:111` already reads `board.get` and invalidates it after a save (`:274`); `internal/api/ticket.go:289` sends `claims_held`, absent when none | Yes |
| Item 10 is not built | `pages/workflow/dialogs.tsx:403` takes only the effects; `:424` always says "agents meet the new moves at their next move"; a save of limits, timings or grants is confirmed already (`lib/workflowDraft.ts:258`, `needsConfirm`); grants holds `claim_takeover` and `finding_decline` (`internal/workflow/config.go:310`) | Yes |
| Slice 3's specs past ten | `web/e2e/114-team-claim.spec.ts` and `115-workflow-limits.spec.ts` are slice 3's (R184 ruling 23); 110 to 113 are other work's | Yes: Limits and timings' tests go in 115 |

**Plan, one commit an item:** (1) item 7: the workspace's hint "Empty: no limit. 9 held now." from board.get's `claims_held` (absent is none), through a guarded helper in `lib/limits.ts`; (2) item 10: the confirm's lines from the check's changes, one each for limits ("at each agent's next claim"), timings ("from each claim's next renewal") and who may take over ("at once", only when `claim_takeover` differs), and the moves line only with another change; (3) Playwright: 115 for items 7 and 10, 107 for item 8, and part 11 in a slice-3 spec, desktop and phone; (4) captures beside needs-3.html, bell-3.html, security.html and workflow-limits.html; (5) this record. **Verification standard:** as above.

### Commits

| Commit | What |
|---|---|
| 194a9c2d | The premise note |
| b7b52ded | Items 5 and 6 (B2-G12, B2-G18): a bell row names who did it, as bell-3.html words it ("ops took over PA-16 from you, forced", "ops broke your claim on PA-26", "design overrode your answer on PA-D9"), the server's text when a row has no actor; opening a row marks read to its `seq`; *Mark all read* marks each workspace with a new row shown to the list's `as_of` as those rows were read (held with them when the list opens or the pill is pressed), a due request's included, never the head, so the bell no longer reads `workspace.get`. Guards `ui_bell_actor`, `ui_bell_as_of`; spec 104 to bell-3.html's words |
| 1ac4fe89 | Part 11 (B2-G1): Review after Unblock with needs-3.html's line; a row says "Stale in 4 h" within a day of its stale moment or "Stale for 2 h" once past, what it blocks, "in review 1 d", and "for reviewer" or "for you, from impl-2". Check's four claim rows in needs-3.html's words, the why in the danger's tone for a takeover by force and the warning's otherwise, the reason or what follows, then where to act; a stranded or stale row names its state by its label; Check's line says "an agent you answer for". Guards `ui_needs_review_row`, `ui_check_claim_words`; the stale fixture says the workspace's span |
| e09be835 | Item 8 (B2-G28): a security row is worded from its operation and object ("Tried to move PB-7: only a person can do this, in the web UI."), through Needs me's `triedWords`; a row with no operation keeps its code's words. Guard `ui_security_tried` |
| 456b16ba | The first lane's record |
| 4d52e928 | Continuation 1's premise note |
| 643fc9a8 | Items 7 and 10 (B2-G26, B2-G27), one commit since both live in `lib/limits.ts`: the workspace's line "Empty: no limit. 9 held now." ("None held now." when none) from board.get's `claims_held`, which the editor already reads; the save's confirm says "The claim limits apply at each agent’s next claim. The timings apply from each claim’s next renewal. Who may take over changes at once.", one sentence a changed section (who may take over only when `claim_takeover` differs, not another grant), and "agents meet the new moves" only when anything else changes or no sentence is said. Guards `ui_limits_held`, `ui_confirm_applies`; Playwright 115 holds a claim and reads both |
| fe272fc0 | Playwright for part 11 and item 8 in slice 3's specs (R184 ruling 23), desktop and phone: 105 draws impl-1's ticket in review in lead's Review ("for you, from impl-1") and ops's takeover of impl-1's still-renewing claim as lead's Check row (its title, "forced: impl-1 was still renewing", the reason, "you can see both on PA-n"); 107 words an agent's refused human-only move ("Tried to move PA-n: only a person can do this, in the web UI.") |
| 32d6076e | The screens (`zz-screens.spec.ts`): Needs me's Review and the forced takeover's Check row; Limits and timings holding a claim and the save's confirm; Security with an agent's refused move |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| Playwright 104 (desktop, phone) | keep, changed | Its first run, before b7b52ded: the row read "Your claim on PA-7 was taken over by force by ops", which lacks "ops took over PA-7 from you, forced"; after it, 4 passed. Its pill step covers *Mark all read* leaving the row behind the pill new |
| `notifications.test.ts`: who did it first; read all to `as_of` | keep | `guard-check`: `ui_bell_actor` and `ui_bell_as_of` fail with their guards off |
| `needs.test.ts`: a Review row; a claim's Check row (two cases) | keep | `guard-check`: `ui_needs_review_row` and both `ui_check_claim_words` cases fail with their guards off |
| `security.test.ts`: a refusal from its operation and object | keep | `guard-check`: `ui_security_tried` fails with its guard off |
| `limits.test.ts`: the workspace's line held now | keep | `BATON_GUARD_OFF=ui_limits_held`: 1 failed ("Empty: no limit." for "Empty: no limit. 9 held now."); `guard-check` as expected |
| `limits.test.ts`: the save's confirm | keep | `BATON_GUARD_OFF=ui_confirm_applies`: 1 failed (no lines, moves said); `guard-check` as expected |
| Playwright 115 (desktop, phone), changed | keep | `web/src` from 52e5dcbb, built: both failed at "Empty: no limit. 1 held now." (received "Empty: no limit."); the confirm's lines are red through their guard |
| Playwright 105, *Needs me draws a ticket in review…* (desktop, phone) | keep | The same build: both failed, no Review section ("Coupon codes in the receipt" not found) |
| Playwright 107, *a refusal is worded…* (desktop, phone) | keep | The same build: both failed, no row "Tried to move PA-n" (0 for 1) |

### Checks

- Playwright 104, 105 and 108, desktop and phone, before any change: 6 passed, 2 failed (104, both projects; triage below). After b7b52ded: 104, desktop and phone, 4 passed.
- At e09be835: the typecheck clean; Vitest with two workers 95 files, 853 tests passed; `guard-check` 163 cases as expected; the web build with its bundle check ok; `go test ./tools/namescan/` ok. No Go file changed, so no go build, vet or go test.
- Every run waited for a one-minute load under 16 (6.1 to 13.0) with no quiet window; nothing failed for load.
- Continuation 1, at fe272fc0: the typecheck clean; Vitest with two workers 95 files, 855 tests passed; `guard-check` 165 cases as expected; the web build with its bundle check ok; `go test ./tools/namescan/` ok; Playwright 105, 107 and 115, desktop and phone, 12 passed. The red run (52e5dcbb's `web/src`): the 6 new or changed tests failed, then `web/src` was restored and built again. At 32d6076e: the typecheck clean; the screens, `-g 'claims screens|limits screens|security screens'` in `screens`, `screens-phone` and `screens-webkit`, 18 passed. No Go file changed. Every run waited for a load under 16 (6.5 to 9.0) with no quiet window; nothing failed for load.
- **Captures** (the lane's scratch, `shots/r226/`, `pairs/r226/`): Slate light and Graphite dark at 1280 and 390, WebKit at 1280, beside needs-3.html's first view, bell-3.html's open list, security.html's first view and workflow-limits.html's first view. The Chromium pairs were compared by eye; WebKit's captures are held by the screens' assertions (Review and the forced row shown, "1 held now", the confirm's lines, two security rows), not compared by eye. They match: Review after Unblock with its line and rows, the forced Check row in the danger's tone with its quote and place; the bell's row "ops took over PA-n from you, forced"; the security row "Tried to move PA-n: only a person can do this, in the web UI."; "Empty: no limit. 1 held now." under the workspace's field; the confirm's lines in its dialog and the phone's sheet. Differences, none from this work: the basic workflow's states have no labels, so a row says "in in-review 1 min" as Approve's says "in awaiting-approval"; Security's *Who* leaves out the host, as R226 item 8 says; a capture taken before the stream connects says "Connecting…".

### R90 triage

- **Product defect, plan gap by design, fixed in b7b52ded:** Playwright 104 failed on desktop and phone at its row's words. R226 item 3 made a person's takeover of a holder that still renews forced, so the server says "taken over by force by ops"; item 6 words the row from its actor, and the spec now reads bell-3.html's words.
- **Tooling (the lane):** the first rewrite of `notifications.ts` was a script, since it replaced three functions at once; it was read whole by the typecheck and Vitest before the commit.
- **Tooling (continuation 1):** the screens' first typecheck failed on a second `impl` in the claims screens (the lane's own name clash), renamed before any run; the pairing tools need the user's Python packages, so they run without `-I` (they read only the lane's own captures).

### Plan gaps

- **A forced takeover has no flag on its notification:** the bell reads "by force" in the server's text to say "forced" and to choose the danger's tone, as it did before. A `forced` field would end the reading of words.
- **The stale row's span is in its words only:** CheckRow carries no span, so the row's title is the server's `what` less ", and nobody holds it". A `span_s` field would let the web word it alone.
- **Review's fallback reads "for you":** a row that waits on every person (R230, B3-G42) has an empty `owed_by`, as one assigned to the viewer has, so both say "for you, from <who moved it in>" (B3's gap, unchanged).
- **Review's stale moment is said within a day:** needs-3.html shows "Stale in 4 h" on one row and none on a row a day in; the lane says it within 24 hours of the moment, or once past, as "Stale for 2 h".
- **Not carried, as before:** needs-3.html's "impl-1 asks" quote and "rev-1 also holds this role".
- **The confirm reads the check's changes as listed:** config.validate lists at most its first changes and counts the rest in `changes_more`; a limits, timings or grants change past the cut would have no sentence. A save that long is a large workflow change, whose "agents meet the new moves" line still shows.
- **No design draws the confirm's lines:** workflow-limits.html shows the tab and the bar, not the dialog; the lines are R226 item 10's words, one sentence a section, under the dialog's effects.

### Left

Nothing of R226's web is left: items 5 to 8 and 10 and part 11 are built, tested and captured. The first lane left: item 7 (*Limits and timings*' "n held now" from board.get's `claims_held`, workflow-limits.html:51), item 10 (the confirm dialog's lines: limits at each agent's next claim, timings from each claim's next renewal, who may take over at once; the dialog's "agents meet the new moves" line only with a state or move change), Playwright for part 11 and items 7, 8 and 10 in slice 3's spec files (R184 ruling 23), and the captures beside needs-3.html, bell-3.html, security.html and workflow-limits.html in Slate light and Graphite dark at 1280 and 390 and WebKit at 1280.

## Full check

### Premise note

2026-11-04, on `slice-3` from ddb7591f (*B2 R226 web*'s record). The merge of `phase-2-build` (273dd8dd) came first, as the brief orders, and this note after it; nothing else was written before the note.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The builders' parts are committed and recorded | *B1 Claims server* (line 726 on), *B3 Feed, notices, operations* (1833), *B2 UI* to *continuation 10* (3105 to 3794), *B3 R226 server* (3888: "Every server item of R226 and R230 is built"), *B2 R226 web* (4090: "Nothing of R226's web is left") | Yes |
| The integration lane is committed and recorded | *Integration* to *Integration continuation 6* (2700 to 3104); `demo/slice-3.sh`; B2 continuation 10's premise reads it as built | Yes |
| `phase-2-build` moved | 343 commits past the merge base 256da1a9, to 273dd8dd (R233) | Yes: merged at 1970d046 |
| B1-G19 (R229): checkWIP counts a person's claim | `checkWIP` (`internal/claim/take.go:288`): its live count (`:290`) has no `human` filter and the workspace's check (`:303`) runs for every claim, a person's included | Yes |
| R233 item 1: Review's fallback row has an empty `owed_by` | `reviewSpace` (`internal/ticket/reviewneeds.go:144` to `:153`): the `people` branch leaves `owedBy` empty; the web's `reviewWords` (`web/src/lib/needs.ts:53`) words an empty one "for you, from <by>" | Yes |
| R233 item 2: a notification's force is in its text only | `internal/needs/notify.go:188` to `:191` writes "taken over by force" into `text`; `api.Notification` (`internal/api/claim.go:259`) has no `forced`; the bell (`web/src/lib/notifications.ts:92`) reads `head.includes('by force')` | Yes |
| R233 item 3: a stale Check row's span is in its words only | `internal/claim/needs.go:233` words `spanWords(after)` into `what`; `api.CheckRow` (`internal/api/needs.go:177`) has no span; the web (`web/src/lib/needs.ts:504`) cuts ", and nobody holds it" off `what` | Yes |

**Plan, one commit an item:** (1) B1-G19: checkWIP counts only agents' claims, through `c.human = ?` bound to false in its live count, and checks no limit for a person's claim (ruling 3); a guard and a test in which a person's claim leaves an agent's claim within `limits.workspace`. (2) to (4) R233's three fields, each with its server field, its regenerated API, its web reading, its Go test on both engines, its Vitest and the Playwright spec it touches. Then `scripts/check-all.sh` end to end with `BATON_REQUIRE_PG=1`, PostgreSQL 17 and the logging options the brief names (run1, then run2 if anything changed).

**Verification standard:** each behaviour's test is red without its change (its guard switched off, or the change reverted) and green with it, on both engines for Go; the Playwright spec each item touches passes on SQLite; check-all passes end to end, every step, after the last change. A failure judged to be load is rerun once alone and named here.

### Continuation 2: premise note

2026-11-04, the full check's third lane (the brief calls it continuation 1; STATUS.md records two lanes before it), on `slice-3` from 4ad333ed. The merge came first, as the brief orders, then this note.

| Premise | Where it holds | Confirmed |
|---|---|---|
| `phase-2-build` moved | 3404f1a7: hotfix batch 11 (R224, R225, R235) and arcs' R236 to R239 | Yes: merged at 8dba4a84 |
| B1-G19 (R229) is built | d2dd9a9d (`checkWIP`, guard `wip_agents_only`, `TestClaimWIPAgentsOnly`) and 0cf46a76 (`claims_held`) | Yes: nothing to apply again |
| R233's three items are built | ca32be72 (`review_any_human`), 9296692f (`notify_forced`), 404b2b45 (`check_stale_span`), each with its Go test on both engines, Vitest and Playwright spec | Yes |
| check-all has not passed end to end | Run 1 and run 2 failed and were fixed; the tail run's Playwright on SQLite failed 30 of 868, four causes (*R90 triage* below) | Yes |
| The 429s need a ruling | `serve` has no setting for A13's limits (`internal/config/config.go:66` to `:71`, set only by `Default()`; `BindServe` at `:187` binds none); the e2e server (`web/e2e/support/server.ts:78`) and the demos start through `baton serve` | Yes: no ruling up to R239 covers it |

**Plan:** the merge's own Playwright (123, which reads Needs me's unread sections through slice 3's `ListFeed`, and 42, which hotfix batch 11 changed); then the 30 failures' causes 2 to 4 at their causes, each spec rerun on SQLite: the Review counts from each spec's seed, the layout bounds against slice 3's design pages, 32-decide-queue alone with its trace and the server's output. Cause 1 waits on the coordinator's ruling, and check-all's run 3 waits on that.

**Verification standard:** as the first note's; a spec's number changes only when its seed shows where the Review row comes from, and a layout bound only with the design page that draws the addition.

### R242: premise note

2026-11-04, the full check's fourth lane, on `slice-3` from 22591755. R242 (the rulings' last section) rules the third lane's two stops: A13's limits become `baton serve` settings, and the unheld line shows only in the active states. `phase-2-build` is at 345ec624, three commits past the last merge, all rulings text (R240 to R242); no merge is owed for this work.

| Premise | Where it holds | Confirmed |
|---|---|---|
| The earlier lanes and their two stops are recorded here | *Commits* and *R90 triage* below: the seven 429s (16, 25 x3, 56) and the hold line against 25's FC4 and 36's S8 | Yes |
| `serve` has no setting for A13's limits | `RateRequests`, `RateWrites` (`internal/config/config.go:71`) are set only by `Default()` (`:171`, `:172`); `BindServe` (`:187`) binds neither; `Resolve` refuses `--max-poll-wait` out of range at `:264`; `internal/app/app.go:339` builds the limiter from them | Yes |
| The e2e server and the demos start through `baton serve` with no limit setting | `web/e2e/support/server.ts:78`; one `serve` line in each of the eight `demo/slice-*.sh`. The demos' two 429 steps (2b follow-up's enrolment flood, slice 3's failed sign-ins) are the unauthenticated throttles, which the limiter does not count (`internal/ratelimit/ratelimit.go:63`) | Yes |
| The unheld line shows in every state but done and closed | `web/src/pages/ticket/HoldLine.tsx:99` to `:114`: the unheld branch has no category test; Claim… is left out only for done and closed (`:106`) | Yes |
| Specs claim through the unheld line outside the active states | 105's first test claims a `ready` ticket (`web/e2e/105-claim-line.spec.ts:19`); the screens claim `free`, a backlog ticket (`web/e2e/zz-screens.spec.ts:1120`, `:1154`) | Yes |

**Plan, one commit an item, each with a test red without it:** (1) `--write-rate` and `--request-rate`: bound in `BindServe`, named in `serve`'s usage, refused outside 1 to 1,000,000 in `Resolve` as `--max-poll-wait` is, in the README and A13's table; a test after `TestReadTimeoutFlag`, red before the flags exist. (2) The e2e server and the eight demos at the maximum; a fixture option keeps the default for one `describe` in 107 (slice 3's security page, where A13's 429s are recorded), which proves the 429 at the 121st write of a fresh credential; red: the tail run's seven 429s, and the new case against a server at the maximum. (3) The unheld line only in an active state, through a guarded function in `web/src/lib/holdLine.ts` and its Vitest; 105 and the screens claim an active ticket; before and after captures of 25's awaiting-approval ticket and 36's backlog ticket from lead's view. Then `scripts/check-all.sh` end to end as run 3, fixing what fails at its cause, until it passes.

**Verification standard:** as the first note's. The limiter refills evenly (one write every 500 ms at 120 a minute), so writes spread over more than 500 ms earn more before the refusal: the 107 case sends its 121 writes at once, expects the 121st refused, and allows one more taken for each 500 ms its writes took.

### R242, continuation: premise note

2026-11-05, the full check's fifth lane, on `slice-3` from df85f8e5 with item 2 uncommitted in the tree. Confirmed before any code: item 1 is committed (df85f8e5) and red without it; item 2's edits (`startBaton`'s `defaultRates`, the eight demos' `serve` lines, 107's case) are whole, and the fourth lane's run of 16, 25, 56 and 107 (`3-work/check/logs/pw-r242-rates.log`) shows no 429 left, 25's two failures being the hold line's; `HoldLine.tsx:99` still draws the unheld line in every state. "Active state" is category `active` (`workflow.CategoryActive`; ticket-3.html: "In review is not an active state"); a person's move into it takes no claim (`requires_claim` binds agents, `internal/workflow/evaluate.go:365`), so 105 and the screens move their ticket to `in-progress` as lead. Plan and standard as above.

### R242, check-all: premise note

2026-11-05, the full check's sixth lane, on `slice-3` from adcddd43, nothing uncommitted. Confirmed before any run: R242's three items are committed (df85f8e5, 7ec0b3c8, 5d3d34a5) with their red runs in *Tests and their red runs*; check-all's run 3 (`scripts/check-all.sh`, PostgreSQL's log in the check's scratch `pglog/run3`) stopped at step 2, `go test -race` on both engines, its log naming seven failures in six packages (*Checks*). Plan: rerun those six packages alone, whole, as step 2 runs them; if they pass, check-all end to end again as run 4 (`pglog/run4`), and each failure after it fixed at its cause (R90) and run again until one run passes end to end. **Verification standard:** a step passes only in a whole check-all run; a failure judged to be load is rerun once alone and named here, with the load it ran under.

### R242, run 5: premise note

2026-11-05, the full check's seventh lane, on `slice-3` from 635b322d, nothing uncommitted. Confirmed before any change: R242's three items (df85f8e5, 7ec0b3c8, 5d3d34a5) and every fix after run 4 (c59beb0e, 7fbeb8e9, 25286869, b374f251, d9c70df6) are committed and in *Commits*; check-all's run 5, started from 635b322d at 14:00 GMT before this lane began (`pglog/run5`), was at Playwright on PostgreSQL, every step before it ok. Plan: wait on run 5 in the foreground; record its counts and PostgreSQL's log; if a step fails, fix it at its cause (R90) and run check-all again whole. Verification standard as the sixth lane's.

### Commits

| Commit | What |
|---|---|
| 1970d046 | Merge of `phase-2-build` (273dd8dd). Resolved at their causes: `scopeRefusal` and `scopeMissing` (`internal/core/stages.go`) are one path, so claim.take's `move_to` refusal names the way out (connection, host label, `ask`) as an operation's does (R223.4); a decision write's warnings are R203's `pictures_missing` and `captions_out_of_order`, then R223's `pictures_linked` and R228's `bare_attachment`, the doc naming all four; a close ends its claim and closes its items, a reopen reopens items and questions, a person's move out of an active state ends the claim; an entry view keeps `verdict` and drops a closed question's reason; 90 codes; both sides' guard rows; gen-api. `TestDecisionBareAttachmentIDs`' amend that follows the warning now wants option B's `pictures_missing` (only option A has a picture) |
| de70df1d | This section's premise note |
| d2dd9a9d | B1-G19 (R229): `checkWIP` counts only agents' claims (`c.human = ?` bound false) and checks a person's claim against no limit; takeovers share it. Guard `wip_agents_only`; `TestClaimWIPAgentsOnly`; the README's limits line |
| 0cf46a76 | B1-G19: `board.get`'s `claims_held` (Limits and timings' "n held now") counts agents' claims, as the limit does; gen-api |
| 4738e0c5 | Merge fix: `TestCheckSources` and `TestFyiWaitsSatisfied` (phase-2-build's R212 item 3) pin needs.get's counts with slice 3's `Review:0` |
| 247c21fa | `TestImportGraph` names needs' edge to claim (plan section 10; needs.get reads claim's Check rows since 660ab2ca); `TestFloorPinned` lists `me.signins` |
| ca32be72 | R233 item 1: Review's fallback row carries `owed_by: any_human`; the web words it "for anyone here, from <mover>". Guards `review_any_human`, `ui_review_anyone`; Playwright 105; the API reference |
| 9296692f | R233 item 2: a takeover's notification carries `forced`; the bell's "forced" and danger tone read it. Guards `notify_forced`, `ui_bell_forced`; the API reference |
| 404b2b45 | R233 item 3: the stale Check row carries `span_s`; the web's title says the span from it in the board badge's words. Guards `check_stale_span`, `ui_stale_span`; the API reference |
| 32b569bb | This section's record of the commits above |
| 0f9370bf | Merge of `phase-2-build` (baaf2bea): R234, rulings text only (arcs); no conflict, nothing of slice 3's touched |
| 01646f87 | Ticket tests: `humanCLI` in a world built through the real operations starts the person's CLI session through `token.create` and `session.start`, acting as implementer, as decision's helper does; otherwise its rows are inserted as before |
| cc02fa25 | Store guard rows: `backup_first`'s row names engine `none`, since `TestBackupBeforeMigrate` opens SQLite alone with no engine subtests |
| 4ad333ed | The record of the second lane's runs, triage and plan gaps |
| 8dba4a84 | Merge of `phase-2-build` (3404f1a7: hotfix batch 11, R235 to R239). Resolved at their causes: needs.get's owed part (R225's parts) reads slice 3's Review with the owed rows, so a busy server's unread owed part names Review too, and `TestNeedsUnderLoad`'s section case expects it; needs.get's `section` and `NeedsSection` carry `review` and `asked`; enrolment's scopes are connection.add's list, `claim` and `attach` both; `workspace_not_in_session` joins slice 3's codes (91); `event.stream`, which reads `event.list`'s cursors through the same `parseList` and `start`, declares `workspace_not_in_session` as `event.list` does, and the error table names its `after`; Needs me keeps slice 3's `ListFeed` and stream with hotfix 11's unread sections; both sides' guard rows; gen-api |
| 46522be2 | Playwright 42, 47, 48, 53, 54: Needs me's counts carry the demo's ticket in review (R226); `demoDone` (e2e support) reviews it and moves it to approval before approving, so "nothing waits" holds |
| 2f7a7198 | Playwright 32: the bar reads 7 and "… · 1 to review · 1 to check" |
| 48556d5d | Playwright 20: the phone board's rows as board-3.html draws them (View and Lanes under Filter cards and Filter); 112: option B's `pictures_missing` before `pictures_linked` |
| 5d442d39 | The R242 premise note |
| df85f8e5 | R242 item 1: `baton serve --write-rate N --request-rate N`, a credential's writes and requests a minute, 120 and 600 by default, 1 to 1,000,000, refused outside it as `--max-poll-wait` is; `serve`'s usage, the README and A13's table name them. `TestRateFlags` |
| 7ec0b3c8 | R242 item 2: the e2e server (`startBaton`) and the eight demo scripts pass both at 1,000,000; `test.use({ defaultRates: true })` keeps the defaults, and 107's "at A13's default limits" proves the 429 at a fresh credential's 121st write |
| 5d3d34a5 | R242 item 3: `showsUnheldLine` (guard `ui_unheld_active_only`): "Nobody holds it" only in category `active`; outside it an unheld ticket has no line, and Claim… with it. 105 and the claims screens claim a ticket lead moved to `in-progress` |
| adcddd43 | The record of R242's items: their red runs, checks and captures |
| 2d5edb16 | The record of check-all run 3, the six packages alone, and the sixth lane's premise note |
| c59beb0e | Needs' guard rows: the conflict's opening marker that the merge at 8dba4a84 left in `internal/needs/guardcases.txt` removed; the rows on both sides of it were already whole |
| d46b92f8 | The record of check-all run 4 and that fix |
| 7fbeb8e9 | Soak: the workflow model reads each state's `required_one_of` (R208); a move into Basic's done owes `merged_revision`, or `result_ref`, as a required field is owed: the soak fills the first set one time in ten short and predicts `required_fields_missing` when no set is whole. `TestModelRequiredOneOf` |
| 25286869 | Soak: I9 counts agents' live claims against the workspace's and the agent's limits; a person's claim, as a person's takeover makes, counts against none (slice 3's ruling 3, R229), as `checkWIP` counts since d2dd9a9d |
| b374f251 | Soak: a person's takeover that finds the claim it read dead is a plain claim whether or not its answer names that claim; `plainClaim` names it in `previous` when it ended the claim itself (expired or revoked), and none when another command ended it first |
| d9c70df6 | Soak: PW's agent claim with its move into staging may be refused `idle`, one of claim.take's codes in plan section 2, once the agent's run on the ticket stopped at an idle limit |
| 635b322d | The record of the steps after the guard check, the soak's four fixes with their red runs, and both soaks passing |
| The next commit | The record of check-all run 5, which passed end to end, with the seventh lane's premise note; run 3's count of packages ok corrected to 45 |

### Tests and their red runs

| Test | Grade | Red run |
|---|---|---|
| TestClaimWIPAgentsOnly (claim) | keep | `BATON_GUARD_OFF=wip_agents_only`, `-tags guardtest`, both engines: `claim_test.go:307`, impl-1's claim refused "The claim would make 2 held against the workspace's limit of 1"; its `claims_held` part red at 3 before 0cf46a76 (SQLite) |
| TestNeedsReviewPeople (needs), extended | keep | `review_any_human` off, both engines: `review_test.go:161` and `:164`, `OwedBy` empty |
| needs.test.ts "waits on anyone here …" | keep | `ui_review_anyone` off: "expected 'for you, from impl-1' to be 'for anyone here, from impl-1'" |
| TestNotificationForced (needs) | keep | `notify_forced` off, both engines: `notify_test.go:111`, forced absent on both takeovers |
| notifications.test.ts "read forced from the row's field …" | keep | `ui_bell_forced` off: the words-only row matched as forced |
| TestCheckClaimRows (needs), extended | keep | `check_stale_span` off, both engines: `claimcheck_test.go:134` and `:150`, `SpanS` 0 |
| needs.test.ts "a stale row says its span from span_s …" | keep | `ui_stale_span` off: "expected 'PA-8 has not changed in 24 hours' to be 'PA-8 has not changed in 4 h'" |
| Playwright 105 (item 1), 104 (item 2) | keep | Not run red; the item's Go and Vitest guards are its red runs |
| TestRateFlags (cli) | keep | `config.go` and `serve.go` from before df85f8e5: "--write-rate: <nil>; want a flag whose default is 120" |
| Playwright 107 "a credential's 121st write in a minute is refused with 429 rate_limited" | keep | `startBaton` passing the maximum to every server: "writes taken in 1048 ms", 200 taken for at most 122 (`3-work/check/logs/pw-107-red.log`); before 7ec0b3c8 the tail run's seven 429s (16, 25 x3, 56) |
| holdLine.test.ts "says nobody holds it only in an active state …" | keep | `ui_unheld_active_only` off: "backlog: expected true to be false"; before 5d3d34a5 Playwright 25 (866 for 800, 886 for 870) and 36 (408 for 400) |
| TestModelRequiredOneOf (tools/soak) | keep | `workflow.go` and `ops.go` from before 7fbeb8e9: "a move into done with neither field: missing [], want [merged_revision]" (the case on the model alone, `3-work/check/logs/soak-oneof-red.log`); and the soak on SQLite in the tail run, below |
| The soak's I9 (tools/soak, 25286869) | keep | No unit test: the check reads a whole world's claims. Red: the soak on PostgreSQL after 7fbeb8e9, "round 694: I9: PA holds 7 live claims, over its limit of 6", in a run with 12 takeovers by persons |
| The soak's takeover judgement (tools/soak, b374f251) | keep | No unit test: the case is a race against the fake clock. Red: the soak on SQLite after 25286869, round 779: "claim.takeover of PB-10's claim …: answered (previous \"…\"), but the claim is expired" |
| The soak's PW claim with a move (tools/soak, d9c70df6) | keep | No unit test: the refusal comes after hours of fake time. Red: the soak on PostgreSQL after b374f251, round 519: "claim.take by impl-2: idle, not the answer this case calls for ([])", "Your run on PW-12 stopped after 120 minutes with no progress" |

### Checks

- After the merge: `go build ./...`, `go vet` on the touched packages, the web's `tsc`; `go test` on both engines of core, problem, entry, decision, claim, api and ticket, all ok after the bare-attachments fix (decision 325 s, ticket 360 s).
- `go test ./...` on SQLite (whole, `3-work/check/logs/gotest-sqlite-1.log`): two failures, TestImportGraph and TestFloorPinned, fixed at 247c21fa; both pass after.
- Per item, both engines: claim (27 s), needs (43 s), ticket (283 s); `scripts/check-api-drift.sh`: none; Vitest needs.test.ts 51 and notifications.test.ts 6; `tsc` clean at each commit.
- Playwright on SQLite, `BATON_E2E_BUILD=1`: 105 (4 passed, desktop and phone), 104 (4 passed).
- The first lane reached its context cap after the last item; a second lane ran the rest, below.
- On the merged web, before check-all: Vitest 983 passed; `guard-check` 180 cases as expected, `ui_review_anyone`, `ui_bell_forced` and `ui_stale_span` among them.
- **check-all run 1** (`BATON_REQUIRE_PG=1`, PostgreSQL 17, the brief's logging options, logs in the check's scratch `pglog/run1`): gofmt and vet ok (9 s), the self-test ok (2 s), `go test -race` on both engines ok (1,393 s); **the API suite on the real operations failed** (658 s): `TestReviewByOther`, both engines, "a session without its session.started": 1 found. Fixed at 01646f87; that test, `TestHumanOnlyTransitionRefusesTokens`, `TestPriorityHumanOnlyAfterCreate` and `TestBlockedListsEachWait` pass with and without `BATON_APITEST_REAL=1`, both engines.
- **check-all run 2** (`pglog/run2`): gofmt and vet, the self-test, `-race` on both engines (1,228 s), the API suite on the real operations (505 s) and the fuzz targets (126 s) ok; **the guard check failed** (6,245 s): 1,634 cases in 42 packages, one MISMATCH, `backup_first` ("no result for TestBackupBeforeMigrate/sqlite"; the test fails at its top level with the guard off). Fixed at cc02fa25; `guard-check.sh ./internal/store` then 8 cases as expected. This lane's four Go guards (`wip_agents_only`, `review_any_human`, `notify_forced`, `check_stale_span`) were as expected on both engines. Twelve cases marked `ok*` (a panic or a 500 first) are older guards: `code_reissued`, `image_meta_caps` (two), `read_detach`, `request_single_use`, `supersede_once`, `text_validation`, `wait_targets`.
- **The steps after the guard check, from a scratch copy of check-all without steps 1 to 3** (so their failures surface before run 3): API drift ok (2 s); web ok (92 s); the build and the bundle's name scan ok; **Playwright on SQLite failed** (626 s): 725 passed, **30 failed**, 113 skipped. The steps after it (the recorded pages' scan, the screens, Playwright on PostgreSQL, the seventeen demos, the soaks, the names check) have not run. **check-all has not passed end to end; run 3 is owed after the fixes below.**
- **PostgreSQL's log, run 1:** 2,222 statements over 500 ms, most of them the test databases' `DROP DATABASE` (1,157 drops in all; the slowest statements near 30 s); 709 statements cancelled by the statement timeout, those whose statement is logged (128) all the workspace's `lock_count` update under `-race`; 15 lock waits; 639 checkpoints; no PANIC. Run 2's logged 1,215 statement-timeout cancellations across its race and guard steps. The Go tests passed through them, so they are the write path's refusals under contention that the tests drive, not failures.
- Load: every run started under a one-minute load of 16, with no quiet window; no failure was judged to be load.
- **Third lane, after the merge (8dba4a84):** `gofmt` and `go vet ./...` clean; the web's typecheck (both configs) clean; Vitest on the touched files 151 passed; `go test ./...` on SQLite whole (`3-work/check/logs/gotest-sqlite-3.log`): 50 packages ok, one failure, `TestNeedsUnderLoad/sqlite/section` (the owed part's sections without Review), fixed in the merge; then both engines (PostgreSQL 17) of needs (157 s), problem, feed (202 s), identity (329 s), core (274 s), auth and workspace, all ok. api and cli ran on SQLite only; check-all's run 3 runs them on both.
- **Playwright on SQLite after the merge:** 123-needs-busy (hotfix 11's unread sections through slice 3's `ListFeed`) and 42-approve-request: 13 passed, 1 failed (42's r-18, the Review count), 8 skipped. After 46522be2: 42's r-18, 47, 48, 53, 54, 19 passed. After 2f7a7198: 32, 3 passed. After 48556d5d: 112 and 20-review, 11 passed. Each run waited on `waitload.sh 16` (loads 3.9 to 5.0).
- **Still failing, waiting on rulings:** 25's every block at its cap (Latin and a three-byte script, desktop and WebKit) and 36's S8 (Latin and CJK, desktop and WebKit), *R90 triage* below; and the seven 429s. R242 ruled both (fifth lane, below).
- **R242 (fifth lane):** `go test -run 'TestRateFlags|TestReadTimeoutFlag' ./internal/cli` ok; the web's typecheck (both configs) clean; Vitest whole, 991 passed in 110 files; Playwright on SQLite with the web rebuilt (`BATON_E2E_BUILD=1`): 25, 36, 105, 106, 107, 108, 16 and 56, 37 passed (`3-work/check/logs/pw-r242-holdline.log`; load 15.75 at its start, under 16); the claims screens on the three screens projects, 6 passed. Captures from lead's view, before and after 5d3d34a5, at 1280x800: `3-work/check/logs/hold-line-25-awaiting-approval.png` (dark) and `-after.png` (light: the test's last theme), where the approval banner moves up to the facts and the summary panel ends inside the first screen; `hold-line-36-backlog.png` and `-after.png` (both dark), where the summary and Waits start under the links. Nothing else on either page moved.
- **check-all run 3** (from 5d3d34a5, `pglog/run3`; started under a one-minute load of 16, which rose to between 60 and 212 with other sessions' builds, a virtual machine and another Playwright run): gofmt and vet ok (5 s), the self-test ok (2 s); **`go test -race` on both engines failed** (3,345 s, against 1,393 s and 1,228 s in runs 1 and 2): 45 packages ok, 6 failed with 7 failures. apitest, identity and ticket hit the 45-minute package time-out; decision did too, after `TestGoldenSizes4Pictures/sqlite/control`'s `redaction.plan` came back 503 `busy`, a read past the server's 50 s read limit; cli's `TestWaitBacksOffWhenServerDown` measured gaps of 58.7 ms then 86.2 ms where it wants each at least 1.5 times the last (`internal/cli/wait_test.go:485`; its base gap is 40 ms, so the first came 18.7 ms late); core's `TestCancellationStress/postgres` (creates never answered; 6,972 write time-outs) and `TestConcurrentWritesSerialised/postgres` (a concurrent create `busy`). PostgreSQL's log: 1,478 statements over 500 ms, 669 of them `DROP DATABASE`, the slowest 29.9 s; 1,774 statement-timeout cancellations; 11 lock waits; 317 checkpoints; 1,903 connections lost to their clients (the timed-out test binaries) and 114 ended at the cluster's stop; no PANIC.
- **The six alone** (the same command as step 2, `-race`, both engines, whole; 11:03 to 11:24 GMT, one-minute load 5 to 10 with another session's tests running): apitest (846 s), decision (1,031 s), identity (1,237 s), ticket (1,098 s), cli (195 s) and core (438 s), all ok.
- **check-all run 4** (from 2d5edb16, `pglog/run4`, 11:25 to 12:03 GMT, one-minute load 7 to 12 with another session's tests): gofmt and vet ok (1 s), the self-test ok (2 s), `go test -race` on both engines ok (1,312 s), the API suite on the real operations ok (835 s), the fuzz targets ok (126 s); **the guard check failed at once** (1 s): `./internal/needs/guardcases.txt:55: want EXPECT ENGINE GUARDS PACKAGE TEST: <<<<<<< HEAD`. Fixed at c59beb0e; `guard-check.sh ./internal/needs` after it: 49 cases in 1 package, every case as expected, slice 3's and hotfix 11's rows among them (`notify_forced`, `check_stale_span`, `review_any_human`, `read_parts`). PostgreSQL's log (steps 1 and 2): 2,272 statements over 500 ms, 1,156 of them `DROP DATABASE`, the slowest 20.7 s; 979 statement-timeout cancellations; 1 lock wait; 631 checkpoints; no PANIC.
- **The steps after the guard check, from the scratch copy of check-all without steps 1 to 3** (from c59beb0e, `pglog/tail2`, 12:10 to 13:08 GMT, load 6 to 11), so their failures surface before run 5: API drift ok (3 s); web ok (109 s: Vitest 991 in 110 files, the UI's guard check 184 cases as expected); the build and the bundle's name scan ok; **Playwright on SQLite ok** (658 s: 761 passed, 121 skipped, none failed); the recorded pages' scan ok; **the screens ok** (339 s, 102 passed); **Playwright on PostgreSQL ok** (1,835 s: 761 passed, 121 skipped); **the seventeen demos ok** (slice 3's 142 s on SQLite and 145 s on PostgreSQL, the others 3 to 33 s); **the soak on SQLite failed** (13 s). PostgreSQL's log: 968 statements over 500 ms, the slowest 8.0 s; no statement-timeout cancellation; 18 lock waits; 9 checkpoints; no PANIC.
- **The soak alone, 1,000 rounds on each engine, after each fix:** after 7fbeb8e9, SQLite passed and PostgreSQL failed (I9, round 694); after 25286869, PostgreSQL passed and SQLite failed (the takeover, round 779); after b374f251, SQLite passed and PostgreSQL failed (`idle`, round 519); after d9c70df6, **both passed** (SQLite 18,434 requests in 6 m 50 s, PostgreSQL 18,448 in 8 m 44 s). `go test ./tools/soak` ok at each commit.
- **The names check alone** (`scripts/check-names --require-bundle`): exits 3, "skipped: list not available"; check-all counts that as a warning, as it does without `BATON_REQUIRE_NAMES=1` (plan section 8).
- **check-all run 5** (from 635b322d, `pglog/run5`, 14:00 to 16:24 GMT, 8,631 s; started after the wait for a one-minute load under 16, which read 4.2 to 5.2 from 16:01 to its end): **passed end to end, every step ok, `check-all rc=0`.** gofmt and vet (4 s); the self-test (1 s); `go test -race` on both engines (1,498 s: 51 packages ok, 11 without tests, none failed); the API suite on the real operations (323 s); the fuzz targets (124 s); the guard check (3,325 s: 1,644 cases in 42 packages, every case as expected); API drift (4 s); web (87 s: Vitest 991 in 110 files, the UI's guard check 184 cases as expected); the build and the bundle's name scan; **Playwright on SQLite** (572 s: 761 passed, 121 skipped, none failed); the recorded pages' scan; **the screens** (322 s, 102 passed); **Playwright on PostgreSQL** (1,100 s: 761 passed, 121 skipped); the seventeen demos (slice 3's 139 s on SQLite and 143 s on PostgreSQL); **the soaks**, 1,000 rounds each (SQLite 375 s, 20,516 requests; PostgreSQL 454 s, 20,456 requests); the names check, with its one warning, no list available, as above.
- **PostgreSQL's log, run 5:** 3,306 statements over 500 ms, 1,588 of them the test databases' `DROP DATABASE` (the slowest 29.9 s); 1,205 statements cancelled by the statement timeout; 77 lock waits; 2,255 checkpoints; no PANIC; 71 FATAL lines, each a connection lost by its client (34), ended by an administrator command (23 connections, 12 autovacuum workers) or opened on a database already dropped (2). The tests and the soak passed through them, as in runs 1 and 2.

### R90 triage

- **TestDecisionBareAttachmentIDs (merge):** product interaction, not a defect. R228's test wanted no warning once option A's id moved to its images; slice 3's R203 rightly warns that option B shows none. The expectation now names that one warning.
- **TestCheckSources, TestFyiWaitsSatisfied (merge):** tests from phase-2-build pinning a counts struct that slice 3 grew; fixed in the tests.
- **TestImportGraph, TestFloorPinned:** plan gap on slice 3's own side, before the merge: needs began importing claim at 660ab2ca, which the plan's section 10 allows but the test's graph did not list; `me.signins` is a web-session operation the floor file did not list. Fixed in the pins, not the product.
- **The merge's light checks missed the two needs tests:** they ran only the conflicted packages; the whole SQLite run caught them. A tooling lesson for this lane, recorded.
- **TestReviewByOther on the real operations (run 1):** tooling, a test helper. Ticket's `humanCLI` inserted the person's credential and session rows; the test checks the world at its end, and a world built through the real operations runs the identity checks, which found a session without its `session.started`. Fixed at the helper, which now starts the session as the CLI does; the product is unchanged.
- **backup_first (run 2):** tooling, a guard row. The row named engine `sqlite` for a test with no engine subtests (1ea15f93), so the guard check looked for a subtest that never runs. Fixed in the row.
- **Playwright on SQLite, 30 failures, four causes; none is load** (the same failures on every project that runs them, and each is a 429, a fixed bound or a count):
  - *429 rate_limited* (7: 16-big-board; 25's 200 entries on desktop and WebKit and its 2,000 entries; 56-approve-pages): plan gap. Slice 3's A13 limits (39d2b1b4: 120 writes a minute a credential, 480 an actor) hold every server, and `serve` has no setting for them; these specs seed hundreds of rows through the API. A ruling is owed: a `serve` setting for the limits, a seeding path that is not the API, or specs that pace their writes.
  - *Needs me counts one over* (9: 42 "2 to approve · 1 to review" for "2 to approve"; 47 16 for 15; 48 1 for 0; 53 9 for 8; 54 1 for 0; desktop and phone): slice 3's Review section counts in Needs me and the bar, and these earlier specs' seeds hold a ticket in review. Not this lane's: ca32be72 changed `owed_by` and its words, not what counts. A fix lane decides each spec's number from its seed.
  - *Layout bounds* (10: 25's every block at its cap, the summary past 800 px, Latin and a three-byte script, desktop and WebKit; 36's decisions panel at or past 400 px, Latin and CJK, desktop and WebKit; 20-review's phone menu 100 for under 80; 112's decision viewer one element more than expected): product or spec, unknown; the design pages decide, side by side.
  - *32-decide-queue* (3, desktop, phone and WebKit): a locator never attached within 5 s; cause unknown.
- **The third lane's triage of the same failures:**
  - *Needs me counts one over* and *32-decide-queue*: one cause, plan gap in the specs, not a product defect. `--demo` seeds one ticket in `in-review` (`internal/seed/data.go:81`), and R226's Review rightly waits it on the demo's lead, so every spec that pins the lead's count from the demo's seed reads one more; 32's locator was "Needs me, 6", now 7. Fixed in the specs (46522be2, 2f7a7198), each number from its seed.
  - *20-review's phone menu*: spec stale against the design. board-3.html, with slice-3.css's phone rule (`.board-tools` wraps: Filter cards and Filter, then View and Lanes), draws Lanes a row lower than the board before saved views; measured side by side at 390 px, the product and the page agree (title, search and Filter 46 px under it, View and Lanes 54 px under those). The spec now checks those rows (48556d5d). One difference seen, not changed: the product's tools row has a third square button after Filter that board-3.html does not draw.
  - *112's warnings*: the merge's product interaction, as `TestDecisionBareAttachmentIDs` was: option A alone has a picture, so R203's `pictures_missing` comes before R223's `pictures_linked` (48556d5d).
  - *25's every block at its cap and 36's S8*: **a design item, for the coordinator.** Slice 3's hold line ("Nobody holds it" with Claim…) sits under the facts, full width, as ticket-3.html draws it: 50 px with 10 px gaps on the page, 50 px with a 12 px gap in the product. On 25's unflagged ticket waiting for approval it brings the summary's end to 866 px, where R183 FC4 keeps "the whole summary within the first screen" for an unflagged ticket; on 36's backlog ticket the decisions panel starts at 408 for under 400 (the summary column ends at 794). Plan section 6 budgets the line within C4's 36 lines; at every cap, with the approval banner, it does not fit. Evidence: `3-work/check/logs/hold-line-25-awaiting-approval.png`, `hold-line-36-backlog.png`. Both tickets are outside the active states, where ticket-3.html draws no unheld line (its "Nobody holds it" is an active ticket's, with why it matters).
  - *Merge gap, for phase-2-build:* R235 declared `workspace_not_in_session` on `event.list` only, though `event.stream` reads the same cursors; slice 3 declares it on the stream at the merge (8dba4a84).
- **Run 3's step 2, seven failures: environment (load).** Every one is a time limit or a timing ratio: four packages at the 45-minute time-out, a read past the 50 s read limit, write time-outs and `busy` on PostgreSQL, and a back-off gap 18.7 ms late. The step took 2.4 to 2.7 times runs 1 and 2's, under a load four to thirteen times the check's bound, and the six packages pass alone, whole, at load 5 to 10 (*Checks*). Nothing changed; run 4 passed the step (1,312 s).
- **Run 4's guard check: tooling, a merge's residue.** The third lane's merge of hotfix batch 11 (8dba4a84) resolved needs' guard rows by hand and kept the conflict's `<<<<<<< HEAD` line; the closing lines were gone, and the rows on both sides were whole. Only the guard check reads every package's `guardcases.txt` (lint's `TestGuardCases` reads its own), and run 3 stopped before it, so nothing ran it between the merge and run 4. Fixed in the file (c59beb0e); `git grep` finds no other conflict line in the tree.
- **The tail run's soak on SQLite: tooling, a merge's interaction.** Hotfix batch 5 (R208, in `phase-2-build` and merged here) gave Basic's done `required_one_of` (`merged_revision`, or `result_ref`) in place of a required field; the soak's workflow model read only `required_fields`, so it sent a move into done with neither, predicted success and got `required_fields_missing`. The product answered as R208 says. Fixed in the soak's model (7fbeb8e9). `phase-2-build`'s soak has the same model (no `required_one_of` in its `tools/soak`), so its soak meets the same move: a gap for that branch too.
- **The soak on PostgreSQL after it: tooling, a check older than its rule.** The soak's claim checks (82c91baa) counted every live claim against the workspace's limit of 6; B1-G19 (R229, d2dd9a9d, the same day and later) made `checkWIP` count agents' claims only, a person's claim shown and not counted (slice 3's ruling 3). The soak's persons take claims over by `claim.takeover` (12 in that run), so six agents' claims and one person's read as 7 over 6. Inferred, not seen in the world (which the soak removes): the product's own count is the agents', and the seventh claim's holder is not in the report. Fixed in the check (25286869), which reads `claim.human` as `checkWIP` does.
- **The soak on SQLite after that: tooling, the soak's model of a takeover.** A person's takeover of a claim whose lease ran out between the soak's read and the command is a plain claim (`plainClaim`, `internal/claim/end.go:406`): it ends the dead claim as expired, emits `claim.taken`, and names the dead claim in `previous`, as its comment, the `replaces` column and the API's "the id of the claim a takeover ended" say. The soak took a named `previous` to mean a live claim taken over and wanted it `taken_over`. The product is as built; fixed in the soak (b374f251), where I7 still holds the expired claim to its lease's end. A race against the fake clock, so earlier soaks missed it.
- **The soak on PostgreSQL after that: tooling, a code the soak's PW move did not allow.** Slice 3 made an agent's move into PW's staging a `claim.take` with `move_to` (82c91baa); plan section 2 lists `idle` among claim.take's refusals, and an agent whose run on a PW ticket stopped after 120 minutes with no progress is refused there for a while. The soak's fake clock runs about 4.7 hours in 1,000 rounds, so a PW run can reach it; the PW move allowed `claim_held` and the lease codes but not `idle`. Fixed in the soak (d9c70df6). The PA and PB claim op answers its other refusals without judging them, so `idle` passed there unremarked.
- **Run 5:** nothing failed, so nothing is triaged. Its one warning, the names check skipped for want of a list, is the one plan section 8 allows without `BATON_REQUIRE_NAMES=1`.

### Plan gaps

- **Spec numbers 114 and 115 are shared:** slice 3's `114-team-claim` and `115-workflow-limits` sit beside phase-2-build's `114-host-paths`, `115-add-agent` and `115-item-edit` (which already shares 115). Playwright keys on file names, so nothing breaks; left unrenumbered for the coordinator. *Closed at aa4b900e (review round 1, R3-05): folded into 102 and 101 (R184, ruling 23).*
- **The stale row's span reads differently on the server and the web:** the server's `what` says "24 hours"; the web, from `span_s` in the board badge's words, says "1 day". needs-3.html draws "3 days" (72 hours, before R230's one stale rule). *Closed at 255ddefb (review round 1, R3-06): the server words it as the web does, and needs-3.html draws 1 day.*
- **The whole Playwright suite was first run here:** slice 3's lanes ran the specs each item touched, so 30 failures from earlier items (the rate limits, the Review section's counts, layout) waited for the full check.
- **Rate limits against specs that seed through the API:** no ruling covers how a test server, a demo or the soak seeds past A13's limits; the demos and soaks have not yet run against them. *Closed at df85f8e5 and 7ec0b3c8 (R242): `--write-rate` and `--request-rate`, the e2e server and the demos at the largest limits, and 107 proves the 429.*
- **No Playwright spec draws a stale row:** it needs a ticket unchanged for `stale_active_s` against a real clock.
- **The demos run through `baton serve` too:** the 429s are not the specs' alone. A13's limits hold every server `baton serve` starts (`internal/config/config.go:171`; no flag binds them), so the seventeen demos and the soak in check-all's later steps may meet them as 16, 25 and 56 did; Go's test worlds and the soak's own world run with the limits off (39d2b1b4). *Closed at 7ec0b3c8 (R242): the demos run at the largest limits.*
- **The hold line against FC4's first screen:** ticket-3.html's hold line costs about 60 px under the facts; R183 FC4's whole summary for an unflagged ticket and 36's 400 px start no longer hold at every cap. Whether the line shows on an unheld ticket outside the active states, or FC4's allowance grows by the line's height, is the coordinator's (*R90 triage*). *Closed at 5d3d34a5 (R242, option a): the unheld line shows only in an active state.*

## Review round 1

The fold of review round 1's findings, 2026-11-05, on `slice-3` from 4a7be36b.

### Premise note

The premise holds, with two corrections below. Each finding read against the code:
- **R3-01, R3-03:** applied by the review at e61b76f7 (`internal/claim/lease_test.go`, 3 lines) and 4a7be36b (`internal/claim/end_test.go`, 4 lines), both at the head. `claim.Require` matches the session at `internal/claim/lease.go:35`. Nothing to build.
- **R3-02:** `waitAny` wakes on `case <-identity:` (`internal/feed/list.go:322`) and ticks at `watermark.RecheckEvery` (`:312`, a constant, `internal/watermark/watermark.go:28`); `connection.revoke` commits to the instance stream (`internal/api/register.go:283`); `TestSSEMatchesLongPoll` asserts the 1 s bound (`internal/feed/sse_test.go:96`).
- **R3-04:** each PostgreSQL test database is dropped `WITH (FORCE)` in its own test's cleanup (`internal/testenv/testenv.go:111` to `:116`, registered at `:152` and `:291`); 32 packages open one through `testenv` or `apitest`; three test binaries have a `TestMain` (lint, client, checknames).
- **R3-05:** confirmed, with one fact corrected: `phase-2-build` holds 114, 115 and 116 to 123, so the next free numbers on the merged tree are 124 and 125, not 120 and 121. The brief settles the choice: specs past ten extend slice 3's own range (R184, ruling 23's default). The plan's test table puts limits shown in `101-lanes`, and the Team grid's claim sits beside the Agents strip's link to Team, so 115-workflow-limits folds into 101 and 114-team-claim into 102.
- **R3-06:** the stale row's `what` takes Go's `spanWords` (`internal/claim/needs.go:233`, `:253`: "24 hours"); the web words `span_s` with `spanWords` in `web/src/lib/claims.ts:59` ("1 day"); needs-3.html:139 draws "3 days".
- **R3-07: the fix as written cannot run.** `stale_active_s` has a schema minimum of 3,600 s (`internal/workflow/claims.go:23`), which config.validate enforces, and the e2e server's clock cannot move (`web/e2e/28-entries.spec.ts:213`), so no spec can set a short span and wait it out. Reported for the coordinator, not patched.
- **R3-08, R3-12:** the coordinator's, by the findings' own words; reported.
- **R3-09:** `out.New++` runs inside the `i < NotifyRows` cut (`internal/needs/notify.go:110` to `:114`); `as_of` is "the rows listed" (`internal/api/claim.go:285`) and stays so.
- **R3-10:** the claims screens' `needs-review` shot (`web/e2e/zz-screens.spec.ts:1207`) follows `page.goto('/')` with no wait on the live mark, where the 2c screens wait (`:779`); LiveMark says "Connecting…" before its first answer (`web/src/ui/LiveMark.tsx:26`).
- **R3-11:** the three gaps at the full check's *Plan gaps* are still listed as open.

**Plan.** R3-09, R3-06, R3-02, R3-10, R3-05 and R3-11 in that order, each committed with its test; then R3-04: drops queued per test process and issued together at the package's end through a `testenv.Main`, with a bound on the databases kept if the disk needs one; then check-all once, end to end, with R193's logging into `3-work/pglog/fix-1`. **Verification standard:** each behavioural fix with a test red without it (the run named); focused suites whole on both engines; the touched guard rows through `guard-check.sh`; the Playwright specs moved, on desktop and phone; check-all's step 2 and guard-check times and the PostgreSQL log's drop and checkpoint counts set beside run 5's.

### Continuation 1: premise note

The premise holds. The first lane stopped at its context cap at 994b5d4c with the tree clean; `git log` lists the commits the table below names, through 994b5d4c, as its STATUS.md does. Left: R3-04's outcome and check-all. Two facts read for R3-04:
- R195's measurement by parts (*R195 by parts*, its table's third and fourth rows) found that issuing the drops together at the end saved no time: 6.2 s against 5.5 s from `template1`, 3.6 s against 3.6 s from the migrated template. Its "none during the tests" is where the drops ran, not a saving.
- Every check-all run of this slice, 1 to 5, ran with the template: b1da5841 is an ancestor of each run's commit. So check-all without the template is R193's confirmation run (drops up to 17.8 s, 443 forced checkpoints), not one of these runs, and no run here is a "before" without it.

**Plan.** R3-04: measure the most any change to the drops can save, before building one: testenv, claim, needs and feed on both engines at the head, then with the drop made a no-op through `go test -overlay` (nothing in the tree), back to back on one cluster. The asynchronous dropper the first lane proposed is not the finding's fix, so it goes to the coordinator with that number, not built. Then check-all once, end to end, from the head, with R193's logging options into `3-work/pglog/fix-1`. **Verification standard:** the two timings on one cluster under a one-minute load of 16; check-all's step 2 and guard-check times and its log's drop and checkpoint counts set beside run 5's.

### Continuation 2: premise note

The premise holds, with one correction. The head is 2cdf8cd5 with the tree clean, nine commits past 4a7be36b, each fix in place: `out.New++` before the list's cut (`internal/needs/notify.go:115`, the cut at `:118`), the feed's own recheck period (`internal/feed/list.go:233`), and no spec numbered 114 or 115 of slice 3's left in `web/e2e`. The second lane committed 18b88dbb and 2cdf8cd5, which the Commits table did not yet name. **The correction:** its check-all, started at 17:29 from 2cdf8cd5, did not finish. Its log stops inside the guard check with no Summary and no `check-all rc=` line, though `step` prints the Summary after a failed step too; its process was gone, and the guard check's cluster logged its client lost in the middle of a test database's drop at 19:47:13. So the run was ended from outside. No bound in `check-all.sh` or `guard-check.sh` fits (each test binary's is 45 min, each guard-off run's 300 s), and the five steps before the guard check had passed. Its logs are kept apart from this run's.

**Plan.** check-all once, end to end, from the head, with R193's logging options into `3-work/pglog/fix-1`, started after `waitload.sh 16` and waited on in the foreground until its `rc` line; then this record. **Verification standard:** every step ok and `check-all rc=0`; step 2's and the guard check's times and the log's drop and checkpoint counts set beside run 5's (1,498 s; 3,325 s; 1,588; 2,255). If the rerun ends the same way, that is tooling and stops this lane.

### Continuation 3: premise note

The premise holds. The third lane stopped at its cap at 4cfc6c9a with the tree clean, two commits past 2cdf8cd5 that the Commits table did not yet name: ed83ee8c (its premise note) and 4cfc6c9a. Its check-all, from ed83ee8c, ran every step ok through the demos and failed the soak on SQLite: "claim.takeover of PB-8's claim c_read: answered (previous \"\"), but the claim is active". The server answers a takeover by the claim's own session unchanged with the claim still active (`internal/claim/end.go:343` to `:345`), as plan I6 and S2 hold the claim to the session; the soak's model read that answer as a plain claim. 4cfc6c9a reads it as a re-claim by its holder (`tools/soak/claims.go:383`, `endVerdict`), with `TestEndVerdict` red under the old reading (the fold's scratch, `soak-model-red.log`). The third lane then started check-all from 4cfc6c9a at 23:59:08 with R193's logging options into `3-work/pglog/fix-1`; at 02:04 it was in Playwright on SQLite with every earlier step ok. The second lane's guard-check cluster, still up, wrote no line into this run's PostgreSQL logs, so their counts are this run's alone.

**Plan.** Wait that run out in the foreground until its `rc` line; then this record: the check-all row, the Commits rows, the two runs that did not pass in R90 triage. **Verification standard:** every step ok and `check-all rc=0`; step 2's and the guard check's times, with the load, and the log's counts of drops over 500 ms and of checkpoints set beside run 5's (1,498 s; 3,325 s; 1,588; 2,255) and the third lane's run. R3-04 has no "after": its batching was measured slower and not kept, so the row is the head's, with the migrated template only.

### Commits

| Commit | Finding | What | Red run |
|---|---|---|---|
| e61b76f7 | R3-01 | applied by the review: the holder's own agent on a second connection is refused `not_holder` | the review's, under M1 |
| 4a7be36b | R3-03 | applied by the review: an agent's `claim.break` is refused `human_only` | the review's, under M3 |
| d5a36bc7 | R3-09 | `notification.list`'s `new` counts every new row, past the list's 50 too; `as_of` stays the rows listed | `TestNotificationNewPastTheCut` with the count inside the cut: "50 rows, 50 new; want 50 rows, 51 new", both engines |
| 255ddefb | R3-06 | Check's stale row words its span as the web's `spanWords` does ("1 day"); needs-3.html draws 1 day | `TestCheckClaimRows` with the old words: "has not changed in 24 hours", both engines |
| b8ec444b | R3-02 | the feed's idle recheck period is the feed's (`watermark.RecheckEvery` outside tests); `TestSSEMatchesLongPoll` rechecks every 5 s | under M4 (`case <-identity:` removed): "the stream's last frame: nothing within 3s", both engines |
| b4c5f3e7 | R3-10 | the claims screens wait for every live mark to read Live before a shot | a capture fix: the WebKit Needs shot now reads Live |
| aa4b900e | R3-05 | 114-team-claim folds into 102-agents-strip, 115-workflow-limits into 101-lanes | a move, no new assertion |
| 7a9ab0e0 | R3-11 | this note; the full check's gaps closed by R242 and by this fold marked with their commits | text |
| 994b5d4c | the record | the commits with their red runs, the checks, R3-04 measured slower and not kept | text |
| 18b88dbb | R3-04 | continuation 1's premise note: R195's table shows no saving from drops issued together | text |
| 2cdf8cd5 | R3-04 | the most a change to the drops can save, measured with no drop, run twice | a measurement |
| ed83ee8c | the record | continuation 2's premise note: the second lane's check-all ended from outside inside the guard check | text |
| 4cfc6c9a | check-all's soak | the soak reads a person's takeover of a claim their own session holds as a re-claim by its holder, answered unchanged with the claim active; `TestEndVerdict` (keep) | `TestEndVerdict` with the old reading: "the caller's own claim: plain with 1 disagreements; want unchanged with 0" |
| 48d18300 | the record | continuation 3's premise note; the two rows above | text |
| 2b6c6bf9 | the record | check-all from 4cfc6c9a, passed end to end; R3-04's counts beside run 5's; the second and third lanes' runs triaged | text |
| 626f046f | the record | the two rows above | text |
| d44e5aa6 | the record | the check-all row keeps the statement-timeout total, without a per-statement split its log does not carry | text |
| The next commit | the record | the two rows above | text |

### Checks

- `go vet` and `gofmt` on each touched package; `go build ./...`.
- needs and claim whole, both engines: ok (48.6 s, 27.7 s). feed whole, both engines: ok (39.1 s); `TestSSEMatchesLongPoll` and `TestEventStreamEndsWithSession` three times each, both engines: ok. `guard-check.sh ./internal/feed`: 71 cases, every case as expected, `feed_auth` on `TestSSEMatchesLongPoll` failing with the guard off on both engines as before.
- Playwright on SQLite, desktop and phone: 101-lanes and 102-agents-strip with the folded cases, 7 passed. The web's e2e typecheck clean.
- The claims screens on `screens-webkit`, both looks (`BATON_E2E_BUILD=1`): 2 passed; the Needs shot (`s14-needs-review.png`, in the fold's scratch) reads "Needs me · Live".
- Every run started after `waitload.sh 16` (loads 2.6 to 6.1).
- **check-all** (from 4cfc6c9a, `pglog/fix-1`, 23:59:08 to 03:13:18 GMT, 11,645 s; the one-minute load read 3.9 to 10.4 from 02:04 to its end, and was not sampled before): **passed end to end, every step ok, `check-all rc=0`.** gofmt and vet (0 s); the self-test (4 s); `go test -race` on both engines (1,488 s: 51 packages ok, 11 without tests, none failed); the API suite on the real operations (445 s); the fuzz targets (127 s); the guard check (5,175 s: 1,644 cases in 42 packages, every case as expected); API drift (5 s); web (101 s: Vitest 991 in 110 files); the build and the bundle's name scan; **Playwright on SQLite** (669 s: 761 passed, 121 skipped, none failed); the recorded pages' scan; **the screens** (356 s, 102 passed); **Playwright on PostgreSQL** (1,818 s: 761 passed, 121 skipped); the seventeen demos (slice 3's 143 s on SQLite and 149 s on PostgreSQL); **the soaks**, 1,000 rounds each (SQLite 451 s, 20,477 requests; PostgreSQL 496 s, 20,395 requests); the names check, with its one warning, no list available, as run 5's.
- **R3-04's numbers**, each run's PostgreSQL log counted the same way (`DROP DATABASE` statements over 500 ms, which is what `log_min_duration_statement=500` logs, and `checkpoint complete` lines, over every file in the run's folder). There is no "after" without the template, and the batched drops were not kept, so the rows are the head's beside run 5's. The third lane's run stopped at the soak on SQLite, so its counts lack the PostgreSQL soak's.

| Run | Commit | `go test -race` | Guard check | Drops over 500 ms | Slowest drop | Checkpoints |
|---|---|---|---|---|---|---|
| Run 5 | 635b322d | 1,498 s | 3,325 s | 1,588 | 29.9 s | 2,255 |
| The third lane's (rc 1, at the soak) | ed83ee8c | 1,088 s | 4,544 s | 1,702 | 20.8 s | 2,287 |
| This fold's | 4cfc6c9a | 1,488 s | 5,175 s | 1,758 | 25.2 s | 2,263 |

  The drops and checkpoints are run 5's within 11 % and 1 %: the fold changed no drop. The guard check's 1,850 s over run 5's is not attributed to the tree: `go test -race` on the same packages took run 5's time, and the third lane's guard check, at a load up to 17.7, took 4,544 s. Statement-timeout cancellations (1,271) and lock waits (86) are of run 5's order (1,205 and 77).

### R3-04, measured, not kept

Built as the finding asks: a `testenv.Main` each database package's `TestMain` calls (32 packages), each test's drop queued in the process, then dropped together, eight at a time, at the package's end or once 32 waited (to bound the disk). `TestDropsWaitForThePackagesEnd` was red with the queue off ("dropped at its test's cleanup") and green with it, and no `t_` database was left on the cluster after the packages ended. **It was slower:** testenv, claim, needs and feed together on both engines (plain `go test`, one cluster, loads 4.5 to 6.1) took 75, 195, 191 and 195 s queued against 18, 84, 94 and 89 s with each drop at its test, a run apart. A `DROP DATABASE` waits for a checkpoint that starts after its request, so a flush of 32 is four waves of such waits on one test's cleanup, and the end's flush is on every package's last step; drops at each test overlapped across the parallel tests. The standard (kept only if faster) was not met, so nothing is committed; the change is kept in the fold's scratch as a patch and the new files' archive. R195's "a drop per package or a template" is met by the template (b1da5841).

**The most a change to the drops can save** (continuation 1). The same four packages on both engines, with each test's drop at its cleanup (the head) and with the drop made a no-op through `go test -overlay` (the databases left on the throwaway cluster), one-minute load 4.2 to 5.2 (11.1 at run 2's end; logs `r304-ceiling.log` and `r304-ceiling-2.log` in the fold's scratch). Run 1 is one cluster, the head first; run 2 is two clusters, the no-op first.

| Drop | Run | testenv | claim | needs | feed |
|---|---|---|---|---|---|
| At the test's cleanup | 1 | 8.4 s | 54.9 s | 65.7 s | 60.6 s |
| At the test's cleanup | 2 | 4.9 s | 46.2 s | 57.6 s | 52.3 s |
| None | 1 | 1.0 s | 28.5 s | 49.2 s | 38.6 s |
| None | 2 | 1.6 s | 27.4 s | 48.0 s | 39.0 s |

So the drops cost these packages 41 to 48 % of claim's time, 17 to 25 % of needs' and 25 to 36 % of feed's. That is an upper bound: the no-op also removes the forced checkpoints, where a drop moved off the test's path keeps them and frees only the test's slot (a parallel test's cleanup runs before it gives its slot back). Such a dropper (each cleanup queues its drop and returns, a few goroutines drop at once as the queue fills, and a `testenv.Main` waits for them after `m.Run`) needs a `TestMain` in each of the 32 database packages. It is not the finding's fix, so it goes to the coordinator with these numbers.

### R90 triage

- **R3-04's queued drops:** not a defect; a measured design that lost. The cause is the checkpoint wait each drop owes, which batching moves onto the package's critical path. The finding read R195's "none during the tests" as a saving; R195's table shows none. A drop off the test's path is a design for the coordinator, with its ceiling above.
- **R3-07:** plan gap. `stale_active_s` is at least 3,600 s and the e2e server's clock is the real one, so no spec can wait a stale row out.
- **The second lane's check-all** (from 2cdf8cd5, 17:29): environment. It was ended from outside inside the guard check at 19:47:13, in the middle of a test database's drop; no bound in `check-all.sh` or `guard-check.sh` fits. Not reproduced: the next two runs reached their `rc` line. Its logs are `check-all-aborted.log` and `pglog/fix-1-aborted`. Its guard-check cluster was left running, as the permission check refused stopping it, and wrote no line into the later runs' logs.
- **The third lane's check-all** (from ed83ee8c, rc 1, the soak on SQLite): tooling, a soak model gap, not a product defect. The server answers a takeover by the claim's own session unchanged with the claim active (`internal/claim/end.go:343`), as plan I6 and S2 hold the claim to the session; the soak's model read that answer as a plain claim and flagged the active claim. Fixed at its cause in the model at 4cfc6c9a, with `TestEndVerdict` red under the old reading; this fold's check-all then passed both soaks.
- **This fold's check-all:** nothing failed, so nothing is triaged. Its one warning, the names check skipped for want of a list, is run 5's.

### The coordinator's rulings on round 1's open items (R266)

R266 is recorded in docs/phase-2/coordinator-rulings-2026-10-13.md on phase-2-build. Read it with `git show phase-2-build:docs/phase-2/coordinator-rulings-2026-10-13.md`.
- **R3-07:** a stale row is drawn from a served read. The capture and one Playwright check serve a recorded claim read through page.route with the stale state. They show the row's wording on the board, the ticket and Needs me. stale_active_s keeps its 3,600-second minimum, and the Go tests cover the server's stale computation. Owed in round 2.
- **R3-08:** the board's Workflow control is recorded as a departure in docs/design/blend/3.md, with its reason. board-3.html is not redrawn. Owed in round 2.
- **R3-12:** the soak's required_one_of reaches phase-2-build with slice 3's merge. Closed.
- **R3-04:** no asynchronous dropper in slice 3. Its measured upper bound stays on record, and the dropper is a follow-up card after slice 3. Closed.

## Review round 2

The fold of review round 2's findings, 2026-11-06, on `slice-3` from bb60efdd.

### Premise note

The premise holds, with one correction (R3R2-01). Each finding read against the code:
- **R3R2-01:** nothing under `web/src/pages/ticket` reads the snapshot's progress notes; `useClaim` (`web/src/pages/ticket/HoldLine.tsx:35`) reads `snapshot.get`'s claim block for the hold line only. **The correction:** that block carries the three newest notes, each with its time, its claim and `truncated` (`internal/api/resume.go:92`, `:122`, read at `internal/ticket/snapshotclaims.go:156`), and one work pointer, the newest any renewal reported (`resume.go:93`). It carries no work pointer per note, no `quiet_until` and no count of all the notes, which ticket-3.html draws (`:133` to `:137`), and no other read serves them (`event.list` has no ticket filter). So the section is built from what the block carries, and the three missing parts go to the coordinator: adding them grows the claims block, whose floor margin RA3-G1 measured.
- **R3R2-02:** `grep -rn 'ticket:holder' internal web/src` finds nothing, and slice 3's B1-G27 (`:1451`) has no ruling (R239's and R240's B1-G27 are the arcs' own). Its fix names a coordinator's ruling and changes `item`'s owner patterns (`internal/api/item.go:58`, `:111`, `:171`): reported, not built.
- **R3R2-03:** no `guard.Declare` of `remap_claim`, `audience_holder` or `item_holder`; `owed_by_holder` is declared at `internal/wait/owing.go:39`; `claim.Audience` (`internal/claim/claim.go:54`) has no guard; there is no `TestRemapKeepsClaim`; neither `internal/workspace/remap.go` nor `internal/ticket/remap.go` names a claim or a lease; and `notice.inWorkspace`'s kinds (`internal/notice/notice.go:249`) leave out `ticket.state_remapped`, so the holder is not told (ruling 12).
- **R3R2-04:** `grep -n 'route(' web/e2e/10[0-9]-*.spec.ts` finds only 109-live-stream's; `web/e2e/zz-screens.spec.ts` captures no claim badge.
- **R3R2-05, R3R2-08:** slice 3's B2-G19 and B2-G20 (`:3489`, `:3490`) have no ruling (R241's B2-G19 and B2-G20 are 2c's own): reported.
- **R3R2-06, R3R2-07:** applied by the review at ff5119b9 and bb60efdd, both at the head.
- **R3R2-09:** `waitAny`'s identity goroutine reads `hub.Head(watermark.InstanceStream)` at its loop's top, after its send (`internal/feed/list.go:301` to `:311`).
- **R3R2-10:** the claims screens on `screens` and `screens-phone` are recaptured with R3R2-04's.

**Plan.** R3R2-03 first, its test run on the head before any change (a red claim half would be a defect, and would change the premise); then R3R2-09, R3R2-01, and R3R2-04 with R3R2-10; then check-all once, end to end, with R193's logging into `3-work/pglog/fix-2`. **Verification standard:** each behavioural fix with a test red without it (the run named), on both engines; new guards in their package's `guardcases.txt`, run through `guard-check.sh`; the touched Playwright specs on desktop and phone; the captures on `screens`, `screens-phone` and `screens-webkit`, both looks; check-all with every step ok and `check-all rc=0`.

### Continuation 1: premise note

A fresh lane continues from the first lane's STATUS (its context cap), on `slice-3` at 4f3ac1d2, the tree clean. The premise holds: 3c1d4f0b, 9a44edcc, f9712a35, 9de745fc and 4f3ac1d2 are at the head, and what is left is R3R2-04 with R3R2-10, R3R2-01's capture, and check-all. Read against the code:
- **R3R2-04:** `grep -n 'route(' web/e2e/10[0-9]-*.spec.ts` still finds only 109-live-stream's; `web/e2e/zz-screens.spec.ts` captures no claim badge. The ticket carries no stale field (`grep -rn -i stale web/src/pages/ticket web/src/lib/holdLine.ts`): a stale ticket's wording on the ticket is the unheld line, `unheldMeta` (`web/src/lib/holdLine.ts:117`) with how its last claim ended, from `snapshot.get`'s `last`. The board answers each event by reading `board.get` again (`applyKeys`, `web/src/lib/board.ts:94`) and the client sends no conditional reads, so an answer edited in flight stays edited through every refetch.
- **R3R2-10:** the claims screens shoot the bell straight after the composer's after-row, which scrolled the ticket down (`zz-screens.spec.ts`, `composer-after` then `bell-dot`), so the open list sits over the composer and the head is clipped.
- **R3R2-01's capture:** 9de745fc passes "3 newest" as `Panel`'s `note` (`web/src/pages/ticket/ProgressPanel.tsx:23`), which `Panel` draws at the head's right (`web/src/ui/Panel.tsx:68`), where ticket-3.html puts "All 9"; the page draws "3 newest" as a count by the title (`docs/design/blend/ticket-3.html:133`). The kit's `Count` takes words (`web/src/ui/Count.tsx`), so it moves there rather than becoming a departure.

**Plan.** One helper serves the three reads for both the check and the pictures; one check in 100-claims; a badges pass in zz-screens; the bell shot from the page's top; then check-all once. **Verification standard:** as above; the check and every badge picture are drawn from the same served read, said so beside each picture.

### Continuation 2: premise note

A fresh lane continues from continuation 1's STATUS (its context cap), on `slice-3` at 07c40a46, the tree clean. The premise holds: cfa03854, 93988f3d and 07c40a46 are at the head, with `guard.Declare("remap_claim"` at `internal/notice/notice.go:41`, `guard.Declare("audience_holder"` at `internal/claim/claim.go:51`, `TestRemapKeepsClaim` in `internal/notice/remap_test.go`, `TestWaitAnyIdentityAfterRecheck` in `internal/feed/waitany_internal_test.go`, `web/src/pages/ticket/ProgressPanel.tsx`, and `serveBadges` in `web/e2e/support/claims.ts`, used by 100-claims and zz-screens. What is left is check-all and the record. Continuation 1's check-all from 93988f3d did not finish: it was in the guard check, after `./internal/thumb`, when its PostgreSQL log shows every test connection lost at 05:18:15 and then an immediate shutdown, and its log has no `check-all rc` line. It was ended from outside, with the lane that started it; its logs are kept as `3-work/fix-2/check-all-aborted.log` and `3-work/pglog/fix-2-aborted`.

**Plan.** No code changes: check-all once, end to end, from this note's commit (its code is 93988f3d's; only the record differs), with R193's `PG_OPTS` logging into `3-work/pglog/fix-2`; then its row, the commits and the triage. **Verification standard:** every step ok and `check-all rc=0`; a failure judged to be load is rerun once alone and named here; any other failure is triaged at its cause first.

### Continuation 3: premise note

A fresh lane continues from continuation 2's STATUS (its context cap), on `slice-3` at fe176900, the tree clean. Its brief names it continuation 1; the STATUS it continues from is continuation 2's, so it is continuation 3 here. The premise holds: fe176900 is the head, and the anchors continuation 2 named are in place (`guard.Declare("remap_claim"` at `internal/notice/notice.go:41`, `guard.Declare("audience_holder"` at `internal/claim/claim.go:51`, `TestRemapKeepsClaim` at `internal/notice/remap_test.go:54`, `TestWaitAnyIdentityAfterRecheck` at `internal/feed/waitany_internal_test.go:18`, `web/src/pages/ticket/ProgressPanel.tsx`, `serveBadges` in `web/e2e/support/claims.ts`, 100-claims and zz-screens). Continuation 2's two check-all runs from fe176900 have both ended: the first `check-all rc=1` at 09:20:31, the second `check-all rc=0` at 11:50:42; no run is in flight. What is left is their record.

**Plan.** No code and no further runs: the commits rows, both runs' checks, their triage and *Left*, in one text commit. **Verification standard:** each number read from the run's own log in `3-work/fix-2`.

### Commits

| Commit | Finding | What | Red run |
|---|---|---|---|
| ff5119b9 | R3R2-06 | applied by the review: a person's takeover notice names no empty host | the review's, `TestNoticeClaimLost` |
| bb60efdd | R3R2-07 | applied by the review: the board's Workflow control in 3.md's Departures | text |
| 3c1d4f0b | the record | the premise note | text |
| 9a44edcc | R3R2-03 | a remap keeps the claim and its holder is told ("PA-1 moved from in-progress to doing at 09:00 by a workflow change lead made; you still hold it."), guard `remap_claim`; `claim.Audience` under guard `audience_holder`; `TestRemapKeepsClaim` (keep) | the notice half: red on both engines with the head's `notice.go` through `go test -overlay` ("after the remap: notices []"); the claim half (active, version 1, the ticket in the new state) passed on the head, so it is a pin. With the guard off: `remap_claim` fails `TestRemapKeepsClaim` and `audience_holder` fails `TestHolderInAudience` ("the holder is addressed 0 notes on its ticket, want 1"), both engines |
| f9712a35 | R3R2-09 | `waitAny` reads the instance head before its first recheck and before each wake | `TestWaitAnyIdentityAfterRecheck` (keep), on one processor with the commit inside the first recheck: red 10 of 10 with the head's `list.go` through `-overlay` ("context deadline exceeded after 5.002s"), green 20 of 20 under `-race` |
| 9de745fc | R3R2-01 | the ticket's Progress panel under the summary: the three newest notes with their times, "3 newest", and one *Work* line, the newest pointer; a live claim with no note says so; nothing to report, no panel | a new panel: `ProgressPanel.test.tsx` (keep) and 105-claim-line's progress check (keep) find nothing at bb60efdd |
| 4f3ac1d2 | the record | these rows, the checks, the mapping | text |
| cfa03854 | R3R2-01 | Progress says "3 newest" as a count by its title, inside the heading, as ticket-3.html draws it; a person's live claim, which their writes renew with no notes, has no Progress panel (the claims screens showed "lead has reported no progress yet." on lead's own claim) | `ProgressPanel.test.tsx` (keep), against 9de745fc's panel: the heading read "Progress", not "Progress, 3 newest"; and the person's claim drew the panel ("expected <section …> to be null"); 1 of 4 failed, then 1 of 5 |
| 93988f3d | R3R2-04, R3R2-10, R3R2-01 | `serveBadges` (`web/e2e/support/claims.ts`) serves `board.get`, the badge tickets' `snapshot.get` and `needs.get` through `page.route`: the e2e server's own answers, fetched and edited in flight, the event stream left alone; `badgeWorld` builds the tickets, with the self-reviewed one passed in review by lead for real (`confirm_review`); 100-claims' check of each badge's words and titles, impl-1's lane "2/2 claims · at its limit", the stale ticket's claim line and its Check row (keep); zz-screens' badges pass, b01 to b13; the bell shot from the page's top | a pin: the check reads served answers of a product built before this fold, so no product change turns it red; it failed three times on its own wording on the way (see R90) |
| 07c40a46 | the record | continuation 1's rows, checks and pictures | text |
| fe176900 | the record | continuation 2's premise note | text |
| The next commit | the record | continuation 3's premise note; check-all's two runs from fe176900, their checks and triage; *Left* | text |

**R3R2-03's guard names** (plan section 4 against `guard.Declare`, R179 CB1-G15): `remap_claim` guards the holder's notice (`internal/notice/notice.go`); the claim half has no code to switch off, since neither `remap.go` names a claim, and `TestRemapKeepsClaim` pins it. `audience_holder` is `claim.Audience`'s, with its cases on `TestHolderInAudience`, the plan's `TestHolderAudience`. **`owed_holder` is `owed_by_holder`** (`internal/wait/owing.go:39`, `TestOwedByHolder`). `item_holder` goes with R3R2-02 (B1-G27). `claim_end_lock_order` and `sse_revoke` stay mapped as B1-G15 and B3 recorded them.

### Checks

- `gofmt` and `go vet` on notice, claim and feed.
- notice whole, both engines: ok (8.2 s). claim whole, both engines: ok (76.6 s). feed whole, both engines: ok (79.0 s).
- `guard-check.sh ./internal/notice`: 19 cases, every case as expected. `audience_holder` off, `TestHolderInAudience`: failed on both engines, as expected.
- Vitest, `ProgressPanel.test.tsx` and `holdLine.test.ts`: 10 passed; `npm run typecheck` clean.
- Playwright on SQLite, 105-claim-line, desktop and phone (`BATON_E2E_BUILD=1`): 6 passed.
- Every run started after `waitload.sh 16` (loads 2.9 to 6.7).
- check-all: not run by the first lane (see *Left*).

**Continuation 1:**
- Vitest, `ProgressPanel.test.tsx` and `holdLine.test.ts`: 11 passed; `npm run typecheck` clean (it covers `e2e`).
- Playwright on SQLite, 100-claims and 105-claim-line, desktop and phone, the bundle rebuilt (`BATON_E2E_BUILD=1`): 8 passed.
- The screens, `claims screens` and `badge screens`, on `screens`, `screens-phone` and `screens-webkit`, both looks: 12 passed, 160 pictures.
- Every run started after `waitload.sh 16` (loads 4.2 to 7.5).

**Continuations 2 and 3, check-all from fe176900** (R193's `PG_OPTS` logging into `pglog/fix-2`; its code is 93988f3d's):
- **The first run** (07:03:55 to 09:20:31 GMT, 8,195 s, `check-all rc=1`; kept as `3-work/fix-2/check-all-rc1.log` and `pglog/fix-2-rc1`): every step ok up to Playwright on PostgreSQL, which failed (1,182 s: 762 passed, 2 failed, 121 skipped): 15-contrast's slate-light and graphite-dark on desktop, each timing out in its wait for no running CSS transition at the composer step (see R90). Its guard check: 1,648 cases in 42 packages, every case as expected.
- 15-contrast alone on PostgreSQL, desktop: 12 passed (16.0 s, `3-work/fix-2/contrast-pg-alone.log`).
- **The second run** (09:23:43 to 11:50:42 GMT, 8,819 s): **passed end to end, every step ok, `check-all rc=0`.** gofmt and vet (1 s); the self-test (1 s); `go test -race` on both engines (1,027 s: 51 packages ok, 11 without tests, none failed); the API suite on the real operations (314 s); the fuzz targets (125 s); the guard check (4,216 s: 1,648 cases in 42 packages, every case as expected); API drift (3 s); web (88 s: Vitest 996 in 111 files); the build and the bundle's name scan; **Playwright on SQLite** (578 s: 764 passed, 121 skipped, none failed); the recorded pages' scan; **the screens** (339 s, 108 passed); **Playwright on PostgreSQL** (1,042 s: 764 passed, 121 skipped, none failed, 15-contrast among them); the seventeen demos (slice 3's 140 s on each engine); **the soaks**, 1,000 rounds each (SQLite 310 s, 20,363 requests; PostgreSQL 339 s, 20,326 requests); the names check, with its one warning, no list available, as round 1's.
- **The fold's additions inside check-all**, against round 1's run from 4cfc6c9a: guard cases 1,644 to 1,648 (`remap_claim` on `TestRemapKeepsClaim` and `audience_holder` on `TestHolderInAudience`, each on both engines, each failing with its guard off as expected); Vitest 991 in 110 files to 996 in 111 (`ProgressPanel.test.tsx`'s five); Playwright 761 to 764 on each engine (100-claims' served check on desktop; 105-claim-line's progress check on desktop and phone); the screens 102 to 108 (the badge screens, two looks on each of `screens`, `screens-phone` and `screens-webkit`).
- The guard check's `ok*` cases (failed first on a 500 or a panic): 12 here, 13 in the first run, 11 in round 1's. The sets differ only by which engines' `read_detach` case on `TestCancelledReadsKeepConnections` is among them; neither new guard is.
- Neither run's starting load is in its log. Continuation 2 read the fifteen-minute load at 56 at 09:20, at the first run's end; the one-minute load read 2.8 at 12:01, after the second.

**Pictures** (3-work/fix-2/screens, each project and look): `b01-board` (on a phone, in-progress), `b02` to `b07` each badge's card (idle holder, unheld, stranded, parked on PA-8, stale · 3 days, self-reviewed), `b08-lane-at-limit`, `b09-ticket-stale`, `b10-ticket-idle-takeover`, `b13-needs-stale`: **drawn from a served read**, the e2e server's answers edited in flight by `serveBadges`; the unheld badge is the server's own flag, and the self-reviewed card was passed in review for real. Only the claim reads are served: the stale ticket's head and Details are its real `ticket.get` ("Summary updated just now"). `b11-ticket-progress` and `b12-progress` (R3R2-01, at 1280 and 390) are from impl-1's own renewals. `s01` to `s14` are the claims screens recaptured on every project (R3R2-10): each Needs me mark reads Live, and the bell's list opens over the ticket's head. Set beside board-3.html, ticket-3.html and needs-3.html by eye: the badges, their words and tones, the lane's "at its limit" and the stale Check row match; Progress lacks only what *For the coordinator* lists. `review-2/pair.py` was not run: the system Python has no PIL.

### R90 triage

- **`TestRemapKeepsClaim`'s first runs:** a test defect, not a product one. config.change refused the renamed config while its columns still named `in-progress`; then the agent's own `snapshot.get` carried the notice and moved its mark before the test read it. Both were fixed in the test (the column renamed; the snapshot read as the lead). The first red log was discarded: the red run above is the fixed test against the head's `notice.go`.
- **The served check's first runs** (continuation 1): three test defects, each fixed in the test. The e2e world's in-progress has a WIP limit of 6, which refused the fifth move (409, `wip_limit_reached`), so `badgeWorld` removes in-progress's limit through config.change, as board-3.html draws in-progress with none. The ticket says "3 d ago", not "3 days ago". A Check row's title is a link with no test id, so the check finds it by its role and its address.
- **A product defect the captures found:** 9de745fc drew a Progress panel on a person's own claim, "lead has reported no progress yet.", though a person's claim is renewed by their writes and reports no notes, and ticket-3.html draws Progress only under an agent's claim. Fixed at its cause at cfa03854, with its test red without it.
- **`pair.py` not run:** environment, the system Python has no PIL; the pictures were set beside the pages by eye.
- **Continuation 1's check-all from 93988f3d:** environment. It was ended from outside with the lane that started it: every PostgreSQL connection lost at 05:18:15, then an immediate shutdown, and no `check-all rc` line. The runs from fe176900 cover the same code.
- **The first run from fe176900, 15-contrast on PostgreSQL:** environment (load), on four readings. Each failure is a timeout in the spec's wait for no running CSS transition, at the composer step, with no screencast frame for 55 s (the trace, unpacked in `3-work/fix-2/contrast-trace`); the fifteen-minute load read 56 at 09:20, with another session's test run and a virtual machine up; the same spec passed on SQLite in the same run, and alone on PostgreSQL (12 passed); and no change to `web/src` since 4cfc6c9a adds a transition (`git diff 4cfc6c9a fe176900 -- web/src` adds no line naming one). Rerun once alone, then check-all once whole, which passed with it.

### For the coordinator

- **R3R2-01's rest:** a work pointer per note, `quiet_until` lines and "All N" need fields `SnapshotClaim` does not carry, or a read of a ticket's progress notes. Each grows the claims block, whose floor margin RA3-G1 measured, so the choice is a ruling: the fields within a measured budget, a new read, or a departure in 3.md.
- **R3R2-02 (B1-G27), R3R2-05 (B2-G19), R3R2-08 (B2-G20 and Check's forced tone):** each finding's fix asks for a ruling first.

### Left

The first lane stopped at its context cap before R3R2-04 and R3R2-10; continuation 1 built both, and R3R2-01's capture. check-all passed end to end from fe176900, whose code is 93988f3d's. Nothing of the fold's own is left; the coordinator's items above stay open.

### The coordinator's rulings on round 2's open items (R275)

R275 is recorded in docs/phase-2/coordinator-rulings-2026-10-13.md on phase-2-build. Read it with `git show phase-2-build:docs/phase-2/coordinator-rulings-2026-10-13.md`. Each item below is owed in round 3:
- **R3R2-01's rest:** add snapshot.get's work pointer per note, quiet_until and "All N" (Activity filtered to the claim's progress notes) within the claims block's measured budget. Whatever doesn't fit is recorded as a departure in 3.md, with the measurement.
- **R3R2-02:** build ruling 19's `ticket:holder` item owner, resolved through wait's holder, with the item_holder guard and TestHolderOwes.
- **R3R2-05:** build the side panel's Claims row from the snapshot's claim block, as ticket-3.html draws it.
- **R3R2-08:** Check's forced row in the warning tone. Break claim… stays the kit's danger button, recorded in 3.md's departures.

## Review round 3

The fold of review round 3's findings, 2026-11-06, on `slice-3` from 708dac98.

### Premise note

The premise holds: each finding reads as listed. Read against the code:
- **R3-R3-01 (reported, no change):** needs-3.html draws the forced row's why line as `<span class="why-d">` (`docs/design/blend/needs-3.html:116`; "forced" appears only there and in the meta description, `:20`), and `.nrow-m .why-d` is the danger's text (`docs/design/blend/slice-3.css:578`). The build gives `claim_forced` the tone `danger` (`web/src/lib/needs.ts:515`), drawn as `s.whyD` (`web/src/pages/needs/rows.tsx:551`). The build matches the page, and R275's "warning tone that needs-3.html draws" does not: the tone stays, for the coordinator.
- **R3-R3-02:** `ProgressPanel.tsx` draws the notes, "3 newest" and one *Work* line; `SnapshotClaim` (`internal/api/resume.go:90`) and `ClaimProgress` (`:122`) carry no work pointer per note, no `quiet_until` and no count of all the notes, though each renewal's `claim.renewed` payload carries its note, work and `quiet_until` (`internal/claim/renew.go:34`). ticket-3.html draws "All 9" and a pointer on each note, the quiet one with its clock (`:133` to `:137`). **The budget:** `TestGoldenSizes3` at the head leaves 53, 83, 5 and 66 bytes at the floor in the Latin, three-byte, quote-heavy and six-byte texts (the block 2,185, 2,168, 2,180 and 2,165 bytes). **The Activity:** the ticket's Activity reads `/v1/tickets/{key}/entries` (`web/src/pages/ticket/Stream.tsx:121`); progress notes are `claim.renewed` events, not entries (`web/src/lib/entries.ts` names neither), so "All N" opening the Activity filtered to them has no target in the Activity as built.
- **R3-R3-03:** `grep -rn 'ticket:holder' internal web/src` finds nothing. An owner is a handle or `role:<label>` (`internal/api/item.go:58`); `checkOwner` (`internal/item/handlers.go:277`), `owns` (`:449`), `ownerFilter` through `ticket.Mine` (`:646`, `internal/ticket/snapshot.go:426`), Needs me's `ownedBy` and `Owed` (`internal/item/needs.go:26`, `:54`) and `behind.go:164` know no other. Wait's holder is `holders` (`internal/wait/owing.go:193`).
- **R3-R3-04:** ticket-3.html draws the glance row "Claims · 1 · this one since 09:20" (`:147`); `GlancePanel` (`web/src/pages/ticket/SidePanels.tsx:27`) has Findings, Questions, Evidence and Hand-off, and no Claims row. The claim block carries the live and the last claim, not a count of all of a ticket's claims.
- **R3-R3-05 (reported):** the plan gaps record "impl-1 asks" and "rev-1 also holds this role" as *Not carried, as before* (`:4053`, `:4084`, `:4170`); `grep -rn 'also holds' web/src` finds no line outside the tests; 3.md's Departures do not name them.
- **R3-R3-06:** the design shots in `plan-3-work/design/shots` are from 2 Nov, 02:20 to 02:28; `git log --since=2026-11-02T01:40` lists 16 commits to ticket-3.html, board-3.html and bell-3.html after them, and 85 to the blend folder.
- **R3-R3-07:** applied at 708dac98, at the head (3.md, Departures, item 2).
- **R3-R3-08:** `TestEventStreamEndsWithSession` (`internal/feed/stream_test.go:217`) sets no recheck interval; the review's M4 log fails only `sse_test.go:92`'s check.

**Plan.** Measure first: the candidate fields in `SnapshotClaim` and `fullClaims`, `TestGoldenSizes3` and `TestSnapshotClaimsLine` read per text, and only what passes in all four kept; the rest a 3.md departure with its numbers (R3-R3-02, and R3-R3-04's count). Then R3-R3-03, R3-R3-04, R3-R3-02's fit, R3-R3-06's pairs, R3-R3-08, and check-all once with R193's `PG_OPTS` logging into `3-work/pglog/fix-3`. R3-R3-01 and R3-R3-05 go to the coordinator. **Verification standard:** each behavioural fix with a test red without it (the run named), on both engines for the server; `item_holder` in `internal/item/guardcases.txt` through `guard-check.sh`; Vitest and typecheck for the web; the touched Playwright specs on desktop and phone; the pairs at 1280 and 390 in Slate and Graphite, light and dark, and WebKit at 1280; check-all with every step ok and `check-all rc=0`.

### Continuation 1: premise note

The first lane stopped at its context cap at 43753490 (the API reference's claims row, a commit its table does not list yet). Its STATUS holds against the head: R3-R3-02, R3-R3-04 and R3-R3-08 are built, R3-R3-07 is applied, R3-R3-01 and R3-R3-05 are the coordinator's; left are R3-R3-03, the Playwright and screens owed for 8850c65c and a15bc485, R3-R3-06's pairs and check-all. Read against the code for R3-R3-03:
- An owner is a handle or `role:<label>` in item.add's and item.update's patterns (`internal/api/item.go:58`, `:123`) and item.list's filter (`:183`). `checkOwner` (`internal/item/handlers.go:277`), the tick's authority through `owns` (`:389`, `:449`), item.list's `ownerFilter` (`:646`) and `ticket.Mine` (`internal/ticket/snapshot.go:426`, read again at `view.go:154`, `settle.go:115` and `digest.go:28`), Needs me's `Owed` (`internal/item/needs.go:54`) and items_untouched (`internal/item/behind.go:164`) know no other owner.
- Wait's holder is `claim.HolderOf` (`internal/app/app.go:127`); ticket already has the claim source (`app.go:123`), whose `Live` (`internal/claim/row.go:113`) reads the same active claims, judged live at the engine's time, as `HolderOf` (`:132`). So ticket and item read wait's holder through that source, with no new hook; item does not import wait, contrary to STATUS's note.

**Plan.** `ticket.HolderOwner` (`ticket:holder`) and one read of whether an actor holds a ticket, under guard `item_holder`; the patterns and their docs; `checkOwner` takes it as it is; `owns`, `Mine` with the ticket, `ownerFilter`, `Owed` and items_untouched read the holder; the digest's `my_open_items` reads the live claims once; the web names the owner "the holder". **Verification standard:** `TestHolderOwes` in `internal/claim`, both engines, red at 43753490 and with `BATON_GUARD_OFF=item_holder`; its rows in `internal/claim/guardcases.txt`; claim, item, ticket and needs whole on both engines; Vitest and typecheck; then 105-claim-line and 100-claims on desktop and phone with `BATON_E2E_BUILD=1`, the screens and the pairs, and check-all once.

### Continuation 2: premise note

Continuation 1 stopped at its cap at eb1c1f66, with check-all's second run going from that head (started 13:35; the 13:16 run from b46af3f4 is the first, `check-all-1.log`). Since then R280 has ruled the coordinator's items: R3-R3-01 keeps the danger tone the page draws, with no code change; "All N" with the count alone stands (3.md's departure 3); R3-R3-05's two lines are built wherever a read gives them. Read against the code for R3-R3-05:
- A Review row carries its ticket, its state, `by` and `owed_by` (`role:<label>` when it waits on a role the viewer holds) and no hand-off words (`internal/ticket/reviewneeds.go:180`). The viewer's parties are their handle and each role they hold in that workspace (`internal/needs/notify.go:428`), so "also" holds: the viewer has the role too.
- member.list rows carry each member's role labels, cut to the first label only when a row passes its 360-byte budget (`internal/workspace/member.go:78`), and any member may read it (`core.BindRead`, `internal/workspace/module.go:34`); the web reads it through `useMembers` (`web/src/api/queries.ts:45`).
- ticket.get with `view=current` carries `last_handoff`: its author, `stopped_at` and `created_at` (`CurrentView`, `HandoffBrief`). The review step reads it through `useTicket` (`web/src/components/ReviewStep.tsx:92`, `:452`), which is the read a Review row's link opens.
So each line has its read, and neither is a departure.

**Plan.** Stop continuation 1's check-all, since the tree changes under it. Add `askWords` and `alsoHoldsWords` to `web/src/lib/needs.ts`. A Review row reads `useTicket` for its ticket, and `useMembers` for its workspace when it waits on a role. It draws the ask before whose it is and the other holders after it, as needs-3.html:84 and :100 draw them. **Verification standard:** `ReviewLines.test.tsx`, red with the head's `rows.tsx`; typecheck and the Needs Vitest suites; 105-claim-line on desktop and phone, with the ask; the claims screens and their pair beside needs-3.html; then check-all once from the new head with R193's `PG_OPTS`.

### Continuation 3: premise note

Continuation 2 built R3-R3-05 at bb831bc9 and started check-all from it at 15:07; that run has no `check-all rc` line. It was ended from outside with the lane that started it: its log stops at the start of Playwright on PostgreSQL, the test cluster's log reads "received immediate shutdown request" at 17:05:25, and no process of the run is left. Every finding is otherwise built or ruled, as the rows below and *For the coordinator* say, and the tree differs from bb831bc9 only in this record.

**Plan.** Commit the record, then check-all once, end to end, from that commit (its code is bb831bc9's), with R193's `PG_OPTS` logging into `3-work/pglog/fix-3`; then its result, the commits and the triage. **Verification standard:** every step ok and `check-all rc=0`; a failure judged to be load is rerun once alone and named here; any other failure is triaged at its cause first.

### The claims block measured (R3-R3-02, R3-R3-04)

`TestGoldenSizes3` through `go test -overlay`, the candidate fields added to `fullClaims` at their write limits (each note's `quiet_until`, a count of the notes and one of the claims at six digits, a work pointer on each note cut to its Latin size as the block's own is). The floor's "to spare" after C2's cuts moves with what the cuts drop, so the block's own size against C1's row of 2,350 is the margin read; the floor's verdict is whether the parts no cut reaches pass 14,336.

| Fields added | Block, Latin / three-byte / quote-heavy / six-byte | Against 2,350 | The floor |
|---|---|---|---|
| none (the head) | 2,185 / 2,168 / 2,180 / 2,165 | within | passes |
| `quiet_until` on each note, both counts | 2,315 / 2,298 / 2,310 / 2,295 | within, by 35 to 55 | passes, nothing cut |
| those, and a work pointer on each note | 2,482 / 2,445 / 2,476 / 2,463, after the notes are cut from 3 to 2 | past it by 132 / 95 / 126 / 113 | over by 93 / – / 123 / 64, a never-cut part cut in all four |

So the block takes `quiet_until` on each note, `progress_count` and `claims_count`, and keeps its one work pointer; 3.md's Departures, item 3, records the rest with these numbers.

### Commits

| Commit | Finding | What | Red run |
|---|---|---|---|
| 5987c61c | the record | the premise note | text |
| 55ddf1a9 | R3-R3-02, R3-R3-04 | `snapshot.get`'s claims block: each note's `quiet_until`, `progress_count` (every note the live and the last claim reported) and `claims_count` (every claim the ticket has had); `fullClaims` at the write limits with them; `api/openapi.json` and `schema.d.ts` regenerated | `TestSnapshotClaimCounts` (keep), both engines, with the head's `snapshotclaims.go` through `-overlay`: "notes [… Step 4 done. QuietUntil:0 …], 0 notes, 0 claims" (`3-work/fix-3/counts-red.log`) |
| 8850c65c | R3-R3-02 | Progress: a quiet note reads "Quiet until 10:50:" with the clock; "All 9" at the head when there are more notes than it lists, as words | `ProgressPanel.test.tsx`'s new case (keep), against 55ddf1a9's panel: "Running the checkout suite.1 h ago", not "Quiet until 14:50: Running the checkout suite.1 h ago" (1 of 6 failed, `progress-red.log`) |
| a15bc485 | R3-R3-04 | the side panel's Claims row before Hand-off: "1 · this one since 09:20", "2 · none live" or "None yet"; a link to Progress when the ticket has that panel | a new row: `ClaimsGlance.test.tsx` (keep) finds no `claimsGlance` and no row at 8850c65c |
| c8b6adf5 | R3-R3-02 | 3.md's Departures, item 3; this record | text |
| 36640dd4 | R3-R3-08 | `TestEventStreamEndsWithSession` rechecks every 5 s, so its 1 s bound after the session's end proves the wake (keep) | with the review's M4 mutant (the identity goroutine never signals, `list.go` through `-overlay`): failed on both engines, "the stream's last frame: nothing within 3s" (`m4-red.log`); without the change it passed with M4, as the review's run recorded (`review-3/m4-feed.log`) |
| ad1c9c6f | the record | R3-R3-08's row; what is left for the next lane | text |
| 43753490 | R3-R3-02, R3-R3-04 | the API reference's claims row names each note's `quiet_until`, `progress_count` and `claims_count` | text |
| b3e35e96 | the record | continuation 1's premise note | text |
| d86ff1a7 | R3-R3-03 | `ticket:holder` as an item's owner (ruling 19): item.add's and item.update's owner and item.list's filter take it (`api.PatternItemOwner`, `PatternItemOwnerFilter`); `ticket.Holds` reads the holder through the claim source under guard `item_holder`, and `ticket.MineOn` adds it to mine on one ticket, so the holder owes the item in its owed list and Needs me's *Unblock* (`item.Owed`), finds it under `owner=me`, in the snapshot's items first, in settle_items and in the digest's `my_open_items`, may tick and settle it (`owns`), and items_untouched counts it; the web says "the holder"; the API reference's item rows; `api/openapi.json` and `schema.d.ts` regenerated | `TestHolderOwes` (keep), both engines: at 43753490's `api/item.go` through `-overlay`, item.add 400 on the owner's pattern (`holder-red-head.log`); with `-tags guardtest BATON_GUARD_OFF=item_holder`, "owes 0 holder items there, want 1", owner=me `[]`, the digest 0, the tick 403 `not_item_owner` (`holder-red-guard.log`). `TestItemsUntouched/ticket:holder` (keep, a subtest of the test as it was), both engines, with 43753490's `behind.go`: "PA-1 is flagged <nil>; want items_untouched" (`untouched-red.log`). `ItemsBlock.test.ts`'s ownerWords case (keep), against 43753490's function: "ticket:holder", not "the holder" (`vitest-holder-red.log`) |
| b46af3f4 | R3-R3-06 | the badge screens' claim reports four notes, the second newest with `quiet_until`, so b11 and b12 draw "All 4" and the quiet clock from the field, not from the note's words | a capture fixture; the screens below |
| 4c1c1706 | the record | these rows, the pairs, the checks, the triage | text |
| eb1c1f66 | R3-R3-03 | namescan's `chosenNames` takes the item owner's pattern, so item.add's and item.update's owner stay listed text fields | check-all's first run: `TestAllowlistCoversTextFields` failed without it |
| 0a1ef754 | the record | continuation 2's premise note, and eb1c1f66's row | text |
| bb831bc9 | R3-R3-05 | Needs me's Review row: what its writer asks, from the ticket's last hand-off through `useTicket` (`askWords`: "impl-1 asks: “3 findings fixed”", only a hand-off written by the time the ticket came into review, cut at 80 characters), before whose it is; and, on a row that waits on a role, who else holds it, from member.list through `useMembers` (`alsoHoldsWords`: "rev-1 also holds this role", the viewer aside), after it; 105-claim-line and the claims screens write the hand-off first | `ReviewLines.test.tsx` (keep): with the head's `rows.tsx`, its three row cases fail, no ask, no holders and no reads (`vitest-r5-red.log`); its four word cases pass there, being the new functions'. 105-claim-line's ask (keep), a check of the same line through the real reads |
| f42c955a | the record | continuation 2's checks, the coordinator's items, continuation 3's premise note and the stopped runs' triage | text |
| The next commit | the record | check-all's passing run from f42c955a | text |

### Checks

- `gofmt`; `go vet` on api, ticket and claim; `scripts/gen-api.sh`.
- claim whole and ticket whole, both engines: ok (33.2 s, 191.0 s).
- `TestGoldenSizes3`, `TestSnapshotClaimsLine` and `TestFitClaimsOverrun` among them; `TestGoldenSizes3` reads the block at 2,315 / 2,298 / 2,310 / 2,295 bytes.
- `npm run typecheck` clean; Vitest, `ProgressPanel.test.tsx` and `ClaimsGlance.test.tsx`: 9 passed.
- feed whole, both engines: ok (32.5 s).
- Every run started after `waitload.sh 16` (loads 3.7 to 4.7).

Continuation 1, each run after `waitload.sh 16` (loads 4 to 10):
- `gofmt`; `go vet` on api, claim, item, ticket, needs and digest; `scripts/gen-api.sh`; `scripts/check-api-drift.sh`: none.
- `TestHolderOwes` and `TestOwedByHolder`, and `TestItemsUntouched`, both engines (`BATON_REQUIRE_PG=1`): ok; the red runs are in the commits table.
- claim, item, ticket, needs and digest whole, both engines: ok (123.8 s, 100.6 s, 393.9 s, 110.9 s, 23.9 s). api whole failed `TestPatternsMatchTags` at first (the new patterns were not in `api.Patterns`); with them added, ok (14.3 s).
- `npm run typecheck` clean; Vitest `ItemsBlock.test.ts`: 3 passed.
- Playwright with `BATON_E2E_BUILD=1`, 100-claims, 105-claim-line, 108-claims-phone and 115-item-edit on desktop and phone: 14 passed, 4 skipped (115's captures, which run with `BATON_SCREENS`).
- The screens: the claims screens and the badge screens in all four looks (the spec's two widened for this run only, then restored) on screens, screens-phone and screens-webkit: 24 passed (2.1 min); the badge screens again after b46af3f4: 12 passed (1.2 min).

Continuation 2, each run after `waitload.sh 16` (loads 5 to 9):
- `npm run typecheck` clean; Vitest, `src/pages/needs` and `src/lib/needs.test.ts`: 67 passed, `ReviewLines.test.tsx`'s 7 among them.
- Playwright with `BATON_E2E_BUILD=1`, 105-claim-line on desktop and phone: 6 passed.
- The claims screens, in the spec's two looks (Slate light, Graphite dark) on screens, screens-phone and screens-webkit: 6 passed (19 s). `s14-needs-review` (s13 on a phone) draws "impl-1 asks: “3 findings fixed”" on the row in review. Its pair beside needs-3.html's Review rows at 1280 (`pairs/r5-needs-review-1280-*.png`) matches the row's parts and their order, with how long it has been in review drawn before the ask as the build always draws it. The fixture's review waits on any person, not a role, so the role line is drawn by Vitest only.

**Continuation 3, check-all from f42c955a** (its code is bb831bc9's; R193's `PG_OPTS` logging into `pglog/fix-3`; started after `waitload.sh 16` read a load of 1.9):
- 21:03:24 to 00:06:52 GMT, 11,007 s: **passed end to end, every step ok, `check-all rc=0`.** gofmt and vet (1 s); the self-test (2 s); `go test -race` on both engines (1,080 s: 51 packages ok, 11 without tests, none failed); the API suite on the real operations (563 s); the fuzz targets (125 s); the guard check (5,500 s: 1,650 cases in 42 packages, every case as expected); API drift (4 s); web (99 s: Vitest 1,008 in 113 files); the build and the bundle's name scan; **Playwright on SQLite** (680 s: 764 passed, 121 skipped, none failed); the recorded pages' scan; **the screens** (351 s, 108 passed); **Playwright on PostgreSQL** (1,487 s: 764 passed, 121 skipped, none failed); the seventeen demos (slice 3's 140 s and 142 s); **the soaks**, 1,000 rounds each (SQLite 334 s, 20,418 requests; PostgreSQL 313 s, 20,330 requests); the names check, with its one warning, no list available, as round 2's.
- **This fold's additions inside check-all**, against round 2's run from fe176900: guard cases 1,648 to 1,650 (`item_holder` on `TestHolderOwes`, on both engines, each failing with its guard off as expected); Vitest 996 in 111 files to 1,008 in 113 (`ClaimsGlance.test.tsx` and `ReviewLines.test.tsx`, and the new cases in `ProgressPanel.test.tsx` and `ItemsBlock.test.ts`); Playwright 764 on each engine and the screens 108, as there.
- The guard check's `ok*` cases (failed first on a 500 or a panic): 12, as in round 2's passing run.
- No commit after b46af3f4 touches `docs/design/blend` (`git log b46af3f4..HEAD -- docs/design/blend` lists none), so the drawn pages below are the tip's.

### R3-R3-06: the drawn pages beside the build

The drawn pages rendered at b46af3f4 from `docs/design/blend` (capture3.mjs with four looks and WebKit): board-3 7 views, ticket-3 7, bell-3 6, needs-3 3, each in Slate and Graphite, light and dark, at 1280 and 390 in Chromium and at 1280 in WebKit, 276 shots, no console or page error, no page wider than 390. Each set beside its capture in the same look and width, 88 pairs; 20 more have no phone capture of their screen (s04, s05, s09, s10 and s14 are desktop shots). Read side by side:

| Drawn view | Built | Holds | Differs |
|---|---|---|---|
| ticket-3, held by an agent | b11-ticket-progress, s04-ticket-held | the hold line (holder, host, ring, minutes, claimed, progress; Take over… and Break claim…); Progress under the summary, "3 newest", "All 4" at the head, the quiet note with the clock icon and "Quiet until 13:54:"; the side panel's Claims row "1 · this one since 13:14" before Hand-off, at 1280 and 390 | one *Work* line under the notes, not one per note (3.md, Departures, item 3); the side panel also lists Decisions, Findings, Questions and Evidence, which the frame leaves out; data: no assignee, no Not moved notice |
| ticket-3, a forced takeover as ops sees it | s05-ticket-takeover | composed, not read in this lane | Break claim… is the kit's danger button (3.md, Departures, item 2) |
| board-3, lanes by holder, the Agents strip | s01-board, b01-board | the strip under the title, lanes by holder with "N claim · N card", the column heads, the card's holder line and its ring, Nobody holds last | the toolbar's *Workflow* link, which board-3.html does not draw (it predates this round); data: no WIP limit, so no "at its limit", and no assignees |
| bell-3, the dot, something new and the list open | s09-bell-dot, s10-bell-list | one bell with a small dot (R194), "Notifications, N new", Mark all read, each row's icon, title, New, quote, workspace and time, the footer "The last 30 days · Sign-in activity" | data: one row, not six |
| needs-3, Review and Check's new rows | s14-needs-review | Review's and Check's heads, their lines, Acknowledge, each row's key, title and why line; the forced row's why line in the danger tone, as drawn (R3-R3-01) | no "rev-1 also holds this role" and no "impl-1 asks" quote (R3-R3-05); the drawing folds the sections above into one line; data: fewer rows. The behind row beside b13-needs-stale was composed, not read |

The pairs and the shots are in the lane's scratch folder (`3-work/fix-3/pairs`, `design-shots`, `screens`), not committed.

### R90 triage

- api's `TestPatternsMatchTags` failed once: a plan gap of this fold's own, the owner patterns written inline; fixed in d86ff1a7 by naming them in `api.Patterns`.
- The first guard-off run passed: tooling, the run lacked `-tags guardtest`, without which `BATON_GUARD_OFF` is not read; rerun with it, red on both engines.
- check-all's first run, from b46af3f4, failed at `go test -race on both engines` (1,089 s): `tools/namescan`'s `TestAllowlistCoversTextFields`, "ItemAddBody.owner is listed, but no such text field exists". A plan gap of this fold's own: namescan knows a chosen name by its pattern, and the owner's pattern changed. Fixed at eb1c1f66 (the item owner's pattern among `chosenNames`); namescan whole, both engines: ok. Every other package passed in that run (`check-all-1.log`).
- No failure was put down to load.
- check-all's second run, from eb1c1f66, was stopped at 15:00 by continuation 2, in its guard check (about 55 of its usual 70 minutes): not a failure. R280 ruled code for R3-R3-05, so the run would not have been from the head. Until then its `go test -race on both engines`, API suite and fuzz steps had passed (`check-all-2-stopped.log`). Its PostgreSQL cluster went down with it (`with-postgres.sh` removed its data folder), and no test cluster of this lane was left running.
- check-all's third run, from bb831bc9 (15:07 to 17:05): environment, not a failure. It was ended from outside with continuation 2: the test cluster's "received immediate shutdown request" at 17:05:25, and no `check-all rc` line. Every step it reached passed: `go test -race` on both engines, the API suite, the fuzz targets, the guard check (1,650 cases in 42 packages, every case as expected, `item_holder` on both engines among them), API drift, the web (Vitest 1,008 in 113 files), the build and the bundle's scan, Playwright on SQLite (764 passed, 121 skipped) and the screens (108 passed); it stopped as Playwright on PostgreSQL began (`check-all-3.log`). Continuation 3 ran it again whole, from f42c955a, and it passed (*Checks*).

### For the coordinator

- **R3-R3-01:** ruled by R280. The forced row keeps the danger tone that needs-3.html draws, which the build has. No code change.
- **R3-R3-05:** ruled by R280, and built at bb831bc9: each line has its read (continuation 2's premise note), so neither is a departure.
- **R3-R3-02's fallback:** ruled by R280. "All N" with the count alone stands, as 3.md's departure 3 records with its measurement.
- **The *Workflow* control** on the board's toolbar, which board-3.html does not draw, is 3.md's departure 1 (R266), with its reason. Nothing is left for the coordinator from this round.

## Release guard

2026-11-07, on `slice-3` in its own worktree, from ee92582e: the pin of slice 3's migrations, 11000 to 11007, beside 2d's, run as its own stage before slice 3's fresh confirmation (plan section 10, stage 8), as 2d's was.

### Premise note, release guard

Checked at ee92582e, clean, before the edit.

- **The review rounds are done and recorded.** Review rounds 1 to 3 and their folds are recorded above. Round 3's fold ends with nothing left for the coordinator: R280 rules R3-R3-01, R3-R3-05 (built at bb831bc9) and R3-R3-02's fallback, and check-all from f42c955a passed end to end, `check-all rc=0` (*Review round 3*, *Checks*, recorded at ee92582e).
- **The guard.** `internal/store/migrations/05_released_test.go:24-60` pins the 35 files 00001 to 08201 by their SHA-256, with `lastReleased` 8201 at `:63`, as 2d's pin (d9e6bf7e) left it. Plan section 3's citation, 8105 at `:61`, is from before 2d's pin.
- **Slice 3's migrations are 11000 onward and unpinned.** Above 08201 the directory holds `11000_claim.sql`, `11001_saved_view.sql`, `11002_session_notice.sql`, `11003_claim_one_active.go`, `11004_claim_idle_stop.sql`, `11005_ticket_self_reviewed.sql`, `11006_event_type.sql` and `11007_security_event_actor.sql`, none in `released`. The Go migrations register 4, 6003, 8006, 8104 and 11003 only (`00004_event_append_only.go:19`, `06003_answer_insert_only.go:19`, `08006_approval_backfill.go:29`, `08104_redaction.go:52`, `11003_claim_one_active.go:17`), so 11007 is the highest number. The tree is clean, so the hashes from disk are the committed files'. `arcs-build` holds the same eight files unchanged, and its own 11100 to 11102 sit above 11007.
- **The guard's comments.** The store's provider is built without `WithAllowOutofOrder` (`internal/store/migrate.go:40-42`), on goose v3.28.0 (`go.mod:12`), so the header at `:14-20` holds. The comments at `:22-23`, `:62`, `:65-66`, `:95-97` and `:121-122` name no figure and hold for the pins as they will stand; a Go migration is pinned by its file, as 06003, 08006 and 08104 are, and `versions` keys it by its number.

**The plan.** Add the eight files to `released` with their SHA-256 beside 00001 to 08201, set `lastReleased` to 11007, and change a comment only where it is not true now. One test file; no migration changes.

**Verification standard.** Each guard test fails on a wrong state of the pins and passes on the right one: with one of slice 3's files unpinned at `lastReleased` 11007, TestNoMigrationBelowReleased; with one digit of a pin wrong, TestReleasedMigrationsUnchanged. The red runs change only the test file, are restored and compared with `cmp`, and are never committed. Then gofmt, `go vet ./internal/store/migrations/` and `go build ./...`; the migrations package whole on SQLite and on PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), none skipped; and `go test ./tools/namescan/`, since the record changes. No web file changes, so the typecheck, Vitest and the web build are not run.

### The pin, its checks and its commits

- **The pin** (816bafb6): the eight files 11000 to 11007 are in `released` with their SHA-256 (`11000_claim.sql` 9ebc5af8…, `11001_saved_view.sql` bda1aad8…, `11002_session_notice.sql` 7ec6a379…, `11003_claim_one_active.go` b9d14a79…, `11004_claim_idle_stop.sql` a11ab025…, `11005_ticket_self_reviewed.sql` 5857c21a…, `11006_event_type.sql` bfc4953c…, `11007_security_event_actor.sql` ab7dd518…, from `shasum -a 256` of the committed files), beside 00001 to 08201, and `lastReleased` is 11007. No comment changed: each is true as it stands.
- **Red runs**, each changing only the test file, restored and `cmp` identical with the committed file:
  - with 11007 unpinned at `lastReleased` 11007, TestNoMigrationBelowReleased fails ("migration 11007 is not released yet its number is at or below the last released, 11007"), and TestReleasedMigrationsUnchanged passes;
  - with the last digit of 11003's pin wrong, TestReleasedMigrationsUnchanged fails ("11003_claim_one_active.go changed since it was released"), and TestNoMigrationBelowReleased passes. The Go migration is pinned by its file as the SQL ones are.
- **Green:** both guard tests pass. gofmt and `go vet ./internal/store/migrations/` are clean, and `go build ./...` builds. The migrations package passes whole on SQLite (5 tests and 3 subtests passed; the 3 PostgreSQL subtests skip there, as they do with no test cluster) and on PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1` (5 tests and 6 subtests passed, none failed or skipped). `go test ./tools/namescan/` passes, before and after this record. Every run started after `waitload.sh 16`, at one-minute loads of 6.3 to 6.6.
- **R90 triage:** no run failed but the two red runs, which failed as intended. No failure was put down to load.

**Plan gap for the merge.** `phase-2-build` holds `08202_proposal_move_edge.sql` (R253) and `08203_entry_mention.sql` (R254), which those rulings install in that order, and its guard still pins 00001 to 08201 with `lastReleased` 8201. Once the two branches merge, in either direction, both files sit below 11007 and outside `released`, so TestNoMigrationBelowReleased fails on the merged tip until they are pinned by their SHA-256 beside the rest, with `lastReleased` kept at 11007. Neither number moves: a database with 08203 applied and none of slice 3's takes 11000 onward after it, and a new one takes every file in number order; only a development database that ran slice 3's migrations without 08202 and 08203 is refused for the missing numbers. `arcs-build`'s 11100 to 11102 sit above 11007 and are unaffected.

| Commit | What |
|---|---|
| 0d01e47a | The premise note |
| 816bafb6 | The pin |
| (this commit) | This record |

## The confirmation and its fold

2026-11-07, on `slice-3` in its own worktree, from 5a877066: the fold of slice 3's fresh confirmation (BAT-7), as R292 rules it.

### The confirmation's verdict

The fresh confirmation at 5a877066 was not confirmed for want of one ruling and two folds. Check-all passed end to end on PostgreSQL 17: race 51 packages; guard-check 1,650 cases in 42 packages, every case as expected; Vitest 1,008 in 113 files; Playwright 764 passed and 121 skipped on each engine; 108 screens; demos 1 to 3 and the soak on both engines. Every probe, mutant and fidelity check held: the floor and authority, the leases and the reaper, the ledger, the notices, the bell, the digest's claim parts, the budgets, the upgrade, the release guard and the drawn pages. It found D1 (a ruling), F1 and G1 (folds over ten lines), and applied F2. R292 rules D1 as built and has the fold do F1 and G1, with F2 joining slice 3.

### Premise note

Checked at 5a877066, clean. `ticket.update` takes the lease only when its body sets `fields` (`internal/ticket/update.go:56-62`). `summary.update`, `ticket.transition` and `handoff.write` take it at `summary.go:552`, `transition.go:273` and `handoff.go:114`. The design's sentence said "field updates" (`docs/phase-1/design.md:143`). `web/src/lib/behind.ts` had words for three codes, while `internal/api/resume.go:155-161` declares five, and the server's digest says the two others at `internal/cli/digest.go:82-83`. Needs me's Check row takes its words from `behind.ts` (`web/src/lib/needs.ts:590`). `ReadyMine` (`internal/ticket/ready.go`) leaves out a ticket another session holds in two branches, and puts the caller's held tickets first by joining its three groups; neither branch had a guard of its own, and no guard case named `TestReadyForMeGroups`. 00c818fe is a child of 5a877066.

**Verification standard.** Each change has a test that fails without it, on both engines for the Go ones. Every mutant changes one file and is restored and compared with `cmp` or `git diff`. Then come gofmt, `go build ./...` and `go vet`. The touched Go packages run on both engines, and guard-check runs for the packages whose cases changed or whose guarded code changed. The web typecheck, the full Vitest, the web build and the web guard-check follow. Playwright runs p37 and the specs that draw the board's cards and Needs me's Check rows, on desktop and phone, against a binary built with the UI.

### D1: the lease guards a ticket's work, not its title or its assignees

- **As built, pinned.** `TestLeaseGuardsWorkNotNameOrPeople` (`internal/claim/lease_test.go`) uses an active ticket that impl-1's session holds. impl-2's template-field update, its summary edit, its move and its hand-off are each refused 409 `not_holder`. So is a title written beside a template field, and the ticket's version does not move. impl-2's title write and its assignees write each land: the version goes up by two, the title and the assignees read back, and the holder's claim stays active at its version. It has a guard case, `lease_writes`, in `internal/claim/guardcases.txt`.
- **Red runs, both engines.**
  - With the lease taken on every `ticket.update` attribute (the mutant at `update.go:57`), the title write is refused `not_holder` (`3-work/confirm-fold/d1-red-mutant.log`). The file was restored and found identical with `cmp`.
  - With `lease_writes` off, the template-field write answers 200 (`d1-red-guard.log`).
- **Green** on SQLite and PostgreSQL (`d1-green.log`).
- **The design** now says "template-field updates" (`docs/phase-1/design.md:143`). No other "field updates" remains under `docs/`.

### F1: every Not moved code has words

- **The words.** `claimed_unmoved` reads "claimed, unmoved" and `items_untouched` reads "items untouched", which are the server's words. The fix is the second half of the digest's line: "Move it, or release it." and "Settle them, or release it.". A card reads "Not moved · claimed, unmoved". Needs me's Check row reads "impl-1 holds it but has not moved it" over "Not moved for a day: claimed, unmoved", and for the other code "impl-1 has not touched its items" over "Not moved for a day: items untouched". These follow the drawn rows (`needs-3.html:192-200`). The ticket's notice joins the reason and its fix.
- **One list for both sides.** `internal/api/testdata/behind_codes.json` lists every code the server can send. `TestBehindCodesFixture` (`internal/api/behind_test.go`) reads api's `Behind…` string constants from the source and requires the list to equal them, in order. `web/src/lib/behind.test.ts` runs over the list. Each code's words on a card, on the ticket and in a Check row must name no code and contain no underscore. Each of slice 3's two must say the digest's line, reason and fix. `needs.test.ts`'s Not moved rows gain the two codes.
- **Red runs.**
  - Before `behind.ts` changed, Vitest failed 6 tests: 4 in `behind.test.ts` and the 2 new rows in `needs.test.ts` (`f1-vitest-red.log`).
  - With `items_untouched` dropped from the list, the Go test failed (`f1-go-red.log`).
  - With a sixth `Behind` constant added to `resume.go`, the Go test failed (`f1-go-red-source.log`).
  - Each file was restored, and `git diff` was clean.
- **Shots, 1280, Slate light** (`3-work/confirm-fold/shots/`): `board-card-1280-slate-light.png` and `board-1280-slate-light.png`, with impl-1 holding PA-7 in ready; `needs-check-row-1280-slate-light.png` and `needs-check-1280-slate-light.png`, where the two Check rows are added to the served `needs.get` in its shape, since a behind row falls due after a day on the server's clock. Beside them is `mock-board-3-card-310.png`, the card at `board-3.html:310`. Read side by side, the badge's words and its place match the drawing. In both, the badge runs a few pixels past the card's right edge and the lease text is cut. That comes from the drawing, not from these words (a follow-up, below).

### G1: the plan's `ready_groups` and `ready_unheld`

Both name a branch the code has, so both are declared in `internal/ticket/ready.go`, with cases in `internal/claim/guardcases.txt` against `TestReadyForMeGroups` on both engines.

| Plan guard | Branch | Off | Red run |
|---|---|---|---|
| `ready_unheld` (plan :171) | the two `held[id]` cases that leave out a ticket another session holds | that ticket is listed as any other | a's list gains PA-3, impl-2's (`g1-red-ready_unheld.log`) |
| `ready_groups` (plan :177) | ruling 20's first group, the tickets the caller's session holds | they fall into the group their state gives them | the held PA-2 loses first place (`g1-red-ready_groups.log`) |

The plan pairs `ready_unheld` with S4, which is `TestResumeAfterSessionEnds` (`internal/apitest/resume_test.go:108`). S4 does not pin it. Its impl-2 variant reads `ready_for=me` after the first session has ended, so the ticket is already unheld and the left-out branch never runs. With both guards off, S4 passes on SQLite (`g1-s4-guards-off.log`). S4 keeps its own guards: `snapshot_handoff`, `snapshot_versions` and `digest_ready`. 2d's `ready_for` keeps its cases in `item`. guard-check ran on `item` as well as `claim`, since the code those cases switch off changed.

### F2: Team's grid on a phone

This is 00c818fe, cherry-picked as dafb3867. The head's claim count sits under claim's label (`web/src/pages/team/Grid.module.css`), and p37 gains 4 lines. The red run is the confirmation's: p37 failed on the phone and passed on both projects after the fix (RELAYED from its `fix-p37-red.log` and `fix-p37-green.log`). Here p37 passes on desktop and on phone.

### Checks

Every run started after `waitload.sh 16`, at one-minute loads of 2.0 to 4.7.

- gofmt is clean on `api`, `claim` and `ticket`, `go build ./...` builds, and `go vet` is clean on the three.
- Both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, PostgreSQL 17):
  - `claim` and `api`: 128 tests and subtests passed, none skipped or failed;
  - `ticket` and `item`: 286 passed, none skipped or failed.
- guard-check on `claim` and `item`: 124 cases in 2 packages, every case as expected.
- Web:
  - the typecheck passes;
  - Vitest (`--maxWorkers=2`): 1,018 tests in 114 files passed;
  - `npm run build` passes, and check-bundle finds 8 files with no inline script or style;
  - the web guard-check: 184 cases as expected.
- Playwright on desktop and phone, `--workers=2`, against a baton binary that global setup built with the new `web/dist`: 13 passed and 4 skipped (the busy-screens cases, which run only as screens). The specs:
  - `p37-team-grid`;
  - `100-claims` and `74-not-moved-live`, the board's cards and the Not moved mark;
  - `53-check-fyi`, `58-needs-check-links` and `123-needs-busy`, Needs me's Check rows;
  - the fold's own shot spec, not committed.
- **R90 triage:** no run failed except the red runs, which failed as intended. No failure was put down to load.

### Follow-ups, not this fold's

- At 1280 the "Not moved · claimed, unmoved" badge runs a few pixels past the card, and the holder line's lease text is cut. `board-3.html` draws it the same way, so this is the drawing's to settle.
- A behind Check row's `where` says "you can move it on the ticket" for every code. The drawn `items_untouched` row's own text is unfinished ("you can on PA-14").

| Commit | What |
|---|---|
| dafb3867 | F2: Team's grid on a phone (00c818fe, cherry-picked) |
| 14ac1e4e | D1: the test, its guard case and the design's sentence |
| aa74f74d | G1: `ready_unheld` and `ready_groups`, with their cases |
| 7666e524 | F1: the two codes' words, the shared list and its tests |
| (this commit) | This record |


## The merge with phase-2-build

2026-11-07, on `slice-3` in its own worktree, from de9a3d5d: `phase-2-build` at 5b724eae (hotfix batches 7b and 12 to 18, rulings to R292) merged in, so slice 3 can land. The merge base is 3404f1a7; `slice-3` had 386 commits past it and `phase-2-build` 263, and 52 files outside `docs/` changed on both sides.

### Premise note

- **The tips.** `slice-3` at de9a3d5d, clean; `phase-2-build` at 5b724eae; `git merge-base` 3404f1a7. Confirmed.
- **The release guard's plan gap** (*Release guard*, above) holds: on the merged tree `TestNoMigrationBelowReleased` fails for 08202 and 08203, below `lastReleased` 11007 and unpinned.
- **The upgrade.** `TestUpgradeFrom2dWorld` wanted `baton migrate --plan` to list 11000 to 11007 from 08201; on the merged tree it lists 08202, 08203, then 11000 to 11007, so the test failed. No world at 08203 existed.
- **The soak.** Both sides built `required_one_of` into the soak's model (slice 3 at 7fbeb8e9; `phase-2-build` for R287 and R289), and `phase-2-build` moved the explanation of a refusal into `explains()`, beside which slice 3 had added the claim codes inline.

**Plan:** merge, keeping both behaviours at each conflict; regenerate the generated pair; pin 08202 and 08203; update the 2d upgrade and add a world at 08203; the merge-only checks; this record. **Verification standard:** each conflict's both sides named and kept; each behavioural fix red before and green after; the checks the brief lists, on both engines where it says so.

### The conflicts

Twenty files conflicted. Each was resolved by keeping both sides:

| File | Slice 3 | `phase-2-build` | Kept |
|---|---|---|---|
| `README.md` | Review in the one count | You asked under Answer; FYI's replies and mentions; *Mark read*; answers counted | `phase-2-build`'s text, with Review in the count |
| `api/openapi.json`, `web/src/api/schema.d.ts` | slice 3's contract | the hotfix contract | regenerated with `scripts/gen-api.sh`, not merged by hand |
| `internal/api/needs.go` | the review section and its rows' state; Check's claim sources and their fields; the notify marker with no workspace | the question marker and its `entry`; You asked's question rows; the reply and mention sources; `answers` in the total | every field and enum value of both; the docs name both |
| `internal/api/register.go` | `ticket.transition`'s claim events and codes, `review_required`, `ticket.unblocked` | `ticket.transition` proposable, `proposal.approved`, `proposal_mismatch`, `request_closed` | the union |
| `internal/app/app.go` | `core.Config`'s `Limit` | its `Logger` | both |
| `internal/feed/guardcases.txt` | the stream's rows | R253's proposal row | both |
| `internal/needs/get.go` | `check_claims`, `needs_review`; Review counted, and cut after Check in the fit | the You asked and FYI guards; answers counted; the fit as ordered steps | every guard; Review and answers both in the total; Review's step after Check's, the guard-off order shifted to match |
| `internal/needs/marker.go` | notify with no workspace is the bell's sign-in marker | the question scope; notify names no entry | notify refuses an entry, then slice 3's branch; the question case |
| `internal/needs/needs.go` | `fitCheck` cuts a takeover's reason, then drops `progress_at` and the reason | it cuts a reply's or mention's title | both cuts, then slice 3's drops |
| `internal/needs/needs_test.go` | the counts pin with Review | the pin with answers; `TestTicketMarkerKeyNamesItsWorkspace` | both fields; the new test |
| `internal/redact/register.go` | the claim and saved-view columns | `proposal.move_from`, `move_roles` | both |
| `tools/soak/ops.go` | the claim codes explained by a `claim.*` or a move of the ticket | `explains()`; R287's fill of a random field set | slice 3's case moved into `explains()`; the fill is R287's alone, since slice 3's first-set fill on top of it left a move short one time in a hundred, not ten; slice 3's `oneOfOwed` stays in `missing` |
| `tools/soak/workflow.go` | the field sets read | the same, worded apart | `phase-2-build`'s words |
| `tools/soak/workflow_test.go` | `TestModelRequiredOneOf` | `TestMoveCodesRequiredOneOf`, `TestRefusalLabelFieldSet` | all three |
| `web/e2e/support/decision.ts` | `claimMove` | `TO_APPROVAL` moved here | both; `support/needs.ts` imports this list in place of its own copy |
| `web/src/components/Layout.tsx` | the clock and sign-in banners | the Ask dialog, the workspace choice, the Ask context | the banners, then the context around the outlet |
| `web/src/lib/needs.test.ts` | `reviewWords`, review in the counts, the claim rows | `rowTitle`'s tests, answers in the counts, the reply and mention rows | the union |
| `web/src/pages/needs/rows.tsx` | the review row's lines to `rowMeta` | `askedMeta`, `LatestLine`'s cut, `AnswerLine`, `fyiMarkers` | `askedMeta` for You asked, `rowMeta` with slice 3's lines |
| `web/src/pages/ticket/Composer.tsx` | `handoffButton` | the inline Ask gone (Ask is the dialog) | the hand-off button without the inline Ask; slice 3's `invalidate` import kept, which `phase-2-build` dropped with its last use |

`web/e2e/25-summary-first.spec.ts` merged clean but imported `TO_APPROVAL` unused, since slice 3 moves its ticket with `toApproval`: the import is dropped.

### The pins

- 08202_proposal_move_edge.sql (`feb7f020…`) and 08203_entry_mention.sql (`7601a33b…`), from `shasum -a 256` of the files, which match `phase-2-build`'s, are in `released` beside 00001 to 08201 and 11000 to 11007. `lastReleased` stays 11007.
- Red runs, changing only the test file, restored and `cmp` identical: unpinned, `TestNoMigrationBelowReleased` names 08202 and 08203; with the last digit of 08203's pin wrong, `TestReleasedMigrationsUnchanged` fails.
- **From 2d's world:** `TestUpgradeFrom2dWorld` applies 08202, 08203, then 11000 to 11007 (red before: the plan listed 08202 and 08203 ahead of what it wanted).
- **From a world at 08203:** `internal/apitest/testdata/08203-world.json`, made by `scripts/make-upgrade-fixture.sh` at 5b724eae from its `demo/slice-2d.sh --keep` and `scripts/upgrade-worlds/08203.sh`, which adds a note that mentions impl-1 (116 events; `entry_mention` 1 row). `TestUpgradeFrom08203World` applies 11000 to 11007 alone, writes no event, and keeps the mention; the rest of its checks are 2d's, shared in `upgradeToSlice3`.

### Merge interactions found by the checks

- **`TestNeedsFitOrder`** (`phase-2-build`'s): its "fewer" page trimmed Unblock alone; slice 3's Review is a seventh action section at its limits, so the page stayed too big for that shape and the fit rightly cut FYI to one row. The shape trims Review too. A test interaction, not a defect.
- **`TestCheckSources`**: `awaitingApproval` has pat review lead's ticket before the move (R226), which is a reply on a ticket lead filed (R241), so FYI is 1. The pin says so.
- **`135-asked-bar`** (`phase-2-build`'s): its plain moves into awaiting-approval met slice 3's `review_required`; the spec uses `toApproval`, which reviews first, as slice 3's specs do.

### Checks

Every run started after `waitload.sh 16` (loads 2.0 to 5.4).
- `gofmt` clean; `go build ./...`; `go vet ./...`; `scripts/check-api-drift.sh`: no drift; `TestImportGraph` passes.
- Both engines (PostgreSQL 17, `BATON_REQUIRE_PG=1`): api, app, redact, `tools/soak`, needs and feed (needs failed two tests, above; passed after the fix), then core, entry, ticket and proposal, all ok.
- Migrations package on both engines: 11 passed, none failed or skipped. The upgrade tests on both engines: 10 tests, 30 passes with their subtests, none skipped.
- The soak, 500 rounds, both engines: SQLite seed 1 pass (11,181 requests), seed 7 pass (11,251); PostgreSQL seed 1 pass (11,149), seed 7 pass (11,177); no violation, unexpected error or internal error in any. Claim refusals explained by a claim's change: 443 to 492 per run; R251's deny answers seen in each. No case is labelled "one of a field set", as in hotfix batch 18's runs: the soak meets that path only by chance.
- Web: the typecheck clean; Vitest 1,192 passed in 129 files; `npm run build` passed with its bundle check; `guard-check` 187 cases as expected.
- Playwright, desktop and phone, `--workers=2`: 100 to 109, 35 passed; 123 to 136, 100 passed, 16 skipped, 2 failed (135's approval call, above), then 135 again, 18 passed, 4 skipped; p37, 25, 120, 121 and 140 (the merge's proposable move and composer), 23 passed, 16 skipped.
- Check-all is the coordinator's, next.

### Commits

| Commit | What |
|---|---|
| 93c5fb52 | The merge |
| 67bfc0eb | The release guard: the pins, the two upgrade tests, the world at 08203 |
| f38f5848 | Merge fix: needs' two tests meet slice 3's Review |
| 2cd13bd5 | Merge fix: 135 reviews before the move to approval |
| (this commit) | This record |

### The merge review and its fold

The review (R294) applies four commits: eaa0a55e pins the bell's refusal order (R293), 98cb4043 says in the API reference what the merged `needs.get` does, fb1c2ed1 pins R293's fit order (Review's rows cut after Check's), and 0f123616 makes that pin fail on a page with no Review or Check section. The merged check-all's finding (R295) is item 4.

1. **A review reaches FYI as the review** (ac591b55). `entry.Replies` joins the review a finding targets when both have one author and one `created_at`; only `review.submit` gives a finding a target. The row becomes the review's: its id is the review's event, its object the review, its entry type `review`, and its words the verdict, then the body. Test `TestFyiReview` (needs): a NOT-READY review with two findings gives the filer one FYI row, the review's, reading "NOT-READY. Two gaps before this ships.". Red on both engines with the old `replies.go` (the row was the last finding's, e2.4).
2. **A proposed move shows `review_required`** (36aae7e1). `checkProposedMove` computes `review_by_other` with `reviewedByOther`, as the move does, not with empty facts. It returns `review_required` beside `required_fields_missing`, with the move's fix and `who_can`. A proposal that carries `confirm_review` is `not_proposable`, as `confirm_open_waits` and `confirm_wip` are, because a proposer can't confirm a review in advance. Test `TestMoveProposalNeedsReview` (proposal), on a config whose human-only edge to wont-fix has `review_by_other`, which basic has nowhere. With no review, the proposal is refused `required_fields_missing` and also says `review_required`. With `confirm_review` it is `not_proposable` on `body.confirm_review`. After impl-1's READY review it says only the missing field, and with the field it is created. Red on both engines with the old `propose.go` and `target.go`: no `review_required`, and the `confirm_review` proposal was created (201).
3. **The API reference names every operation and code** (b5a6e47f). A2 has rows for `item.cues`, `me.signins`, `view.list`, `view.save` and `view.delete`. The `search.query` and `import.apply` rows are gone, because the server has neither operation. Section B gives the fifteen codes it lacked: `not_author`, `enrolment_denied`, `grants_disabled`, `grant_exceeded`, `claim_required`, `agent_exists`, `request_closed`, `items_unsettled`, `review_required`, `park_needs_wait`, `too_many_views`, `not_proposable`, `proposal_mismatch`, `not_narrowing` and `confirmation_required`. `needs.get`'s FYI text says a review's findings fold into its row. The reviewer's `apiref.py` now prints no "NOT IN API" line and no "CODE NOT IN B" line (codes in x-baton 88, in B 153). Its "NOT IN DOC" lines fall from 96 to 91, because the script reads only A2 table rows with a single operation. Of those 91, these 46 are named in the reference's prose or in multi-operation rows: admin.storage, agent.create, agent.get, auth.session, board.get, config.change, config.get, config.validate, connection.add, connection.get, connection.list, connection.update, event.stream, item.get, item.list, link.get, link.list, lint_allow.add, lint_allow.get, lint_allow.list, lint_rule.add, lint_rule.get, lint_rule.list, member.get, member.list, notification.list, person.create, person.get, proposal.create, read_marker.set, redaction.apply, redaction.plan, security_event.list, session.list, setup.complete, template.activate, template.edit, template.get, template.list, template.retire, token.get, wait.get, wait.list, workspace.get, workspace.list and workspace.storage. Three more are named without backticks: connection.enroll, member.add and member.remove. The other 42 appear only in the phase-2 plans and results, not in this reference: the enrolment, grant, proposal-decision, token, person and password operations, among others. That gap is left for a later fold, as are the reference's other mentions of imports, which the server does not have: the `import_apply` tool in A11's `all` profile, `import.apply`'s bucket in A13, `baton import` among A11's commands, and the imports section.
4. **Every schema refusal stays whole** (79c1d27d, b1612f90; R295). The schema check states each rule in the fewest words, without `<` or `>`, which JSON writes as six bytes. It states a limit once when the field's broken pattern already gives it. A refusal of several violations names their fields in `detail` (the coordinator accepts this) and keeps its `violations` list. `TestEverySchemaRefusalFits` (httpapi) holds every operation's worst body to 1,382 bytes, 10% under the 1,536-byte envelope, and refuses a limit said twice. The worst is now `ticket.transition` at 1,332 bytes; before, it was 1,436 bytes with two violations left out. Red with the old `errors.go` and `raw.go`: 12 operations over 1,382, `ticket.transition` among them with two left out.

**The duplicate FYI row can't occur.** The review suggested that a finding mentioning the filer would give both a mention row and the folded review row. `review.submit` records no mentions: `internal/entry/review.go` never calls `mentionsOf`. So neither a review nor its findings gives a mention row. A probe, deleted afterwards, had pat's NOT-READY review and its finding both mention lead; lead's FYI showed one row, the review's. If `review.submit` ever records mentions, `needs.get` keeps the mention as it does for a plain reply, and the fold's identity (one author, one `created_at`) is what would match the two rows.

**Mutants**, each restored and proved identical with `cmp`:
- The fold in item 1 removed (the old `replies.go`): killed by `TestFyiReview` on both engines.
- `review_required` dropped again (the old `propose.go`): killed by `TestMoveProposalNeedsReview` on both engines, because a move with no review says nothing of it.
- `review_by_other` judged on empty facts (`ReviewedByOther` forced false): killed by the same test on both engines, because the proposal after a READY review is still refused `review_required`.
- `oneLimit` removed (item 4): killed by `TestEverySchemaRefusalFits` (75 operations state a limit twice).

**Checks**, each run started after `waitload.sh 16` (loads 2.7 to 7.9):
- `gofmt` clean; `go build ./...`; `go vet ./...`; `scripts/check-api-drift.sh` found no drift.
- On both engines (PostgreSQL 17, `BATON_REQUIRE_PG=1`, `-timeout 40m`), all ok: entry (41 top-level tests), needs (34, of which `TestNeedsPartTimes` skips unless `BATON_NEEDS_TIMES=1`), ticket (70), proposal (34) and httpapi (30).
- Their callers on both engines, all ok: app, attach, claim, decision, digest, item, link and wait.
- The web is unchanged, so no Vitest or bundle run. No guard case changed, so no `guard-check`.
- Playwright, desktop and phone, `--workers=2`, against a binary rebuilt with a fresh UI build (`BATON_E2E_BUILD=1`): 53-check-fyi, 58-needs-check-links, 123-needs-busy, 128-needs-asked-rows, 129-mentions (FYI), 140-move-proposal, 44-proposal-diff, 69-workflow-proposal and 83-template-proposal. 42 passed, 16 skipped (each spec's other-device cases), none failed.

**Commits**

| Commit | What |
|---|---|
| 0b61313c, b9a010c5 | Merges of `phase-2-build` (R294, R295) |
| ac591b55 | Item 1: a review reaches FYI as the review |
| 79c1d27d, b1612f90 | Item 4: every schema refusal stays whole |
| 36aae7e1 | Item 2: a proposed move shows `review_required`; no `confirm_review` in a proposal |
| b5a6e47f | Item 3: the API reference |
| (this commit) | This record |

### The merge's check-all

Check-all ran on the merge three more times before it passed:
- **On adae6727,** it stopped at go test -race: internal/httpapi's TestEverySchemaRefusalFits. The merged ticket.transition body gave eleven violations, and two were left out of the 1,536-byte refusal. R295 shortened the violation texts and added the 10% margin to the test.
- **On 721a172d,** every step passed up to Playwright on SQLite, where e2e/125-quick-actions.spec.ts:44 failed 3 times in 4. Needs me now scrolls on a fresh server, and the spec scrolled before its rows arrived. 22649da8 makes the spec wait for the rows. Under load the old spec failed 1 time in 20, and the new one passed 40 of 40. A probe showed the page never resets its own scroll when a row arrives.
- **On 22649da8, the first run** stopped at the guard check when the disk filled. Nothing in the code failed.
- **On 22649da8, the second run** passed end to end, rc 0, in 8,520 s. Each engine was PostgreSQL 17 or SQLite, as the step names.

| Step | Count | Time |
|---|---|---|
| go test -race, both engines | 51 packages ok, 11 without tests | 1,021 s |
| The API suite on the real operations | ok | 316 s |
| Fuzz | ok | 125 s |
| Guard check | 1,691 cases in 42 packages, every case as expected (12 ok*) | 3,570 s |
| Web | Vitest 1,192 in 129 files; the UI's guard cases as expected | 109 s |
| Playwright on SQLite | 870 passed, 137 skipped, 0 failed | 647 s |
| Screens | 108 passed | 349 s |
| Playwright on PostgreSQL | 870 passed, 137 skipped, 0 failed | 1,286 s |
| Demos | 17 ok | |
| Soak, 1,000 rounds | SQLite 20,395 requests; PostgreSQL 20,374; both pass | 301 s, 332 s |
| Names check | ok, with its warning that no list is available | 1 s |

The rise from the confirmation's 764 Playwright tests to 870 is phase-2-build's specs, which the merge brought in.
