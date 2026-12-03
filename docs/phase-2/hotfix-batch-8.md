# Hotfix batch 8: Approve to Next, needs.get and pictures, faster; the picture viewer's Full screen and new tab (BAT-57, BAT-58)

The work log of hotfix-batch-8, which builds R212 for every operator's Baton (R147). It starts from phase-2-build at 550d446a.

## Premise

Checked on 3 Nov 2026 against the tree at 550d446a. Every finding R212 builds on holds.

**The review step after Approve (R212 items 1 and 2).**
- `web/src/components/ReviewStep.tsx:137–142`: the step's body becomes `ReviewDoneBody` only once the move is made (`done`).
- `ReviewStep.tsx:502`: `ReviewDoneBody` calls `useNextApproval`. `:521–522`: a skeleton shows until its read ends.
- `ReviewStep.tsx:578`: `useNextApproval` calls `useOpenOrder` (`:601–615`). The step's "open order" is therefore read after the move, not when the step opens. Both hooks call `listApprovals` (`:581`, `:605`) at the same moment, so two identical `GET /v1/needs?section=approve&limit=50` go out together after every Approve. The investigation's waterfall shows the pair.
- `ReviewStep.tsx:581–597`: the effect closes over `order` as it was on its first render (`[]`), and its dependencies leave `order` out. `order.indexOf(open.key)` is always -1, so Next is always `left[0]`, the first approval left, not the one after the ticket just reviewed.
- `ReviewStep.tsx:631–636`: with a workspace filter, the read of every workspace's approvals (for "N wait elsewhere") starts only after the filtered read ends.
- `ReviewStep.tsx:625–627`: from the board, the whole board is read first, then every workspace's approvals.
- `web/src/components/MoveFlow.tsx:122`: the move's POST. `:130` sets the step to its done state; `:132` invalidates every needs read, so the app bar's `fields=counts` read also goes out after Approve.
- `web/src/pages/Ticket.tsx:257–262`: Next goes to the next ticket's page with `?review`. The step opens there only once that ticket and its workspace's workflow are read. `App.tsx:66` and `Ticket.tsx:73` key the page by ticket, so the step mounts afresh for each ticket. Next therefore waits on a cold `GET /v1/tickets/{key}?full=true&view=current`, the read `useTicket` caches under `ticket.get:<key>` (`api/queries.ts:13`, `:126–130`).
- `web/src/api/useApi.ts`: the read cache has `refetch`, `invalidate` and `mutate`, and no way to start a read before a page mounts it.

**What the open order was designed to do.**
- `docs/phase-2/slice-2c-plan.md:302`: after the move, *Next* follows the list the person came from: Needs me's *Approve*, `/decide`'s tab with its filters, or, from the board, its cards that wait for the viewer's approval, in the board's order (DC-G2).
- `slice-2c-plan.md:278`: the Approve source's order is by time across workspaces, and *Next* follows it.
- `slice-2c-results.md:63`: the design pages were corrected so that the ticket after PA-9 in the Approve list is what Next offers. `slice-2c-results.md:152` (DC-G2) covers the board's order. `docs/design/blend/needs.md:67`, `needs-phone.html:145` and `ticket-2c.html:542` describe the same behaviour.
- `useOpenOrder` came in with slice 2c's B2 (28d7e855). Its comment (`ReviewStep.tsx:570–575`) gives the rule. Next is the first approval left that came after the reviewed ticket, in the list's order as it stood when the step opened. When there is none, it is the first left. The snapshot is taken at open because the reviewed ticket leaves the list once it is approved, and its place could not be found in a list read afterwards.

**needs.get (R212 item 3).**
- `internal/needs/get.go:93–97`: every human's read runs `checkRows`, every Check and FYI source, before the `fields=counts` return at `:117`. The counts need only how many Check and FYI rows there are (`:106`).
- `internal/needs/get.go:318–393` (`checkRows`): decision, wait, item, ticket (R106), security and grant sources.
- `internal/decision/needs.go:331–376` (`checkEvents`): one query reads the workspace's decision events since the Check window opened. Its plan, from the investigation, is `SEARCH event USING INDEX (workspace_id=?)`. Then `byID` (`:352–366`, the call at `:357`; `model.go:186–195`) reads each distinct decision, one statement per decision (N+1). In the investigation's CPU profile, `byID` and `checkEvents` take the most samples.
- Per-row reads that only a shown row needs:
  - `internal/ticket/behind.go:317`: one `SELECT number FROM ticket` for each R106 row;
  - `internal/wait/needs.go:265` (`nameTargets`, `:278`, through `owing.go:331` `resolve`): each satisfied wait's target name;
  - `decision/needs.go:317` and `:321` (`checkAnswer`): the answer's words.

**Slow requests (R212 item 4).**
- `internal/httpapi/huma.go:763–792` (`server.handle`) knows the operation (`spec.Name`) and the status of every reply and refusal.
- `internal/deps/deps.go:37–39` gives the server's log. Nothing logs a request's duration today. The server's log holds only its start and stop.
- `internal/api/feed.go:13` and `:74`: `event.read` with `wait` and `event.list` are long-polls. They are held open by design, so the log must leave them out.

**Pictures (R212 item 5).**
- `internal/attach/files.go:471–484` (`fileOut`): every file answer is `private, no-cache` with an ETag of the SHA-256 (`:567`, a thumbnail's `:634`), so every view revalidates. With guard `content_revalidate` off it is `public, max-age=31536000, immutable`.
- `files.go:598–653`: thumbnails of 400 and 800 pixels are stored, not drawn on each request.
- `files.go:542` and `:613`: a redacted or withdrawn file answers 410 before any header is chosen.
- `web/src/lib/attachments.ts:45–56`: the web addresses a thumbnail by ticket and id only, and asks for the 800-pixel one on a 2× screen (`:55`, srcset). `:60` (`THUMBNAIL_PATH`, R38) lists the only addresses a page's image may load.
- `internal/api/attachment.go`:
  - `:86–96` (`AttachmentInfo`, the refs the web draws pictures from) and `AttachmentRow` (`files.go:296–327`, the gallery's row, fitted to `AttachmentRowMax`, 360 bytes, `:46`) carry no SHA-256;
  - `AttachmentView` (`:356`) carries it whole;
  - `AttachmentAck` (`:103–104`) carries its first 12 hexadecimal digits.

**The picture viewer (R212 item 6, BAT-58).**
- `web/src/ui/ImageViewer.tsx:160`: the dialog takes the full-screen layout (`ImageViewer.module.css` `.full`) only on a phone.
- `:249–251`: *Actual size* is a pressed toggle in the viewer's foot.
- `:192–193`: a picture with no preview already links to its file in a new tab with `rel="noopener"`.

## Plan and verification standard

- **Part 1, the web's Approve to Next.**
  - The order is read once, when the step opens (in `useReviewParts`). `ReviewDoneBody` waits for it beside its one read after the move.
  - `listApprovals` runs its two reads side by side.
  - The next ticket's `ticket.get` is started as soon as the move is made, under `useTicket`'s own key.
  - Vitest: count the `section=approve` reads on Approve (2 before, 1 after); a Next-order case; the next ticket's read before Next is pressed. A Playwright waterfall before and after with the investigation's script.
- **Part 2, needs.get.**
  - A read that shows no Check or FYI rows counts them without their per-row reads.
  - The decision check reads its decisions in one query.
  - No migration.
  - Tests: counts unchanged on the seeded fixtures, and a query-count test that fails on 550d446a. Timings on a copy of the live data, before and after.
- **Part 3, the slow-request line.** One line for each request over 500 ms, long-polls left out. A test of a slow handler writing it and a fast one not.
- **Part 4, pictures cached by content.**
  - A `v` query parameter on content and thumbnail.
  - `private, max-age=31536000, immutable` only when `v` names the live file's SHA-256; any other address revalidates as now; 410 once redacted or withdrawn.
  - The refs and rows the web draws from carry the hash while the file is live.
- **Part 5, the viewer.** *Full screen* and *Open in a new tab* beside *Actual size*. Vitest and Playwright cases, and captures in Slate light and Graphite dark at 1280 and 390.
- **Part 6, docs.** The README and the API reference, and the generated API regenerated.

Every behavioural claim ships with a test that is red on 550d446a and green after.

## Parts

### Part 1: the web's Approve to Next (R212 items 1 and 2)

- **Cause.** The open order was read by `useOpenOrder` inside `useNextApproval`, which mounts only after the move: two identical Approve-list reads went out together, and the effect kept the empty first order, so Next was always the first approval left. With a workspace filter or from the board, the second read waited for the first. The next ticket's page started its read only when Next was pressed.
- **Fix.**
  - `ReviewStep.tsx`: `useOpenOrder` now runs in `useReviewParts`, when the step opens, once per ticket it opens on. It reads only the list, keeps the keys as a promise, and passes it to `ReviewDoneBody`.
  - After the move, `useNextApproval` makes one list read and waits for it beside the open order. Next is the first approval left after the reviewed ticket in the open order, else the first left (`nextAfter`, as `slice-2c-plan.md:302` designs).
  - `listApprovals` runs its two reads side by side: the filtered list and every workspace's, or the board and every workspace's.
  - The next ticket's read starts as soon as the move is made. The guess is the ticket after the reviewed one in the open order. When the list read after the move names another, that ticket is read too. `useApi.prefetch` starts a read the cache does not hold. `queries.prefetchTicket` uses `useTicket`'s key and fetcher, so the ticket page mounts on it.
- **Tests** (`web/src/components/ReviewStep.test.tsx`, through the real session and client against a stubbed fetch):
  - one `section=approve` read after Approve. Red on 550d446a: 2 reads.
  - Next follows the open order: PA-3 after PA-2, not PA-1. Red: `Next: PA-1`.
  - the next ticket's read starts while the list read after the move is still held, and is not repeated. Red: no read of PA-3.
  - the true next is read too when the list read differs from the guess (PA-9 arrived). Red: `Next: PA-1`.
- The filtered and board paths' side-by-side reads have no Vitest case; the Playwright waterfall is their evidence.

### Part 2: needs.get (R212 item 3)

- **Cause.** `decision/needs.go` `checkEvents` read each distinct decision by id after the events read (N+1). Every needs.get also ran every Check source's per-row reads, even when the reply holds no Check or FYI row.
- **Fix.**
  - `checkEvents` reads the events and their decisions in one statement (a join on `decision` and `workspace`). A prefixed scan reuses `scanRow`, and each decision is kept once.
  - `needs/get.go`: a read that shows no Check or FYI row (`fields=counts`, or a page of another section) passes `words` false to `checkRows`. `ticket.Check` then skips its `SELECT number` per R106 row, and `wait.Check` skips naming targets. The rows, and so the counts, are the same. Decision's `checkAnswer` makes no query and is unchanged.
  - No migration.
- **Tests.**
  - `internal/decision/needs_count_test.go`, `TestCheckReadsDecisionsOnce`: six answered decisions, and `decision.Check` reads decision rows in one statement and gives the same rows, at least one. Red on 550d446a: 6 statements.
  - `internal/needs/needs_test.go`, `pinCounts`: the whole read, `fields=counts` and the Approve, Check and FYI pages give one set of counts, pinned in `TestCheckSources` (lead) and `TestFyiWaitsSatisfied` (pat). The pinned values were taken from a run on an export of 550d446a. This test is a guard: it is green there too.
  - `internal/item/behind_test.go`: the counts-only read counts the R106 row the Check page shows. Also a guard, green on 550d446a.

### Part 3: slow requests are logged (R212 item 4)

- **Cause.** Nothing logged a request's duration. The server's log held only its start and stop.
- **Fix.**
  - `internal/httpapi/slowlog.go`: `New` wraps the API in `slowLog`, outside every layer. It times each request and keeps the status and content type the reply was sent with.
  - `server.handle` notes the operation and the workspace key its path names: a workspace's key, or the prefix of a ticket's, decision's or proposal's key, kept only when it is key-shaped.
  - A request over 500 ms (`slowAfter`) writes one line to the server's log (`deps.Logger`, else the default): `msg="slow request" op=config.get status=200 ms=201 workspace=PA`. The line holds no id, path or text.
  - Reads that wait by design are left out, decided in httpapi from the request and the answer. The feed's code is unchanged.
    - A `wait` above 0, on an operation whose input declares a `wait` query parameter. A request that leaves `wait` out takes the schema's default: `event.list` defaults to 60, so it waits. The declared parameter is found once per input type, by its `query` tag, in the input or a struct it embeds. A `wait` sent to an operation that declares none does not count.
    - A `text/event-stream` answer.
- **Tests.**
  - `internal/httpapi/slowlog_test.go`, `TestSlowRequestLine`, with the threshold at 80 ms and the stubs of `config.get`, `event.read` and `event.list` sleeping 200 ms:
    - a fast `workspace.get` writes no line;
    - `event.read` with `wait=5` writes none;
    - `event.list` with `wait` left out (its default is 60) answers 200 and writes none;
    - the slow `config.get` writes one line with its operation, status, duration and workspace, and no path or handle.
    - Red with `New` returning the API unwrapped: "a slow request (status 200) wrote 0 lines". A mutant counting no request as waiting fails too: "a read that waits by design wrote …".
  - `internal/httpapi/slowlog_stub_test.go`, `TestSlowLineWaitsByDesign`, with stub operations run through `slowLog`, each sleeping 60 ms against a 20 ms threshold:
    - no line for an operation whose `wait` defaults to 30, with `wait` left out, declared in the input or in a struct it embeds, or with `wait=5`;
    - no line for a stub that answers `text/event-stream`;
    - a line for `wait=0`, for a `wait` the operation does not declare, and for neither.
    - Red, through `go test -overlay` mutants: with the default ignored, "wait left out, its default above 0: wrote a line true, want false" (and `TestSlowRequestLine`'s `event.list` case fails); with the event-stream check removed, "an event stream: wrote a line true, want false".

### Part 4: pictures cached by content (R212 item 5)

- **Cause.** Every file answer was `private, no-cache` with an ETag (`files.go` `fileOut`), so each view of a picture or thumbnail revalidated. The addresses named only the ticket and the id, so no answer could be kept for longer without risking a redacted picture showing from a cache.
- **Fix.**
  - `internal/api/attachment.go`: `attachment.content` and `attachment.thumbnail` take `v`, the first 12 hexadecimal digits of the file's SHA-256, as `AttachmentAck` shows them (`HashPrefix`). `AttachmentInfo` (the refs) and `AttachmentRow` (the gallery's rows) carry `sha256`, the same 12 digits, only while the file is live. A row grows by at most 24 bytes; its 360-byte fit still cuts the filename first.
  - `internal/attach/files.go`: `fileOut` answers `private, max-age=31536000, immutable` only when `v` equals the live file's 12 digits (`namesContent`). Any other address, a missing `v`, a stale one or the whole hash, revalidates as before. A redacted or withdrawn file answers 410 before any header is chosen, as before.
  - `internal/core/refs.go`: `AttachmentInfos` reads the blob's hash in its one statement and sets it for a ready, pending or no-preview file.
  - Guard `content_revalidate` keeps its meaning: off, every answer is `public, max-age=31536000, immutable`.
  - The web (`web/src/lib/attachments.ts`): `thumbnailPath`, `thumbnailSrcset` and `contentPath` take the hash and add `v` when it is 12 hexadecimal digits; `pictureOf`, `AttachmentRef`, `CiteAttachment` and `Gallery` pass the ref's or row's hash. `THUMBNAIL_PATH` (R38) admits `?v=` and `?size=800&v=` and nothing else. The 800-pixel thumbnails on a 2× screen stay (ruling 6).
  - The generated API (`api/openapi.json`, `web/src/api/schema.d.ts`) is regenerated.
- **Tests.**
  - `internal/attach/cache_test.go`, `TestCachedByContent`: the content and both thumbnails at the current hash answer the long `Cache-Control`; no hash, another file's hash, a stale hash and the whole hash answer `private, no-cache`; the row (`state=all`) and the ref carry the hash while live and none once redacted or withdrawn; the redacted and the withdrawn picture answer 410 at their old address. Red through four `-overlay` mutants: `fileOut` ignoring the match ("content at its hash: Cache-Control "private, no-cache""), `namesContent` ignoring `v` ("content with no hash: … immutable"), the row's hash set when not live ("a withdrawn picture's row is withdrawn with hash …"), and the ref's hash set when redacted ("… its ref "90091e18af86", want none").
  - `web/src/lib/attachments.test.ts`: the addresses with and without the hash, a hash that is not 12 hexadecimal digits left out, `THUMBNAIL_PATH` with `v`, and `pictureOf` for a live and a redacted ref. Red on the old module: 2 of 13 failed.
  - `web/e2e/112-decision-viewer.spec.ts` (with part 5): the viewer's picture is at `/content?v=…` and answers the long `Cache-Control` in the browser.

### Part 5: the picture viewer's Full screen and Open in a new tab (R212 item 6, BAT-58)

- **Fix** (`web/src/ui/ImageViewer.tsx`, `ImageViewer.module.css`):
  - *Full screen*, beside *Actual size*, on a desktop only, pressed or not (`aria-pressed`). Pressed, the dialog takes `.full`, the class a phone's viewer has, and the layout a phone's: the window filled, Previous, Compare and Next under the picture, its caption under it, and no detail line. The one close stays ×. It holds while stepping, and Esc closes as before.
  - *Open in a new tab*: a link to the picture's file (its `href`, else what the viewer shows), `target="_blank"` and `rel="noopener"`, styled as the viewer's other links. Both are secondary; the viewer still has no primary action (R92).
- **Tests.**
  - `web/src/ui/Pictures.test.tsx`: Full screen beside Actual size, the `.full` class and a phone's layout when pressed, kept while stepping, Esc (`cancel`) closing at the picture showing; Open in a new tab's address, target and rel, following the picture. Red on the old viewer: both new cases failed.
  - `web/e2e/112-decision-viewer.spec.ts`: on a decision, Full screen makes the dialog 1280 × 800 at 0, 0; the link opens a tab at the picture's address with no `window.opener`; Esc closes.

## Timings

On two copies of the live data (SQLite), one served by 550d446a's binary and one by the branch's (8133f3bf), side by side at a load of about 4, with the investigation's scripts: `perf.py` (each read 10 times; median wall ms and the server's CPU ms per request), `ui.cjs` (Chromium at 2×, five Approves from the review step, then a decision with 12 pictures visited twice) and `chain.py` (three Approves replayed with the old web's requests). Eight approvals were staged with `move.py`.

| Read | Before | After |
|---|---|---|
| needs.get counts (the app bar): median / CPU ms | 20.4 / 23 | 14.8 / 15 |
| needs.get whole (Needs me) | 20.6 / 25 | 15.1 / 17 |
| needs.get, the Approve page | 20.8 / 25 | 14.1 / 17 |
| needs.get counts, eight approvals staged | 20.7 / 25 | 15.2 / 16 |
| needs.get, the Approve page, eight staged | 20.5 / 24 | 15.3 / 18 |
| The board, a ticket, its history | 4.8, 0.9, 2.2 | 4.5, 0.9, 2.2 (unchanged) |
| Browser: Approve to Next shown, five Approves (ms) | 206, 198, 202, 84, 208 | 94, 203, 95, 93, 93 |
| Browser: Next to the next ticket's step ready (ms) | 94, 89, 54, 95, 86 | 50, 43, 44, 46, 45 |
| Browser: Approve-list reads after one Approve | 2, side by side | 1; the next ticket's read starts with it |
| Browser: the decision's second visit | 51 ms; 9 thumbnails revalidated (304) | 38 ms; 9 thumbnails from the browser's cache, no body sent |
| Replayed chain (the old web's requests): next shown (ms) | 52.5, 56.7, 54.2 | 37.6, 37.8, 38.8 |

The counts' and pages' bytes are the same before and after. No request was over 500 ms, so neither server wrote a slow-request line.

## Checks

At the head (b944dc17), one group at a time, each gated on the machine's load. "Both engines" is a run through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, where every `testenv.ForEach` test runs on SQLite and PostgreSQL.

- `go build ./...`, `go vet ./...`: clean. `gofmt -l cmd internal tools`: none.
- `go test`, both engines, all `ok`:
  - at the head: `internal/httpapi` (147 s), `internal/needs` (53 s), `internal/wait` (132 s);
  - at part 4's code, the last Go change: `internal/attach` (157 s), `internal/core` (228 s), `internal/api` (21 s), `internal/apitest` (165 s), `internal/entry` (92 s), `internal/decision` (149 s), `internal/item` (34 s), `internal/ticket` (196 s).
  - `internal/decision` alone on PostgreSQL first, for part 2's join (96 s).
- `go test ./tools/namescan/`: ok.
- `scripts/check-api-drift.sh`: no drift.
- The web: `npm run typecheck` clean; Vitest with `--maxWorkers=2`, 89 files, 810 tests passed; `npm run build`; `npm run guard-check`, 150 cases as expected.
- Playwright, `e2e/112-decision-viewer.spec.ts` with `--workers=2` on the head's binary: 4 passed. Its new case fails on 550d446a's binary (Full screen is not there: the click times out).

## Captures

The viewer on a decision, before (550d446a) and after (8133f3bf), in Slate light and Graphite dark at 1280 × 800 and 390 × 844, as the person the decision asks sees it: the decision's pictures, the viewer, then the next picture (after, on a desktop, with Full screen pressed). They are in the lane's `shots/` folder, with `INDEX.md` saying what each shows and `pairs/` setting each before beside its after. Every picture was read.

- After, the desktop viewer's tools read Actual size, Full screen, Open in a new tab, Background; a phone's read Actual size, Open in a new tab, Background.
- Full screen fills the window with a phone's layout. At 1280 × 800 the picture is a little smaller than in the dialog, since Previous, Compare and Next take a row of their own; the dialog is capped at 1100 × 820, so on a larger window Full screen shows it larger.
- The first capture showed the title flush with the window's edge in Full screen, with no Back before it; 8133f3bf insets it as the foot.

## R90 triage

Every check above passed. The failures met on the way, and their causes:

- `TestSlowLineWaitsByDesign`'s first run: the test matched `slow request op=`, but the text handler quotes the message (`msg="slow request" op=`). A test fault, fixed in the test.
- `TestCachedByContent`'s first run: a ref still carried its hash after the redaction, because the test decoded the second read into the first read's struct, and `encoding/json` keeps a field the second answer leaves out. A test fault, fixed with a fresh struct. A later version that listed only live rows let the row mutant pass; the test now lists `state=all`, and the mutant fails.
- The first capture pass timed out waiting for the network to go idle, which the page's long poll never lets happen. The capture script now waits for the card's pictures.
- One group (`internal/decision`, `internal/item`) was skipped when the load gate gave up after 9 minutes of other work on the machine; it was run again, green.
- A shell fault (zsh does not split an unquoted variable) failed the first grouped run at setup; rerun with the words split.

None is a product fault.

## Commits

| Commit | What |
|---|---|
| 200245ad | The record and its premise note |
| 808e395e | Part 1: one Approve-list read per Approve, the open order, the next ticket read early |
| 6d8baa47 | Part 2: the decision check in one statement; counts without the rows' words |
| 2ea56bb1 | The record: parts 1 and 2 |
| 48d05f26 | Part 3: the slow-request line |
| abdd43ac, f323989a | The record: part 3; gofmt of the test harness's imports |
| 6ffd3020 | Part 3: a `wait` left out takes the operation's schema default; stub tests of it and of the event-stream exclusion |
| 5df34128 | Part 4: pictures addressed and cached by content |
| 71528afc | Part 5: Full screen and Open in a new tab |
| f7ff5ae2 | Part 6: the README and the API reference |
| 8133f3bf | Part 5: the Full screen title's inset |

## Review round 1

On 3 Nov 2026, at ec1e7d04; phase-2-build had not moved from 550d446a.

**Checks at the head (ec1e7d04),** each gated on the machine's load:
- Go, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), every package (57) in six groups with `-p 4`: all `ok`; 3302 tests passed, none failed, 3 skipped (`TestRuntimeRoleCannotEditEvents` on SQLite, `TestRecordedPages` and `TestWriteOpenAPI`, which skip without their inputs).
- The web: typecheck clean; Vitest with `--maxWorkers=2`, 89 files, 810 passed; `npm run build`; guard-check, 150 cases as expected.
- Playwright on the head's binary, desktop and phone, `--workers=2`: 112, 20-review and p17-review-fixes, 16 passed (112's four cases are desktop only, as tagged); the review step's specs (05, 47, 48, 49, 56, p25, p26), 74 passed.
- The attachment specs, which the lane did not run: 76 (both cases, desktop and phone) and 78 failed at the head. They expected a picture's address without `v`.
- The lane's record reconciles with these: its Vitest and guard counts match, and no test was disabled on the branch (no new skip, only or fixme).

**Mutants,** each restored and proved with `cmp` against the commit (Go through `go test -overlay`, the tree untouched):

| Mutant | Killed by |
|---|---|
| `namesContent` accepts any `v` of 12 digits or more that starts the hash | `TestCachedByContent`, "content at the whole hash" |
| `namesContent` compares without case (`EqualFold`) | Survived; `TestCachedByContent` now has a `v` in capitals and an empty `v` (67a3f4fd), and fails on it |
| needs.get's `words` inverted | `TestFyiWaitsSatisfied` (a satisfied wait's row lost its target) and `TestBehindReasons` |
| `nextAfter` returns the first approval left | `ReviewStep.test.tsx`: three of its four cases |
| `waits` counts `wait=0` as waiting | `TestSlowLineWaitsByDesign`, "wait=0: wrote a line false, want true" |

**Applied:**
- 67a3f4fd: the cache test's capitals and empty `v`.
- 4285a2a4: e2e 76 and 78 expect each picture at its content's address.
- 187c74ef: a desktop's Full screen keeps the desktop's layout, edge to edge: the header, the stage's side arrows and the compact foot, at 100vw by 100dvh. A phone keeps its layout. The picture is drawn larger than in the dialog: at 1280 × 800, 868 × 543 against 788 × 493 (720 × 451 before this change); at 1920 × 1080, 1282 × 802 against 896 × 561. e2e 112 pins both sizes. It was red on ec1e7d04's binary: "drawn 720,451 in Full screen, 788,493 in the dialog". `Pictures.test.tsx` checks the layout and was red on the old viewer.
- 2ea6b83a: the Gallery viewer's note no longer has its own Open the file, which opened the same address as the tools' Open in a new tab. The viewer offers the file once. e2e 77 counts one link and was red on ec1e7d04's binary, with 2 links.
- e36a2e0b: the Gallery viewer's note is a fragment again, since where a picture is used can be a link: as a template string it read "· [object Object]". Red with e2e 77 citing the picture, on that text; green with the fragment.
- After them: typecheck clean; Vitest 89 files, 810 passed; guard-check 150. Playwright 76, 77, 78, 79, 81, p36 and 112, desktop and phone, on a binary of the branch: 42 passed. `TestCachedByContent` passed on both engines.

## Review round 1 fold

On 3 Nov 2026, from e36a2e0b, under R213. The coordinator accepted every item the review applied (67a3f4fd, 4285a2a4, 187c74ef, 2ea6b83a, e36a2e0b).

**Items:**
- **phase-2-build merged** (e7b7809b, at 624ca60a): R213 and the Ask and Add-agent design pages, all documents. Nothing to resolve; `scripts/check-api-drift.sh`: none.
- **A failed prefetch is not kept** (R213, d436e820). `useApi.prefetch` drops a read it started when that read fails and no page shows it, so Next's page reads the ticket again and never draws the prefetch's error. A page that opened while the prefetch was under way shows its error, as its own read's, and its Retry reads again. `web/src/api/useApi.test.tsx`, through the real client and `prefetchTicket`/`useTicket` against a stubbed fetch:
  - a prefetch that fails, then the page: two reads, and the page draws loading, then the ticket. Red at 624ca60a: the page drew `['error', 'error', 'Title of PA-3']`.
  - a page open while the prefetch fails shows the error, and Retry reads the ticket. Green at 624ca60a; red on a mutant that drops the read while a page shows it (Retry read nothing: 1 read, want 2).
- **The README** (4d86346a), under files served from Baton's own origin: a picture a browser showed before its redaction stays in that browser's own cache at its old address; the server never serves that address again, and no page loaded after the redaction names it.
- **The review section names e36a2e0b** (55b9cdab).

**Checks at the head (55b9cdab; this section's commit is text only),** each gated on the machine's load:
- `go build ./...`, `go vet ./...`: clean; `gofmt -l`: none.
- Go, both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`), attach, needs, decision, httpapi and api: all `ok`; 425 tests passed (124 SQLite and 124 PostgreSQL subtests among them), none failed, none skipped.
- The web: typecheck clean; Vitest with `--maxWorkers=2`, 90 files, 812 passed; `npm run build`; guard-check, 150 cases as expected.
- `go test ./tools/namescan/`: ok.
- Playwright, the whole suite, desktop and phone, `--workers=2`, on a binary built at the head with its UI: 654 tests, 605 passed (341 desktop, 264 phone), none failed, 49 skipped (22 desktop, 27 phone). The skips are the specs' own: 48 captures that run only with `BATON_SCREENS` (68, 69, 70, 72, 75, 84), and 68's problems list on a phone, which 70 covers. No failure, so no R90 triage.

**Commits:**

| Commit | What |
|---|---|
| 624ca60a | Merge of phase-2-build (e7b7809b) |
| d436e820 | A failed prefetch is not kept, with its two cases |
| 4d86346a | The README on a picture cached before its redaction |
| 55b9cdab | The review section names e36a2e0b |
