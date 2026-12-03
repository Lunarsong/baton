# Hotfix batch 7a: replies that land where they count, the quick view's whole entry, pictures in a new ticket, and items for the assignee (BAT-47, BAT-48, BAT-54, BAT-63, BAT-64, BAT-65, R209)

**Summary.** The batch builds, in order: BAT-65 (a template's checklist items go to the ticket's first assignee; the web edits an item; item.update is proposable), BAT-63 (the board's quick view shows a cut entry whole in place), BAT-64 (pictures pasted into a new ticket upload on Create), then R209's replies: done or closed closes a ticket's open questions (BAT-54), an agent's note beside an open question carries `question_open`, a note that reads like a decision's answer points to the decision card (BAT-48), a question is marked answered by an entry already written, and the composer starts as an answer (BAT-47). The agent picker is batch 9's (R215); the digest's two question parts are slice 3's (R209).

## Premise

Confirmed at 3161736c. Each part's premise is written before its code, so the note grows part by part.

**BAT-65: who owns a template's items, editing an item, and proposing item.update.**
- `Seed` (`internal/item/handlers.go:197-210`) makes every checklist item `Owner: c.Actor.Handle`, the creator. Its one caller, `ticket.create` (`internal/ticket/create.go:211-220`), runs after `writeAssignees` (`create.go:207`), so the ticket's assignees (`r.Assignees`, sorted by handle: `normLabels`, `create.go:418`) are known there. The seeder's interface is `ItemSeeder` (`internal/ticket/waits.go:250-252`), with one implementation.
- item.update (`internal/api/register.go:632-638`) lets the item's owner, a holder of its role, or a person change it (`Authorize`, `internal/item/handlers.go:386-405`); an agent that is neither gets 403 `not_item_owner`, whose fix (`internal/problem/constructors.go:437-442`, `codes.go:207`) says only "Leave it to its owner, or someone named in who_can".
- A proposable operation is marked `Proposable` in its spec, its input implements `ProposalKey` and `ProposalBody` (as `TemplateEditIn` does, `internal/api/template.go:209-216`), and it is listed in `ProposableOperations` and `ProposalCreateBody.Operation`'s enum (`internal/api/proposal.go:14`, `:41`). proposal.create decodes the proposed body (`decodeStored`, `internal/proposal/what.go:60-80`), names its version (`versionOf`, `internal/proposal/target.go:238-250`) and its target (`placeTarget`, `target.go:260-311`), and says what approving it does (`whatLine`, `what.go:86`). item.update is in a ticket's stream, not a workspace's (`isWorkspaceOp`, `target.go:254`), so its proposal names `key` and `id` and no `ws`.
- An approval is the operation itself with `proposal`; the hook (`internal/proposal/hook.go:58-145`) takes a person on the web who is a member of the proposal's workspace. item.update's own `Authorize` then lets the person through. The web's routes and labels for an approval are `PROPOSAL_ROUTES` and `OPERATION_LABELS` (`web/src/lib/approvals.ts:415-426`, `:505-516`).
- The web's item row menu holds Drop… only (`web/src/pages/ticket/ItemsBlock.tsx:237-246`).
- Existing items keep their owners: only creation changes, with no migration (slice 3 holds migrations from 11000).

**Plan.** `Seed` takes the owner its caller names: the first assignee, else the creator. `not_item_owner` for an agent names proposal.create of item.update as its fix. item.update becomes proposable, with its line, version and target. The web's item menu gains Edit, a dialog for the words, what done means and the owner, the owner picked from the ticket's members and roles. **Verification:** a test red without each change; the item, ticket, proposal and template packages and internal/app on SQLite and PostgreSQL.

**BAT-63: the board quick view's latest entries.**
- The quick view's Latest activity (`Latest`, `web/src/pages/board/TicketPeek.tsx:372-433`) shows the newest three entries from entry.list, each as its row's `excerpt` (with "…" when `truncated`), clamped to two lines by CSS (`.excerpt`, `TicketPeek.module.css:178-187`). Nothing shows the rest: a cut entry is read only on the ticket's page.
- An entry.list row is at most 360 bytes; the excerpt takes what is left and is marked `truncated`, and entry.get returns the entry whole (`internal/api/entry.go:139-144`).
- The entry's time is plain text (`TicketPeek.tsx:412-414`).
- The ticket's page gives each entry the id `entry-<id>` (`web/src/pages/ticket/Stream.tsx:609, 812`), and other pages link to `/t/<key>#entry-<id>` (`web/src/pages/AdminLint.tsx:68, 105`), but the page reads no hash (`web/src/pages/Ticket.tsx`): opened from such a link it shows its top, and the entry is not brought into view.

**Plan.** An entry whose two lines are cut (by the clamp, or a `truncated` excerpt) gets More under it; More shows the entry whole in place (read with entry.get when the excerpt was cut), and Less returns it to two lines. The time links to `/t/<key>#entry-<id>`, and the ticket's page, opened at such a hash, goes to that entry as its own links do (`Stream`'s `goTo`). This is the web only; no slice 3 area (the board's lanes are not touched, only the quick view). **Verification:** a new Playwright spec, red at the base, on desktop and phone.

**BAT-64: pictures pasted while creating a ticket.**
- New ticket's Description (`web/src/pages/NewTicket.tsx:300-313`) has no `uploader`, only `noUploadHint` ("Create the ticket, then paste images."); a pasted or dropped file is dropped with that hint (`startUploads`, `web/src/ui/MarkdownEditor.tsx:209-214`).
- A form's uploads (`useUploads`, `web/src/lib/uploads.ts:74`) go to a ticket at once; with none, `add` returns nothing. A picture's reference goes into the text only once the server stores it (`onStored`; the `ui_paste_insert_only` guard, `MarkdownEditor.tsx:101`).
- The server refuses text naming an attachment it does not know: `Resolve` (`internal/attach/resolve.go`), run on the text ticket.create stores (`internal/ticket/refs.go:45`), answers 422 `invalid_reference`. So the create cannot carry a reference to a picture not yet stored, and a picture can go only to a ticket that exists.
- A ticket's summary starts at version 1 (`internal/ticket/create.go:197-200`); summary.update takes the summary's own `expected_version` and leaves the ticket's version alone, so the moves after the create are unchanged.
- Preview draws an `attachment:` picture from the refs, its address built from its ticket and id (`pictureOf`, `web/src/lib/attachments.ts:81`); the page's policy allows `blob:` images (`internal/httpapi/headers.go:17`), as the upload chip's preview already uses.
- **The other forms that make something new and take text.** Of the editor's eight places, Composer and SummaryEditor write on a ticket that exists and have an uploader; a decision's answer form adds to a decision; the workflow, template and field editors make nothing that bears an attachment. Raise a decision uploads at once to a ticket it names (Blocks or About), and with none named it has no ticket after Raise either, so its pictures still have nowhere to go. Only a ticket bears attachments, so New ticket is the one form.

**Plan.** `useUploads(undefined, { hold: true })` keeps a pasted, dropped or picked file in the browser: its chip shows its own copy, "Kept in this browser until you create the ticket", with Remove; a picture's reference goes into the text at once under a local id (an attachment id's shape with a zero time part, which no stored attachment has), and Preview draws it from the browser's copy. Create sends the text without the held references, then each held file to the new ticket with its chip's progress and a status line, then one summary.update pointing each reference at its attachment, a refused or removed one taken out; a refused picture is named in the created toast, and the ticket stands. With nothing held, Create is as before. The `ui_paste_insert_only` rule stays for a ticket that exists: a held reference never reaches the server unresolved. **Verification:** Vitest for the hook and the text helpers, and the editor's held paste; a new Playwright spec, red at the base, desktop and phone.

## Part 1: BAT-65, items for the assignee, editable on the web, proposable

**Cause.** `Seed` gave every checklist item to the command's actor, so a ticket a person filed for an agent left the agent's items with the person. item.update had no proposal, so an agent refused with `not_item_owner` had no way to ask; the web's item menu held only Drop….

**Fix.**
- `Seed` takes the owner its caller names. `ticket.create` names the first of the ticket's assignees as the ticket lists them (assignees are a sorted set), or the creator when it has none. Existing items keep their owners; nothing is migrated.
- item.update is proposable: `ItemUpdateBody.proposal`, `ProposalKey` and `ProposalBody`, `ProposableOperations` and proposal.create's enum. A proposal names `key` and `id`; proposal.create refuses an item its workspace does not hold (422 `invalid_reference`), names the version it changes, and says what approving it does ("On PA-7's item i_…, reword it to "…", give it to rev-1"). It is stale once the item moves.
- An agent's `not_item_owner` names proposal.create of item.update, with the path, the params and the propose scope, as its fix.
- A person who may change the item approves it: `canApprove`, `whoCanApprove` and Approve's rows (`internal/proposal/needs.go`) take an admin or member of the workspace for item.update, an admin for everything else. The hook still refuses any approver but a person's web session.
- **Deviation from the follow-up plan's registry rule:** `validateProposable` took only floor writes. item.update is a write a token reaches, since an agent changes its own items. The rule now takes a write a web session sends, and one a token reaches must declare `human_only`, the hook's refusal of an agent's approval. The API's floor test lists item.update as the one proposable operation off the floor.
- The web's item menu holds Edit… above Drop…. Its dialog reads the item whole (a row's text may be cut), offers the ticket's members and roles as owner (an owner is changed, never cleared), and sends only what changed, against the version it read. `PROPOSAL_ROUTES` and `OPERATION_LABELS` name item.update.

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| `TestTemplateSeedsItems` (template), extended: the assigned ticket's items are rev-1's | keep | red at 3161736c's `Seed`: owner `lead` on both items |
| `TestItemUpdateProposal` (proposal, new): the fix, the proposal, its line, the agent's approval refused `human_only`, a member's Needs me and approval, stale, invalid_reference | keep | red before: proposal.create 400 `validation_failed` (operation not in the enum), and the fix named no proposal; member part red with `itemApprovers` cut to admin (pat's Needs me empty) |
| `TestValidateProposable` (registry): a token-reached write passes with `human_only`, fails without it | keep | the old rule refused the token-reached spec |
| `TestFloorSetOnlyGrows`, `TestRegistryDeclarations` (api): item.update listed | keep | red until listed |
| approvals.test.ts: routes include item.update | keep | red until the route was added |
| e2e `115-item-edit.spec.ts`, desktop and phone | keep | `item-edit-open` exists nowhere at 3161736c (`git grep` count 0) |
| `TestApprovalPathParams` (proposal, new): item.update sent to another item's id, connection.update sent to another agent's connection: 422 `proposal_mismatch`, `field` `params.<name>`, the detail naming each parameter; the proposal stays pending and the other target unchanged | keep | red at 3161736c's hook: already 422 `proposal_mismatch` (the hash covers the path), but `field` empty and the detail naming no parameter |
| `TestItemUpdateProposal`, extended: `not_item_owner` says "or a person may"; the agent's `human_only` names the member pat in `who_can` and says "a person sends" | keep | red before: "or a human may", `who_can` admins only (`[lead]`) |
| approvals.test.ts: `proposalApproveProblem` takes a member for item.update only; `itemChange` says the change in the dialog's words; `paramsText` names a ticket and an item | keep | red with approvals.ts at 995c0dbc: 2 failed of 39 |
| e2e `115-item-edit.spec.ts`, the card's test, desktop and phone | keep | red against the bundle before the card change: `item-proposal` not found (the card listed `fields.text`, `fields.owner`, `fields.done_when`) |

**The coordinator's rulings on part 1.**
- Proposable no longer implies the floor: a proposable write a token also reaches declares `human_only` on its approval, so only a person's web session approves it, and an agent never approves its own proposal.
- Any person in the workspace may change an item, so any may approve its proposal. The web says so too: `proposalApproveProblem` takes an admin or member for item.update (the session's membership), an admin for everything else. `human_only` for an item.update approval names those members in `who_can`.
- An approval whose path parameters differ from the proposal's is 422 `proposal_mismatch` naming each one, with `field` `params.<name>`, for every proposable operation. **Premise:** the refusal already held, since `ProposalHash` (`internal/core/proposal.go`) hashes the path with the body, but it named nothing ("send its body exactly as proposed.get … shows it"). The hook now compares the approval's path, which stage 7 hands it (`Cmd.ApprovalParams`), with the stored params before the hash; the hash's text names proposal.get.
- Vocabulary: `not_item_owner` says "or a person may" (item.update and the settling of items), and the hook's `human_only` says "a person sends".

**The card.** An item.update proposal's card shows "What it changes on PA-7's item", the fields in the Edit… dialog's words (Item, Owner, Done when; State, Place, Confidence, Evidence when sent), never field paths, then "Made against version" with the version the proposal was made against, as every other proposal's card shows it. Its facts read "ticket PA-7 · item i_…X0VC", not "connection". The body stays behind "The body as JSON". Test: `itemChange`'s Vitest case expects the version row (red without it at 03:06, the row missing); spec 115's card assertion reads the four rows.

**Captures.** In `hotfix-16-work/lane/shots/bat65/` with `INDEX.md`; "before" from a server and UI built from a git archive of 3161736c, "after" from the head; Slate light and Graphite dark at 1280 and 390, all in the person's view. Before: the item's "…" holds Drop… alone; Approve holds only PA-6's ticket, because `proposal.create` refuses item.update (400 `validation_failed`, the operation not among the ten) and the agent's own item.update is 403 `not_item_owner` with "ask lead" as its only fix. After: Edit… above Drop…; the Edit the item dialog (a bottom sheet at 390); the agent's "Item change" row under Approve; its card with the four rows and Approve. Spec 115's `item edit screens` test takes them, under `BATON_SCREENS`.

**Found.** `web/tsconfig.tsbuildinfo` (a TypeScript build artifact) had been committed; it is untracked and ignored. `ItemUpdateBody.proposal` was missing from namescan's map (`TestAllowlistCoversTextFields` failed); it and the proposed text fields are mapped.

## Checks (part 1)

| Check | Result |
|---|---|
| `go build ./...`, `go vet` (core, proposal, item), `gofmt -l internal tools` | ok; none |
| `go test` proposal, item, core, identity (SQLite) | ok |
| `go test` proposal, item; registry, api, template, ticket, core; app, identity, through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), three groups | ok, all ten |
| `go test ./tools/namescan/` | ok (267 text fields mapped or never stored) |
| `scripts/check-api-drift.sh` | none |
| web typecheck; Vitest `approvals.test.ts` | ok; 39 passed |
| web build (check-bundle) | ok |
| Playwright `115-item-edit.spec.ts`, desktop and phone, `--workers=2` | 4 passed |
| At be13a047 (no Go file changed since 7692e24c, so the Go suites above stand): `go build ./...`, `go vet`, `gofmt -l`; namescan | ok; none; ok |
| At be13a047: web typecheck; full Vitest `--maxWorkers=2`; web build; guard-check | ok; 92 files, 832 passed; ok; 153 cases as expected |
| At be13a047: Playwright `115-item-edit.spec.ts`, desktop and phone, `--workers=2`, with the captures | 8 passed |

## R90 triage (part 1)

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| The item change card's rows, a review | Defect in this change | the card dropped "Made against version", which every other proposal's card shows | `itemChange` adds the row; the Vitest case red without it | approvals 39 passed; spec 115 8 passed |
| Captures, first take at 390 | Defect in the capture test | full-page shots 5982 px tall, and the item's menu below the fold | viewport shots, the item centred before its menu opens | read again: the menu in frame |
| The proposal's title names the item by its id ("On PA-7's item i_01M6…, reword it to …"); at 390 the Approve row reads only "On PA-7's item i_01M6…,…" and nothing on the card says what the item reads now | Design follow-up, not fixed here | `shots/bat65/after/phone/*/03-person-approve-tab.png`, `04-person-item-proposal-card.png`; the sentence is `itemLine` in `internal/proposal/what.go` | proposed: name the item by its words, cut ("On PA-7's item \"Check the totals\", reword it to …"), the id staying in the card's facts line | for the coordinator |

## Part 2: BAT-63, the board quick view's whole entry

**Cause.** The quick view's Latest activity drew each entry as its row's excerpt clamped to two lines, with nothing that showed the rest, and the entry's time was plain text. The ticket's page read no `#entry-<id>` hash, so a link to an entry opened at the page's top.

**Fix.**
- `PeekText` (`web/src/pages/board/TicketPeek.tsx`) draws an entry's words at two lines. Where they are cut, by the clamp (`useOverflow`) or because the row's excerpt was cut (`truncated`), More sits under them. More shows the entry whole in place, read with entry.get when the excerpt was cut (a hand-off's whole is its `stopped_at`), and Less cuts it to two lines again; the button carries `aria-expanded`. An entry that fits has neither.
- The time links to `/t/<key>#entry-<id>`, underlined on hover and focus.
- The ticket's page (`web/src/pages/Ticket.tsx`), opened at `#entry-<id>`, scrolls to Activity and goes to the entry with `Stream`'s `goTo`, which focuses it, once the stream has its rows; once for each hash.
- The web only. The board's lanes are not touched, only the quick view.

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| e2e `116-peek-whole-entry.spec.ts`, More and Less: two lines (at most 41 px), More shows the end, Less cuts it again; the short entry has no More | keep | red at the base's UI: `peek-entry-text` not found |
| the same spec, the time: its href is `/t/PA-7#entry-<id>`, and the ticket's page opens at the entry, focused and in view | keep | red at the base's UI: `peek-entry-time` not found; red again with the ticket page's hash handling cut: the entry not focused |
| the same spec, the screens test (Slate light, Graphite dark), only under `BATON_SCREENS` | keep | none: captures only |

**Captures.** In `hotfix-16-work/lane/shots/bat63/`, indexed in `INDEX.md`; "before" from the base's server and UI (a scratch spec in the archive copy, never committed), "after" from spec 116's screens test; Slate light and Graphite dark at 1280 and 390, all in the person's view, on the board's quick view of PA-7 with a long note and a short one. Before: the long note cut at two lines with "…" and nothing under it; the time plain text; the ticket's page opened at `#entry-<id>` by hand shows its top (at 390 the entry is three screens down). After: More under the cut note, none under the short one; the note whole with Less; the time opens the ticket's page at Activity, the note focused and in view.

## Checks (part 2)

| Check | Result |
|---|---|
| No Go file changed in part 2: the Go suites, vet, gofmt and namescan of part 1 stand | — |
| At df9f7c1c: web typecheck; full Vitest `--maxWorkers=2`; web build (check-bundle); guard-check | ok; 92 files, 832 passed; ok; 153 cases as expected |
| At df9f7c1c: Playwright `116-peek-whole-entry.spec.ts` and `p26-ticket-peek.spec.ts` (the quick view's own spec), desktop and phone, `--workers=2` | 24 passed, 4 skipped (the screens tests, without `BATON_SCREENS`) |
| Spec 116's screens test, desktop and phone, with the captures | 4 passed |

## R90 triage (part 2)

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| None in part 2's checks | — | the runs above | — | — |
| The quick view's time reads as before (faint, no underline) until hovered or focused | Seen on reading, not a failure | `shots/bat63/after/*/*/01-person-peek-cut-entry.png` | none: its title says where it goes, and it underlines on hover and focus | — |

## Part 3: BAT-64, pictures pasted while creating a ticket

**Cause.** New ticket's Description had no uploader, since an upload goes to a ticket and there was none yet; a pasted or dropped picture was dropped with "Create the ticket, then paste images."

**Fix.**
- `useUploads(undefined, { hold: true })` (`web/src/lib/uploads.ts`) keeps a pasted, dropped or picked file in the browser, in the state `held`, under a local id: an attachment id's shape with a zero time part, which no stored attachment has. Its chip shows its own copy, "Kept in this browser until you create the ticket", and Remove.
- The editor puts a held picture's reference in at once, at the caret, and Preview draws it from the browser's copy (`LocalRef`'s `local`, a `blob:` address `pictureOf` takes, never one read from the text). The rule `ui_paste_insert_only` is unchanged for a ticket that exists.
- Create (`web/src/pages/NewTicket.tsx`) sends the text without the held references (`withoutHeld`), since the server refuses an id it does not know. It then sends each held file to the new ticket (`sendHeld`), each with its chip's progress, under a status line by the actions ("Sending 1 file to PA-7…"). Then one summary.update at version 1 points each reference at its attachment and takes out a refused or removed one (`pointHeld`). A refused picture is named in the created alert ("PA-8 created. Screenshot 04:36.png: Not attached: …"), and the ticket stands. With nothing held, Create is as before.
- If that summary edit is refused, the alert says the ticket was created and its pictures stored, but the description could not point at them.
- The other forms that make something new: none takes a picture with nowhere to go (premise).

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| `MarkdownEditorUpload.test.tsx`, "with a holding uploader": a paste uploads nothing, its reference with the local id goes in, its chip is `held`, Preview's picture is the browser's copy; `sendHeld` sends it to PA-9 and resolves stored | keep | red at the base: the reference not inserted (`expected null not to be null`) |
| the same file, `pointHeld` and `withoutHeld`: every held reference out for the create, a stored one kept; one pointed at its attachment and a refused one taken out, alt text with an escaped `]` | keep | red at the base: `withoutHeld is not a function` (3 failed of 6) |
| e2e `117-new-ticket-pictures.spec.ts`: paste, the held chip, the reference and Preview's `blob:` picture; Create; the stored summary names a real id, and the ticket's page draws its thumbnail | keep | red at the base's UI: `upload-chip` not found |
| the same spec: a refused picture named in the alert, the ticket created, its description the typed text alone | keep | red at the base's UI: `upload-chip` not found |
| the same spec, the screens test, only under `BATON_SCREENS` | keep | none: captures only |
| e2e 76's "before the ticket exists, a paste says to create it first" | delete | it asserted the hint BAT-64 removes; spec 117 covers New ticket's paste |

**Captures.** In `hotfix-16-work/lane/shots/bat64/`, indexed in `INDEX.md`; Slate light and Graphite dark at 1280 and 390, all in the person's view. Before: the paste leaves the text as typed with "Create the ticket, then paste images.", and Preview shows the typed line alone. After: the reference in Write and the held chip; the picture in Preview; the ticket's page with the picture in its description; a refused picture named in the alert over the new ticket.

## Checks (part 3)

| Check | Result |
|---|---|
| No Go file changed in part 3: the Go suites, vet, gofmt and namescan of part 1 stand | — |
| At 87b0c3ed's tree: web typecheck; full Vitest `--maxWorkers=2`; web build (check-bundle); guard-check | ok; 92 files, 835 passed; ok; 153 cases as expected |
| Playwright `117-new-ticket-pictures.spec.ts`, `76-attach-paste.spec.ts` and `p03-described-ticket.spec.ts` (New ticket's own spec), desktop and phone, `--workers=2` | 18 passed, 4 skipped (the screens tests) |
| Spec 117's screens test, desktop and phone, with the captures | 4 passed |

## R90 triage (part 3)

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| Spec 117's refused case, first run: no `status` toast | Defect in the test | an error toast is `role="alert"` | the spec reads the alert | 4 passed |
| Spec 117's refused case, second run: "home-path" expected | Defect in the test | the alert carries the refusal's first line ("the file holds 2 strings the redaction lint matched"); the rule's name is the chip's fix line | the spec expects "redaction lint" | 4 passed |
| Spec 117's screens, first run: Preview's picture not found | Defect in the capture test | Preview takes the text box's place, so the editor found by its text box was gone | the test reads `new-notes-preview` | 4 passed |
| The summary reads "revision 2" right after Create | Seen on reading, not a failure | `shots/bat64/after/*/*/03-person-ticket-with-picture.png` | none: the server refuses a reference to a picture not yet stored, so the description is pointed by one edit after the create | — |
| The attach design's view 2 still draws "Before the ticket exists" with the old hint (`docs/design/blend/attach.html:686-697`, `attach.md`) | Follow-up for the coordinator | the design page | redrawn as the held chip (the coordinator's item b, below) | — |

The coordinator accepted "revision 2" right after Create: the description is pointed by the summary edit after the create.

## The coordinator's small items (after part 3)

**(a) Remove on a held chip takes its reference out of the text.** Remove dropped the held file but left `![…](attachment:<local id>)` in the text; Create then took it out (`withoutHeld`), but the person saw a reference to nothing until then. Now Remove takes the reference out through `insertText`, so undo puts it back (`heldAt`, `web/src/lib/uploads.ts`; `dropRef`, `MarkdownEditor.tsx`). Found on the way: before the ticket exists, the Image button read "Image: attach a picture or a file to undefined"; it now reads "Image: attach a picture or a file, sent when you create the ticket".

**(b) The attach design's view 2** (`docs/design/blend/attach.html`, `attach.md`) draws "Before the ticket exists" as the held chip: the reference in the text, "Kept in this browser until you create the ticket", Remove, and an Image button that works.

**(c) An item proposal's title names the item by its words, cut to 40 characters** ("On PA-7's item "Reproduce the bug", reword it to …"), read at the time the proposal is read, as a template proposal's version is (`itemText`, `internal/proposal/what.go`). An item the ticket holds no longer is named by its id.

| Test | Grade | Red run |
|---|---|---|
| `MarkdownEditorUpload.test.tsx`, "Remove on a held picture takes its reference out of the text" | keep | red with the editor at 1327e483: `Expected "Before. "`, the reference still in (lane/vt-small-a-red.log) |
| the same file, "names no ticket on the Image button before the ticket exists" | keep | red at 1327e483: `Received "Image: attach a picture or a file to undefined"` |
| the same file, `heldAt` finds one held reference whole, or bare | keep | none: a unit of the new helper |
| `TestItemUpdateProposal` (`internal/proposal/item_test.go`): the proposal reads `PA-1's item "Reproduce the bug", reword it to` and no id | keep (changed) | red with `what.go` at 1327e483: `what "On PA-1's item i_01M6…, reword it to …"` (lane/go-small-c-red.log) |
| `TestItemLineNamesTheWords` (`internal/proposal/itemline_test.go`): words, cut words, the id when gone | keep | none: a unit of the line |

**Captures.** `hotfix-16-work/lane/shots/attach-design/{before,after}/`, the design page's view 2, "Before the ticket exists", as its reader sees it, Slate light and Graphite dark at 1280 and 390; indexed in `INDEX.md` and read. Before: the old hint and the waiting Image button. After: the reference in the box and the held chip with Remove.

**Checks for (a) and (c).**

| Check | Result |
|---|---|
| (a) The Vitest file `MarkdownEditorUpload.test.tsx`; the web typecheck | 9 passed; ok |
| (c) `TestItemUpdateProposal`, `TestItemLineNamesTheWords` on SQLite; `go build`, `go vet` and `gofmt -l` of `internal/proposal` | ok; ok; none |
| At b2830a33: full Vitest `--maxWorkers=2` | 92 files, 838 passed |
| At b2830a33: web build (check-bundle); guard-check | ok; 153 cases as expected |
| At b2830a33: Playwright `117-new-ticket-pictures.spec.ts` and `76-attach-paste.spec.ts`, desktop and phone, `--workers=2` | 14 passed, 4 skipped (the screens tests) |
| At b2830a33: `go test` `internal/proposal` and `internal/app`, SQLite | ok, both |
| At b2830a33: the same through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), `-timeout 30m` | ok, both |
| At b2830a33: `go test ./tools/namescan/` | ok |

## Part 4: R209 item 3, open questions close with the ticket (BAT-54)

**Premise, confirmed.**
- A move into done or closed tells the waits and items, not the entries: `moved()` (`internal/ticket/transition.go:872`) calls the wait source's `CloseTicket` and `items.CloseItems`; the entry source (`EntrySource`, `internal/ticket/entries.go:129`) has no close. An open question stays `open` on a done ticket.
- Needs me's Answer rows are the open questions (`openQuestions`, `internal/entry/needs.go:154`, `state = 'open'`), so such a question stays in Needs me: BAT-54.
- The item pattern to mirror: `CloseItems` (`internal/item/item.go:268`) drops open items with the move's seq and restores on a reopen those whose seq is the reopen's `LeftSeq`.
- The move's reply lists waits and items only (`effects()`, `transition.go:914`; `TicketTransitionOut`, `internal/api/ticket.go:222`).
- An answered question collapses to a line with its why (`why()`, `internal/entry/model.go:236`); the blend's pages draw an answered question as a whole card too (`replies-mark.html` view 3), so the whole card in `replies-done.html` view 2 is the pages' way of drawing, and a closed question collapses as an answered one does.

**The coordinator's rulings.** "Closed with the ticket" is a new question state, `closed`. A done or closed move makes each open question `closed`, recording the close's event seq; a reopen restores exactly those, matched by that seq. Needs me leaves `closed` out. The move's reply gains `questions: {ids, count}`, read by its own query.

**Plan.** The entry source gains `CloseQuestions` (an optional interface, as `ItemsBlocking` is), called by `moved()` beside `CloseItems`. Each question's `entry.state_set` records `closed_seq`, the move's seq, so no column is added (`entry.state` has no CHECK); a reopen reads each closed question's last `entry.state_set` (the `event_object` index) and restores those whose `closed_seq` is `LeftSeq`. `why()` collapses a closed question with the reason `closed`; the web reads it "closed with the ticket"; the move's toast counts the questions. A guard, `question_close_with_ticket`, makes the red run.

**The coordinator's rulings on the build.** The closed question collapses, as an answered one does; its line names the state and the time. The toast stays "PA-7 moved to wont-fix. 2 open questions closed with it.", and spec 118 closes through wont-fix. A question's wait closed with the ticket reopens with its question. Done, then another closed state, then a reopen leaves the questions closed, as items: a known edge, below.

**Cause.** A move into done or closed told the waits and items, never the entries, so a question stayed `open` on a done ticket and in Needs me (BAT-54). The ticket's close cancelled the waits of its own ticket, a question's among them, and nothing reopened a cancelled wait; a wait from another ticket on the question stayed open on a question no one could answer.

**Fix.**
- `CloseQuestions` (`internal/entry/closewith.go`), called by `moved()` (`internal/ticket/transition.go`) before the ticket's own waits are cancelled: each open question moves to `closed` by an `entry.state_set` recording `closed_seq` (the move's seq) and, as its reason, the state the move entered. A reopen out of that state opens exactly those whose `closed_seq` is `LeftSeq`.
- The waits on each such question, from any ticket, close as `wait.closed` with "question closed with its ticket" (`wait.CloseWith`, `internal/wait/add.go`), each satisfied by its own event; the reopen opens those closed after `LeftSeq` again (`wait.ReopenWith`, through `reopenFrom`, as P-01's ticket waits). The wait audit accepts it unchanged: `wait.reopened` follows a satisfied wait.
- `why` gives a closed question `reason: closed`, `actor` and `state` (the state the move entered); entry.get gives it no `reason`. Needs me leaves `closed` out. ticket.transition's reply gains `questions: {ids, count}`, and its summary names the questions.
- The web: the collapsed line reads "closed with the ticket when lead moved it to wont-fix · 05:58", whole (it wraps rather than cuts, `.why[data-reason='closed']`); the badge reads "closed with the ticket"; the filter's state row gains "Closed with the ticket"; the move's toast adds "2 open questions closed with it." or "2 questions opened again with it." (`movedText`, `web/src/lib/workflow.ts`); an `entry.state_set` event reads "closed e_… with the ticket" and "opened e_… again with the ticket" (`describeEvent`).
- **Checked, unchanged.** The ticket's History lists the ticket's and summary's own events only, so it shows the move ("moved from backlog to wont-fix, setting won't fix reason") and no question line, as for the items a close drops; the questions' close reads in Activity. The CLI prints the operations' own words: `baton ops ticket.transition` gives the new summary, and `entry.list --state` lists `closed`; wait.add on a closed question answers "Question e_… is closed already; only an open question can be waited on."
- **Known edge (not fixed).** Done, then another done or closed state, then a reopen: the reopen's `LeftSeq` is the second move's, so the questions (and the items) closed at the first stay closed, and so do their waits.

**Tests.**
| Test | Grade | Red run |
|---|---|---|
| `TestQuestionsCloseWithTheTicket` (`internal/entry/closewith_test.go`), both engines, two rounds: the close's reply counts 2, both `closed` with why closed by lead to wont-fix and no reason, `state=closed` lists them, Answer drops to 0; the waits on a question from its own ticket and another close; the reopen opens both questions and both waits, and leaves the withdrawn one withdrawn; the audit passes | keep | red with the guard off: no questions in the reply (`lane/go-p4-red.log`; the guard run below on both engines); red before the wait and state change: why.state empty, the other ticket's wait open, the own ticket's wait cancelled after the reopen (`lane/go-p4-wait-red.log`) |
| Vitest `whyText` and `runText` (`web/src/lib/entries.test.ts`): "closed with the ticket when lead moved it to done · 14:40", and with no actor; "2 closed with the ticket" | keep | red before the change: "closed with the ticket when lead moved it" (`lane/vt-p4b-red.log`) |
| Vitest `describeEvent` (`web/src/lib/events.test.ts`): the close and the reopen of a question | keep | red before: "set closed e_…8X9Y" (`lane/vt-p4b-red.log`) |
| Vitest `movedText` (`web/src/lib/workflow.test.ts`) | keep | red before: no questions sentence (`lane/vt-p4-red.log`) |
| e2e `118-questions-close-with-ticket.spec.ts`, desktop and phone: the toast, both lines whole with the state and time, expanded "closed by lead", Needs me, the reopen's toast and open cards | keep | red at the base: the toast without the questions sentence (`lane/e2e118-red-base.log`); red at the earlier bundle: the line cut, `scrollWidth > clientWidth` (`lane/e2e118-whole-red.log`) |
| the same spec's screens test, only under `BATON_SCREENS` | keep | none: captures only |

**Captures.** In `hotfix-16-work/lane/shots/r209-3/`, indexed in `INDEX.md`; "before" from the base's server and UI (a copy of spec 118 in the archive, never committed), "after" from spec 118's screens test; Slate light and Graphite dark at 1280 and 390, all in the person's view (lead). Before: after the move the questions stay open cards with Reply, the side panel says 2 open, Needs me lists the question. After: the toast counts the questions; each question is a line naming who moved the ticket, to which state and when; Needs me's Answer is empty; the reopen's toast says they opened again, and they are open cards again.

## Checks (part 4)

| Check | Result |
|---|---|
| At a9d25349: go build, vet (entry, wait, ticket, api), gofmt | ok |
| At a9d25349: go test `-count=1 -timeout 30m` of internal/entry, wait, ticket, api, app on SQLite | ok, 5 packages |
| The same on PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | ok, 5 packages |
| `scripts/guard-check.sh ./internal/entry` on both engines | 55 cases as expected, `question_close_with_ticket` failing on SQLite and PostgreSQL with the guard off |
| namescan; gen-api and check-api-drift | ok; none |
| web typecheck; full Vitest `--maxWorkers=2`; build (check-bundle); guard-check | ok; 92 files, 841 passed; ok; 153 cases as expected |
| Playwright `118-questions-close-with-ticket.spec.ts` and `23-selects.spec.ts` (the filter's new state row), desktop and phone, `--workers=2` | 118: 2 passed; 23: 4 passed; the screens tests skipped without `BATON_SCREENS`, then 4 passed with the captures |

## R90 triage (part 4)

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `TestQuestionsCloseWithTheTicket`'s reply check after the waits were added: one question id, count 2 | The test: the reply's budget cuts ids, last first, and keeps the counts | `lane/go-p4-wait-red.log`'s first run | the test checks the count and that the ids are a prefix | green |
| Spec 118 on the History lines | The test's premise: the ticket's History lists the ticket's own events only | `lane/e2e118-23.log`'s second run | the History assertion dropped; the History is a capture, and `describeEvent` keeps its Vitest | green |
| The closed line cut at 1280 and 390 ("…moved it to wo…"), and a "Reason wont-fix" row when expanded | Found on reading the captures | the first after set | the line wraps; entry.get gives a closed question no reason; the spec checks the line is whole | green, retaken |

## Part 5: a question wait closed with its ticket reads so (R209 item 3)

**The coordinator's ruling.** A question wait closed with its ticket reads differently from an answered one, in wait.list's words and the Waits panel: "its question closed with the ticket", never "answered".

**Premise.** `wait.CloseWith` (`internal/wait/add.go`) closes such a wait as `satisfied`, by its own `wait.closed` event, with no reason on the row (`closeWait`, `internal/wait/wait.go:289`). So wait.list's row said only `satisfied`, and wait.get added `closes_when` "closes when question e_… is answered by its addressee" (`closesWhen`, `internal/wait/handlers.go`): together they read as answered. `wait.close` refuses a question wait (`reserved_wait_kind`), so a satisfied question wait whose closing event is `wait.closed` is one closed with its ticket. The Waits panel lists open waits only (`WaitsBlock.tsx:184`, `state: 'open'`); a closed wait shows there only in the cancel or withdraw dialog, when it closed while the dialog was open (`closedWords`).

**Fix.**
- wait.get and wait.list's rows gain `closed_why`, "its question closed with the ticket" (`closedWhy`, `internal/wait/handlers.go`; guard `wait_closed_why`), and wait.get then has no `closes_when`. A wait its answer satisfied, or one open again after the reopen, has no `closed_why`.
- The Waits panel's dialog says "This wait closed meanwhile: its question closed with the ticket, so there is nothing to withdraw." in place of "lead closed this wait meanwhile" (`closedWords`).

**Tests.**

| Test | Grade | Red run |
|---|---|---|
| `TestQuestionsCloseWithTheTicket` (`internal/entry/closewith_test.go`), both engines: after each close, wait.get and the wait.list row (`state=all`) of both waits say `closed_why` "its question closed with the ticket" and wait.get has no `closes_when`; after each reopen, no `closed_why` and `closes_when` again; after an answer, both satisfied with no `closed_why` | keep (extended) | red with `BATON_GUARD_OFF=wait_closed_why`: `closed_why ""`, `closes_when "closes when question e_… is answered by its addressee"` at lines 108 and 111 (`lane/go-w-red.log`; that log also holds the audit failure below, from the test's first draft) |
| Vitest `closedWords` (`web/src/pages/ticket/WaitsBlock.test.ts`): the question wait's words, with neither "answered" nor the mover's handle; a wait its condition closed names who closed it | keep | red before the change: "lead closed this wait meanwhile…" (`lane/vitest-w-red.log`) |

**Captures.** None taken: the panel's only new words are in the dialog that a wait closing while it is open shows, a race no capture shows without a staged second session, and the rest is the API's JSON, which the test reads.

## Part 6: R209 item 4, an agent's note where a question to it is open

**Premise.** entry.append's reply was the entry's id, type, state and version, its event and its marks (`EntryAppendOut`, `internal/api/entry.go:254`); nothing told an agent that a note leaves a question to it open. The design is `replies-agent.html` view 01 (question 4, option A): the note kept, with `warnings: [{code: question_open, field: type, detail}]` in config.validate's shape (`problem.Violation`).

**Fix.** `questionOpen` (`internal/entry/questionopen.go`; guard `question_open_warning`), from `appendApply` for a note: when the writer is an agent and an open question on the ticket asks it, by its handle or by a role it acts as (`heldRoles`), the reply carries one `question_open` warning on `type` naming the newest such question, its asker, its time (UTC), its words (cut to 120 bytes, on one line) and the call that answers it, and how many more ask it: "lead's question e_… of 13:20 UTC asks you and is still open: "What is the exact command?" A note does not answer it. Answer with type answer and fields.target e_…." The note is kept and the question stays open. A person's note, an agent asked nothing, and a question with no addressee give no warning.

**Tests.**

| Test | Grade | Red run |
|---|---|---|
| `TestNoteWarnsOfAQuestionOpen` (`internal/entry/questionopen_test.go`), both engines: no warning before a question; impl-1's note with lead's question open kept, the question still open, one `question_open` on `type` with the asker, id, words on one line and the answering call; impl-2's and lead's notes none; a newer question to `role:implementer` named first, "asks role implementer, which you act as", "1 more question to you is open on this ticket."; none once both are answered; the audit passes | keep | red with `BATON_GUARD_OFF=question_open_warning`: "warnings []; want one" (`lane/go-4-red.log`) |

**Captures.** None: `replies.md`'s table leaves the ticket page, Needs me and the phone out of question 4, as no person's view differs; the agent's side is the reply's JSON, which the test reads whole.

## Checks (parts 5 and 6)

| Check | Result |
|---|---|
| At 1bd30dd4: go build, vet (all packages), gofmt | ok |
| At 1bd30dd4: go test `-count=1 -timeout 30m` of internal/entry, wait, api, app on SQLite | ok, 4 packages (`lane/go-p5-sqlite.log`) |
| The same on PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | ok, 4 packages |
| namescan; gen-api and check-api-drift | ok; none (`lane/drift-p5.log`) |
| web typecheck; Vitest `WaitsBlock.test.ts` | ok; 7 passed |
| `scripts/guard-check.sh ./internal/entry` on both engines | 59 cases as expected, `wait_closed_why` and `question_open_warning` failing on SQLite and PostgreSQL with the guard off (`lane/guard-go-p5.log`) |
| full Vitest `--maxWorkers=2`; build (check-bundle); web guard-check | 92 files, 843 passed; ok; 153 cases as expected |
| Playwright | none owed: no spec touched |

## R90 triage (parts 5 and 6)

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `TestQuestionsCloseWithTheTicket`'s audit after the answer: "ticket t_…: updated_seq is 29, its events say 30" | Found, earlier than this batch: an answer that closes its question runs `questionMoved` (`internal/entry/append.go:523`), whose `wait.satisfied` touches the ticket at its own event, before `ticket.Touch` (`append.go:534`) sets the ticket back to the answer's event; so an answer that satisfies a wait of its own ticket leaves `updated_seq` behind its last event, and the ticket replay check fails. The same order is at the batch's base, 3161736c (`internal/entry/append.go:523` and `:534` there) | `lane/go-w-green.log`'s first run, and `lane/go-w-red.log` | fixed in part 7 (6df5a18c) | green |

## Part 7: an answer that satisfies a wait of its own ticket keeps the ticket audit

**Ruling.** The coordinator's: fix the defect part 6 found, before items 5, 2 and 1; Touch at the latest event; a test runs the audit after the answer step and fails without the fix.

**Cause.** `appendApply` (`internal/entry/append.go`) closed the question and ran `questionMoved`, whose `wait.satisfied` event touches the wait's ticket at that event (`internal/wait/wait.go`, `closeWait`), and only then ran `ticket.Touch` at the answer's own, earlier event, so the ticket's `updated_seq` went back one event.

**Fix.** The entry touches its ticket at its own event before the waits it closes touch theirs, so `updated_seq` ends at the command's latest event. Guard `answer_touch_latest` puts the Touch back after them.

**Test.** `TestQuestionsCloseWithTheTicket` runs `w.Check(t)` after the answer. Red before the fix (`go test ./internal/entry -run TestQuestionsCloseWithTheTicket$`): "ticket t_…: updated_seq is 29, its events say 30". Grade: keep (one assertion added to an existing test). Guard cases in `internal/entry/guardcases.txt` on both engines.

## Part 8: R209 item 5, a note that looks like a decision's answer points to its card (BAT-48)

**Premise.** The design is `replies-compose.html`'s view "The composer when a decision waits on lead" (the `.c-open` line under the editor's tools: "PA-D14 waits on your answer: <question>" and Answer on its card) and the next view (the card over the ticket with "Go" in its comment; the person still chooses an option; Send waits for one); `replies-mark.html`'s "A note's menu: Answer PA-D14 with these words…" ("Opens its card; you choose an option"). The card in place was `InPlaceCard` in `web/src/pages/ticket/DecisionsBlock.tsx`, not exported; its draft starts in `useSingleCard` (`web/src/pages/decide/useCard.ts`). The server needs nothing: `entry.append` never takes a note as a decision's answer.

**Fix (web only).**
- `useDecisionsWaitingOnMe(block)`: the ticket's open or delegated decisions in the viewer's `waiting_on: 'me'` queue, not asked by the viewer and not waiting for a ratification.
- The inline composer, in use, shows one line per such decision over its bar, as the design's `.c-open`; Answer on its card opens the card over the ticket with the typed words in its comment.
- The viewer's own note's menu lists "Answer PA-D1 with these words…" ("Opens its card; you choose an option") first, with the note's words.
- `InPlaceCard` is exported and takes the carried comment and where focus returns; `useSingleCard` takes a starting comment. No option is chosen for the person.

**Tests.** Spec 119 (`web/e2e/119-decision-note.spec.ts`), desktop and phone: the line and its words; the card's comment holds "Go", no option chosen, Send disabled with "Nothing chosen yet.", the decision still open; option B sent, the decision answered with comment "Go"; a note posted while the decision waits stays a note, and the decision stays open; its menu offers the words to the card; impl-1's note offers nothing of the kind. Red at the base, 3161736c (`lane/e2e119-red-base.log`): the first test fails at the line (count 0), the second times out on the menu item. Grade: keep both.

**Captures** (`lane/shots/r209-5/{before,after}/{desktop,phone}/{slate-light,graphite-dark}/`, INDEX.md). Every view is lead's, the person the decision waits on (the owner's view):

| file | before (3161736c) | after |
|---|---|---|
| 01-person-composer-decision-line | the composer with "Go" and no line | the line "PA-D1 waits on your answer: Ship the export…" with Answer on its card, over the bar; at 390 the button wraps under the words |
| 02-person-card-with-words | does not exist | the card "Answer PA-D1" over the ticket, "Go" in Comment, "Nothing chosen yet." |
| 03-person-note-menu | lead's note's menu: Withdraw, Supersede | "Answer PA-D1 with these words…" first, then Withdraw, Supersede |
| 04-person-card-from-panel | the card from the panel's Answer, comment empty | not taken |

Read: after desktop slate-light 01, after phone graphite-dark 01, after desktop graphite-dark 03, and the failing run's desktop card.

## Checks (parts 7 and 8)

| Check | Result |
|---|---|
| At 6df5a18c: go build, vet (entry), gofmt | ok |
| go test `-count=1 -timeout 30m` of internal/entry, wait, app on SQLite and PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | ok, 3 packages (`lane/go-touch.log`) |
| `scripts/guard-check.sh ./internal/entry` on both engines | 61 cases as expected, `answer_touch_latest` failing on SQLite and PostgreSQL with the guard off (`lane/guard-touch.log`) |
| At 74cba51e: web typecheck; build (check-bundle); full Vitest `--maxWorkers=2`; web guard-check | ok; ok; 92 files, 843 passed; 153 cases as expected |
| Playwright spec 119, desktop and phone, `--workers=2` | 4 passed; screens 4 passed |
| At 8e3df3ad: namescan | ok (`lane/namescan-p7.log`) |

## Part 9: the coordinator's rulings on item 5

**Rulings.** Accepted: the line shows only while the composer is in use. At most two lines, then one "and N more decisions wait on you" linking to Decide's queue for this ticket. When the card is sent with the composer's words as its comment, the composer clears; a draft is never left behind. Each gets a Vitest case.

**Premise** (at ed092553).
- The lines are drawn for every decision, gated by `open` (in use, typed, a confidence or an error), in `InlineComposer`'s footer (`web/src/pages/ticket/Composer.tsx:534-546`).
- Decide's queue has no ticket filter: decision.list takes `waiting_on`, `workspace`, `urgency`, `kind`, `state` and `q` (`internal/api/decision.go:798-809`), and `q` searches `search_text`, which holds no ticket key (`searchText`, `internal/decision/raise.go:725-751`). Decide reads `tab`, `ws`, `urgency`, `kind`, `q` and `open` (`web/src/pages/Decide.tsx:110-114, 209`). A ticket's decisions are those with an open decision wait on it, or with a decision entry on it (`Current`, `internal/decision/current.go:36-75`); a decision may also be about it (`decision_about`, `internal/decision/about.go:83-100`).
- The card's draft starts with the words (`useSingleCard`, `web/src/pages/decide/useCard.ts:49`), which takes an `onSent` that `InPlaceCard` never passes (`web/src/pages/ticket/DecisionsBlock.tsx:282`). The composer's `reset` empties the draft (`Composer.tsx:155-160`) but is not reachable from the page, and leaves its pictures.

**Plan.** decision.list takes `ticket`: the decisions that block it (an open wait) or that it is about, in the candidates' SQL so the cursor holds. Decide reads `ticket`, sends it, and shows it as a filter with a way to clear it. The composer draws the first two lines and then the "and N more" line linking to `/decide?ticket=<key>`. `InPlaceCard` takes `onSent`; the page clears the composer (its words and pictures) when a card opened from the composer is sent. **Verification:** a Go test red without the filter; a Vitest of the composer (no line out of use, two lines and the more line, clear) red at ed092553; spec 119 extended (the composer empty after Send).

**Fix.**
- decision.list takes `ticket` (`DecisionListIn.Ticket`): only that ticket's workspace is read, and the candidates' SQL keeps the decisions with an open decision wait on the ticket or about it; the cursor's fingerprint names it. Guard `decision_ticket`.
- Decide reads `ticket=`, sends it with the queue or the search, counts it among the filters on, and shows "For PA-7" with Every ticket, which clears it.
- The composer draws the first two lines (`COMPOSER_DECISIONS_MAX`), then "and N more decision(s) wait(s) on you", a link to `/decide?ticket=<key>`.
- `useSingleCard`'s `onSent` hears the comment it was sent with; `InPlaceCard` takes `onSent`; the ticket page, for a card opened from the composer and sent with a comment, calls the composer handle's new `clear(sent)`: the draft starts again as a note, and the pictures the sent words do not cite are withdrawn, as posting does. A comment emptied before Send took none of the words, and the composer keeps them.

**Tests.**
- `TestTicketQueue` (`internal/decision/queue_test.go`), both engines through `testenv.ForEach`: lead's queue for one ticket holds the decision blocking it and the one about it, not another ticket's; without `waiting_on` the answered one no longer blocks and is left out; a ticket of another workspace lists none. Red with the guard off (`BATON_GUARD_OFF=decision_ticket go test -tags guardtest`, `lane/go-p9-red.log`): "lead's queue for PA-1: map[PA-D1 PA-D2 PA-D3]; want PA-D1 and PA-D2". Grade: keep.
- `web/src/pages/ticket/ComposerDecisions.test.tsx`, one case per ruling: no line out of use, one in use; two lines and "and 1 more decision waits on you" to `/decide?ticket=PA-7` (and "2 more decisions wait"); Answer on its card carries "Go", and `clear("Go")` empties the text. Red against ed092553's composer (`lane/vt-p9-red.log`): the two new rulings' cases fail; the accepted one passes there, as it should. Grade: keep all three.
- Spec 119: the first test ends with the composer empty after Send; a new test raises three decisions on the ticket and one on another, follows the more line to Decide, sees only the ticket's three, and Every ticket brings the other back. Not run red at ed092553 (the Vitest and Go cases carry the red). Grade: keep.

**Captures** (`lane/shots/r209-5r/after/`, INDEX.md), lead's view, the owner's: 05 the two lines and the more line; 06 Decide for the ticket (on a phone "For PA-7" was not in the frame; part 10 moves it to the head and retakes 06); 07 the composer empty after the card was sent. After only: the before is part 8's `r209-5/after`.

## Checks (part 9)

| Check | Result |
|---|---|
| go build, gofmt, vet (decision, api) | ok |
| go test `TestTicketQueue`, `TestWaitingOnMe`, `TestSearchFindsWhy` (both engines in-test) | ok (`lane/go-p9-green.log`) |
| gen-api; check-api-drift | wrote openapi.json and schema.d.ts; no drift (`lane/drift-p9.log`) |
| web typecheck; build (check-bundle) | ok; ok |
| Vitest `ComposerDecisions.test.tsx` | 3 passed |
| Playwright spec 119, desktop and phone, `--workers=2`, captures on | 14 passed |
| Owed: go test of decision, api and app on SQLite and PostgreSQL; guard-check of ./internal/decision on both; full Vitest; web guard-check; namescan | run after part 10's rulings; see Checks (part 10) |

## Part 10: the coordinator's rulings on part 9's questions

**Rulings.**
- One definition of the decisions that wait on a ticket: an open decision wait on it, a decision about it (`decision_about`), or a decision entry on it. decision.list's `ticket=` uses it, and the composer's lines and its "N more" read from the same server set, so the count and Decide always agree. Test the three kinds.
- The cited picture stays: when the card is sent with the composer's words, a picture those words cite is cited by the answer's comment, so it is not left over and `clear(sent)` keeps it.
- On a phone, Decide opened with `ticket=` shows "For PA-7" and Every ticket in view on arrival.

**Premise** (at 716f34a2).
- `ticket=` kept the decisions with an open decision wait on the ticket or about it, not those with a decision entry on it (`candidates`, `internal/decision/read.go:723-731`). `Current` reads open waits and decision entries, not `decision_about`, and holds at most three with text (`internal/decision/current.go:36-75`, `CurrentWithText`).
- The composer's decisions were the ticket block's (`Current`) intersected with the viewer's whole `waiting_on=me` queue (`useDecisionsWaitingOnMe`, `web/src/pages/ticket/DecisionsBlock.tsx:261-265`): a decision about the ticket was on Decide for the ticket but not counted by the composer, and past three the block's cut undercounted.
- On a phone the ticket's filter sat in `filters`, inside the folded Filters at the page's foot (`web/src/pages/Decide.tsx:363-378, 504-505, 675-678`).

**Fix.**
- `candidates` adds the third kind: a decision with a `decision` entry on the ticket (the predicate `Current` reads). The parameter's doc says the three kinds; gen-api.
- `useDecisionsWaitingOnMe(ticket)` reads decision.list `waiting_on=me&ticket=<key>`, less what the viewer asked and what waits for a ratification, as Decide's Decide tab counts them. The composer's lines, its "N more" and a note's menu read it; they take only a key and a question.
- On a phone (the filters folded), the ticket's chip sits at the head, under the tab's line and over the queue; the folded Filters count only the selects.
- The parameter takes the ticket key's pattern (`api.PatternTicket`): the owed `TestPatternsMatchTags` failed on part 9's pattern, which `api.Patterns` did not list (3089792e).

**Tests.**
- `TestTicketQueue`, both engines: without `waiting_on`, the ticket's set is the three kinds, the answered decision kept by its decision entry. Red before the clause (`lane/go-p10-red.log`): "PA-1's decisions: map[PA-D1: PA-D2:]; want PA-D1 (its wait), PA-D2 (about it) and PA-D4 (its entry)". The guard `decision_ticket` still fails it on both engines. Grade: keep.
- Spec 119's "past two decisions" test: the third decision is about the ticket, not blocking it; the composer counts it ("and 1 more decision waits on you"), and on arrival at Decide "For PA-7" and Every ticket are in the viewport. Red at 716f34a2's web (`lane/e2e119-p10-red.log`): desktop and phone fail at the more line (not found: the about one was not counted). Red without the head chip (`lane/e2e119-p10-red-phone.log`): desktop passes, phone fails `toBeInViewport` on `filter-ticket`. Grade: keep.

**Captures** (`lane/shots/r209-5r2/after/`, INDEX.md), lead's view, the owner's, spec 119's screens taken again: 06 on a phone now shows "For PA-7" and Every ticket at the head, over PA-D1's card. Read: phone graphite-dark 06; desktop slate-light 07 (the composer empty after Send, its two remaining lines shown because it keeps focus, so it is in use).

## Checks (part 10)

| Check | Result |
|---|---|
| At 3089792e: go build, vet (decision, api), gofmt | ok |
| go test `-count=1 -timeout 30m` of internal/decision, api, app on SQLite | ok, 3 packages (`lane/go-p10-sqlite.log`); at 506c19ce api failed `TestPatternsMatchTags`, fixed at 3089792e |
| the same on PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | ok, 3 packages (`lane/go-p10-pg.log`) |
| `scripts/guard-check.sh ./internal/decision` on both engines | 150 cases as expected; `decision_ticket` fails on both with the guard off; `supersede_once` ok* as before (`lane/guard-p10.log`) |
| gen-api; check-api-drift | no drift (`lane/drift-p10.log`) |
| web typecheck; build (check-bundle) at 506c19ce | ok; ok |
| full Vitest `--maxWorkers=2` | 93 files, 846 passed (`lane/vt-p10.log`) |
| web guard-check | 153 cases as expected |
| Playwright spec 119, desktop and phone, `--workers=2`, captures on | 14 passed (`lane/e2e119-p10.log`) |
| namescan | ok (`lane/namescan-p10.log`) |

## Part 11: R209 item 2, Mark answered with what was said (the server; the web is next)

**Premise** (at e6ea1729).
- Only the asker moved a question to answered (`Authorize`, `internal/entry/setstate.go:158`, `case api.EntryWithdrawn, api.EntryAnswered: ok = mine`), and who_can named the asker alone (`whoCanMove`, `:51`).
- The answer had to be an `answer` entry targeting the question (`setRules`, `:314-324`); a note or a status written since could not close it.
- D60 B (`docs/phase-2/coordinator-rulings-2026-10-13.md:2507`): the asker or the one asked marks a question answered with an entry already written. The design (`replies-mark.html`): any entry written since the question by anyone but its asker, of any type, newest last.

**Fix (server).**
- `Authorize`: answered is for the asker or the one asked (`askedOf`): the addressee by handle, a holder of its role, or a human for `any_human`. Guard `answered_by_asked`. The refusal says "Marking a question answered is for its asker (impl-1) or the one asked (lead)", and who_can names both (a role as `roles`, any_human as `kind: human`); entry.get's moves say the same.
- `setRules`: `answer` names any entry of the ticket written since the question, not withdrawn; the asker's own stays refused (`asker_self_answer`). Guard `answered_any_entry`.
- entry.set_state's `answer` doc says so; gen-api, no drift.

**Tests.** `TestMarkAnsweredWithWhatWasSaid` (`internal/entry/review_test.go`), both engines: rev-1 (neither) refused 403 with both named; an entry older than the question refused 422; lead, the one asked, marks it with their own note "Done."; the asker marks a second question with rev-1's note. Red with each guard off (`-tags guardtest`): `answered_by_asked`, lead refused 403 (`lane/go-p11-red-answered_by_asked.log`); `answered_any_entry`, the note refused as "no answer to" (`lane/go-p11-red-answered_any_entry.log`). Four guardcases rows. Grade: keep. `TestAskerCannotAcceptOwnReply` and entry_test's "the asker accepts" still pass unchanged.

**Not yet built (the next lane):** the web half: Mark answered… on the question's menu (asker: "With an entry written since, by anyone but you"; the one asked: "With your status of 14:20, or another entry since"), its dialog "Mark your question answered" listing the candidates newest last, Needs me's row, and the answered question's line "answered by impl-2's note of 13:24 · marked by lead, 14:22" with the note's "answers lead's question of 13:20". No captures yet.

## Checks (part 11, the server)

| Check | Result |
|---|---|
| At 7c01185b: go build, vet (entry, api), gofmt | ok |
| go test `-count=1 -timeout 30m` of internal/entry, app on SQLite; on PostgreSQL 17 | ok, 2 packages each (`lane/go-p11-sqlite.log`, `lane/go-p11-pg.log`) |
| `scripts/guard-check.sh ./internal/entry` on both engines | 65 cases as expected (`lane/guard-p11.log`) |
| gen-api; check-api-drift | no drift (`lane/drift-p11.log`) |

## Part 12: the coordinator's rulings on part 11, and Mark answered… on the web

**Rulings.** "This answers…" on an entry's menu is built with item 2; "impl-2 is told" is slice 3's notice (a follow-up joined at slice 3's integration; entry.state_set carries what it needs); the composer's count past 50 reads "50+"; the Decisions panel keeps its own definition; the role and any_human branches of who may mark get tests.

**Premise** (at 0df80193).
- The composer read one page of 50 (`useDecisionsWaitingOnMe`, `web/src/pages/ticket/DecisionsBlock.tsx:264-267`) and counted what it read (`Composer.tsx:563-569`): past 50 it undercounted.
- `TestMarkAnsweredWithWhatWasSaid` covered the addressee by handle only; `askedOf`'s role and any_human branches (`internal/entry/setstate.go:82-96`) and `whoCanMove`'s (`:52-65`) had no test.
- The web offered only `answer` entries targeting the question (`moveCandidates`, `web/src/lib/entries.ts:315-316`), as "Accept an answer" (`:341`), from a select of `entry.answers` (`EntryMenu.tsx`, MoveForm).

**Fix.**
- The hook returns the rows and `cut` (a `next_cursor`); the composer's line reads "and 50+ more decisions wait on you" when cut (13ef224a).
- `moveCandidates('answered')`: any entry since the question, of any type, by anyone but its asker, not withdrawn. The question's menu offers "Mark answered…", with "With an entry written since, by anyone but you" for the asker and "With your status of 14:20, or another entry since" for the one asked; its dialog is "Mark your question answered" (or "Mark impl-2's question answered"), the subject "“…” · to lead · 13:02", a radio list newest last (author, type, time, words), the one asked's own newest chosen first, and the note "The question shows “answered by …”" (1e5ece06).

**Tests.**
- `TestMarkAnsweredByRoleOrAnyHuman` (`internal/entry/review_test.go`), SQLite: impl-2 refused with who_can roles [reviewer]; rev-2, a reviewer, marks it; rev-1 refused for any_human with who_can kind human; ops-1, a human, marks it. Red with `answered_by_asked` off (`lane/go-c11-role-red.log`: impl-2's who_can has no roles, rev-2 refused 403); red with askedOf's any_human branch returning false (`lane/go-c11-anyhuman-red.log`: ops-1 refused 403). Two guardcases rows. Grade: keep.
- ComposerDecisions "past a page of 50 the count reads 50+": red without the Composer change (`lane/vt-c11-50-red.log`: "and 48 more decisions wait on you"). Grade: keep.
- entries.test's moveCandidates case flipped: a status and a note since the question are offered; one before it, the asker's own and a withdrawn one are not. Red at the old rule (`lane/vt-c11-mark-red.log`). Grade: keep.

**The coordinator's ruling after 1e5ece06:** Mark answered…'s candidates come from the server, the entries written since the question, loaded in the stream or not.

**Premise** (at adc5e4bc). entry.list had no lower bound (`EntryListIn`, `internal/api/entry.go:279-290`; its cursor bounds a page above, `internal/entry/read.go:149-152`), so the ruling's "entry.list with the question as its lower bound" needed a parameter. The dialog read `rows`, the stream's loaded entries (`EntryMenu.tsx`, MoveForm's `sinceQuestion(selfRow, rows)`), so an entry the page had not loaded was not offered, and from Needs me (no rows) nothing was.

**Fix.**
- entry.list takes `since`, an entry of the ticket: only what was written after it, newest first, paged within the bound; the bound is part of the cursor's query; an id of no entry of the ticket is refused (2020810d).
- Mark answered… reads `entry.list since=<question> state=all`, every page, and offers what `moveCandidates('answered')` keeps; the hint "With your status of 14:20" reads the same rows; the form waits for them (af66e50e).
- This answers… on an entry's menu: for each open question of the ticket (`entry.list type=question state=open`) asked before the entry by someone else, when the viewer is its asker or the one asked (handle, role, any_human), "This answers your question of 13:20" or "This answers lead’s question of 13:02", with the question's words; a pick reads the question's version and marks it answered with the entry (8c1846d2).
- Needs me's question row offers Mark answered… beside Reply; it opens the ticket with `?answered=<question>`, which opens the question's Mark answered… whether or not the stream has loaded it (c013cf0b).

**Tests.**
- `TestEntryListSince` (`internal/entry/entry_test.go`), both engines: since the question under state=all lists the three entries after it, newest first; current drops the collapsed status; pages of 2 within the bound; the bounded cursor is refused without the bound; an entry of another ticket is refused. Red without read.go's change (`lane/go-c12-since-red.log`: every entry of the ticket listed). Grade: keep.
- `MarkAnswered.test.tsx`, Mark answered…: entry.list since is read and its entries offered though the stream holds only the question, newest last, not the asker's own or a withdrawn one; the one asked's own newest chosen and sent as `answer` with the version. Red at af66e50e's parent (`lane/vt-c12-since-red.log`: entriesSince never called; no candidate). Grade: keep.
- `MarkAnswered.test.tsx`, This answers…: the asker is offered their question with its words and the pick posts answered with this entry; the one asked is offered both questions to them, named by asker; the asker's own entry and a bystander get none. Red without 8c1846d2's EntryMenu change (`lane/vt-c12-answers-red.log`: no item). Grade: keep.
- Needs me's row and `?answered=`: typecheck only; spec 120 owes its test.

**Not yet built:** the "answered by impl-2's note of 13:24 · marked by lead, 14:22" line and the note's "answers lead's question of 13:20"; spec 120 (Needs me's Mark answered… end to end with the rest) and the captures.

## Checks (part 12, so far)

| Check | Result |
|---|---|
| At 0df80193: web typecheck; build; spec 119 desktop and phone `--workers=2` | ok; ok; 6 passed, 8 screens skipped (`lane/e2e119-c11.log`) |
| At 1e5ece06: web typecheck; Vitest of entries.test and pages/ticket | ok; 9 files, 41 passed (`lane/vt-c11-mark.log`) |
| go test of `TestMarkAnswered*`, SQLite | ok (`lane/go-c11-role.log`) |
| At 2020810d: go build, vet (entry, api), gofmt; gen-api; check-api-drift | ok; no drift (`lane/drift-c12.log`) |
| At af66e50e: go test `-count=1 -timeout 30m` of internal/entry, app on SQLite; on PostgreSQL 17 | ok, 2 packages each (`lane/go-c12-sqlite.log`, `lane/go-c12-pg.log`) |
| `scripts/guard-check.sh ./internal/entry` on both engines | 67 cases as expected (`lane/guard-c12.log`) |
| full Vitest `--maxWorkers=2`; build (check-bundle); web guard-check; namescan | 94 files, 849 passed (`lane/vt-c12-full.log`); ok; 153 cases as expected; ok |
| At 8c1846d2 and c013cf0b: web typecheck; `MarkAnswered.test.tsx` | ok; 4 passed (`lane/vt-c12-answers.log`) |
| At 9562e0fb: full Vitest `--maxWorkers=2`; build (check-bundle); web guard-check | 94 files, 851 passed (`lane/vt-c13-owed.log`); ok; 153 cases as expected |

## Part 13: the coordinator's ruling on Needs me's row (replies-needs.html view B)

**Ruling.** Follow view B: the asker, at any time, or whoever marked it answered, within 10 minutes (Undo), takes an answered question back to open, recorded, and its waits reopen; Needs me's question row shows the newest entry since the question by the one asked ("Your status, 14:20: Done."); with one, Mark answered marks it in one click with an Undo toast, and without one Mark answered… opens the dialog. This answers… costing one request when a menu opens is accepted.

**Premise** (at 9562e0fb).
- A question moves only from open: `movesOf` (`internal/entry/setstate.go:20-30`) lists answered, withdrawn and superseded; `setRules` refuses any move of an entry not open (`:295-306`), and Authorize returns before its check for a move the type lacks or an entry already closed (`:176-184`), so `open` would pass Authorize for anyone.
- The body's state takes `resolved,declined,withdrawn,superseded,answered` (`internal/api/entry.go:336`), as `EntryMove.To` does (`:216`); entry.get lists moves only for an open entry (`internal/entry/read.go:310-314`).
- Apply sets `closed_at` and `closed_by` to the move's time and actor whatever the state (`setstate.go:270-273`); the entry keeps both (`model.go:47-48`), which the 10 minutes read. `questionMoved` (`internal/entry/wait.go:100-116`) satisfies a question's waits on answered by the move's event; `wait.Reopen` (`internal/wait/add.go:230-237`) reopens the waits the target's last close satisfied.
- A command's and a read's `Now` come from the server's clock (`internal/core/cmd.go:152`, `read.go:70`), the fake clock in tests.
- Needs me's question row (`questionRow`, `internal/entry/needs.go:209-235`) carries the question and its waits, nothing written since; rows fit 360 bytes in `fitRow` (`internal/needs/needs.go:266`). The web's row offers only a link, `/t/KEY?answered=<question>` (`web/src/pages/needs/rows.tsx:252`).

**Plan.** `open` joins both enums; an answered question's one move is `open`, refused for a question closed with its ticket or withdrawn; Authorize lets the asker, or the marker within 10 minutes; Apply clears the resolution and the closing fields and reopens the waits; entry.get lists the move with who_can. OwedRow gains `latest`, for the one asked's own row, fitted. The web's row marks in one click with an Undo toast when `latest` is set. Each with a test red without it; a guard for who may reopen.

**Fix.**
- entry.set_state takes `open` for an answered question: its asker at any time, or whoever marked it answered within 10 minutes (403 not_author otherwise, who_can naming the asker and, inside the window, the marker); refused 422 transition_not_allowed for a question open, withdrawn or closed with its ticket, and while its ticket is closed. The move is an entry.state_set from answered to open; the resolution, closed_at and closed_by are cleared; `wait.Reopen` opens the waits the answer satisfied. entry.get lists the move with its who_can; the event check clears the resolution on a move to open. Guard `answered_reopen` (7ff7ea05).
- OwedRow gains `latest` (entry, type, at, text cut to 80 characters): on the one asked's question row, the newest entry they wrote on its ticket since the question, not withdrawn, not the asker's, as `setRules` takes it; `fitRow` cuts its words to 40, then 12, then drops them, keeping its id. The You asked row carries none. gen-api (cadd33e7).
- The web: the row reads "Your status, 14:20: Done." under its line; Mark answered (a button) reads the question's version, marks it answered with `latest`, and toasts "impl-2’s question on PA-31 is answered by your status of 14:20." with Undo, which takes it back to open once ("… is open again."). Without `latest`, Mark answered… links to `?answered=` as before. An answered question's menu offers Reopen to whom entry.get names (de889ea9).

**Tests.**
- `TestReopenAnsweredQuestion` (`internal/entry/review_test.go`), both engines: open from open refused; after the mark the Answer count is 0 and the wait closed; entry.get's move names impl-1 and lead; rev-1 refused 403 with that who_can; lead's Undo reopens it, resolution and closed gone, three moves, count 1, the wait open; after 11 minutes lead is refused ("within 10 minutes", who_can impl-1 only) and impl-1 reopens it; withdrawn, closed with the ticket, and answered on a closed ticket are refused; after the ticket reopens the asker reopens it. Red before the change (`lane/go-c13-reopen-red.log`: 400, open not in the enum). Guard rows: `answered_reopen` and `question_wait`, both engines. Grade: keep.
- `TestQuestionRowNamesTheNewestSince`, both engines: no latest before lead writes; after rev-1's note, lead's status and lead's withdrawn note, latest is the status ("Done."); impl-1's You asked row has none; the id marks the question answered. Red without the source change (`lane/go-c13-latest-red.log`: latest nil). Grade: keep.
- `TestNeedsGoldenSizes` gains `latest` on the question row at its limits and asserts its id is kept. Red without fitRow's change (`lane/go-c13-latest-red.log`: 414 bytes). Grade: keep (merged into the existing test).
- `MarkLatest.test.tsx`: with latest, the line, a button, the POST answered with the version read, the Undo toast and the POST open with the returned version; without, the `?answered=` link. The first case red without rows.tsx's change (`lane/vt-c13-marklatest-red.log`). Grade: keep.

## Checks (part 13)

| Check | Result |
|---|---|
| At cadd33e7: go build, vet (entry, needs, api), gofmt; gen-api; check-api-drift | ok; no drift (`lane/drift-c13.log`) |
| go test `-count=1 -timeout 30m` of entry, needs, api, wait, app on SQLite; on PostgreSQL 17 | ok, 5 packages each (`lane/go-c13-sqlite.log`, `lane/go-c13-pg.log`) |
| `scripts/guard-check.sh ./internal/entry` on both engines | 71 cases as expected (`lane/guard-c13.log`) |
| At de889ea9: web typecheck; full Vitest `--maxWorkers=2`; build (check-bundle); web guard-check; namescan | ok; 95 files, 853 passed (`lane/vt-c13-full.log`); ok; 153 cases as expected; ok |

## Part 14: the rulings on part 13, the answered lines, and spec 120

**Rulings.** The You asked row's newest entry by the one asked is BAT-61's (batch 7b), not built here. An answer entry that closes a question by itself gives its author the same 10-minute Undo as Mark answered: tested, and made to hold if it did not. The menu's Reopen on an answered question gets its Vitest case. Reopening is refused while the ticket is closed (accepted).

**Premise** (at ff54ef50).
- An answer that closes its question stores `closed_by` as the command's actor id (`internal/entry/append.go:488`, `:528-530`) and satisfies the waits through `questionMoved` (`:536`); the reopen check compares the actor with `ClosedBy` within `reopenWindow` (`internal/entry/setstate.go:206`). So the Undo held already; the test pins it.
- A row's `why` carries `actor`, the closer's handle, and `at`, the close's time (`internal/entry/fit.go:94-99`); entry.get's the same (`read.go:291-294`). The collapsed line reads `whyText` and links `nameOf(why.by)`, "the Note of 13:24" (`web/src/pages/ticket/Stream.tsx:257`, `:795-835`). An answer's head names its question (`:595`, `:620`); an entry marked as a question's answer names none.
- An answered question with answers in the stream is drawn whole (`drawnCollapsed`, `web/src/lib/entries.ts:434`); one answered by a note is a collapsed line.

**Fix.**
- No server change: `TestAnswerEntryUndo` and its guard rows (9bd3c258).
- The answered line names the entry by its author, type and time and, when someone other than its author marked it, who and when: "answered by rev-1’s note of 13:50 · marked by lead, 13:50" (`answeredBy`); the entry that answered a question, other than an answer, reads "answers impl-1’s question of 13:50" in its head (`answeredQuestions`) (d3c71fd3). The line wraps whole, as the closed one does (b046c118).

**Tests.**
- `TestAnswerEntryUndo` (`internal/entry/review_test.go`), both engines: lead's answer closes impl-1's question and its wait; entry.get's move names impl-1 and lead; rev-1 refused 403; lead undoes it at 9 minutes, the resolution, closed and wait gone; a second answer, then past 10 minutes lead is refused with who_can impl-1, and impl-1 reopens it. Green before any change; red with each guard off under `-tags guardtest` (`lane/go-c14-undo-red-answered_reopen.log`: rev-1's reopen 200; `lane/go-c14-undo-red-question_wait.log`: the wait open after the answer). Guard rows: `answered_reopen` and `question_wait`, both engines. Grade: keep.
- `MarkAnswered.test.tsx`, Reopen: impl-2 sees Reopen with what it does, and it sends open with the version read; a bystander sees "Not for you: only lead or impl-2". The first red without de889ea9's menu lines (`lane/vt-c14-reopen-red.log`); the second passes there too (the menu's existing who_can). Grade: keep both.
- `entries.test.ts`: `answeredBy` (marked by someone else, by the author, the entry not loaded, another reason) and `answeredQuestions`. Red without the change (`lane/vt-c14-lines-red.log`). Grade: keep.
- Spec 120 (`web/e2e/120-mark-answered.spec.ts`), desktop and phone: (a) lead's row reads "Your status, HH:MM: Done.", Mark answered in one click, the row leaves, Undo brings it back; (b) without an entry of lead's since, Mark answered… opens `?answered=` with rev-1's note chosen; marked, the line reads "answered by rev-1’s note of … · marked by lead, …", whole, and the note's head "answers impl-1’s question of …"; the row leaves Needs me. Red against the web at 0df80193 (`lane/e2e120-red.log`: 4 failed, (a) no `needs-latest`, (b) no Mark answered… link); the whole-line assertion red at d3c71fd3 (`lane/e2e120-whole-red.log`). Green at b046c118 (`lane/e2e120.log`, 4 passed). Grade: keep.

## Captures (part 14)

`lane/shots/r209-2/{before,after}/{desktop,phone}/{slate-light,graphite-dark}/`, lead's view (the owner's): Needs me's rows, the Undo toast, the ticket's Mark answered… dialog, the answered line and the note's head. Before: the web at 0df80193 with the head's server. Index: `lane/shots/INDEX.md`, section r209-2.

## Checks (part 14)

| Check | Result |
|---|---|
| At b046c118: go build, vet (entry, app), gofmt | ok |
| go test `-count=1 -timeout 30m` of entry and app on SQLite; on PostgreSQL 17 | ok, 2 packages each (`lane/go-c14-sqlite.log`, `lane/go-c14-pg.log`) |
| `scripts/guard-check.sh ./internal/entry` on both engines | 75 cases as expected (`lane/guard-c14.log`) |
| web typecheck; full Vitest `--maxWorkers=2`; build (check-bundle); web guard-check | ok; 95 files, 857 passed (`lane/vt-c14-full.log`); ok; 153 cases as expected |
| Spec 120, desktop and phone, `--workers=2` | 4 passed, 4 screens skipped (`lane/e2e120.log`) |
| namescan | ok (`lane/namescan-c14.log`) |

## R90 triage (part 14)

- The move's toast reads "question answered." in lower case (MoveForm's `entryTitle` and the move): an existing wording, a follow-up.
- On a phone an entry's head with "answers …" or "to …" puts the time on the second line and the menu (…) on a third: the head's existing wrap, a follow-up.
- The mock draws an answered question whole with its "answered by … · marked by …" row (replies-mark.html); the stream keeps a question answered by a note as a collapsed line, with the same words. For the coordinator.

## Part 15: R209 item 1, the composer starts as an answer

**Premise** (at 1f9bc23b).
- The inline composer's type is fixed when it mounts: `useDraft` keeps `fresh(start.type)` (`web/src/pages/ticket/Composer.tsx:94`), and `InlineComposer` starts it as a note (`:450`). Its type select offers `COMPOSER_TYPES`, which has no answer (`web/src/lib/entries.ts:21`); Post reads "Ask" or "Post" (`Composer.tsx:600`). Nothing in it knows a question is open.
- An answer is sent with its question as `fields.target` (`appendBody`, `entries.ts:138-148`); the server closes the question when the writer is the one asked: its addressee, a holder of its role, a person for `any_human`, or anyone but the asker when it names nobody (`answerCloses`, `internal/entry/append.go:258`).
- The web's "the one asked" is `questionsAnswered`'s `asked`: the viewer's handle, `any_human`, or a role the viewer holds (`entries.ts:358`). The ticket's open questions are one server read, `openQuestions` (`web/src/api/queries.ts:161`).
- A posted answer already reads "Answer to impl-2’s question of 13:02" in its head (`questionName`, `web/src/pages/ticket/Stream.tsx:514`; `:599`, `:624-640`).
- Two inline composers: the ticket's page (`web/src/pages/Ticket.tsx:430`) and the board's quick view (`web/src/pages/board/TicketPeek.tsx:256`).

**Plan.** `questionsToMe` in `lib/entries.ts` (the shared rule, oldest first, never the writer's own question) with a guard; each page reads the ticket's open questions again as its activity, state or version changes and hands them to `InlineComposer`. The composer derives all three readings from one state, the draft's type and target: the type select offers Answer first; the bar's `to` names the question; the line above the bar "Answers impl-2’s question of 13:02:" with Post as a note instead; Post reads "Answer". As a note: the line "impl-2 asked you at 13:02:" with Post as its answer instead, and Post reads "Post note". An untouched draft is aimed at the oldest open question as the questions arrive; a question that closes moves the draft to the next, else to a note; a switch the writer made holds until the entry is posted. Verified by Vitest on `InlineComposer` (red without the change) and spec 121, desktop and phone, red against the web before it.

**Fix** (036c901b). `questionsToMe` (guard `ui_answer_to_me`) and `useQuestionsToMe`, wired on the ticket's page and the board's quick view; `InlineComposer` takes `questions` and reads all three from the draft's type and target, as planned. Post reads "Answer", "Ask", or, while a question to the writer is open, "Post note" ("Post status", and so on); with none open, "Post" as before. Each post starts the composer again: after a note posted instead, a question still open makes the next entry an answer to it. The default among several open questions is the oldest (it has waited longest); the `to` select offers the others. For the coordinator: the rulings do not name the default.

**Tests.**
- `ComposerAnswer.test.tsx` (5): starts as Answer with the question named in the `to` select, the line and the placeholder, Post "Answer", and posts `type: answer` with `fields.target`; Post as a note instead switches the type, the bar and Post at once and back, the note sent without a target, and the next entry starts as the answer again; with no question open, a note as before; an untouched draft is aimed as questions arrive, a chosen target follows its question, a closed one moves on, a type the writer chose stays; after its answer is posted it aims the next question, else a note. Red without the change: 4 of 5 fail, the "no question" case passing as it pins the earlier behaviour (`lane/vt-c15-answer-red.log`). Mutants: no reset of the writer's switch at a post, and no dropping of the question just answered, each fail one case (`lane/vt-c15-mutant-switched.log`, `lane/vt-c15-mutant-answered.log`). Grade: keep.
- `entries.test.ts`, `questionsToMe (ui_answer_to_me)`: the writer's handle, a role held and any human, oldest first; never the writer's own, another's, another role's or an answered one. Red without the change (`lane/vt-c15-answer-red.log`); red with the guard off (`lane/wguard-c15.log`). Grade: keep.
- Spec 121 (`web/e2e/121-composer-answer.spec.ts`), desktop and phone: (a) lead's composer starts as Answer to impl-2's question, the `to` naming it, Post "Answer", the line "Answers impl-2’s question of …:"; posted, the entry reads Answer "to impl-2’s question of …", the question is answered, lead's own question stays open and the composer is a note again; (b) Post as a note instead: Note, no `to`, Post note, "impl-2 asked you at …:" with Post as its answer instead; the note leaves the question open and the next entry starts as the answer. Red against the web at 1f9bc23b (`lane/e2e121-red.log`: 4 failed, the type a note and no switch); green at 036c901b (`lane/e2e121.log`: 4 passed, 4 screens skipped). Grade: keep.

## Captures (part 15)

`lane/shots/r209-1/{before,after}/{desktop,phone}/{slate-light,graphite-dark}/`, lead's view (the owner's) on the ticket's page: the composer as lead writes "Done.", as a note instead, and the answer posted. Before: the web at 1f9bc23b with the head's server. Index: `lane/shots/INDEX.md`, section r209-1.

## Checks (part 15)

| Check | Result |
|---|---|
| At 036c901b: web typecheck; full Vitest `--maxWorkers=2`; build (check-bundle); web guard-check | ok; 96 files, 863 passed (`lane/vt-c15-full.log`); ok; 154 cases as expected (`lane/wguard-c15.log`) |
| Spec 121, desktop and phone, `--workers=2` | 4 passed, 4 screens skipped (`lane/e2e121.log`) |
| namescan, with spec 121 and this record in the tree | ok (`lane/namescan-c15.log`) |

No Go changed in this part.

## R90 triage (part 15)

- On a phone the line's question text takes several lines with the reply icon centred beside it, and the bar wraps into three rows (type; "to" and the question; Answer): the bar's existing wrap, as a question's "to" does. A follow-up if the owner wants the phone's bar tighter.
- The dialog composer opened by Reply keeps its own reading ("Answering … by …"); only the inline composers start as an answer.

**Not yet built:** the README walkthrough, the entry.set_state rows (answered and open) and the API reference rows, gen-api and drift.

## Part 16: the coordinator's rulings on part 15, the quick view, the docs

**The rulings.** Accepted: the oldest question by default, the others in the `to` select, each post starting the switch again. Fix the stale offer (below). Unaddressed questions do not flip the composer, on purpose: `questionsToMe` takes a question to the writer's handle, a role the writer holds or any human; a question that names nobody is left to the writer to answer by Reply or This answers…, while the server's rule is broader (an answer by anyone but the asker closes it, `answerCloses`, `internal/entry/append.go:258`).

**Premise** (at c716189d).
- `useQuestionsToMe` reads the open questions again only when its `at` changes (`web/src/pages/ticket/Composer.tsx:683-698`); both pages pass the ticket's activity count, state and version (`web/src/pages/Ticket.tsx:201`, `web/src/pages/board/TicketPeek.tsx:107`). A question marked answered, reopened or withdrawn is entry.set_state: it appends no entry and moves neither the ticket's state nor its version, so the key stays and the composer keeps offering an answer to a closed question (or none to a reopened one).
- Every entry.set_state writes an `entry.state_set` event (`internal/entry/model.go:20`). The ticket's page reads the ticket again on its events and after its own menus (`Ticket.tsx:245-247`, `:625-629`), the quick view after its own (`TicketPeek.tsx:114-117`), and each read carries the workspace's event seq at the read, `as_of_seq` (`internal/ticket/read.go:105`).

**Plan.** The hook takes the ticket's read and reads the questions again whenever the read is at a later event (`as_of_seq`): an entry, a move, an edit or any entry.set_state on the ticket. Verified by a Vitest on the hook (two reads that differ only in `as_of_seq`, the question answered between, then reopened), red with the pages' earlier key.

**Fix** (d9143591). `useQuestionsToMe(read, viewer)` takes the ticket's read and reads the open questions again whenever its `as_of_seq` moves; the ticket's page and the board's quick view pass their read (`ticket.data`) while the viewer may write. Every change on the ticket is an event, so `as_of_seq` covers the activity count, state and version the earlier key held, and entry.set_state besides.

**The quick view** (0f5e2ba0). Spec 121 gains a case on the board's quick view (`/w/PA/board?peek=PA-7`): the composer starts as Answer, its `to` naming impl-2's question, the line "Answers impl-2’s question of …:", Post "Answer"; posted, the request is `type: answer` with `fields.target` the question, the reply's `question_state` is `answered`, and the composer is a note again (lead's own question stays). One capture, below.

**Docs** (d3da126f). The README's agent walkthrough, "Answering a question": `entry.append` with type `answer` and `fields.target`; who closes the question and what a reply from anyone else is; the `question_open` warning on an agent's note; marking a question answered with an entry already written (`entry.set_state`, `answer`; `entry.list since=`); back to open, by the asker at any time or the marker within 10 minutes; questions closed with the ticket and opened again with it. The API reference rows (`docs/phase-1/api-reference.md`): `entry.append` (`fields.target`, `question_state`, `question_open`), `entry.set_state`'s answered and open, `wait.get`/`wait.list`'s `closed_why`, `latest` on `owed.list` and `needs.get`'s question rows, and `decision.list`'s `ticket`; `entry.list`'s `since` was there. gen-api changed nothing (`lane/genapi-c16.log`); no drift (`lane/drift-c16.log`).

**Tests.**
- `QuestionsToMe.test.tsx` (1): two reads of the ticket that differ only in `as_of_seq`; the question marked answered between them leaves the offer, and comes back when it reopens. Red with the pages' earlier key (activity count, state and version) inside the hook: the offer stays (`lane/vt-c16-stale-red.log`: expected `['e_q1']` to equal `[]`); green with the fix (`lane/vt-c16-stale.log`, with `ComposerAnswer.test.tsx`, 6 passed). Grade: keep.
- Spec 121's quick view case, desktop and phone: red with the quick view's `questions` emptied (`lane/e2e121-peek-red.log`: 2 failed, the type `note`); green at the head (`lane/e2e121-c16.log`: 6 passed, 8 screens skipped). Grade: keep.

## Captures (part 16)

`lane/shots/r209-1/after/{desktop,phone}/{slate-light,graphite-dark}/04-person-board-peek-composer-answer.png`: lead's view (the owner's) on the board with PA-7's quick view open, the composer as lead writes "Done.": the line "Answers impl-2’s question of 14:59: …" with Post as a note instead, the bar Answer "to impl-2’s question of 14:59", Answer. After only. Index: `lane/shots/INDEX.md`, section r209-1q.

## Checks (part 16, the batch's final checks at 0f5e2ba0 and d3da126f)

| Check | Result |
|---|---|
| go build, go vet, gofmt -l | ok; ok; no files |
| go test `-count=1 -timeout 30m` of entry, decision, needs, wait, api and app on SQLite | 6 packages ok (`lane/go-final-sqlite.log`) |
| The same on PostgreSQL 17 (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | 6 packages ok (`lane/go-final-pg.log`) |
| namescan | ok (`lane/namescan-final.log`) |
| web typecheck; full Vitest `--maxWorkers=2`; build (check-bundle); web guard-check | ok; 97 files, 864 passed (`lane/vt-final.log`); ok; 154 cases as expected (`lane/wguard-final.log`) |
| Playwright 116 to 121, desktop and phone, `--workers=2` | 26 passed, 32 screens skipped (`lane/e2e-final.log`) |
| gen-api; check-api-drift | no change; no drift |

## R90 triage (part 16)

- A question that names nobody does not flip the composer (the ruling); the server still closes it with an answer from anyone but its asker, and This answers… on the entry's menu marks it.
- The offer reads the open questions again at each later read of the ticket, not only when one of the questions moves: one list read per read of the ticket, as `useEntryCounts` does at the same key.

## Commits

| Commit | What |
|---|---|
| 4f319a7e | A template's checklist items go to the ticket's first assignee, else its creator |
| 995c0dbc | item.update is proposable; an agent's `not_item_owner` names the proposal |
| ca69e35a | The web's item menu offers Edit…; an item.update proposal is approved from Approve |
| 631f1696, 0a6abb79 | The record's premise and part 1 |
| 49de63f3 | An approval sent to another target names the parameter; members in `human_only`'s `who_can`; "a person may"; the build artifact untracked |
| 94c8c772 | A member approves an item's change on the web; the card says the change in words |
| a80dbcde | The README's rows |
| 7692e24c | namescan maps item.update's proposal |
| 357a52fd | The item's change card keeps the Made against version row |
| b6eda316, be13a047 | Spec 115's captures, and its card assertion with the version row |
| 5b135392, 6d12b942 | The record's part 1: rulings, tests, captures, checks and R90 triage |
| df9f7c1c | BAT-63: the quick view's cut entry whole in place with More and Less; its time opens the ticket's page at the entry |
| 24892c1b | The record's part 2 |
| 87b0c3ed | BAT-64: a picture pasted into a new ticket kept in the browser until Create; Create sends it and points the description at it; a refused one named; with part 3's premise |
| 1327e483 | The record's part 3 |
| f03613d1 | Remove on a held picture takes its reference out; before the ticket exists the Image button names no ticket (item a) |
| 7e06695d | An item proposal names the item by its words, cut (item c) |
| b2830a33 | The attach design's view 2 as the held chip (item b); the record's small items |
| 4e938299 | The checks for items (a) and (c) |
| b453a451 | R209 item 3: a done or closed move closes the open questions, the reopen opens them again; the reply lists them; part 4's premise |
| dee6b2a4 | R209 item 3, the web: the closed question's line, badge and filter row; the move's toast counts the questions |
| b3a0b2cb | Spec 118's Needs me capture waits for the page's heading |
| 5d0f41bc | The waits on a question close and reopen with it; the line names the state and the time; the move's summary names the questions |
| a9d25349 | The closed line whole, wrapping; entry.get gives a closed question no reason |
| 04d312a7 | The record's part 4: rulings, cause, fix, tests, captures, checks and R90 triage |
| 1d008dec | A question wait closed with its ticket reads "its question closed with the ticket" (`closed_why`) in wait.get, wait.list and the Waits panel's dialog |
| 1bd30dd4 | R209 item 4: an agent's note where a question to it is open is kept, with a `question_open` warning |
| 2d845e8e, 45266fac | The record's parts 5 and 6: premise, fix, tests, checks and R90 triage |
| 6df5a18c | An answer that satisfies a wait of its own ticket touches the ticket first, so the audit holds |
| 74cba51e | R209 item 5: the composer's line and the note's menu lead to the decision's card with the words |
| 8e3df3ad, ed092553 | The record's parts 7 and 8, and part 8's namescan |
| 91b6a286 | Item 5's rulings: two lines, then one to Decide's queue for the ticket (decision.list `ticket`); the composer empties once its words were sent on the card |
| 06b942b8 | Spec 119's captures for the rulings |
| 24c0281b, 716f34a2 | The record's part 9 |
| 506c19ce | Part 10: decision.list `ticket` holds the three kinds; the composer and a note's menu read that set; on a phone Decide's ticket filter sits at the head |
| 3089792e | decision.list's `ticket` takes the ticket key's pattern |
| e6ea1729 | The record's part 10 |
| 7c01185b | R209 item 2, the server: the asker or the one asked marks a question answered with any entry written since it |
| 0df80193 | The record's part 11 (the server half) |
| 13ef224a | The composer's count past 50 reads "50+"; tests for the role and any_human branches of who may mark |
| 1e5ece06 | R209 item 2, the web: Mark answered… on a question's menu, picking from the entries written since |
| adc5e4bc | The record's part 12 (so far) |
| 2020810d | entry.list takes `since` |
| af66e50e | Mark answered… offers what the server lists since the question |
| 8c1846d2 | This answers… on an entry's menu |
| c013cf0b | Needs me's question row offers Mark answered… |
| 9562e0fb | The record's part 12, continued |
| 7ff7ea05 | An answered question goes back to open (asker; the marker within 10 minutes); part 13's premise |
| cadd33e7 | Needs me's question row carries `latest` |
| de889ea9 | Needs me's row: "Your status, 14:20: Done.", Mark answered in one click with Undo; Reopen on the menu |
| ff54ef50 | The record's part 13 |
| 9bd3c258 | An answer entry's author has the same 10-minute Undo (TestAnswerEntryUndo, guard rows); the menu's Reopen case |
| d3c71fd3 | The answered line "answered by impl-2’s note of 13:24 · marked by lead, 14:22"; the answer's head "answers lead’s question of 13:20" |
| b046c118 | Spec 120; the answered line wraps whole |
| 643c0949, 1f9bc23b | The record's part 14 |
| 036c901b | The composer starts as an answer (R209 item 1); its Vitest and guard |
| c716189d | Spec 121; the record's part 15 |
| d9143591 | The composer's offer follows the questions' states (`as_of_seq`); its Vitest; part 16's premise |
| 0f5e2ba0 | Spec 121: the board's quick view starts as the answer and posts it; its capture |
| d3da126f | The README's agent walkthrough for answering, the `question_open` warning, Mark answered and reopen; the API reference rows |
| (this commit) | The record's part 16: rulings, fix, tests, captures, the final checks |

## Review round 1

**The merge.** phase-2-build at 1e31eedf merged as 027f7460; api/openapi.json and schema.d.ts regenerated with gen-api, no drift. Logs in `hotfix-16-work/review/logs/`.

**The checks at 027f7460.**

| Check | Result |
|---|---|
| go test `-count=1 -p 4 -timeout 30m`, whole packages in four groups, through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17), so each package on SQLite and PostgreSQL | 45 packages ok, 12 with no test files, none failing: every package `go list ./...` names (57), `internal/app` included (`go-A.log` to `go-D.log`) |
| web typecheck | clean (`typecheck.log`, empty) |
| Vitest `--maxWorkers=2` | 99 files, 874 passed (`vitest.log`) |
| npm run build, check-bundle | ok (`build.log`) |
| web guard-check | 155 cases as expected (`guard-web.log`) |
| Playwright, desktop and phone, `--workers=2`, the UI built at the head and the binary built by the run's global setup: 116 to 121, `115-item-edit` (and `115-add-agent`, matched by the prefix), `p26-ticket-peek` (the board's quick view), `117`, `76-attach-paste` and `p03-described-ticket` (New ticket), `118` and `23-selects` (the ticket page's filter) | 110 tests: 74 passed, 36 skipped, 0 failed (`e2e.log`). The 36 skipped are the screens tests, Slate light and Graphite dark of the 9 screens cases, 18 on desktop and 18 on phone, run only under `BATON_SCREENS` |

Against the lane's final checks: Playwright 116 to 121 here is 26 passed and 32 screens skipped, as the lane recorded; Vitest (97 files, 864) and guard-check (154) grew with the merged batches.

**The mutants** (each restored and proved with `cmp`; probes and logs in `hotfix-16-work/review/mutants/`).

| Mutant | Killed by |
|---|---|
| Seed's owner always the creator (`create.go`, the first-assignee branch off) | `TestTemplateSeedsItems` (`template_test.go:157`: the items are lead's, want rev-1's), SQLite and PostgreSQL |
| item.update lets any agent through without a proposal (`handlers.go`, Authorize) | `TestItemUpdateProposal` (`proposal/item_test.go:37`) and `TestItemTickAuthority` (`item/item_test.go:27`): 200, want 403 `not_item_owner`, both engines |
| set_state's reopen with no 10-minute window for the marker (`setstate.go`) | `TestReopenAnsweredQuestion` (`review_test.go:369`) and `TestAnswerEntryUndo` (`review_test.go:437`): 200 after 11 minutes, want 403 `not_author`, both engines |
| The held id's time part not zero (`uploads.ts`, `HELD_PREFIX`) | `MarkdownEditorUpload.test.tsx`: "keeps the picture in the browser…" and "Remove on a held picture…" (the id's shape); the create's text is pinned by spec 117, as the server refuses an id it does not hold (422 `invalid_reference`) |

**Findings** (no blocker; none applied).
- **Should: New ticket sends a held file the text no longer cites.** `NewTicket.tsx` sends every held upload (`pics.sendHeld(key)`, `uploads.ts:208-212`) and never calls `keepCited`, as the composer does at a post (`Composer.tsx:133, 153, 520`). A picture whose reference the writer deleted by hand, not by its chip's Remove, is stored on the new ticket uncited, among its attachments for every reader. The chip stays shown with Remove, so it is a cue, not a guard. Fix: send only the held files whose local id the text still cites (`heldAt(notes, u.held)`), or `keepCited(pointed)` after the summary edit; a Vitest or a case in spec 117, red without it.
- **Nit: the quick view's entry time is a link with no mark at rest** (`TicketPeek.module.css:171-184`, underline on hover or focus only); on a phone it reads as plain text (`lane/shots/bat63/after/phone/graphite-dark/01-person-peek-cut-entry.png`).
- **Nit: tests.** The reopen window's edge (exactly 10 minutes, `<=` at `setstate.go:206`) is unpinned (the tests use 9 and 11); an `answer` naming another ticket's entry gets the same `invalid_reference` as an unknown id (`loadOne`'s `WHERE`, `model.go:135`), with no test naming it; the held id's part in the create's text is pinned only by spec 117 and the server's 422.
- **For a ruling, not a finding:** "first assignee" is the first of the ticket's sorted assignees (`normLabels`), pinned by `template_test.go:155` (`["rev-2", "rev-1"]` gives rev-1): what the ticket shows, not the order the creator typed.

## Review round 1 fold

**Premise, confirmed.** New ticket sent every held upload (`NewTicket.tsx`, `pics.sendHeld(key)`). Only a held picture has a reference in the text (`MarkdownEditor.tsx`, `onHeld`); a held file that is no picture has none, and a post's `keepCited` keeps such files. So "only the held files cited" lets go of the held pictures the text no longer cites, and every other held file still goes. The quick view's time showed its underline only on hover or focus. The reopen window is `<= reopenWindow` (`setstate.go:206`), and `loadOne` looks an entry up on its own ticket only (`model.go:135`), for an answer's target (`append.go:135`) and for Mark answered's `answer` (`setstate.go:183`).

**The coordinator's ruling.** "First assignee" is the first of the ticket's assignees as the ticket lists them, sorted, and is accepted as built. The README says so where it says who owns a template's items (5e290e2b).

| Item | The change | The test | Red run |
|---|---|---|---|
| 1. Should: New ticket sends only the held files its text still cites | At Create, once the ticket is made, a held picture whose reference was deleted by hand is let go (`cancel`), not sent; the stage's count and `sendHeld` take only what is still cited (`citedIds`), and a held file that is no picture goes as before (dee2cf05) | `NewTicket.test.tsx` (new): the create's text leaves out the held reference, the picture goes to PA-9 and the summary edit points at its stored id; a held picture whose reference was deleted by hand is never uploaded and nothing is patched. Spec 117: "a held picture whose reference was deleted by hand is not stored on the ticket made" (summary as typed, `attachment.list?state=all` empty), desktop and phone | Vitest before the fix: 1 failed (uploaded once), 1 passed (`fold/logs/vitest-newticket-red.log`); spec 117 against the UI built before the fix: failed on desktop and phone, one attachment stored (`fold/logs/e2e-red.log`). The held id's time part set non-zero (`HELD_PREFIX`) fails both Vitest cases (`fold/mutants/D-heldprefix.log`), so the create's text is now pinned in Vitest too |
| 2. Nit: the quick view's entry time reads as a link on a phone | Under `@media (hover: none)` the time wears the app's link style at rest: the accent colour, an underline 1 px thick at 45 % of its colour, offset 3 px (c2fcd035) | Spec 116, phone only: "on a phone the entry's time reads as a link at rest" (`hover: none` matches; underlined; the colour and underline offset of a plain link) | Against the UI built before the fix: failed, `text-decoration-line` none (`fold/logs/e2e-red.log`) |
| 3. Nit: test gaps | none (c94ab31b) | `TestReopenWindowEdge`: the marker reopens at exactly 10 minutes, is refused (403 `not_author`) 1 ms later, and the asker still may. `TestAnswerOnAnotherTicket`: an answer whose target is a question on another ticket, and a Mark answered whose `answer` names another ticket's entry, each get the very refusal an unknown id gets (422 `invalid_reference`: same field, same fix, same detail but for the id). Both engines | Mutants, SQLite, each source restored and checked with `cmp` (`fold/mutants/`): `<` for `<=` fails the exact-10-minute reopen (A-lt.log); `<= reopenWindow+1` lets the 1 ms-late reopen through (B-plus1.log); `loadOne` without its ticket accepts the answer on another ticket (201, C-anyticket.log), and, with that half taken out, Mark answered (200, C2-setstate-half.log) |

**Captures.** `hotfix-16-work/fold/shots/bat63/after/phone/{slate-light,graphite-dark}/01-person-peek-cut-entry.png`, from spec 116's screens case on the phone project, UI built with the fix. Both read: the time ("just now") is in the accent colour with a quiet underline, like More beside it. Before, it was faint grey with no mark (`lane/shots/bat63/after/phone/*/01-person-peek-cut-entry.png`).

**Checks at 5e290e2b**, each gated by `waitload.sh 16` (logs in `hotfix-16-work/fold/logs/`).

| Check | Result |
|---|---|
| go build, go vet, gofmt | ok, ok, no file listed |
| go test `-count=1 -timeout 30m` of `internal/entry` (36 tests) and `internal/app` (14), through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17) | both ok on SQLite and PostgreSQL (`go-entry-app.log`) |
| namescan (`BATON_REQUIRE_BUNDLE=1`) | ok |
| web typecheck | clean |
| Vitest `--maxWorkers=2` | 100 files, 876 passed (874 at the review, +2 in `NewTicket.test.tsx`) |
| npm run build, check-bundle | ok |
| web guard-check | 155 cases as expected |
| Playwright 116, 117 and p26, desktop and phone, `--workers=2`, UI rebuilt (`BATON_E2E_BUILD=1`) and the binary built with it by the run's global setup | 31 passed, 8 skipped (the screens cases, under `BATON_SCREENS` only), 0 failed (`e2e.log`) |

**Commits.** dee2cf05 (item 1), c2fcd035 (item 2), c94ab31b (item 3), 5e290e2b (the ruling in the README), and this record.
