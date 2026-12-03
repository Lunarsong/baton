# Hotfix: refused rows that say what was tried (BAT-36)

**Summary.** A refused row on Needs me's Check section read "impl-1 was refused human_only on 2026-11-01": it named the code, not what the agent tried, on what, why, or whether anyone should act, and it had no link. Each refused row now says what the agent tried, on what, why it was refused and where a person can do it; it links there when such a page exists, and otherwise says there is nothing to do and stays plain news.

## Premise

The report: a Check row read like "coordinator was refused human_only on …", was not clickable, and said neither what the agent tried nor whether anyone should act. Behind it, an agent called `connection.get`, a person-only read, and got 403 human_only.

Confirmed at 0158528:
- `web/src/pages/needs/rows.tsx:461-472`: `checkSource` words a `human_only_refused` row's meta as "<actor> was refused"; the title is the server's `what`, which names the code.
- `web/src/lib/needs.ts:231-245`: `checkHref`, as BAT-31 left it, gives a row with no read, no ticket and no object no link, so a security row is plain news with no chevron.
- `internal/secevent/needs.go:33-66`: `Check` builds `human_only_refused` and `connection_mismatch` rows from `security_event`, one per agent, code and day, with `actor`, `code`, `count` and `what` ("<handle> was refused <code> on <day>"). No field holds the operation or the object, and none can: `core.SecEvent` (`internal/core/types.go:173`) and the `security_event` table (`internal/store/migrations/00001_instance.sql:132`) keep the code, rule, credential, actor and address only. The operation is known where the refusal is recorded (`internal/core/execute.go:105`, `internal/core/batch.go:30`, `internal/auth/identify.go:208,396`), and the object's key is in the call's path for a ticket, decision or workspace stream (`internal/core/stages.go:383`, `locate`).
- `internal/identity/needs.go:143-160`: a `pickup_refused` row already says what and on what ("a pickup of the request from <host> was refused") and links to its request; its meta says only "a pickup was refused", never why.

## Plan

- The server records the operation and, for an operation on a ticket, decision or workspace, the key the call named, with each security event: two new columns on `security_event` (migration 08105), filled by core's and auth's recorders. A bucket of refusals splits by them.
- `secevent.Check` groups by day, agent, code, operation and object, and puts the operation in one new optional field, `CheckRow.operation`. It names the object only when its workspace is one of the person's: a ticket as `ticket`, a decision as `object` with `read` `decision.get`, a workspace as `workspace`. An object outside the person's workspaces is left out, so a row never shows more than its reader may see.
- The web words each refused row from one table keyed by operation (the operation's name as the fallback), says why by its code, and links to the page where a person can do it: Team, opened at the agent, for its connections; the ticket; the decision; the workspace's settings, grants, lint or templates; Approve for enrolment requests. A row with no such page says there is nothing to do and keeps no chevron.

## Verification standard

- Unit tests: the words of each code, a known and an unknown operation, a row with no operation, and every link; red against 0158528's `needs.ts`.
- Go tests of each server package touched, on SQLite and PostgreSQL.
- Playwright 58, extended: an agent's refused `connection.get` shows the words and links to the agent on Team, at desktop and phone; red before the change.
- Captures of the row before and after, Slate light and Graphite dark, 1280 and 390.

## The change

**Server.** One new optional field, `CheckRow.operation`, and two new columns on `security_event`.
- `core.SecEvent` carries `Operation` and `Object`. Core records the operation with every refusal it makes (`recordRefusal`), and, for an operation on a ticket, decision or workspace stream, the key the call's path named, cut to 30 characters (`refusedObject`). Auth records the operation with a refusal at identify or recheck. The object is the key as typed, never the call's body.
- Migration `08105_security_event_operation.sql` adds `operation` and `object`, empty for every row before it. A bucket's key gains both when the refusal names an operation, so refusals of two operations in one minute are two rows; an overflow bucket names neither.
- `secevent.Check` gives each agent, code, operation, object and day its row. It names the object only when its workspace is one of the person's: a ticket as the row's `ticket`, a decision as its `object` with `read` `decision.get`, a workspace as its `workspace`. Otherwise the row leaves the object out, so a row never shows more than its reader may see. A row naming an operation has the id `s<day>.<agent>.<digest>`, the digest being 12 hex characters of the SHA-256 of its code, operation and the object the row names: it fits `read_marker.set`'s 64 characters, and it says nothing of an object the row leaves out. `what` reads "impl-1 was refused human_only calling ticket.transition on PA-2 on 2026-11-01".

**Web.**
- `refusedWords` (`web/src/lib/needs.ts`) words the row: the title is what the agent tried and on what, from one table keyed by operation (`TRIED`), with "call <operation>" as the fallback and "was refused" for a row with no operation. The meta says why, by code ("only a person can do this, in the web UI" for human_only), then where a person can do it ("you can on Team", "you can on PA-2") or "nothing to do". The code shows only for a code with no words ("refused: <code>").
- `refusedPlace` names the page, and `checkHref` links refused rows there first: the agent on Team (`/team?open=<agent>`) for its connections, sessions and details; Team for people and members; Approve for enrolment requests and proposals; the row's ticket or decision; the workspace's settings, grants, redaction rules or templates when the row names the workspace. A row with no page keeps no link and no chevron (BAT-31's rule).
- A `connection_mismatch` row says the agent tried the operation from another address, why ("its connection works only from the address and host it is bound to"), and "if that was not <agent>, revoke its connection on Team", linking to the agent on Team, where a person revokes a copied connection.
- A refused pickup keeps the server's words and gains its why in the meta.
- `CheckRowView` keeps needs.html's row: tile, key, title, meta line, chevron. Acknowledging is unchanged.

**Words chosen.** A connection operation reads "a connection's" ("read a connection's details"), not "its connection's": the event keeps no input, so the words stay true when an agent names another agent's connection. The link opens the refused agent on Team.

## Commits

| Commit | What |
|---|---|
| `446558d` | Server: the operation and object recorded and on the Check row; migration 08105; `CheckRow.operation`; `openapi.json` and `schema.d.ts`; `TestCheckSources` extended |
| `a576f9f` | Web: `refusedWords`, `refusedPlace`, `checkHref`, `CheckRowView`; unit tests |
| `41dcda7` | Playwright 58 extended, desktop and phone |
| `8b64736` | The record |
| `b395f43` | A refused row's id as a digest, so Acknowledge takes it; `TestCheckSources` acknowledges through each refused row; Playwright 58's phone test sees Team open at the agent |
| `0e6ed2d` | The record of the id fix |

## Checks

| Check | Result |
|---|---|
| `go test` of `internal/api`, `auth`, `core`, `secevent`, `needs`, `store/...`, `apitest` and `tools/openapi`, through `scripts/with-postgres.sh` (PostgreSQL 17, `BATON_REQUIRE_PG=1`), so on SQLite and PostgreSQL | 9 packages ok; `secevent` and `needs` again after the id change, ok |
| `npm run typecheck` (the app, and every Playwright spec) | clean |
| `npx vitest run --maxWorkers=2` | 74 files, 671 tests passed |
| `npm run build`, with its bundle check | built; 8 files, nothing inline, nothing from another origin |
| `npm run guard-check` | 129 cases as expected |
| Playwright 47, 48, 53, 54 and 58 (every Needs me spec), whole, `BATON_E2E_UI=direct`, a baton built with this UI, `--workers=2` | 20 passed: 7 desktop, 10 phone, 3 webkit, before and after the id change |

**Red runs:**
- `TestCheckSources` with `internal/secevent/needs.go` as it was at 0158528: failed on SQLite, with no `ticket.transition` row and no `connection.get` row.
- `needs.test.ts` against `needs.ts` as it was at 0158528: 9 failed (`checkHref`'s `human_only_refused` and `connection_mismatch`, and all 7 `refusedWords` cases).
- `TestCheckSources` with the id naming its operation and object (`446558d`): failed, `read_marker.set` answering 400 `validation_failed` for a refused row's id.
- Playwright 58 against the 0158528 build: both tests failed, desktop and phone, waiting for a Check row that names `token.list` and `connection.get`; that build sends no operation.

**Tests, graded:**
- `TestCheckSources` (keep): a refused move names its ticket to a person in PA and leaves it out to one who is not; a refused `connection.get` names no connection id; Acknowledge takes each refused row's id.
- `refusedWords` unit cases (keep): each code's words, a known, an unlisted and a missing operation, an object named and left out, each link.
- Playwright 58 (keep): the words, the meta and the link of a refused `connection.get` (Team), a refused move (its ticket) and a refusal with no page, at desktop; the connection read's words and link on a phone, and Team open at the agent's connection.

**Captures** (`hotfix-7-work/lane/shots/`, `before` from the 0158528 build and `after`, each `desktop` 1280 and `phone` 390, in `slate-light` and `graphite-dark`): the Check section with an agent's refused move, connection read and token list. Before, two rows read "<agent> was refused human_only on <day>", with no link. After, three rows say what was tried; two link, with their chevrons, and the third says there is nothing to do.

### R90 triage

| # | What | Kind | Evidence | Fix and re-run |
|---|---|---|---|---|
| RT1 | Formatting the three web files with Prettier's defaults rewrote them whole | Tooling defect, in this lane's own command | The web has no Prettier config; the files follow `--no-semi --single-quote --print-width 250`, and `rows.tsx` follows no width exactly | The files were restored from 0158528 and the edits made again; `needs.ts` and `needs.test.ts` are formatted at width 250, `rows.tsx` by hand. The diff holds only this change |
| RT3 | A refused row's id passed `read_marker.set`'s 64 characters, found reading the read marker's input after the first checks | Defect in this change (`446558d`) | `TestCheckSources`, acknowledging through each refused row: 400 `validation_failed` | The id ends in a digest; the test, the two server packages on both engines and every Needs me spec ran again, green |
| RT2 | `guard-check` prints a `fail` row for `ui_undo_focus` | Expected | The row is the guard's own case: the test fails with the guard off, as it must; the check ends "129 cases as expected" | None needed |

### Open

- Migration 08105 follows the released 08104. Slice 2d's branch adds 08200 and 08201; goose applies 08105 first on a database that has neither.
