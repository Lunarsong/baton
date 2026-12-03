# Hotfix batch 33a: a step shows its own state

BAT-169, the owner's choice A on BAT-D89 (R394). Product-wide: every operator's arcs read the same way.

## Premise (at 858b8594)
- The Building panel's step row drew `<b>{g.done}</b> of {g.children.length} done` whatever the step's own state (web/src/pages/arcs/ArcPage.tsx:738), so a step settled done with a pull request, and no ticket made from it, read "0 of 0 done".
- The head was planCounts, "N planned, M added": tickets only (web/src/lib/arcPage.ts:244-247).
- planGroups left dropped steps out in every phase (web/src/lib/arcPage.ts:144); Checking lists them under "Leftovers, settled".
- item.list's row (ItemRow) carries the state but no evidence and no settler; item.get's ItemView carries `closed` (`at`, `by`, `seq`: who settled it and when), `confidence` and `evidence` (web/src/api/schema.d.ts, ItemView). The panel read items whole (wholeItem) only in Checking and Done (ArcPage.tsx:569-574). So the Done panel can say who settled a step, once the step is read whole.
- The agent guide the server serves is a workspace's agent rules: a new workspace starts with `workflow.SeedAgentRules` (internal/workflow/config.go:105-114, 1,470 of 2,000 characters), which session digests carry to agents (internal/api/connection.go:376-379). README.md:27 is the arcs paragraph people read; it is not served.

## The change
- **A step's own state (Building).** A step with tickets keeps "1 of 2 done". A step with none shows its own state in place of the count: Open (the neutral outline badge); Done (the success badge) with its first evidence beside it ("pull request #412", "commit 0123456", "CI run #8812", the address without its scheme, "an entry on the arc" or "an attachment"); Dropped. Done and Dropped are buttons that open a small panel: the state and its confidence, who settled the step and when ("plan-1 settled this step on Tue 10 Nov. No ticket was made from it."), its evidence with each kind tagged, and, for a dropped step, why. Every outside address is an OutsideLink (R129). Before the whole read lands, the panel says only "No ticket was made from it."; a read that names nobody says only when.
- **Dropped steps in Building.** Building lists a dropped step in its place, marked Dropped, with any tickets made from it under it; a dropped step with tickets shows its count and Dropped. Shaping, Plan review, Checking and Done list steps as before (Checking's leftovers panel is unchanged).
- **The head.** "2 of 6 steps done · 3 tickets": steps by their own state (a step is done when it is settled done, not when its tickets are), a dropped step counted apart ("· 1 dropped"), then every ticket, made from a step or added after the plan. Checking and Done's head uses the same words.
- **Reads.** Building reads whole each done step no ticket was made from, and each dropped step, through the same kept reads as the outcome (wholeItem, R372); open steps and steps with tickets are not read.
- **The guide.** A new workspace's agent rules gain one bullet: a step's Done when is its finish line, not its status; settle a finished step on the step with item.update (state done) or item.settle and its evidence, a pull request's address with url_kind pull_request; new work on a step is a ticket made from it (fields.from_item, the arc as its parent). The rules are now 1,816 of 2,000 characters. README.md's arcs paragraph says the same. A workspace that already exists keeps its own rules until an admin changes them on its agent rules page.
- Files: web/src/lib/arcPage.ts (planGroups' `dropped`, planCounts, stepMark, evidenceWords, settledWords), web/src/pages/arcs/ArcPage.tsx (StepState, EvidenceLink, the Building reads), ArcPage.module.css, internal/workflow/config.go, README.md; tests in web/src/lib/arcPage.test.ts, internal/workflow/seedrules_test.go and web/e2e/154-arc-page.spec.ts.

## Pictures

In the lane's scratch, shots/: option A as drawn beside it as built, at 1280 and on a phone, and Done opened (who settled the step, when, its pull request). The built panel follows the drawing; it differs in the evidence tag's words ("Pull request", the house kindWords), the opened Done being the house Popover under its button, and outside links carrying the house "(opens in a new tab)" name.

## Commits

| Commit | What |
|---|---|
| 3ba0791d | Web: a step with no ticket shows its own state in Building (Open, Done with its evidence and who settled it, Dropped in its place); the head counts steps by their own state |
| b17a4331 | The agent guide: SeedAgentRules gains one bullet (1,816 of 2,000 characters), with TestSeedRulesSettleSteps; README.md gains the same paragraph |
| f8a5efa5 | e2e 154: the head's words and a new case; this record |
| 468d567b | e2e 154: the evidence link matched from its start |

## Checks

- Typecheck clean. Vitest arcPage.test.ts 33 passed (7 failed before the helpers); the full Vitest, 170 files and 1,557 tests passed.
- npm run build and a binary with the UI; the bundle carries the step's state.
- Go workflow, identity and workspace on SQLite and PostgreSQL passed; TestSeedRulesSettleSteps was red first (6 missing phrases).
- Playwright --workers=1: the new case was red on a binary with the web at 858b8594 (arc-item 3 where 4); 154, 164, 200 and 205 on desktop and phone passed but for the new case's link text, then 154 alone after 468d567b, desktop and phone, 16 passed; the pictures' run, 2 passed.
- Existing workspaces keep their own agent rules, so the new bullet reaches them only when an admin edits their rules (a follow-up).

## Review

Round 1, an adversarial review of 858b8594..3a3aa094. Verdict: install, with one fix applied (c1f2dc98) and the findings below for a later fold.

**Direction.** The batch does what R394 and the owner's BAT-D89 choice A ask: a step with no ticket shows its own state (Open; Done with its first evidence, and who settled it and when behind the button; Dropped), a step with tickets keeps "1 of 2 done", the head counts steps by their own state, and a new workspace's agent rules say a step's Done when is its finish line and a finished step is settled with its evidence.

**Findings.**

| # | Severity | Finding | Verdict |
|---|---|---|---|
| 1 | should | A step with tickets lost its count's look: "1 of 1 done" was drawn (and shipped before) in the step's own weight on the first line of the step's words; the new state wrapper set weight 400 on it and, with `align-self: center`, sat it in the middle of a wrapped title on a phone (11 px low on step 1). | Applied at c1f2dc98: the count keeps the weight, the wrapper keeps the head's baseline; two checks in 154's new case. |
| 2 | should | The Done and Dropped buttons are named by their badge alone: a screen reader hears "Done, button, collapsed", which reads like a command to mark the step done; the Popover's label ("Step 6, done") names only the open panel. | Fold: name the button by its label, or add words read only by a screen reader, and keep 154's text checks. |
| 3 | nit | The evidence beside Done for an entry or an attachment ("an entry on the arc") is plain text in the head's size and colour, where a link is 13 px and muted. | Fold, with finding 2. |
| 4 | nit | A dropped arc's page (its state in the closed category) takes Building's treatment too: dropped steps in place and the same whole reads. That reads well for an arc that stopped mid-build; "The change" names Building only. | Accept; said here. |
| 5 | nit | Building numbers a dropped step in its place; Checking and Done leave dropped steps out of the numbering (they are under Leftovers), so a step after a dropped one changes number between the two. Agents write no numbers, and a step's links and FYI rows name it by id and words (R393). | Accept; a fold may number Checking by the approved plan. |

The lane's three departures from the drawing stand: the evidence tag's words are the house kindWords ("Pull request"); the opened Done is the house Popover under its button (Esc closes it and gives focus back, Tab reaches its link); an outside link's name also says it opens in a new tab (R129), read by a screen reader only, so the drawn words show unchanged.

**The reads (lens 3).** A 20-step arc in Building (5 steps with a ticket, 8 settled done with a pull request and no ticket, 2 dropped, 5 open), measured on the lane's binary and on the one with the web at 858b8594: the page now makes 10 whole item reads on first paint where it made none, beside the one item.list read both make; a live change to one settled step costs one more whole read (the kept reads answer the rest), and all 8 evidence links stay drawn throughout. The cost is what option A's cost notes named, and no more than Checking, which reads every step whole. A follow-up could put a settled row's first evidence and its settler on item.list and need none.

**The agent guide.** The new bullet is plain and present-state; the rules are 1,816 of 2,000 characters. A workspace that already exists keeps its own rules: an operator adds the bullet on the Config page's Agent rules panel, or with config.update's agent_rules, pasting it as written:

> - A step's Done when is its finish line, not its status. Settle a finished step on the step itself, with item.update (state done) or item.settle, and its evidence: a pull request's address with url_kind pull_request. The arc page shows each step's state. New work on a step is a ticket made from it: fields.from_item, with the arc as its parent.

**Mutants** (each restored and proved with cmp against 3a3aa094):

| Mutant | Killer |
|---|---|
| planCounts counts a step done when all its tickets are done | arcPage.test.ts, "Building keeps a dropped step in its place" (1 failed, 32 passed) |
| planGroups leaves dropped steps out whatever Building asks | the same test (1 failed, 32 passed) |
| ArcPlan asks planGroups for no dropped steps in Building | 154's R394 case, desktop: arc-item 3 where 4 |
| The evidence link dropped from the Done state | 154's R394 case, desktop: arc-step-evidence not found |

**Checks.** The lane's results reconcile: Vitest 170 files and 1,557 tests; arcPage.test.ts 33; Go workflow, identity and workspace on both engines; Playwright 154 on desktop and phone 16 (9 on desktop, 7 on a phone, where two cases are desktop-only), and 27 of 29 in the wider round with the 2 failures fixed by 468d567b. The review's own runs, all on the lane's binary, the UI mutants and the fix through the test UI server: c1f2dc98's checks red on the lane's UI (weight 400 where 700, desktop and phone), then with the weight alone fixed red on a phone (11 px where under 6); with the fix, 154 on desktop and phone 16 passed and the pictures' run 2 passed, the panel matching the drawing at 1280 and on a phone.
