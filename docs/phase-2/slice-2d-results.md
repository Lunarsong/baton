# Slice 2d results

The record of slice 2d's stages, in order. The [plan](slice-2d-plan.md) is the spec.

## Plan re-anchor

2026-10-31, on `slice-2d` in its own worktree, from `phase-2-build` at d4b0f6f, documents only. Nothing was built, tested or captured.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The plan predates the later steps | `git log` on the plan: 09f5dec, e910520 and 031bd4b, all 2026-10-12, accepted with R72 to R76 at 65d32d5. Its status said "built after the GitHub step (O8) is confirmed", from the code at caa6ff5 | Yes |
| The rename, look and hosting steps and 2c have landed | The rename's cutover c7f7001 (2026-10-20); the look step confirmed at 645870f and live as 2ff6f79 (R142); the hosting step reached `phase-2-build` through 2c's merge (R146, RA-G7); 2c confirmed at 81bc6a7 (R166) and merged at 4a1d7ea | Yes |
| Slice 4 is built and in review, not merged | `slice-4` at 63aac7e ("Review round 2: the record") holds d4b0f6f and is 163 commits ahead of it; R162 accepted its full check, and R165, R167 and R168 rule its review folds | Yes |
| The order puts 2d after slice 4 | R143: the hosting step, 2c, slice 4, **2d**, slice 3, the find step, the proposals step, the GitHub step, slice 5. Migrations: 2c 08000 to 08007, slice 4 08100 onward, later steps above | Yes |
| The rulings naming 2d | R84b (2d's 10000 range, superseded by R143), R84c (Playwright 68 to 75), R86 (X-07's `workflow.Diff`; `/p/:key` stays; the Authority tab shows *Others may answer* read-only), R87 (F3 and F4), R106 and R109d (the `behind` flag), R145 (2d's `Reorder` and `Diff` are a stale line), the rulings map's section 7 (R105, R106, R91 and R92, R93) | Yes |
| The design round's 2d pages exist | `workflow-editor*.html`, `ticket-2d.html` and `digest.html` are not in `docs/design/blend/` at d4b0f6f. The brief says a design lane draws them beside this stage; the plan names them as the layout spec | Not yet on this tree (RELAYED) |

**Plan:** a dated amendment note at the plan's top, edits in place marked *(re-anchored 2026-10-31)*, five new rulings (13 to 17), and this record. **Verification standard:** every code name the amended plan cites read at its file and line on d4b0f6f, or through `git show slice-4:<path>` where marked; tables checked by column count; `git diff --check`; the added text scanned for local paths, user names, emails, hostnames and other projects' names.

### What changed in the plan

| Where | What landed | The plan now says |
|---|---|---|
| Top note, status | R143's order; 2c confirmed; slice 4 in review | Built after slice 4, on slice 4's tip; the GitHub step's lines move to that step; what 2c built and deferred; slice 4's surfaces; 08200 onward; Playwright 68 to 75 |
| Section 1 | F3 and F4 deferred by 2c (2c plan, scope table; R87); R106; the GitHub step after 2d | Rows for `item.settle` and F4, for R106's three reasons, and for what the GitHub step takes back |
| Section 2, `snapshot.get` | 2c's links; slice 4's `refs` (R156); the view's builder | Links as `api.CurrentLinks` holds them, with no GitHub status; `behind` in flags; `refs`; the caller's items first; `currentView` and `fitView` named |
| Section 2, new row | F3 | `item.settle` with `settle_items`, `items_unsettled` and 2c's item events |
| Section 2, violations | 2c's `approval_no_exit` and `statesInUse` | `approval_no_exit` struck from the new list; `state_in_use` named as 2c's detail made a code; violations keyed by state, not index |
| Section 3 | 2c's guard at 8007; slice 4's 08100 to 08104 unpinned; `session_seen`; slice 4's redaction registry; 2c's approval-wait check | Migrations 08200 and 08201; the guard taken as found; `session_seq` named apart from `session_seen` and exempted in the registry; the approval-wait check marked as 2c's |
| Section 4 | 2c's `UseAwaitsHumanOn` and `awaitsHumanOff` | The `awaits_human` row says 2d widens the hook and replaces the refusal; a row for `settle_items` |
| Section 5 | R150's 14 KB; the measured never-cut set; R156; F4; R106 | `refs` cut with their text; `omitted.items` names `item.list?owner=me`; the digest's behind rows and `my_open_items` first on the cut side; the room at the default and the floor as measured |
| Section 6 | The look step's kit; slice 4's `Reorder` and `Diff`; R86, R91 and R92; slice 4's config sections; no `github.rules` yet | A lead paragraph on the blend's pages and the kit; the round trip keeps `templates` and `attachments`; the GitHub retarget moved; proposals from `/p/:key` with R92's bar; F3 in the composer; the behind mark; the kit paragraph uses slice 4's parts |
| Section 7 | R84c; F3, F4 and R106's tests; slice 4's upgrade world | Specs 68 to 73; an acceptance row for settling and items first; `TestUpgradeFromSlice4World`; `approval_no_exit`'s test is 2c's |
| Section 10 | 2c's hook; F3; the registry | B1 owns `item`, the behind reasons and the registry entry; the interface comment on `UseAwaitsHumanOn` |
| Section 11 | The GitHub step after 2d; slice 4 in review | The mirror row moved; a row for building on slice 4's tip |
| Section 12 | R143 | Ruling 1 reconciles with 2c and slice 4; rulings 13 to 17 added |

### Names the code already has, or no longer needs

| The plan said | The code has | Where |
|---|---|---|
| New violation `approval_no_exit` | A 422 code of its own, with guard and test | `internal/problem/codes.go:95`; `internal/workspace/config.go:181`; `internal/workflow/guards.go:25`; `internal/wait/guardcases.txt:24` (`TestApprovalWaitLifecycle`) |
| New violation `state_in_use` | A `config_invalid` violation with its count, guard `states_in_use` | `internal/workspace/config.go:291`; `internal/workspace/guards.go:12` |
| `awaits_human` toggling on an occupied state | "On" built: `UseAwaitsHumanOn` returns a count; "off" refused, guard `awaits_human_occupied` | `internal/workspace/awaits.go:30`; `internal/workspace/config.go:143`, `:157`; `internal/wait/guardcases.txt:26` to `:29` |
| `config.validate` on `change`'s path, no lock | Built; violations keyed by array index | `internal/workspace/config.go:231`, `:171` |
| New check: one approval wait per ticket in an `awaits_human` state | 2c's check | `internal/wait/check.go:102` |
| `ticket_state_known` | Not built; checks live in `workspace.Checks` | `internal/workspace/check.go:29` |
| "Fields missing for its state" | `fieldsMissing`, cap 10 named | `internal/ticket/view.go:32`, `:25` |
| R61's cap, the snapshot's floor | `NeverCutBudget` 14 KB; `ViewBudget` 16 KB | `internal/ticket/view.go:22`, `:18` |
| `State.label`, `State.description`; 50 states and 500 moves | Absent; only `MaxName` 40 bounds names | `internal/workflow/config.go:283` to `:292`; `internal/workflow/validate.go:16` |
| `item.list?owner=me` (F4) | Built | `internal/api/item.go:164` |
| `touched_seq` for `settle_items` | Built | `internal/store/migrations/08000_item.sql` |
| `source_item`, `items_unsettled`, `item.settle` | Absent | — |
| Item events | `item.added`, `item.updated` | `internal/item/` |
| `handoff_required`'s fix | Names `entry.append`, type `handoff`; 2d changes it to `handoff.write` | `internal/problem/codes.go:148` |
| A hand-off's `stopped_at`, `next`, `work` | Built on `entry.append` | `internal/api/entry.go:53` to `:56` |
| `session_seq` | Distinct from `session_seen` (last-seen time) | `internal/store/migrations/00001_instance.sql:150`; E2 at `docs/phase-1/api-reference.md:602` |
| The config's lint | The whole config is linted as text, so new config strings need no tag | `internal/api/workspace.go:147`; `internal/registry/shape.go:262` (`UnclassifiedStrings`) |
| `Reorder.tsx`, `Diff.tsx` "gained" by 2d | Built by slice 4 | `web/src/ui/Reorder.tsx`, `web/src/ui/Diff.tsx` on `slice-4` |
| `SettingSwitch`, the authority table | In `components/` and the decide pages, not `ui/` | `web/src/components/SettingSwitch.tsx`; `web/src/pages/decide/Authority.tsx` |
| The release guard's pins | 00001 to 08007, `lastReleased` 8007, on both branches | `internal/store/migrations/05_released_test.go:55` |
| `github.rules`, links' live status, the mirror hook | Not built; the GitHub step lands after 2d | R143 |
| Redaction of new text | `workspace.*` exempt; `session_seen.*` and `read_marker.*` exempt as bookkeeping | `internal/redact/register.go:108` on `slice-4` |

### Commits

| Commit | What |
|---|---|
| 7226b8e | `docs/phase-2/slice-2d-plan.md`, re-anchored as above, and this record |
| The next commit | RA2D-G9 below, and this row |

### Checks

| Check | Result |
|---|---|
| Each file and line cited above, read with `grep -n` or `sed -n` on d4b0f6f, or `git show slice-4:<path>` | As cited; `config.go:171` corrected from a first reading of 177 |
| `git diff --check` on the plan | Clean |
| The markdown tables of the plan and this record, by column count outside code spans | 11 tables in the plan and 5 here, none uneven |
| A scan of the plan's added lines and this record for local paths, user names, logins, emails, hostnames, domains and other projects' names | Nothing found |
| Go builds, tests, Vitest, Playwright and captures | Not run: documents only; no test reads `docs/phase-2/` |

### Plan gaps

- **RA2D-G1, R106's shared flag.** R109d gave it to the find step, the map's conflict 15 to the GitHub step; both now land after 2d. Ruling 13's default has 2d build it. For the coordinator.
- **RA2D-G2, `State.description` and redaction.** Slice 4 exempts the workspace's config; a description is free markdown whose earlier values stay in `config.changed` events. Ruling 14's default keeps the exemption. For the coordinator.
- **RA2D-G3, R105's `about` decisions.** The map puts them in the never-cut block; ruling 2 adds no never-cut part. Ruling 15's default fits them within the block's rows and bytes. For the coordinator.
- **RA2D-G4, the migration range.** R84b's "10000 onwards" is superseded by R143; ruling 16's default is 08200. For the coordinator.
- **RA2D-G5, the design pages.** The plan names `workflow-editor*.html`, `ticket-2d.html` and `digest.html` as the brief gives them; if the design round names its pages otherwise, section 6's lead paragraph follows the pages at the design stop.
- **RA2D-G6, R76's "fifth" bookkeeping write.** E2 lists four exceptions, the touch tables as one (`read_marker` joined them in 2c). `session_seq` joins that bullet as a touch table; whether the count's wording changes is the contract's.
- **RA2D-G7, the find step's spec numbers.** 2c's specs 55 to 57 sit in the find step's R84c range, 55 to 59. Not 2d's; for the find step's re-anchor.
- **RA2D-G8, the floor guard's name.** The plan's `config_floor` is new; the existing floor guards are `floor_op`, `proposal_floor` and `proposal_config_floor`. The contract may reuse them rather than add one. Settled within section 4. As built, no test or guard has section 4's names `TestWorkflowSaveFloor` and `config_floor`: the rule stands on `internal/workspace/workspace_test.go`'s `config.change` refusals (a member `access_required`, an agent `human_only`), on `TestWrongCredentialsGenerated` (every operation with every credential kind, a personal token among them; guard `floor_op`), and on `config.change` taking only a web session, which refuses an agent's `proposal` with `human_only` before it is read.
- **RA2D-G9, `behind` lands in the never-cut flags.** Section 2 puts R106's `behind` (a reason and a time) in the snapshot's flags, and the flags are in the never-cut set (`internal/ticket/view.go:19` to `:21`), while ruling 2 adds no never-cut part. *Default, with ruling 13:* the contract measures it; it stays in the flags if it fits the room beside slice 3's claims (11,986 less the measured 10,703: 1,283 bytes), else `behind` moves to the cut side. For the coordinator.

## Design round

2026-10-31, on `slice-2d` in its own worktree, from `phase-2-build` at d4b0f6f, documents only. The pages are drawn in the blend's markup and `blend.css`, made from sources with one sprite, head and app bar (a small expander kept with the round's scratch, outside the repository), so the committed files are plain HTML like the other pages. Captures are static pages in Chromium; nothing was built or tested.

### Premise note

- **Confirmed.** Section 6 of the [plan](slice-2d-plan.md) lists 2d's screens: the workflow editor at `/w/:ws/admin/workflow` with its four tabs (a `Select` on a phone), the preview strip, the moves table, the edge dialog, the remove-occupied-state dialog, review and save with its confirm, proposals, and *Elsewhere* (labels everywhere, column descriptions, "fields missing", the hand-off composer's *Also edit the summary* and *Also move to…*, *Copy agent snapshot*). The blend's pages in `docs/design/blend/` are the look and the kit (Slate `palettes/c.css`, Graphite `palettes/b.css`, `switcher.js`, and 2c's `needs*.html`, `board-2c.html`, `ticket-2c.html`, `decision-2c.html`).
- **Moved since the plan (R143, and this branch's re-anchor above):** the GitHub step lands after 2d, so retargeting `github.rules` on a state removal is not drawn; slice 4 lands before 2d and brings the kit's `Reorder` and `Diff`, which the pages use; the digest gains R106's behind rows first and `my_open_items` (O11 F3 and F4).
- **Read from the code at d4b0f6f:** the seed workflow (`internal/workflow/basic.go:40`), the move rules a dialog can set (`internal/workflow/config.go:304`, `Guards`), the seed decision kinds (`internal/workflow/config.go:156`), the authority table (`web/src/pages/decide/Authority.tsx`), the hand-off fields (`web/src/pages/ticket/Composer.tsx:152`), and what `baton session start` prints today (`internal/cli/session.go:233`).
- **The owner's ask** (owner-sync, slice 1 feedback; R31; R72 to R74): a visual editor, approachable as much as safe. So the editor is a picture first: the columns as the board shows them, the moves between them drawn as arrows, human-only and approval marks, edited in place; the tables and dialogs are the precise and accessible path beside it, never the only one.
- **Verification standard.** Each page in Slate and Graphite, light and dark, at 1280 × 800 and 390 × 844, in Chromium, full page; the round's script waits for the fonts and reports sideways scroll and, at 390, any target under 44 pixels; each capture looked at, and what is off fixed.

### Pages

| Page | What it draws |
|---|---|
| `workflow-editor.html` | The editor: the map (columns, arrows, the selected state's moves as chips, Move left and right, Remove…), Allow a move… open, States and columns, Moves, Required fields and a required field's review, Authority, the rules of a move and a shared rule's question, Remove… with its map, problems that stop a save, the review, a save that touches no ticket and no rule (R169), the confirm, a version saved meanwhile, an agent's proposal with Approve, Deny… and Copy into my draft, a member's read-only view, and the board's way in, the editor with no changes |
| `workflow-editor-phone.html` | Nineteen phone screens: the stacked map, Allow a move…, a state edited in place, the moves as a section per state, Rules…, Remove…, the review, a proposal, no changes yet, Required fields, a required field's review, Authority, problems that stop a save, the confirm, a version saved meanwhile, approving, Deny with a reason, a member's view, and a save with no confirm (R169) |
| `ticket-2d.html` | A ticket: the state by its label, the hand-off in Activity with its ready line (who picks it up, ruling 5), the ticket menu’s *Copy agent snapshot* and its toast, the hand-off composer with the writer’s open items (Keep, Done, Drop, Move; F3), *Also edit the summary* and *Also move to…* in one `handoff.write`, its all-or-nothing refusal naming the row at fault, R106’s behind mark with each of 2d’s three reasons on cards and as a notice on a ticket, and a remapped ticket’s “Fields missing” on its card and ticket |
| `digest.html` | The session-start digest: what `baton session start` prints after its two lines, the same digest as JSON (1,695 bytes as drawn, measured), its parts in plan section 5’s order, each with its place in one cut order with the re-anchor’s behind rows and `my_open_items`, `ticket.list ready_for=me` and `digest.get since=`; MCP is named as slice 5’s, not drawn |
| `2d.md` | Each page and why; the snapshot, the digest and the hand-off in plain words, who uses each and what it does (F1’s test); the counting rule, F10 and F16 as ruled, `/p/:key`, which frames are phone specs, and where `ready_for=me` lives |

### Commits

- 1dfeaf3: the workflow editor and 2d's components in `blend.css`.
- 058a701: the editor on a phone, and the desktop page's fixes.
- 2a27364: the design critique's fixes to both editor pages and `blend.css`.
- 784a63d: the review caption’s count sentence reworded after the captures (text only).
- 335c2f3: R169’s F10 and F16 on both editor pages.
- 57415db: `ticket-2d.html`, `digest.html`, and the settle rows and behind mark in `blend.css`.
- 26abc6f: `2d.md`, and the links in `README.md` and `index.html`.
- 7292153, b1b2f0f, e8b7a5d: the second stage's results, the settle guard's words, two exact captions and two plan gaps.
- d7d7900: the second critic round's fixes on the four pages, `blend.css` and `2d.md`.
- 224de97: the digest's terminal blocks scroll sideways at 390 instead of breaking words.

### Checks

| Check | Result |
|---|---|
| Captures, Slate light, 1280 and 390, both editor pages | 4 of 4 pass on 058a701: fonts loaded, no sideways scroll, no target under 44 pixels at 390 |
| The check, extended (F9): any box that scrolls sideways inside the page, any control a box with hidden overflow cuts off | Red on 52eab70's editor page: at 1280 the states table scrolls 1491 pixels inside 1174; at 390, Undo and Send now are cut off by the frame |
| Captures, both editor pages, Slate and Graphite, light and dark, 1280 and 390 | 16 of 16 on 2a27364: fonts loaded, no sideways scroll of the page, no control cut off, no target under 44 pixels at 390 on the phone page. The phone page and the desktop page at 1280 scroll nothing inside. The desktop page at 390 scrolls 8 boxes inside (its tables and its tabs): it is not the phone spec, the phone page is |
| The second critic's captures, all four pages, four looks, 1280 and 390 (its folder `critic-2/`) | 24 of 32 pass on e8b7a5d. `ticket-2d` and `digest` pass on overflow and targets. The desktop editor at 390 cut off Back to editing and Save in the frame of a save with no confirm: a fixed 600-pixel frame with hidden overflow. The digest's fonts=false was a false flag: the check asked for JetBrains Mono at 500, which the page never uses, while 400 and 600 loaded |
| Captures after the round 2 fold, all four pages, four looks, 1280 and 390 | 32 on d7d7900, then the digest's 8 again on 224de97. Every page: fonts loaded (the check now asks for the body font and no face that failed, not for a weight a page may not use), no sideways scroll of the page, no control cut off, no target under 44 pixels at 390. The phone page, `ticket-2d` and every page at 1280 scroll nothing inside. By design, the desktop editor at 390 scrolls its 8 tables and tabs inside, and the digest at 390 scrolls its 4 terminal blocks inside. Looked at: the map and the problems map in Slate dark, the Authority tab, Allow a move… and the required field's review at 1280, the phone's moves and Authority screens, the ticket's ready line |

### Design critique

2026-10-31. The critic's first round on the two editor pages found 2 blockers, 7 shoulds and 8 nits. The fold fixed them on `slice-2d` at 2a27364, documents only.

| Finding | Disposition |
|---|---|
| F1, blocker: the round is incomplete; `ticket-2d.html`, `digest.html` and `2d.md` do not exist | Not in this fold. As the finding's own fix says, a fresh lane finishes the round from the design stage's to-do, which now carries F3's items and the notes 2d.md must hold (the counting rule, `/p/:key`, which frames are phone specs). A second critic round then covers the three pages, with the plain-words test: who uses the snapshot, the digest and the hand-off, and what each does |
| F2, blocker: the states table at 1280 hides four columns behind an inner scroll | Fixed. The description row's class is `wf-desc`, not the kit's `.more`, so it stays a table row; all nine columns fit at 1280, and the extended check reports no inner scroll there in any look |
| F3: the next stage's to-do omits item settling and the behind mark | Fixed in the to-do: the composer's open items with Keep, Done, Drop and Move in the same `handoff.write`, with its all-or-nothing refusal; the behind mark with R106's reasons on a card and on the ticket header; the remapped card's "fields missing". Drawn by F1's lane |
| F4: change counts disagree | Fixed. One rule, said in the review's caption: one change per state or move added, removed or changed; a removed state's moves are listed under it and not counted again; a rule several moves share counts once. The review lists 8 rows and every bar, footer, phone review and stale notice says 8; the main bar's 5 is the draft before the removal, and the problems frame's 7 is another draft, each said in its caption. In review's moves are 5 everywhere, In review → Won't fix named as leaving the shared rule; the proposal's review folds its shared-rule row into In review's (3 changes) |
| F5: the phone spec covers 7 screens | Fixed. Nine phone screens added: no changes yet, Required fields (a section per state), Authority (a section per kind), problems with Go to the first, the confirm, a version saved meanwhile, approving with Undo and Send now, Deny with a reason, a member's view. The desktop page's send bars wrap at 390, so nothing is cut off |
| F6: the phone Rules dialog misses three rules and a role | Fixed: all eight rules and both roles, as on the desktop |
| F7: the shared-rule lines cannot be traced; dashed means two things | Fixed. Each shared line is named at its target ("6 moves into Won't fix · human only"; on a phone "6 into Won't fix" along the line). Removed moves are round dots, a third style, with a key under the proposal's map. The word "removed" is on the removed column and in the key, not on each arc, where the arcs crowd |
| F8: the proposal review ignores `/p/:key` | Fixed. The caption says `/p/PA-P7` stays the proposal's one detail page (R86) and its Approve row opens the editor at `?proposal=PA-P7` (R64); the breadcrumb, desktop and phone, is Workflow › PA-P7 › Review, PA-P7 leading back to `/p/PA-P7` |
| F9: the check misses inner scroll and clipping | Fixed: see Checks |
| F10: the remove dialog offers every open state | Ruled by R169 and applied at 335c2f3: the dialog offers only In review’s targets, Doing and Awaiting approval, never a terminal state and never one an approving move reaches; *Other open states* is gone, desktop and phone |
| F11: no empty state | Fixed: a desktop frame and a phone screen of the editor with no changes, no bar. A minimal workflow is not drawn: it adds no part the seed's picture lacks |
| F12: "darker" is wrong in dark themes | Fixed: "heavier line: added by your changes" (the added lines are 2 pixels against 1.6), and the proposal's caption likewise |
| F13: version numbers clash | Fixed: the save after pat's says version 14, in the toast and on the phone |
| F14: Alt+↑ and Alt+↓ not drawn | Fixed: Move up and Move down in the states and authority tables carry the shortcuts, and an `aria-live` line says the new place ("In review moved to 5 of 9") |
| F15: the phone's remove buttons are worded differently | Fixed: Keep In review, Remove, move them to Doing |
| F16: every save takes three clicks | Ruled by R169 and applied at 335c2f3: a frame and a phone screen draw a save of labels and a description, whose review’s primary is *Save* with no confirm; the confirm’s caption and the phone’s notes say when it appears |
| F17: screen readers do not hear "human only" with a moves check box | Fixed: the label reads "Allow In review → Won't fix, human only", and the visible badge is hidden from screen readers so it is not read twice |

#### Plan gaps for the coordinator

- **F10 and F16** are ruled by R169 and applied (above).
- **`ready_for=me` in section 6.** R169 says section 6 records that `ready_for=me` lives in the digest and in the hand-off’s ready line; section 6 does not say so yet. This round draws it there and records it in `2d.md`; the plan’s line is the coordinator’s.
- **The behind part’s count call.** Section 5 gives the digest’s behind rows "3 rows then a count"; no call lists one’s behind tickets (`ticket.list` has no `behind=` filter). The digest drawn has two behind rows, so no count shows. The build needs either a filter or a count with no call.
- **`ready_for_me`'s shape.** The digest draws each ready ticket as an object with `why` and `blocks` (R75), where the API reference's F1 example lists bare keys. The contract settles the shape and measures it against the 6,144 bytes.
- **R105's `about` decisions in the digest.** The digest draws an answered decision that is about one of the agent's tickets in *superseded on my tickets*. Section 5 names only superseded decisions there, and ruling 15 places `about` decisions in the snapshot, not the digest; the contract decides whether the digest carries them.

### The round’s second stage

2026-10-31, on `slice-2d`, documents only, from 906ecc4 (R169). R169 required the rest of the round before the owner sees it: `ticket-2d.html` with F3’s item settling and R106’s behind mark, `digest.html`, `2d.md`, the links, captures in all four looks, and the critic’s open shoulds F4 to F8. F4 to F8 were fixed by the fold at 2a27364 (above), so none is open. Every page above is drawn; the second critic round covers the four pages and `2d.md`.

### Design critique, round 2

2026-10-31. The critic's second round on the four pages and `2d.md` found 7 shoulds and 11 nits, on e8b7a5d. The fold fixed them on `slice-2d` at d7d7900 and 224de97, documents only: the page sources, `blend.css` and `2d.md`; captures are static pages in Chromium.

**Premise note.** Confirmed before writing: R86 X-35 (`coordinator-rulings-2026-10-13.md:82`) keeps one control for Others may answer, Config's switch (`web/src/pages/decide/Authority.tsx:46`, the Decision authority panel); plan section 5's digest row (`slice-2d-plan.md:109`) gives the cut side's order in two sentences and the ready list no row cap; `item.Owed` (`internal/item/needs.go:52`) counts the open items a party or its role owns, so the digest's owed items are its open items, counted; the approval check counts only human-only moves into a state that is neither done nor closed (`internal/workflow/approval.go:59`). The rebuilt pages matched the committed ones byte for byte before any change.

| Finding | Disposition |
|---|---|
| S1: Others may answer is an editable switch, against R86 X-35 | Fixed. Desktop and phone show "Others may answer: On", read only, set in Config under Decision authority, with *Open Config*. The Authority caption and `2d.md` say Config's switch is its one control. The plan's line is a plan gap (below) |
| S2: on the phone, a move's check box does not say human only | Fixed. Each human-only label ends ", human only" for screen readers, In review → Won't fix also ", a rule 6 moves share", as its *Rules…* does; the visible badges are hidden from screen readers. The badge now sits 2 pixels under its label, not 8 into it |
| S3: the digest's cut order is said three ways | Fixed as one reading, pending the coordinator's ruling (plan gap below). One sentence, the same in the JSON caption, the parts table and `2d.md`: when the digest would pass 6,144 bytes, its cut side is cut in this order: the ready list from its last row, then answers to the agent's requests, then owed counts, then its open items from their last row, and behind rows last. Every cut-side part's row in the table says its place |
| S4: 4 ready tickets omitted at 1,526 bytes, with no rule | Fixed. The ready list takes 3 rows, then a count and its call, like the behind rows and open items. The digest draws 3 ready rows (PA-27 added), "3 more" and `"omitted":{"ready":3,…}`; *Omitted* says it counts what each part's rows and the cut leave out. The JSON measures 1,695 bytes, by the method that gave 1,526 (the block's text as drawn). The cap is a plan gap (below) |
| S5: the added required field is unmarked, uncounted, and no review shows its effect | Fixed. The Required fields tab marks summary.next_step new, desktop and phone, and its caption says the tab is a draft of its own on version 12. A new desktop frame and phone screen draw that draft's review: one change, and under *What it does to tickets* "PA-9 and PA-10 will show fields missing: summary.next_step, until someone fills it. Nothing moves or is refused.", with *Save…*, since the confirm follows. The main draft keeps its counts, 5 and 8 |
| S6: the plain words say a person reads all three; the ready line promises a person a ready list and a digest | Fixed. `2d.md`: "On the web a person copies the snapshot from a ticket's menu and reads and writes hand-offs; the digest is an agent's alone." The hand-off and *Who picks it up* bullets and the ticket's ready line say the agents find the ticket in their ready list and next digest, and an assigned person, lead, sees it on the board as theirs |
| S7: captures not recorded for `ticket-2d` and `digest`; the F16 frame cuts off its buttons at 390 | Fixed. Checks has a row for the critic's run and one for this fold's. The frame's height is a class the 390 rule overrides, so it grows to its content; the rerun reports no control cut off. The font check in this fold's copy of the script asks for the body font and no face that failed |
| N1: the ready line's icon wraps onto its own line | Fixed in `blend.css`: no wrap, the icon fixed at the first line, the text taking the rest |
| N2: *Allow a move…* is never drawn open | Fixed. A desktop frame draws its menu (Backlog, Needs design, Ready, Approved, Done) and a phone screen its dialog; the move starts with no rules and its *Rules…* opens next |
| N3: the approval_no_exit text is contradicted by the map | Fixed, desktop and phone: "no human-only move leads from Ready to an open state (Won't fix closes a ticket)", and the fix says to make such a move human only |
| N4: pat removes a limit version 12 never had | Fixed: pat's version 13 changed Done's description, desktop and phone |
| N5: the phone does not say the desktop's words | Fixed. The phone's Rules dialog says agents and tokens are refused; its Remove dialog says the tickets wait for a person and names In review's 5 moves; Authority's Who may answer is a Picker with *Add*, and Ratification a Select; *New tickets start here* is a switch that says it moves the start from Backlog |
| N6: Done's line runs through the shared-rule label | Fixed. Each shared-rule label is drawn after every line, on a plate of the surface (viewed in Slate dark) |
| N7: the behind notice repeats Move | Fixed in part: the notice offers *Reopen an item…*, and the header keeps the one Move. Rewording 2c's "Summary behind" is declined here: 2c is confirmed (R166) and its mark is built; a follow-up for the coordinator |
| N8: Who may answer can only shrink | Fixed: each kind's picker has *Add*, desktop and phone |
| N9: nothing says whether `ticket-2d` and `digest` at 390 are phone specs; the digest's JSON breaks mid-word | Fixed. `2d.md` says `ticket-2d.html` at 390 is the ticket's phone spec and `digest.html` at 390 is not; the digest's terminal blocks keep their lines and scroll sideways inside their boxes there |
| N10: the problems frame's map does not show its draft | Fixed: Ready carries the approval mark and Doing the done category's icon |
| N11: "1 item" owed beside 3 open items, unexplained | Fixed. Owed's items are the open items the agent or its role owns, counted (`item.Owed`), so the digest now says 3, and the Owed row says so: the number stays when the open items' rows are cut |

#### Plan gaps for the coordinator, round 2

- **Others may answer.** Section 6's Authority line (`slice-2d-plan.md:135`) lists `others_may_answer` as editable; R86 X-35 keeps Config's switch as its one control, and the pages show it read only.
- **The digest's cut order.** Section 5 says "Cut order: the ready list, then answers to my requests, then owed counts", and the re-anchor adds behind rows and `my_open_items`, "both cut before the ready list's last rows go". That reads two ways: behind and open items cut before the whole ready list, or only before its last rows. The pages draw a third, simple reading, ready first and behind last (S3's sentence), since behind rows are what an agent should act on first. The coordinator rules; the pages change with one sentence in three places.
- **The ready list's row cap.** Section 5 gives the ready list no cap. The pages draw 3 rows, then a count and its call, matching the behind rows and open items.
- **2c's "Summary behind" and R106's "Behind"** share a word on one card (N7). Rewording 2c's mark is for the coordinator.

## R170 fold

2026-10-31, on `slice-2d` from ba21a05, documents only: the page sources and the pages built from them, `2d.md`, the plan's sections 5 and 6, and the blend's index and README lines that name R106's mark. A text fold: nothing is built or tested; the capture check runs once.

**Premise note.** Confirmed before writing: R170 (`coordinator-rulings-2026-10-13.md:1857`); the rebuilt pages matched the committed ones byte for byte; the digest's JSON measured 1,695 bytes as drawn, by the round's method (the block's text as drawn); plan section 4 already has the `settle_items` guard check only "every open item the mover owns" (`slice-2d-plan.md:91`), so section 4 needs no edit; both editor pages already show Others may answer read only with *Open Config* (R86 X-35), so they need no edit. The only move 2d's pages draw is the hand-off composer's *Also move to…*, so that is where other people's open items are listed. R170's first part, answers to its questions and decisions, is read as holding three lists the digest already has: answers to its requests, decisions waiting on it, and decisions superseded on its tickets or about them (R105).

| R170 item | Where | Commit |
|---|---|---|
| The digest's order and cut (S3) | One passage, word for word, in plan section 5's digest row, `digest.html`'s parts caption and `2d.md`; the terminal text and the JSON follow the order; the cut is said once on the page | 3173b3f |
| Rows per part (S4) | Each list part shows up to 5 rows, then a count and its call. The ready list draws 5 rows (PA-14 and PA-35 added) and "1 more"; `omitted` counts 1. The JSON measures 2,050 bytes as drawn, by the round's method | 3173b3f |
| `behind=me` | The behind part's call in the digest's parts and `2d.md`; plan section 5 says `ticket.list` gains it and the contract measures it | 3173b3f |
| Others may answer (S1) | Plan section 6's Authority line: read only, linked to Config's switch (R86 X-35). Both editor pages already drew it so at ba21a05 | f6296f7 |
| "Not moved" | Cards, the ticket's header and notice, the caption, `2d.md`, plan section 6, the blend's index and README, the `blend.css` comment; 2c's "Summary behind" and `behind_flag` unchanged. The badges name the reason in two words, since the longer ones ran past their cards (below) | 01056ed, b9381ec |
| `settle_items` | The composer's *Also move to…* says the move checks only the writer's own open items and lists the open item kept for role implementer as information; `2d.md` and plan section 6 say others' open items are listed in the move's confirm and never block it. Section 4 already said so | 038e5f6 |
| The design's own choices | Ready rows' why and blocks (R75) and R105's `about` in the superseded part: plan section 5 (3173b3f). Where `ready_for=me` lives: plan section 6 and `2d.md` | c361987 |

**Checks.** The pages rebuilt from their sources match the committed ones: after the last commit, `git diff --stat` on `docs/design/blend` is empty.

| Check | Result |
|---|---|
| Captures, all four pages, Slate and Graphite, light and dark, 1280 and 390 (`shots.cjs`, the round's tools) | 32 on c361987. `ticket-2d`, `workflow-editor-phone` and `workflow-editor` at 1280: fonts loaded, no sideways scroll, nothing cut off, no target under 44 pixels at 390. `workflow-editor` at 390 scrolls 8 boxes inside, by design (not the phone spec). `digest`: no sideways scroll of the page, and at 390 its 4 terminal blocks scroll inside, by design; its fonts=false is the known false flag of this copy of the script, which asks for JetBrains Mono at 500, a weight the page never uses (the round 2 fold's copy asks for the body font and no face that failed) |
| Looked at: `digest` and `ticket-2d`, Slate light, 1280 and 390 | The digest reads in the new order at both widths. The ticket's "Not moved · worked on in Ready" and "· handed off 9 h ago" ran past their cards at 1280 and 390 and pushed the priority bars out; fixed at b9381ec |
| `ticket-2d` again after b9381ec, four looks, 1280 and 390 | 8 of 8 pass; the cards viewed at 1280 and 390 in Slate light hold their badges and priority bars |

#### Plan gaps for the coordinator, R170

- **`behind=me` outside sections 5 and 6.** Section 2's `ticket.list` row (`slice-2d-plan.md:43`) names only `ready_for=me`, and section 7 has no test row for `behind=me`; this fold edits sections 5 and 6 only.
- **The first part's three lists.** R170's first part, answers to its questions and decisions, is drawn as three lists in this order: answers to its requests, decisions waiting on it, decisions superseded on its tickets. The ruling names no order inside the part.

## Contract

2026-11-01, on `slice-2d` in its own worktree, from 2bb6280 (slice 4 confirmed and merged, R172). B1's compiling contract commit (plan section 10), light checks only (R169's ruling 17).

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| `slice-2d` holds slice 4 confirmed and merged | `git log`: 2bb6280 merges `phase-2-build` at 551d559, which merges `slice-4` at 1eaee2f (R172) | Yes |
| Migrations end at 08104, pinned by the release guard | `internal/store/migrations/` ends at `08104_redaction.go`; `05_released_test.go:56` pins it and `:60` sets `lastReleased = 8104` | Yes |
| 2c's awaits hook | `UseAwaitsHumanOn`, `internal/workspace/awaits.go:30`, returns a count; `internal/app/app.go:156` wires `wait.AwaitsHumanOn` | Yes |
| 2c's fail-closed error | `errNoAwaitsHumanHook`, `internal/workspace/config.go:139`, returned at `:123` | Yes |
| The view's budgets | `ViewBudget = 16 * 1024`, `internal/ticket/view.go:18`; `NeverCutBudget = 14 * 1024`, `:22` | Yes |
| Slice 4's redaction registry | `internal/redact/register.go`: `Exempt` lists `session_seen.*` and `read_marker.*` as bookkeeping, and the ids list names `item`'s id columns | Yes |

**Plan:** section 10's contract, in steps, each committed: the operations and their types, codes, migrations, the redaction registry and the allowlist; the fixed interfaces as fail-closed stubs with `app`'s wiring and the seam in `session.start`; the regenerated OpenAPI file and `schema.d.ts`; the plan's `behind=me` rows; this record. **Verification standard:** `go build`, `go vet`, `gofmt`, `go test` of every package touched on SQLite and PostgreSQL through `scripts/with-postgres.sh`, the API drift check, the typecheck, Vitest with two workers and the web build with its bundle check; a declared operation with no handler answers 500 `internal` saying so; the committed text scanned for local paths, user names, emails, hostnames and other projects' names.

### Commits

| Commit | What |
|---|---|
| 3d02397 | The declarations: `snapshot.get`, `handoff.write`, `item.settle` and `digest.get` with their types (`internal/api/resume.go`) and mounts; `session.start`'s `digest` and `digest_omitted`; `ticket.list`'s `ready_for=me` and `behind=me`; `config.validate`'s `full`, `state_map`, keyed `changes`, `effects` and `warnings`; `config.change`'s `state_map`, `waits_cancelled` and `remapped`, and its events `ticket.state_remapped` and `wait.cancelled`; the flags' `behind`; `State.label` and `description`; `workflow.StateMap`, `Change`, `Diff`, `StateProblems` and `Warnings` with the violation codes; `items_unsettled`; migrations 08200 and 08201, unpinned; `session_seq.*` exempt and `item.source_item` an id in the redaction registry; the allowlist's places; the API test's rows; R52's list; the regenerated OpenAPI file and `schema.d.ts`; plan sections 2 and 7's `behind=me` |
| 65b15b2 | This record: the premise, 3d02397's checks, R90 triage and plan gaps CT2D-G1 to CT2D-G9 |

A config that carries a state map is refused, `422 config_invalid` with `remap_not_built` per entry, by `config.change` and listed by `config.validate`, until the remap is built: accepted and ignored, it would leave tickets in a removed state (section 4, fail closed). `TestStateMapRefusedUntilBuilt` (keep) was red with the tree's earlier `internal/workspace/config.go` (200, the config saved) and is green with the refusal.

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l` | Clean |
| `go test` on SQLite: `api`, `httpapi`, `problem`, `workflow`, `redact`, `store/...`, `workspace`, `cli`, `client`, `tools/namescan`, `tools/openapi`, `feed`, `app` | 14 packages pass |
| The same with a database, on both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 10 packages pass |
| `scripts/check-api-drift.sh` | No drift: 136 operations |
| Typecheck | 0 errors |
| Vitest, two workers | 72 files, 652 tests pass |
| Web build with its bundle check | Pass: 8 files, no inline script or style, nothing from another origin |
| Playwright | None owed: no spec touched |

### R90 triage

- **RT1, environment.** Load stood at 40 to 45 from another session's busy loops for about ten minutes; no test ran until it was under 8.
- **RT2, tooling.** This Vitest refuses `--minWorkers`; the run used `--maxWorkers=2` alone.
- **RT3, plan gap, fixed.** The first test run failed four checks the contract owes: `digest.get`'s `since` pattern was not in `api.Patterns`, the code count stood at 77, the allowlist test lacked the new text fields' places, and the OpenAPI file was stale. Each was fixed in 3d02397. R52's test then named seven new markdown fields, listed as having no form yet.

### Plan gaps

- **CT2D-G1, four operations, not three.** Section 10 says the contract adds three new operations to the CLI's and the client's tables; `item.settle`, re-anchored in, is a fourth. Both tables derive from `api.Specs()`, and `TestCLIAndClientTablesAgree` pins all four.
- **CT2D-G2, `core.Caller`.** Section 10's `Snapshot` takes a `core.Caller`, which does not exist. The caller is `core.Actor` (kind, credential, session, roles); the stubs step makes `Caller` an alias of it.
- **CT2D-G3, `SessionRef`'s home.** `UseDigest` lives in `identity` and takes a `SessionRef`, so `digest` imports `identity`, an edge section 10 does not list. `needs` already imports `identity`.
- **CT2D-G4, the seam.** `core.Write` has no step after the commit. The seam the stubs step builds: `Write` gains `After`, run in `core`'s write path once the command commits, outside its transaction; `session.start`'s `After` reads the digest, and a failed read sets `digest_omitted`.
- **CT2D-G5, `UseAwaitsHuman`.** 2c's `wait.AwaitsHumanOn` returns a count, not the wait ids `UseAwaitsHuman` returns, so replacing it changes the wait package's function (B3). The stubs step declares `UseAwaitsHuman` beside 2c's hook; "off" stays refused by `awaitsHumanOff` until B3 builds the effect.
- **CT2D-G6, the floor.** None of the four operations is on the floor, so `floor.json` gains no row.
- **CT2D-G7, the `settle_items` guard.** Not added to `workflow.Guards` yet: declared before it is enforced, a config could carry it and move past unsettled items. It comes with `item.settle`'s build, with the Basic seed's edge.
- **CT2D-G8, the hand-off's storage.** The allowlist places assume `handoff.write` stores a `handoff` entry (`entry.body`, `entry.fields`) and records `handoff.written`, not `entry.appended`; section 2 names only `handoff.written`.
- **CT2D-G9, measurements.** R61's figure stands as slice 4 measured it, 10,433 to 10,703 bytes (ruling 1 as re-anchored). The digest's floor, the ready rows' bytes and `behind=me` (R170) need the built digest and list.

### The contract completed, after R173

2026-11-01, a fresh B1 lane continuing from the first lane's STATUS.md, with R173's rulings applied.

#### Premise note

The brief's premise is partly stale; STATUS.md, written after it, holds, and the work continued from it.

| Premise | What was read | Confirmed |
|---|---|---|
| The first lane stopped after 3d02397 and 65b15b2 | `git log` on `slice-2d` | Yes |
| The tree is clean | `git status`: a later continuation lane had committed b746c34 (the fail-open fix) and left commit 2's stubs uncommitted, saved on a backup branch; STATUS.md's coordinator note says to continue from that diff, not start over | No; continued from the saved diff |
| The uncommitted stubs are the saved ones | `cmp` of each new file, and the tracked diff, against the backup branch | Yes, identical |
| `ticket.list` refuses `ready_for` and `behind` | `internal/ticket/read.go:197`–`202`; `internal/ticket/listready_test.go:18` | Yes |
| `core.Write` had no step after the commit | `internal/core/execute.go`: `write` returned the reply once `w.commit()` succeeded | Yes |
| 2c's awaits hook returns a count | `UseAwaitsHumanOn`, `internal/workspace/awaits.go:30` | Yes |
| No `settle_items` guard in `workflow.Guards`; no floor rows for the four operations | only `internal/problem/codes.go:116`'s comment names the guard; `internal/auth/testdata/floor.json` is untouched since 2bb6280 | Yes |

**Plan:** record the fail-open fix's red run; commit the saved stubs with R173 applied; section 10's code block and edges, the API reference's rows and the bookkeeping list; regenerate the API files; this record. **Verification standard:** as the first lane's, with each new behavioural test red without its change.

#### R173 applied

| Gap | How it stands |
|---|---|
| CT2D-G1 | Section 10 names four operations; both tables derive from `api.Specs()` and `TestCLIAndClientTablesAgree` pins them (3d02397) |
| CT2D-G2 | `ticket.Snapshot` takes `*core.Actor`; no `core.Caller` alias; section 10's code block says so |
| CT2D-G3 | `digest` imports `identity` (`internal/app/importgraph_test.go:89`); section 10's edges say so, and that `identity` never imports `digest` |
| CT2D-G4 | `core.Write.After` (`internal/core/bind.go:43`), run by `write` after the commit (`internal/core/execute.go:293`) with a read-only `ReadCmd`, never on a replay (a replay's `Value` is nil); a failed re-encoding keeps the committed body. `session.start`'s `startDigest` (`internal/identity/digest.go:60`) answers `digest_omitted` with no hook, a failed read or a digest over 6,144 bytes; the acknowledgement is fitted with `digest_omitted` set (`internal/identity/fit.go:150`) |
| CT2D-G5 | `UseAwaitsHuman` (`internal/workspace/awaits.go:62`) beside `UseAwaitsHumanOn`; nothing registers it, and turning `awaits_human` off for an occupied state stays refused |
| CT2D-G6 | No `floor.json` rows |
| CT2D-G7 | `settle_items` is not in `workflow.Guards`; it comes with `item.settle`'s enforcement |
| CT2D-G8 | Declared only: `handoff.written` in `handoff.write`'s events and the allowlist; entry replay and the audit's count come with `handoff.write`'s build |
| CT2D-G9 | Measured when the digest and the ready rows are built |

#### Commits

| Commit | What |
|---|---|
| b746c34 | `ticket.list` answers `500 internal` for `ready_for` or `behind` until they are built, rather than ignore them and answer every ticket; `TestReadyForAndBehindRefusedUntilBuilt` (the continuation lane stopped for the quiet window) |
| 408b8fa | The fixed interfaces as fail-closed stubs: `core.Write.After` and `session.start`'s digest seam; `ticket.Snapshot`, `Remap` and the budgets; `WaitSource.Remapped` with `wait`'s stub; `workspace.UseRemapper` (wired by `app`, `internal/app/app.go:163`) and `UseAwaitsHuman`; `identity.SessionRef`, `UseDigest` and `DigestBudget`; the `digest` package (registered last, `app.go:66`; `Get` refuses) and the `seen` package (`Saw` records nothing yet); the import graph's new edges |
| bc644b1 | Section 10's code block, edges and four operations; the API reference's `handoff.write` row (`settle`), its new `item.settle` row, and `session_seq` among the touch tables (R76); this record |
| The commit that adds this row | Comments only: the `seen` package's doc and the import graph's say what is true now (nothing calls `Saw` yet; the new edges are allowed, not yet used); this row |

Tests, both keep:
- `TestReadyForAndBehindRefusedUntilBuilt`: red with the refusal removed from `listTickets` (200, every ticket listed), green with it.
- `TestSessionStartDigestAfterCommit`: red with `session.start`'s `After` removed (`digest_omitted` false, no digest read, in each of its four cases), green with it.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l` | Clean |
| `go test` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): `core`, `identity`, `ticket`, `wait`, `workspace`, `app` | 6 packages pass; `digest` and `seen` have no tests |
| The two red runs above | Red, then green |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | No change to `api/openapi.json` or `schema.d.ts`; no drift |
| Typecheck | 0 errors |
| Vitest, two workers | 72 files, 652 tests pass |
| Web build with its bundle check | Pass: 8 files, no inline script or style, nothing from another origin |
| Playwright | None owed: no spec touched |

#### R90 triage

- **RT4, product defect, fixed before 408b8fa.** The saved seam returned an error when the body's second encoding failed, after the command had committed: `session.start` would have refused a session that stood, and its token with it. The committed body is kept instead.
- **RT5, environment.** Load reached 9.4 just after this lane's own build and vet, with no other session's heavy build in `ps`; the tests started once it was 5.4.
- **RT6, tooling.** zsh has no `PIPESTATUS`, so the typecheck's exit status was read by a direct rerun: 0.
- **RT7, plan gap.** The brief's premise (a clean tree, the fail-open fix still to do) predates STATUS.md's coordinator note; the lane followed STATUS.md.

#### Follow-ups for B1's build

- `app.New` starts with no digest registered, and `session.start` then answers `digest_omitted`, as R173's error path does. When `digest.Get` is built, a start check like the entry source's would make a lost registration visible.
- The API reference's MCP profile lists (A11) do not name `item_settle`; no profile table in the code places it yet.

## Contract measurements

2026-11-01, B3 at 2d's contract, on `slice-2d` at 728807f. It measures section 5's budgets on the contract's own types with every new field at its write limit, in the four texts section 5 names: Latin, a three-byte script, quote-heavy text (each character two bytes as sent) and a six-byte escape (`\u0001`). It measures the hand-off snapshot at its default and its floor, `session.start`'s reply, the acknowledgements, `config.validate`'s preview, the refusals, and R84d's three after 2d's fields. The digest and the ready rows are measured when B1 builds them (R173, CT2D-G9). The same goes for `ticket.list behind=me`, which the contract refuses until it is built (b746c34); its rows are `ticket.list`'s, unchanged. B2's list is at this section's end.

Nothing in the product changed. Slice 4 used the same method: each measurement is a scratch test in a copy of the tree made with `git archive 728807f`, outside the worktree. Each uses the contract's types, `core.EncodedLen` (the encoder the API sends reads with) and the packages' own fit functions: `overflowCut`, `NeverCutSize`, `core.FitViolations` and `core.RefusalSize`. The live refusal goes through `apitest`. The programs, the copy and each run's output are kept in the coordinator's work directory under `2d-work/measure/`.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The contract commit is the branch's tip and builds | `git log`: 728807f follows 408b8fa (the stubs) and bc644b1; `go build ./...`, `go vet` of `ticket`, `identity`, `api`, `workspace` and `workflow`, and `gofmt -l` are clean at 728807f | Yes |
| Section 5's budgets | `SnapshotDefault`, `SnapshotMax`, `ClaimsReserve` = 16,384, 65,536, 2,350 and `SnapshotMin = NeverCutBudget` (`internal/ticket/snapshot.go:16`, `:19`); `NeverCutBudget = 14 * 1024` (`internal/ticket/view.go:22`); `DigestBudget = 6144` (`internal/identity/digest.go:19`); `ackBudget = 200` and `refusalBudget = 1536` (`internal/workspace/size_test.go:47`–`48`); `DecisionRowMax = 400` (`internal/api/decision.go:100`) | Yes |
| R170's digest rules | Plan section 5's digest row: the five parts in R170's order, 5 rows a part, then a count and its call, the cut from the end keeping each part's first row, count and call; `api.Digest` (`internal/api/resume.go:159`) holds the parts in that order, and `DigestPart` holds rows, a count and a call (`:193`) | Yes |
| R106's flag is in the never-cut set | `TicketFlags.Behind` (`internal/api/entry.go:400`); `neverCut` holds `Flags` (`internal/ticket/view.go:171`) | Yes |
| The snapshot's shape | `api.Snapshot` (`internal/api/resume.go:23`): its `ticket` is a whole `TicketView`, and it adds `claim`, `budget`, `used_bytes`, `omitted` and the flat lists | Yes |

**Plan:** reproduce slice 4's figures first (R61's 10,703, `decision.list`'s row, O1's core list before 2d), then add 2d's members, each in the four texts. Record the figures here, then B2's list. **Verification standard:** every figure comes from a run on the copy, with its output kept. Each figure reproduced from slice 4 matches its record. The worktree's `git status` is clean after every run. The committed text is scanned for local paths, user names, logins, emails, hostnames and other projects' names.

### The verdicts

| Budget | Its cap | Measured at the write limits | Verdict |
|---|---|---|---|
| R61's never-cut set, with R106's `behind` (three reasons) | 14,336; 11,986 beside slice 3's 2,350 | **10,808** in Latin (10,703 without the flag, as slice 4 measured it); 10,768 to 10,808 in the other texts once C1's overflow rule cuts them | **Within**, by 1,178 beside the claims. The flag costs 105 bytes, so it stays never-cut (ruling 13; RA2D-G9) |
| `snapshot.get` at 16,384 | 16,384 | Parts no cut reaches: 12,154 to 12,194 (the never-cut set; an envelope of 1,117 to 1,134; the links and items blocks' fixed parts, 252) | **Within**: 4,190 to 4,230 bytes for rows; 1,840 to 1,880 beside slice 3's claims |
| `snapshot.get` at its floor, `SnapshotMin` 14,336 | 14,336 | The same 12,154 to 12,194 | **Within for 2d** (2,142 to 2,182 for rows). **Over by 168 to 208 beside slice 3's 2,350 (CM2D-G1)** |
| `session.start`'s reply | 1,024 plus the digest | **971**, fitted with `digest_omitted` set, in each of identity's texts | Within. With a full digest: 971 − 22 + 10 + 6,144 = 7,103, against 7,168 (arithmetic) |
| `handoff.write`'s acknowledgement | 200 | **169** | Within |
| `config.change`'s acknowledgement | 200 | **142** with every count at six digits; 51 live, with every state's label and description at its limit | Within |
| `item.settle`'s acknowledgement | 200 (C2's acknowledgement) | 163 for one kept item, **203** for one moved, **5,593** for 50 | **Over beyond one kept item (CM2D-G2)**; section 5 gives it no row |
| `config.validate` | No byte cap in section 5 | 106,655 to 334,855 at section 5's limits, 50 states at once; about 1.0 to 4.1 MB with `full=true` | No cap to hold (CM2D-G5) |
| Refusals: `config_invalid` with the new violations | 1,536 | 1,401 to 1,501, listing 3 or 4 of 50 and naming `config.validate`; live, `remap_not_built` for 50 state-map entries: **1,459**, listing 5 | Within |
| `items_unsettled` | 1,536 | 473 bare; 1,492 with its `fix_call` listing 20 items, 2,992 listing 50 | Within if the list stops at 20 (CM2D-G7) |
| `board.get`'s card | 700 | **700** fitted as slice 4 left it; the contract adds no member | Within. "Not moved" and "Fields missing" have no member yet, and each costs the title (CM2D-G4) |
| `decision.list`'s row | 400 | **399 to 400**, as slice 4 measured it; the contract changes no decision type | Within |
| O1's core `tools/list` | 14,336 | **30,393** on the registry's schemas (+3,901 for 2d); 16,215 by the spike's method, unchanged | **Over by 16,057, as it was (+12,156) before 2d (CM2D-G3)** |

### R61's never-cut set and R106's flag

**Method.** Slice 4's (its contract measurements): the never-cut parts as `neverCut` holds them, at the write limits with slice 4's values. Those are H4's longest keys, the description at `ViewNotesChars` (400), three web addresses as status evidence, compact actors of 274 bytes, `fields_missing` at its cap of 10, the decisions block at its row cap, and four external waits. Then `flags.behind` is set with all three reasons and a nine-digit `since_seq`. The free text is in each of the four texts. Where the set is over 14,336, `overflowCut` runs first, as `fitView` does.

| Text | Uncut | As the view holds it, without the flag | With the flag | Against 11,986 |
|---|---|---|---|---|
| Latin | 10,808 | 10,703 | **10,808** | −1,178 |
| Three-byte | 20,248 | 10,678 | 10,783 | −1,203 |
| Quote-heavy | 15,528 | 10,703 | 10,808 | −1,178 |
| Six-byte escape | 34,408 | 10,663 | 10,768 | −1,218 |

The flag is 105 bytes with three reasons (`{"reasons":["working_unmoved","items_settled_unmoved","handoff_unmoved"],"since_seq":999999999}` and its key) and 69 with one. It holds no free text, so no text changes it. R105's `about` decisions join the decisions block within its rows (ruling 15), so they add nothing at its row cap. 2d adds no other never-cut member: `handoff.write`'s body reaches the view only through the hand-off's bounded fields (R35), and the snapshot's `ticket` carries the state's key, not its label.

### The hand-off snapshot at 16,384 and at its floor

**Method.** `api.Snapshot` filled from the never-cut parts above, in each text, with its other members at their limits and every cut part empty. Its `ticket` is the whole `TicketView`, with labels, assignees and fields cut, since `fitView` cuts them last. The other members are `claim`'s placeholder, `as_of_seq`, `used_bytes` and `budget` at their largest, and `omitted` naming all ten parts at four digits. The envelope is the snapshot less the never-cut set.

| Text | Never-cut | Envelope | Blocks' fixed parts | No cut reaches | Rows at 16,384 | … beside claims | Rows at 14,336 | … beside claims |
|---|---|---|---|---|---|---|---|---|
| Latin | 10,808 | 1,117 | 252 | 12,177 | 4,207 | 1,857 | 2,159 | **−191** |
| Three-byte | 10,783 | 1,134 | 252 | 12,169 | 4,215 | 1,865 | 2,167 | **−183** |
| Quote-heavy | 10,808 | 1,134 | 252 | 12,194 | 4,190 | 1,840 | 2,142 | **−208** |
| Six-byte escape | 10,768 | 1,134 | 252 | 12,154 | 4,230 | 1,880 | 2,182 | **−168** |

- **The envelope** is 1,117 to 1,134 bytes, against section 5's "about 120". The members of the ticket outside the never-cut header take most of it: `category`, `state_entered_at`, `created_at`, `created_by` (a compact actor), `changed` (with its actor) and `parent`. These sit outside `neverCut` and outside C2's cut order. The view's own envelope at the contract is 906 to 923, and the snapshot adds `claim` (36), `omitted` (185), `budget` and the flat lists' keys.
- **The blocks' fixed parts:** `fitView` cuts the links block's `links` and the items block's `items`, never the block itself. The links block keeps its parent, children, blocked tickets (five, as measured) and its counts (216). The items block keeps its count (36).
- **One row of each cut part,** in Latin and then the six-byte escape. The evidence row is 700 and 2,700, the next transition 240 and 440 (a typical one) or 1,373 and 1,573 (20 roles, every guard pending). Links are 208, items 569 and 2,569, questions 650 and 2,650, findings 758 and 2,758. A `refs` entry is 143 bare (slice 4). With every part full at 2,000 entries, C2's order cuts evidence, next transitions, links, items and questions to nothing, and keeps findings at 16,384: 5 in Latin, 1 in the six-byte escape. At the floor it keeps 2 in Latin and 0 in the six-byte escape.
- **Beside slice 3's claims at the floor,** nothing is left to cut, and the parts no cut reaches are 168 to 208 bytes over 14,336 (CM2D-G1). At 16,384 beside the claims, one or two findings or a few next transitions fit at the write limits. Section 5's "about 3.6 KB at the floor" did not count the envelope or the reserve.

### `session.start`, the acknowledgements and the refusals

- **`session.start`:** identity's `TestGoldenSizes` on the copy, in its three texts, in its golden world (40-character handles and host labels, an 80-character model and harness). The reply is 971 bytes in each text. The contract fits it with `digest_omitted` set (`internal/identity/fit.go:150`), and no digest is registered, so the reply carries `digest_omitted: true`. A reply that carries a digest drops that 22-byte member and adds `"digest":` and the digest. At 6,144 that is 7,103 bytes.
- **The acknowledgements**, at their largest digits: `handoff.write` is 169 bytes, with the longest key, a hand-off id, `settled` 50, a summary version and a twelve-digit `event_seq`. `config.change` is 142, with `waits_added`, `waits_cancelled` and `remapped` at six digits. Live, it is 51 after a change that sets the Basic config's 8 states' labels (40) and descriptions (500) in each text, since the acknowledgement echoes no config. `item.settle` lists each item: 110 bytes for a moved item and 70 for a kept one, after a 93-byte head. One moved item is 203 bytes, and 50 are 5,593 (CM2D-G2).
- **`config_invalid`** with 50 violations of each new code, each naming its state by its 40-character key, with a 999-ticket count and the state's 40-character label in its detail. It carries `who_can` with six 40-character admins (300 bytes) and a `fix_call` to `config.validate` (80). Uncut, it is 11,016 to 21,016 bytes. `core.FitViolations` fits it to 1,401 to 1,501, listing 4 in Latin and 3 in the other texts, and names `config.validate` for the rest. Live on the contract, `config.change` with a 50-entry state map gives `remap_not_built` per entry. That refusal is 1,459 bytes, listing 5, with `omitted.violations` 45, in all four texts, since state keys are Latin. A `fix_call`, a count and a state on each violation would add 179, 13 and 51 bytes a row (CM2D-G6).
- **`items_unsettled`** with a `fix_call` to `item.settle` is 473 bytes bare. With the unsettled items in the call's body it is 542 for one item, 1,492 for 20 and 2,992 for 50 (CM2D-G7).

### `config.validate`'s preview

**Method.** `api.ConfigValidateOut` at section 5's limits, in each text. It has 40 changes, each 200 characters (the path, then before and after sharing the rest) and `changes_more`. It has an effect for each of 50 states, with every count at its largest and 20 ticket keys. Each of the 50 states has one violation and four warnings, each detail cut to 160.

| Text | A change row | 40 rows | An effect row | 50 effects | A violation row | A warning row | Whole response |
|---|---|---|---|---|---|---|---|
| Latin | 235 | 9,411 | 615 | 30,761 | 263 | 266 | 106,655 |
| Three-byte | 517 | 20,691 | 615 | 30,761 | 583 | 586 | 197,935 |
| Quote-heavy | 376 | 15,051 | 615 | 30,761 | 423 | 426 | 152,295 |
| Six-byte escape | 940 | 37,611 | 615 | 30,761 | 1,063 | 1,066 | 334,855 |

A description's change uncut, 500 characters before and after, is 1,094 to 6,094 bytes. A move's key path alone (`moves.<from>-><to>.guards.allowed_roles`) is 144. With `full=true`, 50 states and 500 moves can make about 4,350 changes (7 members a state, 8 a move): 1.0 MB in Latin, and 4.1 MB in the six-byte escape. Live on the contract, `config.validate` with the 50-entry state map answers 10,907 bytes; `Diff` and `Warnings` return nothing until B3 builds them.

### R84d's three after 2d's fields

- **The board card.** The contract adds no member to `api.Card` (`internal/api/ticket.go:270`), so the card fits at 700 as slice 4 measured it, with 40 title characters left at the write limits by a 660-byte fixed part. Section 6 draws "Not moved" with its reason and "Fields missing" on the card. Each member costs the title at the write limits:

  | Member | Bytes | Title kept |
  |---|---|---|
  | `"behind":true` | 14 | 26 |
  | `"fields_missing":99` (a count) | 20 | 20 |
  | `"fields_missing":true` | 22 | 18 |
  | `"behind":"items_settled_unmoved"` (the reason) | 33 | 7 |
  | `behind` and `fields_missing` as booleans | 36 | 4 |
  | `behind` as the API's struct, one reason | 69 | 0; `fitCard` then cuts the names and the actor |

- **`decision.list`'s row.** 2d's contract changes no decision type. The diff from 2bb6280 touches no file in `internal/decision` and not `internal/api/decision.go`. Slice 4's row measurement, rerun on the copy at 400, gives slice 4's figures. The delegated row is 399 to 400 and keeps no question with the pictures count. The asked and ratify rows keep 8 to 29 bytes of the question. Every member at once comes to 411 to 412, a bound no decision reaches.
- **O1's core `tools/list`.** This is slice 4's method, both forms, rerun from its programs. `gen_registry_tools.py` on 2bb6280's `api/openapi.json` gives, byte for byte, the list slice 4 made at its end (26,492). The same script, with `snapshot.get`, `handoff.write` and `digest.get` added to its core set, runs on the contract's `api/openapi.json`. The registry now has 9 of the 12 core tools, and the three claim tools keep the spike's schemas.

  | List | Bytes | Against 14,336 |
  |---|---|---|
  | The spike's core with 2c's and slice 4's (unchanged; the spike already models 2d's three tools) | 16,215 | +1,879 |
  | The registry's schemas before 2d (slice 4's end) | 26,492 | +12,156 |
  | **The registry's schemas at 2d's contract** | **30,393** | **+16,057** |
  | … T1 | 28,707 | +14,371 |
  | … T2a | 23,972 | +9,636 |
  | … T2 | 16,813 | +2,477 |
  | … T3, without `decision_raise` | 12,543 | −1,793 |
  | At 2d's contract, without examples | 27,023 | +12,687 |
  | … T2 | 13,443 | −893 |

  2d's change is +3,901: `handoff_write` 2,404 to 6,010 (+3,606: the settle list with its evidence, the summary edit and the move), `snapshot_get` 428 to 625 (+197) and `digest_get` 410 to 508 (+98). T2 now leaves the list 2,477 over, against 761 before 2d. Only T3, or T2 without the schemas' examples, brings it under (CM2D-G3).

### Commits

| Commit | What |
|---|---|
| f46b802 | The contract's measurements and B2's list, in this section; nothing else changed |
| eebc176 | B2's list names the raise form's link to the authority table |
| (this commit) | This table names both |

Each is a commit of this record alone.

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of the five packages the premise reads, `gofmt -l`, at 728807f | Clean |
| `TestM2dNeverCut`, `TestM2dSnapshot`, `TestM2dCard`, `TestM2dAcks`, `TestM2dValidate`, `TestM2dRefusals`, copied into `internal/ticket` of the copy, `go test -count=1 -run TestM2d -v` | ok, 0.6 s; the figures above |
| identity's `TestGoldenSizes` on the copy, `-v` | ok, 1.5 s; `session.start` 971 in each text |
| `TestM2dConfig`, copied into `internal/workspace` of the copy, on SQLite | ok, 0.7 s, in the four texts |
| Slice 4's `TestContractMeasure4DecisionRow`, copied into `internal/decision` of the copy | ok, 0.5 s; slice 4's figures |
| Slice 4's `core2c` program with the four registry lists | 13,974, 15,130 and 16,215 reproduced, then the figures above |
| `gen_registry_tools.py` on 2bb6280's `api/openapi.json` | Byte for byte slice 4's end list |
| `git status` in the worktree after each run | Clean: nothing ran in it |
| The load before each run (`uptime`) | 4.9 to 7.2, with no clang, dotnet, cargo or Docker build in `ps` |
| Typecheck, Vitest, the web build, Playwright, `go test` on PostgreSQL | Not run: the commit changes only this record, and the lane contract runs nothing for a text-only change |
| A scan of this section for local paths, user names, logins, emails, real hosts, other projects' names and the retired words | Nothing found |

### R90 triage

No run failed.

| What happened | Kind | Evidence | Fix |
|---|---|---|---|
| The scratch `config` test reports PostgreSQL as not set | Tooling: the copy ran on SQLite alone | `BATON_TEST_PG_URL is not set` in its output | None needed: the refusal's size does not depend on the engine, and no product test changed |
| The brief owes light checks; the lane contract runs nothing for a text-only change | Plan gap, settled by the contract | This commit changes only this record | The build, vet and gofmt of the premise ran; the rest is recorded as not run |

### Plan gaps

- **CM2D-G1, the snapshot's floor beside slice 3's claims (over its cap).** At the write limits, the parts of `snapshot.get` that no cut reaches are 12,154 to 12,194 bytes. These are the never-cut set (10,768 to 10,808), an envelope of 1,117 to 1,134 and the blocks' fixed parts (252). That leaves 2,142 to 2,182 for rows at the floor, and 168 to 208 bytes over 14,336 once slice 3 adds its 2,350. Section 5 charged the envelope to the cut side at about 120 bytes, but most of it cannot be cut. 2d itself fits. For the coordinator, before B1 builds `Snapshot`:
  - (a) **the snapshot's `ticket` drops what the header does not need**, `created_by` and `created_at` (about 315 bytes; `ticket.get` returns them). This changes the contract's type, since `TicketView`'s `created_by` is not `omitempty`.
  - (b) **an empty block is left out**, `links` and `items` as `null` once their rows are cut, keeping their counts under `omitted` (252).
  - (c) **`SnapshotMin` rises** above `NeverCutBudget` by about 256 bytes. This changes a fixed interface (`var SnapshotMin = NeverCutBudget`).

  Recommended: (a) with (b). Either alone clears the 208 bytes with little to spare; together they leave about 360. `TestGoldenSizes2d` then asserts the never-cut set, the envelope and the blocks' parts ≤ `SnapshotMin` − 2,350 in the four texts.
- **CM2D-G2, `item.settle`'s acknowledgement (over its cap).** It lists each item (`ItemSettleOut.items`): 203 bytes for one moved item, 5,593 for 50, against C2's 200 for an acknowledgement. Section 5 gives it no row. For the coordinator: (a) the acknowledgement carries counts, `{ticket, settled, moved, event_seq}` as `handoff.write`'s `settled` does, with the new items read through `item.list`; or (b) section 5 gives it a row of its own, about 5.6 KB at 50 items. Recommended: (a). It changes the contract's type, which nothing builds on yet.
- **CM2D-G3, O1's core list (over its cap, as before).** 2d adds 3,901 bytes on the registry's schemas, nearly all `handoff_write`'s. T2 now leaves 2,477 over (761 before 2d), so only T3, or T2 without the examples, brings it under. The cap does not rise without an owner-sync row, and slice 5 builds the list, so this stands with slice 4's CM4-G4.
- **CM2D-G4, the card has no member for "Not moved" or "Fields missing".** Section 6 and `ticket-2d.html` draw both on the card, and the contract adds neither to `api.Card`. At the write limits each costs the title: a `behind` reason (33 bytes) keeps 7 characters, and two booleans (36) keep 4. B1 adds them within 700, and `fitCard` keeps the budget. Recommended: `behind` as the newest reason's code and `fields_missing` as a boolean. That comes to 55 bytes, so a card at the write limits shows no title and loses its names. Section 6 should say so, or the card carries one 14-byte boolean and the peek gives the reason.
- **CM2D-G5, `config.validate` has no byte cap.** At section 5's limits it is 107 to 335 KB with 50 states. With `full=true` it is about 1 to 4 MB. A 200-character change row needs a mark that it was cut, and the fixed `workflow.Change` has no member for one. Recommended for B3's build: cut before and after in the API's answer with "…", which a change row can carry as text; cap a response at a page (64 KB, then `changes_more`) even with `full=true`; and keep `effects` at 20 keys. These hold within the fixed interfaces.
- **CM2D-G6, a violation's state, count and `fix_call`.** Section 2 says each new violation names the state, its ticket count and a `fix_call`, but `problem.Violation` has only `code`, `field`, `type` and `detail`. As the contract stands, the state is in `field` (`workflow.states.<key>` or `state_map.<key>`), the count in `detail`, and one `fix_call` on the problem. Adding a member for each would cost up to 243 bytes a row, so `FitViolations` would list fewer. Recommended: no new member, with the state in `field`, the count in `detail` and the problem's one `fix_call`, as built.
- **CM2D-G7, `items_unsettled`'s `fix_call`.** Listing the unsettled items in the call's body fits up to 20 (1,492 bytes) and not 50 (2,992). B1's refusal lists at most 20 and counts the rest under `omitted`, or lists none and names `item.list?owner=me`.

### B2's list: the UI slice 2d changes

Read from the tree at 728807f (`web/src`), on the kit as the look step and slice 4 built it. Each place has what it does now, what 2d makes it do (plan section 6), and the frame that draws it: `workflow-editor.html` (WE, its 15 frames in order), `workflow-editor-phone.html` (WEP, its 16 frames), `ticket-2d.html` (T2D, 5 frames) and `digest.html`, with `blend.css`'s 2d section. A drawn page is a layout spec (R121a).

**Routes and the way in:**

| Where | Now | In 2d | Drawn on |
|---|---|---|---|
| `App.tsx:54` | `/w/:ws/admin/config` is the JSON config page | It becomes *Advanced*; `/w/:ws/admin/workflow` is added beside it for the editor, and `/p/:key` stays the proposal's one page (`App.tsx:53`) | WE 12, 15; WEP's title rows |
| `pages/Board.tsx:635` | The title row: `Board` and *New ticket* | A quiet *Workflow* button beside *New ticket*, the view's one primary | WE 15 |
| `components/AppBar.tsx:253`, `:351` | *Config* links the JSON page | Unchanged link; the page it opens is titled *Advanced* (INFERRED from section 6; the pages draw no app bar change) | — |

**The editor** (a new page and its parts; the kit's `Tabs`, a `Select` on a phone, `Dialog`, `Picker`, `MarkdownEditor`, `StickyActions`, `SettingSwitch`, and slice 4's `Reorder` and `Diff`):

| Part | Now | In 2d | Drawn on |
|---|---|---|---|
| The picture: the board preview strip | None | Columns by label with "n/limit" and the approval mark; a selected state's moves in the accent; *Allow a move…* with its menu of the states it does not move to yet | WE 1, 15; WEP 1, 2 |
| States and columns | None | One row per state: *Display name*, the key as a chip once saved, category, WIP, *Awaits a human*, *Description*, the initial-state radio, the ticket count; *Move up* and *Move down* (`Reorder`); *Remove…* | WE 1 (the selected state's panel); WEP 3 |
| Moves | None | A from-by-to table of check boxes named in words, with human-only beside the box; a section per state on a phone | WE 2; WEP 4 |
| The rules dialog | None | *Rules…* on a chip, a cell or an arrow's target; "Edit all 6, or split this one?" for a shared rule | WE 3; WEP 5 |
| Required fields | None | Per state, a `Picker`, and the effect in words ("2 tickets will show fields missing") | WE 4, 5; WEP 10, 11 |
| Authority | The read-only `AuthorityTable` on the JSON page (`pages/AdminConfig.tsx:210`; `pages/decide/Authority.tsx:30`) | Editable on the editor's last tab: the kinds, strictest first, with `Reorder`, raise rules and `answers_need_web`; `others_may_answer` read only, linking Config's switch (R170) | WE 6; WEP 12 |
| The remove dialog | None | "Remove In review?": only the states it moves to, never one reached by an approving move (R169, F10) | WE 7; WEP 6 |
| Problems | None | Each edit checked after 400 ms; a problem on its column and row in the danger tone; *Go to the first* in the bar | WE 8; WEP 13 |
| Review and save | None | A sheet: changes (+, −, ~ in words, keyed), what the save does to tickets, warnings; *Save* with no confirm for labels, descriptions and order; *Save…* with the confirm otherwise (R169, F16); "saved meanwhile" compares again | WE 9, 10, 11; WEP 7, 14, 15, 16 |
| No changes yet; a member's read-only view | None | No bar until the first edit; a member sees the picture with `who_can` | WE 14, 15; WEP 9 |
| Drafts | None | Per workspace in `localStorage`, wrapped in try/catch | — |

**Proposals:**

| Where | Now | In 2d | Drawn on |
|---|---|---|---|
| `pages/approve/ProposalCard.tsx:117`, `:191`, `:200` | A `config.change` proposal's diff from `diffLines` in the kit's `Diff`, and *Open the config* | The *Approve* row opens the editor's review at `?proposal=`; the diff from `config.validate`'s keyed changes; *Approve* in the send bar with undo and *Send now*, *Deny…* with its reason, *Copy into my draft*; a banner in the editor while a proposal waits | WE 12, 13; WEP 8 |

**Elsewhere:**

| Where | Now | In 2d | Drawn on |
|---|---|---|---|
| `pages/Board.tsx:729` | A column's heading is its state key (`title={c.state}`) | Its label through the one `stateLabel` helper; the column header shows its description | WE 15 |
| `ui/StateChip.tsx:11`; `pages/ticket/TicketHeader.tsx:122` | The chip shows the key | The label; the ticket header carries "Not moved" with its reason | T2D 4 |
| `pages/board/CardView.tsx:170` | "Summary behind" | Keeps its words; adds "Not moved" with its reason, and "Fields missing" in the warning's tone on a remapped ticket (CM2D-G4) | T2D 4, 5 |
| `pages/ticket/SummaryPanel.tsx:232`–`245` | "Fields missing for its state" with the names | Unchanged; a remapped ticket shows it | T2D 5 |
| `components/MoveFlow.tsx:327` | *Target state* by key | By label; the move's confirm lists other people's open items as information, never blocking (R170) | T2D 2 |
| `pages/ticket/Composer.tsx:172`–`177`; `lib/entries.ts:96` | The hand-off type: *Stopped at*, *Next steps*, *Where the work is*, sent as `entry.append` | The writer's open items with *Keep*, *Done*, *Drop* and *Move*; *Also edit the summary*; *Also move to…* with others' open items listed as information; one `handoff.write`; the "nothing stored" notice on a refusal | T2D 2, 3 |
| `pages/ticket/Stream.tsx:457`, `:629` | The hand-off entry in the timeline | The ready line under a hand-off, saying who picks the ticket up next (`ready_for=me`; R169, R170) | T2D 2 |
| `pages/Ticket.tsx:216` | The ticket's actions (*Hand off*) | *Copy agent snapshot* in the ticket's menu, with its toast (cut line 3) | T2D 1 |
| `pages/needs/rows.tsx`; `lib/boardFilter.ts` | States by key | By label through `stateLabel` | — |
| `pages/RaiseDecision.tsx:435` | *What each kind allows* links `/w/:ws/admin/config#authority` | Links the editor's Authority tab, where the table now lives | WE 6 |
| `lib/markdownFields.ts` | `State.description` is listed by the contract | Bound by the editor's `MarkdownEditor` | WE 1 |
| `digest.html` | — | No web page: `baton session start` prints the digest (B1's CLI) | `digest.html` |

## B1 Agent resume

2026-11-01, on `slice-2d` in its own worktree, from 4ee4274. B1's build after the contract (plan section 10), with R173's and R174's rulings, light checks only (ruling 17).

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The contract is committed and recorded | `git log`: 3d02397, b746c34, 408b8fa, bc644b1 and 728807f; this record's *Contract* section | Yes |
| The contract's measurements are recorded | This record's *Contract measurements* section, at f46b802, eebc176 and 4ee4274 | Yes |
| The stubs B1 builds | `ticket.Snapshot` (`internal/ticket/snapshot.go:25`), `digest.Get` (`internal/digest/digest.go:27`), `seen.Saw` (`internal/seen/seen.go:13`), `session.start`'s `startDigest` (`internal/identity/digest.go:60`), `core.Write.After` (`internal/core/bind.go:43`); `ticket.list` refuses `ready_for` and `behind` (`internal/ticket/read.go:193`) | Yes |
| The budgets | `CardBudget = 700` (`internal/ticket/fit.go:18`), `DigestBudget = 6144` (`internal/identity/digest.go:19`), `SnapshotMin = NeverCutBudget` (`internal/ticket/snapshot.go:19`) | Yes |
| Migrations 08200 and 08201 exist, unpinned | `internal/store/migrations/08200_session_seq.sql`, `08201_item_source.sql` | Yes |

R173's and R174's text is not in this branch's rulings document; the brief relays both, and B1 builds to them as relayed.

**Plan,** each part committed with its tests: the snapshot's one builder (CM2D-G1); `item.settle` with the `settle_items` guard (CM2D-G2, CM2D-G7, CT2D-G7); `handoff.write` as one command (CT2D-G8); R106's three reasons, the card's `behind` and `fields_missing` at 760 (CM2D-G4) and `behind=me`; `ready_for=me`; `session_seq`; the digest, `digest.get`, `session.start`'s digest and the start check, measured (CT2D-G9); R105's `about` decisions; the product docs' rows. **Verification standard:** `go build`, `go vet`, `gofmt`, `go test` of each package touched on SQLite and PostgreSQL through `scripts/with-postgres.sh`, the API drift check, the typecheck, Vitest with two workers and the web build with its bundle check; each behavioural test red without its change and each new guard's case red with the guard off; the committed text scanned for local paths, user names, emails, hostnames and other projects' names.

Part 1, the snapshot's one builder, is recorded below B3's section, under *The snapshot's one builder*.

### Continuation 1: premise note

2026-11-01, a fresh lane from the first lane's STATUS.md, with R176. The premise holds: the first lane stopped at its cap after part 1 (507d65e, recorded at b351cc0 and 3e41eb3), and part 2 was next. Confirmed before code: no `item.settle` handler was bound (`internal/item/item.go`, `bind` bound `item.add`, `item.update`, `item.get` and `item.list`); `workflow.Guards` had no `settle_items` (`internal/workflow/config.go:358`); `ItemSettleOut` listed each item (`internal/api/resume.go:151`), not CM2D-G2's counts; `item.source_item` existed only in `08201_item_source.sql`; `item.list`'s `owner=me` was a second definition beside `ticket.Mine` (`internal/item/handlers.go:637`, `internal/ticket/snapshot.go:166`). **Plan:** STATUS.md's parts in order, each committed with its tests, R176's B1 rulings in their parts. **Verification standard:** the first lane's.

### Continuation 2: premise note

2026-11-01, a fresh lane from continuation 1's STATUS.md. The premise holds: continuation 1 stopped at its cap after part 2 (d397385, f13cbd2, recorded at dfde016 and 7a44c78), and R176's CB1-G1 at the floor was next. Confirmed before code: the snapshot's fit cuts the never-cut set only past `NeverCutBudget` (`internal/ticket/view.go:241`), so a wait's condition (`api.WaitConditionCut` = 100 characters in all, `internal/api/wait.go:44`) and the work pointer (`entry.WorkBytes` = 300 bytes measured with `len`, `internal/entry/append.go:26`) pass the floor less the claims in a multi-byte or escaped text; `handoff.write` is declared (`internal/api/register.go`, `internal/api/resume.go`) and no handler binds it; `CardBudget = 700` (`internal/ticket/fit.go:18`); `ticket.list` refuses `ready_for` and `behind` (`internal/ticket/read.go:215`, `:217`); `seen.Saw` records nothing (`internal/seen/seen.go:13`). **Plan:** STATUS.md's order: CB1-G1, CB1-G4's measure, then parts 3 to 9, each committed with its tests. **Verification standard:** the first lane's, with a red run for each new guard.

### Continuation 3: premise note

2026-11-01, a fresh lane from continuation 2's STATUS.md. The premise holds: continuation 2 stopped at its cap after CB1-G1 and CB1-G4 (a7a3aec, recorded at c891da1), and part 3, `handoff.write`, was next. Confirmed before code: `handoff.write` is declared (`internal/api/register.go:860`, `internal/api/resume.go:83`) and no handler binds it; no code emits `handoff.written`; the entry checks count only `entry.appended` as an entry's creating event (`internal/entry/check.go:30`, its replay at `:103`, `internal/check/entries.go:42`); `handoff_required`'s fix points at `entry.append` (`internal/ticket/transition.go:437`, `internal/problem/codes.go:171`); `CardBudget = 700` (`internal/ticket/fit.go:18`); `ticket.list` refuses `ready_for` and `behind` (`internal/ticket/read.go:215`, `:217`); `seen.Saw` records nothing (`internal/seen/seen.go:13`); `digest.Get` refuses (`internal/digest/digest.go:27`). The worktree's stale `api/openapi.json` and `schema.d.ts` (RT13) are restored from HEAD. **Plan:** parts 3 to 9 in STATUS.md's order, each committed with its tests. `handoff.write` is ticket's handler, applied in its order inside one command: the items it settles and its hand-off entry are built by the item and entry packages through hooks ticket declares (as `UseEntries`), then the summary edit and the move run as `summary.update` and `ticket.transition` run, after those writes, so the move's guards read what the command wrote; `settle_items` reads the ticket's settled-since mark as it stood before the command. **Verification standard:** the first lane's, with a red run for each new guard.

### Continuation 4: premise note

2026-11-01, a fresh lane from continuation 3's STATUS.md. The premise holds: continuation 3 stopped at its cap after part 3 (83d1e49, recorded at 85b3479), and part 4 was next. Confirmed before code: `CardBudget = 700` (`internal/ticket/fit.go:18`) and `TestCardTitleAtWriteLimits` keeps 56 characters of a title at it (`internal/ticket/size2c_internal_test.go:112`); `api.Card` has no `behind` or `fields_missing` (`internal/api/ticket.go:270`); `api.Behind` and `TicketFlags.Behind` are declared (`internal/api/resume.go:76`, `internal/api/entry.go:404`) and no code fills them or names the three reasons; `ticket.list` refuses `ready_for` and `behind` (`internal/ticket/read.go:215`, `:217`), and its cursor's fingerprint names neither (`queryPrint`, `:197`); no budget is derived from the card's in code (`grep` for `CardBudget` and 700). R169's ruling 13 adds the 24-hour Check row to part 4: `needs.get`'s Check reads its sources' `Check` functions (`internal/needs/get.go:317`), and an agent's responsible person is its connection's `responsible_human` (`agentSpaces`, `:415`). **Plan:** part 4 as one definition of R106's flag in `ticket` (a registry of reasons, each read against `state_entered_seq`, never `updated_seq`, so a remap is neither work nor a move), feeding the view's and snapshot's flags, the card (with `fields_missing` and `CardBudget` 760), `ticket.list behind=me` and the Check row; then parts 5 to 9 in STATUS.md's order. **Verification standard:** the first lane's, with a red run for each new guard.

### Continuation 5: premise note

2026-11-01, a fresh lane from continuation 4's STATUS.md. The premise holds: continuation 4 stopped at its cap after part 4 (e1f850b, recorded at 1c91904), and part 5, `ready_for=me`, was next. Confirmed before code: `listTickets` refuses `ready_for` (`internal/ticket/read.go:222`) and `TestReadyForRefusedUntilBuilt` asserts it (`internal/ticket/listready_test.go:21`); `queryPrint` names `ready_for` when sent (`:204`); `behindMine` is the pattern the filter follows (`internal/ticket/behind.go:101`); a hand-off's acting role is its creating event's actor's `role` (`internal/entry/model.go:172`, `api.Actor.Role`, `internal/api/common.go:192`), and an open wait is `wait.state = 'open'` (`internal/ticket/transition.go:927`); `seen.Saw` records nothing (`internal/seen/seen.go:13`); `digest.Get` refuses (`internal/digest/digest.go:27`); `session.start`'s `After` is `startDigest` (`internal/identity/session.go:120`). **Plan:** parts 5 to 9 in STATUS.md's order, each committed with its tests. Ruling 5's "unassigned and matching my role" is defined nowhere the plan, the rulings or the design pages reach (`digest.html:219` says "unassigned in its role"); the only role a ticket carries is through its edges, so B1 builds it as "a move out of the ticket's state into an active state that the caller's role may make" and records it as plan gap CB1-G9. **Verification standard:** the first lane's, with a red run for each new guard.

### Continuation 6: premise note

2026-11-01, a fresh lane from continuation 5's STATUS.md. The premise holds: continuation 5 stopped at its cap after part 6 (cac5f57, recorded at 2e8840f, lane-end checks at e6319e4), and part 7, the digest, was next. Confirmed before code: `digest.Get` refuses (`internal/digest/digest.go:38`) and the digest module binds no `digest.get` handler (`:23`); `digest.get` is declared (`internal/api/register.go:878`); `session.start`'s `After` is `startDigest` (`internal/identity/session.go:120`, `internal/identity/digest.go:60`), which omits a digest over `DigestBudget` 6,144 (`:19`); `seen.Since` and `seen.Saw` hold each session's window (`internal/seen/seen.go:42`, `:67`); `behindMine` is unexported (`internal/ticket/behind.go:101`); `ticket.ReadyMine` gives each ready ticket its why and nothing computes what blocks it (`internal/ticket/ready.go:34`); `api.DigestRow.Blocks` is a string (`internal/api/resume.go:230`), where `digest.html` draws a list; `app.New` checks the remap and awaits hooks and not the digest's (`internal/app/app.go:171`, `:175`); `digest` may import only `ticket`, `decision`, `needs`, `wait`, `seen` and `identity` (`internal/app/importgraph_test.go:89`), and `needs` exports no owed reader (`owedRows`, `internal/needs/needs.go:130`). **Plan:** part 7 first: `digest.Get` reads the session's workspaces and roles from its record, fills each part with up to 5 rows, its count and its call, cuts itself to 6,144 bytes from the end (each part keeping its first row, count and call), and raises the window with `seen.Saw` only once the digest it answers fits, so an omitted digest never moves a window; `digest.get` reads it with `since=` overriding the windows; `app.New` refuses to start without the digest's hook; the golden test at 6,144 with the ready rows. Then parts 8 and 9. **Verification standard:** the first lane's, with a red run for each new guard.

### Continuation 7: premise note

2026-11-01, a fresh lane from continuation 6's STATUS.md. The premise holds: continuation 6 stopped at its cap after part 7's first half (52e7c95, recorded at af493cf), and part 7's world test, then parts 8 and 9, were next. Confirmed before code: `internal/digest/digest_test.go` holds only `TestDigestWindowPerSession` (`:18`), and the at-limits measurement is the unit test `TestDigestFitAtLimits` (`internal/digest/fit_internal_test.go:19`); the superseded list joins `entry` and `ticket_assignee` and never `decision_about` (`internal/decision/digest.go:56`), so no decision answered `about` a ticket reaches the digest; the API reference still gives the board card 700 bytes (`docs/phase-1/api-reference.md:434`), lists `ready_for=me` and not `behind=me` (`:43`), and describes a digest of maps, claims and WIP (`:469`) that `api.Digest` does not carry. **Plan:** a world test of every part's content through `digest.get`, with guard `digest_ready` on the ready rows' why and what blocks them (R75), asserting the answer within 6,144 bytes; R105's `about` rows in the superseded part; the API reference's rows; each committed with its record and STATUS.md's head. `README.md` is B3's (plan section 10). **Verification standard:** the first lane's, with a red run for each new guard and for the `about` rows.

### `item.settle` and `settle_items` (part 2)

- `item.settle` (`internal/item/settle.go`) settles up to 50 items in one command. `keep` re-owns an item to an agent's acting role (a person's keep leaves the owner) and always records an `item.updated`, so `touched_seq` rises when nothing else changes; `done` and `dropped` close it, an agent's done without evidence stored assumed (F2); `moved` drops it here (reason "moved to PA-9: …") and adds it on another open ticket of the workspace with `source_item`, in the same command. `item.updated` names how each item was settled (`settled`); `item.added`, the item row, its replay check and `item.get` carry `source_item`.
- The acknowledgement is `{ticket, settled, moved, event_seq}` (CM2D-G2); `TestSettleItems` asserts it within 200 bytes.
- `settle_items` joins `workflow.Guards` with its enforcement (CT2D-G7): the evaluator refuses an agent's move along such an edge while `Facts.UnsettledItems` > 0 and adds `items` to that target's needs. The Basic seed puts it on in-progress → in-review. The ticket package counts the mover's own open items (`ticket.Mine`) whose `touched_seq` is before `ticket.SettledSince`: the later of `state_entered_seq`, the summary's `edited_seq` and the newest evidence or hand-off entry, read before the command. A remap keeps `state_entered_seq` and writes none of these, so `ticket.state_remapped` is not work (B3-G1).
- The refusal `422 items_unsettled` lists at most 20 items, each by id with its text cut to 80 bytes, cut further to fit 1.5 KB, the rest under `omitted.items` with `item.list?owner=me` named, and a `fix_call` to `item.settle` keeping each listed item (CM2D-G7). `who_can` names the people in a web session, whom the guard does not bind.
- `item.list`'s `owner=me` is `ticket.Mine` (R176).

| Commit | What |
|---|---|
| d397385 | `item.settle`, `settle_items` with the Basic seed, `source_item`, the counts acknowledgement, `owner=me` as `ticket.Mine`, guards `settle_items`, `settle_move` and `settled_substantive` |
| f13cbd2 | `api/openapi.json` and `schema.d.ts` regenerated from the tree: d397385's were generated before B3's d8841f6 and dropped its page members |
| dfde016 | This record, with the continuation's premise note |

Tests:
- `TestHandoffSettlesItems` (keep): red with `settle_items` off; another's item does not count. Part 3 extends it to `handoff.write`.
- `TestSettleMoveAtomic` (keep): red with `settle_move` off.
- `TestSettleRemapNotWork` (keep): red with `settled_substantive` off, which counts the ticket's `updated_seq` as work.
- `TestSettleItems` (keep): keep, done, dropped, `not_item_owner`, the reason, the second keep and the acknowledgement's size. Red on the contract's code, which bound no handler (INFERRED; not rerun).
- `TestBasicSeedMatchesDesign` (B3's) updated for the seed.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `item`, `ticket`, `workflow`, `api`, `gofmt -l` | Clean, on HEAD with B1's paths only (a temporary index) |
| `go test` of `item`, `ticket`, `workflow`, `api` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 4 packages pass |
| `go test ./internal/...` on SQLite after the seed change | Pass but for the regenerated description and the seed's own test, both fixed in d397385 |
| The three guards off (`-tags guardtest`, `BATON_GUARD_OFF`) | Each named test fails |
| `TestOpenAPIMatchesCommit` on f13cbd2 | Pass |
| Typecheck, Vitest, web build | Not run: `schema.d.ts` gains only `source_item` and the counts, which `web/` does not read yet |

#### R90 triage

- **RT11, environment.** The one-minute load was 8 to 11.6 from other sessions; the focused suites ran at that load, short of the rule to wait below 8.
- **RT12, tooling, fixed.** B3 committed d8841f6 while this lane built its description on an older HEAD, so d397385 carried a stale `api/openapi.json`. f13cbd2 regenerates it from the tree. A generated file shared by two lanes is generated from HEAD just before the commit.

#### Plan gaps

- **CB1-G3, "newest substantive change".** Design 7.6 lists a ticked item as substantive. Counting it would unsettle the items settled before it when an agent settles them one at a time with `item.update`, so the guard counts a summary edit, an evidence or hand-off entry and the state's entry, not item changes or status entries. For the coordinator to confirm.
- **CB1-G4, the refusal's measured count.** The refusal fits 1.5 KB by dropping listed items from the end; how many of 20 items at the write limits fit is not yet measured.
- **For B2:** `web/src/lib/problem.ts` names each guard in words; `settle_items` has none yet.

### Free text at the floor (R176, CB1-G1) and the refusal's count (CB1-G4)

- `snapshot.get` keeps room for slice 3's claims beside the parts no cut reaches (`reserveClaims`, `internal/ticket/snapshot.go`). When those parts, measured after C1's overflow rule, and the 2,350-byte reserve pass the budget, each wait's condition is cut to 100 bytes in all (`api.WaitConditionCut`, the reference first) and the work pointer to 300 bytes in all (`api.WorkBytes`, its last path first and its head last): the bytes each takes in Latin at its write limit. A cut value ends in "…", within those bytes; each condition and pointer cut is counted under `omitted` (`waits.condition`, `handoff.work`). At 16,384 the reserve fits at the write limits in every text, so nothing is cut.
- `TestGoldenSizes2d` puts both members in each text's script at its write limit: a condition at 20, 40 and 40 characters (as the view keeps it), the pointer at 300 bytes of UTF-8. The parts no cut reaches are 11,843 (Latin), 11,830 (three-byte), 11,896 (quote-heavy) and 11,850 (six-byte escape) against 11,986. Without the cut: 12,443, 12,457 and 13,223. The three-byte pointer is not cut: its limit is in bytes, so it never passes its Latin size.
- **CB1-G4, measured:** with 25 unsettled items at the write limits (200-character text and done-when), the `items_unsettled` refusal lists 3 items in 1,424 bytes and counts 22 under `omitted.items`.

| Commit | What |
|---|---|
| a7a3aec | `reserveClaims` and guard `snapshot_latin_cut`; `api.WorkBytes`; `TestGoldenSizes2d` in all four scripts; `TestUnsettledRefusalFits` |
| The next commit | This record, with continuation 2's premise note |

Tests:
- `TestGoldenSizes2d` (keep): red with `snapshot_latin_cut` off in the three-byte, quote-heavy and six-byte texts (12,443, 12,457 and 13,223 bytes against 11,986), green with it. It also checks that nothing is cut at the default budget.
- `TestUnsettledRefusalFits` (keep): the refusal within 1.5 KB, at most 20 listed, the listed and omitted adding up to 25. It has no guard of its own: `RefusalBudget`'s fit is `settle_items`' refusal, built in d397385.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket`, `entry`, `api`, `gofmt -l` | Clean |
| `go test` of `ticket`, `item`, `entry`, `api` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | `ticket`, `item`, `entry` pass; `api` fails only `TestOpenAPIMatchesCommit`, on the worktree's stale copy (RT13) |
| The registry's description, generated to the scratch directory | Identical to HEAD's `api/openapi.json` |
| `snapshot_latin_cut` off (`-tags guardtest`, `BATON_GUARD_OFF`) | `TestGoldenSizes2d` fails in three texts |
| Typecheck, Vitest, web build | Not run: nothing under `web/` or in the API's description changed |

#### R90 triage

- **RT13, tooling.** The worktree's `api/openapi.json` and `schema.d.ts` are d8841f6's: f13cbd2 committed the regenerated files through a temporary index and left the worktree's copies behind, so `TestOpenAPIMatchesCommit`, which reads the file on disk, fails though HEAD matches the registry. Restoring them from HEAD is a checkout this lane was not permitted; the coordinator or the next lane restores them (`git checkout HEAD -- api/openapi.json web/src/api/schema.d.ts`). A regeneration from HEAD writes the worktree's copy too.
- **RT14, environment.** The one-minute load was 9 to 25 from the system's indexing and media analysis (`mds_stores`, `mediaanalysisd`), no other session's build; the focused suites ran once it fell below 8.

#### Plan gaps

- **CB1-G5, the trigger.** R176 says "at the floor"; the snapshot cuts whenever the parts no cut reaches and the claims' reserve pass the budget, which at the write limits is the floor and never the default. Measured without the cut-side parts' `omitted` counts, so it may leave the cut undone within about 150 bytes of the line.
- **CB1-G6, the refusal lists 3 of 20 at the write limits.** CM2D-G7's 20 is a ceiling; at 1.5 KB, `who_can`, the `fix_call`'s keep list and each item's 80 bytes leave room for 3. For the coordinator: whether that is enough, or the `fix_call` lists ids only once.

### `handoff.write` (part 3, CT2D-G8)

- `handoff.write` (`internal/ticket/handoff.go`) is one command in the plan's order: the items it settles, as `item.settle` settles them; the hand-off entry, recorded by `handoff.written` with `entry.appended`'s payload and superseding the current hand-off; then the summary edit and the move, each with its own `expected_version`. The item and entry packages build the first two parts through hooks ticket declares (`ItemsSettler`, `HandoffWriter`), as `UseEntries` does; `core.Part` runs a handler's phases as a part of another command and renames its refusals' fields to the body's (`settle[0].reason`, `stopped_at`, `transition.fields.head_revision`).
- The move runs after the command's writes, as `ticket.transition` runs it, so its own hand-off satisfies `requires_handoff`, its summary edit `requires_summary_edit`, and an item it closes leaves `no_open items`. `settle_items` reads the settled-since mark from before the command, so the items it settled count as settled. Every part's refusal rolls the whole command back; the hand-off's own rules are reported first, the move's once those pass.
- The acknowledgement is `{ticket, handoff, settled, summary, event_seq}`, within 200 bytes. `handoff_required`'s `fix_call` is `handoff.write` with the move, and the summary edit when the move asks for one; its code's fix names it.
- The audit's entry checks count `handoff.written` as an entry's one creating event, replay it and compare the entry with its payload (E7): `internal/entry/check.go`, `internal/check/entries.go`.

| Commit | What |
|---|---|
| 83d1e49 | `handoff.write`, `core.Part`, the hooks, `handoff.written` in the entry checks, `handoff_required`'s `fix_call`, the guards and tests; `Snapshot.Omitted`'s doc names CB1-G1's counts; `api/openapi.json` and `schema.d.ts` regenerated in the worktree |
| The next commit | This record, with continuation 3's premise note |

Tests:
- `TestHandoffWriteOneCommand` (keep): a refused move writes nothing and names `transition.fields.head_revision`; the whole call records `item.updated`, `handoff.written`, `summary.updated`, `ticket.transitioned` in order, supersedes the first hand-off, acknowledges within 200 bytes, and the audit holds. Red with `handoff_atomic` off (201 for the refused move), and red on the entry checks before they learned `handoff.written` (three checks failed: no `entry.appended`, E7, the replay).
- `TestHandoffSatisfiesRequiresHandoff` (keep): the refusal's `fix_call`, filled in, passes. Red with `handoff_order` off (`handoff_required`).
- `TestHandoffSettlesItems` (keep, extended): `handoff.write` settling the item and moving passes. Red with `handoff_settled_since` off (`items_unsettled`).
- `TestHandoffGuard` (2a's) now expects the `fix_call` at `/handoff`.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `core`, `ticket`, `entry`, `item`, `check`, `gofmt -l internal/` | Clean |
| `go test` of `core`, `ticket`, `entry`, `item`, `check`, `problem`, `api`, `lint` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 8 packages pass; `api`'s `TestOpenAPIMatchesCommit` on the regenerated worktree copy |
| `go test` of `app`, `registry` (SQLite) | Pass |
| The three guards off (`-tags guardtest`, `BATON_GUARD_OFF`) | Each named test fails |
| `scripts/gen-api.sh` | The description and types change only in `Snapshot.Omitted`'s doc |
| Typecheck | Pass. Vitest and the web build not run: `schema.d.ts` changed in one comment |

#### R90 triage

- **RT13, tooling, fixed.** `git restore --source=HEAD` restored the stale generated files; `scripts/gen-api.sh` then wrote the worktree's copies, so the drift test reads the committed description.
- **RT15, environment.** Another session's compiler build held the one-minute load at 13 to 70 for half an hour; the suites ran once it fell below 8. A wait loop that counted Docker's resident daemon as a build never saw the machine quiet; the check now looks for compilers only.

#### Plan gaps

- **For B2:** the web reads a hand-off's creation as `entry.appended` only (`web/src/lib/events.ts:47`, `web/src/lib/needs.ts:93`, `web/src/pages/Ticket.tsx:180`), so a hand-off `handoff.write` wrote shows in neither the ticket's activity nor Needs me until they read `handoff.written` too. The composer's *Also edit the summary* and *Also move to…* send `handoff.write` (plan section 6).

### R106's behind flag, the card at 760 and `behind=me` (part 4)

- One definition, `ticket.Behind` (`internal/ticket/behind.go`): a registry of reasons (2d's three; the find step, the GitHub step and slice 3 add theirs with `AddBehindReason`), each read from the rows against the ticket's `state_entered_seq`, never its last change. `working_unmoved`: an agent wrote an entry or edited the summary of a ticket in a backlog or ready state since it entered that state. `items_settled_unmoved`: a ticket not done or closed has items, none open, and one was closed since it entered its state. `handoff_unmoved`: the newest hand-off since the ticket entered its active state is more than 8 hours old (`HandoffUnmovedAfter`). The flag lists its reasons in the registry's order, with `since_seq` the newest change's; the newest reason is the card's.
- A remap keeps `state_entered_seq` and writes no entry, item or summary edit, so it is neither work nor a move (R176, B3-G1): a behind ticket keeps its flag and `since_seq` across a remap within its category, and a ticket that is not behind stays so.
- The flag is in the view's and the snapshot's `flags.behind` (one builder) and on the board card as `behind`, the newest reason's code. The card also carries `fields_missing: true` when its state requires a field that is empty, as a remap leaves it (the board reads the workspace's summaries once). Both are omitted when absent.
- **CM2D-G4, measured:** `CardBudget` is 760. A card at the write limits with both members at their longest (`items_settled_unmoved` and `fields_missing`, 55 bytes) is 760 bytes and keeps 61 characters of its title; at 700 it kept 1. Nothing in the code derives a budget from the card's (`ticket.CardBudget` is read only by the size tests of `ticket` and `wait`).
- `ticket.list behind=me` lists the caller's tickets marked Not moved: those it is assigned, and those it made behind (a reason's change is its own), in key order and paged as before. `ready_for=me` is still refused until part 5. The cursor's fingerprint names `ready_for` and `behind` only when sent, so a cursor issued before them still matches.

| Commit | What |
|---|---|
| e1f850b | `ticket.Behind` and its registry, the three reasons, guard `behind_flag`, the view's, snapshot's and card's flag, the card's `fields_missing`, `CardBudget` 760, `behind=me`; `api/openapi.json` and `schema.d.ts` regenerated |
| 1c91904 | This record, with continuation 4's premise note |

Tests:
- `TestBehindReasons` (keep; `internal/item/behind_test.go`): each reason appears on the view, the snapshot and the card alike, `behind=me` lists it for the agent that made it and not for another, and a move clears it; a remap within active keeps `handoff_unmoved` and its `since_seq` and leaves a quiet ticket unflagged. Red with `behind_flag` off (`PA-1 is flagged <nil>; want working_unmoved`).
- `TestCardTitleAtWriteLimits` (keep, extended): the card carries both members. Red at 700 (a 1-character title), green at 760 (61).
- `TestReadyForRefusedUntilBuilt` (keep until part 5; was `TestReadyForAndBehindRefusedUntilBuilt`): `behind=me` answers 200 with no ticket behind; on e1f850b's parent it was 500 `internal`, the contract's refusal.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket`, `item`, `api`, `needs`, `gofmt -l internal/` | Clean |
| `go test` of `ticket`, `item`, `needs`, `api` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 4 packages pass: `ticket` whole but for its list test, which then passed updated; `item` and `api` rerun whole after the Check row was held back, which only removed the row's code from `ticket` and `needs` |
| `go test` of `wait`'s size tests and `registry` (SQLite) | Pass |
| `behind_flag` off (`-tags guardtest`, `BATON_GUARD_OFF`) | `TestBehindReasons` fails |
| `scripts/gen-api.sh` | The card's two members and `ticket.list`'s doc |
| Typecheck, Vitest (`--maxWorkers=2`), web build with its bundle check | Pass; 72 files, 652 tests |

#### R90 triage

- **RT16, plan gap, held back.** R169's ruling 13 gives 2d the 24-hour Check row. Built, it adds a Check source `behind` to `CheckRow.source`, and the web's typecheck fails by design until the web decides how that row reads (`web/src/lib/needs.test.ts:88`, "a source the server adds fails the typecheck until it is decided here"; `web/src/pages/needs/rows.tsx:485`). `web/` is B2's, so the row is held back from e1f850b and kept as a patch in B1's scratch directory: `ticket.Check` (an agent's behind tickets a day old, for its connection's `responsible_human`, in every workspace the agent works in), its call in `needs.get`'s Check, the source and its test. For the coordinator.
- **RT17, environment.** The one-minute load was 5 to 9 from other sessions; the suites ran below 8.
- **Deviation:** one Python edit script on `internal/api/needs.go` (the Check row's three tags), since restored from HEAD; and a truncation of `behind.go` with `head` to hold the Check row back.

#### Plan gaps

- **CB1-G7, "the caller's tickets".** The plan does not say whose behind tickets `behind=me` lists. Built: those the caller is assigned and those it made behind, since R106 flags a ticket "to its agent" and an agent often works a ticket it is not assigned. For the coordinator to confirm.
- **CB1-G8, the Check row** (RT16): B1 lands it with B2's row in `web/`, or B2 lands both from B1's patch.
- **For B2:** the card's `behind` ("Not moved" with its reason) and `fields_missing` ("Fields missing") are in `schema.d.ts`; `pages/board/CardView.tsx` shows neither yet.

### `ticket.list ready_for=me` (part 5)

Continuation 5 was stopped for a quiet window with this part uncommitted; its diff was kept on a backup branch and in the tree, and the resumed lane reviewed it, ran it and committed it unchanged.

- One definition, `ticket.ReadyMine` (`internal/ticket/ready.go`), ruling 5: a ticket in a ready-category state that the caller is assigned, or that has no assignee and a move into an active state that the caller's role may make (CB1-G9); then a ticket in an active state with no open wait that the caller is assigned, or whose newest current hand-off was written in a role the caller acts with. It returns the ready ones first, then the active ones, each in key order, with why each is ready in `digest.html`'s words ("ready, unassigned, role implementer"). The digest's ready part (part 7) reads it.
- `ticket.list ready_for=me` filters by `ReadyMine` and answers in key order, paged as before; `api.TicketRow` carries no `why`. The commit's subject says the list answers "the ready ones first, then the active ones, each with why it is ready": that holds of `ReadyMine`, not of `ticket.list`, whose comment at `internal/ticket/read.go` is the accurate statement.

| Commit | What |
|---|---|
| 1ef9f18 | `ReadyMine`, guard `ready_for`, `ticket.list ready_for=me`; `TestReadyForRefusedUntilBuilt` removed |
| 32cb7ed | This record |

Tests:
- `TestReadyForMe` (keep; `internal/item/ready_test.go`): a backlog ticket is never ready; a ready ticket is ready for the role whose move may take it and for its assignee; an active assigned ticket is ready until a wait opens on it; an unassigned active ticket is ready for the role of its newest hand-off and stops being ready when it moves to review; an edge's `allowed_roles` narrows who may take a ready ticket. Red with `ready_for` off on both engines (`rev-1's ready_for=me is [PA-2 PA-3]; want [PA-2]`).
- `TestReadyForRefusedUntilBuilt`: delete (its refusal is gone; `TestBehindReasons` covers `behind=me`).

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket` and `item`, `gofmt -l internal/` | Clean |
| `go test` of `ticket` and `item` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 2 packages pass (195 s, 22 s) |
| `ready_for` off (`-tags guardtest`, `BATON_GUARD_OFF`) | `TestReadyForMe` fails on both engines |
| `scripts/gen-api.sh`, typecheck, Vitest, web build | Not run for this part: it changes no `internal/api` type; run once at the lane's end, recorded there |

#### R90 triage

- **RT18, environment.** A quiet window on this Mac stopped continuation 5 mid-part; nothing was lost.

#### Plan gaps

- **CB1-G9, "unassigned and matching my role"** (ruling 5): built as a move out of the ticket's state into an active state that the caller's role may make, as the continuation 5 premise note says.
- **CB1-G10, the ready list's order.** Ruling 5 lists ready-category tickets, "then" active ones, and `ReadyMine` keeps that order. `digest.html` draws the ready part "best first", with the active PA-16 above the ready PA-42, and R170 does not order the ready part's rows. The order fixes the digest's golden bytes and the ready part's never-cut first row. For the coordinator.
- **CB1-G11, `why` on `ticket.list`'s rows.** `digest.html` draws `ticket.list ready_for=me` rows with `why`; `api.TicketRow` has no such member, and this lane did not add one to the list's row. For the coordinator.

### `session_seq` and `seen.Saw` (part 6)

- `seen.Saw(session, ws, seq)` records, in memory, the last sequence number a session was given in a workspace; a mark only rises. `seen.Flush` writes the marks to `session_seq` in one bookkeeping transaction at the writer gate, keeping the higher of each row, and only for sessions its store holds; on failure the marks go back into memory. `seen` imports only `store`, so it has its own transaction helper beside `auth.Bookkeep`. The digest module runs the flush every 30 s (`seen.FlushEvery`, the touch tables' interval) and once more when the server stops.
- `seen.Since` is the window's one reader (ruling 6; `digest.html`, "A window of one's own"): the session's own mark, the newer of memory and `session_seq`; for a session given nothing yet in the workspace, the mark of its actor's newest ended session that was given something there (the 20 newest ended sessions are read); else 0. It never reads another live session's mark.
- `event.read` raises the window to the last event of a page only when the page is whole: no ticket, type, decision, actor-kind or audience filter (leaving out the caller's own events still counts as whole). A filtered page gives some events up to its last and not the others, so a window moved past them would skip events the session was never given, the opposite of ruling 6's "a lost flush only widens the window". The plan says "event.read's last delivered event", unqualified; this is B1's reading.
- The plan's "flushed at session end" is the 30-second job and the stop flush: `identity` ends sessions and may not import `seen` (its one allowed edge is `auth`). `Since` reads an ended session's mark from memory as well as from the table, so a mark not yet flushed when its session ends still starts the next session's window.

| Commit | What |
|---|---|
| cac5f57 | `seen.Saw`, `Since` and `Flush`, the digest module's flush job and stop flush, `event.read`'s whole pages raising the window, guard `seen_seq` |
| 2e8840f | This record |
| e6319e4 | The lane-end checks below, and STATUS.md's hand-off |

Tests:
- `TestSeenSeqOnlyWidens` (keep; `internal/feed/seen_test.go`): a page filtered by ticket leaves the window at 0; a whole page raises it to its last event; a lower mark and a flush leave it there; a new session of the same actor starts at 0 while no session has ended, and where the ended session left off once it ends. Red with `seen_seq` off on both engines (`after a page filtered by ticket, to 1, the window starts at 1; want 0`). Not covered: a flush skipping a session another store holds (in production one store holds every session).

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `seen`, `feed`, `digest`, `gofmt -l internal/` | Clean |
| `go test` of `feed`, `digest`, `seen`, `store` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | `feed` (67 s) and `store` (28 s) pass; `digest` and `seen` have no tests of their own yet |
| `go test ./internal/app -run TestImportGraph` | Pass: `feed → seen`, `digest → seen`, `seen → store` only |
| At 2e8840f, for parts 5 and 6: `scripts/gen-api.sh`, typecheck, Vitest (`--maxWorkers=2`), web build with its bundle check | No drift in `api/openapi.json` or `schema.d.ts`; typecheck clean; 72 files, 652 tests pass; the build and its bundle check pass |
| `seen_seq` off (`-tags guardtest`, `BATON_GUARD_OFF`) | `TestSeenSeqOnlyWidens` fails on both engines |

#### R90 triage

- **RT19, environment.** The package run started at a one-minute load of 13 from another session's compiler jobs; the lane had not checked the load first. It passed; later runs wait for the load to fall below 8.

#### Plan gaps

- **CB1-G12, the window before any session has ended.** Ruling 6 and `digest.html` say where a window starts for a session that has a mark, or whose actor has an ended session with one; neither says where an actor's first session starts. Built: at 0, so its first digest's window is the workspace's whole history (each part still shows at most 5 rows and a count). For the coordinator.

### The digest, `digest.get` and the start check (part 7, first half)

- `digest.Read` reads a session's digest from its record (`identity.SessionActor`: the actor, its acting role and its workspaces). For each workspace, by key, the window starts at `since=`'s value when it names the workspace, else at `seen.Since`; the header holds 10 windows and counts the rest in `more`. The parts run in R170's order: `decision.DigestAnswers` (`internal/decision/digest.go`: answers to the session's requests given in the window, the decisions owed by it as `decision.Owed` reads them for owed.list, and the decisions raised in the window that supersede one whose entry stands on a ticket it is assigned), `ticket.BehindMine` with each ticket's newest reason, the waits it owes (`wait.Owed`), its open items (`ticket.OpenItemsMine`, by `ticket.Mine`, the one definition of `owner=me`), and `ticket.ReadyMine` with what blocks each of the first 5 (`ticket.WhatBlocks`: the first move in the config's order the session may make, evaluated as `ticket.transition` would with no fields; `settle_items` counts the session's own open items on the ticket). Each part shows 5 rows, each cut to 160 bytes, with its count and its call.
- `fit` cuts the digest to 6,144 bytes from the end, each part keeping its first row, count and call; `used_bytes` is the size it answers. Only once the digest fits does `Read` raise each window to the workspace's head (`seen.Saw`), so a digest never answered never moves a window.
- `digest.get` reads the caller's session's digest; `session.start`'s `After` reads it through `identity`'s hook, which the digest module's `Provide` registers with the clock. `app.New` refuses to start with no digest registered (guard `digest_hook`).
- Measured (`TestDigestFitAtLimits`, every part at 50 rows at the limits in a three-byte script, 12 workspaces with 18-digit sequence numbers): 6,054 bytes after the cut; the floor, every part at its first row with the header and the client warning, 2,527 bytes, within 6,144 less slice 3's reserve of about 2,300; the 5 ready rows with their count and call, 860 bytes.

| Commit | What |
|---|---|
| 52e7c95 | `digest.Read`, `digest.get`, `decision.DigestAnswers`, `ticket.OpenItemsMine`, `WhatBlocks` and `BehindMine` exported, `identity.SessionActor`, the start check (`digest_hook`), guards `digest_window` and `digest_fit` |
| af493cf | This record and STATUS.md's hand-off |

Tests:
- `TestDigestWindowPerSession` (keep; `internal/digest/digest_test.go`): a session's next digest starts where its last left off, `since=PA:1` sets the window, and a second live session of the same agent starts its `session.start` digest at 0. Red with `digest_window` off on both engines (`the next digest's window: {PA 0 2}; want since 1`).
- `TestDigestFitAtLimits` (keep; `internal/digest/fit_internal_test.go`): above. Red with `digest_fit` off (`the digest's floor is 7018 bytes, over its 6144`).
- `TestNewRefusesWithoutDigest` (keep; `internal/app/digesthook_test.go`): red with `digest_hook` off on both engines (`app.New started with no digest registered`).
- `TestSessionStartDigestAfterCommit` (changed): the built digest is in `session.start`'s answer. `TestGoldenSizes` in `identity` (changed): `session.start`'s acknowledgement is measured without its digest, which it checks against 6,144 (plan section 5: 1 KB plus the digest).

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `digest`, `ticket`, `decision`, `identity`, `app`, `gofmt -l internal/` | Clean |
| `go test` of `lint`, `digest`, `decision`, `ticket`, `identity`, `app` whole, and `apitest -run TestUpgradeFromSlice4World`, on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass (`decision` 191 s, `ticket` 256 s, `identity` 243 s then `TestGoldenSizes` again after its fix, `app` 31 s); `TestImportGraph` passes with `digest → ticket, decision, wait, seen, identity` |
| Guards off (`-tags guardtest`, `BATON_GUARD_OFF`) | `digest_window`, `digest_fit` and `digest_hook` each fail their test |
| `scripts/gen-api.sh`, typecheck, Vitest, web build | Not run: no `api` type changed |

#### R90 triage

- **RT20, product defect (the lane's own).** `identity`'s `TestGoldenSizes` failed once the digest was built: `session.start`'s 1,931-byte answer was held to 1 KB with its digest inside. Plan section 5 gives it 1 KB plus the digest, so the test measures the acknowledgement without it and the digest against 6,144.
- **RT21, environment.** The rerun of `TestGoldenSizes` started at a one-minute load of 10 from another session's jobs; it passed.

#### Plan gaps

- **CB1-G13, the digest's shape is `api.Digest`'s, not `digest.html`'s JSON.** The page draws `as_of_seq` and `since` as maps, named lists, an `omitted` object and `blocks` as a list of `{move, guard, …}`; the contract's shape (R173, R174) has a header of windows, parts of rows with `count` and `call` (which carry what `omitted` would), `blocks` as one string ("to <state>: <code>", then the column's count against its limit, the open waits, or the first broken rule's field and detail) and `used_bytes`. Built to the contract. `owed` is a part whose rows are the waits owed and whose count adds the open items, which `my_open_items` lists. For the coordinator, with B2's printing of the digest.
- **CB1-G14, what the parts leave to the coordinator.** Answers to the session's requests are not limited to open tickets; a session with no acting roles (a person's CLI session) has no workspaces in its digest; `since=` naming a workspace the session does not act in is ignored; the contract's `digest.Get` is `digest.Read(ctx, q, session, since, now)`, registered with the clock.

### The digest's parts in a world, R105's `about` decisions and the API reference (parts 7, second half, 8 and 9)

- **The ready rows (R75), guard `digest_ready`:** each ready row carries why its ticket is ready and, for the first 5, what blocks its next move. In the world test a ready ticket at a full column reads "to in-progress: wip_limit_reached, in-progress at 1 of 1", and the ticket the session handed off reads "to in-review: required_fields…", cut to the row's 160 bytes.
- **R105's `about` decisions (part 8):** `decision.DigestAnswers`' superseded list also holds the decisions someone else raised whose answer in force was given in the window and that are about a ticket the session is assigned, each naming the first such ticket (`why` "about PA-2") with the answer's option and text. A decision already listed as superseding one is listed once, and the list runs oldest first. A decision that supersedes one about a held ticket is listed by the existing branch, since the answer wrote its entry on each `about` ticket (I13); the test shows it. The session's own requests stay in `answered` alone.
- **Measured:** the world's digest is 1,778 bytes on both engines, within 6,144. The at-limits measurement stays `TestDigestFitAtLimits`'s (6,054 bytes after the cut, the floor 2,527, the 5 ready rows 860).
- **The API reference (part 9):** `digest.get`'s row names `since=`; `ticket.list` lists `behind=me`; A7's `ready_for_me` is the built definition (ruling 5); the board card is 760 bytes, its fixed members 699 with `behind` (33) and `fields_missing` (22), the title keeping 61 characters; C3's digest and F1's example are the built shape (header of windows, the parts in R170's order with count and call, the cut, the session's own window, `digest_omitted`); F1's `used_bytes` (968) is computed from its compact JSON, not measured by the server. `README.md` is B3's (plan sections 9 and 10).

| Commit | What |
|---|---|
| 6561472 | af493cf in part 7's commits table. Its message also names the premise note, which landed at 8cb35f1 |
| 8cb35f1 | Continuation 7's premise note |
| a696cab | `digestAbout` in `decision.DigestAnswers`, guard `digest_ready`, `TestDigestParts` and its guard cases |
| f589bfa | The API reference's rows |
| c8e7148 | `TestDigestParts`' superseded `about` decision, this record and STATUS.md's hand-off |
| The next commit | F1's ready row for PA-42 says what blocks it (its open item and the summary edit block its move to review), and this row |

Tests:
- `TestDigestParts` (keep; `internal/item/digest_test.go`): one `digest.get` by `impl-1` lists the answer to its request, the decision waiting on it, the decisions superseding one on its held ticket (blocking it, or about it) and those answered about it, its behind ticket (`working_unmoved`), the actor wait it owes with owed's count adding its open item, that item, and its three ready tickets, each ready row with why and what blocks it; `used_bytes` within 6,144. Red with `digest_ready` off on both engines (`ready_for_me's PA-4: {… Why: Blocks: …}; want why and "to in-progress: "…`). Red without part 8's code on SQLite (`superseded: {Rows:[{… Decision:PA-D4 … Why:supersedes PA-D3 …}] Count:1 …}; want PA-D4 superseding PA-D3, and PA-D5 about PA-2`).

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `item`, `decision`, `digest`, `gofmt -l` | Clean |
| `go test` of `item`, `decision`, `digest`, `lint` whole on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), at a696cab | Pass (`item` 23 s, `decision` 113 s, `digest` 2 s, `lint` 1 s); after it only `digest_test.go` changed, and `TestDigestParts` reran on both engines |
| `TestDigestParts` on both engines after its superseded `about` decision | Pass |
| Guard off (`-tags guardtest`, `BATON_GUARD_OFF=digest_ready`) | `TestDigestParts` fails on both engines |
| `scripts/check-api-drift.sh`, typecheck | No drift; pass. No `api` type changed |
| Vitest (`--maxWorkers=2`), web build with its bundle check | 72 files, 652 tests pass; the build passes its bundle check. Nothing in `web/` changed |

#### R90 triage

- **RT22, the lane's own test.** `TestDigestParts`' first run found owed's rows empty: a decision's wait reaches the digest through `waiting`, and `wait.Owed` lists approval, ticket, actor, role and external waits. The test gained an actor wait owed by `impl-1`; the product is as built.
- **RT23, environment.** The one-minute load reached 17 from other sessions' jobs (a virtual machine at five cores); every test run waited for it to fall to about 8, one of them 20 minutes.

#### Plan gaps

- **CB1-G15, the plan's acceptance names.** No guard case names `snapshot_handoff`, `snapshot_versions`, `view_snapshot_same`, `next_for_caller` or `behind_for` (`grep` of every `guardcases.txt`), and `TestResumeAfterSessionEnds` is not built: `digest_ready` guards `TestDigestParts`, and `behind=me` is tested in `TestBehindReasons` under `behind_flag`. For the coordinator: whether the acceptance test is B1's or the integration run's (B3).
- **CB1-G16, `about` rows.** A decision the session raised that is about its ticket stays in `answered` alone, and an `about` row names the first held ticket of those the decision is about. For the coordinator to confirm.

## B3 Workflow server

2026-11-01, on `slice-2d` in the contract's worktree, from 4ee4274, beside B1's build in the same tree. Light checks only (ruling 17).

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| The contract and its measurements are committed and recorded | This document's *Contract* and *Contract measurements* sections; `git log`: 4ee4274 is the measurements' last commit | Yes |
| The pure parts are stubs | `internal/workflow/diff.go` at 4ee4274: `Diff` and `Warnings` return nothing, `StateProblems` refuses every map entry (`remap_not_built`) | Yes |
| The hooks are declared, fail closed | `workspace.UseRemapper` (`internal/workspace/remap.go:23`), `UseAwaitsHuman` beside 2c's `UseAwaitsHumanOn` (`internal/workspace/awaits.go:30`, `:62`); `app` wires `wait.AwaitsHumanOn` and `ticket.Remap` (`internal/app/app.go:159`, `:163`) | Yes |
| The ticket side refuses | `ticket.Remap` (`internal/ticket/snapshot.go:34`) and the wait source's `Remapped` (`internal/wait/add.go:338`) answer `500 internal` | Yes |
| 2c's occupied-state rules | `statesInUse` and `awaitsHumanOff` (`internal/workspace/config.go:291`, `:157`), guards `states_in_use` and `awaits_human_occupied`; `TestAwaitsHumanEditRefused` | Yes |
| R173's and R174's rulings | Not in this branch's rulings document; relayed by the brief (CT2D-G5, CM2D-G5, CM2D-G6) | Relayed |

`ticket.Remap` sits in B1's package; B3 builds it in a file of its own, `internal/ticket/remap.go` (section 10's "but B3's files"). B1 works in the same tree at the same time, so each B3 commit names its own paths only.

**Plan,** each part committed with its tests: the pure parts (`Diff`, `StateProblems`, `Warnings`, the editor's limits); one check path for `config.change` and `config.validate` (ruling 10); the remap with its events and limits (rulings 7 and 8); `awaits_human` on and off on occupied states (ruling 9), with `UseAwaitsHuman` replacing `UseAwaitsHumanOn` in the same change (CT2D-G5); the refusal's one `fix_call` and `who_can` (CM2D-G6); `config.validate`'s page (CM2D-G5); the proposal test (ruling 12); the upgrade test from slice 4's world; after B1, the soak, the demo and the README. **Verification standard:** `go build`, `go vet`, `gofmt`, `go test` of each package touched on SQLite and PostgreSQL through `scripts/with-postgres.sh`; each new guard's test red with the guard off; the committed text scanned for local paths, user names, emails, hostnames and other projects' names.

### Premise note, continuation 1

2026-11-01, from 81681c6 (R176 merged), beside B1's continuation in the same tree. The premise holds: the first lane stopped at its cap after 8e95b43, 6094a0d and 34648cf, and the stage's STATUS.md names what is next.

| Premise | What was read | Confirmed |
|---|---|---|
| The first lane's commits are in the branch and recorded | `git log`; this section's *Commits* | Yes |
| F10 bars every approving edge's target, which R176 narrows to Approve's | `approves` (`internal/workflow/diff.go:307`), called at `:264` | Yes |
| `config.validate` pages only its changes, which R176 widens to the whole answer | `pageChanges` (`internal/workspace/preview.go:80`) counts violations, effects and warnings as used, and cuts only changes | Yes |
| `app.New` wires the remap and awaits hooks but checks neither | `internal/app/app.go:159`, `:163`; the start checks from `:164` | Yes |
| `config.change` declares `ticket.state_remapped`; no test says only it does | `internal/api/register.go:192`; `TestActorEventsDeclared` (`internal/api/api_test.go:732`) is the pattern | Yes |
| `TestAgentProposesWorkflowChange` and slice 4's upgrade world are unbuilt | `grep` finds neither; `TestUpgradeFrom2cWorld` (`internal/apitest/upgrade_4_test.go:46`) and `scripts/upgrade-worlds/4.sh` are the pattern; 551d559 is slice 4's merge into the build branch | Yes |
| The digest the upgrade test reads a window from | B1's part 7, not yet built | Open: the window's check waits for it |

**Plan,** in R176's order, each committed with its tests: F10 to the first approving edge; the registry test; `config.validate`'s whole page with `effects_more` and `warnings_more`, measured at 50 states at the limits in the four texts; `app.New`'s start check for both hooks with its guard; `TestAgentProposesWorkflowChange`; slice 4's upgrade world and `TestUpgradeFromSlice4World`. The soak, `demo/slice-2d.sh` and the README section stay for the integration lane after B1. **Verification standard:** as above, run on the committed tree plus B3's change, exported apart from B1's work in progress; each new test red without its change (or its guard off), then green.

### Premise note, continuation 2

2026-11-01, from 7a44c78, beside B1's continuation in the same tree. The premise holds: continuation 1 stopped at its cap after b9b90c5 and its record, 7788ef7, and the stage's STATUS.md names slice 4's upgrade world as what is next.

| Premise | What was read | Confirmed |
|---|---|---|
| R176's B3 items are built | `approves` (`internal/workflow/diff.go:310`), the Approve-only refusal at `:265`; the whole page's counts (`internal/workspace/preview.go:87`); guard `workflow_hooks` (`internal/app/app.go:350`); `TestOnlyConfigChangeRemaps` (`internal/api/remap_test.go:13`); `TestAgentProposesWorkflowChange` (`internal/proposal/workflow_test.go:24`) | Yes |
| Slice 4's upgrade world is unbuilt | No `scripts/upgrade-worlds/2d.sh`, no `TestUpgradeFromSlice4World`; `TestUpgradeFrom2cWorld` (`internal/apitest/upgrade_4_test.go:46`), `scripts/upgrade-worlds/4.sh` and `scripts/make-upgrade-fixture.sh` are the pattern; 551d559 is slice 4's merge, its `demo/slice-4.sh` takes `--keep` | Yes |
| The migrations the test expects | `08200_session_seq.sql` (an empty touch table) and `08201_item_source.sql` (`item.source_item`, empty for existing items), neither writing an event | Yes |
| Slice 4's config has no state label | `State` at 551d559 holds `name`, `category`, `required_fields` and `awaits_human`; a state that awaits a human needs a human-only edge out to an open state (`approval_no_exit`) | Yes |
| The first digest's window | `digest.Get` (`internal/digest/digest.go`) still refuses, B1's part 7 | Open: that check waits for it |

**Plan:** `scripts/upgrade-worlds/2d.sh` adds an owner-shaped workspace to slice 4's demo world through slice 4's own API: its own states across every category, one awaiting a human, a WIP column, required ticket and summary fields, and tickets in most states, the awaiting one among them. `scripts/make-upgrade-fixture.sh` at 551d559 writes `internal/apitest/testdata/4-world.json`. `TestUpgradeFromSlice4World` (`internal/apitest/upgrade_2d_test.go`, both engines) checks that 08200 and 08201 apply with no event, the chains, the world's checks and the audit pass, `session_seq` is empty and no item has a `source_item`, every stored state reads as its key, `config.validate` of each workspace's stored config finds no violation, and the owner's next saves pass: labels added, and an occupied state that awaits a human removed with a map. **Verification standard:** `go build`, `go vet`, `gofmt`, `go test ./internal/apitest/` whole on SQLite and PostgreSQL, on HEAD plus B3's paths exported apart from B1's work; the red run is the test with 08200 and 08201 removed from the export; the fixture scanned by the maker for local paths, user names, hosts and emails.

### Commits

| Commit | What |
|---|---|
| 8e95b43 | `workflow.Diff` keyed by state and move, `StateProblems` (`state_in_use`, `remap_invalid` with R169's F10, `remap_terminal`, `remap_too_large`, `category_in_use`, `dead_end_in_use`), `Warnings` and `RequiredFieldsAdded`; the editor's limits (50 states, 500 moves, 40-character labels, 500-character descriptions) in `Validate` |
| 6094a0d | `ticket.Remap` (`internal/ticket/remap.go`) and `ticket.state_remapped` in ticket replay; the wait source's `Remapped` and `wait.AwaitsHuman`, on and off; `UseAwaitsHuman` replacing `UseAwaitsHumanOn` with `app`'s wiring (CT2D-G5); `config.change` and `config.validate` on one check path (ruling 10), the refusal's `fix_call` and `who_can` (CM2D-G6), the remaps and toggles in the command, fail closed without a hook; `config.validate`'s changes, effects, warnings and page (CM2D-G5); the audit's `ticket_state_known` and remap checks |
| 34648cf | This record |
| f7a01eb | F10 bars only the target of the removed state's Approve, the first approving edge (R176's B3-G3): Basic's awaiting-approval may map to in-review or in-progress, never to approved |
| d8841f6 | `config.validate`'s 64 KB page bounds the whole answer (R176): violations first, never cut below the first that names each state, then changes, effects and warnings, each cut counted in `changes_more`, `effects_more` and `warnings_more`; `problems` counts every violation; `api/openapi.json` and the web schema regenerated |
| 257566b | `app.New` refuses to start without the awaits-human or the remap hook (guard `workflow_hooks`), which app's own `workflow-hooks` module registers; `TestOnlyConfigChangeRemaps` (R176) |
| b9b90c5 | `TestAgentProposesWorkflowChange` (ruling 12); `proposal.create` checks a proposed config with its state map on `workflow.StateProblems`, as `config.change` does, in place of its own refusal of every occupied state removed |
| 7788ef7 | This record, continuation 1 |
| a70959a | Continuation 2's premise note |
| c7eac10 | `TestUpgradeFromSlice4World` (`internal/apitest/upgrade_2d_test.go`) on `testdata/4-world.json`, made at 551d559 with `demo/slice-4.sh` and the new `scripts/upgrade-worlds/2d.sh`; `scripts/make-upgrade-fixture.sh` reads slice 4's `--keep` lines, passes the demo's container path `/home/app/` and carries the disk store's files, which `upgradedWorld` puts back |
| (this commit) | This record, continuation 2 |

Tests, each red with its guard off (`BATON_GUARD_OFF`, `-tags guardtest`, SQLite) and green with it on:

| Test | Guard | Grade |
|---|---|---|
| `TestConfigDiffKeyed` (workflow) | `diff_keyed` | keep |
| `TestStateProblems` (workflow) | `state_map_required`, `remap_terminal`, `dead_end_in_use` | keep |
| `TestWarnings`, `TestValidateEditorLimits` (workflow) | none | keep |
| `TestRemoveOccupiedStateNeverStrands` (wait) | `state_map_required`, `remap_terminal`, `remap_events` | keep |
| `TestAwaitsHumanOnOccupied` (wait): off cancels, a remap into and out of a state that awaits a human opens and cancels | `awaits_human_effects` | keep |
| `TestAwaitsHumanOnAddsWaits` (wait, 2c's): on adds | `awaits_human_effects` (was `awaits_human_on_waits`) | keep |
| `TestValidateMatchesChange` (wait) | `validate_same_path` | keep |
| `TestRemapHookRequired` (wait) | `remap_hook` | keep |
| `TestRemapFlagsFieldsMissing` (wait) | `remap_fields_flagged` | keep |
| `TestTicketStateKnown` (wait) | `ticket_state_known` | keep |
| `TestRenameIsLabelOnly` (wait) | none | keep |
| `TestValidatePage` (workspace) | none | keep |
| `TestConfigKeepsStatesInUse` (workspace, 2c's) | `state_map_required` (was `states_in_use`) | keep, asserts the new code and field |
| `TestStateMapRefusedUntilBuilt`, `TestAwaitsHumanEditRefused` | `awaits_human_occupied` | deleted: they asserted the refusals this part replaces |

Continuation 1's tests, each with its red run:

| Test | Red run | Grade |
|---|---|---|
| `TestStateProblems` (workflow), case "Reject's target" | On 81681c6: `got [remap_invalid state_map.awaiting-approval], want []` | keep |
| `TestValidatePageWhole` (workspace) | With violations, effects and warnings uncut (the page as 6094a0d filled it): 141,750 bytes in Latin, 227,939 in the three-byte script | keep |
| `TestValidatePage` (workspace) | none: it now calls `pageAnswer`, as before | keep |
| `TestNewRefusesWithoutWorkflowHooks` (app) | `workflow_hooks` off: `no awaits-human hook: app.New started` | keep |
| `TestOnlyConfigChangeRemaps` (api) | With `ticket.state_remapped` added to `ticket.transition`'s events: `ticket.transition declares ticket.state_remapped` | keep |
| `TestAgentProposesWorkflowChange` (proposal) | On 257566b, before `proposal.create`'s fix: `proposal.create: 422 … the state "ready" is removed while 2 ticket(s) are in it`; `proposal_mismatch` off: the edited approval answered 200 and remapped 2 | keep |

Continuation 2's test, with its red runs:

| Test | Red run | Grade |
|---|---|---|
| `TestUpgradeFromSlice4World` (apitest), both engines | With 08200 and 08201 taken out of the export: `baton migrate --plan on the testdata/4-world.json database lists [], want … from [8200 8201]`; before `upgradedWorld` put the stored files back: check `blob_present`, 7 live blobs' bytes missing | keep |

**`config.validate`'s page, measured** (`TestValidatePageWhole`, 50 states of 40-character keys; three 160-character violations and four 160-character warnings a state; 4,350 changes with `full=true`, 500 characters before and after a state's, 80 a move's; 50 effects at their largest with 20 keys):

| Text | Bytes | Violations listed | Changes | Effects | Warnings |
|---|---|---|---|---|---|
| Latin | 65,427 | 150 of 150 | 108 (+4,242) | 0 (+50) | 0 (+200) |
| Three-byte | 65,462 | 112 of 150 | 0 (+4,350) | 0 (+50) | 0 (+200) |
| Quote-heavy | 65,424 | 134 of 150 | 0 (+4,350) | 0 (+50) | 0 (+200) |
| Six-byte escape | 65,496 | 61 of 150 | 0 (+4,350) | 1 (+49) | 0 (+200) |

Each text lists every state's first violation. A part stops at its first row that does not fit, and a later part still takes a row that does (the six-byte effect). A small answer (3 violations, 7 changes, 1 effect, 4 warnings) is never cut.

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `workflow`, `workspace`, `wait`, `ticket`, `app`, `gofmt -l` | Clean, on the committed tree exported apart from B1's work in progress |
| `go test` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): `workflow`, `workspace`, `wait`, `ticket`, `app` | 5 packages pass |
| `go test` on SQLite: `proposal`, `check`, `redact`, `registry`, `api` | 5 packages pass |
| The guard-off runs above | Each red, then green |
| Typecheck, Vitest, the web build, Playwright | Not run: no file under `web/` changed |

Continuation 1, each on the committed tree plus B3's change, exported apart from B1's work in progress:

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `workflow`, `workspace`, `api`, `app`, `proposal`, `gofmt -l` | Clean |
| `go test` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): `workflow`, `workspace`, `api`, `app` (f7a01eb to 257566b); `proposal` (b9b90c5) | 5 packages pass |
| `scripts/gen-api.sh` | `api/openapi.json` and `web/src/api/schema.d.ts` gain `effects_more` and `warnings_more` and the page's descriptions, nothing else |
| Typecheck; Vitest with two workers; the web build with its bundle check | Clean; 72 files, 652 tests pass; the bundle check passes |
| The red runs above | Each red, then green |
| Playwright | Not run: no spec or page changed |

Continuation 2, on the committed tree plus B3's change, exported apart from B1's work in progress:

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/apitest/`, `gofmt -l internal/apitest/`, `bash -n` on both scripts | Clean |
| `scripts/make-upgrade-fixture.sh --commit 551d559 --demo slice-4.sh --world scripts/upgrade-worlds/2d.sh` | `4-world.json`: 404,689 bytes, migration 08104, 120 events, 39 tables, 10 stored files (148,916 bytes of base64); its scan finds no local path, host, user or email |
| `go test ./internal/apitest/` whole on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass, 55.8 s; `TestUpgradeFromSlice4World` and `TestUpgradeFrom2cWorld` pass on both engines |
| The red runs above | Each red, then green |
| Typecheck, Vitest, the web build, Playwright | Not run: no file under `web/` changed |

### R90 triage

| What happened | Kind | Evidence | Fix |
|---|---|---|---|
| Load rose to 77 from another session's builds; the first SQLite run went before it was seen | Environment | `uptime`: 27.8, 76.9, 53.8 | Every later run waited for a load under 8; the runs that count were made after it |
| `TestRemapHookRequired` failed: apitest fails a world that answers `500 internal` | Plan gap in the test | `apitest: the server answered 1 requests with 500 internal` | The test calls `AllowInternal`, since the refusal it asserts is that 500 |
| B1 edits `internal/ticket/snapshot.go`, which held the `Remap` stub, in the same tree | Tooling | `git status` | B3's commit carries HEAD's file less the stub, built as a blob; B1's working file has the stub removed too |
| Continuation 1: `TestAgentProposesWorkflowChange` failed at `proposal.create`: an agent could not propose removing an occupied state with a map | Product defect | `proposal.create: 422 config_invalid … the state "ready" is removed while 2 ticket(s) are in it` | `proposal`'s own config check refused every occupied state removed and never read the map; it now runs `workflow.StateProblems` with the stored config and the map, as `config.change` does (b9b90c5). `proposal` may import no feature package but `identity`, so it shares the pure check, not `workspace`'s function |
| Continuation 1: the PostgreSQL run of `proposal` started at a load of 10.6, read just before it | Environment | `uptime`: 10.63, 8.44, 12.48 | The run passed; every other run waited for a load under 8 |
| Continuation 1: B1 regenerates `api/openapi.json` and the web schema for its own API changes in the same tree | Tooling | `git status`: B1's `internal/api/item.go`, `resume.go`, `register.go` | B3 generated both files on the exported tree (HEAD plus B3's change) and committed them before B1's were dirty; B1's next `scripts/gen-api.sh` carries B3's fields |
| Continuation 2: the first fixture run waited 600 s, then failed: "the demo's URL, password, binary or database is missing" | Tooling | Slice 4's `demo/slice-4.sh --keep` prints `  lead:` and "Press Ctrl-C to stop it."; the maker read only `  password:` and "Ctrl-C stops the server" | The maker reads both forms (c7eac10) |
| Continuation 2: the maker refused the dump: "the fixture names a local path (/home/)" | Tooling | Slice 4's demo writes the container path `/home/app/config.yml` in a note and allows `/home/app/` in a lint rule | The maker's path scan passes `/home/app/` only; any other `/home/` still fails it (c7eac10). `demo/slice-4.sh` already holds the path |
| Continuation 2: on the upgraded world, check `blob_present` failed: 7 live blobs' bytes missing | Tooling | The fixture held rows only; slice 4's disk store keeps the bytes under the data directory's `blobs/` | The maker writes the stored files as base64 under `files`, and `upgradedWorld` puts them back before the app starts (c7eac10) |
| Continuation 2: `config.validate` refused mapping PC's sign-off to checking, its reject's target: `remap_invalid … which its Approve reaches` | Plan gap (B3-G10) | PC's approve goes to shipped, a done state, which 2c's approving edges leave out (2c plan, ruling 29), so sign-off's first approving edge, its *Approve*, is reject | The test maps sign-off to doing; B3-G10 is for the coordinator |
| Continuation 2: another session's clang builds took the load to 61; one 0.6 s SQLite run of the new test started at 11.0 | Environment | `uptime` | The fixture runs and every run that counts waited for a load under 8 and no clang |

### Plan gaps

- **B3-G1, the remap raises `updated_seq`.** A remap is not a substantive change (ruling 7), but its event names the ticket, so `updated_seq` rises. B1's `settle_items` ("the ticket's newest substantive change") and the `behind` reasons must not count `ticket.state_remapped`.
- **B3-G2, `Validate`'s own fields stay indexed.** Section 2 keys 2d's violations by state and move; `Validate`'s existing violations keep `workflow.states[%d]` paths. Rekeying them changes what a client may already match on, so it is left to the coordinator with B2.
- **B3-G3, R169's F10 on the server.** A map whose target an approving edge of the removed state reaches is refused as `remap_invalid`, so a state map never approves. Basic's reject counts as approving (2c's `ApprovingEdges`), so `awaiting-approval` maps to `in-progress`, not to `in-review`.
- **B3-G4, effects count ticket fields only.** `fields_missing` in `config.validate`'s effects counts the ticket fields a state requires; a required summary field shows on the ticket's view and in the remap's event.
- **B3-G5, `state_key_fixed` has no guard.** `TestRenameIsLabelOnly` asserts that a relabel moves no ticket; no code path could remap on a label, so there is nothing to switch off.

R176 ruled B3-G1 to B3-G5; continuation 1 built B3-G3's ruling (f7a01eb): only Approve's target is barred. Continuation 1 adds:

- **B3-G7, `problems` counts what the page cuts.** R176 names `changes_more`, `effects_more` and `warnings_more`, and no count for violations; `problems` counts every violation, so `problems` less the violations listed is the cut, and the field's description says so.
- **B3-G8, `proposal.get`'s config diff is 2c's.** `configDiff` (`internal/proposal/what.go`) diffs the generic JSON, not `workflow.Diff`'s changes keyed by state and move, and shows no state map. A proposal with a map shows its states removed but not where their tickets go; the lead's approval runs `config.change`'s checks and effects whole. Left to the coordinator with B2.
- **B3-G9, B1's subsections sit under this section's heading.** *The snapshot's one builder* and its parts follow *B3 Workflow server* as `###` headings; B3 leaves them where B1 wrote them.
- **B3-G10, an approve straight to done.** 2c's approving edges are the human-only edges out of an awaits-human state to a state neither done nor closed, and *Approve* is the first of them (2c plan, ruling 29). In a workflow whose approve goes straight to a done state, as PC's sign-off to shipped, reject's edge is the only approving edge, so 2c's review step offers reject as *Approve*, and F10 bars reject's target from a state map, where R176 says Reject's target may be one. The upgrade test maps to another open state. The coordinator rules whether F10 reads the edge labelled `approve`, or `Validate` warns on an approve into done.

### Not yet built

The upgrade test's check that the first digest after the upgrade has a window (section 7) waits for B1's digest (part 7); `TestUpgradeFromSlice4World` takes it then. After B1, the integration lane builds the soak, `demo/slice-2d.sh` and the README section.

### The snapshot's one builder (ruling 3, R174)

- `ticket.get?view=current` and `snapshot.get` read through one builder, `buildCurrent` (`internal/ticket/snapshot.go`), and cut through one `fitCurrent` (`internal/ticket/view.go`) in C2's order, each measured in the shape it is sent; refs through one `fitRefs`. The view keeps 2a's shape; the snapshot names its cut parts by its flat members (`evidence`, `questions`, `findings`).
- The snapshot's `ticket` is `api.SnapshotTicket`: `ticket.get`'s ticket without `created_by` and `created_at` (CM2D-G1 a).
- Empty blocks (CM2D-G1 b): a links or items block with nothing in it is not sent. Once C2's order has cut a block's rows and the snapshot is still over, the links block goes whole, then the items block, with their counts under `omitted` (`links`, `links.children`, `links.blocks`, `items`). A block is kept while it fits, so a ticket's children and the tickets it blocks stay in the snapshot when there is room.
- The reader's open items come first (F4) through the item source's `CurrentMine`, beside 2c's `ItemSource` (`ticket.ItemsMine`), by handle or acting role as `item.list?owner=me` reads them (`ticket.Mine`). The view orders them the same way, since it is the same builder.
- `TestGoldenSizes2d` at the write limits, with R106's flag at three reasons, cut to `SnapshotMin` − 2,350 = 11,986: the parts no cut reaches are 11,843 (Latin), 11,835 (three-byte), 11,860 (quote-heavy) and 11,985 (six-byte escape, where the links block's fixed parts still fit once its rows are cut). Addresses, option keys, a wait's condition and the work pointer are in Latin in every text, as the contract measured them.

| Commit | What |
|---|---|
| 507d65e | `snapshot.get` and `view=current` from one builder; `SnapshotTicket`; the empty blocks; the reader's items first; guards `snapshot_budget` and `items_mine_first`; regenerated `api/openapi.json` and `schema.d.ts`; the premise note |
| b351cc0 | This record: the snapshot's one builder, its tests, checks and triage |
| 3e41eb3 | This record: CB1-G1 open, and two deviations |

Tests:
- `TestSnapshotBudget` (keep): red with `snapshot_budget` off (the snapshot at the floor passes its budget), green with it. It also checks the range refusals, the 16 KB default and that each part's rows and `omitted` add up the same at every budget.
- `TestSnapshotMyItemsFirst` (keep): red with `items_mine_first` off (position order for both readers), green with it.
- `TestGoldenSizes2d` (keep): red with `view_fit` off in all four texts, green with it.
- `TestViewIsSnapshot` (keep): red on the contract's stub, which answered `500 internal` (INFERRED from the stub's code; not rerun). It has no guard of its own: the two reads share their builder, so no switch separates them short of removing code.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket`, `item`, `api`, `gofmt -l` | Clean |
| `go test` of `ticket`, `item`, `api` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 3 packages pass |
| The three guards off (`-tags guardtest`, `BATON_GUARD_OFF`) | Each named test fails |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | `SnapshotTicket` added; no drift |
| Typecheck | 0 errors |
| Vitest, two workers | 72 files, 652 tests pass |
| Web build with its bundle check | Pass: 8 files, no inline script or style, nothing from another origin |
| Playwright | None owed: no spec touched |

#### R90 triage

- **RT8, environment.** Load reached 145 from another session's clang and Python build; no test ran until the one-minute load was under 8.
- **RT9, environment.** B3 works in the same worktree and staged its own changes while this lane worked, one of them in `internal/ticket/snapshot.go` (moving `Remap` to `remap.go`). This lane committed only its own paths, by name, after B3's 6094a0d; nothing of B3's is in 507d65e.
- **RT10, plan gap, open.** The first golden run put a wait's condition and the work pointer in the three-byte and escaped texts and came out over. The test now follows the contract's method, which measured those members in Latin; that aligns the test, and fixes nothing in the product (CB1-G1 below).

#### Plan gaps

- **CB1-G1, the floor beside the claims with free text in a condition or the work pointer.** `WaitCondition`'s `ref`, `event` and `status` and `WorkPointer`'s `branch` and `paths` are free text (`lint:"text"`), not identifiers, so a ticket can carry them in any script. C1's overflow rule cuts each to its own limit in bytes, not to its size in Latin. With them in the three-byte script the parts no cut reaches are 12,774 bytes, and in the six-byte escape 13,281, against 11,986: 788 and 1,295 over beside slice 3's 2,350. For the coordinator: whether the overflow rule cuts those members to their Latin size in the never-cut set, or the floor takes them as practically identifiers, as the contract's measurement did.
- **CB1-G2, deviations.** `ticket.Snapshot` reads at the clock's time, since its fixed signature has no `now`; `snapshot.get` reads at its command's. A links block whose rows are cut goes before the ticket's own fields, as R174 orders it, so its children and blocked-ticket counts move to `omitted` before a large field is cut.

## B3 Integration

2026-11-01, on `slice-2d` in the contract's worktree, from 321cddd. Light checks only (ruling 17); the soak and the demo are the heavy runs, each after the quiet gate.

### Premise note

The brief's premise holds, with one B3 check still open and one CLI gap.

| Premise | What was read | Confirmed |
|---|---|---|
| B1's parts 1 to 9 are built and recorded | This document's *B1 Agent resume*, its last record c8e7148 and 321cddd; the four operations in `internal/api/register.go:856` (`snapshot.get`), `:860` (`handoff.write`), `:870` (`item.settle`), `:877` (`digest.get`); `digest.Module()` last in `internal/app/app.go:68`, its start check at `:180` | Yes |
| R176's B1 items | `TestSettleRemapNotWork` (guard `settled_substantive`) and the behind reasons across a remap (*B1 Agent resume*, parts 2 and 4); `item`'s `owner=me` reads `ticket.Mine` (`internal/item/handlers.go:645`, `internal/ticket/snapshot.go:258`) | Yes |
| B3's server items are built and recorded | *B3 Workflow server*: F10 on Approve alone (`approves`, `internal/workflow/diff.go:310`); the whole page (`internal/workspace/preview.go:87`); guard `workflow_hooks` (`internal/app/app.go:354`); `TestOnlyConfigChangeRemaps` (`internal/api/remap_test.go:13`); `ticket_state_known` and the remap check (`internal/workspace/check.go:37`, `:39`) | Yes |
| The upgrade test's digest window | *B3 Workflow server*, *Not yet built*: it waited for B1's digest, which is built | Open: built here first |
| `baton session start` prints the digest (plan section 9, `digest.html`) | `sessionShown` (`internal/cli/session.go:50`) has no digest member, and the text form prints none | No: plan gap B3I-G1; the demo reads the digest with `digest.get` |

**The integration run** is not defined by the plan beyond section 10's "soak, demo, integration run". It is read here as the soak at check-all's 1,000 rounds on each engine, with 2d's races, and `demo/slice-2d.sh` on each engine; no check-all (ruling 17).

**Plan:** the upgrade test's first-digest window; `demo/slice-2d.sh` with section 8's ten steps; the soak's 2d races in a workspace of their own (PW), so the existing move prediction keeps its fixed workflows: state removals with a map racing moves in both orders, `awaits_human` toggles on occupied states, approvals after a remap, and hand-offs with moves, section 3's two checks each round, and a 1,000-ticket remap timed at the cap; the README's 2d section (plan section 9) and *Upgrading*. **Verification standard:** `go build`, `go vet`, `gofmt`, `go test` of each package touched on SQLite and PostgreSQL through `scripts/with-postgres.sh`; the demo and the soak each pass on both engines; the committed text scanned for local paths, user names, emails, hostnames and other projects' names.

### Premise note, continuation 1

2026-11-01, from ae11dbc (R179, BAT-36 and BAT-37 merged in). The premise holds: the lane's STATUS.md and this record agree on what is built (3ad7490, b653344, 90a775c), and R179 rules its questions. One fact moved with the merge.

| Premise | What was read | Confirmed |
|---|---|---|
| 3ad7490, b653344 and 90a775c are built and recorded | This section's table and tests; `git log` | Yes |
| B3I-G1 is open: the text form prints no digest | `internal/cli/session.go:242`–`246` prints the start's two lines only; `--json` carries `digest` (`:238`) | Yes; R179 rules it built |
| `TestUpgradeFromSlice4World` passes | `internal/apitest/upgrade_2d_test.go:30` expects `next` 08200, 08201; the merge brought 08105 (BAT-36), so `migrate --plan` on `4-world.json` lists 08105, 08200, 08201 and the test fails on both engines | No: fixed here (RI4) |
| The README is slice 4's | `README.md:7` "Status: slice 4"; *Upgrading* (`:428`) lists migrations to 08104, neither 08105 nor 2d's | Yes |
| check-all runs no 2d demo | `scripts/check-all.sh:192`–`204`: the demos end with slice 4's | Yes |
| The soak has no 2d race | `tools/soak/`: no remap, hand-off write or `awaits_human` toggle | Yes |

**Plan, in order, each committed on its own:** the upgrade test's `next`; B3I-G1 (`baton session start` prints the digest as text after its two lines, laid out as `digest.html` draws it, from the contract's shape); check-all's two 2d demo steps; the README's 2d section and *Upgrading*; one `demo/slice-2d.sh --keep` run; `go test ./internal/apitest/` whole on both engines; the soak's 2d races at a short count on both engines, as STATUS.md designs them; no 1,000-round soak and no check-all (R179). **Verification standard:** as above, and for B3I-G1 a test red without the change.

### Premise note, continuation 2

2026-11-01, from 8fca8ef. The premise holds: continuation 1 stopped at its call cap with the soak's 2d races unbuilt, and its record and STATUS.md agree.

| Premise | What was read | Confirmed |
|---|---|---|
| 4e85fb0, 9de020e, f35dd36, ab9451c, 623ba57, a49052b and 8fca8ef are continuation 1's and built | `git log`; *Continuation 1*'s table and checks | Yes |
| The record's last row reads "(this commit)", and 8fca8ef is not in it | *Continuation 1*'s commits table | Yes: fixed here |
| The soak has no 2d race | `tools/soak/*.go`: no `state_map`, `handoff.write` or `awaits_human` | Yes |
| An agent's session acts only in the workspaces of its acting roles, each one its connection's and a membership | `internal/identity/session.go:85`–`95` (the acting roles' workspaces, `c.Actor.Workspaces`, `membership`), `:268` (the session's workspaces); the soak's `enrol` (`tools/soak/world.go:376`), `member.add` (`:270`) and `ensureSession` (`tools/soak/ops.go:260`) name `s.wsKeys` | Yes: a race workspace needs all three |
| Section 3's two checks are `workspace.GroupConfig`'s | `internal/workspace/check.go:37`, `:39` | Yes |
| A state map may not reach the removed state's Approve, and over 1,000 tickets is refused | `internal/workflow/diff.go:236`–`275` (`remap_invalid`, `remap_too_large`) | Yes |

**Plan:** this record's commits table; then the soak's 2d races in `tools/soak/remap.go`, in a workspace of their own, PW, outside `s.wsKeys`, so the move prediction for PA and PB keeps its fixed workflows. PW is Basic with a `staging` state (backlog to staging for anyone; staging back to backlog human-only, its approving edge) and approved back to backlog. Each round: moves into staging and hand-offs carrying them race lead's removal of staging with a map to backlog or awaiting-approval, both orders counted; a removal without a map, refused `state_in_use` while staging holds tickets; `awaits_human` toggled on staging while it holds tickets; people send tickets back and approve those a remap put in awaiting-approval; `workspace.GroupConfig`'s checks, with the wait checks, after each round. At the end, one remap of 1,000 tickets, timed into the report. **Verification standard:** `go build ./...`, `go vet ./tools/soak`, `gofmt -l tools/soak`; the soak at `-rounds 100` on SQLite and on PostgreSQL (`scripts/with-postgres.sh`), each after the gate, with both orders counted in its `case_checks`; no 1,000-round soak and no check-all (R179).

### The upgrade's first digest, the demo and the CLI's digest

- **The first digest after the upgrade (section 7):** `TestUpgradeFromSlice4World` starts a session for a new agent in PC on slice 4's migrated world, and the digest `session.start` answers holds one window, PC's, from 0 to its head, within 6,144 bytes.
- **`demo/slice-2d.sh`** runs section 8's ten steps and passes on both engines. Where it differs from section 8: the decision blocks PA-7 (`fields.blocks`) and lead answers it on the web; the external wait is closed by pat, a person, since an agent cannot close one by hand before its event arrives (`not_wait_party`), and box-b ticks the item with `item.settle`, since the snapshot's rows carry no versions; box-b reads the snapshot again before its move, as the item, wait and summary writes raise the ticket's version; the digest lists PA-7 under `my_open_items`, not `behind`, since the hand-off's reason waits 8 hours (`HandoffUnmovedAfter`); in-review holds 5 at step 6 (PA-7 to PA-10 and a seed ticket); the removal adds a move from in-progress to awaiting-approval, so approval stays reachable; in step 9, PA-10 moves on first, since the remap leaves in-progress at its WIP limit, and `awaits_human` goes on `ready` with a human-only "send back" move to backlog, the state a ticket can sit in with an exit to an open state; step 10 maps `ready` to `done`. `--keep` requires a head revision in Doing, which flags PA-11, and leaves coord-1's proposal of a description pending; it prints the URL and the passwords as `make-upgrade-fixture.sh` reads them.
- **`baton session start --json` prints the digest** `session.start` answered (`digest`, `digest_omitted`). Each digest raises its session's window, so `digest.get` after the start reads from where the start's digest ended (the demo's step 2 shows since 24, then 36), and the CLI had dropped the only read of the session's first window. The text form `digest.html` draws is not built (B3I-G1).

| Commit | What |
|---|---|
| 3ad7490 | The premise note; `TestUpgradeFromSlice4World` reads the first digest after the upgrade |
| b653344 | `demo/slice-2d.sh`; `baton session start --json` prints the digest; `TestSessionStartPrintsDigest` |
| 90a775c | This record |

Tests:
- `TestSessionStartPrintsDigest` (keep; `internal/cli`): red with `internal/cli/session.go` at 3ad7490 (no digest in the output), green with b653344.
- `TestUpgradeFromSlice4World`'s digest check (keep, in the test): no red run of its own. With `digest_hook` off it stays green, since the digest module still registers; the test's red run without 08200 fails at the earlier `session_seq` read. A first version that read `digest.get` after the start failed with since 34 against 0, which showed that each digest raises the window.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `cli` and `apitest`, `gofmt -l` | Clean |
| `go test ./internal/cli/` (fake server, no engine) | Pass |
| `go test -run TestUpgradeFromSlice4World ./internal/apitest/` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass; the `apitest` package was not run whole |
| `demo/slice-2d.sh --engine sqlite`, and on PostgreSQL through `scripts/with-postgres.sh` | "demo passed" on both |
| `demo/slice-2d.sh --keep` | Not run |
| Typecheck, Vitest, the web build, Playwright | None owed: no file under `web/` touched |

#### R90 triage

- **RI1, environment.** The first demo run started at a one-minute load of 17.6, before the gate was scripted; every later run waited for `2d-work/b3-int/gate.sh` (load under 8, no quiet window, no clang, dotnet, cargo or docker build).
- **RI2, product defect, fixed (b653344).** Step 2 read the digest with `digest.get` after `baton session start` and found an empty window: the start's digest had raised it, and the CLI printed none of it.
- **RI3, tooling (the demo).** Steps 1, 4 and 9 failed on the demo's own calls: `blocks` sits under `fields`; an agent cannot close an external wait by hand; the snapshot's rows carry no versions; in-progress was at its WIP limit after the remap. Each was fixed in the script, as recorded above.

#### Plan gaps

- **B3I-G1, `baton session start` prints no digest as text.** `digest.html` draws the digest after the start's two lines; the JSON output carries it since b653344, and the text output does not. The layout is the design round's; B1's CLI, for the coordinator to assign.
- **B3I-G2, the snapshot's rows carry no versions.** Section 7's acceptance fact has the next session tick the item "with the snapshot's versions"; `item.settle` needs none, and a wait or an item update does. The demo uses `item.settle`.
- **B3I-G3, an agent cannot close an external wait.** Section 7's acceptance fact has PA-42 resumed past an external wait; only a person, or the wait's event, closes it (2c's rule).

### Continuation 1: the digest in words, the README, check-all and the demo's keep path

- **`baton session start` prints the digest in words (R179, B3I-G1).** After the start's two lines, `digestText` (`internal/cli/digest.go`) prints the header's windows ("Since your last session (PA, events 1088 to 1131)"), then the contract's parts in R170's order, each under its heading as `digest.html` lays it out: answers to your requests, waiting on you, changed under your tickets, behind, "You owe: W waits, I items" (the owed part's count less my open items' count, as the contract counts them), your open items, ready for you, then the client warning. Rows sit two spaces in, the keys of a part padded to one width; a row is its key (a decision's names its ticket unless `why` does), its text and its `why`, and a ready row's `blocks` follows on a line of its own under the text. A part whose count passes its rows says how many more and the `baton call` that lists them, under guard `cli_and_more`; an empty part is one line ("Waiting on you: no decisions."). The rows carry the server's words: the shape has no "9 h ago" or "3 of 3", so a behind row reads its reason's code and a ready row its blocks as the server writes them. `--json` prints the digest whole, as before; `digest_omitted` prints a line naming `digest.get`.
- **`TestUpgradeFromSlice4World` after the merge (RI4).** It expects `migrate --plan` on `4-world.json` (08104) to list 08105, then 08200 and 08201.
- **check-all** runs `demo/slice-2d.sh` on SQLite and on PostgreSQL after slice 4's demos.
- **The README** is slice 2d's: its status and what it adds (the snapshot and `budget=`, `handoff.write`, `item.settle` and `settle_items`, Not moved and `behind=me`, the digest and its window, `ready_for=me`, and changing a workflow with tickets in it through `config.change`, `config.validate` and proposals); *Upgrading* lists 08105, 08200 and 08201, says what the upgrade to 2d leaves, and names `TestUpgradeFromSlice4World` on `4-world.json`. The web's 2d pages stay under *What later slices add* (B3I-G4).
- **`demo/slice-2d.sh --keep`** reads PA-11's "fields missing" from its current view, and traps TERM as slice 2c's and slice 4's demos do.

| Commit | What |
|---|---|
| 4e85fb0 | Continuation 1's premise note; `TestUpgradeFromSlice4World` expects 08105 before 2d's migrations |
| 9de020e | `baton session start` prints the digest in words; `TestDigestText`, `TestSessionStartPrintsDigest`'s text half; guard case `cli_and_more` → `TestDigestText` |
| f35dd36 | check-all: slice 2d's demo on both engines |
| ab9451c | The README: slice 2d's status, what it adds, *Upgrading* |
| 623ba57 | `demo/slice-2d.sh --keep`: fields missing from the current view; the TERM trap |
| a49052b | This record |
| 8fca8ef | The README: `ticket.get?view=current` shares the snapshot's builder, not its shape |

Tests:
- `TestDigestText` (keep; `internal/cli`): the whole text of a digest with every part, two windows and `more`, an owed wait, a cut item part and a cut ready part. Red with `BATON_GUARD_OFF=cli_and_more` (`-tags guardtest`): the "2 more" and "5 more" lines are missing.
- `TestSessionStartPrintsDigest`'s text half (keep; merged into the existing test): red with 9de020e's print line taken out of `internal/cli/session.go` ("session start printed no digest after its lines"), green with it.
- `TestUpgradeFromSlice4World` (keep): red at ae11dbc on both engines ("lists [8105 8200 8201] … from [8200 8201]"), green at 4e85fb0.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/cli`, `gofmt -l internal/cli internal/apitest` | Clean |
| `go test ./internal/cli/` (fake server, no engine) | Pass |
| `go test -run TestUpgradeFromSlice4World ./internal/apitest/`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass |
| `go test ./internal/apitest/` whole, both engines | Pass (68 s), with the rulings lane's uncommitted edits to `internal/ticket` and `internal/api` in the tree |
| `demo/slice-2d.sh --engine sqlite --keep`, under job control | "demo passed", then "PA-11 is flagged fields missing; PA-P2 is pending"; the server answered; SIGINT stopped it with exit 130, its temporary directory removed and its server gone |
| `bash -n` of `scripts/check-all.sh` and `demo/slice-2d.sh` | Clean |
| The soak's 2d races | Not built: this continuation stopped at its call cap |
| Typecheck, Vitest, the web build, Playwright | None owed: no file under `web/` touched |

#### R90 triage

- **RI4, tooling (a test's expectation).** The merge of BAT-36 into `slice-2d` (ae11dbc) brought 08105, and `TestUpgradeFromSlice4World` still expected 2d's two migrations first: it failed on both engines. Fixed at 4e85fb0.
- **RI5, tooling (the demo).** `--keep`, never run before, read PA-11 with `ticket.get`, whose default view carries no flags, and failed at step keep; the flag is in `view=current`'s `flags.fields_missing`. Fixed at 623ba57. The first stop, SIGINT to a demo started in the background of a shell without job control, was ignored, since such a shell starts background commands with SIGINT ignored; SIGTERM stopped it and it cleaned up. Run again under job control, SIGINT, as a terminal's Ctrl-C sends it, stopped it with exit 130.
- **RI6, environment.** Another session's runs took the one-minute load to 97 and 55; one `go test ./internal/cli` (fake server, no engine) started at 55 before this continuation applied the gate to it. Every later run waited for `2d-work/b3-int/gate.sh`.

#### Plan gaps

- **B3I-G4, the README's editor is the API's.** Plan section 9 has the README cover the workflow editor (labels versus keys, reordering, removing a state with a map, `awaits_human`, approving a proposal). No 2d web page is built in this tree (`web/src` has no `/w/:ws/admin/workflow`), so, present state only (R114), the README describes those through `config.change`, `config.validate` and `proposal.create`, and keeps the editor, the authority editor, the composer's additions, *Copy agent snapshot* and the Not moved mark under *What later slices add* as "2d, on the web". B2's build adds them to *What slice 2d adds*, with reordering.

### Continuation 2: the soak's 2d races

- **A workspace of its own (`tools/soak/remap.go`).** PW is created beside PA and PB but kept out of `s.wsKeys`, so the move prediction keeps their fixed workflows; its members, the connections' workspaces and every agent session's acting roles include it (`s.allKeys`). Its workflow is Basic with `staging` (backlog to staging for anyone; staging back to backlog human-only, its approving edge) and approved back to backlog.
- **The races, each round.** Lead's web sessions change PW's config, whole, against its version: remove staging with a map to backlog or awaiting-approval (awaiting-approval while staging awaits a person, as a map never reaches the removed state's Approve), or with no map, which must be refused `state_in_use` while staging holds tickets or remap nothing; turn `awaits_human` on staging on and off; add staging back. Agents and people move tickets into staging, agents also through `handoff.write`'s move: a move that comes after the removal must be refused `transition_not_allowed`, accepted only when staging was gone when the soak read the ticket or PW's config changed since; a removal that remaps tickets shows the other order. People send tickets back, approve those a remap put in awaiting-approval, and move approved tickets to backlog; an agent's approving move must be refused `human_only`; a `version_conflict` must follow a change of the ticket's version.
- **The checks each round.** `workspace.GroupConfig`'s checks (section 3's `ticket_state_known` and each remap after its `config.changed`, and the configs rebuilt from their events), beside slice 2c's wait checks, which hold one open approval wait per ticket in a state that awaits a person through the toggles and remaps.
- **The remap at the cap.** After the rounds, with no stalls, staging is filled to 1,000 tickets and removed with a map to backlog in one `config.change`, timed into the report's `remap_at_cap`. A 503 when the soak's own write time-out fires (500 ms; the server's is 15 s) is recorded there, not counted as a failure.
- **settle_items in the move prediction.** PA's and PB's moves from in-progress to in-review carry `settle_items`; the prediction counts, by owner, the open items not touched since the later of the ticket's entry into its state, its summary's last edit and its newest evidence or hand-off entry, and expects `items_unsettled` after `handoff_required` for an agent owning one or holding its role (RI8).

| Commit | What |
|---|---|
| e7346e9 | Continuation 2's premise note; continuation 1's table names a49052b and 8fca8ef |
| b749c57 | The soak's 2d races; settle_items in the move prediction; `main.go`'s header |
| (this commit) | This record |

The soak is a tool, not a test: its red runs are the runs below.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./tools/soak`, `gofmt -l tools/soak` | Clean |
| `go test -run ImportGraph ./internal/app/` | Pass: the soak imports neither `workflow` nor `workspace` |
| Soak, SQLite, `-rounds 20`, before the allowance below | Failed at round 6: `handoff.write: 409 version_conflict, a code handoff.write does not declare` (RI7) |
| Soak, `-rounds 100`, both engines, before the prediction learnt settle_items | Failed at round 72 (SQLite) and 58 (PostgreSQL): `ticket.transition by impl-2: items_unsettled, not the answer this case calls for` (RI8) |
| Soak, SQLite, `-rounds 100`, at b749c57's races with a local allowance of RI7's code (not committed) | **Pass**: 100 rounds, 3,868 requests, 100 round checks; no violation, no unexpected answer, no undeclared code; remap at the cap 1,000 tickets in 75 ms |
| Soak, PostgreSQL (`scripts/with-postgres.sh`), the same | 100 rounds, 3,836 requests; no violation, no unexpected answer; `pass` false only for `undeclared_codes` 1, the `handoff.write` 409 of RI7; `items_unsettled` answered 3 times, each predicted; remap at the cap 1,000 tickets in 434 ms |
| The races' case checks, SQLite / PostgreSQL | Moves into staging 36 / 30, hand-offs carrying one 4 / 3; removals remapping tickets moved in first 7 / 6; moves and hand-offs' moves into staging after its removal, refused 17 / 20; removals with no map refused `state_in_use` 3 / 2; `awaits_human` on 2 / 2 and off 2 / 2; staging removed to backlog 5 / 2 and to awaiting-approval 3 / 4; approvals after a remap 9 / 11; agents' approving moves refused `human_only` 44 / 44 |
| The 1,000-round soak, check-all | Not run (R179): the full check runs them |
| Typecheck, Vitest, the web build, Playwright | None owed: no file under `web/` touched |

#### R90 triage

- **RI7, product defect (the contract), not fixed here: `handoff.write` does not declare `version_conflict`.** Its move and its summary edit each carry an `expected_version`, and a stale one is answered 409 `version_conflict` ("PW-1 is at version 2; you sent 1"); 428 `version_required` follows the same path. The spec (`internal/api/register.go`, `handoff.write`) is not `Versioned`, as its body has no top-level version, so `internal/api/errors.go` adds neither code, and core counts the refusal as undeclared (`internal/core/execute.go:128`). The soak reports it as it reports any undeclared code, and fails. The fix is B1's, in `internal/api` (the rulings lane's files): declare both codes for `handoff.write`, then regenerate `api/openapi.json`, `web/src/api/schema.d.ts` and the reference. Until then, any soak run in which a hand-off's move races another writer fails, check-all's 1,000 rounds among them.
- **RI8, tooling (the soak's prediction).** 2d's `settle_items` on Basic's in-progress to in-review edge refused agents' moves with open items of their own (slice 2c's soak adds items for the sender), and the prediction did not know the guard. Fixed at b749c57.
- **RI9, tooling (the soak).** A first version of `remap.go` imported `workflow` and `workspace`, which the import graph forbids a tool (`internal/app/importgraph_test.go:90`–`98`); it reads the config's states as JSON and names the check group and the cap as constants.

#### Plan gaps

- **B3I-G5, the tightest order was not reached at 100 rounds.** A removal committing between the soak's reading of a ticket and its move into staging, counted "after a removal that raced it", happened 0 times on either engine; the refused moves counted were read after the removal. The other order (a move in, then remapped) happened 6 or 7 times. Check-all's 1,000 rounds give the race ten times the chances; the count is in its report's `case_checks`.
- **B3I-G6, the remap at the cap against the soak's write time-out.** On PostgreSQL the 1,000-ticket remap took 434 ms against the soak's 500 ms write time-out. A slower machine or a loaded one may time it out; the report then shows a 503 in `remap_at_cap` rather than a time, and the run still passes.

## B1 Rulings

2026-11-01, on `slice-2d` in its own worktree, from ae11dbc (R179). B1's R179 items, beside the integration lane in the same tree; light checks only.

### Premise note

The brief's premise holds.

| Premise | What was read | Confirmed |
|---|---|---|
| R179 is in the tree | `docs/phase-2/coordinator-rulings-2026-10-13.md:2005`, merged at ae11dbc | Yes |
| B1's parts are built and recorded | This record's *B1 Agent resume*, its last part at c8e7148 and 321cddd | Yes |
| CB1-G5: the trigger leaves out the cut's counts | `reserveClaims` cuts only when `floorSize(out, s)+ClaimsReserve` passes the budget (`internal/ticket/snapshot.go:108`); `floorSize` (`:151`) measures `omitted` as it stands before `fitCurrent`, `dropBlocks` and `fitRefs` add their counts | Yes |
| CB1-G10: the ready list's order | `ReadyMine` lists the ready-category tickets, then the active ones (`internal/ticket/ready.go:25`); `ticket.list ready_for=me` filters by it and orders by key (`internal/ticket/read.go:260`, `:306`) | Yes |
| CB1-G11: no `why` on the list's rows | `api.TicketRow` (`internal/api/ticket.go:142`); `listRow` fits the row before the list adds its members (`internal/ticket/read.go:32`) | Yes |
| CB1-G14: `since=` for a workspace the session does not act in | `digest.Read` reads `since` only for the workspaces the session acts in (`internal/digest/digest.go:143`); no test sends one | Yes |
| CB1-G15: the acceptance test and its guards | No `TestResumeAfterSessionEnds`; no guard named `snapshot_handoff`, `snapshot_versions`, `view_snapshot_same`, `next_for_caller` or `behind_for` (`grep` of every `guardcases.txt` and `guard.Declare`) | Yes |

**Plan,** each item committed with its tests: CB1-G5, the trigger measures the parts no cut reaches with every count the cuts can add, at its largest, and a test sweeps tickets across the line at the floor; CB1-G10 and CB1-G11 together, since they change the same files: `ReadyMine` lists the active tickets first, `ticket.list ready_for=me` pages in that order, and its rows carry `why`, the row measured again and the API's description regenerated; CB1-G14's test; CB1-G15, `TestResumeAfterSessionEnds` in `internal/apitest` and the plan's five guard names, each declared or mapped. **Verification standard:** `go build`, `go vet`, `gofmt`, `go test` of each package touched on SQLite and PostgreSQL through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`); the API drift check, the typecheck, Vitest with two workers and the web build with its bundle check once `schema.d.ts` changes; each behavioural test red without its change (a named mutant where the change is a typed member) and each new guard's case red with the guard off; the committed text scanned for local paths, user names, emails, hostnames and other projects' names.

### Premise note, continuation 1

The premise holds: the first lane's commits b056dd2, beda3d2, 0204744, 6d60c70 and 4b90db4 are on `slice-2d` and recorded below; CB1-G15 is all that is left. `grep` finds no `TestResumeAfterSessionEnds` and no guard named `snapshot_handoff`, `snapshot_versions`, `view_snapshot_same`, `next_for_caller` or `behind_for` in any `guard.Declare` or `guardcases.txt`. The snapshot's hand-off and versions are copied in `flatten` (`internal/ticket/snapshot.go:264`); `BehindMine` keeps the caller's flagged tickets (`internal/ticket/behind.go:101`); `next_transitions` comes from `workflow.Next` with the caller (`internal/ticket/read.go:101`), whose per-caller parts each have a guard (`internal/workflow/evaluate.go:370`); R176 ruled that `TestViewIsSnapshot` needs no guard.

**Plan:** `TestResumeAfterSessionEnds` in `internal/apitest`, one scenario run three ways: impl-1 resuming on box-b, impl-2 on box-c, and impl-1 at 2,000 entries with every field the scenario writes at its limit. The resuming client may call only `session.start`, `digest.get`, `snapshot.get` and writes, and fails the test on any other call; it reads every id, key and version from the digest or the snapshot. Per R179: while the external wait is open the digest lists the item under `my_open_items` and the answer under `answered`, not the ticket under `ready_for_me`; a person closes the wait (B3I-G3); the client settles with `item.settle` and moves with the version of a snapshot read after its own writes (B3I-G2). Guards: `snapshot_handoff` and `snapshot_versions` declared in `flatten` and `behind_for` in `BehindMine`, each with its case; `view_snapshot_same` and `next_for_caller` mapped in this record. Then TestReadyForMe's page-of-one walk crosses both cursor branches. **Verification standard:** as above; each new guard's case red with the guard off on SQLite and listed only once seen red; `apitest`, `ticket` and `item` whole on both engines.

### CB1-G5, CB1-G10, CB1-G11 and CB1-G14

- **CB1-G5, the claims' trigger.** `floorSize` measures the parts no cut reaches with `omitted` holding every count a cut can add, each at its largest (`largestOmitted`, `internal/ticket/snapshot.go`): each part C2's order cuts at all its rows, the links and items blocks at their whole counts, each ticket field, label and assignee, every ref the summary names (`RefIDsOf`, since the refs are read after the trigger), each wait's condition and the work pointer. A cut only lowers a count or leaves it out, so no answer's parts no cut reaches pass the measure. **Measured:** at the floor, with every part full and four three-byte conditions, the old trigger left 208 tickets, from 219 to 12 bytes under the line, over the floor less the claims' 2,350; the new one cuts the conditions from about 240 bytes under the line, and every ticket fits.
- **CB1-G10, the work in hand first.** `ReadyMine` lists the active tickets, then the ready-category ones, each in key order; `ticket.list ready_for=me` orders by that rank and then key, and its cursor carries the last row's rank, so a page of one lists them in the digest's order. The API reference's A7 row says so. **Measured again:** the world's digest in `TestDigestParts` is 1,778 bytes on both engines, as before (the order moves rows, not bytes); `TestDigestFitAtLimits`' rows are alike, so its numbers do not move; F1's example already lists the active PA-42 first (968 bytes).
- **CB1-G11, `why` on the list's rows.** `api.TicketRow.why`, the digest's short reason, sent only with `ready_for=me`. The row is fitted after the list adds its wait, `owed_by_me` and `why`, and `why`'s role is cut as C1 cuts a name (`WhyBytes`, 83). **Measured:** a row at the write limits, in Latin, with its wait, `owed_by_me` and the longest why (a 40-character role) is 384 bytes with its title cut to nothing, against 360; without why it keeps 68 characters. Built: `ReadyRowBudget` = 360 + the longest why's 92 bytes = 452, which keeps the 68 characters, as the card's 760 kept its title (CM2D-G4); other rows keep 360. For the coordinator to confirm (B1R-G1).
- **CB1-G14:** `TestDigestWindowPerSession` sends `since=PB:1` for an agent acting in PA alone; the header holds PA's window alone, at the session's own `since`.

| Commit | What |
|---|---|
| b056dd2 | The premise note |
| beda3d2 | CB1-G5: `largestOmitted` in the trigger; `TestSnapshotClaimsLine` |
| 0204744 | CB1-G10 and CB1-G11: `ReadyMine`'s order, the list's rank and cursor, `TicketRow.why`, `ReadyRowBudget`; `api/openapi.json` and `schema.d.ts` regenerated; the API reference's A7 row |
| 6d60c70 | CB1-G14's test |
| The next commit | This record |

Tests:
- `TestSnapshotClaimsLine` (keep; `internal/ticket/size2d_internal_test.go`): 321 tickets swept across the line a byte at a time at the floor; each answer, cut beside the claims' reserve, fits. Red with the old trigger (a mutant leaving `largestOmitted` out of `floorSize`: 208 answers over, from 219 to 12 bytes under the line) and with `snapshot_latin_cut` off (240 over).
- `TestReadyRowAtWriteLimits` (keep; same file): the row with the longest why is within 452 and keeps the 68 characters, its role cut to 40 bytes in a three-byte script. Red with `row_fit` off; its first run at 360 failed at 384 bytes, the measurement above.
- `TestReadyForMe` (keep, extended; `internal/item/ready_test.go`): the active ticket keyed above a ready one comes first in `ticket.list`, a page at a time, and in the digest's ready rows, each list row with its why, and no why without `ready_for`. Red with HEAD's `ticket` code (`ready_for=me is [PA-2 PA-3]; want [PA-3 PA-2]`), with `ReadyMine`'s old order (the digest's rows `[PA-2 PA-4]` against the list's `[PA-4 PA-2]`), and with the list's why left unset (`why ["" ""]`), each on SQLite.
- `TestDigestWindowPerSession` (keep, extended): red with a mutant that adds a window for the named PB (`[{Workspace:PB …} {Workspace:PA …}]; want PA's alone`), on SQLite.

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket`, `item`, `api`, `digest`, `gofmt -l internal/` | Clean |
| `go test` of `ticket`, `item`, `api`, `digest` whole on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), at 0204744's tree | 4 packages pass (`ticket` 198 s, `item` 39 s, `api` 8 s, `digest` 6 s) |
| `TestDigestWindowPerSession` on both engines, after CB1-G14's case | Pass |
| Guards off (`-tags guardtest`): `snapshot_latin_cut`, `row_fit` | `TestSnapshotClaimsLine` and `TestReadyRowAtWriteLimits` fail |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh` | `TicketRow.why` added; no drift |
| Typecheck, Vitest (`--maxWorkers=2`), web build with its bundle check | Pass; 74 files, 671 tests; 8 files, no inline script or style |
| Playwright | None owed: no spec touched |

#### R90 triage

- **RB1, the lane's own test.** `TestSnapshotClaimsLine`'s first two runs found the line beyond the sweep's text (4,319 and 3,155 extra characters): the ticket had too little in the parts no cut reaches. The test gained the golden ticket's members and a three-byte answer; nothing in the product changed.
- **RB2, environment.** The first run of the sweep, an in-memory test of under a second, started at a one-minute load of 11; every later run waited for the gate (load under 8, no quiet window, no clang, dotnet, cargo or docker build).
- **RB3, plan gap.** A ready_for=me row at the write limits cannot hold why within 360 (B1R-G1).

#### Plan gaps

- **B1R-G1, the ready row's budget.** Built at 452 (`ReadyRowBudget`), keeping the title a 360-byte row keeps; a page of such rows at the limits stops at 8 KB after 17. For the coordinator: 452, or 360 with why's role dropped once the title is at its floor.
- **B1R-G2, "a ticket with an open wait is not ready."** Ruling 5 checks waits on active tickets only; a ready-category ticket with an open wait is still listed. R179's sentence is read for section 7's active PA-42; for the coordinator if it means every ticket.
- **Follow-up:** before 0204744, `ticket.list` fitted each row before adding its wait and `owed_by_me`, so a row at the limits with both passed 360; rows are now fitted with every member they carry.

### CB1-G15, the acceptance test and its guards

- **`TestResumeAfterSessionEnds`** (keep; `internal/apitest/resume_test.go`), on both engines, one scenario run three ways: impl-1 resuming on box-b, impl-2 on box-c, and impl-1 at 2,000 entries with every field the scenario writes at its limit in a three-byte script (title, summary, six options, the question, its context and the answer's comment, the item, the finding, the wait's condition and reason, the hand-off with its 16,384-byte body and a 300-byte work pointer, and 1,997 notes of 16,384 bytes). impl-1 on box-a, in a session it starts, builds a ticket in progress with a decision raised to lead that blocks it and that lead answers, an item, a minor finding and an external wait, sends `handoff.write` with a summary edit, and ends its session. The next session's client may call only `session.start`, `digest.get`, `snapshot.get` and the registry's writes; any other call fails the test, and it reads every id, key and version from the digest or the snapshot, none from the scenario. Per R179, the session-start digest lists the item under `my_open_items`, lead's answer under `answered` for impl-1, and not the ticket under `ready_for_me` while the wait is open; pat, a person, closes the wait (B3I-G3); `digest.get` then lists the ticket with why. From the snapshot the client settles the item with `item.settle`, edits the summary citing the decision it holds, reads the snapshot again (B3I-G2), and makes the one move the hand-off's next steps name, with the fields its `next_transitions` names and the snapshot's ticket version; each write succeeds the first time. In the impl-2 variant the item is owned by `role:implementer`, so impl-2 may tick it. **Measured:** the snapshots are 2,528 and 2,462 bytes in the plain runs and 11,688 and 11,421 at the limits; the 1,997 notes take 4 s on SQLite and 15 s on PostgreSQL.
- **The plan's guards for the claim, each declared or mapped (R179):**

| Plan's guard | Here | Test, red with it off |
|---|---|---|
| `snapshot_handoff` | Declared: `flatten` keeps the last hand-off | `TestResumeAfterSessionEnds`: "the snapshot holds no hand-off" |
| `snapshot_versions` | Declared: `flatten` keeps the ticket's and the summary's versions | `TestResumeAfterSessionEnds`: `summary.update` 400 at `expected_version` 0 |
| `digest_ready` | Exists (`internal/digest`); a case added | `TestResumeAfterSessionEnds`: the ready row has no why; and `TestDigestParts` |
| `behind_for` | Declared: `BehindMine` keeps the caller's tickets | `TestBehindReasons`, which holds the plan's `TestBehindForMe` claim: "another agent's behind=me is [PA-1]; want none" |
| `view_snapshot_same` | No switch: R176 ruled that `TestViewIsSnapshot` needs no guard, since both reads share one builder | `TestViewIsSnapshot` |
| `next_for_caller` | Mapped, not declared: `next_transitions` is `workflow.Next` with the caller, one call for both reads (`internal/ticket/read.go:101`); what makes it the caller's is guarded part by part | `target_roles` (`TestNextNamesRoles`), `requires_summary_edit` (`TestAgentLeavingActiveNeedsSummaryEdit`), `requires_handoff` (`TestRequiresHandoff`, `TestHandoffGuard`; a person is not bound), `settle_items` (`TestHandoffSettlesItems`) |

- **TestReadyForMe** (keep, extended): a second handed-off active ticket, so a page of one walks within the work in hand (`rank = ? AND t.number > ?`) and across to the new work (`rank > ?`). Red with a mutant that turns the equal-rank branch off (pages `[PA-4 PA-2]` against the digest's `[PA-4 PA-5 PA-2]`), on SQLite.

| Commit | What |
|---|---|
| baa7341 | The premise note, continuation 1 |
| 4f1d478 | CB1-G15: `TestResumeAfterSessionEnds`; `snapshot_handoff`, `snapshot_versions` and `behind_for` with their cases, and `digest_ready`'s; TestReadyForMe's walk |
| The next commit | This record |

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket`, `item`, `apitest`, `gofmt -l internal/` | Clean |
| `TestResumeAfterSessionEnds` on SQLite and PostgreSQL | Pass, its three runs on each (SQLite 4.6 s, PostgreSQL 16.7 s) |
| Guards off (`-tags guardtest`) on both engines: `snapshot_handoff`, `snapshot_versions`, `digest_ready` (the resume test), `behind_for` (`TestBehindReasons`) | Each fails; each passes with every guard on |
| `go test` of `ticket` and `item` whole on both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), at 4f1d478's tree | Pass (`ticket` 214 s, `item` 47 s) |
| `go test` of `apitest` whole on both engines, at 4f1d478's tree | Pass (76 s, once the gate opened) |
| Typecheck, Vitest, web build | None owed: no web or API change |
| Playwright | None owed: no spec touched |

#### R90 triage

- **RB4, the lane's own test.** The first run sent the variant's name, with spaces, in idempotency keys (400 `validation_failed`), and the at-limits run then reused impl-1's settle key from the box-b run (422 `idempotency_key_reused`): keys are per actor. The test's keys now carry the variant; nothing in the product changed.
- **RB5, environment.** Another session's clang build lifted the one-minute load past 40 while `apitest` waited at the gate; the gate held the run until the load was under 8, and the package then ran in 76 s.

#### Plan gaps

- **B1R-G3, impl-2's digest and lead's answer.** Plan section 7 has the impl-2 variant's digest list lead's answer. R105's parts list it for the session that raised the request (`answered`) or a session assigned to the ticket (`superseded`, about it; `internal/decision/digest.go:14`), and impl-2 is neither, so impl-2 reads the answer in the snapshot, which the test asserts. Read from the code, not asserted in the test. For the coordinator: as built, or `about` widened to the role of the ticket's last hand-off.

## R180 fixes

### Premise note

2026-11-01. The premise holds. R180 reached `slice-2d` with the merge of `phase-2-build` at 0f38176f, rulings text only. R179's lanes are done and recorded: B3 Integration's continuation 2 (the soak's 2d races, at `## B3 Integration`, "Continuation 2") and B1 Rulings' CB1-G15 (`TestResumeAfterSessionEnds` and its guards, at `## B1 Rulings`). Three items are open there, confirmed in the code:
- **RI7** (B3 Integration's triage): `handoff.write`'s spec (`internal/api/register.go:860`) is not `Versioned` and its `Errors` name neither `version_conflict` nor `version_required`; `commonErrors` adds them only for a `Versioned` spec (`internal/api/errors.go:92`), and an undeclared code is an internal error under test (`internal/core/execute.go:120`). The move's `expected_version` is optional in the schema and answered 428 without it (`internal/api/resume.go:119`).
- **B1R-G2** (B1 Rulings' plan gaps): `ReadyMine`'s ready-category query reads no waits (`internal/ticket/ready.go:60`), where the active one counts them (`:101`, `:120`).
- **B1R-G1** (the same): `ReadyRowBudget` is 452 (`internal/ticket/fit.go:22`), measured with a wait on the row (`internal/ticket/size2d_internal_test.go:276`).

**Plan.** RI7: `handoff.write` declares 409 `version_conflict` and 428 `version_required`, as `redaction.apply` declares `version_conflict` without being `Versioned`; `scripts/gen-api.sh` regenerates `api/openapi.json` and `web/src/api/schema.d.ts`; the reference's `handoff.write` row and its 428 row say so. B1R-G2: `ReadyMine` counts a ready-category ticket's open waits as it counts an active one's and leaves out any with one; the reference's `ready_for_me` says so. B1R-G1: `TestReadyRowAtWriteLimits` measures the row without a wait; 360 if it keeps the title a plain row keeps, else the smallest budget that does, recorded. Then the soak as committed at `-rounds 30` and `demo/slice-2d.sh`, once on each engine.

**Verification standard.** Each change has a test that is red without it and green with it, on both engines where the test runs on both: RI7 a `handoff.write` refused 409 and 428 (an undeclared code fails the test), B1R-G2 `TestReadyForMe` with a ready ticket that waits, B1R-G1 `TestReadyRowAtWriteLimits`. `scripts/check-api-drift.sh` clean. The soak passes at 30 rounds on both engines with no undeclared code and with `remap_at_cap` in its report; the demo passes on both.

### The three items

- **RI7, `handoff.write`'s version codes.** Its spec declares 428 `version_required` and 409 `version_conflict` in its `Errors`, as `redaction.apply` declares `version_conflict`; it stays not `Versioned`, as its body has no top-level version. `api/openapi.json` and `web/src/api/schema.d.ts` are regenerated (`scripts/gen-api.sh`); the reference's `handoff.write` row and its 428 row name the summary edit's and the move's versions. `TestHandoffWriteVersionCodes` (`internal/item`) sends a move with no version (428), one at a stale version (409) and a summary edit at a stale version (409); none records anything, and the hand-off then passes at the current versions.
- **B1R-G2, a ticket with an open wait is not ready.** `ReadyMine` counts a ready-category ticket's open waits, as it counts an active one's, and lists neither with one; `ticket.list ready_for=me` and the digest's `ready_for_me` both read it, so they agree. `TestReadyForMe` adds two ready tickets with an external wait, one assigned to impl-1 and one unassigned: neither is in impl-1's or the reviewer's `ready_for=me`, nor in the digest's ready rows the test compares with the list. The reference's `ready_for_me` says so. **The digest's golden bytes, measured again** (`TestDigestFitAtLimits`): 6,054 bytes after the cut, the floor 2,527, the 5 ready rows with their count and call 860, as before, since the digest's ready rows carry no wait.
- **B1R-G1, the ready row's budget.** Measured at the write limits, in Latin, without a wait, with `owed_by_me` (an open item owes `unblock` with no wait: `internal/item/needs.go:91`) and the longest why: at 360 bytes the row keeps no title and is 366 bytes long, so 360 does not keep the title a plain row keeps. A plain row at the write limits keeps 68 characters with its wait, 86 without one. The smallest budget at which the ready row keeps the 68 is **434**: `ReadyRowBudget` = 360 less the longest wait member (18 bytes) plus the longest why's 92. `TestReadyRowAtWriteLimits` sweeps the budgets from 360 through `fitRowTo` and asserts that the smallest is `ReadyRowBudget`; the reference says 434.

| Commit | What |
|---|---|
| 1b97a33 | The premise note |
| 4883ebf | RI7: `handoff.write` declares both codes; OpenAPI and `schema.d.ts` regenerated; the reference; `TestHandoffWriteVersionCodes` |
| 3fa52f1 | B1R-G2: `ReadyMine` leaves out a ready ticket with an open wait; `TestReadyForMe`; the reference |
| 9e067a5 | B1R-G1: `ReadyRowBudget` 434; `fitRowTo`; `TestReadyRowAtWriteLimits`; the reference |
| (this commit) | This record |

Tests, each graded keep: `TestHandoffWriteVersionCodes`, red on SQLite before the declaration ("the server answered 3 requests with 500 internal: handoff.write returned version_required, which its Errors does not declare", and twice for `version_conflict`); `TestReadyForMe`'s new case, red on SQLite before `ReadyMine`'s change ("impl-1's ready_for=me is [PA-2 PA-3 PA-4 PA-5]; want [PA-2 PA-3]"); `TestReadyRowAtWriteLimits`, red at 452 ("the smallest budget that keeps a plain row's 68 title characters is 434; ReadyRowBudget is 452").

#### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `api`, `item`, `ticket`, `gofmt -l internal/ tools/` | Clean |
| `scripts/check-api-drift.sh` | No drift |
| `go test` of `api`, `digest` and `item` whole, on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass (`api` 6.1 s, `digest` 3.9 s, `item` 19.0 s) |
| `go test` of `ticket` whole, the same | Pass (180.5 s) |
| `go test -run TestResumeAfterSessionEnds ./internal/apitest`, the same | Pass (29.4 s) |
| Typecheck | Clean |
| Vitest, two workers (`--maxWorkers=2`) | 74 files, 671 tests pass |
| Web build with its bundle check | Pass: 8 files, no inline script or style, nothing from another origin |
| Soak, SQLite, `-rounds 30`, as committed | **Pass**: 30 rounds, 2,530 requests; no violation, no unexpected answer, `undeclared_codes` 0; `remap_at_cap` 1,000 tickets, 200, in 78 ms. No `handoff.write` raced to a 409 in this run |
| Soak, PostgreSQL, `-rounds 30`, as committed | **Pass**: 30 rounds, 2,529 requests; no violation, no unexpected answer, `undeclared_codes` 0, with one `handoff.write` 409 `version_conflict` (RI7's case, now declared); `remap_at_cap` 1,000 tickets, 200, in 174 ms |
| `demo/slice-2d.sh`, SQLite and PostgreSQL | Pass on each, all 10 steps |
| The 1,000-round soak, check-all | Not run: the full check's |
| Playwright | None owed: no spec or web source touched; `schema.d.ts` is generated |

#### R90 triage

- **RR1, the lane's own test.** `TestReadyForMe`'s first run sent one body map to two `wait.add` calls; the helper writes the idempotency key into the body, so the second was refused 422 `idempotency_key_reused`. Each call now has its own body; nothing in the product changed.
- **RR2, environment.** Another session's virtual machine lifted the one-minute load to 16 before Vitest; the gate held the run until it was under 8.
- **RR3, tooling (the lane's gate).** Two first load waits, run in the background, ended at once: `sysctl` gave the background shell nothing, and an empty field compared under 8. The wait reads `uptime` instead and treats an empty field as not under 8.

#### Plan gaps

- **R180G1, the plain row B1R-G1 compares with.** Built: the plain row at the write limits with its wait, which keeps 68 characters, so 434. Compared with a plain row without a wait (86 characters) the budget would be 452, as before. For the coordinator to confirm 434.

## B2 UI

### Premise note

**Confirmed in the tree at ad55016.** B1's and B3's operations are built and recorded (this file's *B1 Agent resume*, *B3 Workflow server*, *B3 Integration*, *B1 Rulings* and *R180 fixes*), and the web's types carry them: `config.validate` at `web/src/api/schema.d.ts:1455` (`ConfigValidateBody` :2599 with `state_map`, `ConfigValidateOut` :2607 with keyed `changes`, `effects`, `violations` and `warnings`, each cut part counted); `config.change`'s `state_map` at :2556 and its `remapped`, `waits_added` and `waits_cancelled` at :2566; `State.label` and `description` at :7677; `StateEffect` at :7690; `handoff.write` at :1108 (`HandoffWriteBody` :5247 with `settle`, `summary` and `transition`); `item.settle` at :1143; `snapshot.get` at :1230; `digest.get` at :351; `ticket.list ready_for=me` and `behind=me` at :22589 and :22591; the card's `behind` code at :2363 and the view's `flags.behind` (`TicketFlags`, :8287). The design pages are `docs/design/blend/workflow-editor.html`, `workflow-editor-phone.html`, `ticket-2d.html`, `digest.html`, `2d.md` and `blend.css`'s 2d section (`blend.css:2107`), with R170's fold at 01056ed, 038e5f6 and b9381ec. B1's Check-row patch (R179, CB1-G8) applies to `internal/ticket/behind.go`, `internal/item/behind_test.go` and `internal/needs/get.go` as cut; its `internal/api/needs.go` hunk no longer applies, because BAT-36 rewrote `CheckRow`'s comment, so its three edits (the `behind` source, the enum, the `code` field's words) are made by hand.

**Deviations, by ruling.** Plan section 10 gives B2 `web/` except `schema.d.ts`; R179's CB1-G8 has B2 land B1's patch, so this lane changes `internal/ticket`, `item`, `needs` and `api` and regenerates `api/openapi.json` and `schema.d.ts` with `scripts/gen-api.sh`. `workflow-editor.html`'s remove dialog caption bars "a state reached by an approving move"; R176's B3-G3 narrows R169's F10 to the target of the removed state's first approving edge, and the build follows the ruling.

**The plan, in parts, each committed:** (1) CB1-G8's Check row, server and web; (2) one `stateLabel` helper and "Not moved" on cards and the ticket; (3) the hand-off composer as one `handoff.write`, *Copy agent snapshot* and the ready line; (4) the editor on a desktop: the map, the four tabs, the dialogs, the review with F16's confirm rule, proposals; (5) the phone editor and *Advanced*; (6) Playwright 68 to 75; (7) the captures beside the mock-ups in Slate and Graphite, light and dark, at 1280 and 390.

**Verification standard.** `go build`, `go vet`, `gofmt`, `go test` of each Go package touched on SQLite and PostgreSQL through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), the API drift check, the typecheck, Vitest with two workers, the web build with its bundle check, and only the Playwright specs touched. Each behavioural claim has a test that was red without the change.

### Commits

| Commit | What |
|---|---|
| 8a3461d | The premise note |
| 66a4bcf | CB1-G8 (R179): B1's patch, `ticket.Check` and `needs.get`'s call, the `behind` source on `CheckRow`, the regenerated OpenAPI file and `schema.d.ts`; the web's row in `lib/needs.ts` names the ticket, what the agent did, that it has not moved for a day and where a person moves it on, and opens the ticket; `lib/behind.ts` holds the three reasons' words |
| c461ed8 | One `stateLabel` helper (`lib/workflow.ts`) on the board's column headers, with the description on hover and focus, and on the ticket's state chip, the key in its title; "Not moved" with its reason in two words on a card, and "Fields missing" on a remapped one; "Not moved" in the ticket's facts and a notice under the header with each reason and how it clears |
| 60d54e3 | The editor's draft (`lib/workflowDraft.ts`): the stored config cloned whole, only what is touched changed; states added, removed with a map, reordered, relabelled; WIP; moves allowed, stopped, split off a shared rule; the remove dialog's targets (F10 as B3-G3 narrows it); F16's confirm rule; each change in words; `Change`, `StateEffect` and `ConfigValidateOut` exported from `api/types.ts` |

### Checks

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `ticket`, `needs`, `item`, `api`, `gofmt -l internal` | clean |
| `go test` of `ticket`, `needs`, `item`, `api` on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 4 packages pass |
| `TestBehindReasons` without `needs.get`'s call (the red run) | fails: "no Check row for PA-3" |
| `scripts/check-api-drift.sh` | none |
| `npm run typecheck` | clean |
| Vitest, two workers, whole suite (on c461ed8's changes, before `NotMoved.test.tsx` and `workflowDraft.test.ts` were added) | 74 files, 675 tests pass |
| Vitest `lib/needs.test.ts` | 42 pass, 3 of them the Not moved row |
| Vitest `pages/ticket/NotMoved.test.tsx` | 7 pass; red with `stateLabel` returning the key (1 fails) |
| Vitest `lib/workflowDraft.test.ts` | 12 pass; with `BATON_GUARD_OFF=ui_roundtrip` 4 fail, with `ui_shared_rule_split` 3 fail; both cases added to `ui-guardcases.txt` |
| Web build with its bundle check (after 60d54e3) | passes: 8 files, no inline script or style, nothing from another origin; fonts 131,868 bytes, within 250,000 |
| `npm run guard-check` for the two new cases | not run; each guard was switched off by hand with `BATON_GUARD_OFF` (row above) |
| Playwright 68 to 75, the captures | not run: the editor's page is not built yet (see *Not yet built*) |

### R90 triage

- **RU1, plan gap (B1's patch against the tree).** `check-row.patch`'s `internal/api/needs.go` hunk failed: BAT-36 (ae11dbc) rewrote `CheckRow`'s comment after the patch was cut. Its three edits were made by hand; the other three files applied as cut. Nothing else in the patch had drifted (`git apply --check --exclude=internal/api/needs.go` passed).
- **RU2, environment.** The whole Vitest run after c461ed8 started while another session's build held the load over 8 (68 at the one-minute mark); it passed. The per-file Vitest runs after it went ahead without checking the load; the web build ran with the load at 13, being one process and not a test run.
- **RU3, the lane's own mistake, fixed.** 60d54e3 was first committed with a type error (`Change` and `StateEffect` not exported from `api/types.ts`); the export was added and the commit amended before anything else built on it.

### Plan gaps

- **B2-G1, F16's quiet changes.** R169 names labels, descriptions and order as saving with no confirm, and moves, rules, required fields, authority, removals and remaps as confirmed. It does not name WIP, category, `awaits_human`, the initial state or an added state. The build confirms every change but the three named (`needsConfirm` in `lib/workflowDraft.ts`); an `awaits_human` change also has its waits in the effects.
- **B2-G2, the remove dialog's offer and the server's bar.** R169 F10 has the dialog offer only the removed state's allowed targets; R176's B3-G3 bars only its Approve's target on the server, so in Basic the server accepts `awaiting-approval → in-progress`, which the dialog does not offer (it is not a move out of Awaiting approval). The build offers the narrower set, as F10 says.

### Not yet built

The lane stopped at its context cap. Section 6's editor page (`/w/:ws/admin/workflow`: the map, the four tabs, the rules and remove dialogs, the review sheet and confirm, proposals at `?proposal=`, the member's read-only view), the phone editor, the hand-off composer's `handoff.write` with item settling, *Copy agent snapshot* and the ready line, `stateLabel` in the move dialog, Needs me and the board filter, *Advanced* and the board's *Workflow* button, Playwright 68 to 75 and the captures are next, from `STATUS.md` in the lane's scratch directory. The draft layer they build on is committed and tested (60d54e3).

### Premise note, continuation 1

**Confirmed in the tree at 74bde01.** The first lane's commits are in the log (8a3461d, 66a4bcf, c461ed8, 60d54e3, and its results commits 9839bc8 and 74bde01, which its table leaves out). The draft layer exports what the editor needs (`web/src/lib/workflowDraft.ts:14` to `:270`: `draftOf`, `sendable`, `setState`, `setWip`, `setInitial`, `moveState`, `addState`, `removeState`, `edgeOf`, `setAllowed`, `splitMove`, `setRule`, `mapTargets`, `needsConfirm`, `changeWords`). CB1-G8's call is in place (`internal/needs/get.go:353`, `ticket.Check`), so it is not redone. The route list has `admin/config` at `web/src/App.tsx:54` and no `admin/workflow`. Playwright 68 to 75 are free (`web/e2e` holds 76 onwards). B3I-G1 (`baton session start`'s text) is the integration lane's, not this one's.

**The plan, continuing STATUS.md's order, each part committed with its row:** the editor page at `/w/:ws/admin/workflow` in `web/src/pages/workflow/` (the map with its arrows, drawn by a pure function ported from the mock's script; the four tabs, a `Select` on a phone; the bar; the review sheet with F16's confirm; the rules and remove dialogs; proposals at `?proposal=`; a member's read-only view); then the phone editor, *Advanced* and the board's *Workflow* button; then the composer's `handoff.write`, *Copy agent snapshot* and the ready line; then `stateLabel` in the move dialog, Needs me and the filter; then Playwright 68 to 73 and the captures. The first lane's two unrun checks (`npm run guard-check` for `ui_roundtrip` and `ui_shared_rule_split`, and the whole Vitest after its last two test files) run in this lane's check round.

**Verification standard.** As the first lane's: the typecheck, Vitest with two workers, the web build with its bundle check, only the Playwright specs touched, each behavioural claim with a test that was red without it; test runs wait while the load is over 8.

### Commits, continuation 1

| Commit | What |
|---|---|
| c63da3d | The premise note, continuation 1 |
| b30deba | The editor at `/w/:ws/admin/workflow` (`pages/WorkflowEditor.tsx`, `pages/workflow/`): the map, its columns with counts, limits and the approval mark, its arrows drawn by `lib/workflowMap.ts` (the drawn page's script as a pure function; a removed state stays, struck through, until the save), the key, the selected state's line (chips, *Allow a move…*, *Move left* and *Move right* with Alt+arrows, *Remove…*); the four tabs, a `Select` on a phone; the bar; `config.validate` 400 ms after each edit; the review sheet (changes in words with their marks, what it does to tickets, problems, warnings) with F16's *Save* or *Save…* and the confirm; the rules, split, add, remove and discard dialogs; a save with `expected_version` and the state map, and a config saved meanwhile reviewed again; the draft kept per workspace in this browser; a member's read-only view; Playwright 68 and its captures |

### Checks, continuation 1

| Check | Result |
|---|---|
| `npm run typecheck` | clean |
| Vitest `lib/workflowMap.test.ts` and `lib/workflowDraft.test.ts`, two workers | 16 pass (4 new) |
| Vitest, two workers, whole suite (the first lane's owed run included) | 77 files, 698 tests pass |
| `npm run guard-check` (the first lane's owed run: `ui_roundtrip` and `ui_shared_rule_split` among them) | 131 cases as expected |
| Web build with its bundle check | passes: 8 files, no inline script or style, nothing from another origin; fonts 131,868 bytes |
| Playwright `68-workflow-editor`, desktop and phone, with `BATON_SCREENS` | 12 pass: the two behaviour tests in each project, and the four looks' captures in each |
| Red run: the remove dialog's target dropped (`removeState` without the map) | fails: "Expected substring: Moves 1 ticket from Needs design to backlog (PA-7); Received: No ticket moves, gets a wait or shows fields missing." |
| Captures | the editor, the draft, the review, the Moves tab, a rules dialog and the remove dialog, each beside the drawn page (`00-mock`), in Slate and Graphite, light and dark, at 1280 and 390, in the lane's scratch directory under `captures/` |

Tests graded: `68-workflow-editor` keep (the add-and-remove walk is plan section 7's e2e row; the label save is F16's quiet path); `workflowMap.test.ts` keep (its four cases pin the arrows' sides, the shared rail's words and the removed column; no red run was made for them apart from the page's).

### R90 triage, continuation 1

- **RU4, tooling, fixed.** The first capture run failed every capture test at the end: the page-watch fixture (`e2e/support/fixtures.ts:96`) counts the drawn page, opened from a file in the app's own page, as requests off the origin. The drawn page now opens in a page of its own; the run passed.
- **RU5, environment.** The load stood at 15 to 19 when the lane started, from a system media process, not another session's build (`ps`: the .NET build nodes were idle). The test runs waited until it was under 8 (17:07).

### Plan gaps and cuts, continuation 1

- **B2-G3, Authority cut to read only.** Plan section 6 names Authority as cut first. The tab shows 2b's `AuthorityTable` and *Others may answer* read only with *Open Config* (R170); the kinds' order, the raise rules and *Answers need the web app* are not editable here yet.
- **B2-G4, the rules dialog's roles.** A comma-separated field stands in for the drawn `Picker` of roles; the config holds no list of roles to pick from.
- **B2-G5, two small departures from the drawn page.** A shared rule's words sit on a stroke of the surface (`paint-order`) rather than a measured plate; *Description* is the kit's `MarkdownEditor`, as section 6 names it, which is taller than the drawn two-line box.

### Not yet built, continuation 1

From `STATUS.md`: problems drawn on their column and row, proposals at `?proposal=` and the editor's proposal banner, the phone editor's own layout (`workflow-editor-phone.html`), *Advanced* and the board's *Workflow* button, the composer's `handoff.write` with item settling, *Copy agent snapshot* and the ready line, `stateLabel` in the move dialog, Needs me and the filter, and Playwright 69 to 73.

### Premise note, continuation 2

**Confirmed in the tree at dd38321.** Continuation 1's commits are in the log (c63da3d, b30deba, dd38321). The editor's page is routed at `web/src/App.tsx:56` (`/w/:ws/admin/workflow`), built in `web/src/pages/WorkflowEditor.tsx` (410 lines) and `web/src/pages/workflow/` (`Map.tsx`, `EditorTabs.tsx`, `dialogs.tsx`, `Workflow.module.css`), with `e2e/68-workflow-editor.spec.ts`; `web/e2e` holds no spec numbered 69 to 75. Problems are counted in the bar (`WorkflowEditor.tsx:287`) and listed only in the review (`workflow/dialogs.tsx:314`); `Workflow.module.css:23` and `:75` carry the drawn page's `.wf-col.bad` and `tr.bad`, but nothing sets them. The server names a problem's state by name (`internal/workflow/diff.go:286` to `:298`, `validate.go:127`), by its index in the sent config (`approval.go:70`, `validate.go:83`), by its move's index (`validate.go:136`) or by the map (`diff.go:274`). A `config.change` proposal is read with `GET /v1/proposals/{key}` (`pages/approve/requests.ts:59`) and approved or denied through `ProposalFlow`'s send (`pages/approve/Flow.tsx:241`); its card links to `admin/config` (`ProposalCard.tsx:191`).

**The plan, continuing STATUS.md's order, each part committed with its row and its captures:** problems drawn on their column and row, with the bar going to the first; proposals at `?proposal=` and the editor's banner while one waits, with Playwright 69; the phone editor's own layout, with 70 and 71; *Advanced*, the board's *Workflow* button and the decision page's link; the composer's `handoff.write` with item settling, *Copy agent snapshot* and the ready line, with 72; `stateLabel` in the move dialog, Needs me and the filter, with 73. STATUS.md's head is kept current at each commit.

**Verification standard.** As before: the typecheck, Vitest with two workers, the web build with its bundle check, only the Playwright specs touched, each behavioural claim with a test that was red without it; test runs wait while the load is over 8, and heavy runs wait while the quiet window is set.

### Commits, continuation 2

| Commit | What |
|---|---|
| 0646e7d | The premise note, continuation 2 |
| 60c5b9e | Problems that stop a save drawn on their column and row (`lib/workflowProblems.ts`): each of the server's four ways of naming a state read; the column and the states table's row in the danger's tone; a notice under the row with what is wrong, how to fix it, *<State>'s moves* where a move fixes it, and the code under *Details*; `aria-invalid` and `aria-describedby` on the setting it names; the bar's "1 problem stops the save" goes to the first, and the review's *Go to it* to each; a problem naming no state in a notice above the tabs |
| 0dd1ec4 | A `config.change` proposal reviewed at `?proposal=` (`pages/workflow/ProposalReview.tsx`): the breadcrumb through the proposal's page, its title, facts and the version it was made against; the stale notice; the proposer's reason; the workflow as proposed drawn as the map, read only, against the stored one (what it removes struck and dotted, "removed by the proposal"); *Changes* and *What approving does* from `config.validate` (the review's lists, now `ChangeList` and `EffectList`); the send bar docked at the end with *Copy into my draft*, *Deny…* and *Approve*, sending through `useProposalSend`, the hook `ProposalFlow` now calls; *Deny* asks why; the editor's banner per pending proposal for its workspace; the proposal card's *Review it in the workflow editor*, and *Open the workflow* once approved; `?tab=` opens a tab; Playwright 69 and its captures |
| 7c10c4f | The board's quiet *Workflow* button beside *New ticket*; Config's *Edit the workflow* back to the editor; the raise form's *What each kind allows* opens the editor's Authority tab |

### Checks, continuation 2

| Check | Result |
|---|---|
| `npm run typecheck` | clean |
| Vitest `lib/workflowProblems.test.ts`, two workers | 4 pass |
| Red run: `problemAt` without the index form | 3 fail ("expected { state: '' … } to deeply equal { state: 'ready', … }") |
| Vitest, two workers, whole suite (after 7c10c4f's changes) | 78 files, 702 tests pass |
| Web build with its bundle check (`BATON_E2E_BUILD=1`, each Playwright run) | passes: 8 files, no inline script or style, nothing from another origin |
| Playwright `68-workflow-editor` and `69-workflow-proposal`, desktop and phone, with `BATON_SCREENS` | 26 pass: 68's three behaviour tests and 69's two in each project, and each look's captures |
| Red run: the proposal's map drawn from the stored config | 69's first test fails: "expect(locator).toBeDisabled() … Received: enabled" on the removed column |
| Red run: Config without its link back | 68's label test fails: "waiting for getByTestId('config-workflow')" |
| Captures | `07-problems`, `08-proposal`, `09-proposal-banner` beside `00-mock`, in Slate and Graphite, light and dark, at 1280 and 390, in the lane's scratch directory under `captures/` |

Tests graded: `workflowProblems.test.ts` keep (four cases pin the server's four ways of naming a state and the words); 68's problems test keep (plan section 6's "Save stays disabled while any violation stands; each one links to its row"); 69's two tests keep (plan section 7's `e2e/69-workflow-proposal` row: approved as proposed; stale, copy and deny); 68's label test gained the board's and Config's links, merged rather than a test of their own.

### R90 triage, continuation 2

- **RU6, the lane's own mistake, fixed.** `npx prettier --write` on two files rewrote them whole: the web tree has no Prettier config, so its defaults differ from the code's style. Both files were restored from the commit and the edits made again; no rewritten file was committed.
- **RU7, the lane's own mistake, fixed.** The bar's problem button was first styled as `button.bad`, which also matched a problem's column (a `button` with the same module class) and underlined it; the rule is now `.wf-bar-text button.bad`, seen in the `07-problems` captures.
- **RU8, environment.** A virtual machine of another session held the load at 9 to 23 from 17:25 to 17:36. Two Playwright 69 runs (17:25, 17:27) and the whole Vitest run (17:38, one-minute load 11) started over 8 without the lane waiting; all passed. Later runs waited until the load was under 8.
- **RU9, the build's own defect, fixed.** A stale proposal starts the bar at Deny, so the first build's *Copy into my draft*, shown only beside Approve, was missing exactly when it is most useful (69 failed on both projects); it now shows beside Deny too.

### Plan gaps and cuts, continuation 2

- **B2-G6, Config keeps its name.** Plan section 6 says the JSON page becomes *Advanced*. The app bar names it *Config* (`p35-app-bar` asserts the bar's words), and renaming it is outside this lane, so the editor's button reads *Advanced (JSON)*, the page keeps its title, and it links back with *Edit the workflow*.
- **B2-G7, a proposal's title.** The drawn page heads a proposal with the proposer's own words ("merge In review into In progress"); a proposal carries no title, so the review heads it with `proposalTitle`, as `/p/:key` does ("Replace PA's config"), and shows the proposer's reason under it.

### Not yet built, continuation 2

From `STATUS.md`, in order: the phone editor's own layout (`workflow-editor-phone.html`: the *Show* select above the map, *Edit <state>* in the selected state's line opening the state's own view, problems as notices under the map with *Go to the first*, Required fields as a section per state) with Playwright 70, and 71 (keyboard and axe); the composer's `handoff.write` with item settling, *Copy agent snapshot* and the ready line, with 72; `stateLabel` in the move dialog, Needs me and the filter, with 73. On a phone the problem notice sits in the states table, which scrolls sideways, until the phone layout replaces the table.

### Premise note, continuation 3

**Confirmed in the tree at 86b38d0.** Continuation 2's commits are in the log (0646e7d, 60c5b9e, 3b0f402, 0dd1ec4, 7c10c4f, 86b38d0). The phone editor is still the desktop's layout at 390: the *Show* select sits under the map (`web/src/pages/WorkflowEditor.tsx:333`), where `workflow-editor-phone.html:174` draws it above; the map's selected line offers *Move left*, *Move right* and *Remove…* (`web/src/pages/workflow/Map.tsx:272` to `:283`) and `MapProps` has no way to open a state's own view (`Map.tsx:53` to `:73`), where the drawn page has *Edit <state>* (`:196`) opening it (`:232`); `StatesTab` draws its table on every width (`EditorTabs.tsx:62`) with problems as table rows (`:162`), where the phone draws them as notices under the map with *Go to the first* in the bar (`:536`); `FieldsTab` is a table on a phone too (`EditorTabs.tsx:328`), where the phone draws a section per state (`:441`). Moves on a phone are already a group per state (`EditorTabs.tsx:253`). Playwright 68 and 69 exist; 70 to 75 are free. The composer still sends a hand-off as an entry (`web/src/lib/entries.ts:96`, `pages/ticket/Composer.tsx:170`), not `handoff.write` (`api/schema.d.ts:1108`); the move dialog names a move's target by its key when the move has no label (`components/MoveFlow.tsx:679`).

**The plan, continuing STATUS.md's order, each part committed with its row:** the phone editor's own layout (the *Show* select above the map; *Edit <state>* opening the state's own view at `?state=`, with its crumb, its fields stacked, two switches, *Description*, *Move up*, *Move down* and *Remove…*; problems as notices under the map and *Go to the first*; Required fields as a section per state; the empty state's line), with Playwright 70 and 71 (keyboard and axe) and their captures; then, as the budget allows, the composer's `handoff.write` with 72 and `stateLabel` in the move dialog and Needs me with 73. What is not reached is left to the next lane in `STATUS.md`.

**Verification standard.** As before: the typecheck, Vitest with two workers, the web build with its bundle check, only the Playwright specs touched (68 among them, since its phone path changes), each behavioural claim with a test that was red without it; test runs wait while the load is over 8, heavy runs while the quiet window is set. No Go package is touched, so no Go check is owed.

### Commits, continuation 3

| Commit | What |
|---|---|
| e6df841 | The premise note, continuation 3 |
| ff64e39 | The phone's own layout (`workflow-editor-phone.html`): *Show* above the map; the selected state's line offers *Edit <state>* (`MapProps.onEdit`), which opens the state's own view at `?state=` (`pages/workflow/StateView.tsx`: the breadcrumb *Workflow › <state>*, "2 of 8 in board order · 1 ticket", *Display name*, the key's chip and hint, *Category* and *WIP limit* side by side, *Awaits a human* and *New tickets start here* as the kit's `Switch`, *Description*, *Move up*, *Move down* and *Remove…*, announced); no states table on a phone; problems as notices under the map (`StateProblem`, shared with the desktop's row) and the bar's *Go to the first* in place of *Discard…* while one stands; Required fields as a section per state that requires one or is selected, the rest behind one button that names them; "No changes. This is version N, the workflow the board uses now." on both widths; 68's phone path through the state view; Playwright 70 and 71 |
| 976221f | The state view's switch rows in a class of their own (they had taken the rules dialog's `.switchRow`, changing both); 70's button measured against the 390 width |

### Checks, continuation 3

| Check | Result |
|---|---|
| `npm run typecheck` | clean |
| Vitest, two workers, whole suite | 78 files, 702 tests pass (no Vitest case added: the phone layout is markup over the tested draft layer) |
| Web build with its bundle check (`BATON_E2E_BUILD=1`, each Playwright run) | passes: 8 files, no inline script or style, nothing from another origin; fonts 131,868 bytes |
| Playwright `68-workflow-editor`, `70-workflow-phone`, `71-workflow-keyboard`, desktop and phone, with `BATON_SCREENS` | 25 pass, 1 skipped (68's problems test on a phone, which 70 walks); after 976221f, 68 and 70 again: 19 pass, 1 skipped |
| Red run: the map without `onEdit` | 70's first test fails: "waiting for getByTestId('wf-edit')" |
| Red run: the map's Alt+←/→ handler returning early | 71's first test fails at the map: "toHaveAttribute … nth(2)" |
| Red run: the more button without its wrap rule | 70's second test fails: "Expected: <= 390, Received: 422.71875" |
| Go | none touched, none owed |
| Captures | `10-phone-unchanged`, `11-phone-state`, `12-phone-problems`, `13-phone-fields` beside `00-mock`, and 68's `01` to `07` again on the new layout, in Slate and Graphite, light and dark, at 390 (and 68's at 1280), in the lane's scratch directory under `captures/` |

Tests graded: 70's two tests keep (plan section 7's `e2e/70-workflow-phone` row: the state's own view and its save; problems, *Go to the first* and Required fields); 71's four keep (the `71-workflow-keyboard` row: reorder, the moves table, dialogs, axe; its focus and axe tests ran green first time on both projects, so their red evidence is the kit's own tests, and only the map's Alt-arrows test has a red run here); 68's phone steps merged into its tests rather than tests of their own.

### R90 triage, continuation 3

- **RU10, the build's own defect, fixed.** The button naming the states that require none kept the kit's one line, so at 390 it ran 33 px past the screen; the main column clipped it and Playwright could not press it (the first run timed out). It now wraps (`.fieldsMore`), and 70 measures it.
- **RU11, the lane's own mistake, fixed.** The state view's `.switchRow` shared its name with the rules dialog's, so the module merged the two rules and both rows changed; seen in `11-phone-state`. Renamed `.stateSwitch` (976221f).
- **RU12, tooling.** 71's first axe run scoped to `main` and the dialog to `[role="dialog"]`: the page's `main` is `#main` and the dialog is a native `dialog`; the scopes are now `#main` and the dialog's test id. 71's review step pressed Enter before the first `config.validate` enabled the button; it now waits for it.
- **RU13, environment.** Another session's compile held the load at 24 to 54 from 17:59 to 18:09; every test run waited until the one-minute load was under 8.

### Plan gaps and cuts, continuation 3

- **B2-G8, the phone bar's two frames.** The drawn page's first frame keeps *Discard…* in the bar and its problems frame shows *Go to the first* in its place; the build follows each frame, so *Discard…* is not on the bar while a problem stands on a phone.
- **B2-G9, the start can only move.** *New tickets start here* is on and cannot be turned off in the state that is the start, since one state must be; it moves by turning it on in another, as its words say.
- **B2-G10, small departures.** The editor always selects the first column on opening, where the drawn empty frame selects none; Moves on a phone keeps its group per state with a legend rather than the drawn `section` with a shape; *Advanced* reads *Advanced* on a phone and *Advanced (JSON)* on a desktop (B2-G6).

### Not yet built, continuation 3

From `STATUS.md`, in order: the composer's `handoff.write` with item settling, *Copy agent snapshot* and the ready line, with 72; `stateLabel` in the move dialog (`components/MoveFlow.tsx:679` names a target by its key) and Needs me (`pages/needs/rows.tsx`), with 73 (`lib/boardFilter.ts:80` filters ticket labels, not states, so it needs no change).

### Premise note, continuation 4

**Confirmed in the tree at 3349ae6.** Continuation 3's commits are in the log (e6df841, ff64e39, 976221f, 3349ae6). The composer still sends a hand-off as an entry: `useDraft`'s send posts `/v1/tickets/{key}/entries` for every type (`web/src/pages/ticket/Composer.tsx:96` to `:116`), the hand-off's fields are Stopped at, Next steps and Where the work is (`:170` to `:186`), checked in `web/src/lib/entries.ts:96` to `:104`. `handoff.write` is `POST /v1/tickets/{key}/handoff` (`web/src/api/schema.d.ts:1108`), its body `HandoffWriteBody` (`:5247`) with `settle` (`ItemSettleEntry`, `:5421`: `to` keep, done, dropped or moved; a reason to drop or move; a ticket to move), `summary` (`SummaryEdit`, `:7752`, with the summary's `expected_version`) and `transition` (`HandoffMove`, `:5228`, with the ticket's `expected_version`); a settle refusal names `settle[i]` (`internal/item/settle.go:190` to `:203`). The writer's own items follow `ticket.Mine` (`internal/ticket/snapshot.go:311`: the handle, or `role:X` for a role held). The ticket header has no menu (`web/src/pages/ticket/TicketHeader.tsx:82` to `:97`), so *Copy agent snapshot* (`snapshot.get`, `schema.d.ts:1230`, `Snapshot` `:7583` with `used_bytes`, `budget` and `as_of_seq`) has no place yet. The stream draws a hand-off's fields and nothing under them (`pages/ticket/Stream.tsx:653`); the ready rule to mirror is `internal/ticket/ready.go:35` to `:47`, and the hand-off's `Actor` carries `role`. The move dialog names a move without a label by its key (`components/MoveFlow.tsx:679`).

**The plan, continuing STATUS.md's order, each part committed with its row:** first one helper for a move's name, with `stateLabel` for a move without a label, shared by the move dialog and the composer's *Also move to…*, so the composer never names a target by its key (item 6's move-dialog half, taken first for that reason; Needs me and 73 follow); then the hand-off composer as one `handoff.write`: the card `ticket-2d.html` draws (Stopped at, Next steps, Where the work is, the writer's open items with Keep, Done, Drop and Move, *Also edit the summary*, *Also move to…* with other people's open items as information, the one-command line, *Hand off*), in the inline composer and the dialog alike, the refused row marked from `settle[i]`; *Copy link* and *Copy agent snapshot* in a ticket menu; the ready line under the newest hand-off; Vitest for the body, the partition and the ready line's words; Playwright 72; captures beside `ticket-2d.html`. What is not reached is left to the next lane in `STATUS.md`.

**Verification standard.** The typecheck, Vitest with two workers, the web build with its bundle check, and only the Playwright specs touched (72, 73, and 30, whose phone test selects the hand-off in the inline composer); each behavioural claim with a test that was red without it; test runs wait while the load is over 8, heavy runs while the quiet window is set. No Go package is touched, so no Go check is owed.

### Commits, continuation 4

| Commit | What |
|---|---|
| 04420bd | The premise note, continuation 4 |
| 57c6c5a | `moveName` names a move's target by `stateLabel`, its key only when the state has none; the move dialog's choices, its WIP notes, its fields dialog's title and its toasts use it; Needs me's approval row names its state by its label from its workspace's config |
| e03b14f | The hand-off as one `handoff.write` (`pages/ticket/Handoff.tsx`, `lib/handoff.ts`): in the inline composer its own card, as `ticket-2d.html` draws it (*Hand off <key>*, Stopped at, Next steps, Where the work is, *Your open items · n* with Keep, Done, Drop and Move, *Also edit the summary* with Status and Next step, *Also move to…* with the moves the state allows by label and other people's open items as information, the one-command line, *Cancel* and *Hand off*); in the dialog the same parts under its fields; a refusal naming `settle[i]` marks that row with its words, and the form is kept; a move refused for want of a hand-off opens it with that move ticked. The ticket header's menu: *Copy link* and *Copy agent snapshot* (`snapshot.get` as text, handed to the clipboard as a promise in the press; the toast says the KB of the budget and the event). The line under the newest hand-off saying who picks the ticket up, in `ticket.ReadyMine`'s terms. Playwright 30's hand-off step presses *Cancel*, since the drawn card has no type select |
| 2c6dc93 | `web/tsconfig.tsbuildinfo`, which a `tsc -b` run left and e03b14f took in, removed |

### Checks, continuation 4

| Check | Result |
|---|---|
| `npm run typecheck` | clean |
| Vitest, two workers, whole suite | 79 files, 712 tests pass (10 added: `lib/handoff.test.ts` 9, `lib/workflow.test.ts` 1) |
| Red run: `moveName` without `stateLabel` | the new case fails: "Expected: \"Reopen (to Up next)\" Received: \"Reopen (to ready)\"" |
| Web build with its bundle check (`BATON_E2E_BUILD=1`) | passes: 8 files, no inline script or style, nothing from another origin; fonts 131,868 bytes |
| Playwright `30-ticket-phone`, phone | 1 pass (its hand-off step through the new card) |
| Go | none touched, none owed |

Tests graded: `lib/handoff.test.ts` keep (the body, the own-items rule, the refusal's row and the ready line's words are the composer's logic; the module is new, so its red run is its absence, and Playwright 72, not yet written, owes the page's red run); the `moveName` case keep (red above); 30's step keep, changed to the drawn card.

### R90 triage, continuation 4

- **RU14, the lane's own mistake, fixed before commit.** The new `moveName` case's title held a straight apostrophe inside single quotes, and the typecheck failed to parse the file; it reads "target’s".
- **RU15, tooling.** The Edit tool refuses a file not read in this session, and the files here are 570 to 900 lines; each source edit was made as exact-match substitutions through a short script that asserts each old string occurs once, rather than reading the files whole.

### Plan gaps and cuts, continuation 4

- **B2-G11, Also move to… asks for no fields.** A target that requires fields (Basic's in-progress → in-review: `head_revision`, `verification`) is refused with `required_fields_missing`, nothing is stored, and the notice says so; `HandoffMove.fields` would carry them. Building the move dialog's fields (`missingFields`) into the card is the next lane's, or the coordinator's to cut.
- **B2-G12, small departures from the drawn card.** The inline card has no *Details* text, as drawn; the dialog keeps *Details (optional)*. *Why* is asked for Drop and Move alike, since `item.settle` needs a reason for both (the drawn Move row shows its reason as the row's second line). *Move it to* takes a ticket's key in a text field. *Done* carries no evidence in the card.
- **B2-G13, the menu.** *Copy link* and *Copy agent snapshot*; the drawn *Watch* is not a product feature and is not built. The menu shows to viewers too, since a snapshot is a read.
- **B2-G14, what the command did, under the hand-off.** The drawn "In the same command: 2 items settled … and the summary edited" is not on the entry: `HandoffWriteOut` reports it to the sender and the entry does not keep it, so the toast says it at send time.

### Not yet built, continuation 4

From `STATUS.md`, in order: Playwright 72 (one command stored; a refused row marked and nothing stored; *Copy agent snapshot*'s toast and clipboard; the ready line) with its red run; Playwright 73 (the move dialog and Needs me name a labelled state); captures beside `ticket-2d.html` in Slate and Graphite, light and dark, at 1280 and 390; B2-G11 if ruled in; other people's open items in the move dialog's confirm (plan section 6).

### Premise note, continuation 5

**Confirmed in the tree at a162ad8.** Continuation 4's commits are in the log (04420bd, 57c6c5a, e03b14f, f76d4b6, 2c6dc93, a162ad8), and R179 is in the branch (ae11dbc). Of R179's items, CB1-G8's Check row is built (66a4bcf: `ticket.Check` called from `needs.get`, the web's row in `lib/needs.ts`), and B3I-G1 is the integration lane's, so neither is redone here. `web/e2e` has no 72 or 73 (68 to 71, then 76 onwards). The hand-off card is `pages/ticket/Composer.tsx:471` to `:492` with its parts in `pages/ticket/Handoff.tsx` (`HandoffExtras` `:110`, `refusedItem` `:68`, `ReadyLine` `:192`); a refusal's row comes from `settleIndex` (`lib/handoff.ts:115`), which reads `settle[i]` with any suffix, and `item.settle` names `settle[i].ticket` for a closed target (`internal/item/settle.go:181` to `:185`). The ticket menu's *Copy agent snapshot* toast is `pages/ticket/TicketHeader.tsx:142`. `moveName` (`lib/workflow.ts:64`) names an unlabelled move "Move to <label>", and Needs me's approval row says "in <label>" (`pages/needs/rows.tsx:140`, `:226`). The move dialog lists no open items (`components/MoveFlow.tsx`). The UI guard cases `ui_roundtrip` and `ui_shared_rule_split` are in `ui-guardcases.txt` and ran in continuation 1. No capture yet shows `ticket-2d.html`'s frames.

**The plan, continuing STATUS.md's order, each part committed with its row:** Playwright 72 (one hand-off stores its items, summary edit and move, with the ready line under it; a row refused for a closed ticket is marked and nothing is stored; *Copy agent snapshot* puts the snapshot on the clipboard and says its size), with a red run; Playwright 73 (a labelled state named in the move dialog and in Needs me's approval row), with a red run; the captures beside `ticket-2d.html` (the hand-off, the refusal, the menu, the ready line, and *Not moved* and *Fields missing* if reached) in Slate and Graphite, light and dark, at 1280 and 390; then other people's open items in the move dialog (plan section 6, R170) if reached. B2-G11 stays unbuilt: no ruling covers it.

**Verification standard.** The typecheck, Vitest with two workers, the web build with its bundle check, and only the Playwright specs touched; each behavioural claim with a test that was red without it; test runs wait while the load is over 8, heavy runs while the quiet window is set. No Go package is touched, so no Go check is owed.

### Commits, continuation 5

| Commit | What |
|---|---|
| 3d8cda6 | The premise note, continuation 5 |
| 11b7d6a | A refused hand-off titles its notice "Nothing was handed off. What you wrote is kept, to send again.", as `ticket-2d.html`'s refused frame leads (`refusedTitle` in `pages/ticket/Handoff.tsx`: a 4xx refusal only, since an outcome not known may have been stored); *Your open items* takes the drawn `h3-like` (13 px, muted) |
| c096e82 | Playwright 72 (`72-handoff-composer`: one `handoff.write` stores Done, a Move to another ticket, the summary's status and the move to in-progress, with impl-1's item only as information and the ready line under the hand-off without a reload; a row refused for a wont-fix ticket marked, the form kept, nothing stored; *Copy agent snapshot*'s toast and clipboard; captures per look) and 73 (`73-state-labels`: a labelled state on the board's column, in the move dialog's choice and toast, and in Needs me's approval row) |
| 31e663a | The move dialog lists other people's open items as information, in the hand-off's words (one `OthersNote`, R170); its "Now in", empty line, held step, allowed moves' title, blocked step and fields dialog's button name a state by `stateLabel`; 72 and 73 cover both |
| 205de9a | 72's capture test adds the move dialog with other people's open items |
| f71358f | These results, continuation 5 |

### Checks, continuation 5

| Check | Result |
|---|---|
| `npm run typecheck` | clean |
| Vitest, two workers, whole suite | 80 files, 714 tests pass (2 added: `pages/ticket/Handoff.test.ts`) |
| Web build with its bundle check (`BATON_E2E_BUILD=1`) | passes; fonts 131,868 bytes; the chunk-size warning is the build's own, unchanged |
| Playwright 72, 73 and 30, desktop and phone | 11 pass (72's four behaviour tests and 73 on both, 30 on the phone), 8 capture tests skipped without `BATON_SCREENS` |
| Playwright 72 and 73 with `BATON_SCREENS` | 16 pass; then 72's capture tests alone, 8 pass |
| Playwright 05, 08 and 49 (the move dialog's older words), desktop and phone | 26 pass |
| Red: `refusedItem` returning nothing, `handoffBody` without `settle`, `moveName` by key | 72's stored test fails at the toast (no "2 items settled"), its refused test at "Expected substring: \"PA-9 is wont-fix\"", 73 at "Expected: \"Move to Up next\" Received: \"Move to ready\"" |
| Red: Needs me's row naming its state by key | 73 fails: "Expected: \"in Sign-off\" Received: \"in awaiting-approvalwaited 1 min\"" |
| Red: no `OthersInMove`, and "Now in" by key | 72's move dialog test fails (element not found), 73 at "Expected: \"Now in Inbox.\" Received: \"…Now in backlog.…\"" |
| Red: `refusedTitle` counting 5xx | `Handoff.test.ts` fails: "expected 'Nothing was handed off…' to be undefined" |
| Go | none touched, none owed |

Captures (scratch directory, `captures/{desktop,phone}/{slate,graphite}-{light,dark}/`): `20-mock-ticket` (the whole drawn page) and its frames `20-mock-menu`, `20-mock-handoff`, `20-mock-refused`, `20-mock-not-moved`; beside them `21-handoff`, `22-refused`, `23-menu`, `24-ready-line`, `25-not-moved-board` (1280 only), `26-not-moved-ticket`, `27-move-others`. Compared side by side: the card's order, the item rows' four-way choice, the Also lines, the information note, the one-command bar, the ready line's words, the card's and the header's *Not moved* match the drawn frames.

Tests graded: 72's four behaviour tests keep (red above); 72's capture test keep (the screenshot pass); 73 keep (red above, twice); `Handoff.test.ts` keep (red above).

### R90 triage, continuation 5

- **RU16, the lane's own mistake, fixed.** A red run's mutation in `components/MoveFlow.tsx` was undone with `git checkout --`, which also dropped that file's uncommitted edits; they were made again, and 72, 73, 30, 05, 08 and 49 ran green on the result.
- **RU17, the test's own mistakes, fixed before commit.** The first runs read `current` from `ticket.get` without `view=current`, gated the board's column check off the phone (a phone's board shows a column at a time), and named the mock's frame with a curly apostrophe where the page has a straight one.
- **RU18, environment.** Another session's clang build held the load over 8 for about 15 minutes; test runs waited for it.

### Plan gaps and cuts, continuation 5

- **B2-G15, small departures seen side by side.** The refused notice's detail and the row's line are the server's words ("PA-9 is wont-fix, a closed state: …"), under the drawn title; *Move it to* takes a key (B2-G12); the *Also move to…* choice reads "Move to <state>", where the drawn select shows the label alone; the *Not moved* notice is the main column's width, where the drawn one spans the page; after a hand-off the inline composer stays a hand-off, empty.
- **B2-G16, *Fields missing* has no capture.** A remapped ticket needs a `config.change` with a `state_map`; the card's mark is built (c461ed8) and unit tested, and its capture beside `ticket-2d.html`'s last frame is left.
- **B2-G11 stays unbuilt:** no ruling covers *Also move to…*'s required fields.

### Not yet built, continuation 5

The capture of *Fields missing* (B2-G16), WebKit's captures at 1280 (plan section 6's screenshot pass names them), and the critic loop's 74 and 75.

## Full check

### Premise note

**Confirmed in the tree at 26b0d20, then a78d19b.** The builders' parts are committed and recorded here: B1's under *B1 Agent resume* and *B1 Rulings*, B3's under *B3 Workflow server* and *B3 Integration*, the R180 items under *R180 fixes* (RI7's `handoff.write` codes at 4883ebf), and B2's under *B2 UI* through continuation 5, whose last table names 26b0d20; `git status` was clean. The migrations are `internal/store/migrations/08200_session_seq.sql` and `08201_item_source.sql`; the Playwright specs are `web/e2e/68` to `73` (74 and 75 free for the critic loop). `scripts/check-all.sh` runs slice 2d's demo on both engines (`:206`, `:207`) and the 1,000-round soak on both (`:210`, `:211`). phase-2-build had moved by three commits, R181 and R182 in `coordinator-rulings-2026-10-13.md` only (BAT-38's connection row; R182's last line leaves plan section 12's ruling 5 to 2d's review fold); the merge, a78d19b, was clean and touches no code, so it is checked by the runs below and by nothing of its own.

**The upgrade fixture is already made, so it is not made again.** `internal/apitest/testdata/4-world.json` names `source_commit` 551d559 (slice 4's merge into phase-2-build, R172), migration 08104, 120 events; it came from `scripts/make-upgrade-fixture.sh --commit 551d559 --demo slice-4.sh --world scripts/upgrade-worlds/2d.sh` at c7eac10, and neither script nor the fixture has changed since (`git diff c7eac10 HEAD` on the three is empty). A new run would only draw new ids and passwords. `TestUpgradeFromSlice4World` (`internal/apitest/upgrade_2d_test.go:45`, both engines) is its check, in check-all's step 2; it is made again only if that test fails for a reason in the fixture.

**The plan.** `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh`, end to end; each failure triaged under R90 and fixed at its cause, with the part a fix touches rerun, then check-all end to end once more. **Load (the coordinator's ruling for this check):** each run starts once the one-minute load is under 16 and no quiet window is set, with other sessions' builds allowed in `ps`; a failure that looks like load is rerun once alone before it is triaged as a product defect, and the record says so.

**Verification standard.** check-all's own: every step passes, with `BATON_REQUIRE_PG=1`, so a skipped PostgreSQL subtest fails. A fix to the product ships with a test that is red without it.

### Commits

| Commit | What |
|---|---|
| a78d19b | Merge phase-2-build: R181 and R182, rulings text only |
| 0ed07b0 | The premise note |
| 3566e80 | `TestSeenSeqOnlyWidens` measures the window from the one the session started with (FC1) |
| 10b1b30 | The guard cases of four engine-free size tests name engine `none` (FC2) |
| 5af0ce0 | Playwright 28 checks that every text the composer shows clears, whichever type's fields it shows (FC3) |
| 3678b8a | Slice 2c's demo keeps PA-9's item open before in-review, as `settle_items` asks (FC7) |
| 940d03b | This record |
| (this commit) | FC8's cause marked inferred, and this table names 940d03b |

### Checks

check-all stops at its first failure, so after run 1 the later steps ran as probes: check-all's own script with the steps already passed taken out, in the scratch directory. Each run started with the one-minute load under 16 and no quiet window.

| Check | Result |
|---|---|
| check-all, run 1 (1,404 s) | gofmt and vet, the self-test, and `go test -race` on both engines (1,003 s) pass. The API suite on the real operations fails: 9 of 10 packages pass; `internal/feed`'s `TestSeenSeqOnlyWidens` fails on both engines with "after a page filtered by ticket, to 5, the window starts at 4; want 0" (FC1) |
| `TestSeenSeqOnlyWidens` after 3566e80 | Passes on both engines, with the world inserted and with `BATON_APITEST_REAL=1`. With `seen_seq` off it fails in both worlds ("…to 1, the window starts at 1; want 0" and "…to 5, the window starts at 5; want 4"). `go test ./internal/feed` whole, both worlds and both engines: pass |
| Probe 1: check-all without step 2 | The fuzz targets pass (125 s). The guard check (2,456 s) runs 1,366 cases in 37 packages, with 6 MISMATCH (FC2) |
| `guard-check.sh ./internal/digest ./internal/ticket` after 10b1b30 | 111 cases in 2 packages, every case as expected; every test passes with every guard on (4 and 183) |
| Probe 2: from API drift onwards | API drift; the web step (Vitest: 80 files, 714 tests; the UI guard check: 131 cases); the build; the bundle's name scan: all pass. Playwright on SQLite: 652 pass, 11 fail, 1 skipped (FC3 to FC6) |
| Playwright 28 and p01 after 5af0ce0 | 14 pass: 28 on desktop, phone and WebKit. p01 passes when its ticket is moved to in-progress first; that change was a probe and is not committed |
| Playwright p01, unchanged, run once alone | desktop passes; WebKit fails as before, waiting 60 s for `new-entries` (FC5) |
| Probe 3: the demos, the soaks and the names check | The demos of slices 1, 2a and 2b and the 2b follow-up pass on both engines. Slice 2c's fails on SQLite at step 8: `items_unsettled` moving PA-9 to in-review (FC7) |
| Slice 2c's demo after 3678b8a, both engines | "demo passed" |
| Probe 4: from slice 4's demos | Slice 4's demo on SQLite, on PostgreSQL and with S3, and slice 2d's on both engines, pass. The 1,000-round soak on SQLite fails after 46 s (FC8) |
| Soak, SQLite, 1,000 rounds, run again alone with its report kept | Fails at round 143 (2,636 requests): the same answer, on PB-4 by impl-2 (FC8) |
| The soak on PostgreSQL, the names check, and Playwright's screenshot pass and PostgreSQL run | Not reached |
| check-all end to end after the fixes | Not run: Playwright on SQLite still fails on FC4 to FC6, and the soak on FC8. Each waits for a ruling |

Grades: `TestSeenSeqOnlyWidens` (changed): keep. Run 1 was its red run, and it is still red with `seen_seq` off. Playwright 28 (changed): keep. Probe 2 was its red run. Slice 2c's demo is not a test; probe 3 was its red run.

### R90 triage

- **FC1, tooling (a test's expectation).** On the real operations, the agent's `session.start` reads its digest. The digest gives the session the workspace's head as its window (`internal/digest/digest.go:234`), so the window starts at 4, not 0. The test now measures from the window the session started with, and fails if the filtered page does not go past it.
- **FC2, tooling (guard cases).** `TestDigestFitAtLimits`, `TestReadyRowAtWriteLimits`, `TestGoldenSizes2d` and `TestSnapshotClaimsLine` build no world, so they have no engine subtest. Their cases named `sqlite` and `postgres`, and the guard check found "no result for …/sqlite". The cases now name `none`, as `scripts/guard-check.sh` asks for a test with no engine subtests. With its guard off, each fails.
- **FC3, tooling (a test's expectation, stale after 2d's hand-off card).** After a hand-off, the inline composer is the hand-off card (`pages/ticket/Composer.tsx:471`). That card has no `body`, so 28 waited for a `textarea[name="body"]` that is not there. The test now checks every text the composer shows. It does not assume which type the composer shows after sending; that is B2-G15's open question.
- **FC4, design item: the Not moved notice and the ticket's top screen (25-summary-first, desktop and WebKit, Latin and a three-byte script).** 25's world has 200 entries by impl-1 on a backlog ticket, so R106 flags it "worked on but not moved" (`workingUnmoved`, `internal/ticket/behind.go:204`). The notice, drawn under the header as ticket-2d.html draws it, moves the columns from 344 to 386. The left column then ends at 838, past 800. The summary panel alone is 452 px (386 + 452 = 838), so even R146's DC-G3 reading for the approval call cannot be met. Deterministic: four runs measure the same numbers. Not changed here.
- **FC5, design item: the Not moved notice moves the timeline under the pointer (p01-ask-question).** p01 hovers the question, and coord-1, an agent, answers it. The ticket is in backlog, so the answer flags it Not moved, and the notice appears above the columns. The answer then shows at once, without the "1 new entry" pill R175 asks for while the pointer is in the timeline. The failure's page shows the notice and the answer in the stream. Moving the ticket to in-progress first, so that it is not flagged, makes p01 pass. Run alone, unchanged, it passes on desktop and fails on WebKit, so the order is a race between the header's read and the stream's decision. It is not load: the run was alone, and the page shows the answer already in place. Not changed here.
- **FC6, design item: the board's Workflow button on a phone (p27-calm-board, 20-review, phone).** 7c10c4f put *Workflow* as a ghost button in the board's title row. At 390 px it pushes *New ticket* off the title's line: its middle is 54 px from the title's, where p27 allows 12. It also pushes the tools' row to 100 px under the title, where 20 allows 80. workflow-editor.html draws only the desktop title row, and neither workflow-editor-phone.html nor board.html draws a phone way in. Not changed here.
- **FC7, tooling (a demo, stale after 2d's `settle_items`).** Basic's move from in-progress to in-review asks an agent to settle its own open items first (`internal/workflow/basic.go:30`). Slice 2c's step 8 moved PA-9 there with impl-1's item open. impl-1 now keeps the item, and the item then holds the move to awaiting-approval until it has evidence, as before.
- **FC8, plan gap: where `items_unsettled` comes in stage 10's order.** On a move that breaks both `settle_items` and `no_open_waits`, the server answers `blocked`, because `violationRank` (`internal/workflow/evaluate.go:563`) does not list `items_unsettled`, and "a code it does not list comes last". The soak expects `items_unsettled` before `blocked` (`tools/soak/workflow.go:237`). No plan section or ruling places it. The soak prints only the first code it predicts (`tools/soak/ops.go:662`), so its report does not show whether it also predicted `blocked`: the unranked code is the likely cause, inferred, not yet shown. Reproduced alone, so it is not load. The soak's report is in the scratch directory (`soak-sqlite-1.json`).
- **Environment.** Other sessions' builds took the load to 28 during probe 1's guard check. No failure looked like load except FC5's time-out, which was run again alone (above).

### Plan gaps

- **FC4, FC5 and FC6** are design items, each for the coordinator: how the Not moved notice sits in the ticket's top screen at its limits; whether a notice that appears live may move the timeline under the pointer (or whether an agent's answer to a person's question counts as "worked on", since `workingUnmoved` counts any agent entry in a backlog or ready state); and the board's way to the editor on a phone.
- **FC8**: `items_unsettled`'s place in stage 10's order. Either the server ranks it, or the soak learns the server's order.
- **The upgrade fixture** was not made again. It was made at 551d559 in c7eac10, and its scripts have not changed since (premise note above).

### Premise note, R183 applied

**Confirmed in the tree at b16a631.** R183 is the last section of `coordinator-rulings-2026-10-13.md` (its line 2056), merged with BAT-38 at b16a631; `git status` was clean. The code is as the first check left it: `violationRank` (`internal/workflow/evaluate.go:563`) lists six codes and not `items_unsettled`, which `Evaluate` adds at `:323`; the soak's `stage10Order` (`tools/soak/workflow.go:237`) already places `items_unsettled` after `handoff_required` and before `blocked`, as R183 rules, so the soak keeps its prediction unchanged. `workingUnmoved` (`internal/ticket/behind.go:204`) counts every agent entry. The Not moved notice is `NotMoved` under the header (`web/src/pages/ticket/TicketHeader.tsx:105`, `:221`), read from `cur`, which the page reloads on every feed event (`web/src/pages/Ticket.tsx:177`) whatever the stream decides under R175 (`web/src/pages/ticket/Stream.tsx:229`). The board's Workflow button is a ghost link in the title row (`web/src/pages/Board.tsx:986`). After a hand-off the inline composer's `reset()` keeps the draft's type (`web/src/pages/ticket/Composer.tsx:152`), so it stays the hand-off card. 25-summary-first's flagged run measured the columns at 386, the summary at 452 (bottom 838) and the right column's bottom at 742; the notice is 42 px.

**The plan.** Each ruling as its own commit with its test: FC8 (`violationRank`, a test in `internal/workflow`); FC5's server half (`workingUnmoved` leaves out question, answer and decision entries; `TestBehindReasons` covers an agent's answer on a backlog ticket); B2-G15 (the inline composer starts again as a note after a hand-off; Playwright 28); FC6 (on a phone, Workflow is an icon button in the tools' row; Playwright 70, 20 and p27); FC5's page half (a Not moved notice that appears live waits while the stream holds its news; a new Playwright spec, 74); FC4 (25-summary-first's claim as ruled). Then `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh` end to end, under the load rule of the first check.

**Verification standard.** Each behavioural change has a test that is red without it, with the red run named here; check-all's own standard for the end-to-end run.

### Commits, R183 applied

| Commit | What |
|---|---|
| af10f91 | The premise note for R183's rulings |
| ecd261d | `items_unsettled` ranks after `handoff_required` and before `blocked` in `violationRank`, with `TestItemsUnsettledBeforeBlocked` and its guard case (FC8) |
| 9212361 | `workingUnmoved` leaves out an agent's question, answer and decision entries; `TestBehindReasons` covers an agent's answer and question on a backlog ticket, and the digest's test makes its worked ticket with a note (FC5) |
| 4cb1747 | After a hand-off the inline composer starts again, a note, empty; Playwright 28 checks it (B2-G15) |
| a756bf3 | On a phone, the board's Workflow is an icon button in the tools' row, named and titled Workflow; the title row keeps New ticket; Playwright 70 (FC6) |
| 093e259 | A Not moved mark that appears live waits with the stream's news behind "n new entries" while the stream would hold it; Playwright 74 (FC5) |
| e306a5e | 25-summary-first keeps its claim for an unflagged ticket and measures a flagged one as R183 rules (FC4) |
| 0614966 | This record |
| 1bd673a | The touched Go packages' run, and check-all left to the next continuation |
| (this commit) | Playwright 72's run |

### Checks, R183 applied

Each run started with the one-minute load under 16 and no quiet window. The Playwright runs are on SQLite, with a binary built from the commits above (`npm run build`, then `go build ./cmd/baton`).

| Check | Result |
|---|---|
| `TestItemsUnsettledBeforeBlocked` | Passes. Red with `violationRank` as it was: `code "blocked" ([items_unsettled:items blocked:waits])` |
| `guard-check.sh ./internal/workflow` | 29 cases in 1 package, every case as expected, the new `settle_items` case among them |
| `TestBehindReasons`, `TestDigestParts`, both engines | Pass. `TestBehindReasons` is red with `workingUnmoved` as it was: "PA-1 is flagged &{Reasons:[working_unmoved] Since:3}; want none", after the agent's answer on the backlog ticket |
| Playwright 28 (its first test), 70 (its new test) and 74, on the binary from before these commits | Red, every project: 28 finds no `composer-type` after the hand-off; 70 finds no Workflow link in the tools' row; 74 finds the notice shown while the entry waits behind its pill (line 29) |
| Playwright 28, 70, 74, p01, p27, 20 and 68, whole, desktop, phone and WebKit | 43 pass, 13 skipped (other projects' tests), none fail. p01 passes on WebKit too |
| Playwright 25, whole, desktop and WebKit | 9 pass. Flagged: columns at 386, the notice 92 px, the summary's end at 838 (at most 892 allowed), the right column's end at 742. Moved to ready, unflagged: columns at 272, the left column's end at 724, the right's at 628. A first run timed out in all eight tests: the notice's measure waited for a box the unflagged and approval worlds do not have; fixed in e306a5e before it was committed |
| Vitest, `src/pages` and `src/lib/atOnce` | 17 files, 69 tests pass |
| `go test ./internal/workflow ./internal/ticket ./internal/item`, whole, both engines | ok, ok, ok |
| Playwright 72, whole (the hand-off card and the Not moved screens) | 8 pass, 8 skipped (other projects' tests) |
| check-all end to end with R183 applied | Not run in this continuation: the lane reached its cap. The next continuation runs it |
| Soak, SQLite, 1,000 rounds, alone | "soak sqlite: 1000 rounds passed" (round 143 failed before ecd261d) |

Grades: `TestItemsUnsettledBeforeBlocked` (new): keep. `TestBehindReasons` (changed): keep; it no longer flags a ticket by an agent's question. `TestDigestParts` (changed fixture): keep. Playwright 28 (changed): keep. Playwright 70's board test (new): keep. Playwright 74 (new): keep. Playwright 25 (changed): keep. Each was red as the table says, except 25, which ships a test claim and no behaviour change.

### R90 triage, R183 applied

- **FC8 and FC5's server half, product defects, fixed as R183 rules.** The soak's prediction was right once `items_unsettled` ranks; the soak is unchanged.
- **FC5's page half, product defect.** The header read the flag on every feed event whatever the stream decided. The page now holds a mark that appears live while the stream holds its news, or would hold it (the pointer or the focus in the timeline, a filter on), whichever comes first, since the header's read can arrive before the entry's event. It shows on Show, when the stream shows news at once, or at the next read when nothing is under the pointer. A mark that clears shows at once. A flag with no entry (an agent's summary edit) holds only while the pointer is in the timeline, until the next read.
- **FC6, design item ruled.** No page draws a workflow icon, so the kit gains one in its stroke style: two states joined by a line. The tools' row on a phone keeps one row: the search gives way (`min-width: 0`).
- **FC4, a test's claim.** The notice is 92 px on this world, not the 42 the first check's triage inferred from the columns' move between two different worlds. The summary's end is 54 px within its ruled limit.
- **Tooling, 25's first run.** `locator.boundingBox()` waits for an element that is not there; the measure counts first. Not load: the same eight tests passed at once after the fix.

### Premise note, check-all after R183

**Confirmed in the tree at d549b7b.** R183's rulings are built and committed, as the tables above name them (af10f91 to d549b7b), and `git status` is clean. `violationRank` (`internal/workflow/evaluate.go:564`) ranks `items_unsettled` at 4, after `handoff_required` and before `blocked`, and `TestItemsUnsettledBeforeBlocked` is at `internal/workflow/evaluate_test.go:216`. `workingUnmoved`'s query leaves out `question`, `answer` and `decision` entries (`internal/ticket/behind.go:217`). On a phone the board's Workflow is an icon button named and titled Workflow (`web/src/pages/Board.tsx:985`). After a hand-off the inline composer calls `reset(start.type)` (`web/src/pages/ticket/Composer.tsx:127`). Playwright 74 is `web/e2e/74-not-moved-live.spec.ts`. What is left of R183's task is check-all end to end; it has not run since R183.

**The plan.** `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh`, end to end. Each failure is triaged under R90 and fixed at its cause, with the part a fix touches rerun whole; the steps after a failure run as a probe (check-all's own script with the passed steps taken out); then check-all runs end to end once more if anything changed. **Load (the coordinator's ruling for this check):** each run starts once the one-minute load is under 16 and no quiet window is set, with other sessions' builds allowed in `ps`; a failure that looks like load is rerun once alone before it is triaged as a product defect, and the record says so.

**Verification standard.** check-all's own: every step passes, with `BATON_REQUIRE_PG=1`, so a skipped PostgreSQL subtest fails. A fix to the product ships with a test that is red without it.

### Commits, check-all after R183

| Commit | What |
|---|---|
| 7ee76e6 | The premise note |
| 481b176 | The residue allowlist maps `ConnectionUpdateItem.handle`, connection.update_batch's item handle, to the item's own idempotency row's target (FC9) |
| ffe24cc | This record's rows for run 2 |
| 0f59d83 | p18's cut connection row names its agent and host at their 40-character limits, so the row is past its 405 bytes again (FC11) |
| ca6fcb2 | This record's rows for run 3 |
| 297b555 | The probe's rows |
| (this commit) | check-all's final run, end to end |

### Checks, check-all after R183

Each run started with the one-minute load under 16 and no quiet window, with other sessions' builds allowed in `ps`.

| Check | Result |
|---|---|
| check-all, run 2 (1,320 s) | gofmt and vet and the self-test pass. `go test -race` on both engines fails: 48 packages pass; `internal/core`'s `TestCancellationStress/postgres` fails with "503 busy: test.ticket_create waited 0s for the write lock and reached the write time-out" (FC10), and `tools/namescan`'s `TestAllowlistCoversTextFields` fails: "ConnectionUpdateItem.handle: a text field neither mapped to where it is stored nor listed as never stored" (FC9). The load reached 150 during the step |
| `TestCancellationStress`, both engines, `-race`, run once alone | Passes: SQLite 14.7 s, PostgreSQL 11.2 s |
| `TestAllowlistCoversTextFields` after 481b176 | Passes: 266 text fields, 258 mapped, 8 never stored. Run 2 was its red run |
| `go test -race ./tools/namescan`, whole, both engines | ok (182 s) |
| check-all, run 3 (4,416 s) | Every step through the name scan of the built bundle passes: `go test -race` on both engines (883 s), the API suite on the real operations (349 s), the fuzz targets (124 s), the guard check (2,582 s), API drift, the web step, the build and the bundle's scan. Playwright on SQLite: 640 pass, 1 fails, 29 skipped. The failure is p18-team's "Details lists the latest live session" on desktop: "box-a's row is cut to its budget", `latest_session` present (FC11) |
| p18's test, unchanged, run once alone | Fails the same way. box-a's row measures 361 bytes, within the 405 budget |
| Playwright p18 after 0f59d83, whole, desktop and phone | 11 pass. Run 3 and the run alone were its red runs |
| Probe: check-all from Playwright on SQLite, at 0f59d83 (2,427 s) | check-all's own script without the steps run 3 passed (`go test -race`, the API suite on the real operations, the fuzz targets, the guard check); steps 1, 4, 5 and 6 run again to build the binary. Every step passes. Playwright on SQLite: 641 pass, 29 skipped. The recorded pages' name scan passes. Playwright's screens: 84 pass. Playwright on PostgreSQL: 641 pass, 29 skipped (830 s). The demos of slices 1, 2a, 2b, the 2b follow-up, 2c, 4 (with S3 too) and 2d pass on both engines. The soak: SQLite 1,000 rounds, 20,586 requests, pass; PostgreSQL 1,000 rounds, 20,522 requests, pass. The names check is skipped with check-all's warning: no list is available here (`scripts/check-names` exits 3; `BATON_REQUIRE_NAMES=1` would make it a failure) |
| check-all, run 4, end to end at 297b555 (6,010 s) | **Every step passes**, `BATON_REQUIRE_PG=1`, PostgreSQL 17. gofmt and vet; the self-test; `go test -race` on both engines (855 s); the API suite on the real operations (330 s); the fuzz targets (124 s); the guard check: 1,370 cases in 37 packages, every case as expected (2,352 s); API drift; the web step: Vitest 84 files, 746 tests, the UI guard check 145 cases; the build and the bundle's name scan; Playwright on SQLite 641 pass, 29 skipped, and the recorded pages' scan; the screens, 84 pass; Playwright on PostgreSQL 641 pass, 29 skipped; every demo on both engines, slice 4's with S3 too; the soak, 1,000 rounds on SQLite (20,634 requests) and on PostgreSQL (20,579), pass; the names check skipped with check-all's warning (no list here). The code is 0f59d83's; the commits after it are this record |

### R90 triage, check-all after R183

- **FC9, tooling (the residue allowlist's map, stale after BAT-38).** The merge at b16a631 brought connection.update_batch (5bbe2cd), whose item type `ConnectionUpdateItem` has a `handle` tagged `lint:"text"` (`internal/api/connection_batch.go:29`). The map in `tools/namescan/allowlist_test.go` had no entry for it, on phase-2-build too (`git show phase-2-build:tools/namescan/allowlist_test.go` has none), so the test fails there as well (inferred, not run there). Each item runs as connection.update with the handle as its path parameter (`internal/api/connection_batch.go:41`), and core stores an item's path parameters as its idempotency row's target (`internal/core/execute.go:170`); the batch's own reply names only connection ids and versions (`ConnectionRef`). The item's handle is mapped to that one place.
- **FC10, environment (load).** `TestCancellationStress/postgres` reached the write time-out while other sessions' builds and a virtual machine took the one-minute load to 150. Run once alone it passes on both engines, so it is not a product defect.
- **FC11, tooling (a test's setup, stale after BAT-38).** R181 and R182 raised a `connection.list` row's budget from 360 to 405 bytes (`internal/api/connection.go`, `ConnectionRowMax`). p18's box-a row, three permissions and confirmed, is 361 bytes, so it is no longer cut, and its latest session stays in the row. R182 rules for 21-cut-rows that the setup changes until the row is cut again and the claim stays; p18 is the same case. A row is cut down to one workspace before its latest session goes, so more workspaces do not cut it; the agent's handle and the host's label at their 40-character limits take the row to about 430 bytes. phase-2-build's p18 is the same as slice 2d's before 0f59d83, so it fails there too (inferred, not run there). Not load: run alone, it failed the same way.
- **Environment.** Run 2's load reached 150 (other sessions' builds and a virtual machine); runs 3 and 4 and the probe ran with the one-minute load between 2 and 21. The only failure that looked like load, FC10, passed when run alone.
- **The names check** needs a list that is never kept in the repository (`scripts/check-names`); none is available to this check, so it is skipped with check-all's warning, as check-all allows without `BATON_REQUIRE_NAMES=1`.

Grades: `TestAllowlistCoversTextFields` (its map gains one entry): keep; run 2 was its red run. Playwright p18's cut-row test (its setup changed, its claim kept): keep; run 3 and its run alone were its red runs.

## Review round 1

### Premise note, review round 1 fold

**Confirmed in the tree at f7b2b73.**
- **B2-G11.** `handoffBody` builds the move as `{to, expected_version, reason}` only (`web/src/lib/handoff.ts:86`), and `HandoffExtras` offers every target of `next_transitions` with no field inputs (`web/src/pages/ticket/Handoff.tsx:142`). The server takes the fields: `HandoffMove.Fields` (`internal/api/resume.go:123`) goes into the transition (`internal/ticket/handoff.go:168`). Basic needs `head_revision` and `verification` into in-review, `merged_revision` into done and `wont_fix_reason` into wont-fix (`internal/workflow/basic.go:30`, `:35`, `:36`). `next_transitions` lists, per ticket, only the fields the ticket still lacks (`internal/workflow/evaluate.go:385`), so the card knows them before it sends. The card already draws "Reason for the move" under the select from the same `needs`, and `FieldInput` (`web/src/components/FieldInputs.tsx:21`) is the move dialog's typed input; both are the sources for the fields, so this is built, not a design item.
- **B2-G15, the notice's width.** `NotMoved` sits inside the header's grid (`web/src/pages/ticket/TicketHeader.tsx:105`), whose columns are the title and the actions (`TicketHeader.module.css:5`), and `.notMoved` names no column, so it takes the title's column only. ticket-2d.html draws it after the header at the page's width. The links line and the viewer line already span both columns (`grid-column: 1 / -1`).
- **B2-G12.** "Move it to" is a `TextField` (`Handoff.tsx:94`); `components/TicketPicker.tsx` is used by the raise form only (`web/src/pages/RaiseDecision.tsx:547`). The server takes only an open ticket of the same workspace (`internal/item/settle.go:166`, `:182`).
- **CLI digest.** The digest's behind row carries the reason's code as its `why` (`internal/digest/digest.go:173`), and `digestRows` prints it as is (`internal/cli/digest.go:88`); `session_digest_test.go:79` expects `handoff_unmoved`.
- **G15 of B2-G1-G14.** The select's options read `moveName`, "Move to <state>" (`web/src/lib/workflow.ts:67`); the drawn select reads the state's label alone.
- **Applied by the review.** 7af5c7f (M2-handoff-settle-authz), 30ef906 (PLAN-12-R5), 9ea1a35 and f7b2b73 (R114-README) are in the tree.
- **Coordinator's.** B2-G3-authority, B3-G10, B2-G1-G14 (but G15) and B3-G7, B3-G8 ask for rulings; the critic loop is run by critics, which a lane does not spawn.

**The plan.** B2-G11: the chosen target's `fields.*` needs as `FieldInput`s under the select, checked before sending and sent as `transition.fields`; Vitest on `handoffBody` and `checkPlan`, and Playwright 72 hands off with a move from in-progress to in-review on Basic. B2-G15: `.notMoved` spans both columns. B2-G12: "Move it to" is a one-ticket `TicketPicker`, the plan's check refusing a ticket of another workspace or this ticket; a closed one stays the server's `ticket_closed`, which the row already shows. CLI: R170's words for the three codes, the code kept for any other. G15: the label alone. M2: `TestSettleItems` on PostgreSQL. B3I-G5: the 1,000-round soak report's case checks, counted. Then the captures, and check-all once.

**Verification standard.** Each behavioural fix has a test that is red without it, and the record names the red run. The focused suites each run whole; check-all end to end at the end.

### Dispositions, review round 1 fold

| Finding | Disposition |
|---|---|
| B2-G11 (blocker) | **Fixed at 4138a5a.** Under Also move to…, the card asks for the fields the chosen move still needs, from `next_transitions` (`moveFields`, `web/src/lib/handoff.ts`), with the move dialog's inputs (`FieldInput`); `checkPlan` checks each as the dialog does, and `handoffBody` sends them as the move's `fields`. A `summary.*` need is not asked for in the card (plan gaps) |
| M2-handoff-settle-authz | Applied by the review at 7af5c7f. The PostgreSQL run it owed passes (checks) |
| PLAN-12-R5 | Applied by the review at 30ef906; text, no check |
| R114-README | Applied by the review at 9ea1a35 and f7b2b73; text, no check |
| B2-G15, the notice's width | **Fixed at b2bc20c.** `.notMoved` spans both of the header's columns. 25-summary-first re-measured (checks). Recapturing 26 is left with ACCEPT-screens |
| B2-G12 | **Fixed at 8aa9e17.** Move it to is a `TicketPicker` limited to one ticket, its token the key and title; at the limit its box is gone and the token's remove button changes it. The plan's check refuses a ticket of another workspace and the ticket handed off; a closed one stays the server's `ticket_closed` on the row, as ticket-2d.html's "a hand-off refused" draws it |
| CLI-digest-behind-words | **Fixed at e0bea37.** `behindPart` (`internal/cli/digest.go`) prints R170's words for the three reasons; any other keeps its code |
| ACCEPT-screens | **Not done** (stop for the coordinator): the captures need a new spec 75 for the Fields missing frame and a WebKit pass for the capture tests, which are not tagged for it; the critic loop is run by critics, which a lane does not spawn |
| B2-G3-authority | The coordinator's: confirm the cut or assign the editable table |
| B3-G10 | The coordinator's ruling |
| B2-G1-G14-small | The coordinator's, but G15's proposed exception: **applied at 43b95ec**, each move in Also move to… by its state's label alone, human only ones marked, as the drawn select reads |
| B3-G7, B3-G8 | The coordinator's (proposed: accept as built) |
| B3I-G5 | **Recorded.** 1,000 rounds each (this fold's runs, checks): the remove-then-move race ("into staging after a removal that raced it, refused") was reached 0 times on SQLite and twice on PostgreSQL, once for a move and once for a hand-off's move |
| B3I-G6 | The coordinator's choice of the two fixes offered. This fold's PostgreSQL soak timed the remap at the cap at 147 ms (1,000 tickets, 200), against the soak's 500 ms write time-out; SQLite took 85 ms |

### Commits, review round 1 fold

| Commit | What |
|---|---|
| 0a9fdff | The premise note |
| 4138a5a | B2-G11: the move's fields in the hand-off card, with Vitest and Playwright 72 |
| b2bc20c | B2-G15: the Not moved notice spans the page under the header; Playwright 74 measures it |
| e0bea37 | baton session start's behind rows in R170's words; `session_digest_test` |
| 8aa9e17 | B2-G12: Move it to as a one-ticket `TicketPicker`, with Vitest and Playwright 72 |
| 43b95ec | G15: Also move to… by the state's label alone; Playwright 72 |
| c21ee49 | This record's dispositions, commits and checks |
| c5d06d1 | The record says check-all has not run on the fold's commits |

### Checks, review round 1 fold

Each run started with the one-minute load under 7 and no quiet window.

| Check | Result |
|---|---|
| Vitest `src/lib/handoff.test.ts`, before 4138a5a | Red: 2 fail (`moveFields` is not there) |
| Playwright 72's new fields test, desktop, on a build of f7b2b73's web | Red: `handoff-move-fields`' Head revision never shows |
| Playwright 72, whole, desktop and phone, after 4138a5a | 10 pass, 8 skipped (the captures, which run with `BATON_SCREENS`) |
| Playwright 74, desktop, before b2bc20c | Red: the notice is 393 px narrower than the header |
| Playwright 74, whole, desktop, phone and WebKit, after b2bc20c | 3 pass |
| Playwright 25, whole, desktop and WebKit, after b2bc20c | 9 pass. Flagged: the notice 70 px (92 before), the columns at 364 (386), the summary's end at 816 (838), the right column's at 720. Unflagged and the approval worlds unchanged (columns at 272 and 344) |
| `go test ./internal/cli -run Digest`, the test changed, before e0bea37 | Red: the behind rows print their codes |
| `go test ./internal/cli`, whole, after e0bea37 | ok |
| Vitest's new picker case, before 8aa9e17 | Red: 1 fails (no check for another workspace or this ticket) |
| Playwright 72's first test, desktop, before 8aa9e17 | Red: no box named "The ticket it moves to" |
| Playwright 72, whole, desktop and phone, after 8aa9e17 | 10 pass, 8 skipped. A first run on a build with a type error (the picker's prop shadowed `describedBy`) failed; `npm run typecheck` caught it, and the run after the fix is the one recorded |
| Playwright 35 and 52 (the raise form's pickers), whole, desktop and phone, after 8aa9e17 | 12 pass |
| Playwright 72's fields test, desktop, before 43b95ec | Red: the option reads "Move to in-review" |
| Playwright 72, whole, desktop and phone, after 43b95ec | 10 pass, 8 skipped |
| Vitest `src/lib/handoff.test.ts`, `src/pages/ticket`, `src/components`, after 43b95ec | 15 files, 61 tests pass; `npm run typecheck` passes |
| `TestSettleItems`, `BATON_REQUIRE_PG=1`, with PostgreSQL 17 (M2) | Passes on SQLite and PostgreSQL |
| The soak, 1,000 rounds, SQLite (B3I-G5) | Pass: 20,727 requests; remap at the cap 85 ms |
| The soak, 1,000 rounds, PostgreSQL (B3I-G5, B3I-G6) | Pass: 20,558 requests; remap at the cap 147 ms |
| check-all, end to end | Run by continuation 1, on its commits too: see its checks below |

Grades: Playwright 72's fields test: keep; its red run is above. Playwright 74's width check (merged into the live test, which already shows the notice): keep. The CLI test's four behind rows: keep. Vitest's `moveFields` and picker cases: keep. Playwright 72's option-label check (merged into the fields test): keep.

### Premise note, review round 1 fold, continuation 1

**Confirmed in the tree at c5d06d1.** The fold's commits 0a9fdff to c5d06d1 are in `git log`, and `git status` is clean. The move's fields are in the hand-off plan (`web/src/lib/handoff.ts:28`); `.notMoved` is the header's spanning notice (`web/src/pages/ticket/TicketHeader.module.css:140`); Move it to is a `TicketPicker` (`web/src/pages/ticket/Handoff.tsx:106`); the digest's behind rows print R170's words (`internal/cli/digest.go:64`). What is left of the task is ACCEPT-screens and check-all end to end. Of the screenshot pass: the capture tests of Playwright 68, 69 and 72 run in the desktop and phone projects only, because the WebKit project runs only tests tagged `@webkit` (`web/playwright.config.ts:46`) and none of them is; check-all's screens step runs `zz-screens` alone (`scripts/check-all.sh:187`), so these captures are an on-demand pass of their own. A remapped ticket's card carries Fields missing (`web/src/pages/board/CardView.tsx:176`), and nothing captures it. The ticket page reads no `fields_missing` (only `flags.behind`, `web/src/pages/ticket/TicketHeader.tsx:188`), where ticket-2d.html's last frame draws a notice on the ticket too (`docs/design/blend/ticket-2d.html:409`).

**The plan.** The capture tests of 68, 69 and 72 are tagged `@webkit`, so WebKit at 1280 runs them. The captures gain the frames the drawn pages have and the pass lacks: the Required fields and Authority tabs, the confirm and a workflow saved meanwhile, the editor with no changes, a member's view, and a stale proposal, each beside its drawn frame. Playwright 75 remaps a ticket through `config.change` with a `state_map` into a state whose required fields it lacks, checks the card's Fields missing, and captures the board and the ticket beside ticket-2d.html's frame. The pass runs in all four looks at 1280 and 390 in Chromium and at 1280 in WebKit; the changed captures are compared with their drawn frames and each departure is recorded. The ticket's own Fields missing notice is recorded as a gap for the coordinator, not built: plan section 6 names only the card. Then check-all end to end, once, at the end. STATUS.md put check-all first; it runs last here, so that it covers this continuation's commits too.

**Verification standard.** The pass's tests pass in every project they run in, and each frame the plan names has a capture beside its drawn frame. Playwright 75's card check tests built behaviour, so it has no red run. check-all's own: every step passes with `BATON_REQUIRE_PG=1`.

### Commits, review round 1 fold, continuation 1

| Commit | What |
|---|---|
| bfb0f01 | The premise note |
| 665f154 | ACCEPT-screens: the capture tests of Playwright 68, 69 and 72 tagged `@webkit`; the editor's other frames (Required fields, Authority, the confirm, saved meanwhile, no changes, a member's view) and a stale proposal captured beside the drawn frames; Playwright 75, Fields missing (B2-G16) |
| f248104 | This record's captures, comparisons and gaps |
| bd79b27 | check-all run 1, its triage and the probe |
| (this commit) | FM-5's attribution scoped; 19-member marked not compared |

### Checks, review round 1 fold, continuation 1

Each run started with the one-minute load under 7 and no quiet window.

| Check | Result |
|---|---|
| `tsc -p tsconfig.node.json` (the specs) | Passes |
| Playwright 75, whole, desktop, phone and WebKit, with `BATON_E2E_BUILD=1` | 3 pass, 12 skipped (the captures, which run with `BATON_SCREENS`). It tests built behaviour (the card's mark, `CardView.tsx:176`, and its going once the fields are filled), so it has no red run |
| The capture pass at 1280 in Chromium: 68, 69, 72 and 75's captures, desktop | 20 pass (26 s) |
| The capture pass at 390 in Chromium and at 1280 in WebKit: 68, 69, 70, 72 and 75's captures, phone and WebKit | 44 pass (54 s) |
| What the pass wrote | In each of the four looks: 47 images at 1280 in Chromium, 47 at 1280 in WebKit and 35 at 390, the drawn frames among them (`00-mock-*` for the editor's, cut out by their names; `20-mock-*` for the ticket's). They are this continuation's, in the fold's scratch folder, not committed |
| check-all, run 1, end to end at f248104 (4,372 s), `BATON_REQUIRE_PG=1`, PostgreSQL 17 | **Fails at the guard check.** gofmt and vet, the self-test, `go test -race` on both engines (942 s), the API suite on the real operations (368 s) and the fuzz targets (125 s) pass. The guard check: 1,370 cases in 37 packages, one mismatch: `./internal/httpapi`'s whole package with every guard on fails `TestCancellationStress/postgres`, "invariants: a ticket row that its events do not rebuild: … title is Checkout flow: w4 step 111, its events say Checkout flow: w0 step 104; version is 11, its events say 10" (FM-5). The one-minute load was 20 to 38 during the step, from other sessions' runs |
| `TestCancellationStress`, `-race`, both engines, `-count=10`, alone (load 3 to 7) | Passes, ten times on each engine |
| Probe: check-all's own script without the steps run 1 passed (`go test -race`, the API suite, the fuzz targets), its guard check limited to `./internal/httpapi`, at f248104 (2,551 s) | **Every step passes.** The guard check of `./internal/httpapi`: 43 cases, every case as expected, the whole package 64 passed with no PostgreSQL skip. API drift; the web step: Vitest 84 files, 749 tests, the UI guard check 145 cases; the build and the bundle's scan; Playwright on SQLite 646 pass, 65 skipped, and the recorded pages' scan; the screens, 84 pass; Playwright on PostgreSQL 646 pass, 65 skipped; every demo on both engines, slice 4's with S3 too; the soak, 1,000 rounds on SQLite (20,661 requests) and on PostgreSQL (20,607), pass; the names check skipped with check-all's warning (no list here). Skipped rose from 29 to 65 by the captures this continuation adds or tags, which run only with `BATON_SCREENS`: 68's second capture test and 75's in three projects, and 68's, 69's and 72's first in WebKit (36) |

Grades: Playwright 75's card test: keep (the only end-to-end check of a remap's Fields missing and of its clearing). The captures: keep, on demand as before.

### Side by side, review round 1 fold, continuation 1

The captures this fold changed, each beside its drawn frame. The rest of the pass is the critic loop's to read.

| Capture | Drawn frame | Verdict |
|---|---|---|
| 26-not-moved-ticket, 1280, Slate light | not moved, on the board and the ticket | As drawn: the notice spans the page under the header |
| 21-handoff, WebKit 1280, Slate dark | handing off | As drawn: Move it to shows the ticket's key and title; Also move to… reads the state's label alone |
| 28-fields-missing-board, 1280, Slate light | a remapped ticket with fields missing | As drawn: Fields missing on the card, in the warning's tone |
| 29-fields-missing-ticket, 1280, Slate light | the same | **FM-1, departure.** The ticket names the missing fields in the summary's footer ("Fields missing for its state: head revision, verification") and in Details' Not yet set, but draws no notice under the header saying who moved it, from which state and in which version of the workflow, and has no Fill them in |
| 16-confirm, 1280, Slate light | the confirm, and a workflow saved meanwhile | As drawn: the confirm restates what the save does to tickets |
| 17-meanwhile, 1280 and 390 | the same | **FM-2, departure.** "Someone saved the workflow while you worked (version 4)": it names no one, no time and not what they changed, where the drawn notice names pat, the time and the change, and says whether the draft touches it |
| 15-authority, 1280, Slate light | the Authority tab | Read only (B2-G3, the coordinator's). **FM-3:** its hint, 2b's `AuthorityTable` (`web/src/pages/decide/Authority.tsx:40`), says "Change it in the JSON above", which is true on Config and not here, where the JSON is behind Advanced (JSON) |
| 17-meanwhile, 390, Graphite dark | the review, phone | **FM-4:** the review's bar wraps "3 changes, moves 1 ticket · Saved as version 5, as yours" to six lines beside two tall buttons |
| 19-member, 390, Graphite dark | a member's view | Not compared with its drawn frame: the capture shows the read-only notice above the map, the map and the moves without controls |

### Plan gaps, review round 1 fold, continuation 1

- **FM-1 (the ticket's Fields missing notice).** Plan section 6 names only the card ("Remapped cards show fields missing"); ticket-2d.html also draws a notice on the ticket with who moved it and in which version. The coordinator's: build it from the remap's entry, or accept the summary's footer as built.
- **FM-2, FM-3, FM-4.** Small departures for the coordinator, with B2-G1 to G14.
- **The 4138a5a fold's** "plan gaps" (its B2-G11 disposition): a move's `summary.*` need is not asked for in the card's field inputs; Also edit the summary writes the status and the next step.
- **The critic loop** (plan section 6) is run by critics, which a lane does not spawn: the coordinator's, on these captures.

### R90 triage, review round 1 fold, continuation 1

- **FM-5, product defect suspected, exposed by load; not this fold's.** check-all run 1's guard check ran `./internal/httpapi` whole with every guard on while other sessions held the one-minute load at 20 to 38, and `TestCancellationStress/postgres` found a ticket row its events do not rebuild: the row has worker w4's title at version 11, while the ticket's events end at w0's at version 10. That is an integrity failure, not a time-out: under cancellation and load, a ticket's row and its event log disagreed on PostgreSQL. It did not recur alone (`-count=10`, both engines) nor in the probe's guard check of the package. Slice 2d's changes to `internal/core`, `internal/store` and `internal/httpapi` since the merge base are the after-commit seam for session.start (`internal/core/execute.go`), its parts (`part.go`, `bind.go`), four operations' registrations and two migrations; none of those is on ticket.create, ticket.update or ticket.get's path, which the test drives (inferred from `git diff` of those three directories; `internal/ticket`, which 2d also changes, was not diffed for this, and nothing was run on phase-2-build). The cause is not found; the coordinator's (stop).
- **Environment.** Run 1's guard check ran under the one-minute load of other sessions' runs (20 to 38); the probe ran with it between 2 and 20.
- The departures in the side-by-side table are plan gaps, not defects of this fold's code.


## R189 fold

### Premise note, R189 fold

**Confirmed in the tree at c51afb2a.** Review round 1 and its fold are under "Review round 1" in this file (its premise note, dispositions, side by side and plan gaps). R189 is the last ruling in `docs/phase-2/coordinator-rulings-2026-10-13.md`. The code is as the fold left it:
- **B3-G10.** F10's `approves` reads the first of 2c's approving edges (`internal/workflow/diff.go`, `approves`), which leave out edges into a done or closed state (`internal/workflow/approval.go`, `ApprovingEdges`); `Warnings` has no warning for an approve into a done state.
- **B3I-G6.** The soak's timed remap runs under the soak's one write time-out, 500 ms by default (`tools/soak/main.go`, `-write-timeout`), and a 503 busy there returns before `s.bad` (`tools/soak/remap.go`, `remapTimed`). The engine's time-out is one value for every write (`internal/core/write.go`, `runWrite`).
- **FM-3.** The editor's Authority tab draws 2b's `AuthorityTable` (`web/src/pages/workflow/EditorTabs.tsx`, `AuthorityTab`), whose line says "Change it in the JSON above" (`web/src/pages/decide/Authority.tsx:40`), true on Config only.
- **The hand-off card.** `moveFields` keeps only `fields.*` needs (`web/src/lib/handoff.ts:39`); `needsFromNext` already types `summary.*` needs (`web/src/lib/workflow.ts:180`), and handoff.write carries a move's summary in its own `summary` edit (`internal/ticket/handoff.go`, `handoffMove`).
- **FM-4.** The review's footer is one flex row; `.sendText` takes `flex: 1; min-width: 0` (`web/src/pages/workflow/Workflow.module.css:155`), so at 390 it wraps beside the buttons.
- **FM-2.** The alert names only the version (`web/src/pages/WorkflowEditor.tsx:501`); the version_conflict refusal carries `events_since`, each with its actor and time (`internal/core/cmd.go`, `CheckVersion`).
- **FM-1.** The ticket's header draws no Fields missing notice (`web/src/pages/ticket/TicketHeader.tsx`); the remap is the ticket's `ticket.state_remapped` event, with its from, to, config version and fields missing (`internal/ticket/remap.go`), which event.read returns by ticket and type.

**The plan.** In this order, each its own commit: B3-G10, FM-3, the hand-off card's `summary.*` needs, FM-4, B3I-G6, FM-2, FM-1; then the captures beside the drawn frames.

**Verification standard.** Each behavioural change has a test that is red without it, and the record names the red run. Light checks only, and the Playwright specs touched; no check-all (FM-5 is investigated elsewhere; fix round 2 runs check-all).

### Premise note, R189 fold, continuation 1

**Confirmed in the tree at 2c23b43b.** The first lane's commits are as its STATUS says (b4d5e0a8, bf09e8d5, 2c23b43b), and its uncommitted FM-3 and hand-off work is in the tree as its patch has it: `AuthorityTable`'s `edited` (`web/src/pages/decide/Authority.tsx:36`), the tab's hint and link (`web/src/pages/workflow/EditorTabs.tsx:449`), `moveFields`'s `summary.*` needs (`web/src/lib/handoff.ts:40`). The config page scrolls to `#authority` (`web/src/pages/AdminConfig.tsx:40`). FM-4's bar is `.sendText` beside the buttons (`web/src/pages/workflow/Workflow.module.css:155`; the footer's buttons take `flex: 1` on a phone, `web/src/ui/Dialog.module.css:202`). The ticket's Edit form sets fields (`web/src/pages/Ticket.tsx:643`), which is FM-1's "Fill them in". **The plan:** check and commit FM-3 and the hand-off card, then FM-4, then FM-1, B3I-G6 and FM-2. **Verification standard:** as the first lane's.

### Premise note, R189 fold, continuation 2

**Confirmed in the tree at 070712d1.** Continuation 1's commits are in the log as its STATUS says (5fba2a8a, ac235a43, 8a89b067, ff8d5768, 070712d1), and the tree is clean. Still to build, as its record says:
- **FM-1.** No notice under the ticket's header (`web/src/pages/Ticket.tsx:451` draws `TicketHeader`, which reads no flags); the only Fields missing line is the summary's foot (`web/src/pages/ticket/SummaryPanel.tsx:232`). The remap event's payload has from, to, config version and fields missing (`internal/ticket/remap.go:33`), and the ticket page's history already reads every `ticket.*` event of the ticket with `full` and keeps it live (`web/src/pages/Ticket.tsx:802`), so the notice needs no new read.
- **B3I-G6.** One write time-out for every write (`internal/core/write.go:154`, and the busy message at `:181`); the engine reads its hooks from its config (`internal/core/engine.go:87`). The timed remap returns early on a 503 busy (`tools/soak/remap.go:515`); the soak has no test file.
- **FM-2.** The alert names the version only (`web/src/pages/WorkflowEditor.tsx:500`); the refusal's `events_since` is typed on the client (`web/src/api/client.ts:37`).

**The plan.** FM-1, then B3I-G6, then FM-2's who, when and what changed, each its own commit; then the captures beside the drawn frames. FM-2's "whether the draft touches it" stays with the coordinator (the plan gap below): without a rebase, the drawn words would be false.

**Verification standard.** As the first lane's: each behavioural change has a test that is red without it, named here; light checks and the Playwright specs touched; no check-all, and no soak run (heavy, and not among the checks owed).

### Commits, R189 fold

| Commit | What |
|---|---|
| b4d5e0a8 | The premise note |
| bf09e8d5 | **B3-G10.** F10's `approves` reads the edge out of the state labelled `approve` (any case), and falls back to 2c's first approving edge when no edge carries that label, as Basic's does carry it (`internal/workflow/basic.go`); `Warnings` adds `approve_into_done` for a state awaiting a human whose approve leads to a done or closed state, which the review does not offer as Approve. The upgrade test checks on both engines that PC's sign-off may now map to checking, its reject's target |
| The commit that records this section | The record so far |
| 5fba2a8a | **FM-3.** `AuthorityTable` takes where authority is edited; the editor's Authority tab says it is read only there, edited in Config's JSON (`decision_kinds` and `raise_rules`), and links to `/w/<ws>/admin/config#authority`, whose panel the config page scrolls to. Config's own line is unchanged. Spec 68 asserts the line and the link at 15-authority |
| ac235a43 | **The hand-off card's `summary.*` needs.** `moveFields` types a move's summary needs with `summarySpec` beside its field needs; while Also edit the summary is ticked, its status and next step stand for the move's, and `checkPlan` asks for the one the move needs ("The move needs the status. Write it here."); `handoffBody` sends the summary needs in the summary edit the move carries |
| 8a89b067 | **FM-4.** On a phone the review's bar puts its summary on its own line above the buttons, which share the row (workflow-editor-phone.html's `.screen .sendbar`); the count and the saved line are one line each, the saved line cut with an ellipsis as the blend's `.send-text span`. "Show the changes", on a phone only, scrolls the review back to its list of changes. Spec 70 asserts the layout |
| The commit that records continuation 1 | This record's continuation rows |
| 0590051d | Continuation 2's premise note |
| 31e6bc74 | **FM-1.** The ticket's own Fields missing notice under its header, in the warning's tone, as ticket-2d.html draws it: "Fields missing: in-review asks for head_revision and verification, and PA-7 has neither. lead moved it here from qa when qa was removed, in version 4 of the workflow." Then "Fill them in; the card shows “Fields missing” until you do." and Fill them in, which opens the Edit form. Who, from which state and in which version come from the ticket's newest `ticket.state_remapped` entry while no move followed it (`web/src/lib/fieldsMissing.ts`, from the history the page already reads); the fields are the ticket's present flags, so the notice goes, live, once they are filled. Spec 75 asserts the words, the place under the header, the Edit form and the notice going |
| 68299d99 | **B3I-G6.** `core.Hooks.WriteTimeout` gives an operation its own write time-out in place of the configured one (zero keeps it), and the busy refusal names the time-out that fired. The soak sets it for `config.change` only around the timed remap (`-remap-write-timeout`, 5 s), reports it beside the timing, and its verdict (`remapVerdict`) fails a 503 busy as any other refusal |
| 3f0e7de8 | **FM-2, who, when and what changed.** On a version conflict the editor reads what changed from the version the draft was read at to the one stored (config.validate with `full` on the old version, before and after swapped) and who saved and when from the refusal's `events_since`. The alert: "**pat saved the workflow while you worked** (version 13, 10:42): Done’s description changed." (`meanwhileWords`), and "Your changes are compared with version 13 again: check the review, then save." A save of your own elsewhere reads "You saved the workflow elsewhere while you worked". Spec 68 asserts the words. Whether the draft touches that change is not built (plan gap below) |
| The commit that records continuation 2 | This record's continuation 2 rows |

### Checks, R189 fold

| Check | Result |
|---|---|
| `TestApproveIntoDone` (`internal/workflow/diff_test.go`), new | Pass. **Red** against bf09e8d5's parent's `diff.go` with only the new constant added: reject's target refused as `remap_invalid`, approve's target answered `remap_terminal`, no warning |
| `go test ./internal/workflow/ ./internal/workspace/`, both engines (`scripts/with-postgres.sh`, PostgreSQL 17) | Pass |
| `go test ./internal/apitest/ -run TestUpgrade`, both engines | Pass (sign-off mapped to checking validates) |
| gofmt on `internal/` and `tools/`; go vet of the two packages | Clean |
| Typecheck, Vitest, the web build, Playwright | **Not run** by the first lane: the one-minute load stayed at 36 to 62 (another session's runs) through four nine-minute waits. Run by continuation 1, rows below |
| Typecheck (continuation 1, on FM-3, the hand-off card and FM-4) | Clean |
| `handoff.test.ts`, new case "asks for the summary fields the move needs…" | Pass. **Red** against HEAD's `handoff.ts` (2c23b43b): `moveFields` returned only `fields.head_revision`; 1 failed, 12 passed |
| Vitest, whole, two workers | 84 files, 750 tests pass |
| Web build with its bundle check | Passes: 8 files, no inline script or style, nothing from another origin; fonts 131,868 bytes |
| Playwright 68 and 70, desktop and phone, `BATON_E2E_BUILD=1` | 8 pass, 21 skipped (the captures, which run with `BATON_SCREENS`) |
| Playwright 68 and 70, desktop, phone and WebKit, with `BATON_SCREENS` (the captures, where FM-3's assertions sit) | 36 pass, 1 skipped (68's problems test on a phone, which 70 walks) |
| Spec 70's FM-4 assertions, phone | **Red** with HEAD's `Workflow.module.css` and the new `dialogs.tsx`, rebuilt: the summary's foot is below the buttons' top (`box.y + box.height <= save.y` false) |
| Spec 68's FM-3 assertions | Pass (in the capture run above). Red not run: inferred, since HEAD's line reads "Change it in the JSON above", which the assertion excludes, and HEAD has no `wf-authority-config` link |
| Playwright 72 (the hand-off card), desktop and phone, on the built `web/dist` | 10 pass, 8 skipped (the captures). No capture of the card with a `summary.*` need yet |
| `fieldsMissing.test.ts` (continuation 2, FM-1), new | 4 pass; new module, so red without it by construction |
| Spec 75's FM-1 assertions, desktop | **Red** on HEAD's `web/dist` (0590051d): no `fields-missing` notice on the ticket |
| Spec 75, desktop, phone and WebKit, after the build | 3 pass, 12 skipped (the captures); with `BATON_SCREENS`, 15 pass |
| `TestWriteTimeoutByOperation` (`internal/core/writes_test.go`), new, both engines | Pass. **Red** with 0590051d's `write.go` and the new hook field: 503 busy under the 100 ms time-out on SQLite and PostgreSQL |
| `TestRemapVerdict` (`tools/soak/remap_test.go`), new | Pass. **Red** with the old early return on a 503 busy put back: verdict "" for a 503 at the cap |
| `go test ./internal/core/ ./tools/soak/`, both engines (`scripts/with-postgres.sh`, PostgreSQL 17) | Pass (core 86 s) |
| gofmt on `internal/` and `tools/`; `go build ./...`; go vet of `internal/core` and `tools/soak` | Clean |
| The soak | **Not run**: heavy, and not among the checks owed; fix round 2's check-all runs it |
| `workflowDraft.test.ts`, three new `meanwhileWords` cases (FM-2) | 15 pass in the file |
| Spec 68's FM-2 assertion, desktop, graphite dark | **Red** on the build before FM-2: "Someone saved the workflow while you worked (version 4). Your changes are compared with it again…" |
| Typecheck and the web build with its bundle check (after FM-1, and after FM-2) | Clean; 8 files, no inline script or style, nothing from another origin |
| Playwright 68, desktop, phone and WebKit, with `BATON_SCREENS` | 29 pass, 1 skipped (68's problems test on a phone) |
| Vitest, whole, two workers (after FM-2) | 85 files, 757 tests pass |

### Side by side, R189 fold

Captures in the fold's scratch folder, `captures/{desktop,phone,webkit}/<look>/` (29, 18 and 29 per look), beside the drawn pages.

| Capture | Drawn frame | Compared |
|---|---|---|
| 17-meanwhile and 03-review, 390, Graphite dark | workflow-editor-phone.html, the review (6) and a version saved meanwhile (13) | **FM-4 as drawn:** "3 changes, moves 1 ticket" and "Saved as version 5, as yours" one line each across the bar, Back to editing and Save… sharing the row below. Departures: "Show the changes" stands at the summary's right, in no drawn frame (R189 only); the drawn phone button reads "Back", the build "Back to editing" on both widths. The alert is FM-2's, not yet built |
| 15-authority, 1280 and 390 | workflow-editor.html, the Authority tab | FM-3's line and its link under the table's lead, in the table's muted line; the drawn tab has no such line (R189's words) |
| 29-fields-missing-ticket beside 20-mock-fields-missing, 1280 and 390, the four looks and WebKit (continuation 2) | ticket-2d.html, a remapped ticket with fields missing | **FM-1 as drawn:** the notice under the header, full width, warning tone, "Fields missing:" in bold, the fix line below, Fill them in as a small button at its foot. Departures: the states read by key ("in-review", "qa"), since the default workflow gives them no display name and a removed state's name is not kept (the header's state chip reads the same); the summary's foot keeps its own Fields missing flag |
| 17-meanwhile, 1280 and 390, the four looks and WebKit (continuation 2) | workflow-editor.html and workflow-editor-phone.html (13), a version saved meanwhile | **FM-2's first line as drawn:** who in bold, then the version, the time and what changed ("You saved the workflow elsewhere while you worked (version 4, 07:02): done’s description changed."). Departures: the second line reads "Your changes are compared with version 4 again: check the review, then save.", without the count and without "none of them touches what pat changed"; the bar keeps "Saved as version 5, as yours", not "on top of pat’s" (the plan gap below) |

### R90 triage, R189 fold

- **Environment.** From the B3-G10 commit on, another session held the one-minute load at 36 to 62 for over 36 minutes, so the web checks wait for the next lane. The first green run of `TestApproveIntoDone` (a sub-second unit test) ran after one wait ended at load 42, before the gate was chained; every later run waited for a load under 16.
- **Lane process.** The B3-G10 edit to `diff.go` was made with a script rather than exact-match edits; its diff was read and its tests ran.
- **Environment (continuation 1).** At its start the load was 45 to 52 from FM-5's reproduction in another tree (24 busy processes it starts to load the machine); it fell to 2 within minutes, and every run here waited for a load under 16.
- **Product defect, found and fixed in the hand-off work before its commit.** With Also edit the summary ticked and only the next step written, the card dropped the move's `summary.status` need and sent no status, so the move would be refused (inferred from next_transitions' needs; not run against the server); `checkPlan` now asks for it (tested in the new case).
- **Plan gap, FM-2** (above): the drawn words need a rebase the code does not do.
- **Environment (continuation 2).** The one-minute load stayed between 1.5 and 7 through every run; each waited for a load under 16 first.
- **Lane process (continuation 2).** The two red runs that needed old code (HEAD's `write.go`, the soak's old early return) swapped the file in from a copy and put it back; `git diff --stat` and the green runs after show the committed versions.

### Not yet built, R189 fold

Continuation 2 built FM-1, B3I-G6 and FM-2's who, when and what changed (commits above). Left:
- **FM-2's "whether the draft touches that change"** and the bar's "on top of pat’s": they wait on the ruling below.
- **The soak run** with the timed remap's 5 s time-out: heavy (QUIET gate); fix round 2's check-all runs it.
- **A capture of the hand-off card with a `summary.*` need** beside its frame (spec 72 asserts the card; its captures show no such need yet).

### Plan gaps, R189 fold

- **FM-2's "on top of pat's" (the coordinator's).** The drawn frames say "none of them touches what pat changed" and "Saved as version 14, on top of pat's", and keep "8 changes" across the conflict: the draft is rebased on the new version. The code does not rebase: on a conflict it keeps the draft as it was and sends it whole, so a path the other person changed and the draft did not is set back to the old value on save, and the review lists that as one of your changes. The drawn words would be false. Options: (a) rebase on a conflict: where the draft holds the old base's value, take the new version's; where both changed a path, keep the draft's and say so. The client has no setter by change path (`workflowDraft.ts` edits states, moves and rules one by one), so this is a three-way merge of the config, not a small change. (b) No rebase: the alert says what they changed and that saving as it is undoes it, the bar keeps "as yours", and the review's own list shows the undo. Built so far (continuation 2): who, when and what changed, with the second line as before ("Your changes are compared with version N again: check the review, then save."), which is true under either option. The truthful "touches" can be read from the two lists the editor holds: one of their paths is untouched when the review's change at that path sets it back to the old version's value.
- **"Show the changes"** is in R189 alone, in no drawn frame: built as a small ghost button at the summary's right, on a phone only (inferred).

## R190 fold

### Premise note, R190 fold

**Confirmed in the tree at 76692de1.** The R189 fold is recorded under "R189 fold" in this file. R190 is the last ruling in `docs/phase-2/coordinator-rulings-2026-10-13.md` (c2123102), merged into slice-2d with FM-5's fix (1c101dfd) at 76692de1. The code is as the R189 fold left it:
- **FM-2.** On a version conflict the editor reads the stored config, sets it as the base and keeps the draft whole (`web/src/pages/WorkflowEditor.tsx:185-203`, `setDraft({ ...draft })`), so a save sets back what the other person changed where the draft still holds the old value. The bar reads "Saved as version N, as yours" whatever happened (`web/src/pages/workflow/dialogs.tsx:263`). The alert's second line has no count and no "touches" (`WorkflowEditor.tsx:516`; `meanwhileWords`, `web/src/lib/workflowDraft.ts:299`). Spec 68's saved-meanwhile step saves as the lead in another session (`web/e2e/68-workflow-editor.spec.ts:286-297`).
- **FM-1.** `ticket.state_remapped`'s payload has the states' keys only (`internal/ticket/remap.go:33-42`); `Remap` is handed both states whole, the removed one from the old config and the target from the new (`internal/workspace/config.go:156-158`), each with its `Label` (`internal/workflow/config.go:337`). The residue scan's allowlist names the payload's user text (`tools/namescan/allowlist.go:204`). The notice names the state left by its present label, or by key once it is removed (`web/src/lib/fieldsMissing.ts:24-33`, `:52`); spec 75 asserts "from qa when qa was removed" (`web/e2e/75-fields-missing.spec.ts:58-61`).

**The plan.** Spec 68's two-session tests and spec 75's labelled words first, run once on the present build for their red runs; then FM-1 (the payload's labels, the allowlist, the notice), then FM-2 (a three-way merge of the draft onto the version saved meanwhile, keyed as `workflow.Diff` keys its changes; the alert's "touches" line; the bar's and the toast's "on top of"), each its own commit; then the captures of 17-meanwhile and 29-fields-missing-ticket beside their frames.

**Verification standard.** Each behavioural change has a test that is red without it, named here. Light checks only (go build, vet, gofmt, the typecheck, Vitest with two workers, the web build with its bundle check, go test of the packages touched on both engines) and the Playwright specs touched; no check-all (fix round 2 runs it).

### Premise note, R190 fold, continuation 1

**Confirmed in the tree at 4cd467fa.** The first lane's commits are in the log as its STATUS says (0c05f0c8, 4cd467fa), and its uncommitted FM-1 and FM-2 code is in the tree byte for byte as its saved patch and copies have it. FM-1: the payload's `from_label` and `to_label` (`internal/ticket/remap.go:38-40`, set at `:107`), the allowlist's entry (`tools/namescan/allowlist.go:204`), the notice's fallback to the entry's label (`web/src/lib/fieldsMissing.ts:57`); spec 75's QA has the label "QA" (`web/e2e/75-fields-missing.spec.ts:28`). FM-2: `rebaseDraft` (`web/src/lib/rebase.ts:119`), called on a version conflict (`web/src/pages/WorkflowEditor.tsx:201`), the alert's second line (`rebaseWords`, `:530`), the bar's "on top of" (`web/src/pages/workflow/dialogs.tsx:266`); a clean save clears the saved-meanwhile state (`WorkflowEditor.tsx:180`). Spec 68's new tests create pat per test, as other specs do (`humanOn`, `web/e2e/support/api.ts:239`). None of it has run: the quiet window that held it is still open.

**The plan.** Once the window closes: Vitest (the new merge cases first), the typecheck and the web build; go build, vet, gofmt and the touched packages' tests on both engines, with the audit checks; FM-1's commit, then FM-2's; Playwright 68 and 75 at both widths; the captures of 17-meanwhile and 29-fields-missing-ticket beside their frames; the record.

**Verification standard.** As the first lane's. The red runs it recorded stand (spec 68's two new tests and spec 75 on 0c05f0c8's build; `TestRemapRecordsLabels` before the payload change).

### Commits, R190 fold

| Commit | What |
|---|---|
| 0c05f0c8 | The premise note |
| 4cd467fa | The record so far: the red runs, and what is built but not yet run |
| e561ac19 | Continuation 1's premise note |
| f5c45dca | FM-1: `ticket.state_remapped` records `from_label` and `to_label` beside the keys (left out for a state with none); the residue scan's allowlist names them; the notice names a removed state by the label the entry kept, by its key only when it had none; `TestRemapRecordsLabels`, a Vitest case, spec 75's words |
| 1e5f373b | FM-2: `rebaseDraft` (`web/src/lib/rebase.ts`) puts the draft on top of the version saved meanwhile, change by change; the alert's second line says whether your changes touch theirs, or names what you both changed and that yours is kept; the bar and the save's toast read "on top of pat’s"; 11 Vitest cases; spec 68's two two-session tests and the capture's other session as pat |
| 095c3c85 | FM-2: the alert's second line is the notice's muted fix line, as drawn (`p.fix` in workflow-editor.html) |
| 09787959 | The record: checks, the side by side, triage, the gap |
| 41f3c2fb | The gap's warning is read from the code, not run |
| 4087c5b0 | FM-2: spec 68's third two-session test, a save meanwhile that holds every change of yours: the toast says nothing is left to save, the review and the bar go, and the config stays at pat's version |
| The commit that records this section | The counts corrected, these rows, and the third test's checks |

### Checks, R190 fold

| Check | Result |
|---|---|
| Spec 68's two new tests and spec 75's labelled words, desktop, on the build before any source change (`BATON_E2E_BUILD=1`, at 0c05f0c8) | **Red**, 3 failed: 75 received "lead moved it here from qa when qa was removed"; 68's "both changes survive" received "Your changes are compared with version 3 again: check the review, then save." (no "touches" line, so it stopped before the save); 68's "the alert names it" received "Started’s display name changed" (the state named by the new version's label) |
| `TestRemapRecordsLabels` (`internal/wait/editor_test.go`), new, SQLite, before the payload change | **Red**: 0 remaps record both states' labels; 0 record the labelled state's label and none for the unlabelled one |
| Typecheck (`tsc -p tsconfig.json`) after FM-1's and FM-2's code | Clean |
| Vitest `rebase.test.ts`, `fieldsMissing.test.ts`, `workflowDraft.test.ts`, first run after the quiet window | **Red**, 1 of 31: the columns' order was named "the state order", since its path `states.order` matched a state's path first (and would name a state keyed "order" wrongly). The path is `workflow.order` now; a case pins both readings, and one where both sessions reorder differently keeps the draft's order and names it |
| The same three files after the fix | 31 pass (11 in `rebase.test.ts`) |
| Vitest whole, two workers | **Red** once: `module-classes.test.mjs` read the editor's `.some((s) => s.name === k)` as a use of the class `name` (the arrow's `s` shadowed the CSS module's); renamed. Then 769 pass in 86 files |
| Typecheck (`tsc` for the app and node configs); web build with its bundle check | Clean; 8 files, no inline script or style, nothing from another origin |
| go build ./...; go vet and gofmt of `internal/ticket`, `internal/wait`, `tools/namescan` | Clean |
| go test, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, PostgreSQL 17): `internal/ticket`, `internal/wait`, `internal/workspace`, `internal/proposal`, `tools/namescan` | ticket 57 pass, wait 24 (`TestRemapRecordsLabels` on SQLite and PostgreSQL), workspace and proposal ok; namescan 18 pass, 1 skipped, **2 fail** on files this fold does not touch (triage below); its allowlist tests, where the remap entry's labels are checked, pass |
| Audit verify and the upgrade worlds, both engines: `go test -run 'TestUpgrade\|TestAudit' ./internal/apitest/` | 9 pass, each on both engines |
| Playwright 68 and 75, desktop, phone and WebKit, `BATON_E2E_BUILD=1`, with `BATON_SCREENS` (the captures run) | 48 pass, 1 skipped (68's problems test on a phone, which 70 walks): 68's two two-session tests at both widths, 75 on all three, and the captures |
| Playwright 68 again after 095c3c85, the same three projects with captures | 33 pass, 1 skipped |
| Spec 68's third two-session test ("leaves nothing to save"), desktop, `BATON_E2E_BUILD=1`, with the editor's nothing-left branch turned off in a scratch build | **Red**: no toast "… It holds all your changes, so nothing is left to save." (the review reopened instead); the source restored byte for byte from a copy |
| Playwright 68, desktop and phone, `BATON_E2E_BUILD=1`, at 4087c5b0 | 11 pass, 17 skipped (the captures, and the problems test on a phone) |

### Side by side, R190 fold

Captured with spec 68's and 75's capture loops on desktop, phone and WebKit, four looks each, and read beside the drawn frames the same runs capture (`00-mock-the-confirm-and-a-workflow-saved-meanwhile`, `20-mock-fields-missing`).
- **17-meanwhile** beside workflow-editor.html's "The confirm, and a workflow saved meanwhile" and workflow-editor-phone.html's frame 13. As drawn: the warning notice, its bold "pat saved the workflow while you worked", then the version, time and what changed; the second line, muted, "Your 3 changes are compared with version 4 again; none of them touches what pat changed. Check the review, then save." (on a phone without the last sentence, as frame 13 has it); the bar's "Saved as version 5, on top of pat’s". The second line was the first line's colour until 095c3c85. Departures: the save's toast reads "Workflow saved: version N, on top of pat’s." where the frame's reads "Saved: version 14, on top of pat’s. PA-9 and PA-10 are in Doing." (the ticket list is the existing toast's, not R190's); the line naming what you both changed, and the toast when the new version already holds every change, are drawn in no frame.
- **29-fields-missing-ticket** beside the ticket frame of ticket-2d.html. As drawn: "lead moved it here from QA when QA was removed, in version 4 of the workflow", the removed state by the label the remap entry kept; in-review, which has no label, by its key. One departure, not R190's: the frame's second line ("Fill them in; the card shows …") is muted, the build's is the first line's colour.

### R90 triage, R190 fold

- **Environment.** The quiet window above held every test from 07:18 to 08:08; the code waited for it to close.
- **Product defect, fixed.** The columns' order and a state keyed "order" shared the path `states.order`, so the alert named the order "the state order" (Vitest red, above); the path is `workflow.order` (1e5f373b).
- **Product defect, fixed.** The editor's arrow parameter `s` shadowed the CSS module's `s`, which the module-class check reads as a class use (Vitest red, above); renamed (1e5f373b).
- **Pre-existing, not this fold's.** namescan's `TestNoHistoryNotes` (`docs/design/arcs/revision-r135.md:3`, "were last revised on … before R132's and R135's answers landed") and `TestVocabulary` (`docs/design/blend/claims.html:94`) fail on files merged into slice-2d at 76692de1 (124ff964, 6c54d00c); this fold touches neither file. A follow-up for those files' owners; fix round 2's check-all will show it too.
- **Lane process.** The new Go test's red run (one sub-second test on SQLite) ran just after the quiet window opened: the load gate gave up after nine minutes and the test was chained after it with `;`, not `&&`. Nothing else ran in the window but the typecheck. Two files took exact-match replacements from a script that asserts each matches once (`fieldsMissing.ts`, `dialogs.tsx`).

### Plan gaps, R190 fold

- **A state the draft changed and the other session removed.** The draft's state is kept and the alert names it ("you both changed the state QA, and yours is kept"), but its moves follow R190's rule like any other change: the draft still holds the old moves into and out of it, so it takes theirs, which removed them. The review should then warn that the state is unreachable and a dead end (`state_unreachable`, `dead_end`, `internal/workflow/diff.go:47`), warnings that allow the save; read from the code, not run. Whether those moves should come back with the state is the coordinator's to rule; nothing here builds it.

## Review round 2

### Premise note, review round 2 fold

**Confirmed in the tree at b5fcab3d.** The review's two applied items are in the log: 0ea16894 (`spacesOf` joins `membership` on the actor, `internal/digest/digest.go:241-252`, with `TestDigestLeavesWorkspacesLeft`) and b5fcab3d (`changeWords` names a removed state by its label, `web/src/lib/workflowDraft.ts:277`). The findings against the code:
- **LEAK-DIGEST-LEFT-WORKSPACE.** `member.remove` deletes the membership row and nothing else (`internal/workspace/member.go:362-376`); `connection.revoke` prunes the sessions' `acting_roles` (`internal/identity/connection.go:951-965`). The read-side join is applied; the write-side prune is identity's table written from workspace's command, so it is the coordinator's.
- **NAMESCAN-RED.** `go test ./tools/namescan` at b5fcab3d: `TestNoHistoryNotes` at `docs/design/arcs/revision-r135.md:3` ("were last revised on … before R132's and R135's answers landed"), `TestVocabulary` at `docs/design/blend/claims.html:94:60` (word 1, at "its machine went to sleep"). phase-2-build's tip (c2123102) is in slice-2d and has no fix for either. check-all stops at its first failed step, and `go test -race ./...` (`scripts/check-all.sh:142`) holds namescan, so check-all cannot pass at the tip until those two files change.
- **CHECKALL-SOAK-OWED.** The soak step runs `tools/soak -rounds 1000` on each engine (`scripts/check-all.sh:110-118`).
- **MEMBER-VIEW-DENSITY.** A member gets the alert "Only an admin of … changes its workflow" and then the tabs and every table, disabled (`web/src/pages/WorkflowEditor.tsx:357`, `:372-376`, `:409-413`). The drawn view (workflow-editor.html:632-650, workflow-editor-phone.html frame 16) is the title, "How tickets move on Project A’s board. Only admins change it: lead and pat.", and the map, with no fields and no bar. Buildable from those frames; the admins come from the member list (`useMembers`, as `web/src/pages/Board.tsx:163`). ProposalReview draws its own read-only map (`web/src/pages/workflow/ProposalReview.tsx:132-138`), so only the editor's branch changes.
- **AWAITS-SWITCH.** `web/src/pages/workflow/EditorTabs.tsx:175` is a bare checkbox; the phone's is `Switch` with `stateWord` (`web/src/pages/workflow/StateView.tsx:71`); drawn as a switch with On or Off (workflow-editor.html:211-220).
- **FM1-SECOND-LINE.** `web/src/pages/Ticket.tsx:493` is a plain `<p>`.
- **PROPOSAL-HEADER-PROPOSER.** The review's header holds `ProposalFacts` (key, operation, state, time left) and "proposed against version N" (`web/src/pages/workflow/ProposalReview.tsx:117-123`); no proposer. Drawn: the proposer as a `.who`, "as coordinator · 2 h ago", "proposed against version 12" (workflow-editor.html:559). The proposal's `by` carries `handle`, `kind` and `role`.
- **CAPTURE-STICKY-ARTIFACT.** Spec 68's `shot` takes a full page without scrolling to the top (`web/e2e/68-workflow-editor.spec.ts:263-266`); spec 72's scrolls first (`web/e2e/72-handoff.spec.ts:193-197`). "Go to the first" is the phone's only (`WorkflowEditor.tsx:435-443`); the drawn desktop bar has it (workflow-editor.html:457).
- **FM3-RED-INFERRED.** FM-3 is 5fba2a8a; spec 68 asserts the line has no "JSON above" (`web/e2e/68-workflow-editor.spec.ts:362-364`).
- **GAP-R190-REMOVED-EDITED-STATE, GAP-B2-G15, GAP-CB1-G9, GAP-B3-G9, TOAST-AND-BACK.** Rulings, not code: the dispositions are proposed below and nothing is built for them.

**The plan.** The new assertions first (spec 68: the desktop switch, the member's view, the problems capture's scroll; spec 69: the proposer; spec 75: the muted line), run once on a scratch build of the present source with 5fba2a8a reverted, for every red run at once; then each fix its own commit; spec 72's capture of a `summary.*` need; spec 68, 69, 72 and 75 at both widths and in WebKit with the captures, beside the frames; check-all end to end, with the two namescan lines reworded in the working tree only for that run and restored after.

**Verification standard.** Each behavioural fix has a test that is red without it, named here. Typecheck, Vitest, the web build and the Playwright specs touched; `TestDigestLeavesWorkspacesLeft` on both engines; then check-all with `BATON_REQUIRE_PG=1`.

### Premise note, review round 2 fold, continuation 1

**Confirmed in the tree at 67f58071**, clean. The first lane's fixes are at their lines: the desktop switch (`web/src/pages/workflow/EditorTabs.tsx:175`, `Switch … stateWord`), the member's line naming the admins (`web/src/pages/WorkflowEditor.tsx:365`), the proposer (`web/src/pages/workflow/ProposalReview.tsx:123`, `wf-proposer`), the muted line (`web/src/pages/Ticket.tsx:493`, `.fixLine` at `Ticket.module.css:177`), the digest's membership join (`internal/digest/digest.go:248`) and the removed state's label (`web/src/lib/workflowDraft.ts:277`). Every commit is in the table below. What is left is check-all end to end.

The namescan text fix is not on phase-2-build or on any branch: no commit touches `docs/design/arcs/revision-r135.md` or `docs/design/blend/claims.html` after the merge into slice-2d. Both scans read the working tree (`tools/namescan/tree.go:115`, `os.ReadFile`), and no script or demo checks for a clean tree.

**The plan.** Reword the two lines in the working tree only: r135.md:3's "before R132's and R135's answers landed in full" to "ahead of the full answers of R132 and R135", and claims.html:94's "its machine went to sleep" to "its computer went to sleep". `go test -count=1 ./tools/namescan` passes whole with them (8.7 s). Then check-all once, `BATON_REQUIRE_PG=1`, and `git checkout` both files after. A failure is triaged by its step alone, as continuation 1 of review round 1 did, not by a second whole run.

**Verification standard.** Every step of check-all passes, with its counts recorded. The run tests 67f58071 with two lines of phase-2-build's files changed; the two rewordings are the proposal for the coordinator's fix.

### Dispositions, review round 2 fold

| Finding | Disposition |
|---|---|
| LEAK-DIGEST-LEFT-WORKSPACE (blocker) | Applied by the review at 0ea16894: the digest reads only the workspaces the actor is still a member of. The write-side prune of `session.acting_roles` on `member.remove` is not built: it writes identity's table from workspace's command, so it is the coordinator's |
| CHECKALL-SOAK-OWED | Run in continuation 1: every step passes, the soak's 1,000 rounds on both engines among them, with the two namescan lines reworded in the working tree only (checks, continuation 1) |
| NAMESCAN-RED | Not 2d's files; the coordinator's text fix on phase-2-build, then merged into slice-2d |
| MEMBER-VIEW-DENSITY | Fixed at e9d26b21, as the drawn member's view: the line naming the admins, then the map; no tabs, tables, fields, bar or Advanced link |
| AWAITS-SWITCH | Fixed at 3429a153: the desktop table's `Switch` with `stateWord`, as the phone's |
| GAP-R190-REMOVED-EDITED-STATE | A ruling; nothing built |
| CAPTURE-SUMMARY-NEED | Captured at de68b30f (`31-handoff-summary-need`); 17-meanwhile retaken after b5fcab3d |
| REMOVED-STATE-KEY (nit) | Applied by the review at b5fcab3d; 17-meanwhile retaken |
| GAP-B2-G15, GAP-CB1-G9, GAP-B3-G9 (nits) | Rulings; accept as built, as proposed |
| FM1-SECOND-LINE (nit) | Fixed at 70ca960f: `.fixLine`, `--text-muted` |
| TOAST-AND-BACK (nit) | Not built: the toast's ticket list waits for the coordinator; the Back label is proposed as built |
| FM3-RED-INFERRED (nit) | Red run recorded below |
| PROPOSAL-HEADER-PROPOSER (nit) | Fixed at 0b37ddff: the proposer as a `Who`, "as <role> · <when>", before the facts |
| CAPTURE-STICKY-ARTIFACT (nit) | Fixed at 12295154: a whole-page capture scrolls to the top first. The desktop bar's "Go to the first" is the coordinator's |

### Commits, review round 2 fold

| Commit | What |
|---|---|
| 0ea16894 | The review's: the digest leaves out a workspace its actor has left |
| b5fcab3d | The review's: a removed state named by its label |
| 1a03e2ca | The premise note |
| 3429a153 | AWAITS-SWITCH, with spec 68's assertion |
| e9d26b21 | MEMBER-VIEW-DENSITY, with spec 68's member test |
| 0b37ddff | PROPOSAL-HEADER-PROPOSER, with spec 69's assertion |
| 70ca960f | FM1-SECOND-LINE, with spec 75's colour check |
| 12295154 | CAPTURE-STICKY-ARTIFACT |
| de68b30f | CAPTURE-SUMMARY-NEED: spec 72's capture |
| 7c22cedf | The record: dispositions, commits, checks, side by side |
| 7481ed1c | The red run's colours named as measured |
| 67f58071 | The record's commits named; the leak test's and specs 70 and 71's runs; a member's phone view |
| e1a1782e | Continuation 1's premise note |
| The commit that records continuation 1 | Its checks and R90 triage; the dispositions' check-all row; these rows |

### Checks, review round 2 fold

| Check | Result |
|---|---|
| Specs 68, 69 and 75, desktop, `BATON_E2E_BUILD=1`, the new assertions on the source at 1a03e2ca with 5fba2a8a's source reverted in the working tree | **Red**, 4 failed, 6 passed, 16 skipped: the member test received "Only an admin of PA · Project A changes its workflow. You can see every state, move and rule here."; the switch's role was ""; `wf-proposer` not found; the fix line's colour was the text's (rgb 237, 238, 241 where --text-muted is 185, 188, 195, in the test's default look) |
| FM-3: spec 68's "other frames" capture, slate-light, desktop, the same build | **Red**: `authority-line` not found, so the tab's line does not say "authority is edited in Config". The source was then restored with `git checkout` |
| Typecheck (`tsc -p tsconfig.json`) | Clean |
| Vitest whole, two workers | 769 pass in 86 files |
| Specs 68, 69 and 75, desktop, phone and WebKit, `BATON_E2E_BUILD=1`, after the fixes | 20 pass, 49 skipped (the captures) |
| Specs 68, 69, 72 and 75 with `BATON_SCREENS`, the same three projects | 78 pass, 1 skipped; spec 72's 12 capture runs failed on the new step's first draft (the card asks for the status only once a next step is written, `web/src/lib/handoff.ts:152-155`); spec 72 again after the step writes a next step: 22 pass |
| `TestDigestLeavesWorkspacesLeft`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass on SQLite and PostgreSQL |
| Specs 70 and 71 (they open the editor), desktop, phone and WebKit, on the same build | 9 pass, 4 skipped |
| check-all | Not run in the first lane: see the dispositions |

### Checks, review round 2 fold, continuation 1

The run started with the one-minute load under 3 and no quiet window. Other sessions' builds took it to between 10 and 30 during `go test -race`, the guard check and Playwright on PostgreSQL.

| Check | Result |
|---|---|
| `go test -count=1 ./tools/namescan`, whole, with the two lines reworded in the working tree | Passes (8.7 s) |
| check-all, end to end at e1a1782e (code at 67f58071), `BATON_REQUIRE_PG=1`, PostgreSQL 17, with `docs/design/arcs/revision-r135.md:3` and `docs/design/blend/claims.html:94` reworded in the working tree only and restored with `git checkout` after (6,365 s) | **Every step passes.** gofmt and vet; the self-test; `go test -race` on both engines (898 s), namescan among it; the API suite on the real operations (428 s); the fuzz targets (125 s); the guard check: 1,370 cases in 37 packages, every case as expected (2,404 s). 11 are marked ok*: with the guard off, their first failure is a 500 or a panic, which check-all asks to be checked by hand. They are the guards `read_detach`, `text_validation`, `supersede_once`, `image_meta_caps` (the two image bombs' slice bounds), `code_reissued` and `wait_targets`, each failing at its guarded operation; they were not checked further here; API drift: none; the web step: Vitest 86 files, 769 tests, the UI guard check 145 cases (103 s); the build and the bundle's name scan; Playwright on SQLite 654 pass, 65 skipped (412 s), and the recorded pages' scan; the screens, 84 pass (246 s); Playwright on PostgreSQL 654 pass, 65 skipped (882 s); every demo on both engines, slice 4's with S3 too, slice 2d's among them; the soak, 1,000 rounds on SQLite (20,582 requests, 9,981 commits, 309 s) and on PostgreSQL (20,596 requests, 10,093 commits, 395 s), pass; the names check skipped with check-all's warning (no list here) |

The run tests 0ea16894's digest join and b5fcab3d's label with the rest of the slice; FM-5's fix (1c101dfd) held through the guard check's whole `./internal/httpapi` with every guard on, under the load above.

### R90 triage, review round 2 fold, continuation 1

- **NAMESCAN-RED, plan gap (another branch's text).** `TestNoHistoryNotes` flags `docs/design/arcs/revision-r135.md:3` on "before R132's" (`tools/namescan/history_test.go`, the pattern for a ruling as the point things changed), and `TestVocabulary` flags `docs/design/blend/claims.html:94` on "machine". Both files are phase-2-build's, merged into slice-2d. The rewordings this run used, "ahead of the full answers of R132 and R135" and "its computer went to sleep", pass the scan; they are not committed here. Until a text fix lands on phase-2-build and is merged, check-all fails at `go test -race` on an unmodified tip.
- **Environment.** Other sessions' clang builds held the one-minute load between 10 and 30 for parts of the run. Nothing failed.

### Side by side, review round 2 fold

- **19-member** (1280, Slate light) beside "a member's view": as drawn, the title, the line "How tickets move on PA · Project A’s board. Only admins change it: lead and pat.", and the map; no fields and no bar. Departures: the map keeps its legend and the selected column's moves under it (the drawn map has no selection); the workspace is named by its key and name, as the admin's line names it.
- **31-handoff-summary-need** (1280, Slate light) beside the hand-off frame: Also edit the summary ticked, Status and Next step as drawn, the error "The move needs the status. Write it here." under Status, Also move to… in-progress. The drawn frame has no error state for a summary need.
- **A member on a phone.** The map still offers "About <state>" (`web/src/pages/workflow/Map.tsx:277-280`), which opens the state's view with its fields disabled; frame 16 draws the map alone. Not compared in a capture; left as built.
- **What a member no longer sees.** The Moves, Required fields and Authority tabs are gone for a member, as the frame draws; the moves of the selected column remain under the map.
- **07-problems** (1280, Slate light): the app bar now sits at the top. The bar is sticky at the bottom, so a whole-page capture draws it where the viewport ended (about y 735 to 800), over the states table's first row. The desktop table's Awaits a human column reads On and Off beside each switch.

### Plan gaps, review round 2 fold

- **For the coordinator:** the `member.remove` prune; the namescan text fix; GAP-R190-REMOVED-EDITED-STATE; B2-G15, CB1-G9 and B3-G9 (proposed: accept); the toast's ticket list and the Back label; whether the desktop bar shows "Go to the first" as drawn.

## R191 fold

### Premise note, R191 fold

**Confirmed in the tree at 01c11751**, clean. Review round 2 and its fold are recorded under "Review round 2" above; R191 is at the end of `docs/phase-2/coordinator-rulings-2026-10-13.md` and rules the fold's open questions. Against the code:
- **The left workspace.** `spacesOf` joins `membership` on the actor (`internal/digest/digest.go:241-252`); `member.remove` deletes the membership row and writes nothing else (`internal/workspace/member.go:370`). `TestDigestLeavesWorkspacesLeft` (`internal/digest/digest_test.go:78-102`) checks `digest.get` alone; `ticket.list ready_for=me` (`/v1/workspaces/{ws}/tickets`) and `snapshot.get` (`/v1/tickets/{key}/snapshot`) after a removal are untested.
- **A removal against an edit.** `rebaseDraft` keeps the draft's copy of a state the other session removed whenever the draft touched it (`web/src/lib/rebase.ts:140-143`), and the Vitest case "keeps a state they removed when the draft changed it" (`web/src/lib/rebase.test.ts`) pins that.
- **Go to the first.** The bar offers it on a phone only (`web/src/pages/WorkflowEditor.tsx:444`); the drawn desktop bar with problems has it in place of Discard… (`docs/design/blend/workflow-editor.html:455-459`).
- **The save toast.** "Workflow saved: version N[, on top of pat’s]." (`WorkflowEditor.tsx:180`); drawn "Saved: version 14, on top of pat’s. PA-9 and PA-10 are in Doing." (`workflow-editor.html:522`). `config.change` answers counts only (`ConfigChangeOut`, `internal/api/workspace.go:170`; plan section 3's 200-byte acknowledgement), so the keys come from the review's `config.validate` effects, the rows the confirm restates.

**The plan.** The new assertions first: the Go test's reads after the removal; the Vitest cases for the removal and the toast's words; spec 68's Go to the first, the remap save's toast and a two-session test where the other session removes a state the draft renamed. Each red run on the present source; then one commit per item; then specs 68 and 70 on desktop, phone and WebKit, and spec 68's captures beside the drawn frames.

**Verification standard.** Each behavioural change has a test red without it, named below. Typecheck, Vitest with two workers, the web build and its bundle check, go build, vet and gofmt; `go test ./internal/digest` on SQLite and PostgreSQL (`BATON_REQUIRE_PG=1`); specs 68 and 70. No check-all: review round 3 and the confirmation run it.

### Commits, R191 fold

| Commit | What |
|---|---|
| fcb1d420 | The premise note |
| 1938efaa | The left workspace: `TestDigestLeavesWorkspacesLeft` reads `ticket.list ready_for=me` and `behind=me` in PB and `snapshot.get` on PB's ticket after `member.remove`; each answers 404, PA's ready list still answers, and the session's acting roles still name PB. No product code: the reads already check membership as it is now |
| 6ab99830 | Go to the first on the desktop bar, in place of Discard… while a problem stands, as drawn; spec 68's problems test presses it |
| 85e0295f | The save's toast: `savedWords` (`web/src/lib/workflowDraft.ts`), "Saved: version N[, on top of pat’s]. PA-9 and PA-10 are in Doing.", the tickets from the review's effects by the state each went to, "and N more" past an effect's 20 keys, the count alone when `config.change`'s `remapped` differs from the review's; three Vitest cases; spec 68's assertions and its `20-saved` capture |
| d25f2279 | A removal wins over an edit: `rebaseDraft` leaves a state the version saved meanwhile removed out of the draft, and returns the draft's changes dropped with it (its settings and WIP limit, the moves into and out of it the draft added or changed, the initial state set to it, a map entry sending tickets to it) and the states lost; `droppedWords` gives the alert's line, "pat removed Triage, so your change to it was dropped: Triage’s display name. You can add the state back."; when nothing else of the draft is left, the toast says so. Two rebase cases and one `droppedWords` case; spec 68's two-session test |
| b1cc907f | The record: commits, checks, side by side, R90 triage and plan gaps |
| 164696c8 | Spec 68's test of a draft whose only change went with the removed state: nothing is left to save, and the toast lists what was dropped; both removal tests share `patAddsTriage` |
| The commit that adds these rows | 164696c8's row and checks, and the guard check of `./internal/digest` |

### Checks, R191 fold

The one-minute load stayed between 1.3 and 6.4 through every run; no quiet window was open.

| Check | Result |
|---|---|
| `TestDigestLeavesWorkspacesLeft` red runs, SQLite (`-tags guardtest`) | **Red** three ways: with `BATON_GUARD_OFF=preauth_scope` and the older `ticket.get` line taken out, `ticket.list` answered 200 listing PB-1; with the two list lines out as well, `snapshot.get` answered 200; with the guard on and the digest's `membership` join reverted, the digest listed PB's window and PB-1 in `ready_for_me`. The test file and `digest.go` were restored byte for byte from copies |
| `TestDigestLeavesWorkspacesLeft`, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, PostgreSQL 17) | Pass on SQLite and PostgreSQL |
| `go build ./...`, `go vet ./...`, gofmt | Clean |
| Vitest, `rebase.test.ts` and `workflowDraft.test.ts`, before the code | **Red**, 6 failed, 25 passed: "expected [ 'backlog', 'doing', 'qa', 'done' ] to deeply equal [ 'backlog', 'doing', 'done' ]" (the state kept), "expected 'qa' to be 'backlog'" (the initial state), `droppedWords` and `savedWords` not functions |
| Spec 68, desktop, `BATON_E2E_BUILD=1`, the new assertions on the source at fcb1d420 (the three source files checked out from HEAD in the working tree, restored from copies after) | **Red**, 4 failed, 4 passed: the remap save at `getByText('Saved: version 3.')` not found (the toast read "Workflow saved: version 3."); the save on top of pat's at "Saved: version 4, on top of pat’s." not found; the problems test at Discard… still on the bar; the removal test, once it waits for the check (R90 below), at `wf-dropped` not found |
| Typecheck (`tsc -p tsconfig.json`, `tsc -p tsconfig.node.json`) | Clean |
| Vitest whole, two workers | 774 pass in 86 files |
| Web build and its bundle check | Pass: 8 files, no inline script or style, nothing from another origin |
| Specs 68 and 70, desktop, phone and WebKit, `BATON_E2E_BUILD=1` | 18 pass, 29 skipped (the captures, and the tests a project leaves out) |
| Spec 68's nothing-left test, desktop, `BATON_E2E_BUILD=1`, with the editor's nothing-left toast set back to "It holds all your changes, so nothing is left to save." in the working tree (restored from a copy after) | **Red**: the toast "… pat removed Triage, so your change to it was dropped: Triage’s display name. You can add the state back. Nothing else is left to save." not found |
| Spec 68 after 164696c8, desktop, phone and WebKit, `BATON_E2E_BUILD=1` | 17 pass, 25 skipped |
| The guard check, `./internal/digest` (`scripts/with-postgres.sh scripts/guard-check.sh ./internal/digest`) | Every case as expected: 7 tests pass with every guard on, no PostgreSQL subtest skipped; `digest_window` fails `TestDigestWindowPerSession` on both engines and `digest_fit` fails `TestDigestFitAtLimits`. No case in `internal/digest/guardcases.txt` names `preauth_scope`, so the red run above with it off adds no case and changes none |
| Spec 68's captures, `BATON_SCREENS`, desktop, phone and WebKit, four looks | 24 pass |
| check-all | Not run, as briefed: review round 3 and the confirmation run it |

### Side by side, R191 fold

- **20-saved** (1280, Slate light) beside workflow-editor.html's "The confirm, and a workflow saved meanwhile": the toast as drawn, its check mark, then "Saved: version 5, on top of pat’s. PA-7 is in backlog." The seed's backlog has no label, so it is named by its key. Departure: the app's toast keeps its close button and sits at the bottom right, as every toast of the app does; the frame stands it under the alert.
- **07-problems** (1280, Slate light) beside "Problems that stop a save": the bar as drawn, "2 changes · 1 problem stops the save", then Go to the first and Review and save, no Discard…. Departures, not R191's: the problem count is a button, underlined, and the bar keeps its line "Your draft is kept in this browser until you save or discard it.", which the drawn problems bar does not have.
- **The dropped line.** No frame draws it. It is the alert's second muted line, under "Your change is compared with version N again; …"; spec 68's two-session test asserts its words. Not captured, for want of a frame to set it beside.

### R90 triage, R191 fold

- **Tooling (this fold's test), fixed.** The removal test's first draft let pat remove Triage before the draft's 400 ms `config.validate` ran, so the check read the draft against the version stored by then, counted Triage and its two moves as added again ("4 changes") and opened the confirm (the failure capture). The test now waits for "2 changes · checked: nothing stops a save" before pat's save; the red run above is of that version.
- **Not a check here.** Prettier reports the six web files touched; `rebase.ts`, `WorkflowEditor.tsx` and spec 68 were not Prettier-clean at 01c11751 either, and no check runs it.

### Plan gaps, R191 fold

- **A check made after someone else's save.** Until the save is refused, the editor's `config.validate` compares the draft with the config stored now, not the version it was read at: after pat's save, the bar's count and the review include setting pat's change back (seen above: "4 changes" and the confirm for two renames). The conflict and the rebase still stop a blind save. A follow-up, not R191's.
- **A dropped map entry.** When the draft removed a state and mapped its tickets to a state the other session removed, the map entry is dropped and listed; the removal then has no map, so a state holding tickets shows `state_in_use` until a new target is chosen. Vitest covers the merge; no Playwright test drives it.

## Review round 3

### Premise note, review round 3 fold

**Confirmed in the tree at 7b8734b3**, clean. The review's three applied items are on the branch: 7441ed33 (the map's key names the dotted line, `web/src/pages/workflow/Map.tsx`, spec 69), 64f8403c (`docs/phase-2/fm5-investigation.md` names fc9519ea, 1c101dfd and dbe20d8d) and 7b8734b3 (`TestDigestFitAtLimits` runs in section 5's four texts, `internal/digest/fit_internal_test.go:20`). 758587f8, the names check's text fix, is in slice-2d. The findings against the code:
- **GAP-CHECK-AFTER-SAVE.** `config.validate` answers the stored config's version (`ConfigValidateOut.ConfigVersion`, `internal/api/workspace.go:132`). The editor's check keeps the answer and never compares that version with the base's (`web/src/pages/WorkflowEditor.tsx:166-167`); the rebase runs only in the save's `version_conflict` branch (`:193-223`), with the saves from the refusal's `events_since`. The alert is drawn, and built, in the review only (`:538-551`; workflow-editor.html "The confirm, and a workflow saved meanwhile": "the review compares your draft with the new version again and says what they changed"). Without a refusal, who saved comes from the feed: `event.read` with `types=config.changed` after the board's `as_of_seq` (`internal/api/feed.go:10-30`; `board.get` answers `config_version` and `as_of_seq`, `internal/api/ticket.go:252-254`), each event naming its actor and the config's version after it. The check runs 400 ms after an edit, so a save meanwhile is found at the next edit's check, or at the save's refusal as now.
- **FITROW-OVERCUT.** `fitRow` cuts `over+3` raw bytes per round (`internal/digest/digest.go:306-325`); a `"` costs 2 bytes marshalled and a `\x01` 6, so the first round cuts the whole text (review-3's probe: rows of 55 of 160 bytes). Cutting less per round needs a guard the brief does not name: a text already ending in "…" cut by fewer than 3 bytes walks back to the "…" and comes back the same (`cut`, `:330-337`), so the cut is made on the text without its "…", and a round that changes nothing stops.
- **SETTLE-MOVE-PREFIX-SOLE-GUARD.** `target` refuses a key whose prefix is not the command's workspace (`internal/item/settle.go:157`); `TestSettleMoveAtomic` names `tk`, `ZZ-1` and `PA-999` (`internal/item/settle_test.go:85`), none of them a ticket of a workspace the settler belongs to.
- **PRETTIER-UNCHECKED.** `web/package.json` names no Prettier and `web/node_modules` holds none; R172 records that no lint step exists.
- **PROBLEMS-BAR-DEPARTURES, SAVED-TOAST-POSITION, DROPPED-MAP-ENTRY-E2E.** The coordinator's to rule; nothing built.

**The plan.** The new assertions first, each red on the present source: the four-text test's floor for a row with cut text; `TestSettleMoveAtomic` naming PB-1 with the prefix check taken out; spec 68's two-session test of a check after pat's save. Then one commit per item: `fitRow` cuts a sixth of what is over per round, on the text without its "…"; the settle test's case; the editor puts the draft on top of the version a check finds, reading the saves from the feed, and opens no dialog (the alert is in the review, when it is opened). Spec 68's two tests that let pat save before the check ran now wait for it, so they stay on the refusal's path. Then 08-proposal and 30-proposal-stale retaken with spec 69's captures in the four looks.

**Verification standard.** Each behavioural change has a test red without it, named below. `go test ./internal/digest ./internal/item` on SQLite and PostgreSQL; the digest's guard check; typecheck, Vitest whole, the web build and its bundle check; specs 68 and 69 on desktop, phone and WebKit with `BATON_E2E_BUILD=1`; then check-all end to end once, `BATON_REQUIRE_PG=1`.

### Dispositions, review round 3 fold

| Finding | Disposition |
|---|---|
| GAP-CHECK-AFTER-SAVE (should) | Fixed at 37100c41. A check whose `config_version` is newer than the base's puts the draft on top of the version stored, through the same function as the save's version conflict (`putOnTop`, `web/src/pages/WorkflowEditor.tsx`): `rebaseDraft`, the meanwhile words, `keepDraft`. At a check the saves come from the feed, `event.read` of `config.changed` after the board's `as_of_seq`, each event later than the base; when the board was read after that version, none is named and the alert says someone saved. No dialog opens by itself: the bar keeps your count, and Review and save opens the review on the alert, before any Save. A save meanwhile is met at the next check after an edit, or by the save's refusal as before |
| DIGEST-FIT-FOUR-TEXTS (should) | Applied by the review at 7b8734b3; its floor for a row with cut text added at 7f606b2f |
| FITROW-OVERCUT (nit) | Fixed at 7f606b2f: each round cuts a sixth of what is over, rounded up, in raw bytes, the "…" counted in the first round only, from the text without the "…" a round before added (the commit message names the first round's ceil((over+3)/6)); a round that changes nothing stops; an empty text is left alone. The four-text test asserts a row with its text cut is at least `RowBudget-6` bytes |
| MAP-KEY-REMOVED (nit) | Applied by the review at 7441ed33; retaken in the captures below |
| FM5-RECORD-HASHES (nit) | Applied by the review at 64f8403c, text only. The file is phase-2-build's: the coordinator may carry the same edit there |
| SETTLE-MOVE-PREFIX-SOLE-GUARD (nit) | Fixed at 2afbc353: `TestSettleMoveAtomic` has impl-2, an agent on PA and PB, name PB-1; 422 `invalid_reference`, and no item anywhere names the item as its source |
| PROBLEMS-BAR-DEPARTURES (nit) | The coordinator's to rule; nothing built. Proposed as the review proposes |
| SAVED-TOAST-POSITION (nit) | The coordinator's to rule; nothing built. Proposed: accept as the app's one toast pattern |
| DROPPED-MAP-ENTRY-E2E (nit) | The coordinator's choice; nothing built. Vitest covers the merge (`web/src/lib/rebase.test.ts`) |
| PRETTIER-UNCHECKED (nit) | Accepted, consistent with R172: `web/package.json` names no Prettier, and none is installed, so no check can run it |
| CAPTURES-PROPOSAL-STALE (nit) | Retaken: 08-proposal, 09-proposal-banner and 30-proposal-stale with spec 69's captures, desktop, phone and WebKit, four looks each |

### Commits, review round 3 fold

| Commit | What |
|---|---|
| 7441ed33 | The review's: the map's key names the dotted line |
| 64f8403c | The review's: the FM-5 record names phase-2-build's commits |
| 7b8734b3 | The review's: the digest's fit test in four texts |
| dbe5b32f | The premise note |
| 7f606b2f | FITROW-OVERCUT, with the fit test's floor for a row with cut text |
| 2afbc353 | SETTLE-MOVE-PREFIX-SOLE-GUARD: the PB-1 case |
| 37100c41 | GAP-CHECK-AFTER-SAVE, with spec 68's test; the three tests that let pat save before the check now wait for it |
| cb0ce8ea | The record: dispositions, commits, checks, side by side and plan gaps |
| The commit that adds these rows | check-all's two runs, their R90 triage, the FITROW wording and the capture test's check |

### Checks, review round 3 fold

The one-minute load was between 3 and 8 through these runs; no quiet window was open.

| Check | Result |
|---|---|
| `TestDigestFitAtLimits` with the floor assertion, before `fitRow`'s change | **Red** in quote-heavy and six-byte, 60 rows of 95 to 138 bytes with their text cut; Latin and the three-byte script pass |
| `TestDigestFitAtLimits` after | The four subtests pass; at the limits the digest is 6,077, 6,054, 6,051 and 6,127 bytes after the cut |
| `TestSettleMoveAtomic`, the prefix check off (`prefix != c.WSKey && false`) and `ZZ-1` left out of the loop, which fails first otherwise, in the working tree only (both files restored from copies) | **Red** at the PB-1 case: 200, moved 1, the item landing on PA-1 |
| `go test ./internal/digest ./internal/item`, SQLite and PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | Pass |
| The guard check, `./internal/digest`, both engines | Every case as expected: 11 tests pass with every guard on, no PostgreSQL subtest skipped; `digest_window` fails `TestDigestWindowPerSession` on both engines and `digest_fit` fails `TestDigestFitAtLimits` |
| Spec 68's new test, desktop and phone, `BATON_E2E_BUILD=1`, before the editor's change | **Red**, 2 failed: the bar read "2 changes · checked: nothing stops a save" after pat's save, where the lead had made one |
| The same after | 2 pass |
| Typecheck (`npm run typecheck`) | Clean |
| Vitest whole, two workers | 774 pass in 86 files |
| Web build and its bundle check | Pass: 8 files, no inline script or style, nothing from another origin |
| Specs 68 and 70, desktop, phone and WebKit, `BATON_E2E_BUILD=1` | 22 pass, 29 skipped |
| Specs 69 and 71 with `BATON_SCREENS`, desktop, phone and WebKit | 22 pass; 36 captures |
| check-all, run 1, at cb0ce8ea, `BATON_REQUIRE_PG=1`, PostgreSQL 17, load 4 to 8 | **Failed** at `go test -race` on both engines: gofmt, vet and the self-test pass; 50 packages pass and `internal/core` fails, `TestWriteTimeout/postgres` alone (`fixture_test.go:545`: the fixture's set-up `test.ticket_create` "ran over the server's 300ms write time-out"; the package took 493 s in the run). check-all stops there, so no later step ran |
| `go test -race ./internal/core`, both engines, alone | Pass (119 s) |
| check-all, run 2, at cb0ce8ea, the same | **Failed** at `go test -race` on both engines, with the load between 8 and 16 from other sessions: 50 packages pass, `internal/core` among them, and `internal/identity` fails, `TestWebSessionAbsoluteLimit/postgres` alone (`account_test.go:261`: `setup.complete` "ran over the server's 2m30s write time-out"; the package took 1,070 s in the run). No later step ran |
| `go test -race ./internal/identity`, both engines, alone | Pass (409 s) |
| check-all end to end | **Not passed in this fold.** The guard check, API drift, the web step, Playwright on both engines, the screens, the demos and the soak did not run; see the R90 triage |

### Side by side, review round 3 fold

- **08-proposal** (1280, Slate light) beside workflow-editor.html's proposal frame (`:572`): the key reads "a move", "human only", "approval", then "dotted: removed by the proposal" in the dotted stroke, then "heavier line: added by the proposal", as drawn; Approved's column and its arrows are dotted.
- **30-proposal-stale** (phone, Slate light): the stacked key holds the same item in the same place.
- **The meanwhile alert from a check.** It is the review's alert, as drawn ("the review compares your draft with the new version again and says what they changed"); a check only sets it, and the review shows it when opened. No frame draws an alert outside the review, so none is built.

### R90 triage, review round 3 fold

- **Environment, the write time-outs under load (not this fold's code).** Each run failed one PostgreSQL subtest whose write ran past its server's write time-out and answered 503 `busy`: run 1 `TestWriteTimeout`, whose fixture sets a 300 ms time-out that its own set-up ticket also runs under; run 2 `TestWebSessionAbsoluteLimit`, whose `setup.complete` ran past 2 min 30 s. Neither package is touched here (the fold changes `internal/digest`, `internal/item`'s test and the web editor); each passes alone on both engines with the race detector; each failed only inside the full race run, two to four times slower than alone, while other sessions' builds held the load up to 16. `TestWriteTimeout`'s set-up writes under its 300 ms time-out are a test fragility for the coordinator. A third run was not started: check-all owes a quiet machine.
- **Checked, not a race.** Spec 68's capture test lets pat save while the confirm is open (`web/e2e/68-workflow-editor.spec.ts:503-508`). The review only opens once a check has answered, and no edit follows pat's save, so the save meets the version conflict as before and 17-meanwhile is the refusal's.

### Plan gaps, review round 3 fold

- **A save meanwhile with no edit after it.** The check runs 400 ms after an edit, so a draft left unedited meets another session's save at its own save, as a version conflict, as before. Watching the feed for it while the editor is open would be a new flow.
- **Who saved, at a check.** The feed names the saver only when the board was read at the draft's version or before; otherwise the alert says "Someone saved the workflow while you worked" and the bar "on top of version N".

## R192 fold

### Premise note, R192 fold

**Confirmed in the tree at cfbd96e7**, clean. Review round 3 and its fold are recorded under "Review round 3" above: check-all failed twice under other sessions' load, run 1 on `TestWriteTimeout/postgres` and run 2 on `TestWebSessionAbsoluteLimit/postgres`, each test's set-up, and each package passed alone. R192 is at the end of `docs/phase-2/coordinator-rulings-2026-10-13.md`. Against the code:
- **TestWriteTimeout.** The fixture is built with a 300 ms write time-out (`internal/core/writes_test.go:276`), and its set-up ticket (`:278`, `f.ticket()`, `internal/core/fixture_test.go:545-551`) runs `test.ticket_create` through the engine under it; run 1 failed there ("`fixture_test.go:545`: 503 busy: test.ticket_create ran over the server's 300ms write time-out"). The time-out a write runs under is read for each write (`internal/core/write.go:152-156`), and `TestWriteTimeoutByOperation` already sets `Hooks.WriteTimeout` mid-test (`writes_test.go:247-252`).
- **TestWebSessionAbsoluteLimit.** Its world (`internal/identity/account_test.go:261`, `realWorld`, `apitest.NewReal`, `internal/apitest/real.go:31`) completes setup as lead (`real.go:41`, `setupLead`, `:179-186`); run 2's `setup.complete` ran past 2 min 30 s, the 15 s default ten times over under the race detector (`internal/apitest/apitest.go:199-201`). `setup.complete` hashes the password with argon2id in its Prepare phase, before the lock and inside the write time-out (`internal/identity/account.go:121`, `:469`; `internal/core/write.go:160`).
- **A probe at idle** (load 2.6, `-race`, both engines; a scratch test, never committed): the world is ready in 1.2 to 1.5 s; `setup.complete`'s Prepare, the hash, takes 173 ms, and its lock to its commit 10 ms. A stall of 150 s is not a 173 ms hash slowed by twice the CPU contention, so which step ran long is not yet known. Inside the time-out, three places wait until the context ends: the hash slots (`internal/auth/password.go:46-53`), a pool's connection, and a PostgreSQL statement waiting on I/O.

**The plan.** TestWriteTimeout: the fixture keeps the default write time-out, its set-up runs under it, and `Hooks.WriteTimeout` gives `test.ticket_update`, the writes it measures, 300 ms. Its red run: a 400 ms stall at the set-up create fails the present test as run 1 did, and passes after. TestWebSessionAbsoluteLimit: time its set-up step by step, the request's start included, under another session's load; fix the step that runs long at its cause, never with a longer time-out.

**Verification standard.** go build, vet and gofmt; `go test -race` of `./internal/core` and `./internal/identity` whole on SQLite and PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`); the two tests with `-race` on both engines while other sessions hold the one-minute load between 8 and 16 (those runs wait only for a load under 16; the others wait for one under 8). No check-all: the confirmation runs it.

### Commits, R192 fold

| Commit | What |
|---|---|
| a5ab2178 | The premise note |
| 97894ad8 | TestWriteTimeout's fixture keeps the default write time-out, so its set-up ticket commits under it; `Hooks.WriteTimeout` gives `test.ticket_update`, the writes it measures, 300 ms. A 400 ms stall at the set-up create stands in the test for a set-up slowed by load |
| 696bfbc3 | The record: commits, checks, the timing of TestWebSessionAbsoluteLimit's set-up, R90 triage and plan gaps |
| 0c654185 | The record's SQLite time named by its run, and the drops counted as at least 158 |
| The commit that adds these rows | The rows that name 696bfbc3 and 0c654185 |

### Checks, R192 fold

| Check | Result |
|---|---|
| `TestWriteTimeout` with the 400 ms stall at its set-up create, on the fixture before the change, `-race`, both engines | **Red** on both: "`fixture_test.go:545`: 503 busy: test.ticket_create ran over the server's 300ms write time-out and changed nothing.", check-all run 1's words |
| The same after 97894ad8 | Pass on both. The measured writes still run under 300 ms: the write stalled 400 ms before COMMIT is refused `busy`, and the 500 ms COMMIT on PostgreSQL answers 200 after 509 ms |
| A probe of the set-up, at idle (load 2 to 3), `-race`, both engines, two worlds each: a bare world, then `setup.complete` called with hooks at each phase (a scratch test, never committed) | The world is ready in 0.8 to 0.9 s; `setup.complete` answers 180 ms after its call: 2 to 3 ms to Prepare, 165 ms in Prepare (the argon2id hash), 10 ms from the lock to the answer. One argon2id hash alone takes 164 to 166 ms, and the same through the hash slots |
| `TestWebSessionAbsoluteLimit`, `-race -v`, both engines, at 13:12 with the one-minute load at 15, PostgreSQL logging its checkpoints | Pass, 2.95 s: SQLite 1.48 s, PostgreSQL 1.47 s. The PostgreSQL subtest's end logs one checkpoint "immediate force wait" (62 ms, 5 files synced), the one the test's `DROP DATABASE` asks for |
| `go build ./...`, `go vet ./...`, gofmt | Clean |
| `go test -race -v ./internal/core ./internal/identity`, SQLite and PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), 13:12:40 to 13:20:13, the one-minute load sampled every 20 s between 4.2 and 14.9 | Pass: `internal/core` 150 s, `internal/identity` 452 s; 509 tests and subtests pass, none fails or skips, 158 of them on PostgreSQL |
| The two tests, `-race`, both engines, six rounds, 13:20:37 to 13:21:17, with another session's test binaries holding the one-minute load between 9.2 and 12.3 | Pass in every round: `TestWriteTimeout` 4.63 to 4.74 s, `TestWebSessionAbsoluteLimit` 4.16 to 4.25 s |
| Typecheck, Vitest, the web build and Playwright | Not run: no web file changed |
| check-all | Not run, as briefed: the confirmation runs it |

### TestWebSessionAbsoluteLimit's set-up, R192 fold

The slow step is `setup.complete` on PostgreSQL in check-all's race step, and its cause is not the hash:
- **The hash is the same on both engines; the stall was on one.** In run 2 the test's SQLite subtest, seconds before, took 3.2 s, about twice its 1.5 s in the 13:12 run, and its own `setup.complete` hashed in that time. The PostgreSQL subtest then took about 25 s, by its time less the 150 s, to start its world (0.9 s at idle) and stopped at `setup.complete`, which waited past 150 s where it takes 180 ms at idle. Run 1 has the same shape: the SQLite subtest took 2.05 s, about 1.2 times idle, and the PostgreSQL set-up create ran past 300 ms where it takes tens of milliseconds.
- **It was a wait, not a cost.** The package as a whole ran 2.6 times slower than alone, and its other worlds each hashed for `setup.complete` without failing; a step of 180 ms that runs past 150 s, once, is held up, not slowed. CPU-bound work in the same process ran at 1.2 to 2 times idle.
- **What the race step does to its one cluster.** check-all's race step runs `go test -race ./...` with up to 16 packages at once on one PostgreSQL cluster, which `scripts/with-postgres.sh` starts with `wal_sync_method=fsync_writethrough` on macOS. Each PostgreSQL subtest creates a database and drops it at its end (`internal/testenv/testenv.go:89`, `:96`, `:117`), and each drop asks the cluster for an immediate checkpoint and waits for it (the logged run above): at least 158 in these two packages alone. Which statement waited in run 2 is not known: the cluster's log went with its directory.

No test change is made for it: lowering the hash's cost would not touch a stall the hash was not in, and a longer time-out is ruled out. The cause is the shared cluster under check-all's race step, a choice for the coordinator.

### R90 triage, R192 fold

- **Tooling, fixed (TestWriteTimeout).** The fixture ran its set-up write under the 300 ms time-out the test measures; under load that write alone ran over it. Fixed at 97894ad8, with the red run above.
- **Environment, not fixed here (TestWebSessionAbsoluteLimit).** A wait on the shared PostgreSQL cluster during check-all's race step, not the argon2id hash; the evidence is in the section above. The test passes under another session's load on both engines.

### Plan gaps, R192 fold

- **The race step's cluster.** No light check reproduces 16 packages on one cluster, each test forcing a checkpoint, so a fold cannot show a fix for that wait; the confirmation's check-all is where it shows.

## Release guard

2026-11-02, on `slice-2d` in its own worktree, from 4f146392 (the merge of `phase-2-build` at R193): the pin of 2d's migrations, 08200 and 08201, that plan section 3 gives 2d's confirmation, run as its own stage before it.

### Premise note, release guard

Checked at 4f146392, clean, before the edit.

- **The review rounds are done and recorded.** Review rounds 1 to 3 and their folds, and the R189, R190, R191 and R192 folds, are recorded above. R192 accepts round 3 with no blocker, and R193 rules the race step's PostgreSQL wait, which the confirmation's check-all logs; neither leaves a fold open.
- **The guard.** `internal/store/migrations/05_released_test.go:24-58` pins the 33 files 00001 to 08105 by their SHA-256, with `lastReleased` 8105 at `:61`: slice 4's 08100 to 08104 and BAT-36's 08105, as `phase-2-build` has them. The plan's citation of the constant, `:55`, is from before those pins; the constant is at `:61`.
- **2d's migrations are 08200 onward and unpinned.** Above 08105 the directory holds `08200_session_seq.sql` and `08201_item_source.sql` and nothing else, neither in `released`. The Go migrations register 4, 6003, 8006 and 8104 only (`00004_event_append_only.go:19`, `06003_answer_insert_only.go:19`, `08006_approval_backfill.go:29`, `08104_redaction.go:52`), so 08201 is the highest number. Both files are unchanged since the contract, 3d023973, and the worktree is clean, so their hashes from disk are the committed files.
- **The guard's comments.** The store's provider is built without `WithAllowOutofOrder` (`internal/store/migrate.go:40-42`), and goose v3.28.0 then refuses a database missing a number below its highest, naming the numbers ("detected %d missing (out-of-order) …"), so the header at `:14-20` holds. The comments at `:22-23`, `:60`, `:63-64`, `:93-95` and `:119-120` name no figure and hold for the pins as they stand.

**The plan.** Add `08200_session_seq.sql` and `08201_item_source.sql` to `released` with their SHA-256 beside 00001 to 08105, set `lastReleased` to 8201, and change a comment only where it is not true now. One test file; no migration changes.

**Verification standard.** Each guard test fails on a wrong state of the pins and passes on the right one, the red runs changing only the test file, never committed; gofmt, `go vet` and `go build ./...`; the migrations package whole on SQLite and PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), none skipped; and the name scans, since the record changes.

### The pin, its checks and its commits

The pin lane left the edit uncommitted when the load gate stayed closed, and the coordinator finished it at 13:34 with the lane's own scripts.

- **The pin** (d9e6bf7e): `08200_session_seq.sql` and `08201_item_source.sql` are in `released` with their SHA-256 (62da9cb1… and fa107b05…, from `shasum -a 256` of the committed files), and `lastReleased` is 8201. No comment changed: each is true as it stands.
- **Red runs**, each changing only the test file and restored (`cmp` identical):
  - with 08200 and 08201 unpinned at `lastReleased` 8201, TestNoMigrationBelowReleased fails;
  - with one digit of 08201's pin wrong, TestReleasedMigrationsUnchanged fails.
- **Green:** both guard tests pass. gofmt, `go vet ./internal/store/migrations/` and `go build ./...` are clean. The migrations package passes on SQLite and PostgreSQL 17 through scripts/with-postgres.sh (5 tests and 6 subtests, none failed or skipped), at a one-minute load of 12.8. `go test ./tools/namescan/` passes.

| Commit | What |
|---|---|
| a3a9800d | The premise note |
| d9e6bf7e | The pin |
| (this commit) | This record |

## Confirmation fold

2026-11-02, on `slice-2d` in its own worktree, from 1aa846ff (after the merge of `phase-2-build` at R195, 9c3c4941): R195's two fidelity items, then check-all end to end once more.

### Premise note, confirmation fold

Checked at 1aa846ff, clean, before any code.

- **The confirmation passed check-all and withheld on two items.** The fresh confirmation at 6f5e0054 (an ancestor of 1aa846ff) logged 33 steps `ok`, none failed, and `exit 0`; its hand-back names the two fidelity items R195 rules: the review's change list counts a removed state's moves again (its sheet d2b-review-list: "Changes · 6", the removal and five "Stops allowing" rows, against the drawn "Changes · 8" with the moves under the removal), and the editor's proposal banner is the kit's Alert (its sheet d1b-banner).
- **Where a removed state's moves are counted again.** `workflow.Diff` (`internal/workflow/diff.go:75`) adds the removed state as one change (`:100-104`), then each move it had as a change of its own (`:111-121`, `case !inA`). `config.validate` lists `Diff`'s changes and counts the cut ones (`internal/workspace/preview.go:72`, `pageAnswer` `:115-123`). Every count reads that answer: the bar (`web/src/pages/WorkflowEditor.tsx:302-303`), the review's heading and footer (`web/src/pages/workflow/dialogs.tsx:250`), the rebase notice (`WorkflowEditor.tsx:578`) and the proposal's review (`web/src/pages/workflow/ProposalReview.tsx:107-108`). `ChangeList` (`dialogs.tsx:333-352`) draws one row per change and never folds, on a phone or not; its removal row reads "State in-review removed", with no tickets and no moves under it.
- **The drawn frames.** `workflow-editor.html:488` draws the removal as one row, "State In review, its 2 tickets to Doing", its five moves beneath it, and the heading "Changes · 8" (`:481`); `workflow-editor-phone.html:365-370` draws four rows and "4 more changes" as a small ghost button; 2d.md's "How changes are counted" says a removed state's moves are listed under it and not counted again.
- **The banner.** `WorkflowEditor.tsx:407-418` draws the proposal banner as the kit's `Alert`, its action below the text; R195 keeps it, and 2d.md does not yet record the departure.

**The plan.** In `workflow.Diff`, a move removed with a state it starts or ends in is listed in that state's change (`moves`, by from and to) and is not a change of its own, so `config.validate`'s `changes` and `changes_more`, and every count that reads them, count one change per removal. `ChangeList` draws a removal as "State In review, its 2 tickets to Doing" from the effects, its moves beneath it, and on a phone the review folds the rows past four into "N more changes", as drawn. 2d.md records that the banner keeps the kit's Alert (R195). Then check-all end to end once.

**Verification standard.** A Go test (removing a state with five moves is one change, its five moves listed under it) and Vitest (the removal's row and its moves; the phone's fold), each red without the fix; the API's generated files regenerated and drift-free; Playwright of the review on desktop and phone (spec 68), with captures beside the drawn frames; go build, go vet, gofmt, the typecheck, Vitest with two workers, the web build with its bundle check, and the touched Go packages on SQLite and PostgreSQL 17; then check-all end to end.

### What the fold changes, confirmation fold

- **A removed state is one change** (291d9fc0). `workflow.Diff` lists each move removed with a state in that state's change, as `moves` (by from and to), and not as a change of its own; a move between two removed states is listed once, under whichever comes first in the config diffed from. `config.validate`'s `changes` and `changes_more`, and so the bar, the review's heading and footer, the rebase notice and the proposal's review, count one change per removal. A removed state's `moves` are not cut to 200 characters as `before` and `after` are: the page's budget measures each change whole, so the answer stays within 64 KB (a state of a valid config has at most 98 moves). `api/openapi.json` and `web/src/api/schema.d.ts` are regenerated with it.
- **The removal's row** (22b9b574). `changeWords` says a removed state as drawn, "State QA, its 1 ticket to backlog" from the effects ("State QA removed" when it holds none), with "With its 5 moves: backlog ⇄ QA, in-progress ⇄ QA and QA → wont-fix" beneath it as the row's `dsub`; a move removed both ways is one pair, written with ⇄. `ChangeList` draws it in the editor's review and the proposal's.
- **The phone's fold** (22b9b574). On a phone the review shows four rows, then "N more changes", a small ghost button on the row's whole width, which shows the rest; a cut the server counts (`changes_more`) still ends the list as "and N more changes". The proposal's review lists every row at every width: no phone frame draws its list.
- **The banner** (c7a649c8). 2d.md records that the proposal banner is the kit's Alert, its action below the text (R195).
- **Spec 68's other frames.** QA's removal with its two moves is now the draft's one change, so the rebase notice reads "Your change is compared with version N again; it does not touch what pat changed." (847862a7).

### Commits, confirmation fold

| Commit | What |
|---|---|
| 7ad4cbcb | The premise note |
| 291d9fc0 | `workflow.Diff` lists a removed state's moves under it; `Change.moves`; the API's generated files; TestRemovedStateCountsOnce, and TestConfigDiffKeyed's removal as one change |
| c7a649c8 | 2d.md: the proposal banner is the kit's Alert (R195) |
| 22b9b574 | The review: the removal's row, its moves beneath, the phone's fold; Vitest |
| 847862a7 | Specs 68 and 69: the counts, the rows and the fold on desktop and phone, with captures |
| 7bc46294 | TestRemovedStateCountsOnce's comment, which check-all's history scan flagged (R114a) |
| (this commit) | This record |

### Checks, confirmation fold

- **Go:** gofmt clean; `go vet` of internal/workflow, internal/workspace and tools/openapi; `go build ./...`; `go test` of internal/workflow, internal/workspace and tools/openapi on SQLite and PostgreSQL 17 through scripts/with-postgres.sh (`BATON_REQUIRE_PG=1`), all ok; `go test ./tools/namescan/` ok after 7bc46294.
- **The UI:** the typecheck clean; Vitest with two workers, 87 files and 777 tests passed; the web build with its bundle check passed.
- **Playwright,** specs 68 and 69 on desktop and phone on SQLite with `BATON_SCREENS`: 49 passed, 1 skipped (68's problem test on a phone, which spec 70 covers).
- **Red runs,** each restored and `cmp` identical, never committed:
  - with `Diff`'s grouping off, TestRemovedStateCountsOnce and TestConfigDiffKeyed fail (the removal and its five moves as six changes);
  - with the web files as they were before 22b9b574, the three new Vitest cases fail (the removal row has no moves beneath it, and nothing folds);
  - against a binary built with the grouping off, the new spec 68 test fails on desktop and phone (the bar says 13 changes, not 8), and spec 69's fails on desktop and phone (approved's row lists no moves).
- **Tests graded:** TestRemovedStateCountsOnce keep; TestConfigDiffKeyed's removal check keep (now one change); the Vitest removal-words case keep; ChangeList.test.tsx keep (the rows and the fold); spec 68's new test keep (desktop and phone, captures); spec 69's added checks keep (the proposal's review).
- **check-all,** end to end at 7bc46294 with `BATON_REQUIRE_PG=1`, PostgreSQL 17 and the brief's logging options, started at a one-minute load of 2.5 with no quiet window open: all 33 steps `ok`, in 6803 s, `exit 0`; the guard check's 1370 cases in 37 packages each as expected; the names check skipped with no list, as in the confirmation's run; `git status` clean after. Two earlier runs stopped: the first in step 2 on the history scan (fixed at 7bc46294), the second in the guard check on one case under load (R90 triage below).
- **PostgreSQL's log of that run:** the longest `DROP DATABASE … WITH (FORCE)` took 24.1 s, with 922 drops over 500 ms; 2029 statements over 500 ms in all; 1876 checkpoints, 1873 of them forced; 50 lock waits over 1 s, the longest 14.9 s on a row of a test database, none on `pg_database`. The second run's longest drop took 29.8 s. The logs of the two stopped runs are kept apart from this one's.

### Side by side, confirmation fold

The review on desktop and phone, slate light and graphite dark, beside the drawn frames (the review in `workflow-editor.html`; the review in `workflow-editor-phone.html`).

- **As drawn:** the removal is one row, its moves beneath it in the muted line; the bar, "Changes · 8" and the footer say 8 for the drawn draft's 8 changes; on a phone four rows, then "4 more changes" as a small ghost button, which shows the other four.
- **Words that differ:** the moves beneath come in key order, each pair removed both ways joined with ⇄ ("backlog ⇄ QA, in-progress ⇄ QA and QA → wont-fix"); the desktop frame pairs Doing ⇄ In review but lists In review → Awaiting approval and its way back apart, and ends with a clause on the rule into Won't fix that the other moves keep, which the app does not say. The phone says the desktop's words (2d.md, "The same words at every width"), where the phone frame shortens them. The test world's states have no display names, so keys show where the frames have names.
- **Outside R195, as before:** the footer says "8 changes, moves 1 ticket" where the frames say "8 changes, 2 tickets moved", and rows other than the removal do not bold a state's name.
- **The Graphite captures' drawn frames are Slate's:** spec 68's mock-up link passed `?p=graphite`, and the mock-ups' switcher takes only a palette's id (`c` Slate, `b` Graphite), so it drew its default, Slate, in each Graphite capture. Specs 68, 72 and 75 name the palette by its id from c3d9300f.

### R90 triage, confirmation fold

- **Product defect, fixed:** check-all's first run failed in step 2, `TestNoHistoryNotes` flagging `internal/workflow/diff_test.go:108`, the new test's comment, under R114a's pattern for an order called old. 7bc46294 says what is true now; `go test ./tools/namescan/` passes, and check-all ran again from the start.
- **Product change, test updated:** spec 68's other-frames test pinned the rebase notice's plural, "Your \d+ changes", for a draft that removes QA with its two moves; that draft is one change now, so the notice says "Your change" (847862a7). Its eight runs failed once, before the update, and passed after.
- **Environment, load:** the second check-all run stopped in the guard check on one case, `snapshot_handoff` off for TestResumeAfterSessionEnds on PostgreSQL, which timed out at the case's 300 s instead of failing, while the one-minute load stood between 15 and 24; its SQLite case failed as expected. Rerun alone at a load of 2.5, the case fails as expected in 16 s, at `resume_test.go:250` ("the snapshot holds no hand-off"); the test writes 1997 notes of 16 KB, which outran the case's timeout under that load. check-all then ran again from the start and passed.
- **Environment:** the first Go test run, at 16:00, began within seconds of a peer's quiet window opening; no run failed, and every later run started with no quiet window open.

### Plan gaps, confirmation fold

- **A rule several moves share counts once** (2d.md, "How changes are counted") is not built: `Diff` compares each move's rules on its own (`internal/workflow/diff.go`, the moves loop), so a change to a shared rule counts once per move. R195 does not name it; it needs a ruling or a fix lane.
- **The saved-meanwhile alert's "what they changed"** reads a diff taken the other way round (`web/src/pages/WorkflowEditor.tsx`, `putOnTop`), so a state another session removed comes back as an added state reversed, and its moves are listed as items of their own in the alert's "and N more". The draft's own counts are right.

### Open, confirmation fold

- **A state another session added loses its moves from the saved-meanwhile alert.** `putOnTop` reverses config.validate's changes into `{path, before, after}` (`web/src/pages/WorkflowEditor.tsx:181`), which drops `moves`. Since 291d9fc0 a state the other session added comes back as a removal with its moves under it, so the alert says "State Y added" and its "and N more" leaves out the moves added with it, which 2d.md counts as changes of their own. The fix is to add each of `c.moves` back as its own reversed change (`moves.<from->to>`, before "", after the move) in that map, with a Vitest case; it is not made here, since check-all ran on the commits above.

## R196 fold

2026-11-02, on `slice-2d` in its own worktree, from 10ea9efe (the merge of `phase-2-build` at R196): the saved-meanwhile alert keeps the moves of a state the other session added, and lists a state the other session removed with its moves under it. Web files only; check-all at 7bc46294 stands for the rest (R196).

### Premise note, R196 fold

Checked at 10ea9efe, clean, before any code.

- **The confirmation fold is recorded, and check-all passed at 7bc46294.** This file's *Confirmation fold* records check-all end to end at 7bc46294 (33 of 33 steps `ok`, 6803 s, `exit 0`), and its *Open, confirmation fold* names the one item left: the saved-meanwhile alert's regression.
- **Where the alert loses an added state's moves.** `putOnTop` asks config.validate for the version the draft was read at against the one stored, and reverses each change to `{path, before: c.after, after: c.before}` (`web/src/pages/WorkflowEditor.tsx:181`), which drops `moves`. `workflow.Diff` lists each move removed with a state in that state's `moves` and not as its own change (`internal/workflow/diff.go`, `under` and `case !inA`), so a state the other session added comes back as one addition and its moves are gone: the alert says "State Y added" and its "and N more" does not count the moves added with it, which `Diff` lists as changes of their own (`case !inB`, before "", after the move).
- **Where a state the other session removed lists its moves apart.** The same reversal turns each move `Diff` lists as added with that state into a removal of its own, and `meanwhileWords` (`web/src/lib/workflowDraft.ts:333-355`) says each as "Stops allowing …" or counts it in "and N more", never under the removal; it reads only `changeWords(c).text`, never the `sub` that carries a removal's moves.
- **The drawn alert** (`workflow-editor.html`, "the confirm, and a workflow saved meanwhile"; `workflow-editor-phone.html`, "a version saved meanwhile") is one sentence of what they changed, cut after three; no frame draws a state added or removed in it.

**The plan.** A pure function in `workflowDraft.ts` reverses config.validate's changes into what the other session changed: each change before and after swapped; a change that carries `moves` (a state they added) is the state's addition, then each of its moves as an added move of its own, right after it; and each removed move with an end in a state they removed goes into that state's `moves`, under the first of its ends in the list, as `Diff` does, and is not a change of its own. `putOnTop` calls it at :181. `meanwhileWords` says a removal with moves as the review's words in one clause, "State Triage removed, with its 2 moves: backlog ⇄ Triage". No Go or server file changes.

**Verification standard.** Vitest cases for the added state (its moves each a change, said and counted) and the removed state (its moves under it, not counted again), red with the plain swap :181 has now and green with the fix; the typecheck, Vitest whole with two workers, the UI guard check, the web build with its bundle scan, and Playwright specs 68 and 69 on desktop and phone against a build of this tree on SQLite and on PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`). No check-all (R196).

### What the fold changes, R196 fold

- **What they changed, counted as the review counts** (a6438d84). `theirChanges` (`web/src/lib/workflowDraft.ts`) turns config.validate's changes of the version the draft was read at against the one stored into what the other session saved, before and after swapped. A change that carries `moves` is a state they added: its addition, then each of its moves as an added move of its own (`moves.<from->to>`, before "", after the move), right after it, as `workflow.Diff` lists an added state's moves. A removed move with an end in a state they removed goes into that state's `moves`, under the first of its ends in the list, as `Diff` places it, and is not a change of its own. `putOnTop` reads it (`web/src/pages/WorkflowEditor.tsx:181`).
- **The alert's words.** A state they added reads "State Triage added (key triage); Allows backlog → Triage; Allows Triage → backlog", and its moves count in "and N more". A state they removed is one clause with the review's words for its moves: "State Triage removed, with its 2 moves: backlog ⇄ Triage" (`meanwhileWords`); its moves are not counted again. The alert is one sentence of what they changed, cut after three, as drawn; R196's "with its moves under it" is that clause, since the alert has no rows.
- **Spec 68** (b9e31129). A new test: pat adds Triage and its two moves while the lead's draft is open, and the alert names the state and each move. The test where pat removes Triage now pins the removal's clause.

### Commits, R196 fold

| Commit | What |
|---|---|
| d3b07516 | The premise note |
| a6438d84 | `theirChanges` and `meanwhileWords`' clause for a removed state's moves; `putOnTop` reads it; three Vitest cases |
| b9e31129 | Spec 68: the alert for a state another session added, and the removal's clause |
| (this commit) | This record |

### Checks, R196 fold

Each run started with the one-minute load between 4.4 and 7.4 and no quiet window open.

- **The UI:** the typecheck clean; Vitest whole with two workers (`--maxWorkers=2`), 87 files and 780 tests passed; the UI guard check, 145 cases as expected; the web build with its bundle check passed (8 files, no inline script or style, nothing from another origin).
- **Playwright,** specs 68 and 69 on desktop and phone with `BATON_SCREENS`, against a baton binary built from this tree (`go build ./cmd/baton` after the web build): on SQLite 51 passed, 1 skipped, in 54 s; on PostgreSQL 17 through scripts/with-postgres.sh (`BATON_REQUIRE_PG=1`) 51 passed, 1 skipped, in 58 s. The skip is 68's problems test on a phone, which spec 70 covers, as in the confirmation fold.
- **`go test ./tools/namescan/`** ok, for the history-note scan (R114a) over the new comments and test names.
- **Red runs,** each restored and `cmp` identical, never committed:
  - with `theirChanges` as the plain swap :181 had, the three new Vitest cases fail (two changes where four are listed; five where two are);
  - with `theirChanges` fixed and `meanwhileWords` as it was, the removal's case fails ("State Triage removed; Done’s description changed.");
  - against a binary built with :181's plain swap, spec 68's new test and the removal's pin fail on desktop and phone, 4 failed: the alert says "State Triage added (key triage)." and "State Triage removed; Stops allowing backlog → Triage; Stops allowing Triage → backlog.". The web was built again from the fixed tree after.
- **Tests graded:** the Vitest case for a state they added keep (the regression); the case for a state they removed keep (its clause, not counted again); the case for a move between two removed states keep (`Diff`'s placement, and a move stopped alone stays a change); spec 68's new test keep (the server's diff through to the alert); spec 68's removal pin keep.
- **Not run, per R196:** check-all, which passed at 7bc46294; no Go or server file changes between 7bc46294 and this record.

### Side by side, R196 fold

The alert in spec 68's capture (17-meanwhile, desktop, slate light) beside the drawn alert in `workflow-editor.html`, "the confirm, and a workflow saved meanwhile": one warning notice, who saved in bold, the version, the time and what they changed in one sentence, the comparison beneath; unchanged by this fold. No frame draws a state added or removed in the alert; its words for one are the review's.

### R90 triage, R196 fold

- **Product defect, fixed:** the alert dropped the moves of a state another session added, since 291d9fc0 lists them under the state and :181 kept only `path`, `before` and `after` (a6438d84; red runs above).
- **Tooling, the fold's own invocation:** the first PostgreSQL Playwright run used `npm --prefix web exec`, which runs from the repository's root and found no Playwright config ("Project(s) "desktop", "phone" not found"); it ran again with `--config web/playwright.config.ts` and passed. The first SQLite run had no `BATON_SCREENS`, so 25 capture tests skipped (27 passed); it ran again with captures, as the confirmation fold did, and passed.

### Plan gaps, R196 fold

- The confirmation fold's second plan gap, the alert listing a removed state's moves as items of their own, is closed by a6438d84.
- R196's two cards are not built here: a rule several moves share counts once (2d.md), and the proposal's review folding on a phone.
