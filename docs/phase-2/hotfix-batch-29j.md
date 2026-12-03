# Hotfix batch 29, who works on an arc's items

BAT-156 (the owner's choice, option A) and BAT-158. Product-wide (R147): every server's arc page draws it, for any operator.

## Premise (checked at 3ebe0006)
- `web/src/pages/arcs/ArcPage.tsx:439-468`: a plan's ticket row (ChildRow) drew its shape, key, title, sub lines, then its state or "Waits on you"; no holder, assignee or lease.
- `ArcPage.tsx:42-55`: useArcChildren read ticket.get for every child and kept neither `assignees` nor `assignee_responsible`.
- `web/src/pages/arcs/data.ts:203-220`: useAgentsNow read the board once; Holding kept the holder's actor and kind, not its host, responsible human or lease. ArcSide and ArcPaused call it as `useAgentsNow(ws, [])`, so the plan shares that read.
- BAT-158: the Stuck line (`ArcPage.tsx:258-275`) and hillReason (`web/src/lib/arcPage.ts:202`) printed `owed_by` raw ("any_human"); childWait (`arcPage.ts:94`) and waitsOnMe (`:77`) counted only `owed_by` equal to the viewer's handle, though an entry's question to any_human asks every person (`web/src/lib/entries.ts:366`).
- The hill is the server's: `internal/ticket/rollup.go:243-244` tested whether a wait holds a person before `approvers()` filled an approval's party (`:262`), so an approval any person may give never counted and the arc read downhill.

## Changes
- **37e5258f, the hill (server).** rollupWaits reads an approval's party before it tests for a person: any_human counts, and each role the approving edges name counts when a person holds it (peopleHold). Guard `arc_approval_on_person`; test TestRollupApprovalWaitsOnAPerson (any_human uphill, a role only agents hold downhill, a role a person holds uphill).
- **0162a2f4, the rows and the words (web).**
  - `lib/arcPage.ts`: owedWords ("any person", "role owner", "you"), owesViewer (the viewer's handle, a role they hold, any person when they may write here), and rowWho, the row's mark and its words. waitsOnMe, childWait and hillReason take them; childWait names the party a wait is owed by.
  - `pages/arcs/data.ts`: Holding keeps the card holder's host, responsible human and lease.
  - `pages/arcs/ArcPage.tsx`: useArcChildren keeps assignees and their responsible humans; ArcPlan reads useAgentsNow (the side panel's read) and, while the arc builds, the members for which assignees are agents; ChildRow draws the mark just left of the state; the strip's count and the Stuck line use the viewer's waits, the Stuck line in words with "you" beside a party the viewer may give.
  - `pages/arcs/RowWho.tsx`, `RowWho.module.css`: the mark. The holder's face and "held · 12 min" beside the lease ring, warning-toned "held · 2 min · not renewing" once renewals stop; the assignees' faces when nobody holds it; "waits on any person" for a wait owed by a party. Its title and accessible name: "Held by plan-1 on box-a, pat’s agent; lease 12 min left", "Assigned to impl-2, lead’s agent; nobody holds it", "Awaiting approval: waits on any person, you included". It sits above the row's stretched link so the hover text shows; on a phone it wraps under the title.
  - The chip is the board card's held chip with its own classes in the arcs folder; batch 29b's heldChip and LeaseRing change in `lib/claims.ts` and `ui/LeaseRing.tsx` are not touched here (for the merge).
  - Guards `ui_arc_any_person`, `ui_arc_row_who`, with their cases in `web/ui-guardcases.txt`.
- **610864dd, R387 (web).** An approval any person may give is for anyone here, never for you, as Needs me reads it (R233):
  - `lib/arcPage.ts`: owesViewer counts a role the viewer holds, and any person, only when they may write here; a viewer-access member is never waited on but by their handle. childWait marks a wait that is the viewer's only as any person's (`anyone`), and rowWho's words say "you included" for a role the viewer may give, never for any person ("Awaiting approval: waits on any person").
  - `pages/arcs/ArcPage.tsx`: WaitsBadge, for a ticket's row and a smaller arc's alike, reads "For anyone here" for such a wait and "Waits on you" for one by handle, a role the viewer may give or a decision that asks them. SmallerArcRow takes the same owesViewer. The Stuck line puts "you" beside a role the viewer may give, never beside "any person". The strip's count and the hill still count the wait (37e5258f stands).
  - Guard cases: the approval words' case now fails with either guard off and is listed under both.
- **The e2e (637b75a4, and 610864dd for R387's words).** `web/e2e/198-arc-row-who.spec.ts` builds the design's world through the API (Gift cards at checkout, Building in Now 1) and checks each row's mark, hover text and accessible name, the strip, the Stuck line and the hill's reason, that the mark is on top of the row's link, and its place at 1280 and on a phone; tagged for WebKit. The board reply is given "not renewing" for one card, as the server sends it two thirds into a lease with no renewal.

## The side-by-side
Lead's view, Graphite dark, the plan panel: the design's 1280-a.png and 390-a.png beside the built rows (lane/shots: pair-1280.png, pair-390.png, pair-1280-webkit.png). Every row matches option A: PA-2's face and "held · 12 min", PA-3's assignee face, PA-4's amber "held · N min · not renewing", PA-5's "waits on any person", each just left of the state; on the phone each wraps under the title. One difference, from BAT-158 and R387: PA-5's state reads "For anyone here" for lead, a person who may give the approval, where the design drew "Awaiting approval".

## Checks
- Go: TestRollupApprovalWaitsOnAPerson red before the change (sqlite: any_human and role:owner read downhill), green after; red again with `BATON_GUARD_OFF=arc_approval_on_person` (guardtest tag). `./internal/ticket`, `./internal/api` and `./internal/workflow` (every package that reads the rollup) passed on SQLite and PostgreSQL with `BATON_REQUIRE_PG=1`, `-timeout 40m` (ticket 553 s), at 610864dd.
- Go guard-check, `./internal/ticket` on both engines: 206 cases, every case as expected, none marked ok*; `arc_approval_on_person` fails TestRollupApprovalWaitsOnAPerson on SQLite and PostgreSQL.
- Vitest at 637b75a4: `src/lib/arcPage.test.ts` 26 passed; with `ui_arc_any_person` off 3 failed, with `ui_arc_row_who` off 4 failed. `src/pages/arcs` and `src/lib`: 84 files, 1,038 tests passed.
- Vitest for R387: the three new or changed cases (any person's wait marked `anyone`, a viewer-access member holding a role never waited on, the approval's words) failed at 637b75a4 (3 of 27), then passed (27 of 27). With `ui_arc_any_person` off 3 fail, with `ui_arc_row_who` off 4 fail, exactly the cases `web/ui-guardcases.txt` lists for each; `src/components/arcPage.test.tsx` and `src/pages/arcs/ArcDecisionsNone.test.tsx` pass with either off. The full suite, `--maxWorkers=2`: 160 files, 1,443 tests passed.
- Typecheck: passed. `npm run build`: passed (check-bundle clean); a binary built from it, at 0162a2f4 and again at 610864dd.
- Playwright 198-arc-row-who: red against a binary built from 3ebe0006 (desktop: PA-2's held mark not found, 198:102); red for R387 against the binary built at 0162a2f4, whose web 637b75a4 kept (desktop, the spec as committed: PA-5's mark named "…, you included", not exactly "Awaiting approval: waits on any person", 198:114); 3 passed at 610864dd (desktop, phone, WebKit), one worker.
- Playwright 150-159 and 163 at 610864dd, desktop and phone, one worker: 97 passed.
- The side-by-side was shot again at 610864dd (lane/shots: pair-1280.png, pair-390.png, pair-1280-webkit.png).

## Review (round 1)

Direction: the work does what BAT-156 (option A) and BAT-158 ask, and what R387 rules. Side by side with the design's 1280-a and 390-a, the rows match option A. Each row shows the holder's face and "held · 12 min", the amber "not renewing" chip, the assignee's face and "waits on any person" just left of the state, and on a phone each wraps under the title. The state reads "For anyone here", never "Waits on you", for an approval any person may give, on the row and on SmallerArcRow. On the Stuck line it reads "any person", with no "you". A role reads "Waits on you" only for a member who holds it and may write. The hill counts an approval any person, or a role a person holds, may give.

Findings:
- nit, for the coordinator: the strip's "N waits on you" still counts an approval any person may give, as R387 rules, while that row reads "For anyone here".
- nit: a wait owed by a viewer-access member's own handle still reads "Waits on you". The server refuses a question to a viewer (internal/entry/append.go), so only a member whose access was lowered after the question reaches it.
- The words "For anyone here" in the state's badge are pinned by e2e 198 alone; the Vitest pins childWait's anyone mark.

Mutant, by the review: the approval any person may give reading "Waits on you" (childWait's anyone mark dropped) is killed by arcPage.test.ts:231 (1 failed, 26 passed); restored and compared with cmp.

No clash with 29h or 29i: this branch changes internal/ticket/rollup.go, not behind.go. Spec 198's number is shared within batch 29, to be renumbered at the merge (R387).

Verdict: merge.
