# Hotfix: an agent reads its own permissions (BAT-37)

**Summary.** An agent could read its own session but not its connection's permissions, and `connection.get` is a person's read. Ruling R178: `session.get` on the caller's own session answers its connection's permissions as the connection holds them now (`scopes`), and the permissions the session holds (`session_scopes`) when the two differ; `baton session show` prints them. `session.start`'s reply is unchanged.

## Premise

Confirmed at b9362ee:
- `internal/api/register.go:285-289`: `session.get` is `Creds: web | registry.Session`, `Access: registry.Self`, `Scope: registry.Read`, answering `SessionGetOut`.
- `internal/api/connection.go:414-417`: `SessionGetOut` is `{session: SessionView}`. `SessionView` (`connection.go:315-339`) has no permissions: its keys are the brief's list, plus the ones sent only when set (`host_label_reported`, `acting_roles_count`, `ended_at`, `end_reason`, `harness_version`, `truncated`).
- `internal/identity/session.go:165-192`: the handler reads the session, checks it is visible (`sessionVisible`, `session.go:514`), and builds the reply with `sessionView` (`internal/identity/rows.go:494`). `sessionView` also builds `session.start`'s reply (`session.go:311`), `session.list`'s rows (`session.go:493`) and `connection.get`'s latest session (`connection.go:1212`).
- The session's permissions: its `session_token` credential, written at start with the starting token's scopes (`session.go:269-271`) and named by `session.credential_id` (`rows.go:199-212`). The identifier loads them as `Actor.Scopes` (`internal/auth/identify.go:456-460`); a web session has none, which means no limit (`internal/core/types.go:78-83`).
- The connection's permissions now: `connection.scopes` (`internal/identity/connection.go:46`, read at `:53-67`). `connection.update` replaces them and the connection token's (`connection.go:611-624`); the live sessions keep their own credential's until the next session (guard `connection_update`, `connection.go:28-29`).
- `connection.get` and `connection.list` are `Creds: web` (`register.go:232-239`).
- `baton session show` (`internal/cli/session.go:356-397`) prints `session.json` and sends nothing. The client has no `session.get` call (`internal/client/ops.go:147-156`: start and end).
- No budget names `session.get`: appendix C2 has none, and it returns the session whole (`internal/identity/fit.go:15-24`).

Two points where the code differs from the brief, neither a stop:
- **An agent can read another session of its own.** `sessionVisible` answers true for any session of the caller's actor (`session.go:515-516`), so an agent reads its earlier or parallel sessions, possibly on another connection. Who may read stays as it is (R178 changes no visibility). The permissions are withheld there: an agent reads them only on its own session.
- **The API reference has no `session.get` row.** Appendix A2's Sessions table holds `session.start` and `session.end` only (`docs/phase-1/api-reference.md:30-31`); this change adds the row. `session.list` and `session.revoke` have no rows either (a follow-up, not this change).

None of 2c's or slice 4's fixed interfaces names a session (`slice-2c-results.md`, "The fixed interfaces, as built"; `slice-4-plan.md` section 10).

**Plan.**
1. `api.SessionDetail`, `SessionView` with `scopes` and `session_scopes`, is `session.get`'s session. `SessionView`, so `session.start`, `session.list` and `connection.get`, does not change.
2. `session.get` adds them after `sessionView`, for a person reading any session it may read, and for an agent reading its own. `scopes` is the connection's now; for a person's CLI session, which has no connection, its personal token's, which never change. `session_scopes` is the session credential's, sent only when it differs as a set. A web session, which no permission limits, gets neither. Guards: `session_get_scopes` (off: the reply leaves them out) and `session_get_sibling_scopes` (off: an agent reading another of its sessions gets that session's).
3. The client's `GetSession`; `baton session show` asks the server with the session token and prints the permissions; when the server is not reached, or does not answer with the session, it prints the file's copy and says why.
4. README, the API reference's new row, OpenAPI and `schema.d.ts` regenerated.

**Verification standard.** An identity API test, on both engines, red without the handler change and red with each guard off: an agent's own read answers `scopes`; `session_scopes` appears only after an added permission and only on the session that lacks it; a sibling read and a web session carry neither. A CLI test, red against the old `session show`: the permissions are printed from the server, and the file's copy, with its note, when the server is gone. `session.start`'s reply is unchanged: its schema in OpenAPI and its size test. `session.get`'s bytes at the write limits are measured and recorded here.

## The change

- **`session.get`'s session is `SessionDetail`**: `SessionView` whole, with `scopes` and `session_scopes` (`internal/api/connection.go`). `SessionView` is unchanged, so `session.start`'s reply, `session.list`'s rows and `connection.get`'s latest session keep their schemas and bytes.
- **The handler** (`internal/identity/permissions.go`, called from `session.go`'s `session.get`) reads the session credential's scopes and, for an agent run, its connection's now, each sorted. `scopes` is the connection's (a person's CLI session: its personal token's, which no operation changes, so it never sends `session_scopes`); `session_scopes` is sent only when the two sets differ. A person gets them on any session `sessionVisible` lets it read; an agent on its own session only. A web session gets neither: no permission limits it.
- **Guards** `session_get_scopes` (off: the reply leaves the permissions out) and `session_get_sibling_scopes` (off: an agent reading another session of its own gets that session's), each with a case on both engines in `internal/identity/guardcases.txt`.
- **`baton session show`** reads the held session with its own token (`GetSession`, `internal/client/ops.go`) and prints `Permissions: …`, adding the session's own while they differ. It takes the server's answer only when it names the held session. When the server is not reached, or answers without the session, it prints the copy `session.json` holds, says why, and in JSON sets `from_file`. A configuration that cannot send (an open `cf-access.json`) is refused, as for every command that sends.
- **Docs**: the README's `connection.update` bullet and step 3 of *Enrolling an agent*; the API reference's new `session.get` row in A2.

## Commits

| Commit | What |
|---|---|
| `094730c` | The fix: `SessionDetail`, the handler and its guards, `GetSession`, `baton session show`, their tests, the README, the API reference's row, OpenAPI and `schema.d.ts` |
| This record | The premise, the change, the checks and the triage |

## Checks

PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, so every API test ran on SQLite and PostgreSQL.

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `identity`, `api`, `cli` and `client`, `gofmt -l` | clean |
| `go test` of `internal/identity` and `internal/api`, both engines | ok: 111 and 17 top-level tests passed (second run; the first is triaged below) |
| `go test` of `internal/cli`, `internal/client` and `internal/httpapi`, both engines | ok: 67, 27 and 24 tests |
| `TestSessionGetAnswersPermissions` with `-tags guardtest`, `BATON_GUARD_OFF=session_get_scopes` | failed on both engines, as its guard case expects: no read carried the permissions |
| The same with `BATON_GUARD_OFF=session_get_sibling_scopes` | failed on both engines, as expected: each sibling read carried them |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | regenerated; drift check clean. `SessionStartOut`'s session is still `SessionView`; `SessionDetail` adds only `scopes` and `session_scopes`, neither required |
| `web`: `npm ci`, `npm run typecheck`, `npm run build` (`schema.d.ts` changed) | clean; built, 8 files, nothing inline, nothing from another origin |
| `go test ./tools/checknames ./tools/namescan` | ok |

**Red runs:**
- `TestSessionGetAnswersPermissions` with `session.get`'s handler as it was (the reply built from `sessionView` alone), on SQLite: 7 failures, every read that should carry permissions (the agent's own session before and after `decide` is added, its next session, the lead's two reads, the CLI session's two reads).
- `TestSessionShowAsksTheServer` with `internal/cli/session.go` as it was at b9362ee: failed at its first check, `session show sent POST /v1/sessions` (the old command sends nothing, so the last request was the session start).

**`session.get`'s size.** No budget names it (appendix C2): it returns the session whole. Measured in `TestGoldenSizes` at the write limits (model and harness at 80 bytes, acting roles in 50 workspaces), with the lead reading an agent's session whose connection holds four permissions and the session two: 3,542 bytes in Latin, 3,936 in the three-byte script and 3,807 with escaped text. The most the permissions can add beyond that, six in one list and the five longest in the other, is 55 bytes, so at most 3,991. `session.start`'s reply is unchanged and stays within its 1 KB (`TestGoldenSizes`, unchanged checks).

**Tests graded.**
- `TestSessionGetAnswersPermissions` (`internal/identity/permissions_test.go`): keep. It holds R178's rules and both guard cases.
- `TestSessionShowAsksTheServer` (`internal/cli/session_show_test.go`): keep. It holds `session show`'s request, both outputs and the fallback.
- The `session.get` measurement in `TestGoldenSizes`: keep, merged into its existing `session.get` read.

## R90 triage

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `TestGoldenSizes`, three-byte and escaped scripts, both engines: `connection.list` rows of 365 bytes, over 360 | Tooling defect, in this change's own test | The first measurement gave the connection all six permissions. The world outlives each script, so the next scripts' `connection.list` rows held that connection, whose row at the write limits is 365 bytes with six permissions | The measurement keeps to four permissions, whose rows stay within 360 | identity, both engines: ok |
| `TestOpenAPIMatchesCommit` | Tooling order | The first run came before `scripts/gen-api.sh` | Regenerated | api, both engines: ok |

**Found, not fixed here.** A connection holding all six permissions has a `connection.list` row of 365 bytes at the write limits, over the 360-byte row budget: the row never cuts `scopes`, and no size test gave a connection more than two permissions. It predates this change, which touches no connection row. A follow-up for the coordinator.
