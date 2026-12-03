# Hotfix batch 48a: an agent may propose lowering a human-only rule (BAT-202)

## What it does

- **R444:** an agent with the propose permission may propose a config change that lowers the human-only floor, which was refused as not_proposable. It must say why (a reason that shows nothing is no reason) and lower the floor alone: a proposal that mixes a lowering with anything else is refused, naming the lowering to propose on its own. It reaches the workspace's admins, as its own approval. A person approves it one at a time, never in Approve's batch and never as an agent. Turning similar's agents_may_merge on stays a person's edit.
- **R445:** the floor check covers the arc workflow, read as the seed when absent. Its words name states by their labels: "Agents may now move a ticket from Awaiting approval to Approved. Only people could before." The approval's title names a lone move ("Lower who must be a person: Awaiting approval → Approved"), and none a label leaves unclear. A stale proposal lists nothing lowered, and its card says it is out of date. A lowering alone may remove a state with its board column, or a people-only field with the required fields and field sets naming it. config.validate warns in labels, and on the arc workflow too.

## Commits

| Commit | What |
|---|---|
| a46d6756, dc4404f2 | R444: proposal.create takes a lowering alone, with a reason; a mix is refused |
| da505b4d, d12eacd1 | e2e 223-floor-proposal: kept out of Approve's batch, each lowered rule listed, approved alone |
| 7ba17a33, f07ade1b, e28a96a1, 3f6fedca | Applied in review: comments, a stale approval's 409, a blank reason, the card's plain title |
| 7934054f | R445: a stale proposal lists no lowered rules |
| 829030a4 | R445: a state with its column, or a field with what names it, removed alone |
| b7c5c81f | R445: the arc workflow in the floor check; words in labels; guard cases; the API files |
| 3b56a5ee, 4f805bb1 | R445 on the web: the title in labels and arc moves; e2e 223 |

## Checks

Go whole on both engines: proposal, workflow, workspace, apitest, api, httpapi, store and tools/namescan; go vet; no API drift (187 operations). The guard check on proposal and workflow: 163 cases, each as expected. Vitest whole (211 files, 1,873 tests). Playwright 223 with the editor and config specs 68, 70, 71, 144 and 204 on desktop and phone. Red first: the stale case, three floor-alone cases, six floor warnings, the arc cases and the web title.

## Install

Installed as candidate-47 (dca0488c) at 2026-11-18 02:37, with no migration. The full check passed at 32961672 in candidate-47 runs 1 and 2: race tests on both engines, the API suite, fuzz, the guard check, Playwright on SQLite (1,382) and the screens (228) in run 1; run 1 stopped for a peer's quiet window during Playwright on PostgreSQL, and run 2 ran it (1,382) and every step after it: every demo on both engines, the soaks and the names check. It was rehearsed on a copy of live data (events unchanged, every stream's chain verifying, ready) and installed with a stopped backup. The audit on the copy, and on live data with the build installed before, reported two idempotency checks for one agent's key reused 7.7 days after its first use, past the key's 7-day life: the data keeps every rule, and R449 fixes the checks.
