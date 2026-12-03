# Hotfix batch 29, a plan step's detail

BAT-143 part 1 (the owner's BAT-D83: option A, a "Details" toggle on the step) and BAT-145 (a ticket made from a step names it in words). Server and web. Product-wide (R147): every operator's arcs get it.

## Premise note

Confirmed against the code at 3ebe0006 before any change:

1. internal/api/item.go:28-29: an item.list row's budget is 360 bytes (`ItemRowMax`); `ItemView` (144-166) and `ItemRow` (196-206) carry no detail. internal/store/migrations/08000_item.sql:14-41: the item table has no detail column; the newest migration was 11400.
2. internal/item/handlers.go:155 and 524-527: the plain-step warnings (R367) run on text and done_when only; handlers.go:627 `Row` cuts a row to its budget.
3. internal/api/decision.go:83-85: the house cap for Markdown context is 4,096 bytes of UTF-8, counted by the server (internal/decision/raise.go:272, 413 too_large), while the schema's maxLength counts characters.
4. internal/workflow/config.go:109 (new workspaces' agent rules), internal/api/register.go:696 (item.add's summary) and internal/api/item.go:51 (the text's doc) carry R367's sentence.
5. web/src/pages/arcs/ArcPage.tsx:532-551: the plan in shaping and plan review has no step edit and no detail; 567-620 the plan in building and after. web/src/ui/Fold.tsx folds at six lines only (Fold.module.css:3-5).
6. web/src/pages/ticket/SidePanels.tsx:225: the Details panel shows fields.from_item as "From item" and the raw item id.
7. web/src/pages/ticket/AddDialogs.tsx:236: `EditItemDialog` has Item, Owner and Done when.
8. The CLI is generic over the schema (`baton ops`, `baton call`), so the schema carries `detail` to it.

Verification standard: each behaviour has a test that was red without it and green with it; Go on SQLite and PostgreSQL together; the web against a binary built from this tree, and the red runs against a binary built from 3ebe0006.

## The changes

- **Server (3984e4e0).** Migration 11500 adds `item.detail`. item.add and item.update (`fields.detail`, an empty string clears it) set it, Markdown of at most 4,096 bytes counted in bytes (413 too_large under `detail` or `fields.detail`; guard `item_detail_cap`); item.get returns it whole; an item.list row carries only `has_detail`, inside the 360-byte budget. No plain-step warning reads it. It travels in item.added and item.updated, the replay check rebuilds it, item.settle's move keeps it, and redaction can reach it. The agent rules, item.add's summary and the text's doc say technical notes (file names, flags, code and approach) go in the step's detail and the ticket made from the step; item_code_words says so too. api/openapi.json and web/src/api/schema.d.ts regenerated.
- **Web (9159cf55).** On the arc page, in every phase, a step whose row has `has_detail` ends its Done when with "Details" and a chevron: a button with aria-expanded and aria-controls, named "Details of step n". It opens the detail beneath the step, a region labelled "Details of step n", read with item.get through `wholeItem`, which keeps the read by item and version; the house Markdown in the house Fold given 12 lines, then Show all. Closed by default. "Expand all" (then "Collapse all") sits before the plan head's words, outside `arc-plan-head`, only when two or more steps have a detail. In shaping and plan review a person at the arcs permission's edit level has a "..." on each step, whose "Edit the step…" opens the house Edit the item dialog as "Edit the step": Step, Done when, and Detail (optional) folded, the house Markdown editor inside; it saves with item.update at the version it read. The ticket made from a step shows "From the plan" under its Goal: the arc and "step n of m", the step's words, its Done when and Details, folded; its Details panel reads "From the plan: PA-7, step 2: <its words>", linking to the arc's plan (`/t/PA-7#plan`), never the item's id.

## Side by side

The built pictures were taken from this tree's binary by a scratch Playwright spec (not committed) that builds the design's world (Project A, PA-7 "Customers can split a refund across cards" in Plan review, five steps, steps 1, 2 and 4 with a detail) and clicks the product's own controls. Every picture is lead's view (an admin, the owner's view), Slate light at 1280x800 unless named 390 (a phone) or dark (Graphite dark), under the design's own file names: 1280-a-closed, 1280-a-open-mid, 1280-a-open-long, 1280-a-open-long-all, 1280-a-expanded-all, 1280-a-dark-open, 390-a-closed, 390-a-open, 1280-a-edit, 1280-a-edit-open, 1280-a-ticket, 1280-a-ticket-open.

- The plan: "Details" with its chevron ends the Done when line of steps 1, 2 and 4 at the drawn size and weight; the open detail sits indented under its step behind the drawn rule, cut at 12 lines with the fade and Show all, its heading and list as drawn; "Expand all" sits before "5 items" in the head. Matches.
- One addition the pictures do not draw: the "..." at the right end of each step's line for a person at edit level in shaping and plan review, which the brief asks for; the drawn dialog is what it opens.
- The step's edit: "Edit the step", Step, Done when with its hint, "Detail (optional)" folded, then opened on the house Markdown editor; Cancel and "Save the step". The hint sits under the editor (the editor's own hint place) where the drawing puts it above. Otherwise matches.
- The ticket: "From the plan" under the Goal, "PA-7 · step 2 of 5", the step, Done when and Details; opened, the detail at its 12-line cap. The Details panel reads "From the plan" and "PA-7, step 2: Each part goes back to the card it came from", where the drawing still showed the raw id (BAT-145). Matches.

## Checks

Both engines means one run under scripts/with-postgres.sh (PostgreSQL 17), SQLite and PostgreSQL subtests together, -timeout 40m.

- Red, server: TestItemDetail on SQLite before the server change: item.get's detail empty, has_detail absent, a 4,097-byte detail stored with 201.
- Red, web units: FromPlan.test.tsx against 3ebe0006's Fold.tsx and AddDialogs.tsx: 2 of 3 failed (itemChanges sent no detail; Fold drew no --fold-lines).
- Red, browser: 164-step-detail.spec.ts on the desktop against a binary built from 3ebe0006: both tests failed (item.add refuses detail, 400 validation_failed; the base has no detail to show).
- Go, both engines: internal/item, internal/ticket, internal/api, internal/redact, internal/workflow, internal/store and its migrations, internal/identity, internal/workspace, internal/cli, internal/app (TestImportGraph) and tools/openapi, all ok. gofmt clean; go vet ./... clean; scripts/gen-api.sh; scripts/check-api-drift.sh: no drift, 180 operations.
- guard-check ./internal/item, both engines: every one of 54 cases as expected; item_detail_cap fails TestItemDetail on SQLite and PostgreSQL; 87 tests pass with every guard on, none skipped on PostgreSQL.
- Web: typecheck clean; npm run build and a binary (go build ./cmd/baton) from it.
- Vitest, full, --maxWorkers=2: 1,438 passed and 1 failed: markdownFields.test.ts, since the schema's new Markdown fields were not in MARKDOWN_FIELDS. Fixed: item.add detail (no form) and item.update fields.detail (the step's edit, its editor carrying the apiField), and 41-editor-fields.spec.ts now fills the step's Detail and reads it back.
- Playwright, --workers=1, this tree's binary: 150 to 159 and 115-item-edit on desktop, phone and webkit: 101 passed, 4 skipped. 164-step-detail first run: the ticket test passed on desktop and phone; the toggle test failed at the Detail's textarea (the test's locator) and on webkit at Shift+Tab (WebKit's Tab skips buttons); both fixed in the spec.
- After the fixes: Vitest, full, --maxWorkers=2: 1,439 passed. A new build and binary; 164-step-detail on desktop, phone and webkit: 5 passed (the toggle's test on webkit). 41-editor-fields on the desktop: first red on its own set-up (the arcs world's child moves met the spec's required fields), fixed to add only the planner; then 1 passed.
- Tests graded: TestItemDetail keep; FromPlan.test.tsx keep; 164-step-detail.spec.ts keep (both tests); the step's Detail in 41-editor-fields.spec.ts keep.

## Review

Round 1, 2026-11-10, an adversarial review of c8caa2c3 against its base 3ebe0006.

**Direction fit.** Option A, side by side with the design's drawings (the open step, the ticket opened and the step's edit opened): "Details" ends the Done when, the detail opens beneath its step at 12 lines with Show all, Expand all sits before the head's count, the ticket shows "From the plan" under its Goal and names the step in words. The "..." on each step is the brief's addition. R375: the detail is read once by item and version. R378's principle for a held arc holds for its steps: a person at edit level edits a step while an agent holds the ticket (the probe below).

**Findings.**

| Severity | Finding | Evidence | Fix |
|---|---|---|---|
| should, applied at aa52473f | The API reference did not carry the detail. | docs/phase-1/api-reference.md's item.add, item.update, item.get and item.list rows, the field limits and the item table named no detail. | The detail, its cap, has_detail and the column, in those places. |
| should, applied at fc95c827 | A ticket made from a step later dropped (or moved by item.settle, which drops it here) lost the step's words: useFromStep looked only among the steps not dropped, so its Details panel said "A step of PA-7's plan". | FromPlan.tsx before the change. | stepIn finds the step among every item; a dropped one has no number, and the panel reads "PA-7, a dropped step: <its words>". The summary's From the plan row stays for a live step only. A renumbered step reads its new number: the number is read live, as planGroups (lib/arcPage.ts) numbers the plan. |
| nit | The step's edit measures the detail with its trailing space, which it drops before sending, so 4,096 bytes and a newline are refused in the dialog though they would be saved. | AddDialogs.tsx, detailOver and itemChanges. | Measure the text with its trailing space dropped. |
| nit | The step's edit puts the Detail's hint under the editor, where the drawing has it above (the editor's own hint place). | 1280-a-edit-open, side by side. | None needed unless the coordinator wants the drawn place. |

Checked and sound: the cap at the API and in the editor (maxBytes 4,096; past 4,096 characters the schema refuses with validation_failed before the byte check's 413 too_large, as the API reference says); the detail renders through the house Markdown component and its sanitizer, as every Markdown field does; item.list rows keep within 360 bytes with has_detail (Row measures it with the rest); migration 11500 sits above the release guard's last released, 11400, unpinned until its release.

**Applied, with red runs.** fc95c827: FromPlan.test.tsx's new case failed against HEAD's FromPlan.tsx (1 failed of 4: stepIn missing), then 4 passed; typecheck; npm run build; 164-step-detail on desktop and phone, 4 passed, with this tree's UI in front of the lane's binary. aa52473f is text.

**Mutants** (each restored and proved with cmp against HEAD; both engines in one run under scripts/with-postgres.sh):

| Mutant | Killed by |
|---|---|
| item.update accepts a detail over the cap (updateChecks' detail check off) | TestItemDetail on SQLite and PostgreSQL, detail_test.go:93 (200, want 413) |
| has_detail missing from item.list rows (Row's HasDetail false) | TestItemDetail on SQLite and PostgreSQL, detail_test.go:60 and :72 |

**Probe.** A scratch Go test (not committed), both engines: an agent holds a ticket and adds a step with a detail; a person's item.update of the detail is 200 and item.get returns it; the agent's write at the old version is 409 version_conflict.

**The lane's checks, reconciled.** Go: every package ok, none failed (go1.log). Playwright: 150 to 159 and 115-item-edit on three projects planned 105, 101 passed and 4 skipped (115-item-edit's screens case, two looks on desktop and phone); 164-step-detail 5 passed; 41-editor-fields 1 passed; red runs as recorded (TestItemDetail; 2 of 3 Vitest; both 164 tests on the base). Vitest full 161 files and 1,439 tests.

**Verdict.** Merge, with aa52473f and fc95c827.
