# Hotfix batch 39b: an arc's plan shows each step's tickets, says only what is true, and keeps dropped steps apart

The owner's words: "filter out dropped steps. Make it clear why they were dropped, don't count them." She approved an arc after seeing 7 steps, then found 15, the dropped ones numbered among the live. In plan review the page hid 18 tickets that existed and said "No ticket exists yet". Product-wide: any operator's arcs meet it, since a planner may make tickets from the steps while shaping.

## Premise (at 0f59cd4c)
- Shaping and plan review listed the steps with no tickets under them (`web/src/pages/arcs/ArcPage.tsx:761-795`), and the plan note always said "No ticket exists yet" (`:795`). `fromItemCheck` lets a ticket name a step in any phase (`internal/ticket/arcfields.go`), and `claim.take` refuses work under an unapproved plan, so tickets made while shaping exist and wait.
- Building listed dropped steps in their place, numbered among the live (`planGroups(…, { dropped: building })`, `ArcPage.tsx:693`), and the head counted them ("· 1 dropped", `web/src/lib/arcPage.ts` `planCounts`).
- The call, the approve dialog, the phone's foot and When you approve said "<planner> will create N tickets", N being the open steps (`web/src/pages/arcs/ArcActions.tsx:155`, `:226`, `:240`, `:283`, `:420`); Size counted open steps as tickets (`ArcPage.tsx:1085`).
- The same false line stood in two more places: the focus's Later lane, "Once you approve, plan-1 will create 3 tickets." (`web/src/lib/arcs.ts:227-229` `planLine`, from `pages/arcs/data.ts:61-66`, item.list's open total), and the Needs me row, "plan-1 will create 3 tickets" (`web/src/lib/arcNeeds.ts:49-51` `planRowWords`, `pages/needs/rows.tsx:365`, `:389`).

## The plan
- Every phase lists and numbers the live steps only. The dropped steps are one closed group after the plan, "Dropped steps (N)": each step with "Dropped: <reason>", who dropped it and when, and the tickets still on it. The plan's head counts no dropped step. Checking and Done keep their "Leftovers, settled" panel (design `arc-checking.html`), with no second group.
- In shaping and plan review each live step lists the tickets made from it, as Building does; those made from no step and those on a dropped step show under Added after the plan and On a dropped step.
- One count everywhere (R114): every ticket under the arc that is no arc. The plan note, the call, the dialog, the foot, When you approve, Size, the Building head, the Later lane and the Needs me row use it, with the live steps that have none.

## Verification standard
- Each behaviour has a test that is red without it: e2e 214 (new), 150 and 155 against a build of the base, and against a build of adaf6b79 (this batch before the two rulings); the Vitest additions against the base's code.
- With the change: whole Vitest and typecheck; e2e 214, 154, 164, 150, 155, 165, 201, 205, 209, 200 and 163 on desktop and phone, SQLite, one worker; 214 on PostgreSQL too.

## The change
- `web/src/lib/arcPage.ts`: `planGroups` returns the live steps only, and the dropped ones apart (`gone`), each with the tickets still made from it. `planCounts` counts live steps only. `planTally` counts every ticket under the arc (on a live step, added, or on a dropped step), the live steps, and those with none. `noneWords` ("1 of 2 steps has none", "its step has none", "none of its 3 steps has one"), `planWordParts` ("3 tickets", " under PA-3, 1 of 2 steps has none"; with none, "2 steps", ", no ticket yet") and `plannedWords` ("Planned by plan-1: 3 tickets, 1 of 2 steps has none") say it.
- `web/src/pages/arcs/ArcPage.tsx`: shaping and plan review list each step's tickets, then Added after the plan and On a dropped step, then the closed Dropped steps group (`arc-dropped-steps`; rows `arc-dropped-step`, `arc-drop-reason`, `arc-step-settled`, `arc-dropped-tickets`); Building shows the same group after its lists. The plan note says "Tickets under this plan wait until you approve it." when any ticket exists, else "No ticket yet: plan-1 opens one for each piece of a step." Size counts the tickets under the arc.
- `web/src/pages/arcs/ArcActions.tsx`: the call says "Waiting for your approval: 3 tickets under PA-3, 1 of 2 steps has none" (or "3 steps, no ticket yet", and then still "No ticket exists yet."); the dialog and When you approve say "The 3 tickets under PA-3 can be started; 1 of 2 steps has none yet."; the phone's foot "3 tickets, then Later". With no ticket they say "No ticket is under PA-3 yet: plan-1 opens one for each piece of a step."
- `web/src/pages/arcs/data.ts`: `readPlanTally` reads item.list (state all, each step's `made_count`) and the arc's children (ticket.list by parent, leaving out arcs) for the Later lane; `web/src/pages/Arcs.tsx` and `web/src/pages/needs/rows.tsx` say `plannedWords`. `planLine` and `planRowWords` are gone. The Arcs list's "N planned" counts the live steps.
- Tests: `web/src/lib/arcPage.test.ts` (planGroups apart and counted nowhere; planTally with tickets off-step and on a dropped step; the words), `arcs.test.ts` and `arcNeeds.test.ts` (the removed functions' cases); e2e 214 (new), and 150, 154 and 155 changed.
- The arc-step-tickets design (its fix that can ship first) drew the call as "10 tickets under 6 steps". With one count for every ticket under the arc, that is false once a ticket is made from no step or sits on a dropped step, so the call says "under PA-3" and how many of the steps have none.

## Commits
| Commit | What |
|---|---|
| adaf6b79 | arc page: each step's tickets in shaping and plan review, words that say only what is true, and dropped steps apart, closed and counted nowhere |
| 2aa19ee2 | arc plan: one count everywhere, every ticket under the arc; the Later lane and Needs me say the tickets that exist and the steps with none; spec 154 opens Dropped steps |
| d75a7d1a | e2e 154: a dropped step with no ticket says so under Dropped steps |

## Checks
- Red, the batch's Vitest files against the base's code (0f59cd4c): 3 of 59 failed, the three changed or new planGroups and planTally cases (`red-unit-base.log`).
- Red, e2e against a build of the base, desktop: 4 failed, 4 passed (`red-e2e.pw.log`). 214's first test failed at its first ticket under a step (none listed); its second at the plan note ("No ticket exists yet. plan-1 creates them once you approve the plan."); 150:77 received "Once you approve, plan-1 will create 3 tickets."; 155:46 received "plan-1 will create 3 tickets".
- Red, e2e against a build of adaf6b79, desktop: 4 failed, 4 passed (`red-adaf.pw.log`). 214:62 received "2 tickets under 2 steps" with three tickets under the arc; 214:114, a ticket made from no step, received "1 step, no ticket yet" and "No ticket exists yet." while the note and Size counted it; 150:77 and 155:46 as at the base.
- Whole Vitest, `--maxWorkers=2`: 194 files, 1,741 tests passed; typecheck (both configs) clean (`green-unit.*`).
- e2e on SQLite, desktop and phone, one worker: 214, 154, 164, 150, 155, 165, 201, 205, 209 (its four specs), 200 and 163, 69 tests. The first run failed 154's dropped-step case on both projects, which expected the settled line without "No ticket was made from it." (true, and now expected; d75a7d1a); 154 again, 18 passed (`green-e2e.pw.log`, `green-154.pw.log`). Then all eleven again at d75a7d1a: 69 passed, none failed (`green-e2e2.pw.log`): 150 8, 154 18, 155 4, 163 6, 164 4, 165 2, 200 4, 201 2, 205 5, 209 12, 214 4.
- e2e 214 on PostgreSQL 17 (`scripts/with-postgres.sh`), desktop and phone: 4 passed (`pg-214.pw.log`).
- Logs, in the lane's work folder.

## Pictures
Today (a build at 0f59cd4c) and Built, at 1280 and 390, in the lead's view, Graphite dark, each change outlined in a bright box with a plain label; in the lane's work folder, `shots/` with `INDEX.md`:
- plan review, four steps, three tickets made from steps 1 and 2 and one on step 4, dropped: Today says "plan-1 will create 3 tickets" and shows none; Built lists each step's tickets, says "4 tickets under PA-26, 1 of 3 steps has none", keeps step 4 in Dropped steps (1), closed, and Size says 4;
- the same arc approved: Today numbers the dropped step 4 among the live and heads "· 1 dropped"; Built numbers three steps, heads "0 of 3 steps done · 4 tickets", and the opened group says why step 4 was dropped, who dropped it when, and that PA-30 is still on it.

## Install

Installed with hotfix-batches 38c, 38d and 39b (candidate-39) as 94e0790a at 2026-11-14 08:54. The full check passed at 0f59cd4c and f96da5db, in candidate-39 runs 1 to 5: race tests on both engines, the API suite, fuzz, the guard check at four jobs (2,323 lines), 1,295 browser tests on SQLite and 1,295 on PostgreSQL, the screens (228), 21 demos, the soak on each engine and the names check. Load failures each passed alone: the guard check's slow-request line and e2e 198's request count, which sits at its limit. Two tests needed fixing:
- e2e 44 read the approval's config.changed from one page of config events, which the 16 KB page limit now cuts off before it; it reads the event by its seq (4fedfd19).
- The polish screens held the answer behind "1 new entry" with the pointer, which the answered-question bar moves off the timeline; they hold it with the focus in the composer (7671667d).

It was rehearsed on a copy of live data (migration 11701 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
