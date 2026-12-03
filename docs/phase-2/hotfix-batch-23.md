# Hotfix batch 23: Needs me at its design width (BAT-97), the other 1,000 widths (BAT-117), and Needs me's rows inside their cards on a phone (BAT-118)

Product-wide (R147): every operator's Needs me, Decide, Decision, Proposal, Approve, Owed and ticket pages.

Premise recorded Sun 8 Nov 2026 11:10:36 GMT.

## Premise

Confirmed at 48d7a1c2 (batch 22 with BAT-116, and phase-2-build's R317), before any change. Only what this batch changes.

- **The width.** `web/src/pages/Needs.tsx:240`, `:248` and `:256` give Needs me's three `Page` frames (could not be read, loading, the page) `width={1000}`, after 2c's `docs/design/blend/needs.html`. Nothing else fixes its width: `needs/Needs.module.css` sets no frame width. Without the prop, `Page.module.css:5` gives the frame `max-width: var(--page-w, 1240px)`, the blend's `.page.narrow` (`docs/design/blend/blend.css:743`, 1,240 with its gutters).
- **The design pages.** Slice 3's `needs-3.html` (`:65`, `:183`, `:243`) and `replies-needs.html` (`:91`, `:151`, `:210`, `:267`) draw Needs me on `.page.narrow`, 1,240. A chosen design is the layout spec, so the 1,000 is an older design's. R308 held the change until the owner chose the + button's place; R317 (BAT-D78) keeps the + floating and lets BAT-97 go ahead.
- **The + button.** `quickRight` (`web/src/components/QuickActions.tsx:49`) stands the 56-pixel button 16 pixels right of the cards where the gap beside them is at least 88, and otherwise 16 pixels from the window's edge (12 on a phone). With the 1,240 frame the cards end 32 pixels inside the frame's right edge: at 1440 the gap is about 132 and the button stands beside; at 1280 it is about 52, and the button stands at the window's edge over the cards' right 20 pixels, as on the Arcs pages.
- **The room under the last row.** `web/src/components/Layout.module.css:14-16` gives `.main` a bottom padding of the button's 56 and twice `--space-4` (16, `theme.css:61`), 88 in all, while the + is on the page. The frame adds its own: 96 below on a desktop (`Page.module.css:7`), 40 on a phone (`:102`). The button's top stands 72 above the window's foot on a desktop (16 and 56) and 68 on a phone (12 and 56). So scrolled to the end, Needs me's last row clears the button on a desktop by the frame's 96 alone, and on a phone only with Layout's 88.
- **The tests.** Spec 130's 1280 test (`web/e2e/130-quick-column.spec.ts:70`) asserts the + beside Needs me's cards (gap at least 88), true only of the 1,000 frame; under R317 it changes. Spec 160 has no width test since its revert (record `hotfix-batch-20.md`, "BAT-97: held by R308").

Plan:
1. Drop `width={1000}` at the three frames, so Needs me takes Page's 1,240.
2. Spec 160 regains its width test: the frame 1,240 wide at 1440 and the window's width at 1280 (its scrollbar-less width when narrower), red at 1000.
3. Spec 130's 1280 test asserts R317: with Needs me's world seeded so the page scrolls, the gap beside the cards under 88, the + 16 pixels from the window's edge, and after scrolling to the end, the last section's box wholly above the button's. The phone test at 390 gains the same scrolled-to-the-end check. The ticket half of the 1280 test stays.

Standard: each new assertion red against a binary of 48d7a1c2's UI, green after; the pictures (lead's view, Project A, Slate light) beside needs-3.html and replies-needs.html; mutants: the width back to 1000 (killed by spec 160's width test and spec 130's 1280 test), and Layout's room removed (killed by the 390 scroll check; the 1280 one cannot, as the frame's own 96 already clears the button).

## The fix

- **BAT-97.** Needs me's three `Page` frames (`Needs.tsx:240`, `:248`, `:256`) drop `width={1000}`, so Needs me takes Page's 1,240, the blend's `.page.narrow`, as `needs-3.html` and `replies-needs.html` draw it. The + is unchanged (R317): at 1440 the gap beside the cards is about 132 and it stands beside them; at 1280 the gap is about 52 and it stands 16 pixels from the window's edge, over the cards' right edge, and Layout's room under the last row lets scrolling to the end bring that row clear of it.
- **The pictures' helper.** Spec 160's `shot` moves to `web/e2e/support/shots.ts`, unchanged (`HF20_SHOTS`, `HF20_PHASE`), so spec 130 shoots with it too. Specs 161 and 162 keep their own copies.

## Tests and their red runs

Red runs: the new tests against `baton-before`, a binary of 48d7a1c2's UI (`HF20_PHASE=before`); green against `baton-final`, of 1079bb99's.

| Test | Red before the change | Grade |
|---|---|---|
| Spec 160, "Needs me draws its frame at the blend's narrow page, 1,240 wide at 1440, and fits the window at 1280" (desktop): the frame `min(1240, the window's width)` wide and its right edge inside the window, at 1440 and 1280, both shot before either is judged | red: "the frame at 1440", 1000 for 1240 | keep |
| Spec 130, "at 1280 wide, where Needs me's and a ticket's gaps do not fit the button, it keeps 16 pixels from the window, over the cards' right edge, and scrolled to the end Needs me's last row lies clear of it" (desktop, replaces the 1280 test that found the + beside Needs me's cards): needsWorld seeded so the page scrolls; the gap under 88, the + 16 from the window's edge, and at the end the frame's lowest child wholly above the + (its foot at or above the +'s top, their boxes apart); the ticket half as before | red: the gap 172 for under 88 | keep |
| Spec 130, "at 390 wide, scrolled to the end of Needs me, its last row lies clear of the button" (phone, new) | green before (a phone's frame is the window's, and Layout's room is built); red under the second mutant | keep |

`scrollToEnd` asserts the window scrolled (the page is taller than the window), so neither scroll check passes on a page with nothing to uncover.

## Mutants

Each was applied, run in proxy mode (`BATON_E2E_UI=proxy`, the mutant's `npm run build` served beside `baton-final`), then restored with `git checkout` and proved with `cmp` against HEAD's file.

| Mutant | Killed by | Survived |
|---|---|---|
| `Needs.tsx:256` back to `width={1000}` | spec 160's width test ("the frame at 1440", 1000 for 1240) and spec 130's 1280 test (the gap 172 for under 88) | the phone's scroll check (a phone's frame is the window's) |
| `Layout.module.css:15`, `.main`'s bottom padding 0 | spec 130's 390 scroll check: the last row's foot 804 for at most the +'s top, 776 | spec 130's 1280 scroll check, as predicted: the frame's own 96 below already clears the +'s 72 |

## Checks

Each gated by `waitload.sh 16`, one at a time, after the mutants were restored.

| Check | Result |
|---|---|
| `npm run typecheck` (src, and e2e through `tsconfig.node.json`) | exit 0 |
| `npx vitest run --maxWorkers=2` | 148 files, 1,307 tests passed |
| `npm run build` | exit 0; check-bundle: 8 files, no inline script or style, nothing from another origin |
| `npm run guard-check` | 188 cases as expected |
| `CGO_ENABLED=0 go build` of `cmd/baton` with that UI (`baton-final`) | exit 0 |
| Playwright, specs 130, 160, 47, 48, 105 and p01, desktop and phone, `--workers=2`, against `baton-final` (the browser talks to baton serve directly) | 32 passed, none failed, flaky or skipped |

## Pictures

Lead's view, Project A, Slate light, needsWorld's rows; before (48d7a1c2's UI) and after (1079bb99's), each beside its design page's first mock-up at the same window size. Kept with the batch's scratch, not committed.

- **1440** (`needs-3.html`): before, the 1,000 frame; after, the 1,240 frame, as the design's, with the + beside the cards.
- **1280** (`needs-3.html`): before, the 1,000 frame and the + beside it; after, the 1,240 frame, as the design's, and the + 16 from the window's edge over the cards' right edge (the chevron of the lowest row in view).
- **1280, scrolled to the end** (`replies-needs.html`): after, the last row (FYI's PA-11) ends well above the +, which covers only the room under it.
- **390, scrolled to the end** (`needs-3.html`): before and after the same; the last FYI row's Open and Mark read end above the +.

Seen in passing, not this card's: the desktop pictures were shot while the feed still read "Connecting…", and at 390 an FYI row's question line runs past the card's right edge without wrapping.

## Commits

| Commit | What |
|---|---|
| 48d7a1c2 | Merge phase-2-build (d0ffaedf, R317's docs) |
| 1079bb99 | BAT-97: Needs me's 1,240 frame; spec 160's width test; spec 130's 1280 and 390 scroll checks; the shared picture helper; the premise |
| 05595e21 | BAT-97's record: the fix, tests, mutants, checks and pictures |
| a42f76f7 | BAT-118: the newest-entry line wraps inside its card at 390; spec 172; the picture helper shoots one element of a design page |
| 6f2e1204 | BAT-117's premise and verdicts; BAT-118's premise, fix, test, mutant, checks and pictures |
| 309d0bbc | Review: Owed takes Needs me's frame (the coordinator's ruling); spec 160's Owed width test |
| 3de37a47 | Review: spec 120 waits for `?answered=` from before the click |
| 9fe4978f | Review: spec 132 checks the answer's line stays one line |
| the review's record commit | The Review section; the BAT-118 checks row's specs corrected |

## BAT-117: pages still drawn 1,000 wide

Premise confirmed at 05595e21, before any change. Each `1000` the card names, beside its newest design page under `docs/design` (the blend's pages, and slice 3's and the arcs' where they redraw it):

| Code | What it sets | Newest design page | Its width | Verdict |
|---|---|---|---|---|
| `web/src/pages/Owed.tsx:119` | the frame, `width={1000}` | none: no design page draws `/owed`; `slice-2c-plan.md:307` lists it "in Needs me's row form" | none | left: no design |
| `web/src/pages/Proposal.tsx:47`, `:59` | the frame, `width={1000}` (`:58`: "decision.html's frame") | none draws `/p/:key`: `workflow-editor.html:553` draws the editor's review of a proposal (`?proposal=PA-P7`, the board's full-width `.page`), its breadcrumb linking to `/p/PA-P7`; the code follows `decision.html:21` | 1,000 | left |
| `web/src/pages/Approve.tsx:96`, `:117`, `:164` | the frame, `width={1000}` (`:163`: "decision.html's frame, as Decide's") | none draws `/approve`: `add-agent-request.html:115-161` draws today's Approve card inside Team's page (`add-agent.css:43-44`, 1,180, "Team, as team.html draws it"; `add-agent.md:47`) | none of its own | left: no design |
| `web/src/pages/Decision.tsx:138`, `:139`, `:251` | the error, loading and page frames, `width: 1000` | `decision-pictures.html:26` (`.vis`, 1,000); `decision-visuals.html:26`, `:255-256` (1,180 with a 252 right margin for the mock-up's own tags, 1,000 below 1,180); `decision-2c.html:21`; `decision.html:21` | 1,000 | left |
| `web/src/pages/Decide.tsx:578` | the frame, `width={1000}` | `decision-pictures.html:26` (view 6, Decide's rows, `:1012`); `decision-2c.html:21` (the Approve tab); `decide.html:21` | 1,000 | left |
| `web/src/pages/Ticket.module.css:54`, `web/src/ui/Skeleton.module.css:79`, `web/src/pages/ticket/DecisionsBlock.tsx:64` | not a width: `min-width: 1000px`, the ticket's two columns, its skeleton's, and the Decisions panel's card in a dialog beside the summary | `ticket-3.html:29` (one column at `max-width: 999px`), as `ticket.html:28`, `ticket-2c.html:30` and `ticket-2d.html:30` | two columns from 1,000 | left: the design's breakpoint |

No page changes: each sets its newest design's 1,000 or has no design page of its own, and the three `1000px` are the design's breakpoint. So BAT-117 has no geometry test, no mutant and no pictures; the brief's "a changed page" steps have nothing to act on.

For the coordinator: Owed's rows are Needs me's, and its 1,000 came with Needs me's 2c width (`needs.html:21`). Needs me now draws 1,240 (BAT-97, `needs-3.html`). Whether Owed follows is a design call that no design page makes.

## BAT-118: a Needs me row's line past its card on a phone

### Premise

Confirmed at 05595e21, before any change, and reproduced at 390 with needsWorld's long FYI question.

- **The line.** FYI's reply rows (`web/src/pages/needs/rows.tsx:828-834`) and a question's latest line (`LatestLine`, `:479-485`) draw `.latest`: an icon, `.latestWho` and `.latestText`. At 390, `Needs.module.css:396-399` makes `.latest` a block, so `.latestText` (`:347-352`: overflow hidden, an ellipsis, nowrap) is an inline span. Overflow and the ellipsis do not apply to an inline box, and nowrap keeps the words on one line. That line runs past the card, and the panel's overflow (`:133-134`) cuts it at the card's edge with no ellipsis. The label breaks instead: "impl-1's" stands alone on its line.
- **The answer's line** (`rows.tsx:443-452`) is already inside: `.answerHead .latestText` (`:416-420`) is an inline-block at most the row's width, cut, with More beside it (R263).
- **The design.** The brief names `needs-3.html`, which draws Review and Check but no FYI. The FYI reply row is drawn in `ask-3.html` (`:354`, R241) with replies.css's `.nrow-latest`. At 390 its words wrap under the label (`replies.css:96-100`, `.lt { white-space: normal }`).

### The fix

- **BAT-118.** In Needs me's phone rules, `.latestText` takes `white-space: normal` and `overflow-wrap: anywhere`, so the words wrap under their label inside the card, as replies.css draws `.nrow-latest` at 390. This covers FYI's reply rows and a question's latest line. `.answerHead .latestText` keeps `white-space: nowrap`, so the answer keeps its cut line and More (R263).
- **The pictures' helper.** `shot` (`web/e2e/support/shots.ts`) takes an optional `part`, a selector in the design page to shoot in place of its first mock-up's frame.

### Tests and their red runs

| Test | Red before the change | Grade |
|---|---|---|
| Spec 172, "every Needs me row's words lie inside its card at 390, an FYI reply's long line wrapping" (phone, new): needsWorld, Project A, after the feed reads Live, with the long FYI question's row visible; each text run's box (a Range over its text), cut by any box inside its row that clips it, lies within its list's left and right; `.sr-only` words are skipped; more than 4 rows are measured | red against `baton-before` (05595e21's UI, direct mode): "words past their card", `"Should the plain-text email keep the las": 134 to 640, its card 17 to 373` and `"Is the 50% cap per order, or per discoun": 134 to 428`; green in proxy mode with a42f76f7's UI | keep |

A line cut with an ellipsis by its own box inside the row passes, as the answer's does; a line cut only by the panel fails, as this one did.

### Mutants

Applied with the Edit tool, run in proxy mode (the mutant's `npm run build` served beside `baton-before`), restored with `git checkout` and proved with `cmp` against HEAD's file.

| Mutant | Killed by | Survived |
|---|---|---|
| `Needs.module.css`, the phone `.latestText` rule removed (the wrap) | spec 172: the same two lines, 134 to 640 and 134 to 428 | spec 132 (the answer's More, whose rule stays) and spec 120's first test (a short latest line) |
| A changed page's width back to 1000 | not applicable: BAT-117 changed no page | |

### Checks

Each gated by `waitload.sh 16`, one at a time, after the mutant was restored.

| Check | Result |
|---|---|
| `npm run typecheck` (src, and e2e through `tsconfig.node.json`) | exit 0 |
| `npx vitest run --maxWorkers=2` | 148 files, 1,307 tests passed |
| `npm run build` | exit 0; check-bundle: 8 files, no inline script or style, nothing from another origin |
| `npm run guard-check` | 188 cases as expected |
| `CGO_ENABLED=0 go build` of `cmd/baton` with that UI (`baton-final`) | exit 0 |
| Playwright, specs 172, 130, 160, 120, 128, 129 and 132, desktop and phone, `--workers=2`, against `baton-final` (the browser talks to baton serve directly); p01 and p33, which the brief named, were not in the run (49 run, of the 56 the nine files list), and the review's run has them | 44 passed, 1 failed, 4 skipped (spec 120's picture tests, off by default) |
| Spec 120 again, desktop and phone, `--repeat-each=3`, against `baton-final` | 12 passed, 12 skipped (the picture tests) |

The one failure was spec 120's "without an entry of theirs since, Mark answered…" on the desktop: `page.waitForURL` at `:58` ran out of the test's 60 seconds after the click on Mark answered…. It failed once on the phone in the mutant's run too, and passed against `baton-before` and in all six repeats against `baton-final`. The change's rules are phone-only, so they cannot reach the desktop's run: a flaky wait for a navigation, under load.

### Pictures

`hotfix-32-work/lane2/shots/INDEX.md`: lead's view, Project A, Slate light, after the feed read Live; before (05595e21's UI) and after (a42f76f7's), beside `ask-3.html`'s FYI reply row at 390. Kept with the batch's scratch, not committed.

- **390, FYI's PA-8 row** (`ask-3.html`): before, "impl-1's" alone on a line, then "question: Should the plain-text email keep the la" cut at the card's edge; PA-11's question the same. After, "impl-1's question: Should the plain-text email keep the last four characters, as the HTML one does?" wraps over three lines inside the card, as the design's note wraps under its label; PA-11's over two.

## Review

Reviewed Sun 8 Nov 2026 12:29:56 GMT, at 6f2e1204, against batch 22 (450b989d), leaving out phase-2-build's merged docs. Verdict: merge, with the items below applied in the review's commits.

**Direction and design fidelity: fits.** Beside `needs-3.html` at 1280 and 1440, Needs me's 1,240 frame lines up with the design's; at 1280 the + stands at the window's edge over the rows' chevrons, as R317 accepts. At 390 the FYI reply's words wrap under their label inside the card, as `ask-3.html`'s reply row draws them (`replies.css:96-100`). BAT-97's desktop pictures were shot while the feed read "Connecting…"; the review's pictures of Needs me at 1280 and 1440 wait for "Live".

### Findings

| # | Finding | Severity | Verdict and what was done |
|---|---|---|---|
| 1 | BAT-97 holds R317. Spec 160's width test measures the frame against `min(1240, the window's width)`, so the 1,000 frame fails it. Spec 130's 1280 test asserts the gap under 88 and the + 16 pixels from the window's edge; "over the cards' right edge" follows only while the gap is under 72 (it is about 52), and no assertion names it. Its "last row" is the frame's lowest child, a section, whose foot is at or below its last row's, so the check is stricter than its name. `scrollToEnd` fails on a page with nothing to scroll | none | agree; no change |
| 2 | BAT-117's verdicts, each grep rerun: Decision and Decide draw 1,000 (`decision.html:21`, `decide.html:21`, `decision-2c.html:21`, `decision-pictures.html:26`); Approve has no design page of its own (`add-agent.css:43-44`, Team's page); the ticket's three `1000px` are the design's breakpoint (`ticket-3.html:29`). Proposal: `arcs/focus-proposal.html:164` draws a proposal on the 1,240 `.page.narrow`, but that is the focus proposal's own route, `/w/:ws/arcs/focus?proposal=` (`arcs-plan.md:158`, `FocusProposal.tsx`), not `/p/:key` | none | agree with every verdict; Owed changed by the coordinator's ruling (item 6) |
| 3 | BAT-118's phone rule reaches the three `.latestText` spans (`rows.tsx:450`, `:484`, `:833`), and so Owed's rows too, which are the same rows. The answer's line keeps `nowrap` (R263): `.answerHead .latestText` (`Needs.module.css:423-428`) outranks `.latestText`, and `overflow-wrap: anywhere` does nothing under `nowrap`. Spec 172's "inside its card" is sound for this defect: the card is the section's list (`ul`), inside `.panel`'s clip (`Needs.module.css:133-134`), and each text run is cut by any box inside its row that clips it, so a line cut by its own box in the row passes while one cut only by the panel fails. Its limit: it takes any clip inside the row, with an ellipsis or without | none | agree |
| 4 | No test killed the answer line's `nowrap` removed: specs 172, 132, 128 and 120 on the phone, 11 passed (spec 120's one failure was item 5's flake) | medium | applied at 9fe4978f: spec 132's More test checks the answer's line is one line; it kills the mutant (4 lines for 1) |
| 5 | Spec 120:50's `waitForURL` flakes under load. The ticket takes `?answered=` out of the URL, with a replace, as soon as it can open the dialog (`Ticket.tsx:207-230`), so the URL the test waits for lasts only a moment; a wait started after the click can begin after it is gone, and then waits for a navigation that never comes. Seen in the review's nowrap mutant run on the phone: at the timeout the page was the ticket with the Mark answered dialog open | low | applied at 3de37a47: the wait starts before the click. Probe, a copy of the test with a 1.5-second pause after the click: the old order timed out at 60 seconds, the new order passed. Then 40 of 40 (`--repeat-each=20`, desktop and phone) |
| 6 | The coordinator's ruling: Owed follows Needs me's width (`slice-2c-plan.md:307`, "in Needs me's row form"). `OwedLists` frames both `/owed` and `/w/:ws/role/:label`, and the plan lists both in that form, so both take the 1,240 frame | — | applied at 309d0bbc: `Owed.tsx:119` drops `width={1000}`. Spec 160's new test, red against 6f2e1204's UI ("Owed's frame at 1440", 1000 for 1240), green after |
| 7 | BAT-118's checks row named p01 and p33, which did not run: 49 tests ran, and the nine files list 56 on desktop and phone (p01's 4 and p33's 3 make the difference). BAT-97's 32 match its listing (33, less p01's WebKit test) | low | the row corrected in this commit; the review's run has p01 and p33 |

At 1280 Owed's + stands at the window's edge over its rows' actions, as Needs me's does; Layout's room under the last row is on every page (inferred: no scroll check runs on Owed).

### Mutants

Each applied, its UI built and served beside the review's `baton-final` (proxy mode), restored with `git checkout` and proved with `cmp` against HEAD's file.

| Mutant | Killed by | Survived |
|---|---|---|
| `Owed.tsx`, `width={1000}` back | spec 160's Owed test: "Owed's frame at 1440", 1000 for 1240 | |
| `Layout.module.css:15`, `.main`'s bottom padding 0 | spec 130's 390 scroll check: the last row's foot 804 for at most the +'s top, 776 | spec 130's 1280 scroll check (the frame's own 96 below clears the +) |
| `Needs.module.css:427`, the answer line's `white-space: nowrap` removed | spec 132's More test (applied at 9fe4978f): "the answer's line, in lines", 4 for 1 | before 9fe4978f: specs 172, 132, 128 and 120 on the phone |

### Checks

Each gated by `waitload.sh 16`, one at a time, after the mutants were restored.

| Check | Result |
|---|---|
| `npm run typecheck` | exit 0 |
| `npx vitest run --maxWorkers=2` | 148 files, 1,307 tests passed |
| `npm run build` | exit 0; check-bundle: 8 files, no inline script or style, nothing from another origin |
| `npm run guard-check` | 188 cases as expected |
| `CGO_ENABLED=0 go build` of `cmd/baton` with that UI | exit 0 |
| Playwright, specs 130, 160, 172, 120, 128, 129, 132, 49 (Owed's), p01 and p33, desktop and phone, `--workers=2`, against that binary (direct) | 78 listed; 74 passed, 4 skipped (spec 120's picture tests, off by default), none failed or flaky |

### Pictures

Lead's view, Slate light, needsWorld's rows (Needs me in Project A; Owed, opened without `?ws=`, in every workspace lead shares), at 1280 and 1440, kept with the batch's scratch (`hotfix-32-work/review/shots/`), not committed: Owed before (6f2e1204's UI, 1,000) and after (1,240), beside Needs me at the same width after its feed read "Live". Owed has no feed mark of its own. After, Owed's frame and Needs me's are the same width, rows and gutters alike.

## The combined check-all and the install

Batches 22 and 23 were checked together as candidate-22-23 (eeb05bcd) in one check-all run with every step, which passed (rc 0, 18,443 s). It covered:
- race tests on both engines;
- the API suite on the real operations;
- fuzz and the guard check;
- API drift and the web steps;
- Playwright on SQLite (990 passed), the screens (198 passed) and Playwright on PostgreSQL (990 passed);
- every demo on both engines;
- the soak, 1,000 rounds on each engine.

phase-2-build merged the candidate as a4dbc75b, with the same code. The trial on a copy of the owner's data had no migration pending, `baton audit verify` passed (8,652 events in 7 streams), and the server answered readyz. The install stopped the server, took the backup, verified the audit and started ready. The command-line builds are v0.2.0-dev.22.
