# Team: the permissions of many connections (BAT-38)

An admin with many agents wants to change the permissions of several connections at once: having just given attach to one connection, give it to several more. This is product-wide: any operator or admin with more than a handful of agents and connections needs it. `team-permissions.html` draws three ways to do it in the blend, A, B and C, and D, the grid with A's selection, which is the one to build (BAT-D34). This note says what each is and what it costs, what D keeps from each, and what the API needs.

## The premise, checked against the code

Checked at b9362ee.

- **One connection at a time.** Edit permissions sits on each connection card in an opened agent's row on Team (`web/src/pages/team/Connections.tsx:272`; `team.html:224-249`). It opens `PermissionsDialog` (`Connections.tsx:655-726`, mounted at `web/src/pages/Team.tsx:606`). No list of connections spans agents: each agent's connections show only under its own row.
- **connection.update replaces the whole set.** The dialog sends `PATCH /v1/agents/{handle}/connections/{id}` with `expected_version`, `scopes`, `confirm` and `idempotency_key` (`Connections.tsx:665-668`). `scopes` replaces the connection's own and holds at least one (`internal/api/connection.go:217-236`, `minItems:"1"`). The dialog refuses an empty set with "Choose at least one permission."
- **Human-only.** The operation takes web credentials only, with admin access, and is versioned (`internal/api/register.go:257-262`). The server allows it only for an operator, or for an admin of every workspace the connection lists (`internal/identity/connection.go:582-590`). An agent cannot call it. An agent may propose it for a human to approve, but no proposal may give propose or provision (`internal/proposal/floor.go:41`).
- **What confirms, a correction to the brief.** A removal does not ask for a confirmation. The dialog says under the boxes that taking a permission away ends the connection's live sessions now (`Connections.tsx:710-714`). What does confirm is adding a power: decide, propose or provision (ruling R95(a)). The dialog's second state lists each power in words, under "Give these permissions" (`Connections.tsx:677-693`; `web/src/lib/approvals.ts:405-414, 728-735`). The server refuses an update that adds a power its `confirm` leaves out, with 422 `confirmation_required` (`connection.go:234`). The designs here confirm both: the review names every removal and what it ends, and confirms every power it adds.
- **What a change does.** Removing any permission ends that connection's live sessions in the same command. Otherwise an added permission holds in them at once, and each is told (`connection.update` in `internal/identity/connection.go`; `sessions_ended` in the reply).
- **Versions.** `expected_version` is required (428 without it). A stale version gets 409 `version_conflict`, which names what changed since (`internal/core/cmd.go:342`; `internal/problem/codes.go:27`).
- **Order and words.** The web lists the permissions as read, write, attach, decide, propose, provision, each with one phrase saying what it does (`approvals.ts:63-75`). Team marks decide, propose and provision as strong (`.perm.strong`).
- **Who sees which connections.** connection.list returns every connection to an operator, those in the workspaces an admin administers, and to any human the connections they answer for (`connection.go:49-53`).
- **Batches.** The registry runs a batch as one command per item. Each item's key is the batch's key plus `#` and its index. A batch holds at most 50 items, is sent with POST, needs a key, has no version or event of its own, and replies with one result per item (`internal/registry/batch.go:10-21`; `internal/registry/registry.go:290-320`). decision.answer_batch is the one in use (`register.go:435-438`; `internal/api/decision.go:500-552`).

**Every option keeps these constraints:**
- **Human-only.** The lists and dialogs are web pages for people, and agents never see them.
- **A review before any change.** It names each connection that changes, says beside each removal what it ends, and confirms each added power once (R95(a)).
- **At least one permission per connection.** A change that would leave a connection with none is refused, and the view says to disconnect it instead.
- **Authorization per connection.** A row the viewer may not change shows a lock in place of a box.
- **A version per connection.** A connection that changed meanwhile fails alone, and the rest still change.
- **One primary per view** (R92), colour only where it means something (R110, R122), present-state words (R114), and Baton's vocabulary.

## The three options

All three use the same data: eight connections across PA and PB. lead, an operator and an admin of both, is the viewer. qa is an admin of PA; ops is an admin of PB and a member of PA; design is a member of PA.

### A. Select, then change

Team gets a second list, **Connections**: one row per place an agent runs, showing its agent, host, workspaces, permissions, when it was last seen and its live sessions. Filters cover the agent, the workspace and the permission (has it, or lacks it). Ticking rows brings up a selection bar with **Change permissions…**, the view's one primary. The dialog lists each permission with what it does and how many of the selected connections hold it. Each permission has three choices: **Leave as is**, **+ Add** or **− Remove**. Add is off where every selected connection holds the permission, and Remove where none does. **Review the change** turns the dialog into the review. Each changed connection appears with signs such as "+ attach" and "− decide". A connection losing a permission shows a warning that its live sessions end now. Any added power gets its confirmation, and a note says that what is added takes effect at each agent's next session. The result is a toast, and the rows show "changed just now". A connection that changed meanwhile stays ticked and appears as it is now, under a notice naming who changed it. On a phone, each row stacks under its box, the selection bar sticks to the bottom, and the dialog becomes a sheet whose three choices span its width.

- **For it:** it handles any mix, several permissions added and removed across any set of connections, in one review. The filters make the motivating case quick (Workspace PA, Permission: lacks attach, tick, Add). The rows, dialog and review are the existing single-connection dialog's pieces. It reads the same on a phone.
- **Against it:** a three-state choice per permission takes a moment to learn. It adds a new list to Team.

### B. A permissions grid

The Connections list is a grid: connections as rows, permissions as columns, boxes as cells. A column's top box ticks or unticks that permission on every connection shown, and shows a dash while only some hold it. A changed cell keeps a sign and a soft ground. A save bar counts the changes ("6 changes on 4 connections") and holds **Review 6 changes**; Discard puts every box back. The review is A's. A row left with no permission is marked and holds back the save bar's primary. A connection that changed meanwhile appears as it is now with the change still marked, and the save bar offers it alone. Rows the viewer may not change show marks instead of boxes, with a lock. On a phone, the grid becomes a list: one card per connection with its six permissions named in two rows of three, and the head as the first card, "Every connection shown".

- **For it:** it is the best overview of who holds what, and quick for scattered single-box edits.
- **Against it:** it is the densest view. One click on a column's top box can remove a permission from every connection shown, which ends all their sessions; only the review stands in the way. A filter can hide pending changes. The phone list is long, six boxes per connection. It suits audits better than the motivating case.

### C. One permission, many connections

Choose a permission first, then the connections. There are two ways in:
- the toast after a single connection's change: "box-d now has read, write, attach. **Give attach to others…**";
- Team's **Permissions** list, with each permission once, what it does, how many hold it and who, and **Give to…** and **Take from…**.

The picker lists the connections that lack the permission (or hold it, for Take from…), each with what it holds now and filterable by agent and workspace. The connections that already hold it are named under the list. Its review goes one way only: "Give attach to 3 connections?", or "Take decide from 2 connections?" with each removal's warning. A conflict keeps the review open, with the finished connections greyed and the refused one shown as it is now.

- **For it:** each step is a single decision, one permission in one direction. The toast entry fits the motivating moment exactly. It is the smallest UI of the three, and the most natural on a phone.
- **Against it:** a mix (add one permission, remove another) takes two passes. It shows no per-connection overview. Its Permissions list is one more list on Team.

## The combination: the grid with A's selection

**Premise, checked at b8f06db.** `team-permissions.html` holds 21 views, A 6, B 7 and C 8, each a `section.mock-view` with an `aria-label` naming its option and view, and the sections above describe each. The blend switcher renders the page in Slate and Graphite, light and dark: a capture of every view read the page's palette and theme as `c`/`light` and `b`/`dark`, with 0 console or page errors at 1280 and 390. Part D is drawn after C from B's grid and A's pieces. Its rules in `blend.css` are scoped to `.pgrid.sel`, `.gsel`, `.gtip` and `.dbar`, so A, B and C render as before. The standard is every D view captured in both looks at both widths with 0 errors and a scroll width of 390 at 390, and A, B and C's captures unchanged.

**The choice (BAT-D34).** The design to build is B, the grid, with A's selection. Part D draws it. A, B and C stay on the page as the pieces D is made from.

### D. What it is

- **D1, the grid.** Team's Connections view is B's grid: every agent's connections as rows, the six permissions as columns, a box per cell, with A's filters (search, agent, workspace, permission has or lacks). It is the overview and the editor. One click on a box changes that cell and marks it pending, with B's sign and soft ground; a second click puts it back.
- **D2, a selection.** Each row also has A's select box. Ticking rows brings up A's selection bar: how many, their names, Clear and **Change permissions…**. With rows ticked, a column's top box acts on the ticked rows only. The head's first cell says so ("For the 3 selected"), and each top box's label and tooltip name its column and scope ("attach on 3 selected"). With none ticked, the top boxes act on every row shown, as in B, and the head says "For all 8 shown".
- **D3, the dialog.** Change permissions… opens A's dialog: each permission, what it does, how many of the ticked rows hold it (pending changes counted), and Leave as is, + Add or − Remove. Its primary, **Apply 4 changes**, saves nothing. It marks the cells in the grid as pending and clears the ticks, so the grid stays the one picture of what will change.
- **D4, one save bar.** Every pending change, whichever way it was made, is counted in one save bar: "6 changes on 4 connections", Discard and **Review 6 changes**. Pending changes on rows a filter hides are counted ("2 hidden by the filter, on rev-2 on box-r2") with **Show them**, which clears the filter. Discard puts back every cell, hidden ones included.
- **D5, the review.** A's review, opened from the save bar. It lists each connection with its + and − signs, the hidden ones marked "hidden by the filter". Beside a removal it says that the removal ends that connection's live sessions now. It confirms each added power once, and notes that what is added takes effect at each agent's next session. A connection left with no permission is marked in the grid with what to do instead, and holds back the save: the bar counts it as one to fix and its primary waits, as in B.
- **D6, the result.** The marks and the save bar go, each changed row says "changed just now", and the toast counts every change, the hidden ones too, and names the sessions that ended. The filter stays as set.
- **D7, changed meanwhile.** As in B: the refused connection's row shows it as it is now with the viewer's change still pending, under a notice naming who changed it, and the save bar offers it alone for review.
- **D8, without admin.** A row changes only for an admin of every workspace the connection lists, as the server requires. A row the viewer may not change shows A's lock in place of its select box and B's marks in place of boxes. It cannot be ticked, clicked or reached by a top box, and the head says which rows its boxes act on ("For the 2 you can change").
- **D9, the phone.** Every view at 390 is the phone. Each connection is B's card, with its select box at the left beside the name and its six named boxes in two rows of three under it. The head is the first card ("For the 3 selected"). The dialog is a sheet, and one bar sticks to the foot.
- **C's way in, kept.** After a single connection's change, the toast offers "Give attach to others…". It opens the grid with every connection lacking attach ticked, nothing filtered away, so the viewer sees who holds it already and unticks any to leave out. attach's top box then gives it to the ticked rows in one click, or Change permissions… opens the dialog.

Four layout points the pieces do not settle are decided here:
- **One primary (R92).** The foot bar's primary follows the step in hand: **Change permissions…** while rows are ticked, **Review** otherwise, so the other is a plain button while both show. Ticking rows says the next step is to change them, and Apply clears the ticks, so Review is the primary again right after.
- **A ticked row is marked by its box and a bar at its left edge, not by A's ground.** B's pending cells use the same soft accent ground. A ground for both would blur what is chosen with what will change (R110, R122).
- **The phone's bars are merged into one: the selection part above, the save part below.** Two separate sticky bars would stack two shadows and two sets of buttons. One bar takes less of the screen, and Review keeps its place at the foot whether or not rows are ticked, while the selection part comes and goes above it. Each part has its count on one line and its two buttons under it. The ticked rows' names are left out on a phone, where the ticked cards show them. On a desktop the two parts sit side by side in one bar, the save part at the right.
- **The top box's tooltip** is a small inverse label made from the kit's tokens (`.gtip`), shown on hover and focus. On a phone the head card's title carries the same words.

### The evaluation

**From B** D keeps:
- the grid as the one overview of who holds what;
- the single click and the pending sign and ground;
- the column top boxes;
- the save bar with its count and Discard;
- the hold on a connection left with none;
- the meanwhile handling;
- the phone cards.

**From A** it keeps:
- the select box and the selection bar;
- the three-way dialog with its counts;
- the review with its warnings, its power confirmation and its next-session note;
- the filters, including "lacks attach";
- the lock in place of a box.

**From C** it keeps the toast's way in.

**B's risks it reduces:**
- **Column toggles are scoped.** With rows ticked, a top box acts on those rows alone, and the head and the box's label say so. A wide change becomes a deliberate subset.
- **There is one review before anything is saved.** A click, a top box and the dialog all only mark cells, and nothing saves except the save bar's review, which lists every connection, warns beside every removal and confirms every power.
- **Hidden changes are not lost.** Changes a filter hides are counted in the bar, listed in the review and reachable with Show them.
- **The motivating case is short.** The toast, attach's top box on the ticked rows, then Review: three steps and one confirmation.

**Risks it does not reduce:**
- **A top box with no rows ticked still acts on every row shown,** as in B. One click can mark a removal on many connections, and the review, with each removal's warning, is the only guard.
- **The grid is still the densest view.** The phone list is long, a card of six boxes per connection; the filters are the way to shorten it.
- **Two kinds of state share the screen,** ticks and pending marks. The left bar against the soft ground, and Apply clearing the ticks, keep them apart, but they are two things to learn.
- **A save holds at most 50 connections.** With more pending, the save bar says so and Review waits until there are 50 or fewer. Pending changes the filter hides count toward the 50.

**connection.update_batch still fits.** One save sends one batch: an item per connection with a pending change, hidden ones included. Each item carries:
- its `expected_version` as read;
- `scopes` as the next whole set, which is the row's boxes as pending;
- `confirm` listing the powers it adds;
- the batch's key with its index.

A row left with no permission never reaches the batch, which matches `scopes`' `minItems`. A locked row never makes an item, and the server still authorizes each item as itself. The per-item results draw D6 and D7. A done item clears that row's marks and says "changed just now". A `version_conflict` item keeps the row's change pending over the connection as it is now, and the save bar offers it alone. The one key makes a retry after a lost reply safe for every item.

## What the API needs

Every option sends the same items. Each is one connection.update with:
- the connection's `expected_version` as read;
- `scopes` as the next whole set: what the connection holds, plus what is added, minus what is removed;
- `confirm` listing the powers this item adds;
- its own idempotency key.

Nothing is atomic. Each connection succeeds or fails alone, and the views draw the partial result. Each item records its own connection.updated and, for a removal, session.ended, which Team's live refresh already reads. There are two ways to send the items.

- **One command per connection, from the web.** This needs no server change. The web sends N PATCHes and assembles the results. It costs N round trips and N idempotency keys that the web must keep across a retry. After a lost reply, the web must read every connection again to learn which ones changed.
- **A new batch operation, connection.update_batch.** `POST /v1/connections/updates` takes an `idempotency_key` and `updates`, 1 to 50 items of `{handle, id, expected_version, scopes, confirm}`. It is registered with `Batch: "connection.update"`, web credentials only, admin access, a key required, and not proposable. It replies with one result per item: index, connection id, status, and the acknowledgement (with `sessions_ended`) or the problem. Core already runs batches, so it needs no handler. The cost is a spec in `register.go`, an input type with `BatchItems` and its result types, the generated OpenAPI and web types, the tests and test data that list every operation, and a batch test in the manner of decision.answer_batch's. That test checks three things:
  - each item is authorized as itself;
  - a `version_conflict` item leaves the others changed;
  - a retry with the same key changes nothing twice.

**Use the batch.** Its one key makes a retry after a lost reply safe for every item at once. Its single reply gives the review the result for every connection. It follows the batch rule Decide already uses (R45, R46). The human-only floor holds, because each item is a connection.update authorized as itself and the batch takes web credentials only. The web can ship first with one command per connection if the batch has to wait: the views are the same. A selection or a save holds at most 50 connections, and the selection bar says so when more are ticked.

## Found on the way

`web/src/pages/Team.tsx:149` offers Edit permissions on a connection when the viewer administers any of its workspaces. The server requires the viewer to administer all of them, so the web offers a change the server then refuses. The designs here lock such rows. The single-connection dialog needs the same rule, which is a follow-up outside this design.

## The captures and how they were made

The page has 31 views: A 6, B 7, C 8 and D 10. Each is a `section.mock-view` with an `aria-label` naming its option and view.

- **Method.** A Playwright 1.64 (Chromium) script served the blend folder with a static server on a free loopback port. It captured each view as an element screenshot, found by its `aria-label`, at 1280 × 800 (scale 1) and 390 × 844 (scale 2):
  - A, B and C: every view in Slate light (42), and every view in Graphite dark (42);
  - D: every view in Slate light and in Graphite dark (40).
- **Checks.** Each run recorded the console errors, page errors, failed requests and HTTP errors, the palette and theme the page applied, and the page's scroll width at 390. Every run found 0 errors, and a scroll width of 390 at 390. With D in place, A, B and C's dark captures kept their sizes and differed from the ones taken before it only in scattered antialiased pixels, at most 473 in a capture: no layout changed.
- **Where they are.** The PNGs and their indexes are kept with the lane's evidence, not in the repository.

These show each option best:
- **A:** the list, the choice, the review, and changed meanwhile.
- **B:** six changes at 1280 and at 390, the review, and a connection left with none.
- **C:** from one connection, choosing who, taking away, and changed meanwhile.
- **D:** the grid, a selection (its 390 shot shows the phone's one bar), choosing the change, one save bar, the review, and from one connection.

## Commits

- a18bf6b: the page, its `blend.css` section and its entry in the Mock-up control.
- ddd18d6: this note, and the page's line in `README.md`.
- 12fa705: part D on the page, its rules in `blend.css`, and the page's line in `README.md`. Captures: A, B and C in Graphite dark, 42; D in Slate light and Graphite dark, 40; 0 errors in every run, and a scroll width of 390 at 390.
- 72f473f: this note's part D: the choice, what D is, the evaluation, and the captures.
