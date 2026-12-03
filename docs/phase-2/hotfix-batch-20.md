# Hotfix batch 20: slice 3's follow-ups (BAT-95, BAT-96, BAT-97, BAT-98, BAT-100, BAT-104, BAT-105, BAT-106)

Product-wide (R147): every operator's server, API reference and screens.

Premise recorded Sat  7 Nov 2026 22:06:32 GMT, on arcs' checked head (4cd44aa7) with phase-2-build's R305 to R307 merged (documentation only).

## Premise

Each card's claim, checked against the code before any change. Line numbers are the base's.

### BAT-95: a problem a handler builds is never counted

- `internal/core/execute.go:112`, `Engine.internal`, and `internal/core/write.go:217`, `runWrite`'s tail, count an internal error (`Stats.Internal`) from a raw error, then return `problem.Internal`. `internal/core/read.go:309`, `readErr`, counts a read's raw error through `Engine.internal`.
- A handler that returns a problem it built itself passes through untouched: `runWrite` returns any refusal as it is (`write.go:187-193`), and so does `readErr` (`read.go:292`). So `problem.Internal(...)` from a handler, or an internal violation a Rules phase adds (`internal/link/handlers.go:182`, `:190`, `:203`, `:214`, `:222`), answers 500 with the count at 0.
- Every refusal of every operation, a batch's items and the batch itself included, passes `Engine.checkDeclared` (`execute.go:79`, `execute.go:103`, `batch.go:29`): the one place every problem is answered.
- Plan: count an internal problem there, once. A problem core counted where it was made is marked counted (`problem.Problem.MarkCounted`), so it is not counted twice. Standard: a core test on both engines, red before the change.

### BAT-96: a PostgreSQL read past its deadline closes its connection

- `internal/core/read.go:56` begins a read's transaction on `rctx`, the read limit's context. database/sql watches that context and, when it ends with the transaction open, rolls the transaction back itself; pgx's `database/sql` adapter rolls back on the context the transaction began on (`stdlib/sql.go:928` in pgx v5.11.0), which has ended, so the rollback fails and pgx closes the connection (`tx.go:225-229`).
- Plan: begin the transaction on a context that ends a short slack after the read limit, and run the read's statements on `rctx` as before. A read that ends past its limit rolls back on a live context and its connection goes back to the pool. Standard: a PostgreSQL test that reads the backend's process id before and after a late read on a pool of one connection, red before the change.

### BAT-105: the FYI row of a hand-off has no words

- `internal/entry/replies.go:67` and `:146` select an entry's body, not its fields, and `ownFirst` returns the body. A hand-off's words are its fields (`stopped_at`, `next`, `work`), and its body is usually empty, so the row's `what` is empty and `web/src/pages/needs/rows.tsx:818-820` shows "impl-2's hand-off:" and nothing after it.
- The ticket's entry rows already show a hand-off as its `stopped_at` (`internal/entry/fit.go:68`, `excerptOf`).
- Plan: read the fields too, and give a hand-off's row its `stopped_at`, then its `next` as the budget allows. Standard: an entry test on both engines, red before the change.

### BAT-100: the API reference lacks operations and describes imports

- `docs/phase-1/api-reference.md`, section A2, has a row for 74 of the registry's 156 operations (`api/openapi.json`); 82 have none, and 42 of those are named nowhere in the file.
- The file describes importers the server does not have: `import.apply`, its tool, its rate-limit bucket, its CLI commands, its event `import.applied`, the `import_read_only` flag and the `import_source` table (lines 233, 247, 265, 294, 311, 368, 637, 659, 704). No migration creates `import_source` or `import_read_only`. `entry.imported_from` is a real, reserved column (`internal/store/migrations/05000_summary_entry.sql:66`), so it stays.
- Plan: add a row for each of the 82 from the registry, remove the import mentions from sections A, B and E, and add a Go test that compares A2's operations with `api/openapi.json` both ways. Standard: the test, red before the rows.

### BAT-97, BAT-98, BAT-104, BAT-106: the screens

Line numbers are 5330592b's.

- **BAT-106, the board.** `Board.tsx:610` scrolls the last ticket's card to the window's centre when a phone opens the board on that ticket's state (R2-77), so a card far down the state opens the board scrolled, New ticket clipped. The card's goal, every page opens at its top, supersedes that scroll; R2-77's choice of the state's tab (`phoneState` from `lastState`, line 452) stays. Plan: drop the scroll. Standard: spec 160 on the phone, after opening the last of eight tickets in ready, the window and every element in the page scrolled 0 and New ticket's top on screen, red before the change.
- **BAT-106, the + button.** `quickRight` (`QuickActions.tsx:49`) stands the 56-pixel button beside the page's cards when the room right of them is at least 88 pixels (the button and 16 on each side), and otherwise 16 pixels from the window's edge (12 on a phone, `QuickActions.module.css`). At 1280 a 1,240 frame spans 20 to 1260 and its cards end at 1228, so the room is 52 and the button, at 1208 to 1264, covers the cards' right 20 pixels: the side column's edge on the Arcs pages, and the end of "1 · at least 1" in an arc's Agents on this arc (arcs' approval pictures arcs-01 and arcs-42). At 390 it spans 322 to 378 inside a content column of 16 to 374, over whatever sits at the window's foot on the right, such as Needs me's "Acknowledge these 2" (`Needs.tsx:555`). No place for a 56-pixel button fixed at the window's foot keeps it off every control at either width, so "never covers a control" needs a choice beyond the one rule: the content keeps the button's column free where there is no room beside the cards (as `Layout.module.css` already keeps its height free under the last row: 88 pixels of width at 1280, about 80 at 390), or the button leaves the content (a bar at the foot). Not changed: R308 makes the button's place the owner's choice, raised as a decision with pictures at 1280 and 390, outside this batch.
- **BAT-97.** `Needs.tsx:240` and `:248` give Needs me `width={1000}`, after 2c's `docs/design/blend/needs.html`, whose line 21 sets `.page.narrow { max-width: 1000px; }`. Slice 3's Needs me page, `needs-3.html` (`3.md`, "needs-3.html: Needs me's Review and Check rows"), and `replies-needs.html` draw it on the blend's `.page.narrow`, 1,240 (`blend.css:743`). The newer pages are the layout spec, so the 1000 is an older design's. But at 1280 a 1,240 frame leaves 52 pixels beside the cards, under the + button's 88, so the button falls back to the window's edge and covers Needs me's right 20 pixels, where its row actions are; the 1,000 frame leaves a gap of about 172 and keeps the button beside the cards (spec 130's 1280 test). Held by R308 until the owner chooses where the button goes when there is no room beside the content.
- **BAT-98.** `CardView.tsx:205`'s Not moved mark is a `Badge` (`ui/Badge.module.css`: one line, 22 pixels high, `max-width: 100%`), so its words run past a narrow card; `board-3.html:173` and `:310` draw it the same way, on `blend.css`'s one-line `.badge`. Measured at 1280 (spec 161, before): the card (`Board.module.css`'s `.card`, a grid with one implicit column) takes its children's one-line widths, so the 204-pixel badge spans 525 to 729 in a content box of 525 to 713, and the holder line's lease, 667 to 729, goes with it. `.badge`'s `max-width: 100%` cannot hold, since the column grows to it. Standard: spec 161, the badge and the lease inside the card's content box with their words whole, at 1024, 1280 and 1440 and at 390.
- **BAT-104, Break claim.** `HoldLine.tsx:93` gives Break claim… `variant="danger"`, an outlined button (edge and surface); `ticket-3.html:120` draws it `btn sm ghost danger`: no edge or fill, red words (`blend.css:354` to `:357`). Standard: spec 106, its computed edge and fill transparent and its words `--danger`, red before.
- **BAT-104, the View select.** `SavedViews.tsx:31` builds "View: <name>" but gives it only to the select's `title`; closed, the native select shows the picked option's bare name ("Stuck work · changed"). `board-3.html:114`, `:412` and `:482` draw the closed select as "View: Everything", "View: Stuck work · changed", while its list (`:413` to `:422`) keeps the bare names. Standard: Vitest, the closed face "View: <name>" and the selected option the bare name.
- **BAT-104, a phone's saved view.** `Board.tsx:1136` draws the filter bar only off a phone (`!phone`), and nothing takes its place on one. `board-3.html:434` and `:502` draw, on a phone (`.agents-one.m-only`), one line with the filter mark: "Stuck work, changed · 3 filters", the count the bar's chips without the lanes. Standard: Vitest, the line's words; no line with no view picked.
- **BAT-104, Progress.** `ProgressPanel.tsx:82` draws one "Work" line at the panel's foot from the claim's newest pointer; the notes (`api.ClaimProgress`, `internal/api/resume.go:128`) carry none, though each `claim.renewed` event's payload holds its renewal's `work` (`internal/claim/renew.go:38`). `ticket-3.html:135` to `:137` draw "branch checkout-gift · at 9c1e2ab" under each note, and no foot line. Standard: `TestSnapshotClaimCounts` (each note's pointer, both engines) and Vitest (a line under each note with one, none at the foot).
- **BAT-104, the bell's failed sign-ins.** The server's text is "5 failed sign-ins to your account, from an address new to you, 09:12 to 09:40" (`internal/needs/notify.go:398`); `bellRow` (`lib/notifications.ts:88`) takes the title up to the first ": ", which this text lacks, so the whole text is the title and the line under it is empty. `bell-3.html:72` draws the title "5 failed sign-ins to your account" over "From an address new to you · 09:12 to 09:40". Standard: Vitest on `bellRow`.
- **BAT-104, the unmoved Check row.** `refusedWords`' behind case (`lib/needs.ts:603`) titles it "impl-1 holds it but has not moved it", its why "Not moved for a day: claimed, unmoved" with no tone, and the server's row (`internal/ticket/behind.go:331`) carries no state or time. `needs-3.html:191` and `:192` draw "impl-1 holds PA-7 but has not moved it", its why "claimed, unmoved: in Ready for 24 h while held" in the warning's tone (`.why-w`), then "it hears this on its next call" and "you can move it on PA-7". Standard: `TestBehindReasons` (the row's state and span, both engines) and Vitest on `refusedWords`.

## Fixes

- **BAT-95.** `Engine.checkDeclared` (`internal/core/execute.go`), which every refusal passes, counts a problem that is internal or carries an internal violation, unless it is marked counted. `Engine.internal` and `runWrite`'s tail mark the problem they return (`problem.Problem.MarkCounted`, an unexported flag that no answer carries).
- **BAT-96.** `ReadCmd.Read` (`internal/core/read.go`) begins its transaction on `rollbackCtx(rctx)`, which ends `readRollbackSlack` (2 s) after the read limit, and runs `fn` on `rctx` as before. A read that ends past its limit no longer commits: it returns the limit's error, which `pastLimit` makes late, and the deferred rollback ends the transaction on a live context.
- **BAT-105.** `Replies` and `Mentions` (`internal/entry/replies.go`) select the entry's fields, and `ownFirst` gives a hand-off's words from them (`handoffWords`): "F3 fixed at 9c41e7a; CI green. Next: Reviewer re-checks F3; Merge.", cut to the row's 120 characters as before.
- **BAT-100.** Section A2 gains a table, "Every other operation", with the registry's credentials, access and summary for the 82 operations it had no row for. The import mentions are gone from A8, A10, A11 (the `all` profile and the CLI's commands), A13, B (`ticket_closed`) and E (the ticket's `imported_from` and `import_read_only`, and the `import_source` table in E2 and E6). `entry.imported_from` stays, a reserved column. G13, the importers' plan, leaves the reference too, and design 14 holds it (the rulings on the first lane's points, below). `scripts/check-api-drift.sh` compares A2's operations (the first cell of each row) with `api/openapi.json`'s, both ways.
- **BAT-106, the board.** `Board.tsx` no longer scrolls the last ticket's card into the window's centre when a phone opens the board; the board still opens on that ticket's state (R2-77). The + button is not changed (premise above; left for the coordinator).
- **BAT-98.** The card's one column is `minmax(0, 1fr)`, so no one-line child widens it, and the Not moved badge wraps its reason whole under "Not moved ·" on a card too narrow for its one line (`.cardFlags > .behindMark`, `.behindWhy`). The design page does the same: `blend.css`'s `.card` and `.card .badge.behind`, and `board-3.html`'s two Not moved badges mark their reason `.why`.
- **BAT-104, Break claim.** `variant="ghost"` with `data-tone="danger"`, its words in `--danger` (`HoldLine.module.css`'s `.breakClaim`); pointed at, the danger's tint, as ghost danger buttons take it. A known difference, which the coordinator accepted: pointed at, `blend.css:357` gives the design's `btn sm ghost danger` the danger's fill and edge (`.btn.danger:hover` follows `.btn.ghost:hover`), where the build keeps the kit's ghost danger tint.
- **BAT-104, the View select.** `ViewSelect` draws "View: <name>" over the select (`.viewName`, in one grid cell with it, so the words set its width up to 240), the select's own text hidden; the list keeps the bare names, and forced colours show the select's own text.
- **BAT-104, a phone's saved view.** `PhoneViewLine` (`SavedViews.tsx`): with a view picked, on a phone, one line under the title, the filter mark, "<view>[, changed] · N filters" (the view's parts without its lanes) and a chevron; it opens the Filter panel.
- **BAT-104, Progress.** `api.ClaimProgress` gains `work`, the pointer the note's renewal reported (`claimProgress` reads it from the event's payload; `api/openapi.json` and `schema.d.ts` regenerated). The panel draws it under each note (`.noteWork`, as `slice-3.css`'s `.progress-notes .work`); the foot's "Work" line stays only for a pointer newer than the newest note's, or with no notes. HoldLine is unchanged.
- **BAT-104, the bell's failed sign-ins.** `bellRow` splits the server's text at ", from ": the title "5 failed sign-ins to your account", the line "From an address new to you · 09:12 to 09:40". The row draws no age under it (`Bell.tsx`), as bell-3.html: its line names its times. The server's text is unchanged.
- **BAT-104, the unmoved Check row.** `ticket.Check` gives a behind row its ticket's state and how long it has been behind (`state`, `span_s`, their docs widened). `refusedWords` names the ticket in the title (`behindWords(code).didOn(key)`), puts the why in the warning's tone, says "claimed, unmoved: in Ready for 26 h while held" for a claimed ticket (hours under 48, days after), adds "it hears this on its next call" for the claimed and items-untouched reasons, and ends "you can move it on PA-7".
- **BAT-97: held by R308.** Needs me keeps `width={1000}` at its three `Page` frames, and spec 130's 1280 test stays. 0eb0fdd4 dropped the 1,000 and spec 160 tested the 1,240 (red before: 1000 for 1240, at 1440 and 1280); with it, at 1280 the gap beside Needs me's cards fell from 172 to 52 and the + stood over their right 20 pixels. The next commit puts the 1,000 and spec 130's test back and drops spec 160's width test. The same choice of the button's place fixes the Arcs pages and arc pages, whose 1,240 frames have the same overlap. The + premise's numbers above are the decision's.

### The coordinator's rulings on the first lane's points

- **Step 0.** BAT-95 counts the internal problems handlers build, so the packages whose tests could now count one ran whole on both engines before any screen work: internal/core, problem, httpapi, entry, needs, link, workspace, wait, decision, claim, attach, redact, notice, identity, focus, apitest and cli (`go test -p 2 -count=1`). SQLite: 17 packages ok, none failed. PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): 17 ok, none failed. No test's expectation needed revisiting.
- **A shared problem.** No package-level `*problem.Problem` exists for `MarkCounted` to mark once for all: over internal and cmd, `grep -rnE '^var [A-Za-z_]+ = problem\.|^\t[A-Za-z_]+ += problem\.'` (outside tests) finds none, and the only other assignments of a built problem are locals in `internal/identity/connection.go` (lines 364 to 378, none internal).
- **The reference describes the server as built (R114).** G13 (importers), A12 (webhook subscriptions and inbound events), F14 (the inbound worked example), the redaction line's webhook subscriptions and `POST /v1/inbound/{integration}`'s line leave `docs/phase-1/api-reference.md`; the letters keep their numbers. `design.md` already gave importers (14) and webhooks (10.1) as slice 5's design; G13's and A12's detail moved into those sections in the design's words, and the "appendix G13" pointers went. Inbound events are designed in 10.1 but no slice in design 17 names them; none was assigned. `brief-coverage.md` points at design 10.1 and 14 where it pointed at A12 and G13; `review-log.md` keeps its history.
- **No MCP-tool column** in A2: the MCP server comes with slice 5.
- **BAT-96's 2-second slack** is a chosen bound, not a measured one, and `read.go`'s comment says so.

### The coordinator's rulings on the second lane's points (R308)

- **BAT-97 waits** on the owner's choice of the + button's place: Needs me keeps its 1,000 frame (Fixes, above).
- **No + fix in this batch.** BAT-106 ships its board fix alone; Needs me's "Acknowledge these 2" under the + on a phone waits on the same choice.
- **Inbound events belong to slice 5**, beside webhooks. Design 10.1 describes them without a slice, so design 17's slice 5 row now names them.

### The coordinator's points on the third lane's self-attack

- **BAT-98's `blend.css` `.card` change reaches every blend page.** Every page under `docs/design/blend` (67), drawn whole at 1280 and at 390 with `blend.css` and `board-3.html` as they were before 0817ee32 and as they are after: 133 of the 134 pictures are the same, byte for byte, among them the pages that draw cards (`board.html`, `board-2c.html`, `board-states.html`, `board-peek.html`, `ask-2.html`, `mixes.html`, `index.html`, `ticket-2d.html`, `workflow-editor.html`, and `board-3.html` at 390) and Needs me's and the ticket's pages. The one that differs is `board-3.html` at 1280, 14 pixels taller: its held card's badge wraps its reason, the change BAT-98 makes.
- **`minmax(0, 1fr)` on the board's cards** is covered by the end checks' Playwright run; the board's card specs (p36 among them) join the touched specs run early.
- **Break claim's hover** stays the kit's ghost danger tint: a known difference (Fixes, above).
- **HoldLine and Progress** change only as BAT-104 needs: HoldLine's Break claim (4eacfe6a) and Progress's per-note pointer; batch 21 reuses both.

### The coordinator's points on the fourth lane's work

- **The unmoved row's span, from the later of the ticket's entry into its state and its live claim's start.** No change: the code already measures it so, and no other row says "while held".
  - `claimedUnmoved` (`internal/item/behind.go:112-118`) gives a held ticket's mark as the newer of the claim's taking and the ticket's entry into its state.
  - `Behind` (`internal/ticket/behind.go:104-106`) makes the reason with the newest mark the row's code, and `Check` (`internal/ticket/behind.go:345`) measures `span_s` from that mark. A `claimed_unmoved` row's span is therefore already now minus the later of the two.
  - The span differs from that only when another reason's change is newer. That row's code is the other reason, and it says "Not moved for a day", not "while held".
  - No `claimed_unmoved` Check row falls due while its claim is live. An agent's session lasts 24 h (`auth.SessionLife`), and the row falls due 24 h (`BehindCheckAfter`) after its newest change, which is never earlier than the claim's taking. A test that held a claim for 27 h failed with `session_ended` at hour 24, on both engines. Spec 162 serves the row (span 26 h).
  - The words keep "26 h" and "3 d". They switch from hours to days at 48 h: "47 h", then "2 d".
- **The phone's view line and the View select's sizing** are checked in spec 162. At 390 it clicks the line, and the Filter panel opens with Changed since in it. At 1280 and at 390 it measures the select: its "View: <name>" face lies inside the select's box with its words whole, the select is 148 to 240 wide, and the select's own words are transparent.
- **The board's card specs ran early**, after the change and before the end checks, with two workers: 04, 100, 103, 105, 106, 108, 16, 160, 161, 162, p15, p27, p29 and p36.
  - Desktop: 36 of 37 passed. Spec 105's progress test still expected the work pointer once at the foot, which 61741f3e moved under each note. Its expectation is updated, and spec 105 passes, 4 of 4.
  - Phone: 19 passed.
- **The design's `.btn.danger:hover` also tints every ghost danger button**, Break claim among them, when hovered. This is a note on the design page; nothing is changed.

### The coordinator's rulings on the fifth lane's points

- **The span:** the reading of the code above stands, and nothing changes.
- **A `claimed_unmoved` Check row never falls due while its claim is live:** slice 3's defect, filed as its own card and not fixed here (Follow-ups, below).
- **The bell's sign-in row drops its age.** `Bell.tsx:147` gave every row a place line, its workspace and its age; a sign-in row has no workspace, so the line was the age alone, "just now", drawn third, under "New" and the row's line. bell-3.html:72 draws "New" and "From an address new to you · 09:12 to 09:40" and nothing more, and its line already names its times. The row now draws no age. Spec 162's bell test was changed first, to expect the line's parts exactly, and failed on 04fdbf9a with the third part "just now"; with the change it passes.
- **The Check row's "ready"** is the workspace's own name for the state (states' labels came with slice 2d), where needs-3.html writes "Ready". It stays, a known difference (Captures, below).

### The review's first round, and the coordinator's rulings on it

The review applied three commits: 799035c4 (`TestFyiHandoff` checks a hand-off's words in the addressee's mention row too), 8b7d06e8 (`needs.test.ts`: a Check row's span of 47 h reads in hours, 48 h reads "2 d") and a015708d (this record's BAT-100 bullet: G13 left the reference). Its mutants m95 and m98 survived. The coordinator ruled on its findings, and the fold made these changes:

- **R114 reaches the whole reference** (9eb27de3). The reference's last webhook and inbound lines leave it: the webhook delivery's epoch, `webhook.paused`, the inbound rate limit, the redaction event's webhook subscriptions, the `inbound_secret` credential kind, the `webhook` subscription kind, the `secret` type's webhook and inbound keys, and `/metrics`' webhook backlog. None is built: `internal/` and the migrations name no webhook, no `inbound_secret` and no subscription table. Design 10.1 gains the facts it lacked: the redaction's list of subscriptions, the backlog metric, the integration's `inbound_secret` key and its limit of 120 a minute. The `external` wait and its condition stay, since external waits are built.
- **A batch item's internal problem is counted** (661a7729). `TestEveryInternalProblemCountedOnce` adds `test.built_batch`, whose item's handler builds an internal problem: the batch answers 200 with the item's 500, counted once. It kills m95 (`checkDeclared` skipped for an item) on both engines.
- **httpapi's own internal problems are counted** (661a7729). `writeProblem` and `writeProblemFrame` count an internal problem not counted yet, through the engine in the request's context, and mark it (`countInternal`, layers.go), so the 500s raw.go and stream.go build are counted once and core's are not counted again. `TestOwnInternalProblemsCounted` is new.
- **The not-built stub's 500 was counted already.** `BindStubs`' default answer (`notBuilt`, huma.go:369) returns `problem.Internal` from the handler; core's `checkDeclared` counts and marks it (execute.go:104 and :132), and `writeProblem` then skips it. A probe through the whole stack (`ticket.create` and `ticket.get`, SQLite, not committed) counted one internal error for each, and still one with httpapi's count off. Nothing changed.
- **m98 is equivalent** for any content the card holds (the card's column auto again). `.holder` has `min-width: 0`, so its minimum adds nothing to the column, and every other child guards itself; spec 161 with a 40-character host label still passed under m98. Spec 161 pins the badge's wrap, which is what BAT-98 needs; the spec is unchanged.
- **BAT-96 on SQLite** (661a7729). `TestLateReadKeepsItsConnection` asserts the late read's error on both engines and checks the backend pid on PostgreSQL only.
- **BAT-105's words** (3945823c). A next step ending in "?" or "!" gets no added full stop, and an empty step drops out, with its clause when none is left: "Next: ; Merge." never appears.
- **The View select's face** reads "View: Everything" with no view picked, as board-3.html does (9e9e056b). Spec 160's design picture is in Slate light, and is the first mock-up's app frame without its caption (9e9e056b, 0098741e).
- **The Check row's "26 h" stays.** needs-3.html:191 gives the Check row's span in hours ("in Ready for 24 h while held"), where its review rows give theirs in days ("in review 1 d", :92); a span reads in hours below 48 h (8b7d06e8).

## Tests

| Test | Card | Engines | Red run | Grade |
|---|---|---|---|---|
| `TestEveryInternalProblemCountedOnce` (core) | BAT-95 | both | before the fix, on SQLite: `test.built`, `test.violation` and `test.built_read` counted 0 | keep |
| `TestLateReadKeepsItsConnection` (core) | BAT-96 | both (the backend pid on PostgreSQL only) | before the fix: the next read ran on another backend; under m96, on SQLite: "the late read answered <nil>" | keep |
| `TestFyiHandoff` (needs) | BAT-105 | both | before the fix, on SQLite: the row's words were "" | keep |
| `check-api-drift.sh`'s reference check | BAT-100 | none | on the base reference: 82 operations with no row, exit 1; with a made-up row, `bogus.op` named | keep |
| Spec 160, "a phone opens the board at its top…" (phone) | BAT-106 | SQLite | before the change: `window 792` scrolled | keep |
| Spec 160, "Needs me draws its frame at the blend's narrow page…" (desktop, 1440 and 1280), at 0eb0fdd4 | BAT-97 | SQLite | before the change: 1000 for 1240 | delete (R308 holds BAT-97) |
| Spec 161, "a held card's Not moved badge and lease line fit inside the card at 1024, 1280 and 1440" (desktop) | BAT-98 | SQLite | before the fix, at 1280: the badge 525 to 729 and the lease 667 to 729 in a content box of 525 to 713 | keep |
| Spec 161, the same at 390 (phone) | BAT-98 | SQLite | none: a guard (the phone's card fits before the fix) | keep |
| Spec 106's first test, Break claim's computed edge, fill and words | BAT-104 | SQLite | before the fix: edge rgb(52, 55, 59), fill rgb(31, 32, 35) | keep |
| `TestSnapshotClaimCounts` (claim), each note's work pointer | BAT-104 | both | before the fix, on both: the 5th note's work `<nil>` | keep |
| `TestBehindReasons` (item), the behind row's state and span | BAT-104 | both | before the fix, on both: no Check row with `state` in-progress and `span_s` of a day | keep |
| `SavedViews.test.tsx` (new), the View select's face and a phone's view line | BAT-104 | none | before the fix: 4 failed (no face, no line) | keep |
| `ProgressPanel.test.tsx`, a pointer under each note and none at the foot | BAT-104 | none | before the fix: no note's pointer | keep |
| `notifications.test.ts`, the failed sign-ins row's title and line | BAT-104 | none | before the fix: the whole text the title, the line empty | keep; the bell rows test's sign-in expectation updated with it |
| `needs.test.ts`, a Not moved row's key, tone, notes and a claimed ticket's time in state | BAT-104 | none | before the fix: 6 failed | keep (the five codes' table replaced in place) |
| Spec 162, the closed View select's face and fit at 1280 (desktop) | BAT-104 | SQLite | web at c71fc246: no "View: Stuck work" face | keep |
| Spec 162, a phone's view line, its Filter click and the select's fit at 390 (phone) | BAT-104 | SQLite | web at c71fc246: no line | keep |
| Spec 162, Progress's pointer under each note (desktop) | BAT-104 | SQLite | web at c71fc246: no note's pointer | merge: spec 105 now asserts the same, so this test only adds its picture |
| Spec 162, the bell's failed sign-ins row (desktop), the row served | BAT-104 | SQLite | web at c71fc246: the address in the title. Its line's exact parts, "New" and the from and when (c7095953): on 04fdbf9a, a third part, "just now" | keep |
| Spec 162, the Not moved Check row (desktop), the row served | BAT-104 | SQLite | web at c71fc246: "impl-1 holds it", no key | keep |
| Spec 162, a hand-off's FYI row (desktop) | BAT-105 | SQLite | the row served with the old server's empty words: "impl-2's hand-off:" | keep |
| Spec 162, Break claim's picture (desktop) | BAT-104 | SQLite | none: it only takes the picture, and spec 106 asserts the look | keep, for the picture |
| Spec 105's progress test, a pointer under each note and none at the foot | BAT-104 | SQLite | on 61741f3e: still expected the foot | keep (updated) |
| `TestEveryInternalProblemCountedOnce`'s batch item (core) | BAT-95 | both | under m95: `test.built_batch`'s item counted 0, on SQLite and PostgreSQL | keep (a case of the test above) |
| `TestOwnInternalProblemsCounted` (httpapi, new) | BAT-95 | none | with httpapi's count off: a refusal and two frames httpapi built counted 0, and a problem written twice 0 | keep |
| `TestFyiHandoff`'s end marks and empty steps (needs) | BAT-105 | both | on a015708d's replies.go: "…on A5?.", "Next: ; Ship it!.", "Next: ." | keep |
| `TestFyiHandoff`'s mention row (the review, 799035c4) | BAT-105 | both | under m105 | keep |
| `needs.test.ts`, 47 h in hours and 48 h in days (the review, 8b7d06e8) | BAT-104 | none | under m104 | keep |
| `SavedViews.test.tsx`, "View: Everything" with no view picked | BAT-104 | none | on 3945823c's SavedViews.tsx: 1 of 4 failed | keep |

Spec 162 after the change: 7 passed (desktop and phone). Before the change, web at c71fc246: 5 failed, and the FYI test passed until its served row was given the old server's empty words, when it failed. Web at 0817ee32: Break claim's picture.

After R308's revert: typecheck and build exit 0; specs 160 and 130, desktop and phone, 11 passed. After BAT-98: spec 161, 2 passed. After Break claim: specs 106 and 108, desktop and phone, 4 passed.

Green on both engines: `TestEveryInternalProblemCountedOnce`, `TestBusyCause`, `TestUndeclaredCodeFailsUnderTest` and core's read-limit tests (`TestReadPastItsLimit`, `TestPartLeavesTheTimeoutAsBefore`, `TestCancelledReadsKeepConnections`, `TestReadsDoNotQueueBehindWriters`, `TestStagesPastTheReadLimit`); needs' `TestFyi*`. `check-api-drift.sh`: none, 156 operations.

## Mutants

Each applied to the committed file, run, restored and compared with `cmp`.

| Mutant | Killed by |
|---|---|
| The read's transaction begins on the limit's own context (`context.WithCancel(rctx)` for `rollbackCtx(rctx)`): the rollback on the expired context | `TestLateReadKeepsItsConnection` (PostgreSQL) |
| The counter skipped for handler-built problems (`false &&` before checkDeclared's count) | `TestEveryInternalProblemCountedOnce`: three rows counted 0 |
| `Engine.internal` leaves its problem unmarked | `TestEveryInternalProblemCountedOnce`: `test.raw_read` counted 2 |
| The base reference, and a made-up row | `check-api-drift.sh` (above) |
| The board's open scroll restored (`Board.tsx`'s `scrollIntoView({ block: 'center' })` for a phone opened on the last ticket's state), on 4eacfe6a | Spec 160 (phone): `window 792` scrolled |
| The badge's wrap removed (`.cardFlags > .behindMark`), on 4eacfe6a, in the same build | Spec 161 (desktop): the badge cuts its words, 204 in 188 |
| The review's m95: `checkDeclared` skipped for a batch's item | survived the review; now `TestEveryInternalProblemCountedOnce`: `test.built_batch`'s item counted 0, on SQLite and PostgreSQL |
| The review's m96: a read past its limit commits on the live transaction context | `TestLateReadKeepsItsConnection`: on PostgreSQL (the review), and on SQLite too, "the late read answered <nil>" (the fold) |
| httpapi's count off (`countInternal` counts nothing) | `TestOwnInternalProblemsCounted`: four rows counted 0 |
| The review's m98: the card's column auto again, the badge's wrap kept | survives, equivalent for the card's content (the rulings above): spec 161, 2 passed, with a 40-character host label too |
| The review's m100 (a reference row's operation renamed), m104 (hours up to 48 h), m105 (the mention rows read no fields) and m106 (a phone opened on the last ticket's state scrolls to its card's nearest edge) | m100: `check-api-drift.sh`, both ways; m104: `needs.test.ts`, after 8b7d06e8; m105: `TestFyiHandoff`, after 799035c4; m106: spec 160 (phone), `window 644` |

The fourth lane's first run of the two screen mutants (`Board.tsx`'s scroll and `Board.module.css`'s wrap) passed all three tests because its script looked for `Board.tsx` under `pages/board/`, found no file, and ran the specs unmutated. The fifth lane's run named the right path and stopped on any mutant that did not apply, and both were killed (the rows on 4eacfe6a above).

## Checks

At the end, on c7095953 (this record's last change is text only), one at a time, each gated on the machine's load:

| Check | Result |
|---|---|
| `gofmt -l` | lists nothing |
| `go build ./...`, `go vet ./...` | exit 0 |
| `scripts/check-api-drift.sh` | no drift; the reference has a row for each of the registry's 156 operations |
| `TestImportGraph` | passes, 63 packages checked |
| The touched packages and their callers, SQLite: api, apitest, attach, claim, cli, core, decision, entry, focus, httpapi, identity, item, link, needs, notice, problem, redact, store, store/migrations, ticket, wait, workspace | 22 of 22 ok |
| The same 22 packages, PostgreSQL 17 | 22 of 22 ok |
| Go `guard-check` | not owed: no guard case changed |
| Web typecheck | exit 0 |
| Vitest, two workers | 142 files, 1,284 tests passed |
| `npm run build` | exit 0 |
| Web `guard-check` | 187 cases as expected |
| Playwright against a binary built with this UI: specs 103, 105, 106, 107 (the bell's sign-in row), 108, 130, 160, 161, 162, p01, p33 and p36, two workers | desktop 36 passed; phone 23 passed |

The review's fold, on 9e9e056b, one at a time: `gofmt -l` lists nothing; `go build` and `go vet ./...` exit 0; `check-api-drift.sh` finds no drift (156 operations), and again after 9eb27de3; core, httpapi, needs and entry, 4 of 4 ok on SQLite and 4 of 4 on PostgreSQL 17; the web typecheck exits 0; Vitest's `SavedViews.test.tsx`, 4 of 4; `npm run build` exits 0; Playwright 160, 161, 162 and p01, desktop and phone, two workers, against a binary built with this UI: 14 passed; after 0098741e, spec 160 (phone), 1 passed. 9eb27de3 and this record change text only.

## Commits

| Commit | What |
|---|---|
| 4e2fc0a8 | Merge phase-2-build: R305 to R307 (documentation only) |
| fb1c2f1c | BAT-95, with this record's premise |
| a1b2669c | BAT-96 |
| eeabd5bc | BAT-105 |
| 6dce81b1 | BAT-100 |
| 011e2c3a | This record's fixes, tests, mutants and commits for BAT-95, 96, 100 and 105 |
| 4663f79d | Merge phase-2-build: arcs' install record and the release guard's pin of 11100 to 11102 |
| 5330592b | BAT-100: the reference drops importers, webhooks and the inbound endpoint; the design keeps them; BAT-96's slack named a chosen bound |
| 0eb0fdd4 | BAT-106's board fix; BAT-97's 1,240 frame (taken back by 3eecc5f5) |
| 2f643a26 | Merge phase-2-build: R308 (documentation only) |
| 3eecc5f5 | R308: BAT-97 held (Needs me's 1,000 and spec 130's 1280 test back); design 17's slice 5 row names inbound events |
| 0817ee32 | BAT-98, with spec 161 |
| 4eacfe6a | BAT-104: Break claim is quiet, with spec 106's check |
| c71fc246 | This record's tests, mutants and commits for BAT-98 and Break claim |
| 61741f3e | BAT-104's other five details |
| 04fdbf9a | Spec 162 and its pictures; spec 105's progress expectation; spec 161's design picture in the light theme; the points on the fourth lane's work |
| c7095953 | BAT-104: the bell's failed sign-ins row draws no age, with spec 162's check |
| 385d90b3 | This record: the rulings on the fifth lane's points, the follow-up, the end checks and this table |
| 799035c4 | The review: `TestFyiHandoff` checks the mention row |
| 8b7d06e8 | The review: `needs.test.ts` pins the switch from hours to days at 48 h |
| a015708d | The review: this record's BAT-100 bullet says G13 left the reference |
| 661a7729 | The fold: BAT-95's batch item and httpapi's own 500s counted; BAT-96's late read pinned on SQLite |
| 3945823c | The fold: BAT-105's end marks and empty steps |
| 9e9e056b | The fold: the View select reads "View: Everything"; spec 160's design picture in Slate light |
| 9eb27de3 | The fold: R114, the reference's last webhook and inbound lines; design 10.1 keeps their facts |
| 0098741e | The fold: spec 160's design picture is the mock-up's app frame |
| (this one) | This record: the review's round, its rulings and the fold |

## Captures

The lane's `shots/INDEX.md` lists each picture with its design page and what reading it showed: BAT-104's six details, the FYI row (BAT-105), the badge at 1280 (BAT-98), the board at 390 (BAT-106), and Needs me at 1280 and 1440 (BAT-97). All are the owner's view, in Project A, Slate light. The bell's picture was taken again after c7095953: the sign-in row's line is "New" and "From an address new to you · 09:12 to 09:40", with no age, as bell-3.html. One known difference from the design pages remains, which the coordinator accepted: the Check row says the workspace's own name for the state, "ready", and its time, where needs-3.html says "Ready" and draws no time. The review's fold took the board at 390 again (0098741e): its design picture is now the first mock-up's app frame, in Slate light, without the design page's caption, and both pictures' View select reads "View: Everything".

## Follow-ups

- **A `claimed_unmoved` Check row can never fall due while its claim is live** (slice 3). An agent's session lasts 24 h and the row falls due 24 h after its newest change, never earlier than the claim's taking, so the session, and the claim, end first. Filed as its own card by the coordinator; not fixed here.

## Fold check of review round 1

Recorded Sun  8 Nov 2026 02:18:00 GMT.

- **Every ruling lands as ruled.** The fold's evidence reconciles: Go on both engines, Playwright 14 declared and 14 ran, and each restore is equal by cmp.
- **countInternal counts once on every path that exists today:** Huma's error path, stream frames, a request with no engine in its context (nothing counted, nothing panics), and the encoding fallback (a separate fault, so counted).
- **Applied at 5fe3bdfc:** a hand-off's words read the last character, not the last byte. A next step or stopped_at that ends in "。", "？", "！", "؟" or "…" keeps its own end mark. Before, each gained a full stop. TestHandoffWordsEndMarks, graded keep, is red on afe7c057 in three cases and kills the check's own mutant (TrimRight for TrimSuffix). It widens ruling 6 from "?" and "!" to every sentence-ending mark, and the coordinator accepts it.
- **Follow-ups, not fixed here:**
  - the reference's subscription row and its secrets list describe parts slice 5 builds (BAT-114);
  - errors.go:43 counts a Huma 500 without marking it counted, harmless while no such problem reaches writeProblem;
  - no end-to-end test pins a core 500 counted once through the whole stack.

| Commit | What |
|---|---|
| 5fe3bdfc | the fold check's hand-off end marks |
| (this one) | the fold check's record |
