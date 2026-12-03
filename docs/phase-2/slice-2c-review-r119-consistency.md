# Slice 2c plan, as amended for R119: consistency review

**Lens.** Consistency against the rulings and the renamed code. Does every name follow R113 and the rename plan's 2.0b table? Is every stored text field on the allowlist (R117a, R118)? Do the migration numbers clash with anything, and does the proposals plan's renumbering hold? Does the fixture come from the rename's world? Are R60 to R65, R83, R84, R86, R93, R105, R109 and O11's F1 and F2 still carried?

**What was read.**
- `docs/phase-2/slice-2c-plan.md` as amended (0d5c2e5).
- The rulings R60 to R65, R82 to R119.
- The rename plan's 2.0b, 2.11 and 3.6 to 3.9, and the rename results.
- The 2c review, the tracking evaluation, the rulings map, and the proposals, find and GitHub plans.
- The code on `rename-step`: `internal/`, `tools/namescan`, `scripts/`, `web/` and the four fixtures.

Nothing was run. Every statement about code is read from source.

**Result.** 14 findings: 2 blockers, 8 should-fix, 4 nits. Every name 2c defines follows R113 and 2.0b. The migration numbers clash with nothing on this branch, and the proposals plan already says 08100 to 08103. The gaps are elsewhere:
- one read the plan names is not the one the board uses;
- the existing upgrade tests break;
- the allowlist and floor files 2c must change are not named;
- and three earlier rulings (R84d, R93 hardened, O11's F1) are each carried only in part.

## Findings

| # | Severity | Title |
|---|---|---|
| C2C-01 | blocker | *For you* is put on `ticket.list`, but the board reads `board.get` |
| C2C-02 | blocker | 08006 breaks the 2a and 2b upgrade tests; all four fixtures hold tickets awaiting approval |
| C2C-03 | should | The allowlist list misses places 2c writes: wait events' `target`, item events' `source_decision`, and stored answers |
| C2C-04 | should | `rename-world.json` is outside `WorldFixtures`, so `TestResidue` never reads it, and 2c's new places are never scanned with the words in them |
| C2C-05 | should | 2c adds operations to the human-only floor, and `floor.json` is not named |
| C2C-06 | should | P-28's list of what depends on `/` is stale |
| C2C-07 | should | F1's *FYI* row for dropped items is not carried |
| C2C-08 | should | R84d's third budget, O1's core tool list, is not measured |
| C2C-09 | should | No builder owns the design and the API reference, which 2c changes |
| C2C-10 | should | Ruling 25 narrows exit 4, against R93 hardened and A11 |
| C2C-11 | nit | Ruling 16 leaves the GitHub plan's pins and test name stale |
| C2C-12 | nit | Section 0 says the app bar counted only decisions; it also counts requests and proposals |
| C2C-13 | nit | 2c's anchor sits before the commit that deletes the one-off tool |
| C2C-14 | nit | R65's and R92's checks by name are not in the review step or the screenshot pass |

### C2C-01 · blocker · *For you* is put on `ticket.list`, but the board reads `board.get`

**Evidence.**
- Plan section 2, the `ticket.list` row (line 89): "Each row gains the first open wait's kind and `owed_by_me`".
- Plan ruling 18 (line 402): "`ticket.list` rows gain `owed_by_me` … inside the 360-byte card".
- Plan section 6, the board (line 219): the chip comes "from its row's `owed_by_me`".
- The plan never names `board.get`.
- The board page reads `GET /v1/workspaces/{ws}/board` (`web/src/pages/Board.tsx:94`). That is `board.get` (`internal/api/register.go:346`), whose cards are `api.Card` (`internal/api/ticket.go:232`). `api.TicketRow` (`internal/api/ticket.go:118`) is `ticket.list`'s row, a different struct and a different route (`register.go:328`).
- The card's wait data comes through `WaitSource.Counts` ("for board cards (open_waits)", `internal/ticket/waits.go:29-31`). Section 10's `WaitSource` adds only `Moved`.

**Why it matters.** The *For you* chip is the answer to the owner's question in R119, and it is never cut. As written, the builder adds `owed_by_me` to a read the board does not make. `e2e/49-waits` then fails, or the chip is built off-plan. The 360-byte budget that ruling 18 and section 5 measure is `board.get`'s card, which the plan never changes.

**Fix.**
- Section 2 gains a `board.get (changed)` row: each `Card` gains the first open wait's kind and `owed_by_me`, for the viewer. Keep them on `ticket.list` rows too if agents need them.
- Ruling 18 and section 5's board-card row name `board.get`'s `Card`.
- Section 10 says how the card gets a viewer-aware answer: either a widened `Counts` or a sibling on `WaitSource`, alongside the decision, item and question sources.
- The column's "n for you" is counted from the column's cards or carried on `BoardColumn`. Say which.

### C2C-02 · blocker · 08006 breaks the 2a and 2b upgrade tests; all four fixtures hold tickets awaiting approval

**Evidence.**
- Plan section 7 (line 283): "The four converted fixtures … pass through 08000 to 08007 too … `followup-world.json` holds one ticket in `awaiting-approval`." No other fixture is mentioned.
- Each fixture's workspaces mark `awaiting-approval` with `awaits_human: true`. They hold these tickets in that state:

| Fixture | Tickets in `awaiting-approval` |
|---|---|
| `slice1-world.json` | 4 |
| `slice2a-world.json` | 4 |
| `slice2b-world.json` | 3 |
| `followup-world.json` | 1 |

- `TestUpgradeFromSlice2aWorld` asserts that the `wait` table is empty after the upgrade ("the upgrade put %d rows in %s", `internal/apitest/upgrade_test.go:785-788`).
- `TestUpgradeFromSlice2bWorld` asserts that `wait` holds exactly the fixture's rows (`upgrade_test.go:1047-1050`).
- 08006 adds 4 and 3 rows to them.
- `followupWorld` has no `next` list (`upgrade_test.go:103-110`), unlike the three slices before it.

**Why it matters.** Both tests fail as soon as 08006 lands. The plan states the opposite, so a builder meets it as an unexplained failure. These tests are permanent guards that a migration rewrites nothing. Loosening them is a plan decision, not a builder's.

**Fix.**
- Section 7 lists each fixture's count, as above.
- The 2a and 2b tests change to: the fixture's waits, plus exactly one open `system` approval wait with `created_seq` 0 per ticket in an awaits-human state, and nothing else. This is the same baseline rule section 3's checks use (P-05).
- Each of the four tests asserts its backfilled waits.
- `followupWorld` gains `next: 08000 to 08007`, as the 2c plan's section 3 names them.

### C2C-03 · should · The allowlist list misses places 2c writes: wait events' `target`, item events' `source_decision`, and stored answers

**Evidence.**
- Plan section 2, *Chosen names are user text* (lines 129-137), and ruling 23 (line 407). The plan's list is the coordinator's sign-off, and "any other needs the coordinator".
- The wait payloads already carry `target` (`internal/wait/wait.go:99-104` and `:108-114`). The allowlist's wait events list only `ticket`, `reason` and `condition` (`tools/namescan/allowlist.go:151-153`).
- In 2c, `target` holds a handle (`actor`), a role label (`role`) or a ticket key (`ticket`). All are chosen names under R117a. The plan's events bullet (line 134) adds no `target` to `wait.added`, `.cancelled`, `.satisfied`, `.closed` or `.reopened`, and no `owed_to` if a payload carries it.
- `item.add` takes `source_decision` (line 83), a decision key, which is user text under R117a. It is not in the `item.added` or `item.updated` list.
- `idempotency.response_body` allows `@` names and four fixed paths (`allowlist.go:110-113`). None of these `@` names is listed: `@target`, `@party`, `@actors`, `@owner`, `@done_when`, `@evidence`, `@url`, `@reason`, `@parent`, `@about`. 2c's stored answers (`wait.add`, `item.add`, `link.add`, `decision.raise` with `about`) carry them. Line 135 says only "by the same rule".
- The Party rule exists only for row columns (`allowlist.go:28-31`, used at `:104`). `Payloads` takes plain places, so a `role:<label>` target in a payload can only be allowed whole.
- `TestAllowlistCoversTextFields` sees an identifier only when its pattern is in `chosenNames` (`tools/namescan/allowlist_test.go:236-248`). The plan does not say which patterns `wait.add`'s `target`, `owed_to` and `item.owner` use.
- The link bullet (line 131) allows "the target's ticket key", but section 3's `link` row stores `target_ticket_id`, an id.

**Why it matters.** A handle or label holding either retired word in an actor or role wait trips the residue scan. A missing place fails `TestAllowlistCoversTextFields`. Ruling 23 then stops the contract for a coordinator call that the plan could have made now.

**Fix.**
- Extend line 134:
  - `target` (and `owed_to`, if a payload carries it) in every `wait.*` event, allowed whole, since payloads have no Party rule;
  - `source_decision` in `item.added` and `item.updated`, with `set` and `was`.
- Extend line 135 with the `@` names above.
- Say that each new identifier pattern that names a chosen name joins `chosenNames`.
- Correct the link bullet: the row stores an id, and only `link.added` and `link.removed` carry keys.

### C2C-04 · should · `rename-world.json` is outside `WorldFixtures`, so `TestResidue` never reads it, and 2c's new places are never scanned with the words in them

**Evidence.**
- Plan section 7, the *Names* row (line 264): "`TestAllowlistCoversTextFields` and `TestResidue` pass with 2c's fields and fixture; `TestNoOldNames` passes".
- `TestResidue` reads only `WorldFixtures` by default (`tools/namescan/residue_test.go:20-28`).
- `WorldFixtures` is exactly the four converted files (`tools/namescan/tree.go:36-45`). A fifth world file is read by the tree scan as any file: the seeded `slice3-world.json` is reported (`tools/namescan/names_test.go:74`, `:86`).
- R115a says "the tree scan's only exceptions are the four world files".
- R117b's permanent home for the scan is the upgrade test, which scans each loaded fixture (`internal/apitest/upgrade_test.go:316`, `:376`).
- `rename-world.json` is made at the rename's commit, which has no items, links, audiences or 2c wait kinds. No fixture can hold text in 2c's new places.

**Why it matters.** "`TestResidue` passes with 2c's fixture" is vacuous. If the world file follows `followup-world.json`'s example and plants the words in a label or title, `TestNoOldNames` fails. Adding the file to `WorldFixtures` then needs a ruling against R115a. Either way, 2c's new allowlist entries are never shown to work on data that holds the words.

**Fix.**
- Line 264 says the residue scan reads `rename-world.json` through the upgrade test (R117b).
- `rename-world.json` holds neither retired word in any byte, so the tree scan reads it as an ordinary file and `WorldFixtures` stays four.
- `TestUpgradeFromRenameWorld` writes 2c's new user text with the words in it after migrating:
  - an item's `text`, `done_when` and `evidence`;
  - a link's `url`;
  - an actor wait on a handle and a role wait on a label, each holding a word;
  - a `reason`.
  
  It then runs the residue scan again and finds nothing.

### C2C-05 · should · 2c adds operations to the human-only floor, and `floor.json` is not named

**Evidence.**
- Plan section 2: `wait.cancel` is "Floor" (line 80); `read_marker.set` is "Web only" (line 94).
- `IsFloor` is `Floor`, or `Admin` or `Operator` access (`internal/registry/spec.go:125-127`).
- `TestFloorPinned` requires `internal/auth/testdata/floor.json` to list exactly the registry's floor operations: "an operation that joins it is added to the file in the same change" (`internal/auth/floor_test.go:68-70`). The file lists 39 operations today, none of them 2c's.
- R117c makes this proof permanent, and R113c has reviews check the floor by name.
- The plan's only floor statement is section 12's "the human-only web-session floor … stands" (line 397).

**Why it matters.** The floor is the owner's decision. 2c grows it, which is allowed, since it only grows. But the plan does not say which operations join, or that the golden file changes in B1's contract commit. A reviewer checking the floor by name has nothing to check against.

**Fix.**
- Section 4 gains a row: the operations 2c puts on the floor. That is `wait.cancel`, and `read_marker.set` if it is declared `Floor` rather than web-only by its credentials. Say which.
- `floor.json` changes in the same commit, guarded by `floor_pinned`.
- Section 13's review checks the floor by name (R113c).

### C2C-06 · should · P-28's list of what depends on `/` is stale

**Evidence.** Plan section 6 (line 211): "specs 02, 13, 16 and 21, which open `/`, move with it". On this branch, more depend on `/` being the workspace list, or on Decide's count:

| Where | What it expects |
|---|---|
| `web/e2e/18-accounts.spec.ts:46`, `:64` | `/` after setting a password, with Home's empty state "An admin adds you to a workspace." (`web/src/pages/Home.tsx:42`) |
| `web/e2e/p06-error-states.spec.ts:28` | a "Your workspaces" link on every not-here page, from `web/src/ui/ErrorState.tsx:33` (`to="/"`) |
| `web/e2e/p18-team.spec.ts:99-105` | the switcher's *All workspaces* from a board lands on `/`, "the home page" |
| `web/src/pages/Setup.tsx:82` | "Go to your workspaces" links to `/` |
| `web/e2e/42-approve-request.spec.ts:194`, `p06-error-states.spec.ts:48-49`, `p10-workspace-switcher.spec.ts:46-47`, `p21-decide-tabs.spec.ts:30` | Decide's count (`decide-count`, `phone-decide`), which R63 removes |

`phase-2-build` also has `p23-round1-broken.spec.ts`, which this branch lacks.

**Why it matters.** Once `/` is Needs me, the UI text "Your workspaces" and "Go to your workspaces" is false (R114a). The specs fail in a way the plan does not foresee. What *All workspaces* does from a board is not decided: it could go to Needs me with *All*, or to `/workspaces`.

**Fix.**
- State the rule: every link and text that means the workspace list points to `/workspaces`, and every spec reading Decide's count reads `needs-count` or `phone-needs`.
- Say where *All workspaces* goes.
- At the contract, list the affected specs from the merged tree, not from P-28.

### C2C-07 · should · F1's *FYI* row for dropped items is not carried

**Evidence.**
- O11's F1 (`docs/phase-2/agent-tracking-evaluation.md:51`): "Each drop is an `item.updated` event that the owners see under *FYI*." R83g folds F1 into 2c.
- The plan's *FYI* sources are section 0 (line 37) and section 2 (line 103): decisions gone moot, superseded or overridden; ratifications that stood; waits satisfied on their tickets. Items dropped by a close are not among them.
- `TestFyiSinceMarker` (line 263) covers only those sources.

**Why it matters.** A close silently drops an owner's open items. F1's answer to that was the *FYI* row. Without it, F1 is carried only in part, and nothing in R83g says that part was cut.

**Fix.** Add "items dropped by their ticket's close, to their owners (or their role's holders)" to *FYI*'s sources in sections 0 and 2, and a case to `TestFyiSinceMarker`. If it is meant to be cut, put it on the cut list under F1, and record it.

### C2C-08 · should · R84d's third budget, O1's core tool list, is not measured

**Evidence.**
- R84d (rulings, line 67): "measure the shared budgets at every contract from 2c on: the 360-byte board card …, the never-cut set, and O1's 14 KiB core tool list."
- The plan's section 5 and section 13 step 3 name only the card and the never-cut set.
- The core profile measured 13,974 of 14,336 bytes (`docs/phase-1/api-reference.md:411`). `decision_raise` is its largest tool, at 2,735 bytes (`:413`).
- 2c widens existing operations: `decision.raise` and `.amend` gain `about`; `ticket.create` gains `parent`; `ticket.list` gains `parent`, `waiting_on` and `blocked_on`; `event.read` gains four filters.
- The find plan names this budget (`docs/phase-2/find-step-plan.md:113`).

**Why it matters.** About 360 bytes are spare. An `about` array with its pattern and description could take most of that. The O11 rule that new operations join `work` does not cover new fields on core operations.

**Fix.** Section 5 gains a row: O1's core `tools/list`, measured at the contract against 14,336 bytes, with the change from 2c's fields. If it is over, slice 5's trim order applies then (X-18).

### C2C-09 · should · No builder owns the design and the API reference, which 2c changes

**Evidence.**
- The plan's preamble (line 10) says R114 binds "the design, the API reference" that 2c writes.
- Section 10 (lines 321-325) gives `docs/phase-1/design.md` and `api-reference.md` to no builder.
- Rows 2c makes untrue or must add:
  - A5's approval row, "Cancelled: By a human" (`api-reference.md:165`). 2c refuses that with `reserved_wait_kind` (P-06).
  - A9's `addressed_to=me` (`:213`), which R93 widened: "the contract records this change to A9".
  - The `event.read` row (`:98`), which ruling 19 splits into `event.list`.
  - A11's exit codes (`:243-248`), which gain 8 (ruling 25).
  - C1 and C2's never-cut figures (ruling 24).
  - C5's Needs me "Filters: project and urgency" (`:462`), which becomes the switcher's workspace (R102, in the rulings map).
  - E2 and E6's `read_marker`: scope "workspace or ticket" (`:576`), keyed (`actor_id`, `workspace_id`, `scope`) (`:617`). The plan adds `fyi`, `check` and `notify` (R83e) and stores one marker per ticket, which that key cannot hold.

**Why it matters.** Under R114a these documents say only what is true. With no owner, they drift from the build, and A5 directly contradicts a 2c rule.

**Fix.**
- Section 10 gives `docs/phase-1/` to a builder: B1 for appendix A, C and E; B3 for A11's exit codes beside `exit.go`.
- List the rows above, written as if always so.
- Give section 3's `read_marker` a key with the ticket object, (actor, workspace, scope, object), in place of "E6".

### C2C-10 · should · Ruling 25 narrows exit 4, against R93 hardened and A11

**Evidence.**
- Plan ruling 25 (line 409): "4 `session_ended` or `token_revoked`; 2 any other refusal not marked `retryable`".
- R93 hardened: "any 4xx not marked `retryable` ends the wait with exit 4 (authentication) or 2".
- A11 and `internal/cli/exit.go:26` and `:64-65` map every 401 to 4.
- The third 401, `unauthenticated` (`internal/problem/codes.go:102`), would exit 2 under ruling 25.

**Why it matters.** A harness that re-enrols on exit 4 would miss an unknown or expired token. And `baton wait` would map a 401 differently from every other command. Ruling 25 says it is "stated as fact in A11", where it would read as a contradiction.

**Fix.** Ruling 25: 4 is any 401 (`unauthenticated`, `session_ended`, `token_revoked`). A11 states that `baton wait` maps a 409 to 2, since R93 puts every other non-retryable refusal there, unlike the general table's 3.

### C2C-11 · nit · Ruling 16 leaves the GitHub plan's pins and test name stale

**Evidence.**
- Plan ruling 16 (line 400): "GitHub 09000 onward, unchanged".
- The GitHub plan pins "every `08*` at the confirmed 2c commit, `lastReleased` 8006" (`docs/phase-2/github-plan.md:80`). It also takes `TestUpgradeFrom2cWorld` from `make-upgrade-fixture.sh --slice 2c` (`:145`).
- Ruling 16 gives that test name to the proposals step. The script has no `--slice` flag (`scripts/make-upgrade-fixture.sh:6`).
- The find plan's own pin is also stale: "08000 to 08006 … `lastReleased` to 8006" (`find-step-plan.md:56`), against R109g #13's 08007.

**Fix.** Ruling 16 adds two things:
- The GitHub step pins every released `08*` (2c's, the proposals step's and the find step's), and anchors on the find step's confirmed commit with its own test name, as `find-step-plan.md:245` already expects.
- The find step pins 08000 to 08007 and 08100 to 08103.

Both take the script's real flags (`--commit`, `--demo`).

### C2C-12 · nit · Section 0 says the app bar counted only decisions; it also counts requests and proposals

**Evidence.**
- Plan section 0 (line 26): "the app bar counted only decisions" (as R119 words it).
- `web/src/components/AppBar.tsx:62-63` counts the decisions waiting on the viewer plus the *Approve* queue's requests and proposals (R83d's half, already built).

**Fix.** "The app bar counted decisions, requests and proposals, but no ticket waiting for approval." That is the gap 2c closes, stated exactly.

### C2C-13 · nit · 2c's anchor sits before the commit that deletes the one-off tool

**Evidence.**
- Ruling 15 (line 399) anchors on "the fast-forward of `phase-2-build`".
- Section 13 step 2 (line 417) ends at "the owner's cutover (R115c)".
- R115c step 12 and R114c delete `tools/oneoff/rename/` in a later commit, the one that records the cutover. Until then, the tree scan passes over that directory (`tools/namescan/tree.go:31-33`).

**Fix.** Section 13 step 3 starts 2c's contract after R115c step 12's recording commit, so 2c's tree has no tool and no `PassedOver` entry. The fixture is still made at the confirmed commit.

### C2C-14 · nit · R65's and R92's checks by name are not in the review step or the screenshot pass

**Evidence.**
- R65: "The critics are asked about it by name."
- The rulings map's 2c row for R91, R92 and R99: "Add R92's check by name".
- The plan's screenshot pass (lines 231-237) names R91 and R99. Section 13 step 6 (line 421) names no ruling to check.

**Fix.** Section 13 step 6 names the checks the adversarial review makes by name:
- R64 (no one-tap approval);
- R65 (notes' marks against items);
- R92 (one primary action);
- R113c (the floor).

The screenshot pass adds R92's state.

## What held

These were checked against the code and found consistent:
- **Names (R113, 2.0b).** Every name 2c defines is consistent:
  - the party `actor:<handle>` (`internal/api/common.go:66`);
  - the wait kind `actor` and `KindActor`, as `workflow.WaitKinds` already lists them (`internal/workflow/validate.go:31`);
  - "actor and role waits";
  - `owed_by.actors` (`internal/problem/problem.go:56`);
  - `read_marker.actor_id`;
  - the stored audience `actor:<id>`;
  - `connection_mismatch`;
  - `--actor-kind`.
  
  Neither retired word appears in the plan.
- **Migrations.** None exists above 07003. The release guard is lifted until the rename's confirmation (`internal/store/migrations/05_released_test.go:18-28`). 08000 to 08007, the proposals step's 08100 to 08103 (`proposals-step-plan.md:79-85`), the find step's 08200 onward and GitHub's 09000 onward do not overlap.
- **Codes and guards.** Every reused problem code exists in `internal/problem/codes.go`, and none of the new ones does. No guard name 2c proposes is already declared. Exit 8 is free (`internal/cli/exit.go:22-34`).
- **Routes.** `/v1/waits`, `/v1/items`, `/v1/links`, `/v1/owed`, `/v1/needs`, `/v1/read-markers` and `/v1/events` are free. So are the web routes `/workspaces`, `/owed` and `/w/:ws/role/:label`. `baton wait` is free.
- **The fixture script.** `scripts/make-upgrade-fixture.sh` takes `--commit`, `--demo`, `--out` and `--world`, as section 7 uses them. `demo/slice-2b-followup.sh` has the cast `lead`, `pat`, `impl-1` and `rev-1`.
- **The backfill.** The `system` actor's id is `system` (`internal/core/types.go:93-98`). Every fixture's tickets carry `state_entered_at`. The approval wait's `owed_by` is read from the config on read, so 08006's frozen decode of `states[].{name, awaits_human}` is enough.
- **BAT-13.** Basic's `ready` already requires `summary.goal` (`internal/workflow/basic.go:37`). `ticket.create` takes `summary` (`internal/api/ticket.go:28`). The README's agent example (`README.md:127`) creates a ticket without one, which the plan's section 9 corrects.
- **Earlier rulings.** R60 to R64, R83a to R83h, R84b and R84c, R93 (base, extended and settled), R105 and R109g #1 and #13 are each carried. R86 is unaffected: its X-20 C4 arithmetic already counts 2c's right-column blocks. The gaps above are the exceptions.

## Disposition

The reviser checked each finding against the code on `rename-step` at 2f76fdc, read only, and accepted all 14. The plan's revision is commits 3319e7f and 017affe. Where the review's fix needed correcting to work, the correction is in the last column.

| # | Severity | Disposition | Where it landed, and what was checked |
|---|---|---|---|
| C2C-01 | blocker | **Accepted** | Confirmed: `Board.tsx` reads `/v1/workspaces/{ws}/board`; `getBoard` fills `api.Card` from `WaitSource.Counts` (`internal/ticket/board.go:93-110`); `Card` has no state or viewer field. Section 2 gains a `board.get (changed)` row: each card gains `wait` and `owed_by_me`, each column `for_you`. They come from an owed source that `needs` registers with `ticket` (section 10's `OwedSource`), the one `owed.list` reads, and `Counts` widens to give the first wait in words. The column count is carried on `BoardColumn`, so the client counts nothing. The board reads `board.get` again on every event, so both stay current. Ruling 18 and section 5's card row name `board.get` |
| C2C-02 | blocker | **Accepted** | Confirmed by counting each fixture's tickets in an `awaits_human` state: 4, 4, 3 and 1; the 2a test asserts an empty `wait` table and the 2b test the fixture's rows (`upgrade_test.go:785-788`, `:1047-1050`); `followupWorld` has no `next`. Section 7 lists each fixture with its test's change, and ruling 32 records the baseline rule, since the change touches permanent guards |
| C2C-03 | should | **Accepted, corrected** | Confirmed: wait payloads carry `target` (`wait.go:96-111`), and the allowlist's `wait.*` payloads list no `target` (`allowlist.go:151-153`). Section 2's list now has `target` in every `wait.*` event, `owed_to` and `owed_by` only where a payload carries them (`closedPayload` has neither today), `source_decision` in the item events, the new `@` names, and the input patterns joining `chosenNames`. The id/key correction applies twice: `link.target_ticket_id` and `item.source_decision_id` are ids and stay checked; only the events carry keys |
| C2C-04 | should | **Accepted, corrected** | Confirmed: `TestResidue` reads only `WorldFixtures` (`residue_test.go:20-28`). The review's fix would write the retired words into test source, which `TestNoOldNames` forbids, since only the four world files and the one-off tool are excepted. The namescan tests already use stand-in words (`standInWords`, `namescan_test.go:13-15`). So 2c's new places join `TestResidueSeeded`'s seeded fixture, planted with the stand-ins; the upgrade test scans `rename-world.json` loaded and migrated with the real matcher (R117b), through a second form of `residueScan` without the fixture's row counts; `WorldFixtures` stays four |
| C2C-05 | should | **Accepted** | Confirmed: `TestFloorPinned` pins `floor.json`'s 39 operations; every `Creds: web` operation is on the floor, the web-only self ones with `Floor: true`. So `read_marker.set` is `Floor: true` too. Section 4 gains a row naming both operations; `floor.json` changes in B1's contract commit; section 13 step 6 checks the floor by name |
| C2C-06 | should | **Accepted** | Confirmed each place cited, on this branch. Section 6 states the rule (the workspace list's links go to `/workspaces`; specs read `needs-count` or `phone-needs`), says where *All workspaces* goes (to `/workspaces` from a page showing one workspace; in place on Needs me, Team and `/decide`), lists the specs on this branch, and has B2 list them again from the merged tree |
| C2C-07 | should | **Accepted** | Confirmed against F1 (`agent-tracking-evaluation.md:51`). *FYI* gains items dropped by a close in sections 0 and 2, with a `TestFyiSinceMarker` case |
| C2C-08 | should | **Accepted, corrected** | Confirmed against R84d. No `tools/toolsize` exists before slice 5 (`tools/` holds checknames, namescan, oneoff, openapi and soak), so section 5's new row has B3 measure with the spike's method on 2c's registry, or with a first `tools/toolsize` if it builds one, and record the method. The core tools 2c widens are `decision_raise` (`about`) and `event_read` (four filters) |
| C2C-09 | should | **Accepted** | Confirmed each row cited. Section 10 gives `docs/phase-1/` to B1 (appendices A, C and E, and the design's matching text) and A11 to B3, lists the rows, and keys `read_marker` by (`actor_id`, `workspace_id`, `scope`, `object`) in section 3 |
| C2C-10 | should | **Accepted** | Confirmed: `exit.go` maps every 401 to 4, and `unauthenticated` is a third 401 (`codes.go:102`). Ruling 25 now says any 401 exits 4; A11 says `baton wait` maps a 409 to 2. `TestWaitExitsOnSessionEnded` covers all three 401 codes |
| C2C-11 | nit | **Accepted** | Confirmed `github-plan.md:80`, `:145`, `find-step-plan.md:56` and the script's flags. Ruling 16 now says what GitHub and the find step pin and anchor on; both plans take it at their contracts, as ruling 16 already had the find plan do |
| C2C-12 | nit | **Accepted** | Confirmed `AppBar.tsx:62-63`. Section 0 says the bar counted decisions, requests and proposals, but no ticket waiting for approval |
| C2C-13 | nit | **Accepted** | Confirmed `PassedOver` (`tree.go:28-33`) and R115c step 12. Ruling 15 and section 13 step 3 start the contract after the recording commit; the fixture is still made at the confirmed commit |
| C2C-14 | nit | **Accepted** | Section 13 step 6 names R64, R65, R92, R110 and R113c; the screenshot pass adds R92's state on the review step and the batch |
