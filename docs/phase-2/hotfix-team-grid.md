# Hotfix: Team, the permissions of many connections (BAT-38)

**Summary.** An admin changes the permissions of many connections at once on Team's Connections view, a grid of every connection the viewer may list against the six permissions, built to part D of `docs/design/blend/team-permissions.html` (the grid with A's selection). Saves go through one new batch, `connection.update_batch`, each item a `connection.update` authorized as itself. Team offers a change only where the server allows it. This is product-wide: any operator's server.

## Premise

Confirmed at f03f5fc:
- `internal/api/register.go:257-262`: `connection.update` is `PATCH /v1/agents/{handle}/connections/{id}`, `Creds: web`, `Access: registry.Admin`, versioned, a key accepted, proposable, with `confirm` for added powers (`internal/api/connection.go:217-236`).
- `internal/registry/batch.go:10-56`: core runs a batch as one command per item, each keyed by the batch's key, `#` and the index, at most 50 items, answering a result per item; `decision.answer_batch` is one (`register.go:435-438`, `internal/api/decision.go:500-552`).
- The server's rule for a change (`internal/identity/connection.go:582-595`, `covers` at `:132-144`): the caller is an operator, or an admin of every workspace the connection lists. A connection lists at least one workspace (`connection.go:24`, `minItems:"1"`).
- `web/src/pages/Team.tsx:149`: `manages()` offers Edit permissions when the viewer administers any of a connection's workspaces, or only the scope filter's workspace. It also gates what the viewer sees (provenance, `:185`; a known request, `:330`), which stays as it is.
- `internal/identity/size_test.go:56`: rows are held to 360 bytes. The six-permission `connection.list` row is over it (the next section has the numbers).

**Plan.**
1. `connection.update_batch`, `POST /v1/connections/updates`, as the design note's API section gives it, with its tests in the manner of `decision.answer_batch`'s, the generated OpenAPI and web types, and the reference row.
2. The `connection.list` row: measured below, given its own budget by R181 and R182.
3. One shared web function for the server's rule, used by the single-connection dialog and the grid.
4. Team's Connections view, part D, as a layout spec: built, then captured beside each mock-up.

**Verification standard.** Each behaviour has a test that fails without it: Go tests on SQLite and PostgreSQL for the batch, Vitest for the grid's state and the rule, a UI guard case per claim, and the Playwright spec `p37-team-grid` on desktop and phone. Every D view is captured in Slate light and Graphite dark at 1280 and 390, beside its mock-up.

## The connection.list row at the write limits

`fitConnectionRow` (`internal/identity/fit.go:185-202`) cuts, in order: the workspaces to the first, the revoke reason, the latest session, the names to 20 bytes, the last use, the revoke reason whole. What it cannot cut: the id, the three names at 20 bytes, one workspace key, `workspaces_count`, `scopes`, the timestamps, `live_sessions`, `version` and `truncated`. `scopes` grows from 14 bytes (read, write) to 56 (all six). Measured after every cut (names of 40 characters, 50 workspaces, version 99):

| Row | First workspace key | Bytes |
|---|---|---|
| live, six permissions | `PA` (the size test's world) | 366 |
| live, six permissions | 10 characters (the key's limit) | 374 |
| revoked, six permissions | 10 characters | 401 |
| live, four permissions | 10 characters | 352 |
| revoked, four permissions | 10 characters | 379 |
| revoked, two permissions | 10 characters | 361 |

Every row over 360 is over it after every cut the row's contract allows, so no reordering of the cuts brings it within 360. A revoked row with a 10-character first key is over even with two permissions; the size test's world puts `PA` first, which hides it.

**The budget (R181, R182): 405 bytes,** `api.ConnectionRowMax` (`internal/api/connection.go`), used by `fitConnectionRow`. Measured through the size test itself: its world gains the widest row in each script (all six permissions, the 48 workspaces with 10-character keys, 40-character names, enrolled, confirmed, its version raised to 12 by real `connection.update` calls, then revoked with a 200-character reason). At a budget of 360 that row is 401 bytes after every cut, in all three scripts, on SQLite and on PostgreSQL. The budget is those 401 bytes plus the four that take a two-digit version to six. The test's walk of every page now holds each row to its budget too: the escaped script's widest row lies past its first page, which the per-script check reads alone. Other identity rows keep 360, and a page 8 KB. At 405 the widest row measures 401.

## The change

- **`connection.update_batch`** (`internal/api/connection_batch.go`, the spec in `internal/api/register.go`): `POST /v1/connections/updates`, a key required, 1 to 50 items of `{handle, id, expected_version, scopes, confirm}`. Core runs each item as its own `connection.update`, so each is authorized as itself and keeps its own version, key (the batch's, `#` and the index) and events; the batch records none. Web credentials only, admin access, not proposable. The reply holds a result per item: the index, the connection id as `key`, the status, and the acknowledgement with `sessions_ended`, or the problem.
- **The edit rule** (`web/src/lib/grid.ts`, `mayChange`): an operator, or an admin of every workspace the connection lists, as `connection.update` requires. A row cut to its budget does not name every workspace, so it is offered to an operator only; a revoked row to nobody. Team's single-connection Edit permissions uses it (`Team.tsx`, `Connections.tsx`), and so does Reissue code (R181), whose server rule is the same (`internal/identity/connection.go`, `connection.reissue_code`'s `covers`); and so do the grid's boxes and select boxes.
- **The grid's state** (`web/src/lib/grid.ts`): pending changes as each connection's permissions given and taken away, re-applied to the row as last read; a cell's toggle and sign; the top boxes' rows (the ticked rows when any are ticked, else every row shown, only those the viewer may change); the dialog's counts and apply, which only marks cells; the save bar's tally, hidden rows included; what a save sends (50 connections at most, a connection left with none held back, each power added confirmed); the result, keeping a connection changed meanwhile pending; and C's way in (the connections lacking a permission).

## Commits

| Commit | What |
|---|---|
| `5bbe2cd` | `connection.update_batch`, its test and the lists of operations, OpenAPI and `schema.d.ts`, the reference row; the edit rule and the grid's state, with their Vitest cases and UI guard cases |
| `5882326` | This record: the premise, the row measurement, the checks and the triage |
| `2817d50` | The connection row's own budget, 405 bytes, measured through the size test (R181, R182); OpenAPI, `schema.d.ts`, the reference's list-row line |
| `c892607` | Reissue code offered under the edit rule (R181), its Vitest case and UI guard case |
| `6576b41` | Team's Connections view, first cut of part D: the grid (`web/src/pages/team/Grid.tsx`), the view's tab, C's way in from the single-connection dialog; typecheck and Vitest green, not yet compared with the mock-ups |
| `220754b` | A top box over a column its rows hold in part drawn with a dash (indeterminate) |
| `de03739` | README: Team's Connections view, the user-facing description |
| `0f63d6f` | The review dialog 600 pixels wide, its ended-session line and next-session note with their icons (D26), and C's way in offered only when the save was of one connection |
| `852261e` | A pending change kept as the permissions given and taken away, re-applied to the row as last read: after a `version_conflict` the row read again shows only the viewer's changes on what it holds now, and one the other admin made too is no longer pending (Vitest red at `0f63d6f`, UI guard case `ui_grid_conflict_rebased`); Give <permission> to others… ticks from the rows read after the save's refetch (`ui_grid_give_after_read`); D29's alert, badge and ground; D30's lock note |
| `8a0010e` | README: only a person signed in on the web calls the batch; the server's floor of one permission (`scopes` `minItems` 1, `internal/api/connection.go` and `connection_batch.go`); the conflict's changes kept; a cut row offered to an operator only |
| `3bedd77` | The grid to part D's D24 to D31: the change dialog 600 pixels wide with each count beside its permission ("all 3 hold it", "none holds it", "1 of 3 holds it"), + Add and − Remove disabled where they would do nothing, its lead naming the ticked connections; the agent face with its badge; the review titled "Change N connections?" with its lead, faces, signs, the ended-session line naming what the connection keeps, and the power confirmation naming the agent; the toast naming each ended session; a connection left with none and changed meanwhile worded as part D; a grid save of one connection offering Give <permission> to others…; typecheck and Vitest 76 files, 687 tests green |
| `6a6e9f7` | D27's save bar words, D28's "changed just now" badge, D29's alert 640 pixels wide; this table up to `8a0010e` |
| `6def801` | The toasts rise above the grid's save bar while it shows (`data-toast-lift`, `--toast-lift`); D28's badge filled; on a phone the three filters share two rows and the shown count sits under them |
| `d633531` | The dialog's disabled + Add and − Remove, the review's lead and ends-the-session line, the one-connection gate on Give <permission> to others…, and D27's and D29's words as `lib/grid.ts` functions, under the UI guards `ui_grid_choice_off`, `ui_grid_review_words`, `ui_grid_give_one`, `ui_grid_none_words` and `ui_grid_conflict_words`, each with its Vitest case |
| `e01c58a` | p37 (`web/e2e/p37-team-grid.spec.ts`, desktop and phone); the toasts' lift only while the bar reaches the window's foot, by the height from its top to the foot |
| `fbaf182` | p37 in a 400-pixel window, where the bar sits at the foot on desktop too |
| `0a3812b` | This record: continuation 5's checks, its triage row, the commits to `fbaf182`, the captures and the divergences kept |

## Checks

PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, so every Go test ran on SQLite and PostgreSQL.

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `api` and `identity`, `gofmt -l internal` | clean |
| `go test` of `internal/api`, `internal/identity`, `internal/auth`, `internal/httpapi`, `tools/openapi`, both engines | ok (identity on its second run; the first is triaged below) |
| `TestConnectionUpdateBatch` with `-tags guardtest`, `BATON_GUARD_OFF=batch_items`, SQLite | failed, as its guard case expects: the retry changed `impl-2` again |
| The same with `BATON_GUARD_OFF=admin_scope` | failed, as expected: the admin of PA alone changed the connection that also lists PB |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | regenerated; drift check clean |
| `web`: `npm run typecheck`; Vitest `--maxWorkers=2` | clean; 75 files, 683 tests passed |
| The row's budget, red: `TestGoldenSizes` at a budget of 360, both engines | failed, as expected: the widest `connection.list` row is 401 bytes in every script, version 12, on both engines |
| The row's budget, green at 405: `go test` of `internal/identity` and `internal/api` whole, both engines | ok: identity 112 top-level tests (354 with subtests), api 17 (21) |
| `go build ./...`, `go vet ./...`; `go test ./internal/apitest`, both engines; `gen-api.sh`, `check-api-drift.sh` | clean; apitest 24 top-level tests (67 with subtests); drift clean |
| Reissue code under the edit rule, red: `Connections.test.tsx` against `Connections.tsx` as committed at `22b6fea` | failed, as expected: an admin of PA alone was offered Reissue code for a connection in PA and PB |
| The same, green | 2 tests passed |
| `web`, the grid's first cut: `npm run typecheck`; Vitest `--maxWorkers=2` whole | clean; 76 files, 685 tests passed (the first run failed `module-classes`: an undefined class, triaged below) |
| `web` at `6def801`: `npm run typecheck`; Vitest `--maxWorkers=2` whole | clean; 690 tests passed |
| `go test` of `internal/identity`, `internal/api` and `internal/apitest` at `6def801`, both engines | ok: identity 112 top-level tests (354 with subtests), api 17 (21), apitest 24 (67; one SQLite subtest skipped, SQLite having no roles) |
| `go vet ./...` at `d633531` | clean |
| `npm run guard-check` at `d633531` | every unit test green with every guard on; 143 cases as expected, each `ui_grid_*` guard and `ui_change_every_workspace` red when off, the five new guards included |
| The identity guard cases, `scripts/guard-check.sh ./internal/identity` through `scripts/with-postgres.sh` | 216 cases, 108 of them on PostgreSQL, every case as expected |
| `npm run build` (with `check-bundle`), `go build ./cmd/baton` at `e01c58a` and `fbaf182` | clean |
| p37, red: against a build without `data-toast-lift` | failed, as expected, at the toast-and-bar overlap: on the phone in a 520-pixel window, and on desktop in a 400-pixel one (the desktop run passed at 520, triaged below) |
| p37 at `fbaf182`, desktop and phone | 2 passed |
| Team specs 09, 10, 97, 06-phone and 21-cut-rows, desktop and phone, at `e01c58a`'s build | 15 passed (11 desktop, 4 phone); 21's connection row with 30 workspaces is still cut at 405 bytes (`workspaces_count` 30, fewer named), so its setup is unchanged (R182) |

## R90 triage

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `TestBatchReplyShape` | Plan gap, in this change | It allowed one batch reply type, `DecisionAnswerBatchOut` | It checks every batch reply type it pairs with `registry.BatchReply` | api: ok |
| `TestWorkspaceAdminTouchesNoOtherWorkspace`, both engines | Plan gap, in this change | Every Admin operation needs a case | A case: an admin of PA alone sends a batch for a connection that also lists PB, and PB is untouched | identity, both engines: ok |
| `TestWriteOpenAPI` | Plan gap, in this change | A new input needs a typed mount | `typed[api.ConnectionUpdateBatchIn, api.ConnectionUpdateBatchOut]` in `internal/httpapi/huma.go` | openapi: ok |
| `module-classes` (Vitest), the grid's first cut | Product defect, in this change | `Grid.tsx` named `savePart`, which `Grid.module.css` does not define | The save part uses `part` alone, as the mock-up's does | Vitest whole: ok |
| The heavy-tier wait never ended | Tooling | The lane's wait script counted Docker's build service as a running build; it had been in `ps` for 12 days at 0% CPU, and the wait gave up after 9 minutes at a load of 3.7 | A build counts only while it uses over 20% of a core | the wait passed at once; `go vet ./...` and `internal/apitest` ran |
| p37's desktop run passed against a build without the toasts' lift | Plan gap, in this change (the test) | In a 520-pixel window the desktop grid ended above the window's foot, so the toast at the foot never met the bar; the phone's cards reached the foot and failed | p37 runs in a 400-pixel window, where the bar sits at the foot on both | red on both without the lift, green on both with it |

## Captures

Every part D view the grid builds, D22 to D31, beside its mock-up in Slate light and Graphite dark at 1280 and 390 pixels (44 composites, from `fbaf182`'s build), and the before shots of Team at `22b6fea` (every agent open with its connections), are in the lane's scratch directory, `hotfix-9-work/lane/shots/`, with `INDEX.md` naming each PNG. The capture world differs from the mock-ups' story where the server decides: rows in the server's order, "Needs me" in the header, Invite a person beside Enrol an agent.

Divergences kept, each ruled or chosen:
- D29: the mock-up's "qa took write away 2 min ago" needs who changed the connection and when, which its row does not carry; the row's 405-byte budget stays (ruled), so the line says "Changed since you read it: its row shows it as it is now. Your change, + x, is kept."
- A conflict where the other admin made the same change leaves no sign: nothing of the viewer's is pending on that row (ruled).
- A refusal that is not a conflict says "Not changed: <why>." with the change kept (ruled).
- The dialog's counts for one and two rows ("holds it", "both hold it") are chosen; part D shows three.
- D30's phone mock-up draws no filters; the build keeps them, as every other view has them.
- The toasts rise only while the save bar reaches the window's foot, within 120 pixels of it, where a toast sits; a short list's bar ends higher and the toasts stay at the foot.

## Review round 1

The reviewer's verdict at `42a946f`:
- Nothing blocks.
- Mutants M1, M2 and M3 killed; M3b closed at `42a946f`.
- Four findings, one SHOULD and three NITs, each fixed below.

### Premise

Each finding checked against the code at `42a946f` before its fix:
1. D31's selection bar named the ticked connections (`web/src/pages/team/Grid.tsx:453-455`), where part D's mock-up reads "Each lacks attach. Untick any to leave it out." (`docs/design/blend/team-permissions.html:1448` on `design-bulk-perms`). The phone hides the sub-line (`Grid.module.css:119`, as the mock-up's `.dbar-part.sel-part .what span`), and still does.
2. The save bar's sub-line was one message, chosen in order: hidden by the filter, to fix first, over 50, only refused, else "Nothing is saved until you review them." (`Grid.tsx:470-495`). The over-50 sentence never showed beside the first two.
3. `giveOffer` (`web/src/lib/grid.ts:329-335`) offered *Give <permission> to others…* only when no live session ended. Edit permissions (`web/src/pages/Team.tsx:644-658`) offers it whenever its change added a permission, and its toast names the sessions ended (`web/src/pages/team/Connections.tsx:675`). The README's sentence ("After one connection's change, the toast offers…") states the rule both follow now, so it stays.
4. The grid's batch kept its `useIdemKey` key after a network failure (`Grid.tsx:187-192, 243`; `web/src/lib/useSubmit.ts:40-48`). Core keys each item by the batch's key, `#` and the item's index (`internal/core/batch.go:21`, `internal/core/idempotency.go:36-39`), and the grid rebuilds its items from the rows as read (`updatesOf`, `grid.ts:240-251`). A refetch that drops items already saved shifts the indexes under the same key.

### Findings

| # | Disposition | Commit |
|---|---|---|
| 1 | SHOULD, fixed. After C's way in, the selection's sub-line reads "Each lacks <permission>. Untick any to leave it out." while the ticks are the set the way in made; a tick or an untick makes a new set, and the sub-line then names the ticked connections. The phone leaves the sub-line out. | `bf381ca` |
| 2 | NIT, fixed. "A save sends 50 connections; the rest stay pending for the next." follows the hidden message (after *Show them*) and the to-fix message. With neither, it is the sub-line itself. | `8604e57` |
| 3 | NIT, fixed. The grid offers *Give <permission> to others…* after a save of one connection that gained a permission, whether or not a live session ended, as Edit permissions does. Its toast names the sessions the change ended ("impl-1 on box-a now has read, attach. impl-1’s live session on box-a ended."). | `46c18a0` |
| 4 | NIT, fixed. `useIdemKey` takes what the request sends: after a network failure it resends the key only for the same content, and makes a new key otherwise. The grid passes its items as JSON; the other forms pass nothing and keep their behaviour. | `e5e4c3b` |
| — | This section | `26792c6` |

### Checks

| Check | Result |
|---|---|
| Red runs, each test before its change | finding 4: `useSubmit.test.tsx`, 1 of 2 failed (the changed items got the same key); finding 3: the `ui_grid_give_one` case failed at its ended-session line; finding 1: `Grid.test.tsx`'s D31 case got the names; finding 2: both over-50 cases got the message without the sentence |
| `npm run typecheck` | clean |
| Vitest of `src/lib/grid.test.ts`, `src/lib/useSubmit.test.tsx` and `src/pages/team` | 4 files, 32 passed |
| Vitest whole, `--maxWorkers=2` | 78 files, 703 passed |
| `ui_grid_give_one` off, its case | failed, as its guard case expects (the two-connection line); no guard case added, so `npm run guard-check` was not run |
| `npm run build`, `go build ./cmd/baton` | clean |
| `e2e/p37-team-grid.spec.ts`, desktop and phone, from `8604e57`'s build | 2 passed |

Tests: `web/src/lib/useSubmit.test.tsx` (2 cases) and `web/src/pages/team/Grid.test.tsx` (4 cases, jsdom) are new, and the `ui_grid_give_one` case in `web/src/lib/grid.test.ts` now expects the offer after an ended session; all kept.

### Captures

D31 at 1280 pixels in Slate light and Graphite dark, from `8604e57`'s build with the lane's capture spec, each beside its mock-up, are in `hotfix-9-work/fold/shots/`. The bar reads "1 connection selected" over "Each lacks attach. Untick any to leave it out.", as the mock-up's "6 connections selected" does; the capture world has one connection lacking attach.
