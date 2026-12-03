# Hotfix batch 26: an arc saved as an idea can be shaped and placed from the web (R347, BAT-124)

Product-wide (R147): every operator's arc pages, Arcs and Change focus. Web only; no server change.

Recorded Mon  9 Nov 2026 00:02:36 GMT.

## Premise

The owner, in a workspace where an agent filed several arcs: "they're all in 'Idea' and I can't find any where to change them and bring them to the focus or start them." Confirmed on 27a95236:

- `web/src/pages/ticket/TicketHeader.tsx:105-118`: an arc's head has Edit brief and the … menu (copy link, snapshot) only.
- `web/src/lib/arcActions.ts:52-57`: the arc's actions are empty before the first approval, so ArcCall drew nothing in Idea.
- `web/src/pages/Arcs.tsx:309-325`: agents' ideas were a paragraph of links; Later rows were whole-row links with no actions.
- `web/src/pages/arcs/FocusChange.tsx:612-625`: agents' ideas were plain text, "Shape one first to rank it."; Later rows had the Move menu (`:242`).
- `web/src/pages/arcs/NewArc.tsx:151-156`: the only Shape this, its move found as R233 says; `:192-200` sent it through `POST /v1/tickets/{key}/transition`. The move is human-only, so no agent or CLI session can make it.

## What landed

- **One finder** (`lib/arcActions.ts`): `shapeMove` (the human-only move with no reason to a state still open) and `dropMove` (the human-only move asking a reason, to a closed state), both found by the move's shape, not its order. New arc uses `shapeMove`.
- **The idea's call** (`pages/arcs/ArcActions.tsx`, IdeaCall): in the workflow's first state, "An idea", the line "Shape this hands it to a planner, who shapes it into a plan for approval. Drop… closes it and asks why.", Drop… (asks Why?, toasts "<KEY> is dropped.") and Shape this (primary, the Handoff icon). At the arcs permission's edit level only; below it: "Shape this needs the arcs permission at edit level; someone at edit sends it to a planner from here." Phone: the call box keeps its first line, "Shape this hands it to a planner, who shapes it into a plan for approval.", and a pinned foot, "Shape this idea?", holds the two buttons, as plan-review-phone.html keeps a line in its box and pins its buttons (R354).
- **Shape this in the lists** (`pages/arcs/ShapeThis.tsx`): `useShapeMove` (a member, not a viewer, at edit level; the arc in the first state) and `useShapeThis` (reads the arc's version when the row has none, sends the move, invalidates the arcs and the focus, toasts "<KEY> waits for a planner." or "Shape this was refused for <KEY>: <problem>"; refused or not, the arcs and the focus are read again, and the arc page reloads).
- **Arcs**: each agent's idea is a row of its own under the head line "N ideas from agents. They stay out of Needs me and fold away after 30 days untouched.", with Shape this; an idea of the person's own in Later has Shape this under "Not sent to shape". A row with an action is a div with its title link stretched over the row (a button cannot sit inside a link), so the whole row still opens the arc. Phone: each idea's Shape this sits on its own line under its title.
- **Change focus**: each agent's idea is a row with Shape this and the Later rows' … Move menu (Move to Now, Move to Next, Pause…), under "Move one up to rank it, or shape it first."; an idea in Later has Shape this in place of "Not sent to shape". Shape this acts at once, apart from the draft, and the draft is kept. Phone: Shape this and … sit under each title; the menu opens under its button.
- **Server**: none. A person at edit level shapes an agent's idea (154's and 150's R347 tests), and focus.change places an agent's idea in Now (151's R347 test saves it).

### Deviations, accepted by the coordinator

- The toast is "<KEY> waits for a planner.": New arc's "is filed and" is dropped, as the arc already exists.
- Drop… sits in the idea's call, as R347 says; `docs/design/arcs/arc-steps-compare.html:1186` puts it in the More menu.
- On Arcs, a row with Shape this is a block with its title link stretched over it, not a whole-row link as arcs.html draws.
- Shape this from a list reads the arc first: the server refuses a transition with no expected_version ("The update carries no expected_version"), though the schema marks it optional. That mismatch goes to the coordinator as a card.

### The coordinator's fixes

- **Change focus with unsaved moves.** The draft was already kept on f395577f: FocusEditor holds its draft and base in state, and a read of the focus does not reset them. 151's R347 test now moves the agent's idea to Now first, then shapes the other, and checks the move is still in Now and in the draft kept in the browser. Its red run is mutant M5.
- **The arc rows on Arcs.** 150's R347 test clicks an acted row's corner, then its key (not its title), and each opens the arc. Its red run is mutant M6.
- **Stale strings.** "Shape one first to rank it." and the "ideas from agents:" sentence are in no spec or Vitest file (`grep -rn` over `web/e2e` and `web/src`). The design pages still draw them; the pictures name it.

## Tests and their red runs

| Test | Red | Grade |
|---|---|---|
| Vitest `lib/arcActions.test.ts`, shapeMove and dropMove (3 tests) | before the lib change: 3 failed, 7 passed (lane 1) | keep |
| 154 "an idea (R347)": the call, Shape this to To shape, Drop… asking why, below edit who can and no buttons | base UI: failed at :376 (no `arc-call`), desktop and phone | keep |
| 150 "ideas (R347)": an agent's idea and lead's own each shaped from Arcs; an acted row opens from its corner and its key | base UI: failed at :175 (no `arc-idea`), desktop and phone; the row-body lines by M6 | keep |
| 151 "ideas (R347)": Move to Now on an agent's idea, Shape this keeps the draft, Save writes it into Now | base UI: failed at :202 (no `fc-idea`), desktop and phone; the kept-draft lines by M5 | keep |
| 150 "refused": at propose, the idea in Later has no Shape this | M1 (on the base UI there is no Shape this, so the line holds there) | keep, merged into the levels test |

The base-UI run: 27a95236's `web/src` built into a binary, the specs at 1e81302a, `-g R347` on 150, 151 and 154, desktop and phone: 6 failed, 0 passed. It fails at each test's first count, before the coordinator's lines; those lines' red runs are the mutants.

## Mutants

Each applied by exact replacement, run, restored, and the restore proved with `cmp` against the commit.

| Mutant | Killer |
|---|---|
| M1, Shape this shown below edit in the lists: `useShapeMove` without its edit test | 150 "refused" :139, `arc-shape` count 1 at propose |
| M2, Shape this shown below edit in the call: IdeaCall's `may` without the edit level | 154 "an idea (R347)" :403, the call's line is the edit-level one |
| M3, agents' ideas without actions: no Shape this or Move menu in either list | 150 "ideas (R347)" :192 and 151 "ideas (R347)" :22 (no button to click) |
| M4, Shape this sending the first human move out of Idea: `shapeMove` picks any | Vitest "is found by the move's shape, not by its order" (a Drop listed first went out), and "none where the workflow has no such move" |
| M5, Shape this on Change focus resets the draft: the draft read again from the focus whenever it is read | 151 "ideas (R347)" :209: the reset drops the idea's move to Now, so it is back among the agents' ideas (1, not 0) |
| M6, an acted row opens only from its title: no stretched link | 150 "ideas (R347)" :186, the corner click stays on Arcs |

M1 needed 150's new line: 154's below-edit part checks the call, which IdeaCall's `may` decides (M2); the list's Shape this, which `useShapeMove` decides, is not on the arc page. Change focus calls the same hook and has no below-edit line of its own.

## Checks

On the batch's head, each gated on the load.

- Web typecheck: clean.
- Vitest, `--maxWorkers=2`: 148 files, 1,310 tests passed.
- `npm run build`: clean, check-bundle within limits. Guard-check: 188 cases as expected.
- Playwright on 150 to 159, 163 and p01, desktop and phone, `--workers=2`, against a `CGO_ENABLED=0` binary of this UI: 95 passed, 1 failed once. The failure was 154's "building: the steps" on the phone, its child ticket's head not visible within 5 seconds (:203, not an R347 test); `--repeat-each 3` on both projects: 6 passed.
- WebKit at 1280 through a scratch config (deleted) that runs every test in 150, 151 and 154 but the phone's (the standard WebKit project runs only `@webkit` cases): 11 passed, the three R347 tests among them; 3 failed, each `toBeFocused` after a dialog closes (151 :115, 154 :33, 154 :298). The same three fail at the same lines against a binary of 27a95236's UI: they were failing before this batch, likely WebKit's focus behaviour (as look-step-results T1).

## Pictures

Lead's view, the owner's, at edit level; Project A; Slate light and Graphite dark; 1280×800 and 390×844. Before: 27a95236's UI; after: this batch's. Each beside the nearest design page in the same look. Kept with the batch's scratch, not committed.

- **The idea's page** (beside plan-review.html and plan-review-phone.html; no design page draws an idea): before, the head's Edit brief and … and no call; after, the idea's call with Drop… and Shape this, pinned at the foot on a phone. Differences: the words, icon and buttons are the idea's, not a plan's (R347 gives the idea its own call); no When you approve block and no plan (an idea has none); on a phone the + floats over the content above the foot, before and after alike (not this card's).
- **Arcs, Later** (beside arcs.html): before, the agents' ideas one sentence of links; after, a row each with Shape this, and Shape this on lead's own idea. Differences: the design has no actions (R347 adds them); the ideas line's icon is a document, the design's a light bulb, and the design's own idea carries a line on when it folds away, both the same before (not this card's).
- **Change focus, an idea's Move menu open** (beside focus-change.html): before, "Shape one first to rank it." as text; after, Shape this and the … menu (Move to Now, Move to Next, Pause…) on each idea. Differences: the design says "Drag one up to rank it" with no actions (R347; ranking is by the Move menu); on a phone the design pins the changes and Save at the foot, where the app keeps Save in Before you save under the +, the same before (not this card's).

## Commits

| Commit | What |
|---|---|
| 89766b98 | One finder for an idea's Shape this and Drop…, found by the move's shape; New arc uses it; Vitest |
| f395577f | The idea's call on its page; Shape this and the Later rows' Move menu for agents' ideas on Arcs and Change focus; specs 150, 151 and 154 |
| 1e81302a | Change focus keeps a draft's move through Shape this; an acted Arcs row opens the arc from its body |
| 4141b55f | On Arcs, a member below edit sees no Shape this on an idea in Later |
| 01a35c92 | The record |
| c258f8c0 | Review: a refused Shape this reads the lists and the arc again and says it was refused for the arc; 150 and 151 find the lists' buttons by the names a screen reader hears; 151 checks the refusal and an idea in Now |
| 48598f7f, 0435ff93 | The review |
| 422eed0a | Fold (R354): on a phone the idea's call keeps its first line in the box, and the foot keeps its question over the buttons; 154's R347 test reads the line above the pinned foot |
| this commit | The fold's record |

## Review

Reviewed Mon  9 Nov 2026 00:29:27 GMT on the batch's head (01a35c92), base 27a95236. Verdict: **merge**, with the item below applied and the follow-ups carded.

**Direction.** The build fits R347's three bullets: the idea's call on its page, the Later rows' actions on agents' ideas, and Shape this on a person's own idea in Later. One reading to note: on Arcs a Later row has no Move menu, so an agent's idea there gets Shape this only; the Move menu is Change focus's, as the build brief said ("whatever a Later row offers on that page"). Pictures: read at full size, the Slate light idea page and Arcs at 1280 and Graphite dark Change focus at 1280; as montages, the idea page in both looks at 1280 and Graphite dark at 390, and Arcs and Change focus in Slate light at 390. The idea's call reads as plan review's call there; on Arcs and Change focus the ideas stay a quiet list with one button each (two on Change focus). The other pictures were not looked at; they share the same call and button components (INFERRED).

**Findings.**

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | medium | A refused Shape this in a list (someone else shaped the idea a moment ago) left the list as it was, with the stale row and its Shape this, and toasted "<KEY> stays an idea.", untrue once it is in To shape. The arc page reloaded only on success. VERIFIED by a probe against the lane's binary: after the refusal, Change focus still listed 3 ideas, the shaped one among them. | Applied at c258f8c0: the refusal also reads the arcs and the focus again, the page reloads either way, and the toast reads "Shape this was refused for <KEY>: <problem>". Red: 151's new lines on the lane's binary (the words), and the probe (the stale list). |
| 2 | low | No test held the list buttons' screen-reader names ("Shape this: <KEY>", "Move <KEY>"); axe passes a button whose name drops the key. | Applied at c258f8c0: 150 and 151 press each by its role name. Killer of mutant R2. |
| 3 | low | No test held that an idea placed in Now keeps its call. VERIFIED by the probe: it does. | Applied at c258f8c0: 151's R347 test opens the idea it saved into Now and reads `data-call="idea"`. |
| 4 | low, follow-up | Focus falls to the page after Shape this on the arc page and after Drop… succeeds, as the button leaves with the call. Drop…'s Cancel returns focus to Drop… (VERIFIED by the probe). The other calls (Approve plan, Send back…) have no focus handling either (INFERRED: `ArcActions.tsx` moves focus nowhere), so it is one card for every call: focus the state line or the next call after a move. | Card |
| 5 | low, follow-up | The server's refusal names state ids: "PA-7 cannot move from to-shape to to-shape. Move PA-7 to one of the allowed states." The web shows it as the house shows any problem. | Card (server words) |
| 6 | low, judgement | On a phone the idea's call box holds only "An idea"; its line is dropped, and Shape this's meaning sits in the pinned foot ("<KEY> goes to To shape, for a planner"), while plan-review-phone.html keeps a line in its box. Not changed: a layout call for the owner's review of the pictures. | Coordinator |
| 7 | info | 154's Drop… test does not read the reason back from the arc; the server's requires_reason guard refuses a drop with none, so mutant R1 is still killed. Neither list test reads the ideas' head line words. | None |

**Behaviour** (probe, desktop and phone, against the lane's binary, not committed):
- A double press on the page's Shape this: one success toast, no refusal, the arc in To shape (VERIFIED). Button ignores clicks while busy.
- An agent's idea folds after 30 days untouched as before: `web/src/lib/arcs.ts` is unchanged by the batch (`git diff --stat` empty) and its Vitest covers the fold (VERIFIED, not rerun).
- The phone's pinned foot: scrolled to the end, the page's last content ends at 695 px and the foot starts at 721 px; the foot is 123 px tall under the body's 124 px padding (VERIFIED).
- 44-pixel targets on a phone: Change focus's Shape this 105×44 and Move 44×44 (VERIFIED); Arcs' Shape this is the same small button (INFERRED).

**Mutants** (applied by exact replacement, run against a rebuilt UI, restored, `cmp` against the commit: all equal):

| Mutant | Killer |
|---|---|
| R1, Drop… sends no reason (the dialog asks, the body leaves it out) | 154 "an idea (R347)" :394, "<KEY> is dropped." never shows (the server refuses), desktop and phone |
| R2, the list's Shape this names no arc (no aria-label) | 150 "ideas (R347)" :193 and 151 "ideas (R347)" :211, the button by its name, desktop and phone |
| R3, the lists not read again after Shape this | 151 "ideas (R347)" :213, the shaped idea still listed, desktop and phone. 150 and 154 survive it: Arcs reads its live feed and the page reloads, so they cannot tell |

**Checks** (each gated on the load):
- Web typecheck: clean. Vitest `lib/arcActions.test.ts`: 10 passed.
- Playwright on 150, 151 and 154, desktop and phone, against a binary rebuilt with this UI: 150 and 154, 18 passed; 151 (its final form), 10 passed. The first run caught 151's phone order (a refusal's error toast stays and hides the next toast on a phone), fixed by moving the refusal to the test's end.
- Reconciled, not rerun: the lane's full Vitest (1,310), build, guard-check, Playwright 150 to 159, 163 and p01 (95 and 1 flake), WebKit (3 failures that fail the same on the base) and the base-UI red runs.
- No pictures: the applied item changes no layout; only a refusal toast's words.

## Fold (R354)

Folded Mon  9 Nov 2026 00:49:47 GMT on 0435ff93. R354: on a phone, the idea's call keeps its one line in the box, as plan-review-phone.html keeps one, with the buttons still pinned at the foot.

- **The call** (`pages/arcs/ArcActions.tsx`, IdeaCall): on a phone the box keeps its first line, "Shape this hands it to a planner, who shapes it into a plan for approval.", as plan review's call keeps its first line there; Drop…'s sentence shows on a desktop. The foot keeps "Shape this idea?" over Drop… and Shape this. Its own line, "<KEY> goes to To shape, for a planner", is taken out, as it said what the box now says. With no Shape this move, the box keeps Drop…'s sentence and the foot asks "Drop this idea?".
- **Test** (keep): 154's R347 test on the phone reads the line in the call box, the foot's question alone, the line above the pinned foot, and the foot at the screen's foot. Red on 0435ff93's UI: `:381`, the line not found.
- **Mutant F1**, the line back in the foot only (no line in the box on a phone; the foot's line restored): killed by 154 "an idea (R347)" `:381` on the phone; the desktop run passes, as it should. Restored, `cmp` equal to the commit; the UI and binary rebuilt from the commit after it.
- **Pictures**: lead's view, the owner's, of an agent's idea (PA-24) in Project A at 390×844, Slate light and Graphite dark, before, after and plan-review-phone.html side by side; kept with the batch's scratch, not committed. Before: the box holds "An idea" alone, and the foot "Shape this idea?" / "PA-24 goes to To shape, for a planner". After: the box holds "An idea" and its line; the foot "Shape this idea?" over the two buttons. Differences from the design: the idea's line wraps to two lines, where the design's "No ticket exists yet." is one; the design's foot carries a second line (what Approve asks) and the idea's foot its question only (R354); the + floats over the content above the foot, before and after alike (not this card's).
- **The foot keeps where the arc goes** (coordinator, Mon  9 Nov 2026 00:53:15 GMT): plan-review-phone.html's foot holds its question and a line under it, so the foot's "<KEY> goes to To shape, for a planner" is back under "Shape this idea?". The box keeps the call's first line. 154's phone assertion reads the question and that line; on the fold's UI the foot held the question alone, so it fails there. Playwright 154, desktop and phone, against a binary rebuilt with the UI: 10 passed.
- **Checks** (each gated on the load): web typecheck clean. Vitest: no Vitest file imports `ArcActions.tsx`, so none covers the touched files and none ran. Playwright 154, desktop and phone, against a binary rebuilt with this UI: 10 passed.

## Also: the agent rules' help text (BAT-120's follow-up)

The approval pictures of batch 24 showed the Agent rules panel saying "New workspaces start with two" above the six rules the seed now gives (`pages/AgentRules.tsx`). It now says what they cover: asking a person (a question or a decision, never a note) and writing a decision (its question, its context, each option's own pictures and a recommendation). No test held the old words (grep of web/src and web/e2e); the web typecheck is clean.
