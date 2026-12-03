# Hotfix: Check rows that looked clickable (BAT-31)

**Summary.** Needs me's Check section drew a chevron on every row, but only a row whose read the web knew had a link and a hover. A security event's row, and a grant's use, drew the chevron with neither. Now every Check and FYI row whose news has a page links to it, and a row with no page reads as plain news: no link, no hover, no chevron.

## Premise

The report: Check showed 8 rows, and hover was not recognised on the 3rd, 5th, 7th and 8th.

Confirmed at 6b2d51a:
- `web/src/pages/needs/rows.tsx:411-417`: `CheckRowView` drew the title as a `Link` only when `checkHref(r)` gave a path, else a plain `span`, which has no hover (the row's hover is `.row:has(> .main > a.title:hover)`, `Needs.module.css:164`).
- `web/src/pages/needs/rows.tsx:426-428`: it drew `<Go />`, the chevron, on every row without an action, linked or not.
- `web/src/lib/needs.ts:231-236`: `checkHref` knew three reads: `decision.get` (`/d/:key`), a row's ticket (`/t/:key`) and `enrolment.get` (`/approve/:id`).

On a copy of the owner's data, read through the server's own Check builder (`checkRows`) as the owner, the Check section held 8 rows, oldest first: two decision rows (1st and 2nd: `decision.get`, linked), two refused pickups (4th and 6th: `enrolment.get`, linked), and four security events (3rd, 5th, 7th and 8th: `human_only_refused` and `connection_mismatch`, with no read, no object and no ticket). Those four are the rows the report names: they drew the chevron with no link, so no hover.

## Every row the server sends

Check and FYI rows come from five builders, read by `checkRows` (`internal/needs/get.go:317`):

| Source | Built at | Read | Object | Ticket, workspace | Link |
|---|---|---|---|---|---|
| default_applied, delegation_resolved, agent_answer, answered_for_you, moot, superseded, overridden, stood | `internal/decision/needs.go:313` | decision.get | the decision's key | its workspace | `/d/:key` |
| wait_satisfied (FYI) | `internal/wait/needs.go:256` | wait.get | the wait's id | its ticket and workspace | `/t/:ticket` |
| item_dropped (FYI) | `internal/item/needs.go:151` | item.get | the item's id | its ticket and workspace | `/t/:ticket` |
| pickup_refused | `internal/identity/needs.go:156` | enrolment.get | the request's id | none | `/approve/:id` |
| grant_used | `internal/identity/needs.go:135` | grant.get | the grant's id | a workspace the viewer administers that the grant covers | `/w/:ws/admin/grants` (new) |
| human_only_refused, connection_mismatch | `internal/secevent/needs.go:61` | none | none | none; the agent's handle, the code, a count | none: plain news |

- **grant_used** had a read the web did not map. The grants page of the row's workspace (`/w/:ws/admin/grants`, an existing route) lists the grant with its uses, and the server sends the row only to an admin of that workspace, so the page opens for whoever sees the row. The page takes no grant in its address, so the link opens the list.
- **human_only_refused and connection_mismatch** name no read and no object: no page in the web app shows an agent's refusals (Team's agent detail and the account page's connections list connections, not refusals). These rows are news by design, so they draw no chevron. The server sends enough to say what happened; it is not short of anything a link would need, so no server change was made.
- A row from a workspace the viewer is not in keeps only its id, time and source (`internal/needs/get.go:379`); the page shows it as the count line under the rows, never as a row.
- No Check or FYI source sends a proposal, a workspace's config or an agent's read.

## The change

- `checkHref` maps `grant.get` to the grants page of the row's workspace.
- `CheckRowView` draws the chevron only when the row has a link. A row with no page keeps its key and words, as a span.

## Commits

- `9cacbe0`: the fix (`checkHref`, `CheckRowView`) and its unit test.
- `10649e6`: Playwright test 58, `e2e/58-needs-check-links.spec.ts`.
- This record.

## Checks

All on SQLite.

| Check | Result |
|---|---|
| `npm run typecheck` (the app, and every Playwright spec) | clean |
| `npx vitest run --maxWorkers=2` | 63 files, 551 tests passed |
| `npm run build`, with its bundle check | built; 8 files, nothing inline, nothing from another origin |
| Playwright 47, 48, 53, 54 and 58 (Needs me, its phone layout, Check and FYI, live updates, and the new links spec), `--workers=2` | 16 passed: 6 desktop, 8 phone, 2 webkit |

**Red runs:**
- The unit test `checkHref: every Check and FYI row the server sends…`, run against `needs.ts` as it was at 6b2d51a: 1 failed of 31 in its file, `grant_used` (expected `/w/PA/admin/grants`, got undefined).
- Playwright 58 with both web files as they were at 6b2d51a: failed at the grant's row, whose hover did not light it (the decision row before it passed the same hover check).
- Playwright 58 with only `rows.tsx` as it was: failed at the refusal's row, which drew a chevron (1, expected 0).

**What the tests cover:**
- The unit test lists one row per source, keyed by the API's source enum, so a source the server adds fails the typecheck until it is decided. It checks that every read the server sends maps to a path, and that only a row naming no read is linkless.
- Playwright 58 hovers and opens a decision's row (`/d/:key`), a grant's use (`/w/PA/admin/grants`) and a satisfied wait in FYI (`/t/:key`). It checks that a refused human-only attempt's row keeps its words and has no link, no hover and no chevron. The server writes security events every 30 s, so the spec waits for that row through `needs.get` before opening the page.
- A refused pickup's row (`/approve/:id`) linked before this change, and only the unit test covers it: the spec does not stage an approval and a refused pickup.
