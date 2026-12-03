# Hotfix batch 36b: interactive pages, the web half

BAT-178, rulings R400 (the owner's "B plus inline") and R402 (a page opens only inside Baton). Product-wide: any operator's server shows an agent's pages the same way. The server and the CLI are batch 36a.

## Premise (at f50e44cd, batch 36a before its fold)

- `item.get`'s refs list only evidence (`internal/item/handlers.go:661`), so 36a's "a ref of the kind page is a card" holds for documents, not for a step's detail. The web builds a detail's page refs from the ticket's attachment list, as a document does (`Doc.tsx`).
- `AttachmentInfo` carries no count of files: a card in an entry or a summary shows the size alone; documents and step details take the count from the list's rows.
- The ticket's feed already reads the Gallery again on an attachment event (`Ticket.tsx:312`), so the Pages line reads the Gallery's list and makes no request of its own.

## The change

- **The Pages line** (`pages/ticket/PagesPanel.tsx`): "Pages N · Show" under an arc's Pictures, and above a plain ticket's Attachments. Show lists each live page: its still (the thumbnail of its `preview.png`) or a placeholder with its title (hidden from a screen reader, which reads the title once), the title, "Interactive page · attached by plan-1 · 4 files, 34 KB", and Open.
- **The viewer** (`components/PageViewer.tsx`), on the house viewer's frame: the eyebrow "Interactive page · " and where it was opened ("PA-26’s pages", "Step 1’s details", "Section 2"), the title and the line, the bar (Open full screen, Download, Close), the warning notice (the kit's Alert, with its warning icon) "Runs apart from your Baton session. Don't type passwords or secrets here: a page's script can send what you type to the internet." (R404), and the page in `<iframe sandbox="allow-scripts" allow="" referrerpolicy="no-referrer">` from a link `attachment.page_link` gives on each open, with Baton's theme as `#theme=`. A page withdrawn or redacted (404, 410) says so instead of the frame, and the ticket's attachment lists are read again; on a server where pages do not open (`403 pages_need_https`), the viewer shows the server's words instead of the frame, and Download still works. With no frame, there is no notice. On a phone the viewer fills the screen: Back, and Download alone.
- **Open full screen** (R402) puts the viewer's own box into the browser's full-screen mode, the page running on in the same frame; the button then reads "Leave full screen", and Escape or Close also end it. A page never opens in a tab or a window, and the frame gets no `allow-top-navigation` or `allow-popups`. The button shows only where the browser has full screen. The frame keeps the link it opened with.
- **A page cited inline** (`components/PageCard.tsx`, `Markdown.tsx`): a reference to a page in a document's section or a step's detail shows the page's card in place, as a picture does (its still or its title, "Interactive page", the title, the files and size, Open), and opens the same viewer, on the document's body outside the text, so it draws as the list's viewer does. In an entry or a summary it is a chip.

## Pictures

In the lane's shots folder (hotfix-73-work/shots, outside the repository), with INDEX.md. The lead's view (an admin), Graphite dark, at 1280 and on a 390 phone. Today is the base UI (36a's head, whose UI is f50e44cd's) on 36a's server and the same data; Built is this branch with 36a merged; Design is the design lane's drawn shots, the layout spec.
- Today | Built: `pair-line`, `pair-detail`, `pair-plain`, `pair-doc` (each at 1280 and 390). Today has no Pages line; a page cited in a detail reads as its Markdown, `![Checkout steps](attachment:…)`, and one cited in a document as a chip, "Order status: No preview".
- Design | Built: `fid-line`, `fid-list`, `fid-viewer`, `fid-viewer2`, `fid-detail`; and `1280-built-full`, the viewer in full screen.
- Where the build departs from the drawing:
  - A page's files count every file in its zip, `preview.png` included: "4 files, 34 KB" where the drawing wrote "3 files, 18 KB".
  - The list puts the newest page first, as the Gallery does; the drawing listed the older page first.
  - The eyebrow names where the viewer was opened ("PA-26’s pages"); the drawing's viewer was opened from option A's pictures.
  - Open full screen fills the screen with the viewer (R402), where the drawing's bar opened the page in a tab.
  - The arc's Pictures count is 2, as drawn: with 36a's fold a page cited in a step's detail is no picture.
- For a coming decision about the viewer: `decision-viewer` (1280 and 390), the viewer open on the sample page as built, with no notice and nothing outlined.

## Commits

| Commit | What |
|---|---|
| 27ef11fa | The Pages line and list, the viewer, a page's card inline; Vitest for `interactivePages`, `PagesPanel` and the Markdown cards |
| 6279ac8c | Spec 210 and its zip helper |
| c6640286 | Spec 210 closes the viewer by its button once the page holds the keyboard |
| e00cc79e | R402: Open full screen is the viewer in the browser's full-screen mode, never a tab; the link is no longer renewed |
| 089016ef | Batch 36a's R402 fold merged (a page alone in a tab refused, `page_link` for web sessions only, 50 links per person, a cited page no picture); no web change needed |

## Checks

| Check | Result | Red run |
|---|---|---|
| Typecheck (`npm run typecheck`) | clean at c6640286, e00cc79e and 089016ef | |
| Vitest, the three new files | 13 pass at e00cc79e | at f50e44cd: `PagesPanel` and `interactivePages` fail to import, the Markdown cards 3 of 3 fail. R402's cases at c6640286: 3 failed, 4 passed (the button was a link, `requestFullscreen` never called, a link shown where the browser has no full screen) |
| Vitest, all (`--maxWorkers=2`) | 177 files, 1625 tests pass at c6640286; 177 files, 1626 tests at 089016ef | |
| `npm run build` and check-bundle | built, passes, at c6640286, e00cc79e and 089016ef | |
| Playwright spec 210, desktop and phone | 4 pass at e00cc79e | on f50e44cd's UI in its own binary: 4 failed at the Pages line (lines 61 and 130), after every upload and setup call had passed |
| Playwright specs 165, 154, 180, 192, 77, 209 and 210, desktop and phone | 55 pass, 1 skipped (192's own skip), at c6640286 and at 089016ef (36a's server: 209 sees a page alone in a tab refused) | |

## Notes

- Once a person clicks inside a page, its frame holds the keyboard: Escape reaches the page, not the viewer. Close (Back on a phone) and Leave full screen still end it, and the browser's own Escape still leaves full screen.
- A dialog cannot be the browser's full-screen element, so full screen is the viewer's box inside it.
- A frame left open past its link's 15 minutes keeps running, but a page that loads more of its own files after that gets 404.
- The Gallery tiles a page as a plain file, with no Pages filter: option B leaves the Gallery as it is.
- A person holds 50 page links at once and their oldest ends past that: a frame left open while the same person opens 50 more pages elsewhere keeps running, but its later file loads get 404, as past 15 minutes.

## Fold (review 36b)

The review (FOLD FIRST, a small fold) found the viewer opened from a page's card drawn in the text's styles, and a page with no still read with its title twice.

- **A card's viewer outside the text** (`components/PageCard.tsx`): the viewer opened from a page's card in a step's detail or a document was the card's child, so it sat inside the Markdown block and the text's heading and paragraph styles reached its title and caption: at 1280 the title 17px/750 with margins of 20 and 8 px instead of 19px/850 with none, the head 127 px tall instead of 89; on a phone the head 77 px instead of 60. The viewer now opens through `createPortal` on the document's body, from a card and from a chip alike, and draws as the Pages list's viewer does. The list's viewer is not portaled: it is the Pages panel's child, outside any text.
- **A title read once** (`pages/ticket/PagesPanel.tsx`, `components/PageCard.tsx`): a page with no still was read with its title twice, the placeholder's and then the name's. The placeholder is now `aria-hidden`, so a withdrawn or redacted card's placeholder ("Withdrawn") is not read twice either.
- The viewer's line about the network, and the wording that goes with it, stay as they are until the owner's coming decision.

### Pictures

`pair-card-viewer` at 1280 and 390 (hotfix-73-work/shots, INDEX.md): the viewer opened from the card in Step 1's details, before the fold (618765d0's UI) and folded, with nothing outlined. The list's viewer pictures (`fid-viewer`, `fid-viewer2`, `decision-viewer`, `1280-built-full`) do not change: Built was redrawn and they show the same viewer.

### Checks

| Check | Result | Red run |
|---|---|---|
| Vitest, `MarkdownPages` and `PagesPanel` | 12 pass at fc7cce85 | the fold's tests before the source changed (618765d0's `PageCard.tsx` and `PagesPanel.tsx`): 3 failed (the dialog inside the Markdown root; the title read twice in a card and in the list's row), in the fold's own run, not kept as a log |
| Typecheck (`npm run typecheck`) | clean at fc7cce85 | |
| Vitest, all (`--maxWorkers=2`) | 177 files, 1628 tests pass at fc7cce85 | |
| `npm run build` and check-bundle | built, passes, at fc7cce85 | |
| Playwright spec 210, desktop and phone | 4 pass at fc7cce85 | on 618765d0's UI in its own binary: 4 failed. Test 2 at the step card's viewer against the list's (1280: in the text, the title 17px/750/24px with margins 20 and 8, the caption's margin 12, the head 127 for 89; phone: weight 750, margins 20 and 8, the head 77 for 60); test 1 at the row with no still, its title read three times where twice is right (once as text, once in Open's name) |
| Playwright specs 210, 165, 154 and 77, desktop and phone | 31 pass at fc7cce85 | |

Logs in hotfix-73-work/fold: redA.log (spec 210's red run and the pictures before the fold), greenB.log (every check after).

### Commits

| Commit | What |
|---|---|
| fc7cce85 | A card's viewer opens on the document's body, outside the text; a page's placeholder is `aria-hidden`; Vitest for both (`MarkdownPages`, `PagesPanel`); spec 210 compares a card's viewer with the list's, and reads the row with no still |
| (fold) | This record's Fold section, and the change's lines brought to the fold |

## Fold (R404)

The owner answered BAT-D96 with A (R404): a page's script runs, the viewer says what it can do, and pages open only on a server reached over https or on the server's own computer. Batch 36a's newer commits (to b4e2f7f6: the fold check's record text and servePage's comment) were merged first, at cd70b2e4.

- **The warning notice** (`components/PageViewer.tsx`, `lib/interactivePages.ts`): the line under the viewer's header is the kit's `Alert`, tone warning, with its warning icon, `role="none"` (a notice that is part of the viewer from the start), across the stage above the frame with no margin of its own: "Runs apart from your Baton session. Don't type passwords or secrets here: a page's script can send what you type to the internet." It shows while the page opens and runs; where no frame is shown (a page gone, or refused) there is no notice.
- **Pages open only over https or on loopback** (`internal/attach/pages.go` pagesOpen and pageLink; guard `page_secure_origin`): `attachment.page_link` gives a link only where public_url is https, or plain HTTP on a loopback host (localhost, 127.0.0.0/8, ::1: attach's `loopbackHost`, config's `IsLoopbackHost` rule, which the web session's cookie name follows), where a browser sends `Sec-Fetch-Dest`. Elsewhere it answers the new `403 pages_need_https`, after the ticket, the row, its liveness and its kind are checked: detail "Interactive pages open only on a server reached over https, or on the server's own computer.", fix "Download the page instead. For pages to open here, the server's operator serves Baton over https, with an https public_url; it is http://…", and who_can the server's operators (every 403 names who can). Attaching a page and `attachment.content` work on every server.
- **The viewer shows those words** in place of the frame (`page-failed`), the detail then the fix; Download still works; the ticket's lists are not read again, as the page is not gone.
- **What is true now, everywhere it was said a page reaches no network:** `internal/attach/pages.go` (the package comment, pagePolicy and servePage: on plain HTTP other than loopback page_link gives no link), `internal/api/register.go`'s summary (so `api/openapi.json` and `web/src/api/schema.d.ts`), the API reference's `attachment.page_link` row and a row for the code in appendix B, `baton attach --help` (a page loads only its own files; its script can still reach the internet through WebRTC, so Baton tells people not to type passwords or secrets into it), the CLI's outside-address warning ("FILE names URL: a page loads only its own files, so it will not load; copy the file into the folder"), spec 209's header, and the change's lines of this record and 36a's. The README says nothing of pages.

### Pictures

`fid-notice` at 1280 and 390 (hotfix-73-work/shots, INDEX.md, "The fold of R404"): the decision's drawn option A beside Built, the notice outlined. They match: the same notice, place, icon and wrapping (three lines on a phone). Every other Built picture was redrawn at 714e3b39 and shows the notice; `decision-viewer`, which BAT-D96 was raised with, is kept as it was.

### Checks

| Check | Result | Red run |
|---|---|---|
| Go, `TestPageLinkOrigins` (https, loopback, plain HTTP on a LAN), SQLite and PostgreSQL | pass at cc198afb | on a copy of the tree with the test and the code but pageLink unchanged (cd70b2e4's): the LAN case got 200 and a link on both engines; https and loopback passed (fold2/red-go.log) |
| gofmt, `go vet` (attach, api, problem, cli) | clean | |
| `scripts/gen-api.sh`, `scripts/check-api-drift.sh` | regenerated; no drift, 182 operations with a row each | |
| `go test` attach, api, problem and cli whole, both engines (`scripts/with-postgres.sh`) | pass at cc198afb (attach and problem rerun after the refusal gained who_can and the codes count became 107) | the first run failed: the 403 carried no who_can, and the codes count was 106 (fold2/go1.log) |
| guard-check, attach, api and cli, both engines | 129 cases in 3 packages, every case as expected; `page_secure_origin` fails `TestPageLinkOrigins` on both | |
| Vitest, `PagesPanel` | 8 pass at 714e3b39 | on cd70b2e4's `PageViewer`: 2 failed (no notice; the refusal shown as "The page could not be opened: … Close it and open it again.") (fold2/red-vitest.log) |
| Typecheck (`npm run typecheck`) | clean at 714e3b39 | |
| Vitest, all (`--maxWorkers=2`) | 177 files, 1629 tests pass at 714e3b39 | |
| `npm run build` and check-bundle | built, passes, at 714e3b39 | |
| Playwright spec 210, desktop and phone | 4 pass at 714e3b39 | on fc7cce85's UI in its own binary: 2 failed, test 1 on desktop and phone at the notice (fold2/web1.log) |
| Playwright specs 210, 209, 165, 154 and 77, `--project=desktop --project=phone` | 32 pass at 714e3b39 | |

Logs in hotfix-73-work/fold2.

### Commits

| Commit | What |
|---|---|
| cd70b2e4 | Batch 36a merged to b4e2f7f6 |
| cc198afb | `pages_need_https`, page_link's refusal and its guard, `TestPageLinkOrigins`; the server's, API's and CLI's words; openapi.json, schema.d.ts and the API reference |
| 714e3b39 | The viewer's warning notice, the refusal's words in place of the frame; Vitest (`PagesPanel`), spec 210's notice on desktop and phone, spec 209's header |
| (fold) | This Fold section, the change's lines of this record and 36a's, and 36a's R404 line |

## Fold (candidate-37 check)

candidate-37's full check (checkall37 run1, its race step) failed three tests. This fold fixes two and classifies the third. No page behaves differently.

**Premise, checked at 89448464.**
- The import graph (`internal/app/importgraph_test.go`) lets attach import neither config nor httpapi. attach imported httpapi for `SetPages` (`internal/attach/attach.go:162`) and `PagesPrefix` (`internal/attach/pages.go:184,195,247`), and config for `IsLoopbackHost` (`pages.go:55`). attach's tests import config only for `apitest.WithConfig`, in the external test package, which the graph does not read.
- `attachment.page_link` is on the floor (`internal/api/register.go:807-809`: web session, viewer, no scope, `Floor`), and `internal/auth/testdata/floor.json` did not list it (70 rows). R402 has page_link for a person's web session.
- `TestRuleStatementPastTimeOutIsBusy/postgres` (`internal/core/stages_test.go:962-981`) failed once in that run, under the full check's load beside other sessions' runs: the write answered a retryable 503 busy, but the late rule's statement never ran (its text logged empty), so no warning was logged and the sample was empty.

**Dispositions.**
1. **The import graph: fixed at 82b5de19.** `api.PagesPrefix` is the one prefix, in a package both attach and httpapi may import; httpapi's own constant is gone. `deps.Deps` has a `Pages` slot, which attach's Provide fills with its page handler, as auth's fills the identifier; httpapi's pages layer serves `/pages/` through it, and answers 404 while it is nil, as before. `httpapi.SetPages` and its handler pointer are gone. attach keeps its own `loopbackHost`, config's rule, as auth and httpapi each keep theirs.
2. **The floor: fixed at 22a15c85.** floor.json pins `attachment.page_link` (web_session, viewer, none): 71 operations on the floor, 71 in the file.
3. **Load-sensitive, not changed.** Alone, with `-race`, three runs each on a fresh PostgreSQL cluster (`scripts/with-postgres.sh`, load average 3.1 to 3.8): 3 of 3 pass, PostgreSQL in 17.2 s, 9.1 s and 10.9 s, each logging the rule's statement and its warnings. In run1 the rule's statement logged empty and no warning was logged, which reads as the write's deadline passing before the rule's own statement began: a busy answer by another path than the one the test pins.

### Checks

| Check | Result | Red run |
|---|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l` | clean at 22a15c85 | |
| `TestImportGraph` | pass at 22a15c85, 64 packages | at 89448464 (run1): "internal/attach imports config", "internal/attach imports httpapi" |
| `TestFloorPinned` | pass at 22a15c85, 71 operations (floor.json: 71) | at 89448464 (run1): page_link on the floor but not in floor.json, 71 against 70 |
| `go test` app, auth, httpapi, deps (no test files) and tools/namescan, SQLite | pass at 22a15c85 | |
| `go test` attach, SQLite and PostgreSQL | pass at 22a15c85 | |
| `TestRuleStatementPastTimeOutIsBusy` alone, `-race`, both engines, three runs | 3 of 3 pass at 22a15c85 | run1, under load: the PostgreSQL case failed once |
| Playwright 210-pages, 209-page-sandbox and 56-approve-pages, `--project=desktop --project=phone`, one worker, SQLite | 6 pass at 22a15c85 | |

Logs in candidate-work/checkall37/fold1 (go1.log, pins.log, f3.log, e2e1.log); run1's is checkall37/run1/check-all.log.

### Commits

| Commit | What |
|---|---|
| 82b5de19 | The page handler through deps' Pages, the prefix in api, attach's own loopback check: attach imports neither config nor httpapi |
| 22a15c85 | `attachment.page_link` pinned on the floor |
| (fold) | This Fold section, and the R404 fold's line naming the loopback rule |

## Install

Installed with hotfix-batches 36b, 37a and 37b (candidate-37) as ee2c221a at 2026-11-13 08:01: the full check passed at 919d8780 and 64576057 (candidate-37 runs 2 to 2e: race tests on both engines, the API suite, fuzz, the guard check with 2,177 lines, 1,279 browser tests on SQLite and 1,274 on PostgreSQL, the screens, 21 demos, the soak on each engine and the names check). Run 1 found the pages' imports outside the fixed graph and page_link not pinned on the floor, both folded at 82b5de19 and 22a15c85. Three kinds of load failure each passed alone: a validation time bound, the upgrade test's instance lock, and three browser timeouts. e2e 210 aged its world with SQLite's client alone and was fixed at 64576057 to run on PostgreSQL too. Rehearsed on a copy of live data (migration 11600 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
