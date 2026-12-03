# Slice 1 build plan

**Summary.** Slice 1 turns the design's write path into the product's foundation and builds the first vertical slice on it. That slice is workspaces, tickets, the Basic workflow and the board; local accounts, machines, enrolment and tokens; and the layered agent identity on every write. Slice 1 also builds:

- the operation registry (one declaration per operation), which generates the HTTP routes and the OpenAPI file (a standard, machine-readable description of an HTTP API);
- `execute` (the one function every write passes) and its hash-chained events;
- a version on every mutable row;
- the redaction lint on every string input from the first commit;
- the names check.

The demo enrols one agent on two machines, shows each machine's writes attributed to it, and shows the agent refused a human-only move with `who_can`. The work is split into twelve packages. Two start beside the foundation, and seven run in parallel once the API contract is fixed.

- **Status:** proposed on 2026-10-10; an independent review was folded the same day (see "Review" at the end).
- **Inputs:** the brief and its addendum; the [design](../phase-1/design.md) and its [appendix](../phase-1/api-reference.md) as revised on 2026-10-10 with the spike's findings; the [review log](../phase-1/review-log.md); and the spike's [results](../../spike/RESULTS.md) and [README](../../spike/README.md). Bare section numbers (1.3) are the design's, and lettered ones (A2, G16) are the appendix's. *Stage n* is step n of the pipeline in design 1.1.
- **Owner decisions in force:** build new in Go, since the spike passed; Apache-2.0; no language constraint; and the product-name rule. Baton's code, docs, defaults, seed data and examples name none of the products or projects that led to it. Baton never restricts names in its UI, API or data.

**Verified while planning** (2026-10-10, Go 1.27.1, Node 26):

- A go.mod `ignore ./web/node_modules` line keeps Node's packages out of `go build ./...` and `go vet ./...`, even when one holds a broken `.go` file.
- `//go:embed all:dist` compiles when `dist/` holds only a `.keep` file.
- Huma v2.39.1 does the following:
  - accepts dotted operation ids (`ticket.update`);
  - emits OpenAPI 3.1;
  - refuses unknown body fields;
  - reports schema failures as 422 through the replaceable `huma.NewError`;
  - adds a `$schema` link to `example.com` to every response body unless `CreateHooks` is cleared;
  - serves a documentation page that loads remote scripts unless `DocsPath` is empty.
- Go's `encoding/json` decodes `{"title":"ab\xffcd"}` (with a raw 0xFF byte) and `{"title":"ab\ud800cd"}` to "ab", U+FFFD, "cd" with no error (checked during the review).
- The npm registry resolves openapi-typescript 7.13, openapi-fetch 0.17, React 19.3, Vite 8.3 and Playwright 1.64.
- `jq` and `curl` are installed.

**Not verified:** Playwright's browser download here, how the WebKit engine treats cookies on `http://localhost`, and every size and duration this plan estimates.

## Decisions at a glance

| # | Decision | Section |
|---|---|---|
| 1 | One Go module at the root (`module baton`), one shipped binary (`cmd/baton`); `spike/` stays as its own module, untouched | 1 |
| 2 | Drop bun: `database/sql` with server-side parameters on PostgreSQL (G16 asks slice 1 to confirm or change bun's client-side formatting) | 1 |
| 3 | Operations are declared once in `internal/api` (the contract); handlers bind by name; Huma (a Go library that builds HTTP routes and an OpenAPI description from Go types) generates the routes and `api/openapi.json` | 2 |
| 4 | Write handlers are split into phases (load, authorize, version, rules, apply), so every operation runs the stages in the design's order | 2 |
| 5 | No claims in slice 1. Guards that need later slices' data are either *vacuous* (they count open objects, and there are none yet) or *pending* (they pass, and the event records them) | 5 |
| 6 | The lint hook ships with the real default rules of D1, except `known-key-prefix` | 3 |
| 7 | Workspace ids stay integers internally, as in the spike; every other id is a 28-byte prefixed sortable id | 3 |
| 8 | Labels and assignees live in side tables, so filters are the same SQL on both engines | 3 |
| 9 | The event row keeps the actor's identity as canonical JSON, plus four copied id columns; the chain hash covers both | 3 |
| 10 | Personal tokens only start human CLI sessions; machine tokens start agent sessions and read | 4 |
| 11 | The CLI gets `serve`, `enroll`, `session` and one generic `baton call <operation>`; per-operation commands are slice 5's | 7 |
| 12 | No CI configuration is committed; every check is a script that CI can call | 9 |
| 13 | `event.read` with long-poll moves forward from slice 3 (design 17). C5's live board and A3's "revocation closes long-polls within 1 s" need it in slice 1, and the spike's code ports cheaply. Slice 3 keeps SSE, the multi-workspace feed and the load test | 2 |
| 14 | The CSRF token is derived from the web session's secret, never stored, so a reload or a second tab can fetch it again | 4 |
| 15 | Labels are declared in the workspace config; an undeclared label is refused | 5 |
| 16 | Feature packages plug in through one `deps.Module` value each, and the import graph is fixed, so the foundation's wiring compiles before any feature exists | 12 |

## Coordinator rulings (2026-10-10)

These settle the open points from the design fold and from this plan. They bind every package.

| # | Ruling |
|---|---|
| R1 | The design's length after the "Changes since approval" section (about 9,300 words) is accepted. |
| R2 | A takeover that finds no live claim, whether none is active or the active one is dead, proceeds as a plain claim. A dead claim is first expired at its `expires_at`, or revoked if its session ended. The response says `took_over: false` and names the claim that had ended. No `claim_changed` with `current: null`. |
| R3 | A claim that is dead because its session ended is recorded as revoked, not expired, as the reaper does. |
| R4 | Removing a principal from a workspace, and a restore, follow the same rule: dead claims are expired first, at `expires_at` (or revoked, per R3), and live ones are revoked. |
| R5 | The write time-out defaults to 15 s. |
| R6 | `500 outcome_unknown` is retryable only when the request carried an idempotency key. |
| R7 | An agent's takeover of a human's claim gets `403 human_only` with `who_can`, not `role_not_held`. |
| R8 | The proposed core MCP profile's measurement becomes reproducible in slice 5, when the tool lists are built. |
| R9 | Whether common MCP clients act on `tools/list_changed` is checked in slice 5, before design question 6's default is relied on. |
| R10 | Owner question 1 takes its default: slice 1 is not used for real work before slice 3, so pending guards pass and are recorded. |
| R11 | Owner question 2 takes its default: the module path stays the neutral `baton`. The code now lives in a private repository, and putting that host's path into every import buys nothing yet. |
| R12 | Every assumed resolution in section 13's design-gap table is accepted, as are the review fold's choices: labels declared in config for slice 1, revisited if agents find it heavy; `403 access_required` for a credential of the wrong kind; no `public_url` in the enrolment code. A failed CSRF token or origin check is `403 csrf_failed`, not 401: the caller is authenticated but the request is not trusted. |
| R13 | `event.read` with long-poll moves from slice 3 to slice 1 (decision 13). The design notes the move. |

The design and appendix are updated for R2, R3, R4, R7, R12's new codes and R13, in a commit separate from the code.

## 1. Repository layout

```
go.mod                   module baton; go 1.27; ignore ./web/node_modules
cmd/baton/               main: the cobra root command (the only shipped binary)
internal/
  app/                   wiring: config, store, registry, every feature package's Module, HTTP server, scheduler
  deps/                  what feature packages receive: Deps, Job and Module (section 12)
  config/                flags and environment for `serve` and the local commands
  store/                 engines, pools, writer gate, instance lock, migration runner (ported)
  store/migrations/      goose (the migration library) files: shared SQL, plus Go migrations for dialect DDL
  canon/                 RFC 8785 canonical JSON, one fixed byte encoding per value (ported)
  clock/                 wall and fake clocks, sortable ids, token generation (ported)
  problem/               the problem type and every slice 1 error code with its constructor
  registry/              operation specs, start-up validation, coverage checks
  api/                   THE CONTRACT: every slice 1 operation's spec and Go input and output types
  core/                  execute: the stages, write transaction, events, idempotency, versions
  auth/                  identify credentials, cookies and CSRF, address binding, passwords, throttles
  identity/              handlers: setup, accounts, machines, enrolment, sessions, tokens, revocation
  secevent/              the security-event stream (aggregated in memory, flushed)
  workflow/              workflow config types, validation, the Basic seed, the guard evaluator (pure)
  workspace/             handlers: workspaces, config, members
  seed/                  the first-start Basic workspace; `--demo` Project A
  ticket/                handlers: tickets, transitions, the board
  watermark/             per-stream committed-sequence watermarks: Advance, Head, Wait (ported)
  feed/                  event.read: paging, filters, the long-poll and its credential recheck (ported)
  lint/                  the redaction-lint rules of D1 and their fixtures
  httpapi/               the Huma API built from the registry; middleware; the embedded UI
  cli/                   cobra commands, including the generic `baton call`
  client/                the Go HTTP client used by the CLI and the soak
  guard/                 named guards, switched off only in `guardtest` builds (ported)
  check/                 invariants as queries: the runner and chain verification (ported); features register theirs
  testenv/               a fresh database per test on each engine (ported)
  apitest/               the API test harness: a world with lead, and impl-1 on box-a and box-b (section 9)
api/openapi.json         generated from the registry and committed
web/                     the React, TypeScript and Vite UI; web/web.go embeds web/dist
  src/api/schema.d.ts    generated from api/openapi.json and committed
  e2e/                   Playwright tests
tools/openapi/           writes api/openapi.json
tools/soak/              the slice 1 soak
tools/checknames/        the names check that scripts/check-names runs
scripts/                 with-postgres.sh, guard-check.sh, gen-api.sh, check-api-drift.sh, check-names, check-all.sh
demo/slice-1.sh
spike/                   unchanged: slice 0's evidence, with its own go.mod
README.md                new at the root
```

`go test ./...` at the root does not enter `spike/`, because that directory has its own `go.mod`. The UI's build output is embedded from `web/dist`. `.gitignore` changes `/web/dist/` to `/web/dist/*` with `!/web/dist/.keep`, so that a Go build without a UI build still compiles; that binary then serves a one-line page that says the UI was not built. The module path is the neutral `baton` until the owner names a public home (question 2).

**What is ported from `spike/`, and what is rewritten.** *Ported* means copied with its tests, then renamed and trimmed. The spike's mechanisms survived 10,000 adversarial rounds per engine and 96 guard cases, and the review's defects were fixed in them. A *guard* is the code that enforces one invariant; a *guard case* switches it off in a test build and expects its test to fail. *Rewritten* means the spike's version was shaped by its narrow scope.

| Spike | Slice 1 | How | Why |
|---|---|---|---|
| `internal/store`: engines, separate reader and writer pools, SQLite's one writer connection and arrival-order gate, durable pragmas (`fullfsync` on macOS), PostgreSQL's `statement_timeout` lock budget, `IsBusy`, `IsConnLost`, the instance lock files | `internal/store` | Ported; bun removed | Proven; G16's rules are in this code |
| `store/migrations/00001_init.sql` | `store/migrations/` | Rewritten | The spike's schema is a reduced model: tokens on machine rows, the handle used as the principal id, no credential table, no versions on identity rows. Slice 1 follows appendix E |
| `internal/canon` | `internal/canon` | Ported as is | Slice 1's payloads still carry integers only; a non-integer number stays refused |
| `core/write.go`: `begin`, both lock statements, the whole-wait budget, `now` after the lock, `appendEvent`, `chainHash`, the deadline checked before a `COMMIT` that is never cancelled, `classify`, detached writes | `internal/core` | Ported | This is the design's mechanism (1.3, G16) |
| `core/tickets.go` idempotency (a retried write takes effect once): `requestHash`, `lookupIdem`, `replay`, `putIdem`, `markReplayed` | `internal/core` | Ported | Same |
| `core/service.go`, `identity.go`, the per-operation methods (`TakeClaim`, `CreateTicket`, `StartSession`) | `core`, `auth`, `identity`, `ticket` | Rewritten | Per-operation methods give way to one registry-driven `Execute`; identity grows from machine and session tokens to eight credential kinds |
| `core/clock.go` | `internal/clock` | Ported; ids become 26-character sortable ids (48 bits of milliseconds, 80 random bits, base32) behind a prefix | Appendix C1 measured with 28-byte ids |
| `core/feed.go`'s watermark (`Advance`, `Head`, and the wait re-checked under its mutex) | `internal/watermark` | Ported, as a leaf package that `core` imports | Proven (`TestLongPollCommitBetweenReadAndWait`). In the spike it lived inside `core`; split out, it lets `core` wake waiters without importing `feed` (section 12) |
| The long-poll (a request held open until something changes) and event reads, with the credential recheck before every read | `internal/feed` | Ported onto `event.read` | Proven (`TestLongPollEndsWithSession`, `TestHeadSeqNeverBehindCursor`) |
| `core/claims.go` | — | Not in slice 1 | Slice 3 ports it with idle limits, runs and parking |
| `internal/guard` | `internal/guard` | Ported; the variable becomes `BATON_GUARD_OFF`; each package declares its own guard names | One shared list would be edited by every work package |
| `internal/check` | `internal/check` | Ported: the runner and chain verification. Rows-against-events checks are registered by the package that defines the rows and payloads, through its `Module`: tickets (P5), members and config (P4), identity (P3) | The payload shapes belong to those packages |
| `internal/testenv` | `internal/testenv` | Ported; `BATON_TEST_PG_URL`; `BATON_REQUIRE_PG=1` turns a skipped PostgreSQL subtest into a failure | |
| `internal/httpapi` | `internal/httpapi` | Rewritten on Huma; ports the panic recovery and counting, `Retry-After`, problem rendering and detached reads | The registry generates the routes |
| `httpapi/cancel_test.go`, `panic_test.go` | `internal/httpapi` | Ported against slice 1's operations | |
| `cmd/soak`, the soak: rounds of concurrent, randomly cancelled requests with the invariants checked after every round | `tools/soak` | Rewritten for slice 1's operations; same pattern | The pattern is the asset, and the operations differ |
| `scripts/with-postgres.sh`, `guard-check.sh` | `scripts/` | Ported. `with-postgres.sh` exports one documented variable, `BATON_TEST_PG_URL` (the spike's was `BATON_SPIKE_PG_URL`), which the tests and the demo read; guard cases are read from per-package files | |
| `internal/mcptools`, `cmd/toolsize`, `cmd/spike`, `cross-build.sh` | — | Not ported | MCP is slice 5; release builds are slice 5 |

**Dropping bun (decision 2).** The design (13, G16) names bun, but asks slice 1 to confirm or change bun's client-side argument formatting, which forces pgx into its simple protocol. The spike's SQL is all hand-written; it uses bun only as a database handle and an argument formatter. Slice 1 uses `database/sql` directly, with the pure-Go SQLite driver and pgx's standard-library driver in its default extended protocol. Arguments then travel as parameters rather than as quoted text, and a value that cannot be stored comes back as a typed database error, never a malformed query. A thinly maintained library also leaves the stack. The cost is a 20-line `rebind` (it turns `?` into `$1`, `$2` and so on for PostgreSQL) and hand-written row scanning, which the spike already does. Stage 2 still refuses NUL and invalid UTF-8 (`400 validation_failed`), and over HTTP it must do so before decoding. Go's `encoding/json`, which Huma uses, turns each invalid byte, and each unpaired surrogate escape such as `\ud800`, into U+FFFD (the replacement character) without an error; both were checked here on Go 1.27.1. A check on the decoded strings, as in the spike, would therefore silently rewrite stored text. So `httpapi` refuses a body whose raw bytes fail `utf8.Valid`, or that holds an unpaired surrogate escape, before Huma decodes it; the NUL check stays after decoding. Package P0 re-runs the ported stress test and guard check on the new path before anything builds on it. If the coordinator keeps bun instead, nothing else in this plan changes.

## 2. The operation registry and generated surfaces

**How generation works.**

1. `internal/api` declares each operation as a `registry.Spec` (below), with Go input and output types. Those types carry Huma's struct tags (`path`, `query`, `header`, `json`, `maxLength`, `pattern`, `enum`) and a `lint` tag on every string field.
2. `internal/httpapi` walks the registry and calls `huma.Register` once per operation. The handler builds the credential input from the request and calls `core.Execute`.
3. `tools/openapi` builds the same Huma API without a database and writes `api/openapi.json` (OpenAPI 3.1), which is committed.
4. `scripts/gen-api.sh` regenerates that file and the UI's `web/src/api/schema.d.ts`. `scripts/check-api-drift.sh` fails, and prints the fix, when either differs from what is committed.
5. Slice 5 adds the CLI and MCP generators, which read the same registry.

**Huma settings** (each verified above): `DocsPath = ""`, so no page loads remote scripts; `CreateHooks = nil`, so no `$schema` link is added to responses (it would also break the 200-byte write acknowledgement); and `OpenAPIPath = "/v1/openapi"`. `huma.NewError` is replaced, so that every status Huma or the router produces becomes a Baton problem document with a fix. One test per row (`TestHumaStatusesMapToCodes`):

| Huma or router status | Baton problem |
|---|---|
| 400 or 422 (a schema failure) | 400 `validation_failed`, naming the field |
| 404 (no route) or 405 (no such method on the path) | 404 `not_found`; the fix points to `GET /v1/openapi.json` |
| 413 (a body over 1 MB) | 413 `too_large` |
| 415 (a body that is not JSON) | 415 `unsupported_media_type` |
| 500 | 500 `internal`, counted |

Baton's own refusals are `problem.Problem` values that implement Huma's status-error interface. JSON bodies are limited to 1 MB.

**The spec** (fixed by this plan; P0 writes it):

```go
// internal/registry
type Spec struct {
	Name, Method, Path, Summary string
	Creds     Cred     // bit set of credential kinds that may call: Web, AgentSession, CLISession, Machine, Personal, Link, Code, None
	Access    Access   // Viewer (read), Writer (member, agent or admin), Admin, Operator, Self
	Scope     Scope    // the token scope needed: Read or Write
	Floor     bool     // the human-only floor: a web session only. Admin and Operator operations are always floor
	Stream    Stream   // locked first: Instance, or Workspace located by a path parameter or a ticket key; c.LockWorkspaces adds more
	Key       KeyRule  // KeyNone, KeyAccepted, KeyRequiredForAgents
	Versioned bool     // takes expected_version
	In, Out   any      // zero values of the input and output types
	Errors    []string // the problem codes it may return (OpenAPI, tests and the soak's allow-lists)
	Events    []string // the event types it may record
}

// internal/core: a write handler is split into the design's stages, so each operation runs them in order.
type Write[I, T, O any] struct {
	Load      func(c *Cmd, in *I) (*T, error)          // under the lock: the target (nil for a create)
	Authorize func(c *Cmd, in *I, t *T) error          // stage 7: floor, roles, human-only fields
	Version   func(c *Cmd, in *I, t *T) error          // stage 9: c.CheckVersion(…)
	Rules     func(c *Cmd, in *I, t *T, v *Violations) // stage 10: report every broken rule
	Apply     func(c *Cmd, in *I, t *T) (*O, error)    // stage 11: conditional updates and c.Emit(…)
}
func BindWrite[I, T, O any](r *registry.Registry, name string, h Write[I, T, O])
func BindRead[I, O any](r *registry.Registry, name string, h func(ctx context.Context, c *ReadCmd, in *I) (*O, error))
```

`Execute` runs stages 1 to 13 around these phases: identify, validate, preauthorize, the first idempotency lookup, the lint, then the lock, the recheck and the second lookup. After the phases come the event append and the commit. Stage 8 (the lease) has nothing to check in slice 1. A command that writes to more than one stream, such as `setup.complete`, `workspace.create`, `principal.update`, `machine.revoke`, `token.revoke` or `me.password_change`, calls `c.LockWorkspaces(ids)` in `Load`: it locks them in ascending id order, after the spec's stream and inside the same lock budget, as the spike's `lockWorkspaces` does. `c.Emit` then names the event's stream, and an event for a stream that is not locked is a bug that test builds turn into a failure. Reads run detached from the caller, on the reader pool, in one short transaction, under a 5 s server-side limit (G16).

**The server refuses to start, and a test fails,** unless each of these holds:

- every spec declares its credentials, access and scope;
- every write declares its stream and its key and version rules;
- every operation has a handler bound with the declared types;
- every string field of a write's input has a lint class (D2);
- every code in `Errors` exists in `internal/problem`.

Test builds also fail any request whose handler returns a code that is not in its `Errors`.

### The slice 1 operations

Credential notation:

- **web**: a web session (cookie and CSRF token), the only credential that passes the floor (what only a human in a web session may do, I14);
- **session**: an agent or human CLI session token;
- **machine**: a machine token;
- **personal**: a personal token;
- **link**: a setup, invitation or password-reset link;
- **code**: an enrolment code.

*Read* and *write* name both the workspace capability and the token scope; a viewer only reads. *Read* accepts a web session, a session token or a machine token; *write* accepts a web session or a session token. A personal token is never used directly: it only starts `human_cli` sessions (decision 10). *Admin* and *operator* are the access needed. Write rules use A1's terms *key* and *version*. Identity operations lock the `instance` row, and those that end sessions also lock each workspace in scope by ascending id (A4).

**Setup and accounts** (instance stream)

| Operation | HTTP | Who | Write rules and behaviour | Events |
|---|---|---|---|---|
| `setup.complete` | `POST /v1/setup` | link | 404 once an operator exists; creates the first operator, makes them admin with role `owner` of every workspace without an admin (Basic, and Project A under `--demo`), and signs them in. A sign-in's answer is at most 1 KB: it lists the memberships that fit, by key, with `memberships_count` and `truncated`, and `auth.session` lists them all (slice 1 ruling R14) | `setup.completed`, `principal.created`, `member.added`, `session.started` |
| `auth.login` | `POST /v1/auth/login` | none; same origin | Throttled per account and per address. A handle that cannot be a handle (it breaks the handle pattern) fails the schema with `400 validation_failed`; any handle that could exist, whether or not it does, and a wrong password get the same `401 unauthenticated`, so nothing about which handles exist is told (ruling R20) | `session.started` |
| `auth.logout` | `POST /v1/auth/logout` | web | | `session.ended` |
| `auth.session` | `GET /v1/auth/session` | web | The signed-in principal, operator flag, every membership, CSRF token and theme | — |
| `me.update` | `PATCH /v1/me` | web | version; display name, theme | `principal.updated` |
| `me.password_change` | `POST /v1/me/password` | web | Needs the current password; ends the human's other web sessions | `principal.password_changed`, `session.ended` |
| `principal.create` | `POST /v1/principals` | web · operator | key; a human gets a 24-hour invitation link, shown once. A keyed replay withholds the link (section 3); `principal.reset_link` issues a new one | `principal.created`, `credential.issued` |
| `principal.list` | `GET /v1/principals` | web · operator, or admin (principals in their workspaces) | Paged by handle: up to `limit` rows or 8 KB, whichever comes first; a row over 360 bytes has its display name cut and says `truncated` (slice 1 ruling R14) | — |
| `principal.get` | `GET /v1/principals/{handle}` | web · operator, or admin (principals in their workspaces) | One principal whole, as `principal.list` would list it (slice 1 ruling R14) | — |
| `principal.update` | `PATCH /v1/principals/{handle}` | web · operator | version; display name, operator flag, disabled. Disabling ends the principal's sessions and revokes its tokens in the same command | `principal.updated`, `credential.revoked`, `session.ended` |
| `principal.reset_link` | `POST /v1/principals/{handle}/reset-link` | web · operator | Voids earlier links; valid 24 hours | `credential.issued` |
| `password.link_accept` | `POST /v1/password-links/accept` | link | Sets the password from an invitation or reset link, ends the account's live web sessions in the same command (`session.ended`, `end_reason` revoked), then signs in. With `end_tokens` on a reset link it also revokes the account's personal tokens (`credential.revoked`) and ends the CLI sessions they started (ruling R19) | `principal.password_changed`, `session.ended`, `credential.revoked`, `session.started` |

**Workspaces and members**

| Operation | HTTP | Who | Write rules and behaviour | Events |
|---|---|---|---|---|
| `workspace.create` | `POST /v1/workspaces` | web · operator | key; Basic config; names its first admin, who holds role `owner` (A6) | `workspace.created` (instance stream), `config.changed`, `member.added` |
| `workspace.list` | `GET /v1/workspaces` | web, session or machine | The caller's workspaces; operators see all. Paged by key: up to `limit` rows or 8 KB, whichever comes first; a row over 360 bytes has its name and role labels cut, with `roles_count`, and says `truncated`, for `workspace.get` to return whole (slice 1 ruling R14) | — |
| `workspace.get` | `GET /v1/workspaces/{ws}` | read | | — |
| `config.get` | `GET /v1/workspaces/{ws}/config` | read | | — |
| `config.change` | `PUT /v1/workspaces/{ws}/config` | web · admin | `expected_version` against `config_version`; the whole config is validated and every problem reported at once (`422 config_invalid`); a refusal that would pass 1.5 KB lists the problems that fit, counts the rest under `omitted`, and its fix names `config.validate`, which lists them all (slice 1 ruling R14) | `config.changed` |
| `config.validate` | `POST /v1/workspaces/{ws}/config/validate` | read | A dry run: checks a proposed config as `config.change` does and lists every problem at once, storing nothing and recording no event. Over a cookie it needs the CSRF token, as every request other than `GET` does (slice 1 ruling R14) | — |
| `member.list` | `GET /v1/workspaces/{ws}/members` | read | Paged by handle: up to `limit` rows or 8 KB, whichever comes first; a row over 360 bytes has its display name and role labels cut, with `roles_count`, and says `truncated` (slice 1 ruling R14) | — |
| `member.get` | `GET /v1/workspaces/{ws}/members/{handle}` | read | One member whole: what a truncated `member.list` row cut (slice 1 ruling R14) | — |
| `member.add` | `POST /v1/workspaces/{ws}/members` | web · admin | key; access and free role labels; an unknown principal gets `422 invalid_reference` | `member.added` |
| `member.update` | `PATCH /v1/workspaces/{ws}/members/{handle}` | web · admin | version; `422 last_admin` if no human admin would remain | `member.updated` |
| `member.remove` | `POST /v1/workspaces/{ws}/members/{handle}/remove` | web · admin | version; `last_admin`; the principal's sessions keep no acting role there, so their next write is refused | `member.removed` |

**Machines, sessions and tokens** (instance stream)

| Operation | HTTP | Who | Write rules and behaviour | Events |
|---|---|---|---|---|
| `machine.add` | `POST /v1/machines` | web · admin of every listed workspace, or operator | key. The agent must be a member of each workspace, and the responsible human a human member. The reply holds the enrolment code and the `baton enroll` command, shown once; a keyed replay withholds them, and `machine.reissue_code` issues a new code | `machine.added`, `credential.issued` |
| `machine.list` | `GET /v1/machines?workspace=&responsible=me` | web · admin or operator; or any human, for the machines they are responsible for | Visibility as A3 states it; last use includes uses not yet flushed (E2). Paged: up to `limit` rows or 8 KB. Each row is a summary of at most 360 bytes: how many live sessions, the latest in brief, never every one, and when it was last used; what does not fit at the write limits is cut, counted and marked `truncated` (slice 1 ruling R14) | — |
| `machine.get` | `GET /v1/machines/{id}` | as `machine.list` | One machine whole: address binding, token expiry, where it was last used from, the whole revoke reason, every workspace, the latest live session whole and how many there are (slice 1 ruling R14) | — |
| `machine.reissue_code` | `POST /v1/machines/{id}/enrolment-code` | web · admin of every workspace the machine lists, or operator | Before enrolment only; voids the old code | `credential.revoked`, `credential.issued` |
| `machine.confirm` | `POST /v1/machines/{id}/confirm` | web · the named responsible human | version | `machine.confirmed` |
| `machine.revoke` | `POST /v1/machines/{id}/revoke` | web · admin or operator | A reason. An admin whose workspaces do not cover all of the machine's removes only theirs (A3); otherwise it revokes the machine token and ends its sessions, and their long-polls close within 1 s | `machine.revoked`, `credential.revoked`, `session.ended` |
| `machine.enroll` | `POST /v1/enroll` | code | Throttled. Single use, valid 15 minutes, void after 5 failures. The host label must match the one the admin entered (`403 machine_mismatch`). Binds the install id. The answer is at most 1 KB: it lists the machine's workspaces that fit, with `workspaces_count` (slice 1 ruling R14) | `machine.enrolled`, `credential.issued` |
| `session.start` | `POST /v1/sessions` | machine (agent run) or personal (human CLI) | With a machine token, the install id and host label must match the machine record (`403 machine_mismatch`); with a personal token they are self-reported; each acting role must be held (`403 role_not_held`); `client_version` is checked (`426 client_too_old`); the token is bound to the client's address. The answer is at most 1 KB: what does not fit is cut (the model, harness and harness version to 40 bytes, then the acting roles, with `acting_roles_count`) and it says `truncated`; `session.get` returns the session whole (slice 1 ruling R14) | `session.started` |
| `session.end` | `POST /v1/sessions/{id}/end` | that session's own token | | `session.ended` |
| `session.list` | `GET /v1/sessions` | session (its own principal's), or web · admin (principals in their workspaces) | `live=`, `machine=`, `workspace=`. Paged: up to `limit` rows or 8 KB. Each row is a summary of at most 360 bytes; the model and harness are cut to 40 bytes, the acting roles to the first that fit with `acting_roles_count`, and a row cut says `truncated` (slice 1 ruling R14) | — |
| `session.get` | `GET /v1/sessions/{id}` | as `session.list` | One session whole: its machine, responsible human, expiry and what the client reported of itself (slice 1 ruling R14) | — |
| `session.revoke` | `POST /v1/sessions/{id}/revoke` | web · operator; an admin of every workspace the session acts in; or a human for their own sessions | A reason. An admin of only some of them gets `403 access_required`, whose fix names `member.remove` or `machine.revoke`, which act on their workspaces alone | `session.ended` |
| `token.create` | `POST /v1/me/tokens` | web | A label, some of the human's own workspaces, scopes, expiry of at most a year; shown once, and withheld from a keyed replay. The answer is at most 1 KB: the label, then the workspaces, are cut to fit, counted and marked `truncated` (slice 1 ruling R14) | `credential.issued` |
| `token.list` | `GET /v1/me/tokens` | web | When and from where each was last used, including uses not yet flushed (E2). Paged, newest first: up to `limit` rows or 8 KB; a row over 360 bytes has its label and workspaces cut, with `workspaces_count`, and says `truncated` (slice 1 ruling R14) | — |
| `token.get` | `GET /v1/me/tokens/{id}` | web · the token's owner | One of the caller's tokens whole, without its secret (slice 1 ruling R14) | — |
| `token.revoke` | `POST /v1/tokens/{id}/revoke` | web · the token's owner or an operator | Ends its CLI sessions | `credential.revoked`, `session.ended` |

**Tickets, board and feed** (workspace stream)

| Operation | HTTP | Who | Write rules and behaviour | Events |
|---|---|---|---|---|
| `ticket.create` | `POST /v1/workspaces/{ws}/tickets` | write | key (required from agents); created in the workflow's initial state; labels must be declared in the config (`422 invalid_reference`) | `ticket.created` |
| `ticket.get` | `GET /v1/tickets/{key}` | read | Compact by default; `full=true`, `fields=`, `max_chars=`; includes `next_transitions` (targets, their needs, their pending guards). `view=current` arrives with the snapshot in slice 2 | — |
| `ticket.list` | `GET /v1/workspaces/{ws}/tickets` | read | 20 rows by default (at most 200), cursor, `total`. Filters: `state` (repeatable), `category`, `type`, `label`, `assignee` (a handle or `me`), `changed_since_seq`. With `changed_since_seq`, rows come in (`updated_seq`, id) order and the first page pins `as_of_seq` in the cursor: no ticket repeats within one scan, and a ticket changed during the scan appears in the next scan, which starts from `as_of_seq` | — |
| `ticket.update` | `PATCH /v1/tickets/{key}` | write | version; title, type, priority, labels (declared only), assignees, fields. Human-only fields refuse token writes (`403 human_only`); a value that breaks the current state's required fields is refused (`422 required_fields_missing`) | `ticket.updated` |
| `ticket.transition` | `POST /v1/tickets/{key}/transition` | write; human-only edges need web | version; `to`, optional `fields`, `reason` and `confirm_open_waits`; every broken rule reported at once (section 5) | `ticket.transitioned` |
| `board.get` | `GET /v1/workspaces/{ws}/board` | read | Columns (states in order, category, count, and any work-in-progress (WIP) limit, shown only), compact cards and `as_of_seq`; done and closed tickets leave it 7 days after entering their state | — |
| `event.read` | `GET /v1/workspaces/{ws}/events` | read | `after`, `wait` (at most 600 s), `limit` (50; at most 500), `types`, `ticket`, `full`; at most 4 open long-polls per credential (`429 rate_limited`); every page carries `epoch` and `head_seq` (A9) | — |

Outside the registry: `GET /healthz`, `GET /readyz` (the database is reachable and migrations are applied), `GET /v1/openapi.json`, and the UI's files, with `index.html` for any other path that does not start with `/v1/`.

**Left out on purpose, by slice.**

- **Slice 2:** `summary.get` and `summary.update`, `entry.*`, `review.submit`, `item.*`, `wait.*` (including `wait.cancel`), `owed.list`, `link.*`, every `decision.*`, `snapshot.get`, `handoff.write`, `ticket.get?view=current`, the `ready_for=me` and `blocked_on=human` filters, parent tickets, and the cycle check.
- **Slice 3:** every `claim.*`, WIP enforcement, the `claimed_by=me` filter, `notices` (including telling an account's owner of repeated sign-in failures, from the security-event stream: ruling R21), server-sent events (SSE, a one-way HTTP stream, at `…/events/stream`) and the multi-workspace `GET /v1/events`, per-credential rate limits beyond login, enrolment and long-polls, `server.stopped` and `server.restarted`, G1's `clock.jumped` and start-up clock check, and `security_event.list` with its operator page (slice 1 writes the stream; slice 3's rate limits add most of its rows, so the page is built where it has something to show). With claims, the CLI rotates a session in A3's order, which `baton session start --replace` (end the held session, then start) cannot keep: start the new session, resume its own claims with `resume: true` takeovers, then end the old one, holding both tokens until the old one has ended; slice 3 adds that rotation to `baton session` (or slice 5 to `baton run`), and `--replace` refuses while the held session holds claims (follow-up review, finding cli-replace-vs-a3-rotation).
- **Slice 4:** `attachment.*`, `lint.check`, `lint.scan`, workspace lint rules and allow-lists, redaction, `template.*`, the `known-key-prefix` rule, and the PostgreSQL runtime role (G6).
- **Slice 5:** `digest.get`, `search.query`, `POST /v1/read-markers`, `import.apply`, webhooks and inbound events, watchers, `baton run`, `baton mcp`, the generated CLI, export and restore, the compose file and the timed fresh install.
- **Later, unless cheap at the time:** OpenID Connect and passkeys.

**Event types.** Each operation records the past tense of its name (A1). Beyond appendix A10's list, slice 1 adds `setup.completed`, `principal.created`, `principal.updated`, `principal.password_changed`, `workspace.created`, `member.updated`, `machine.added`, `machine.confirmed` and `machine.revoked`.

**Error codes in slice 1.** `internal/problem` holds all of them from P0 on, so no work package edits that file.

| Status | Codes |
|---|---|
| From appendix B | 400 `validation_failed`; 401 `unauthenticated`, `token_revoked`, `session_ended`; 403 `machine_mismatch`, `role_not_held`, `scope_missing`, `human_only`; 404 `not_found`; 409 `version_conflict`, `blocked`; 413 `too_large`; 415 `unsupported_media_type`; 422 `idempotency_key_required`, `idempotency_key_reused`, `transition_not_allowed`, `required_fields_missing`, `redaction_lint`, `invalid_reference`; 426 `client_too_old`; 428 `version_required`; 429 `rate_limited`; 500 `outcome_unknown`; 503 `busy` |
| New (proposed for appendix B) | 403 `access_required`: the caller's access or credential kind is not enough (a viewer writing, a member calling an admin operation, a non-operator calling an operator one, a machine token writing), with `who_can` naming the admins or operators, or the credential that would pass. 422 `config_invalid`: every problem in a config, as `violations`. 422 `last_admin`: the change would leave a workspace with no human admin |
| Internal | 500 `internal`, counted; the tests and the soak fail on one |

## 3. Data model and migrations

**Conventions** (appendix E):

- Ids are a prefix plus a 26-character sortable id: `p_` principal, `m_` machine, `cr_` credential, `s_` session, `t_` ticket, `se_` security event. That is 28 bytes, as C1 assumed. The UI shows the prefix and the last four characters (`s_…7K2F`).
- Workspace ids are integers, assigned under the instance lock from `instance.next_workspace_id`. Stream 0 is the instance stream, as in the spike, so the ported lock, feed and chain code keeps its integer stream ids. The API never shows a workspace id, only its key.
- Times are UTC milliseconds from the server clock.
- JSON columns hold canonical JSON as `TEXT`.
- Booleans are `BIGINT` 0 or 1, the spike's shared subset.
- Every mutable table has `version`, `created_at`, `created_by`, `updated_at` and `updated_by`.
- Dialect code exists only in migrations: shared SQL files, plus goose Go migrations (Go functions that goose runs in sequence with the SQL files) for the event triggers, which differ by engine.

**Instance-level tables**

| Table | Columns (beyond the conventions) | Unique and indexes |
|---|---|---|
| `instance` | `id` (1), `lock_count`, `event_seq`, `head_hash`, `last_now`, `epoch`, `next_workspace_id`, `min_client_version` | — |
| `principal` | `id`, `kind` (human, agent), `handle`, `display_name`, `operator`, `password_hash` (argon2id, a slow password-hashing function), `theme` (dark, light), `disabled_at` | `handle` |
| `machine` | `id`, `principal_id`, `install_id` (null until enrolled), `host_label`, `address_binding` (subnet, exact, off), `responsible_human`, `responsible_confirmed_at`, `enrolled_at`, `revoked_at`, `revoked_by`, `revoke_reason` | (`principal_id`, `install_id`) |
| `credential` | `id`, `kind` (web_session, personal_token, machine_token, session_token, enrolment_code, invitation, password_reset, setup_link), `principal_id`, `machine_id`, `session_id`, `label`, `scopes` (JSON), `workspaces` (JSON list of workspace ids), `issued_by`, `issued_at`, `expires_at`, `used_at` (single-use kinds), `revoked_at`, `revoked_by`, `secret_hash`, `bound_address`, `failed_attempts` | `secret_hash`; (`kind`, `machine_id`) where `revoked_at` is null and `kind` is `machine_token` or `enrolment_code`, so a machine holds one live machine token and one live code but any number of session tokens |
| `session` | `id`, `kind` (agent_run, web, human_cli), `principal_id`, `machine_id`, `credential_id`, `acting_roles` (JSON: workspace id to role), `responsible_human`, `launched_by` (always null until `baton run --launcher`), `started_at`, `expires_at`, `ended_at`, `end_reason`, `address`, `client`, `client_version`, `model`, `harness`, `harness_version`, `reported_install_id`, `reported_host_label` (human CLI sessions, labelled "reported") | (`principal_id`, `ended_at`) |
| `security_event` | `id`, `minute`, `bucket` (minute, credential or attempted handle, address, code), `credential_id`, `principal_id`, `address`, `code`, `rule_id`, `count`, `first_at`, `last_at` | `bucket` |
| Touch tables (E2) | `session_seen` (`session_id`, `last_seen_at`); `credential_use` (`credential_id`, `last_used_at`, `address`, `install_id`) | Primary keys |

**Workspace-level tables**

| Table | Columns | Unique and indexes |
|---|---|---|
| `workspace` | `id`, `key`, `name`, `config` (canonical JSON), `config_version`, `next_ticket_no`, `event_seq`, `head_hash`, `lock_count`, `last_now` | `key` |
| `membership` | `workspace_id`, `principal_id`, `access` (admin, member, viewer, agent), `role_labels` (JSON) | Primary key (`workspace_id`, `principal_id`) |
| `ticket` | `id`, `workspace_id`, `number`, `type`, `title`, `state`, `priority`, `fields` (JSON object), `state_entered_at`, `updated_seq` | (`workspace_id`, `number`); (`workspace_id`, `state`); (`workspace_id`, `updated_seq`) |
| `ticket_label`, `ticket_assignee` | `workspace_id`, `ticket_id`, `label` or `principal_id` | Primary keys; (`workspace_id`, `label`), (`workspace_id`, `principal_id`) |
| `event` | `workspace_id` (0: instance), `seq`, `at`, `actor_principal_id`, `actor_kind`, `actor_session_id`, `actor_machine_id`, `actor` (canonical JSON), `type`, `object_type`, `object_id`, `version_after`, `ticket_ids` (JSON), `payload`, `payload_hash`, `prev_hash`, `hash`, `lint_ruleset_version`, `idempotency_key`, `redacted` | Primary key (`workspace_id`, `seq`); (`workspace_id`, `object_id`, `seq`). No index on the four `actor_*` copies: no slice 1 query filters by actor, and the slice that adds one adds its index |
| `idempotency` | `workspace_id` (0: instance), `principal_id`, `key`, `op`, `target`, `request_hash`, `response_status`, `response_body`, `event_seq`, `expires_at` | Primary key (`workspace_id`, `principal_id`, `key`) |

Two choices here go beyond appendix E. The coordinator should confirm both (section 13).

- **Labels and assignees** are side tables, not JSON columns, so that "tickets with label X" is the same plain SQL on both engines. The ticket's version still covers them (E3).
- **The event's actor** is one canonical JSON column holding everything I4 requires as at write time: handle, kind, credential kind and id, machine id and host label, session id, acting role, responsible human, `launched_by`, client, and the model and harness as reported. Four columns (`actor_principal_id`, `actor_kind`, `actor_session_id`, `actor_machine_id`) copy values from it for later filtering. The chain hash covers the actor column and the four copies, as E7 covers "every actor column", closing the spike's gap ("the event row lacks E2's other actor columns"); `baton audit verify` and `internal/check` also compare each copy with the JSON. A test renames a handle and a host label and checks that old events keep the old ones, and the ported tamper test edits every event column in turn, the copies included.

**Versions.** Every table above has `version`, except `instance`, `event`, `idempotency`, `security_event`, the touch tables, and the label and assignee side tables, which the ticket's version covers. A schema test fails if any other table lacks it. Updates through `ticket.update`, `ticket.transition`, `config.change` (against `config_version`), `member.update`, `member.remove`, `principal.update`, `me.update` and `machine.confirm` require `expected_version` (`428 version_required`; stale: `409 version_conflict` with `current` and up to 10 events since, each naming its actor and marked `yours` where it was the caller's). Revocations and session ends raise the version but do not require one: they are terminal, and a repeat returns the ended state.

**Secrets never enter the idempotency record.** Output fields that carry a secret shown once (the enrolment code and its `baton enroll` command, an invitation or reset link, a personal token) are marked `secret` in the registry. `core` stores the response with those fields removed. A keyed replay returns the stored response with `"withheld": ["enrolment_code", …]` and a fix naming the operation that issues a new one: `machine.reissue_code` for `machine.add`, `principal.reset_link` for `principal.create`, and `token.revoke` then `token.create` for `token.create`. `TestNoStoredSecret` runs the identity flows on both engines, then scans every `idempotency.response_body` and every event payload with the lint's `token-baton` rule and fails on any `bt_` secret. `session.start` takes no key, as A2 says, because its reply is the session token.

**Event triggers (I2).** A Go migration adds triggers on both engines that refuse every `DELETE` and `UPDATE` on `event`. On PostgreSQL, a statement-level `BEFORE TRUNCATE` trigger is added too. Slice 4 relaxes the update trigger to the redaction marker's shape, and adds G6's runtime role.

**Migrations.**

| File | Content |
|---|---|
| `00001_instance.sql` | `instance`, `principal`, `machine`, `credential`, `session`, `security_event`, touch tables |
| `00002_workspace.sql` | `workspace`, `membership`, `ticket`, `ticket_label`, `ticket_assignee` |
| `00003_events.sql` | `event`, `idempotency` |
| `00004_event_append_only.go` | The triggers, per engine |

P0 writes all four from this section. A package that needs a change adds a migration in its reserved range: P3 01000 to 01999, P4 02000 to 02999, P5 03000 to 03999, P6 04000 to 04999. Goose applies migrations in number order, so parallel additions never collide. The instance lock is taken before any migration runs (G2). Tests check that both engines produce the same tables, columns, indexes and uniqueness rules after migrating. The 28 checks of appendix H1 re-run through the Go driver on SQLite, as the design's evidence table promises for slice 1, and on PostgreSQL wherever the statement is the same on both engines; the trigger checks (15 to 20) are covered there by `TestEventsAppendOnly`.

**The lint hook (decision 6): the real default rules, not a stub.**

- **Where it runs:** stage 4 runs `lint.Check` on every string field of every write's input, outside the lock, and refuses with `422 redaction_lint` (D4: up to 20 matches, each with the field, offsets, rule and rewrite; token matches masked; nothing stored).
- **What it covers:** the registry marks each string field `text`, `identifier`, `secret` or `json`. A `json` field (ticket `fields`) has every string inside it linted as text, and an identifier still passes the token and email rules (D2). Secrets (passwords, codes, link tokens) are exempt by type. A registry test fails if any string input is unclassified.
- **The rules:** every D1 rule ships with its fixtures and near-misses: `home-path`, `abs-path`, `file-url`, `user-name`, `email`, `url-credentials`, `auth-header`, `token-baton`, `private-key`, `jwt` and `secret-entropy`.
- **The exception:** `known-key-prefix` waits for slice 4, because its list of published key formats needs a naming policy that keeps the product-name rule (section 13).
- **What it records:** each event records `lint_ruleset_version` = 1. The security-event stream records refusals by rule id only.
- **What slice 4 adds:** workspace rules, allow-lists, `lint.check`, `lint.scan`, attachments and the re-lint under the lock when rules change.

Why not a stub: the design moves the hook into slice 1 because retrofitting costs more (17), and real rules from day one keep I12 true for every row slice 1 stores. The rules are pure functions in their own directory, so they are a clean parallel work package (P7). The cost is that slice 1 has no allow-list for a false positive; the near-miss fixtures are the mitigation, and a false positive is fixed in the rule.

## 4. Authentication and authority

**Local accounts and the setup link.** There is no default password.

- **The setup link.** At start, if no operator exists, `baton serve` creates a setup link: a single-use, `bt_`-prefixed credential valid for 1 hour, shown as `<public_url>/setup#<token>`. The token sits after `#`, so it never reaches proxy or server logs; the page posts it. The server prints the link to its log and writes it to `<data>/setup-link`, owner-read-only. While no operator exists, the server makes a new link when the old one expires.
- **`baton admin setup-link`** prints a new link when no server is running. While a server holds the instance lock, the command reads the file the server wrote instead (section 13 explains why). "A server is running" means the command cannot take the instance lock: the lock file beside the SQLite database, or the advisory lock (a named lock PostgreSQL holds for a connection) inside the PostgreSQL database. So on PostgreSQL the command needs `--database-url` as well as `--data`.
- **Once an operator exists,** `POST /v1/setup` returns `404 not_found`, and the file is deleted.
- **Passwords:** 12 to 256 characters, with no composition rules, never equal to the handle. They are hashed with argon2id (t=2, 19 MiB, 1 thread, a widely published minimum). The current password is needed to change one.
- **Invitations and resets.** An operator creates human accounts with a 24-hour invitation link, and resets passwords with a single-use link: `<public_url>/invite#<token>&handle=<handle>` and `<public_url>/reset#<token>&handle=<handle>`. The token alone is the credential; the handle only names the account the page signs in as (ruling R23).
- **Login throttling,** per account and per client address: after 5 failures the wait doubles from 1 s up to 15 minutes (`429 rate_limited` with `Retry-After`). An address that signed in to the account before (its last 8) passes the account's back-off, so a stranger who knows the handle cannot lock its owner out; the per-address back-off still applies (ruling R21). Failures go to the security-event stream; telling the owner after repeated failures is slice 3's, through its notices. Throttle state is in memory, which is enough with one server per database (I22).

**Web session cookie and CSRF** (CSRF, cross-site request forgery: another site making the browser send a request with the user's cookie).

- **The cookie** is `__Host-baton_session`, `HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/`. Browsers refuse a `__Host-` cookie without `Secure`, so on `http://localhost` (and `127.0.0.1` and `[::1]`) it is named `baton_session` and is not `Secure`.
- **Session limits:** 12 hours idle (from `session_seen`) and 30 days in all. The cookie value is a 256-bit token stored only as a hash.
- **The CSRF token** is derived, never stored: HMAC-SHA256 (a keyed hash) of the fixed text `baton-csrf-v1`, keyed by the web session's 256-bit secret from the cookie, encoded in base64url. `auth.session` computes it from the cookie on every call, so a reload or a second tab gets the same token, and `auth` recomputes it and compares in constant time. No server key is needed: anyone who can compute the token already holds the cookie, and a cross-site page holds neither. The UI sends it as `X-CSRF-Token`.
- **What a cookie request must carry:** every cookie-authenticated request other than `GET` needs the token (checked by `auth`) and a same-origin request (checked by `httpapi`). Same origin means: when `Origin` is present, it equals `public_url`'s origin (scheme, host and port) or a `--dev-origin`; when it is absent, `Sec-Fetch-Site` is `same-origin`; otherwise the request is refused. `auth.login` has no session yet, so it needs only the origin check. A cookie request that fails either check gets `403 csrf_failed` (ruling R12): the cookie may be valid, but the request is not trusted. Its fix is to reload the page, which fetches the token again, and to resend from `public_url`'s origin; its `who_can` names a web session (ruling R25). The demo and Playwright send every request to `public_url`, with it as `Origin`.
- **What Baton never does:** it sends no CORS headers, ignores cookies on any request carrying `Authorization`, and never writes on `GET`.
- **Host check:** a request whose `Host` matches neither `public_url` nor a loopback name is refused with `400 validation_failed` naming the `Host` field (ruling R25), which also blocks DNS rebinding, where a hostile site's name is pointed at the local server (G3). `/healthz` and `/readyz` are exempt, since a container runtime's or load balancer's probe would fail it; they say only ok and ready, and carry the security headers (ruling R24).
- **Another loopback name:** when `public_url`'s host is a loopback name, a `GET` or `HEAD` for a UI page whose `Host` is another loopback name on the same port (`127.0.0.1:8080` or `[::1]:8080` for `http://localhost:8080`) is redirected with `308` to `public_url`'s origin, with the same path and query; the browser keeps the fragment. A page left on the other name would send its sign-in and writes with an `Origin` the origin check refuses. The origin check is not loosened, and the API, `/healthz` and `/readyz` are never redirected (slice 1 follow-up, from the owner's report of `403 csrf_failed` on `127.0.0.1`).
- **`--dev-origin`** adds the Vite development server's origin to the origin check. It is accepted only for a loopback origin.

**The human-only floor.** Only a human's web session passes it. Personal-token sessions, agent sessions and machine tokens never do (I14), and no token scope carries it.

- **Floor operations** (every `Admin` and `Operator` operation, and specs with `Floor`) are refused before the lock if the credential is not a web session: `403 human_only` with `who_can` and a fix saying a human must do this in the web UI.
- **Human-only edges and fields** are checked at stage 7, after the target is loaded and before the version check, as design 1.1 orders. Seed human-only fields (E4): `priority` after creation, `wont_fix_reason` and `approval_comment`.
- **`who_can`** names the kind (human), the credential (web_session), the access levels, and at most five principals (admins first), only from workspaces the caller belongs to:

```http
POST /v1/tickets/PA-7/transition   [session token: impl-1 on box-b]
{"expected_version":2,"to":"wont-fix","fields":{"wont_fix_reason":"Duplicate of PA-3"}}
403 {"status":403,"code":"human_only",
     "detail":"Moving PA-7 to wont-fix is human-only in PA; impl-1 is an agent (session s_…7K2F on box-b).",
     "who_can":{"kind":"human","credential":"web_session","access":["admin","member"],"principals":["lead"]},
     "fix":"A human member makes this move in the web UI; ask lead.","retryable":false}
```

The refusal is also recorded in the security-event stream (A3).

**Machine enrolment with a one-time code bound to the install id.**

1. An admin adds a machine for an agent member, with a host label, workspaces, scopes, address binding (default `subnet`), responsible human and optional expiry. The reply shows the code, its 15-minute expiry and the exact command, once.
2. The code is `bt_e_<credential id>_<secret>`, with 128 random bits of secret written as 26 characters of Crockford base32 (digits and capital letters, never `_`). The credential id itself holds one `_` (`cr_…`), so the code splits at its last `_`. Carrying the credential id lets a wrong secret count against that code: 5 failures void it, and unknown ids are throttled per address. This fills a gap in A3's "void after 5 failed attempts", which a wrong random value alone cannot attribute to any code. Unlike A3, the code does not carry `public_url`, which would make it long to copy; the command shown beside it carries `--server <public_url>` (section 13).
3. `baton enroll --server URL --code CODE --host-label box-b` creates the install id once (26 random base32 characters, in the configuration directory), and posts the code, install id and host label.
4. The server checks the host label against the admin's (`403 machine_mismatch`, whose fix names the expected label), so a code pasted on the wrong machine is caught. It sets `machine.install_id`, marks the code used, and issues the machine token (`bt_m_…`), shown once.
5. The client stores the token, owner-only, in `<config>/credentials.json`. `<config>` is the operating system's per-user configuration directory plus `baton/`, or `--config-dir`. The client refuses a configuration directory that other users can read. `baton enroll`, `baton session start` and `baton session end` hold an owner-only lock file there, `<config>/.lock`, while they change what it holds (follow-up review, finding cli-concurrent-starts-orphan). Keychain storage comes later (A3).
6. A machine token only starts sessions and reads. Used from two client addresses within a minute (compared under its binding), it is refused with `403 machine_mismatch` and recorded.

**Session tokens tied to the address.** `session.start` with a machine token checks that the body's install id and host label match the machine record (`403 machine_mismatch`), and that each acting role is one of the principal's labels in that workspace (`403 role_not_held`, with `who_can` as appendix F1 shows). It returns a session token (`bt_s_…`), shown once and valid for at most 24 hours. The token is bound to the client address seen at start, compared under the machine's `address_binding`:

- `subnet`: the same /24 for IPv4 or /64 for IPv6;
- `exact`;
- `off`.

A request from another address gets `403 machine_mismatch`, and its fix is to start a new session.

The client address comes from a forwarding header only when the direct peer is a trusted proxy (default: loopback), taking the right-most untrusted hop (A3). Only the header `--trusted-proxy-header` names is read, `x-forwarded-for` (the default) or `forwarded`; the other is ignored (ruling R22).

Every write rechecks the session, its credential, the machine and the acting role under the lock (the spike's `session_recheck`, extended to revocation and membership). A session ends:

- when its client ends it;
- on revocation;
- at 24 hours;
- after 30 minutes unseen (it holds no claims in slice 1). A scheduler job sweeps unseen sessions every minute and records `session.ended`.

Ending a session, for any of these reasons, also sets its session token's `revoked_at` in the same command, so a credential row is live exactly while its session is.

**Personal tokens.** A human creates one in the UI (`bt_p_…`), for some of their own workspaces, with scopes and an expiry, and it is shown once. A personal token only starts `human_cli` sessions, with `baton session start --token-file FILE` (section 7). Its install id and host label are self-reported and shown as reported ("lead via token on box-d"). Those sessions write as the human but never pass the floor. The owner, or an operator, can list and revoke them.

**Revocation.** Revoking a machine, token, session or principal is one recorded command. It locks the instance row, then each workspace in scope by ascending id (the spike's `end_lock_order`). It then marks the credentials revoked and the sessions ended, and wakes long-polls, which recheck their credential and close within 1 s. Every read rechecks the credential, cached for at most 5 s. Which 401 a caller gets depends on what it presented: a session token or a web session whose session has ended, for whatever reason, gets `401 session_ended` with `end_reason` (`machine_revoked`, `token_revoked`, `principal_disabled`, `revoked`, `unseen`, `expired` or `ended`); a revoked machine or personal token gets `401 token_revoked`.

**Admins act on their own workspaces only** (A2, A3). An admin's `machine.revoke` on a machine that also lists workspaces they do not administer removes only theirs from the machine and its tokens, and drops those workspaces from its sessions' acting roles; the machine token and the sessions live on for the rest. `machine.reissue_code` and `session.revoke` need an admin of every workspace the machine or session covers. A registry-driven test (section 9) checks that no command by a workspace admin changes anything another workspace depends on.

**The refusal shape.** Every refusal is an RFC 9457 problem document (a standard JSON error format) with `status`, `code`, `detail`, `fix` and `retryable`. Where relevant it adds `who_can`, `fix_call` (a corrected request), `current`, `events_since` or `violations`. Registry tests check four rules:

- every code carries a fix;
- every 403 carries `who_can`;
- `retryable` is true only for `busy`, `rate_limited`, and `outcome_unknown` under an idempotency key;
- an object outside the caller's scope gets exactly the body of an unknown key's `404`, from the same lookups in the same order, so the two paths do the same work (appendix B asks for identical timing; slice 1 does not measure it).

**OpenID Connect and passkeys** are not in slice 1. Neither is cheap: both need outbound HTTP (G10's allow-listed client), and a passkey needs a WebAuthn exchange (the browser standard for passkey sign-in) in the UI. No column is added for them until they are built.

## 5. Workflow

**The config.** `workspace.config` is canonical JSON, versioned by `config_version`, and edited whole by `config.change`. Slice 1 defines these sections; later slices add theirs (`decision_kinds`, `timings`, `wip`, `lint`) without changing these.

```json
{"workflow":{"initial":"backlog",
  "states":[{"name":"ready","category":"ready","required_fields":["summary.goal"]},
            {"name":"in-review","category":"review","required_fields":["head_revision","verification"]},
            {"name":"awaiting-approval","category":"review","awaits_human":true}],
  "transitions":[{"from":["in-progress"],"to":"in-review","guards":{"requires_summary_edit":true,"no_open_waits":["decision","ticket","approval"]}},
                 {"from":["done","wont-fix"],"to":"ready","label":"reopen","guards":{"human_only":true,"requires_reason":true}}]},
 "fields":{"head_revision":{"type":"revision"},"verification":{"type":"table","columns":["check","result","evidence"]},
           "wont_fix_reason":{"type":"text","max":200,"writable_by":"human"}},
 "types":["task","bug"],"priorities":["urgent","high","normal","low"],"labels":[],"human_only_fields":["priority"],
 "columns":{"in-progress":{"wip":6}}}
```

(The example is trimmed.) **Labels** are declared in `labels`. A ticket write naming an undeclared label is refused with `422 invalid_reference` and a "did you mean"; an admin adds a label by changing the config. The Basic seed declares none, and Project A under `--demo` declares `checkout` and `docs`. Field types in slice 1 are `text`, `revision` (7 to 40 hexadecimal characters), `table` (named columns, at most 50 rows), `enum` and `url`. Validation (`422 config_invalid`, every problem at once) checks that:

- names (states, fields, types, priorities and labels) are unique and at most 40 characters;
- categories are known;
- every edge references existing states;
- every guard kind is known;
- every required field is defined, or is in the `summary.` namespace;
- the initial state exists;
- human-only fields are defined.

**The Basic seed** (design 5), exactly:

| Edge | Guards |
|---|---|
| backlog → ready | Enter: `summary.goal` (pending) |
| ready → in-progress | `requires_claim` for agents (pending); column WIP 6 (pending); `no_open_waits` |
| in-progress → in-review | Enter: `head_revision`, `verification`; `requires_summary_edit` (pending); `no_open_waits` |
| in-review → in-progress | Any member |
| in-review → awaiting-approval | `review_by_other` (pending); `no_open` blocker findings; `no_open_waits` |
| awaiting-approval → approved | `human_only` ("approve"); `no_open` blocker findings; `no_open_waits` |
| awaiting-approval → in-review | `human_only` ("reject") |
| approved → done | Enter: `merged_revision`; `no_open` blocker findings; `no_open_waits` |
| any open state → wont-fix | `human_only`; enter: `wont_fix_reason` |
| done → ready, wont-fix → ready | `human_only` ("reopen"); `requires_reason` |

Any other move gets `422 transition_not_allowed`, listing the allowed targets. Board drags call the same operation.

**How each guard runs in slice 1.** The evaluator is a pure function:

```go
func Evaluate(cfg Config, t Ticket, m Move, who Mover, f Facts) Result
```

`Facts` carries what later slices' tables hold: open waits, open findings by severity, open items and questions, a live claim, and whether the call edits the summary or writes a hand-off. In slice 1, `ticket` fills `Facts` from the tables that exist, which means none of these. The unit tests use made-up facts, so every guard's logic, refusals included, is tested from slice 1 on.

| Guard | Slice 1 | Enforced from |
|---|---|---|
| The edge exists | Enforced: `422 transition_not_allowed` | 1 |
| `human_only` (edges) | Enforced at stage 7: `403 human_only` with `who_can` | 1 |
| `allowed_roles` | Enforced at stage 7: `403 role_not_held` with `who_can`. Humans act with all their labels, agents with their acting role | 1 |
| Required ticket fields (`fields.*`) | Enforced at stage 10, all at once: `422 required_fields_missing` with `fix_call` | 1 |
| Required fields stay filled | Enforced in `ticket.update` | 1 |
| Human-only fields (`writable_by: human`) | Enforced at stage 7 in update and transition | 1 |
| `requires_reason` | Enforced at stage 10, with the other broken rules: a `required_fields_missing` violation on the field `reason`, whose `fix_call` adds it. Stage 2 cannot know an edge needs a reason, because that takes the config and the current state | 1 |
| `no_open_waits` | Vacuous: there are no waits until slice 2. The `409 blocked` shape and the human's recorded confirmation are built and unit-tested | 2 |
| `no_open` (findings, items, questions) | Vacuous until slice 2 | 2 |
| Required `summary.*` fields | Pending | 2 |
| `requires_summary_edit`, `requires_handoff` | Pending | 2 |
| `review_by_other` | Pending | 2 |
| `awaits_human` (an approval wait) | Pending; the flag is stored and shown | 2 |
| `requires_claim` | Pending | 3 |
| Column WIP limit | Pending; the board shows "3/6" | 3 |

*Pending* means the guard passes, and the transition's response and event list it under `pending_guards`. A test pins the exact pending set for slice 1 (`TestPendingGuardsSlice1`). Slice 2 and slice 3 must remove theirs from it, and each must add its own refusal tests. Agents can therefore move tickets into active and review states without a claim or a summary edit until then. This plan assumes slice 1 is not used for real work (question 1).

**The refusal shapes.** Stage 10 reports every broken rule at once. The top-level code is the first violation's, in this order: `transition_not_allowed`, `required_fields_missing`, `blocked`. A missing edge is reported alone.

```http
POST /v1/tickets/PA-7/transition   {"expected_version":3,"to":"done"}
422 {"code":"transition_not_allowed","detail":"PA-7 cannot move from backlog to done.","from":"backlog","to":"done",
     "allowed":[{"to":"ready","needs":[],"pending":["summary.goal"]},
                {"to":"wont-fix","human_only":true,"needs":["fields.wont_fix_reason"]}],
     "fix":"Move PA-7 to one of the allowed states.","retryable":false}

POST /v1/tickets/PA-7/transition   {"expected_version":5,"to":"in-review"}
422 {"code":"required_fields_missing","detail":"Moving PA-7 to in-review needs 2 fields.",
     "violations":[{"code":"required_fields_missing","field":"fields.head_revision","type":"revision: 7 to 40 hex characters"},
                   {"code":"required_fields_missing","field":"fields.verification","type":"table: check | result | evidence"}],
     "fix":"Resend once with both fields.",
     "fix_call":{"method":"POST","path":"/v1/tickets/PA-7/transition",
                 "body":{"expected_version":5,"to":"in-review","fields":{"head_revision":"…","verification":[{"check":"…","result":"…","evidence":"…"}]}}},
     "retryable":false}

409 {"code":"blocked","detail":"PA-42 has 2 open waits that stop the move to in-review.",
     "waits":[{"id":"w_…","kind":"decision","target":"PA-D7","owed_by":{"role":"owner","principals":["lead"]},"since":"…"}],
     "fix":"Wait for these to close; a human may resend with \"confirm_open_waits\": true, which is recorded.","retryable":false}
```

`confirm_open_waits` from anything but a web session gets `403 human_only`. A confirmed move records the open waits it passed in its event.

## 6. The UI

**Stack.** The UI uses React 19 with TypeScript and Vite. Runtime dependencies: `react`, `react-dom`, `react-router`, `openapi-fetch`. Development dependencies: `typescript`, `@types/react`, `@types/react-dom` (React does not ship its own types), `vite`, `@vitejs/plugin-react`, `openapi-typescript`, `vitest`, `@playwright/test`, `@axe-core/playwright`. The lockfile is committed, and installs use `npm ci`.

**Component approach: small and boring.**

- Plain function components and CSS Modules (one style file per component, scoped to it), with no UI kit, CSS framework or state library.
- Colour, spacing and type are CSS custom properties in `src/theme.css`, under `:root[data-theme="dark"]` (the default) and `[data-theme="light"]`.
- About a dozen primitives in `src/ui/`: Button, TextField, Select, Dialog (the native `<dialog>` element), Picker, Table, Badge, Toast, Tabs, EmptyState, Spinner and Shortcut.
- Inline SVG icons; no remote fonts.
- Every state signal has text or a shape as well as a colour (C5).
- The UI uses no inline scripts or `<style>` tags, so it runs under the strict content security policy of G10. A content security policy is a header that tells the browser what the page may load. The theme is applied from `auth.session` after load.

**How the UI talks to the API.** `openapi-typescript` generates `src/api/schema.d.ts` from the committed `api/openapi.json`. `openapi-fetch`'s `createClient<paths>()`, in `src/api/client.ts`, adds `X-CSRF-Token` and `Baton-Client: web`, turns a 401 into the sign-in page, and turns problem documents into typed errors. `src/api/useApi.ts` is a small hook that caches by path and parameters and invalidates on feed events. `scripts/check-api-drift.sh` regenerates both files and fails on any difference. That check runs in `scripts/check-all.sh`, the same as CI would run it.

**Pages.**

Every page has an app bar with a workspace switcher, filled from `workspace.list`.

| Route | Page |
|---|---|
| `/` | Home, where sign-in lands: the caller's workspaces from `workspace.list`, each with its board link and open-ticket count |
| `/setup#token` | First-run setup: handle, display name, password twice; then the Basic board |
| `/login`, `/invite#<token>&handle=<handle>`, `/reset#<token>&handle=<handle>` | Sign in; accept an invitation; reset a password. The handle after the token, still after `#`, lets the page say "You will sign in as dev-1"; the token alone is the credential (ruling R23) |
| `/w/:ws/board` | The board (below) |
| `/w/:ws/new` | Create a ticket: title, type, priority, labels, assignees and the type's fields |
| `/t/:key` | The ticket page. Its header shows key, title, state, priority, type, assignees, labels, version and the last change's actor. It also shows the fields, edits to title, labels, assignees and priority, the allowed moves as buttons (with the missing-fields prompt), and activity from `event.read?ticket=` with full identity lines ("impl-1 (implementer) on box-b · session s_…7K2F"; "lead (human, web)") |
| `/w/:ws/admin/config` | The workspace config as JSON in a text area, sent whole with `expected_version`; a `422 config_invalid` lists every violation beside the text, and a `409 version_conflict` offers to reload. No visual editor in slice 1 |
| `/w/:ws/admin/members` | Members: add (principal, access, role labels), edit, remove; `last_admin` shown as a message |
| `/w/:ws/admin/machines` | Machines by agent: host label, responsible human (confirmed or not), enrolled or "waiting for enrolment, code expires in 12 min", last used when and where, live sessions with revoke. *Add machine* shows the code, the command and a countdown once, with a copy button; *Reissue code*; *Revoke* |
| `/me/tokens` | Personal tokens: create (shown once), list with last use, revoke |
| `/me` | Theme (dark by default, light available, stored per account), display name, password; *Machines I am responsible for* (from `machine.list?responsible=me`), each with a *Confirm* action while unconfirmed |
| `/admin/principals`, `/admin/workspaces` | Operator pages: create humans (invitation link shown once) and agents, disable, reset links; create workspaces |

**The board.**

- **Columns** are the workflow's states in config order, each headed with its category and count, and "3/6" where a WIP limit is configured (shown only; enforced in slice 3).
- **Cards** show key, title, priority, type, labels, assignees and "changed 4 min ago by impl-1 on box-b".
- **Swimlanes** by assignee or by label are computed in the browser from the cards; a card in several lanes appears in each, marked, and counts once. The default is no lanes, because holder lanes need claims (slice 3).
- **Dragging** uses native HTML drag and drop on desktop. While dragging, columns the workflow allows from the card's state are highlighted, computed from the config's edges. A drop calls `ticket.transition`, and the server decides:
  - when required fields are missing, a dialog asks for exactly those fields, typed from the config (a revision input, a table editor, a text box), and resends;
  - `transition_not_allowed` shows the allowed targets, and the card returns;
  - `version_conflict` refreshes the card and says who changed it.
- **Live updates** come from a long-poll on `event.read`. Cards update in place, and anything that would reorder or add cards waits behind an "n updates" control. A "live / reconnecting / as of 10:42" mark shows the connection (C5).

**Keyboard basics** (C5): `?` help, `g b` board, `j` and `k` move between cards, `h` and `l` between columns, Enter opens, `m` opens the move picker (the same transition and missing-fields dialog), `c` creates a ticket, and Esc closes. Shortcuts are suspended while a text field has focus. `h`, `l` and `c` are additions to C5's list.

**Phone layout.** Below 700 CSS pixels wide:

- the board shows one column at a time under a scrollable strip of state tabs with counts;
- cards are full width, and a *Move* button replaces dragging, since HTML drag and drop does not work by touch;
- dialogs fill the screen;
- admin tables become stacked cards;
- tap targets are at least 44 pixels.

**Out of slice 1's UI:** needs me, decisions, the summary and snapshot blocks (slice 2), the Agents strip, holder lanes and the security-event page (slice 3), and a visual workflow editor (slice 1 has the JSON config page).

## 7. The CLI

Slice 1's commands are hand-written with cobra (the Go command-line library the design names). Slice 5 generates one command per operation from the registry.

| Command | Kind | What it does |
|---|---|---|
| `baton serve --data DIR [--database-url URL] [--listen ADDR] [--public-url URL] [--trusted-proxy CIDR]… [--trusted-proxy-header x-forwarded-for\|forwarded] [--demo] [--allow-plain-http] [--dev-origin URL]` | Local | Takes the instance lock, migrates, seeds an empty instance with the Basic workspace (key `BASIC`) and, with `--demo`, Project A (key `PA`, six neutral tickets across the states), prints the setup link, and serves. `--data` is required on both engines: it holds the SQLite database, the setup-link file, and later the backups and attachments. `--public-url` defaults to `http://localhost:PORT` only when listening on loopback; a non-loopback address needs TLS or `--allow-plain-http` (G3) |
| `baton migrate [--plan]` | Local | Applies or lists migrations under the instance lock |
| `baton admin setup-link` | Local | A new link, or the running server's current one (section 4) |
| `baton audit verify` | Local, read-only | Verifies every chain head-first (E7): hashes, payload hashes, sequence gaps. Allowed beside a running server, as `export` is |
| `baton enroll --server URL --code CODE --host-label LABEL [--ca-file FILE] [--replace]` | Client | Enrols this configuration directory (section 4). A session the directory holds that the server says is still live is refused before the code is sent (exit 2), or ended first with `--replace`; one that has ended is forgotten. A machine token it cannot store names `machine.revoke`, since the code is spent |
| `baton session start --role WS=ROLE… [--model M] [--harness H] [--token-file FILE --host-label LABEL] [--replace]`, `baton session end`, `baton session show` | Client | Starts an agent session with the stored machine token, or, with `--token-file`, a `human_cli` session with the personal token in FILE, creating the install id first if there is none (its install id and host label are self-reported). Keeps the session token, owner-only, in `<config>/session.json`. The directory holds one session: a held one the server says is still live is refused locally before anything starts (exit 2), naming `baton session end` and `--replace`, which ends it first, from any address (A3: after an address change too); one that has ended is replaced. A token it cannot store ends its session again. `start`, `end` and `enroll` hold a lock on the directory (`<config>/.lock`), so two at once never both start. Slice 5's `baton run` replaces this with a socket (A3) |
| `baton call OPERATION [name=value]… [--body JSON \| --body-file FILE \| --body -]` | Client | Calls any registry operation the credential allows, except `session.start` and `machine.enroll`, whose tokens `baton session start` and `baton enroll` keep (exit 2). It looks the operation up in the registry it was built with; `name=value` fills path and query parameters; it prints the JSON response; exit codes follow A11 (1 any other failure, a time-out included, which prints the last answer; 2 refused, 3 conflict, 4 authentication, 5 lint, 6 retryable once the retries are spent). It uses the session token if one is held, otherwise the machine token (reads) |
| `baton ops` | Client | Lists operations: name, method, path, credentials |
| `baton seed dump` | Offline | Prints the Basic and `--demo` seed as JSON, for the names check; opens no database |
| `baton version` | — | Version and build information |

The local commands that open the store (`serve`, `migrate`, `admin setup-link`, `audit verify`) all take `--data DIR` and, for PostgreSQL, `--database-url URL` (or `BATON_DATABASE_URL`). Global flags: `--config-dir` (or `BATON_CONFIG_DIR`), and `--json`, which is the default off a terminal. The CLI sends `Baton-Client: cli/<version>`. It retries only `retryable` errors, honouring `retry_after_ms`, and never retries a 409 (A11).

## 8. The names check

`scripts/check-names` runs `go run ./tools/checknames`. It restricts nothing in Baton's UI, API or data. It checks this repository and its outputs for the names of the projects that led to Baton (G15).

- **The list** is the union of: the file named by `BATON_NAMES_FILE`; `.private-names` at the root (already in `.gitignore`); and the newline-separated `BATON_NAMES` variable, for a CI secret. Lines starting with `#` and blank lines are ignored. The tool refuses to run if git tracks any list file.
- **Matching** is case-insensitive with Unicode case folding. Each entry also matches with its spaces removed, or with spaces replaced by `-` or `_`, so identifiers are caught.
- **What it scans:**
  - every tracked file in the working tree, so uncommitted edits are caught, and every untracked file that `.gitignore` does not exclude (`git ls-files --others --exclude-standard`), since new files are the ones about to be committed;
  - with `--history`, every blob reachable from any ref, every commit message, and every branch and tag name (G15: once before the first push, then each pull request's commits);
  - the built UI bundle under `web/dist/`, required with `--require-bundle`;
  - `api/openapi.json`;
  - the output of `baton seed dump`.
- **Output:** `<source>:<line> matches list entry <n>` per match, then a count. Never the name: a test seeds a temporary repository and list, plants matches in a tracked file and in an untracked, unignored one, and fails if either is missed or if any output line contains a list entry.
- **Exit codes:** 0 clean, 1 matches, 3 when no list is available ("skipped: list not available"). `check-all.sh` treats 3 as a warning, unless `BATON_REQUIRE_NAMES=1`, which the integrator and CI set.

## 9. Tests

**Levels.**

- **Unit tests** cover pure packages: `canon`, `lint` (every D1 rule, with near-misses), `workflow` (validation and every guard on made-up facts), `auth` (address binding, password hashing, the CSRF token's derivation and comparison), and the id and token formats.
- **Store tests** cover migrations, the H1 checks, event triggers and both engines' schema equality.
- **Core tests** are the ported spike tests, plus the stage order, lint, recheck, versions and idempotency for slice 1's operations.
- **API tests** go through the real HTTP handler on a real database.

Every database test runs as `sqlite` and `postgres` subtests (`testenv.ForEach`). `BATON_REQUIRE_PG=1` fails any test whose PostgreSQL subtest was skipped.

**The API harness** (`internal/apitest`) builds the design's cast on a fresh database with a fake clock. Its API is fixed here:

```go
w := apitest.New(t, engine)                       // server, fake clock, workspaces PA and PB; lead is operator, admin and owner
w := apitest.NewReal(t, engine)                   // the same world, built through the real operations
lead := w.Lead()                                  // a web client: cookie jar, CSRF token, Origin header
a := w.Agent("impl-1", "box-a", "implementer")    // added, enrolled with its own install id, session started
h := w.Human("dev-1", apitest.Member, "PA")       // another human with a web session
r := a.Call("ticket.transition", apitest.P{"key": "PA-1"}, body)   // looks the operation up in the registry by name
r.WantProblem(t, 403, "human_only")               // checks who_can and fix too
```

- **`New` inserts the cast's rows directly through the store:** principals, memberships, machines, credentials whose secrets the harness keeps, and sessions. That needs only P0's schema and token format, so P1 writes it, and every wave-2 package can run API tests from the day P1 lands, without waiting for P3's and P4's operations. Until P3 lands, the harness installs a stand-in identifier that reads the same credential rows.
- **`NewReal` builds the same world through `setup.complete`, `principal.create`, `member.add`, `machine.add`, `machine.enroll`, `session.start` and `auth.login`.** P3 writes it once P4's `member.add` exists, and removes the stand-in identifier.
- **Which path a check may use.** Every wave-2 API test may use `New`. P3's setup-to-revocation test, the enrolment, session-start and address-binding tests, the demo, the soak and Playwright must use the real operations. P11 re-runs the whole API suite with `BATON_APITEST_REAL=1`, which makes `New` behave as `NewReal`, so no test passes only because of rows the operations would never write. Worlds built by `New` skip the identity and member rows-against-events checks, since their rows have no events; worlds built by `NewReal` run every check.

Different client addresses are simulated through the trusted-proxy path: the loopback peer is trusted, so the harness sets `X-Forwarded-For`.

**Generated and structural tests** (registry-driven):

- every operation called with no credential, a dead one, and every credential kind it does not accept, with this mapping, in this order:
  - a missing, unknown, expired, revoked or ended credential, or a link or code presented to any operation but its own: `401` (`unauthenticated`, `token_revoked` or `session_ended`, section 4);
  - a live token on an operation that needs a web session: `403 human_only`;
  - any other live credential kind the operation does not accept, such as a machine token on a write or a personal token used directly: `403 access_required`, whose fix names the credential that would pass;
  - only then, a workspace or object outside the caller's scope: `404 not_found`;
  - every 403 carries `who_can`;
- an object in another workspace gets a `404` byte-identical to an unknown key's;
- no command by an admin of PA changes anything PB depends on (A2): for every `Admin` operation, run by an admin of PA alone against a world where a machine, an agent's membership and a live session span PA and PB, the test compares before and after PB's rows and events, PB's entry in each machine's and credential's workspace list, and each session's PB acting role and live state;
- every write input string is classified for the lint;
- every operation's returned codes are in its `Errors`;
- every code has a fix and follows the `retryable` rule;
- the generated OpenAPI matches the commit;
- golden-size tests (C2), at every write limit in Latin, in a three-byte script and in text full of quotes, with no pinned exceptions (ruling R14):
  - list row at most 360 bytes, what it cuts counted and marked `truncated`, and the read it names returning it whole; a page of up to 200 rows at most 8 KB, the cursor reaching every row once;
  - write acknowledgement at most 200 bytes, for every write whose reply carries no secret, command or new session; the others (`setup.complete`, `auth.login`, `password.link_accept`, `principal.create`, `principal.reset_link`, `machine.add`, `machine.reissue_code`, `machine.enroll`, `session.start` and `token.create`) are listed in the test with 1 KB each, their long lists cut and counted;
  - refusal envelope at most 1.5 KB, listing what fits, counting the rest under `omitted`, and naming an operation that lists them all, which the test follows;
  - feed page of up to 50 events at most 16 KB, and an empty long-poll at most 100 bytes.

**Each behaviour's test fails without it.** `scripts/guard-check.sh` is ported in the spike's style. It builds the test binaries with the `guardtest` tag, runs every test with every guard on, then each case with its guard off, and prints one line per case. It exits non-zero if any case differs from its expectation or a PostgreSQL case had no cluster. Each package declares its guards (`guard.Declare(name, meaning)`) and lists its cases in its own `guardcases.txt` (`EXPECT ENGINE GUARDS PACKAGE TEST`), which the script discovers, so no two work packages edit one file.

*Ported, still applicable:* `lock`, `single_writer`, `writer_fifo`, `instance_lock`, `row_version`, `idem_lookup`, `idem_hash`, `idem_replay`, `idem_recheck`, `credential_recheck` (was `session_recheck`), `end_lock_order`, `detach`, `panic_recover`, `commit_detach`, `timeout_busy`, `monotonic_now`, `busy_timeout`, `whole_budget`, `text_validation`, `feed_wake` (in `watermark`), `feed_auth` and `feed_head` (in `feed`), `read_detach` and `read_pool` (on a test read operation), `chain_links`. The claim and WIP guards wait for slice 3.

The spike showed `end_lock_order` failing only through claims, which slice 1 does not have. Its slice 1 test is `TestRevokeWaitsForInFlightWrite`: a test hook holds a `ticket.update` from one of box-b's sessions between its recheck and its commit while `machine.revoke` runs, and the test fails if the update commits after `session.ended` has committed. Without the guard, revocation ends the sessions without locking their workspaces, and on PostgreSQL the update commits afterwards. On SQLite the case passes as expected, because SQLite serialises every write.

*New in slice 1* (guard, then the test that fails without it):

| Package | Guards and tests |
|---|---|
| core | `preauth_scope` · `TestOutOfScopeIsNotFound`; `access_level` · `TestAccessLevels`; `token_scope` · `TestTokenScopeMissing`; `floor_op` · `TestFloorOpsRefuseTokens` (agent, CLI and machine credentials); `lint_hook` · `TestLintRefusesAndStoresNothing`; `role_recheck` · `TestRemovedMemberWritesRefused`; `actor_copy` · `TestEventActorSurvivesRename`; `key_required` · `TestAgentCreateNeedsKey` (`422 idempotency_key_required`); `version_required` · `TestUpdateWithoutVersionIs428`; `idem_withhold_secret` · `TestReplayWithholdsSecret` |
| ticket, workflow | `floor_edge` · `TestHumanOnlyTransitionRefusesTokens`; `floor_field` · `TestPriorityHumanOnlyAfterCreate`; `allowed_roles` · `TestAllowedRolesGuard`; `edge_exists` · `TestTransitionNotAllowedListsTargets`; `required_fields` · `TestRequiredFieldsAllReportedAtOnce`; `fields_stay_filled` · `TestUpdateCannotEmptyRequiredField`; `requires_reason` · `TestReopenNeedsReason`; `label_declared` · `TestUndeclaredLabelRefused`; `no_open_waits` · `TestBlockedListsEachWait` (made-up facts); `pending_ledger` · `TestPendingGuardsSlice1` |
| httpapi | `raw_utf8` · `TestNULAndInvalidUTF8Refused` (sent over HTTP: raw invalid bytes, an unpaired surrogate escape and a NUL, each `400 validation_failed` with nothing stored); `csrf_origin` · `TestCookieWriteNeedsSameOrigin`; `bearer_ignores_cookie` · `TestAuthorizationHeaderIgnoresCookie`; `host_check` · `TestUnknownHostRefused`; `trusted_proxy` · `TestForgedForwardedForIgnored` |
| auth, identity | `setup_once` · `TestSetupLinkSingleUseAnd404After`; `code_single_use` · `TestEnrolmentCodeSingleUse`; `code_expiry` · `TestEnrolmentCodeExpires`; `code_attempts` · `TestEnrolmentCodeVoidAfterFiveFailures`; `host_label_match` · `TestEnrolHostLabelMustMatch`; `install_binding` · `TestSessionStartInstallIDMismatch`; `acting_role` · `TestSessionStartRoleNotHeld`; `address_binding` · `TestSessionTokenAddressBinding` (subnet, exact, off); `two_address` · `TestMachineTokenTwoAddresses`; `session_expiry` · `TestSessionEndsAt24Hours`; `unseen_sweep` · `TestUnseenSessionEndsAfter30Minutes`; `web_idle` · `TestWebSessionIdleLimit`; `web_absolute` · `TestWebSessionAbsoluteLimit` (30 days); `csrf_token` · `TestCookieWriteNeedsCSRFToken` (also: after a reload, `auth.session` returns the same token and a write succeeds; a second tab's write succeeds; another session's token is refused); `client_version` · `TestSessionStartClientTooOld` (`426`); `revoke_cascade` · `TestRevokeMachineEndsSessionsAndPolls`; `end_lock_order` · `TestRevokeWaitsForInFlightWrite`; `admin_revoke_scope` · `TestAdminRevokeRemovesOnlyOwnWorkspaces`; `admin_scope` · `TestWorkspaceAdminTouchesNoOtherWorkspace` (A2, the registry-driven test above); `token_revoke` · `TestRevokedPersonalTokenRefused`; `disable_cascade` · `TestDisablePrincipalEndsAccess` (sessions end, tokens revoked, login refused); `link_single_use` · `TestPasswordLinkSingleUse`; `link_expiry` · `TestPasswordLinkExpiresAfter24Hours`; `link_void_earlier` · `TestResetLinkVoidsEarlierLinks`; `confirm_responsible` · `TestOnlyResponsibleHumanConfirms`; `last_use` · `TestTokenLastUseRecorded` (when, address and install id, read before and after the flush); `login_throttle` · `TestLoginBackOff` |
| workspace | `last_admin` · `TestLastAdminCannotLeave`; `config_validate` · `TestConfigInvalidReportsEveryProblem` |
| feed | `poll_limit` · `TestFifthLongPollRateLimited` (`429` on the fifth open long-poll of one credential) |
| store, secevent | `event_triggers` · `TestEventsAppendOnly`; `sec_events` · `TestRefusalsRecordedAsSecurityEvents` |

Plain tests with no guard of their own: `TestConcurrentSessionsOnOneMachine` (two live sessions on one machine at once, then a third after one ends, on both engines), `TestNoStoredSecret` (section 3) and `TestHumaStatusesMapToCodes` (section 2).

**The soak** (`tools/soak`, the spike's pattern). Each round, every worker sends one request over HTTP, and a quarter of requests are cancelled after 0 to 3 ms. The workers are the human (web) and agent sessions on two machines. The requests are:

- keyed creates, some resent and some reusing a key with a different body;
- versioned updates, some stale;
- transitions, including agents on human-only edges and moves with missing fields;
- session starts and ends;
- a rare machine revocation and re-enrolment;
- long-polls followed by a checker that every sequence number arrives once and in order.

After each round it checks:

- every chain, head first;
- one effect per idempotency key;
- at most one success per ticket and version;
- every refusal is a code its operation declares, for that case;
- no 5xx;
- no `busy` before the lock budget;
- every event's actor session is the session that sent the request.

The last check is the attribution the demo shows, under load. `check-all.sh` runs 1,000 rounds per engine; the slice's results report runs 10,000.

**Playwright** (a browser-automation test runner; feasible here, since Node and the npm registry are available, though the browser download is not yet tried). Tests in `web/e2e/` start a real `baton serve` on a temporary data directory and a chosen free port. They run on Chromium at 1280×800 and at a 390×844 touch viewport, plus a WebKit run of the first four paths below. P9 accepts tests 1, 3, 4, 7, 8, 10 and 12 first (section 12).

1. The setup link creates the operator and lands on the dark Basic board.
2. Sign in lands on `/`, which lists the caller's workspaces; the switcher moves between BASIC and PA; sign out, a wrong password, and the throttle message.
3. Create a ticket by form and with `c`.
4. Drag backlog to ready. A drop on done is refused, the allowed targets are shown and the card returns. Drag in-progress to in-review, get the prompt for exactly `head_revision` and `verification`, fill it in, and the card moves.
5. Keyboard only: `j`, `k`, `m`, Enter, the dialog, Esc.
6. Phone: state tabs, *Move*, a dialog that fits.
7. Live update: an agent's API write appears on the board within 2 s (C5); a reorder waits behind "n updates".
8. A human-only move to wont-fix asks for the reason.
9. Members: add an agent with a role, edit it, and see the last admin refused.
10. Machines: add one, see the code once, enrol through the API, see "enrolled"; lead confirms it under `/me`; revoke it, and its session ends.
11. Tokens: create one, see its last use straight after an API call (`token.list` includes uses not yet flushed), revoke it, and the next call gets 401.
12. Config: on the admin config page, an invalid edit lists every violation at once; a valid edit that adds a label saves, and the label can then be set on a ticket.
13. The theme persists across reloads.
14. No content-security-policy violation and no request off the origin on any page.
15. axe colour contrast (an automated accessibility check) on the board and ticket page, in both themes.
16. A board of 500 seeded cards is usable within 1.5 s (C5) on the 1280×800 Chromium run. *Usable* means: from the start of navigation until every column is rendered with its count and the first card has keyboard focus, measured with the browser's performance marks.

**One command.** `scripts/check-all.sh` runs these, stops at the first failure, and prints a summary:

1. `gofmt -l` (empty) and `go vet ./...`;
2. `scripts/with-postgres.sh go test -race -count=1 ./...` with `BATON_REQUIRE_PG=1`;
3. `scripts/with-postgres.sh scripts/guard-check.sh`;
4. `scripts/check-api-drift.sh`;
5. in `web/`: `npm ci`, type-check, unit tests and build;
6. building `baton` with the UI;
7. the Playwright tests on SQLite, then on PostgreSQL under `with-postgres.sh`;
8. `demo/slice-1.sh --engine sqlite`, then `scripts/with-postgres.sh demo/slice-1.sh --engine postgres`;
9. the soak, 1,000 rounds per engine;
10. `scripts/check-names --require-bundle`.

`--quick` runs steps 1, 2 (SQLite only), 4 and 5 for an agent's inner loop. Set `PG_BIN` to the directory holding `initdb` and `pg_ctl` when they are not on `PATH`. The expected time is 15 to 25 minutes in all, and under 5 for `--quick` (estimated from the spike's timings, not measured).

## 10. The demo script

`demo/slice-1.sh [--engine sqlite|postgres] [--keep]` needs bash, curl, jq and Go (Node only if the UI is wanted). It prints its engine first. SQLite is the default. With `--engine postgres` it reads `BATON_TEST_PG_URL`, the one variable `scripts/with-postgres.sh` exports, and fails at once if it is unset, so a PostgreSQL run can never quietly run SQLite; it then passes `--database-url` to every local command (`serve`, `admin setup-link`, `audit verify`). Each step checks its status and the facts it claims, with `jq` on the JSON, and prints one line. A trap kills the server and removes the temporary directory on any exit. The human's steps use curl as a browser would: a cookie jar, the CSRF token, and `public_url` as both the address and the `Origin` header, because admin and floor operations need a web session (the design's first deviation). The agent's steps use the `baton` CLI. Lead's password is generated at random for the run.

**`--keep`** leaves something to look at: it skips step 15's shutdown, runs step 16 beside the running server, prints the URL, lead's handle and password, and waits until Ctrl-C before the trap cleans up. The owner can then open PA-7 in the UI and see its attribution lines and the refused move.

| Step | Action | Expected, and what `jq` asserts |
|---|---|---|
| 1 | `mktemp -d`; `go build -o "$tmp/baton" ./cmd/baton`; pick a free loopback port | — |
| 2 | `baton serve --data "$tmp/data" --listen 127.0.0.1:$port --public-url http://127.0.0.1:$port --demo &` (plus `--database-url` on PostgreSQL); wait for `/readyz` | 200 |
| 3 | `baton admin setup-link --data "$tmp/data"` (plus `--database-url`; it reads the running server's link); `POST /v1/setup` as lead | 201; signed in; `auth.session` shows lead as admin with role `owner` of BASIC and PA |
| 4 | `principal.create` agent `impl-1`; `member.add` to PA with access agent and role implementer | 201, 201 |
| 5 | `machine.add` for impl-1 twice: host labels box-a and box-b, responsible lead | Two codes and their commands |
| 6 | `baton enroll` with each code, each into its own `--config-dir` (two install ids on one host) | Two machine tokens stored owner-only |
| 7 | `baton session start --role PA=implementer --json` in each directory; the script keeps each session id | Two sessions; the ids differ |
| 8 | box-a: `baton call ticket.create ws=PA` with key `PA:demo:checkout`, title "Checkout flow: wrong total when a discount code and a gift card are combined" | 201, `PA-7` (after the six `--demo` tickets), version 1 |
| 9 | box-b: `baton call ticket.update key=PA-7` with `expected_version` 1 and label `checkout` (declared in Project A's config) | 200, version 2 |
| 10 | box-a: the same update from version 1 | `409 version_conflict`; `events_since[0].actor` has host label box-b and box-b's session id |
| 11 | `baton call event.read ws=PA after=…` | The created event's actor has host label box-a and box-a's session id; the updated event's has box-b and box-b's. Printed as two attribution lines: created by impl-1 (implementer) on box-a, session s_…; updated by impl-1 (implementer) on box-b, session s_… |
| 12 | box-b: `ticket.transition key=PA-7` to wont-fix with a reason | Exit code 2; `403 human_only`; `who_can.credential` is `web_session` and `who_can.principals` includes lead |
| 13 | lead, by web session: the same move | 200; the event's actor is lead, kind human, credential `web_session` |
| 14 | lead: `machine.revoke` box-b; box-b calls `ticket.get`, then `baton session start` | `ticket.get` gets `401 session_ended` with `end_reason` `machine_revoked`; the session start gets `401 token_revoked`; box-a still reads PA-7 |
| 15 | `baton session end` on box-a; send `SIGTERM` to the server (skipped with `--keep`) | Exits 0 within 5 s |
| 16 | `baton audit verify --data "$tmp/data"` (plus `--database-url`) | Every chain verifies; "demo passed" |

## 11. The README update

The root has no README yet, so slice 1 adds `README.md`:

- **What Baton is,** in one paragraph from the design's summary.
- **Status:** slice 1 of 5, what works now, and what each later slice adds (from section 17).
- **Quick start from source:** build the UI (`npm ci` and `npm run build` in `web/`), then `go build ./cmd/baton`; then `baton serve --data ./baton-data`, open the printed setup link, and create the first operator. Binaries and the compose file come in slice 5.
- **Enrolling an agent machine:** an admin adds the machine in the UI, then `baton enroll`, `baton session start` and `baton call`. Include the exit codes.
- **Security notes:** the floor needs a web session; no default password; HTTPS behind a proxy is slice 5's documentation, so for now serve on loopback only.
- **Development:**
  - `scripts/check-all.sh` and `--quick`;
  - `scripts/with-postgres.sh` and `PG_BIN`;
  - `scripts/gen-api.sh` after changing `internal/api`;
  - the guard check;
  - the names check and where its list lives (never in the repository).
- **The layout** (section 1), and the spike's place as evidence.
- **Licence:** Apache-2.0.

## 12. Work packages

Each package owns disjoint paths. The interfaces between them are fixed here and written by P0. A change to `internal/api` (the contract) is its own commit, regenerates `api/openapi.json` and `web/src/api/schema.d.ts`, and is announced to the other packages. A package that needs a contract change asks the coordinator rather than editing the contract itself. `workflow`'s exported config types are part of the contract too, because the `config.get` and `config.change` types embed `workflow.Config`: P4 changes them only through the coordinator.

**Order.**

```
Wave 0, together:            P0 Foundation  |  P7 Lint rules (after P0's first commit)  |  P8 Names check
Wave 1, after P0:            P1 API contract
Wave 2, in parallel, after P1:
                             P2 Pipeline and HTTP    P3 Identity and auth    P4 Workspaces and workflow
                             P5 Tickets and board    P6 Feed                 P9 UI
                             P10 CLI and demo
Wave 3, after all:           P11 Integration
```

P8 needs nothing but this plan, so it starts with P0. P0's first commit declares every fixed interface below as compiling stubs, `lint`'s included, before any port; P7 starts from that commit and needs nothing else. Every wave-2 package waits for the API contract (P1). Within wave 2, P5's acceptance waits for P4's evaluator, and the API-level acceptance of P3 to P6 waits for P2's stages. Until P2 lands, P0's bare pipeline, P1's plain handler and `apitest.New` (section 9) let them write and run API tests.

Six directories pass from one package to the next, never to two at once:

- `internal/core` passes from P0 to P2. P2 adds the stages and leaves the ported write-path files alone, unless the coordinator agrees a change.
- `internal/workflow` passes from P0 (types and a stub) to P4.
- `internal/lint` passes from P0's first commit (the declarations, with a `Check` that matches nothing) to P7.
- `internal/cli` passes from P0 (the root, `serve` and `migrate`) to P10.
- `internal/apitest` passes from P1 (`New`, and the client side) to P3, which adds `NewReal`.
- `web/package.json` passes from P1 to P9.

**The import graph** (fixed; P0's `TestImportGraph` reads `go list -deps` and fails on any edge not listed). The spike kept the feed inside `core`, which hid two cycles that separate packages would create: `core` calling the feed at stage 13 while the feed binds `event.read` through `core`, and `app` importing every feature package while each feature imports `app` for its dependencies. The watermark is therefore a leaf, and what features receive lives in `deps`, below `app`.

```
Leaves (standard library and third-party only): canon, clock, problem, guard, config, lint, watermark
store       → guard, clock
registry    → problem
workflow    → problem
check       → store, canon
core        → store, canon, clock, problem, registry, guard, lint, watermark
deps        → core, store, clock, config, registry, check, watermark
api         → registry, workflow
features    → deps, core, api, registry, store, problem, workflow, guard, clock, canon, check, watermark
              (features: secevent, auth, identity, workspace, seed, ticket, feed;
               between them only identity → auth and seed → workspace)
httpapi     → deps, core, registry, api, problem, guard
app         → everything above
client      → api, problem
cli         → app, client, api, registry
apitest     → app, client, testenv, store, api, registry
tools/*     → app, api, client
```

Nothing imports `app` but `cli`, `apitest` and `tools/*`. `core` imports no feature package: it reaches them only through the interfaces it declares.

**Interfaces fixed by this plan** (P0 writes them as compiling code, in its first commit):

- **registry:** `registry.Spec`, `core.Write`, `core.BindWrite` and `core.BindRead` (section 2).
- **core:** the `Cmd` methods `Emit(EventIn)` (`EventIn.Stream` is zero for the spec's stream; any other must already be locked), `LockWorkspaces(ids []int64) error` (ascending order, inside the lock budget), `RequireHuman(rule) error`, `RequireRole(roles) error`, `CheckVersion(expected *int64, current int64, compact any) error` and `WhoCan(query) WhoCan`, plus `Actor{PrincipalID, Handle, Kind, Cred, CredentialID, SessionID, MachineID, HostLabel, Roles map[int64]string, Operator, Responsible, Client, Model, Harness}`.
- **core, for others to implement:**
  - `core.Identifier { Identify(ctx, q, CredentialInput) (*Actor, error); Recheck(ctx, c *Cmd) error }`, where `CredentialInput{Method, Bearer, Cookie, CSRF, Origin, SecFetchSite, Host string; Addr netip.Addr}`; `auth` implements it.
  - `core.SecEvents { Record(ctx, SecEvent) }`, where `SecEvent{Code, RuleID, AttemptedHandle string; Actor *Actor; Addr netip.Addr}`; `secevent` implements it. `core`, `httpapi` and `auth` record through it, and P0 ships one that keeps events in memory for tests.
- **workflow:** `workflow.Config`, `Validate(Config) []problem.Violation` and `Evaluate(Config, Ticket, Move, Mover, Facts) Result`. P0 ships an `Evaluate` that checks only that the edge exists; P4 replaces it.
- **lint:** `lint.Check([]lint.Field) []lint.Match` and `lint.RulesetVersion`.
- **watermark:** `watermark.Hub` with `Advance(stream, seq)`, `Head(stream) int64` and `Wait(ctx, stream, after, recheck func() error) error`. `core` calls `Advance` at stage 13; `feed` calls `Wait`.
- **check:** `check.Check{Name, Group string; Run func(ctx, q) error}` and `check.Run(ctx, db, checks, skipGroups…)`, which the soak, `apitest` and P11 call.
- **guard:** `guard.Declare(name, meaning)`.
- **deps**, and how features plug in:

```go
type Deps struct {
	Store      *store.Store
	Core       *core.Engine
	Clock      clock.Clock
	Config     config.Config
	Watermark  *watermark.Hub
	Identifier core.Identifier // filled by auth's Provide
	SecEvents  core.SecEvents  // filled by secevent's Provide
}
type Job struct {
	Name  string
	Every time.Duration
	Run   func(ctx context.Context) error
}
type Module struct {
	Name    string
	Provide func(d *Deps)                           // fills the Deps slot it implements, before core is built
	Bind    func(r *registry.Registry, d Deps)      // binds its operations' handlers
	Jobs    func(d Deps) []Job                      // the session sweep, the touch-table flush, the setup-link renewal
	Checks  []check.Check                           // its rows-against-events checks
	Start   func(ctx context.Context, d Deps) error // after migrating, before serving: the first-start seed (P4), the setup link and its file (P3)
}
```

Each feature package exports `func Module() deps.Module`. P0 creates each one returning only its `Name`. `internal/app` calls them in a fixed order (secevent, auth, identity, workspace, seed, ticket, feed): every `Provide`, then builds `core`, then every `Bind`, then every `Start`, then serves and runs the jobs. So the wiring never changes after P0.

| Package | Owns | Starts after | Delivers |
|---|---|---|---|
| **P0 Foundation** | `go.mod`, `.gitignore`, `cmd/baton/main.go`, `internal/{app,deps,config,store,canon,clock,problem,registry,core,guard,check,testenv,watermark}`, `internal/store/migrations/`, `internal/workflow` (types and stub), `internal/lint` (the first commit's declarations only), `internal/cli` (root, `serve`, `migrate`), `web/web.go`, `web/dist/.keep`, `scripts/with-postgres.sh`, `scripts/guard-check.sh`, `scripts/check-all.sh` (skeleton), and a `Module()` stub in every feature package | — | A first commit with every fixed interface as compiling stubs; section 1's ports with bun removed; section 3's migrations; the bare pipeline (lock, `now`, phases, events, idempotency with secrets withheld, commit); `baton serve` serving `/healthz` |
| **P1 API contract** | `internal/api/`, `internal/httpapi/huma.go`, `internal/apitest` (until P3), `tools/openapi/`, `api/openapi.json`, `scripts/gen-api.sh`, `scripts/check-api-drift.sh`, `web/package.json` (initial), `web/src/api/schema.d.ts` | P0 | Every section 2 operation, with types, lint tags, limits (C1), secret output fields, `Errors`, `Events`, summaries and examples; the registry's start-up validation; the committed OpenAPI file and TypeScript types; a plain handler in `huma.go` that passes the bearer token or cookie to `core.Execute` without P2's checks; `apitest.New` with section 9's API |
| **P2 Pipeline and HTTP** | `internal/core` (after P0: the stages, not the ported write path), `internal/httpapi` (all but `huma.go`) | P1 | Stages 1 to 13 in order; credential extraction; the raw UTF-8 check before decoding; trusted proxies; host check; origin check; security headers; problem rendering; the `huma.NewError` override and its status table; detached reads; the embedded UI with an `index.html` fallback; panic counting |
| **P3 Identity and auth** | `internal/auth`, `internal/identity`, `internal/secevent`, `internal/apitest` (after P1) | P1 | Section 4: every setup, account, machine, enrolment, session, token and revocation operation; the CSRF token's derivation and check; the setup link at start; the session sweep job; the touch-table flush; the security-event stream; the identity rows-against-events checks; `apitest.NewReal` |
| **P4 Workspaces and workflow** | `internal/workflow` (after P0), `internal/workspace`, `internal/seed` | P1 (the evaluator can start after P0) | Section 5's config, validation, Basic seed, evaluator and pending ledger; the workspace, config and member operations; the members and config rows-against-events checks; the first-start seed and `--demo`'s Project A with its six tickets and declared labels; `baton seed dump` data |
| **P5 Tickets and board** | `internal/ticket` | P1; acceptance after P4 | `ticket.*` and `board.get`, with compact reads, cursors, filters, declared labels, human-only fields, required fields and transitions; the ticket rows-against-events checks |
| **P6 Feed** | `internal/feed` | P1 | `event.read` on the ported long-poll, with the credential recheck, scope filtering, `types`, `ticket`, `full`, `epoch`, `head_seq` and the 4-poll limit |
| **P7 Lint rules** | `internal/lint` (after P0's first commit) | P0's first commit | Section 3's rules, fixtures, near-misses, masking and offsets in characters |
| **P8 Names check** | `tools/checknames/`, `scripts/check-names` | — | Section 8 |
| **P9 UI** | `web/` (including `package.json` after P1) except `web/src/api/schema.d.ts` and `web/web.go` | P1 | Section 6 and section 9's Playwright tests, in two passes. First: setup, sign-in and `/`, the board with dragging and the missing-fields dialog, the ticket page with its attribution lines, and the machines (with confirm), tokens and config pages. Then: the keyboard extras, phone polish, swimlanes, the WebKit run and the remaining tests |
| **P10 CLI and demo** | `internal/cli` (after P0), `internal/client`, `demo/slice-1.sh` | P1 | Every section 7 command except `serve` and `migrate`, `session start --token-file` included; the local ones call into `internal/app`, `check` and `seed`; section 10's script with its `jq` assertions, `--engine` and `--keep` |
| **P11 Integration** | `tools/soak/`, `README.md`, final `scripts/check-all.sh`, any wiring fix in `internal/app` | P2 to P10 | The soak; full guard check; the API suite under the real operations; demo and Playwright tests on both engines; the README; the slice's results |

**Acceptance checks.** Each package's checks test only code it owns, using stubs or fakes where another package's code would be needed.

- **P0**
  - The first commit builds with every fixed interface declared.
  - `go build ./...` and `go vet ./...` pass, and `TestImportGraph` passes.
  - Under `with-postgres.sh`, the ported tests pass on both engines: store, canon, chain (tamper on every event column, and the golden vector), lock, budget, write time-out, `COMMIT` never cancelled, cancellation stress (on a test operation), detached reads and the reader pool (on a test read operation), the watermark's wake tests (an advance wakes every waiter; a commit between the read and the wait is not lost), instance lock.
  - `TestH1ChecksThroughGoDriver` passes on both engines.
  - `TestSchemaSameOnBothEngines` and `TestEveryMutableTableHasVersion` pass.
  - `TestEventsAppendOnly` passes.
  - The ported guard cases match their expectations through the discovered `guardcases.txt` files.
  - `baton serve --data DIR` answers `/healthz`, and a second `serve` on the same data refuses to start.
- **P1**
  - `scripts/check-api-drift.sh` passes.
  - `TestRegistryDeclarations` passes: every section 2 operation is present with credentials, access, scope, `Errors` and `Events`.
  - `TestEveryWriteStringClassified` passes.
  - The OpenAPI file validates as OpenAPI 3.1 (a Go test with an OpenAPI parser).
  - With stub handlers bound to every operation, no `$schema` field appears in any response, and Huma registers no documentation route.
  - `apitest.New` builds its world on both engines, and a call through it reaches a stub operation.
- **P2**
  - These tests pass on both engines, with a fake `Identifier` wherever authentication is needed: the generated wrong-credential test; `TestOutOfScopeIsNotFound` (byte-identical bodies); `TestStagesRunInOrder` (authority before version before rules, with a test operation); `TestNULAndInvalidUTF8Refused` over HTTP; the origin, cookie-versus-bearer, host and trusted-proxy tests; `TestEvery403HasWhoCan`; `TestAgentCreateNeedsKey`; `TestUpdateWithoutVersionIs428`; `TestReplayWithholdsSecret`; `TestPanicAfterCancelIsCounted`; `TestCancellationStress` on `ticket.create`.
  - `TestHumaStatusesMapToCodes` passes: every row of section 2's status table.
  - The `core` and `httpapi` guard cases match.
- **P3**
  - Every auth and identity test in section 9's table passes on both engines, the CSRF test's reload and second-tab cases included.
  - A setup-to-revocation test runs on `apitest.NewReal`: setup, invite, accept, login, add a machine, enrol, start a session, write, revoke, then `401 session_ended` within 1 s on an open long-poll.
  - A personal-token session, started as `baton session start --token-file` starts it, writes a ticket and gets `403 human_only` on every floor operation; agent sessions get the same 403.
  - `TestConcurrentSessionsOnOneMachine` and `TestNoStoredSecret` pass on both engines.
  - Argon2id parameters are pinned by a test.
  - Security events are aggregated per minute and flushed at shutdown.
- **P4**
  - `TestBasicSeedMatchesDesign` passes: every row of the section 5 table.
  - `TestConfigInvalidReportsEveryProblem`, `TestPendingGuardsSlice1` and `TestLastAdminCannotLeave` pass.
  - The evaluator's unit tests cover every guard with made-up facts, including `409 blocked`, the human's confirmation and `requires_reason`.
  - The seed and `--demo` configs save under validation.
  - `scripts/check-api-drift.sh` passes, since `workflow`'s config types are part of the contract.
- **P5**
  - Section 9's ticket and workflow tests pass on both engines.
  - Golden-size tests pass for list rows, pages, cards, write acknowledgements and refusals.
  - `TestChangedSinceScan` passes: while writes run, no ticket repeats within one scan, and every ticket changed during a scan appears in the next scan from its `as_of_seq`.
  - The board hides done tickets after 7 days on a fake clock.
- **P6**
  - The ported feed tests (`TestEventPaging`, `TestLongPollWakesOnCommit`, `TestLongPollEndsWithSession`, `TestHeadSeqNeverBehindCursor`, `TestFeedParameterLimits`) pass against `event.read` on both engines.
  - Scope filtering, the 4-poll limit (`TestFifthLongPollRateLimited`), and `epoch` on every page are tested.
- **P7**
  - Every D1 rule except `known-key-prefix` has matching and near-miss fixtures, the near-misses from D1's "Passes" column included.
  - Offsets are in characters; token matches are masked; there are at most 20 matches with counts per rule.
  - `go test ./internal/lint` passes, with no dependency outside the standard library.
- **P8**
  - Its test repository's planted matches, in tracked and in untracked files, are reported by position only.
  - It refuses a tracked list file, exits 3 without a list, and covers the history mode.
  - The real repository passes with the owner's list.
- **P9**
  - The type-check and unit tests pass, and `npm run build` emits no inline script.
  - First pass: Playwright tests 1, 3, 4, 7, 8, 10 and 12 pass on SQLite against the integrated server.
  - Then all of section 9's Playwright tests pass, and the axe and content-security-policy checks are clean.
- **P10**
  - `baton call` maps every A11 exit code (a table test against a fake server).
  - `baton enroll` refuses a configuration directory readable by others, and `baton session start --token-file` creates an install id when there is none.
  - The demo passes against the integrated server on SQLite, its `jq` assertions included, and fails at once when asked for PostgreSQL without `BATON_TEST_PG_URL`.
- **P11**
  - `scripts/check-all.sh` passes end to end with `BATON_REQUIRE_PG=1` and `BATON_REQUIRE_NAMES=1`.
  - The API suite passes on both engines with `BATON_APITEST_REAL=1`.
  - The soak passes 10,000 rounds per engine.
  - The README's quick start works from a clean clone.
  - The slice's results are written with evidence, separating what was verified from what was inferred.

**Cut lines if the slice runs long,** in this order: swimlanes; the WebKit run; the stacked admin tables on phones (admin tables scroll sideways instead). None of these touches the demo or the design's slice 1 row. `security_event.list` has already moved to slice 3 (section 2). Password-reset links and `baton audit verify` are no longer cut lines: a reset link is how an operator replaces an invitation link that a keyed replay withheld (section 3), and `audit verify` is demo step 16.

## 13. Risks, design gaps and owner questions

**Risks.**

| Risk | Mitigation |
|---|---|
| Changing the PostgreSQL path (bun removed, the extended protocol) breaks something the spike's soak proved | P0 re-runs the ported stress test and guard check before any package builds on it; P11's soak runs 10,000 rounds per engine |
| Pending guards weaken I15 and the design's review rules until slices 2 and 3 | Each pending pass is recorded in its event; `TestPendingGuardsSlice1` forces the later slices to enforce theirs; question 1 |
| A lint false positive blocks real text, and no allow-list exists until slice 4 | Near-miss fixtures from D1's "Passes" column; refusals name the rule; a false positive is fixed in the rule, with a fixture |
| Huma, which a small team maintains, behaves unexpectedly | It is used only in `internal/httpapi`; its defaults that matter (error status, `$schema` links, the docs page) were checked and are pinned by tests |
| Cookies behave differently on `http://localhost` across browser engines | The cookie's name changes there; Playwright's WebKit run covers sign-in and the board |
| Parallel agents conflict | Disjoint paths; P0 writes every shared file (codes, schema, interfaces, wiring) and fixes the import graph, which a test enforces; guard names, guard cases, operation bindings and rows-against-events checks live per package; migration number ranges |
| 40 operations and a UI make slice 1 large | The work packages; the cut lines above; the generic `baton call` instead of hand-written commands |
| Node packages as a supply-chain risk | Thirteen direct packages, a committed lockfile, `npm ci`; nothing from npm runs in the server, which serves only the built files |
| The `known-key-prefix` list would name services (a cloud's key format), which the brief's rule may forbid | Deferred to slice 4, where it is described by neutral rule ids and patterns, naming no service in code, docs or messages |
| The session token kept in a configuration file can be read by any process of the same user | Owner-only permissions, and at most 24 hours; slice 5's `baton run` hands children a socket instead (A3) |

**Design gaps found while planning.** These need the coordinator's ruling, not the owner's. Each has the resolution this plan assumes.

| Gap | Assumed resolution |
|---|---|
| A11 says local commands that write refuse while a server holds the instance lock, yet G3 runs `baton admin setup-link` beside a running server | The server writes the current link to `<data>/setup-link`, owner-only; the command reads it while a server runs, and makes a new link otherwise |
| Appendix B has no code for access that is too low (a viewer writing, a member calling an admin operation), or for a credential kind an operation does not accept (a machine token writing) | `403 access_required`, with `who_can` |
| No code for an invalid config, or for removing the last admin | `422 config_invalid` with `violations`; `422 last_admin` |
| A3's "void after 5 failed attempts" cannot attribute a wrong random code to any code | The code carries its credential id: `bt_e_<id>_<secret>` |
| A3 says the enrolment code carries the server's `public_url`, and design 3's command has no `--server` | The code does not carry it, which keeps it short to copy; the command shown once beside it carries `--server <public_url>` |
| A `__Host-` cookie needs `Secure`, which `http://localhost` cannot use | `baton_session` on loopback, `__Host-baton_session` everywhere else |
| A3 sends login through the CSRF token check, but no token exists before sign-in | Login needs only the origin check |
| Who writes the `--demo` data, given that "system writes never write content" | The `system` actor with credential `seed`, only on an empty instance, and recorded as such |
| A3 shows host labels only to operators and admins, while design 3 shows "impl-1 on box-b" wherever an action is attributed | Attribution in events and on cards shows host labels to every member; listing a principal's machines, memberships and last-use addresses follows A3 |
| No refusal code for an agent entering an active state without a claim (`requires_claim`) | Pending in slice 1; slice 3 should add one, for example `409 claim_required` with a `fix_call` to `claim.take` with `move_to` |
| E2 lists the event's actor as separate columns; E says every table has a prefixed id | Actor as canonical JSON plus four indexed id columns; workspace ids stay integers internally (decisions 7 and 9) |
| G16 leaves bun's client-side formatting to slice 1 | Drop bun (decision 2) |

**Questions only the owner can answer.** Each has a recommended default; the build can proceed on the defaults.

1. **Will anyone use slice 1 for real work before slice 3 lands?** If not, guards that need later slices (a claim, a summary edit, an independent review) pass and are recorded, so the board can be tried end to end. If so, agents are instead refused every edge whose guard is pending, and only humans can move tickets past backlog until slices 2 and 3 arrive. *Recommended: not for real work; pending guards pass and are recorded.*
2. **Where will the code be published?** Go names its module after its public home, which would put an organisation's or a person's name in every import. *Recommended: the neutral module path `baton` until a home is chosen; renaming it later is one mechanical commit.*

Question 6 of the design (the MCP tool profiles) is still pending, but slice 1 does not need it; slice 5 does.

## Review

An independent review of this plan raised 2 blockers, 16 should-fixes and 13 nits. All 31 were applied; none was declined. Where the fix differs from the one proposed, the row says how and why.

| Id | Severity | Disposition |
|---|---|---|
| plan-interface-import-cycles | blocker | Applied. `Deps`, `Job` and a new `Module` value live in `internal/deps`, below `app`. The watermark moves to a leaf package, `internal/watermark`, which `core` imports, and `event.read` stays in `internal/feed`. Section 12 fixes the import graph, and P0's `TestImportGraph` enforces it (decision 16) |
| plan-apitest-unowned | blocker | Applied, with a variation: P1 owns `internal/apitest` first, rather than P0 or P2. P1 is the earliest package with both P0's schema and the Huma API, and every wave-2 package already waits for it. `New` inserts rows, then the directory passes to P3, which adds `NewReal`. Section 9 states which checks may use which path, and P11 re-runs the API suite on the real operations |
| plan-utf8-silent-replacement | should-fix | Applied, and widened: re-run here, `encoding/json` also turns an unpaired surrogate escape (`\ud800`) into U+FFFD. `httpapi` refuses invalid raw bytes and unpaired surrogate escapes before decoding; `TestNULAndInvalidUTF8Refused` runs over HTTP as the `raw_utf8` guard case (sections 1 and 9) |
| plan-csrf-token-unrecoverable | should-fix | Applied, with a variation: the token is an HMAC keyed by the session's own secret, not a server key, so there is no key to keep. Anyone who could compute it already holds the cookie. `csrf_hash` is dropped, and the CSRF test covers a reload, a second tab and another session's token (section 4, decision 14) |
| plan-credential-unique-blocks-sessions | should-fix | Applied. The index covers only `machine_token` and `enrolment_code`. Ending a session revokes its token. `TestConcurrentSessionsOnOneMachine` runs on both engines (sections 3, 4 and 9) |
| plan-idempotency-replays-secrets | should-fix | Applied (the first option). Secret output fields are marked in the registry and never stored; a replay says `withheld` and names the operation that issues a new one. `TestNoStoredSecret` scans with the `token-baton` rule. Password-reset links leave the cut list, because they replace a withheld invitation (sections 3 and 12) |
| plan-lint-dir-two-owners | should-fix | Applied (the second option). P0's first commit declares `lint`'s interface, and the directory then passes to P7, listed as a hand-over. The first option would need an adapter in `app` that neither package could compile alone |
| plan-acceptance-outside-owner | should-fix | Applied. The watermark's wake tests stay with P0, and the long-poll end and `head_seq` tests go to P6. The CSRF test moves to P3, since `auth` checks the token, and P2 runs its tests against a fake `Identifier`. P1 checks for `$schema` with stub handlers (section 12) |
| plan-check-package-unowned-after-p0 | should-fix | Applied. `internal/check` keeps the runner and chain verification. Each feature package registers its own rows-against-events checks through `Module.Checks` (sections 1 and 12) |
| plan-cmd-interface-gaps | should-fix | Applied: `Cmd.LockWorkspaces`, an `Emit` whose event names its stream, the `core.SecEvents` interface that `secevent` implements, and `Module.Start` and `Module.Provide`, which `app` calls in a fixed order (sections 2 and 12) |
| plan-demo-checks-status-only | should-fix | Applied. `jq` asserts each session's host label and id in steps 10 and 11, and `who_can` in step 12. Section 4 pins the 401s: a session token always gets `session_ended` with `end_reason`, and a revoked machine or personal token gets `token_revoked`. Step 14 checks both. Labels are declared in the config, and Project A declares `checkout` (decision 15) |
| plan-demo-postgres-path | should-fix | Applied. `with-postgres.sh` exports one variable, `BATON_TEST_PG_URL`. The demo takes `--engine`, prints it, fails without the URL, and passes `--database-url` to every local command. On PostgreSQL, `setup-link` tests the advisory lock (sections 4, 7, 9 and 10) |
| plan-config-change-unreachable | should-fix | Applied: a JSON config page at `/w/:ws/admin/config` with Playwright test 12, and `security_event.list` moves to slice 3 with its page (sections 2 and 6) |
| plan-machine-confirm-unreachable | should-fix | Applied: `machine.list?responsible=me` for any human, and *Machines I am responsible for* with *Confirm* under `/me`, covered by Playwright test 10 and a `confirm_responsible` guard |
| plan-personal-token-cli-gap | should-fix | Applied: `baton session start --token-file FILE --host-label LABEL` creates the install id if missing. P3's acceptance has a personal-token session that writes a ticket and is refused every floor operation. The notation now says which credentials *read* and *write* accept, and `workspace.list` takes web, session or machine |
| plan-requires-reason-no-code | should-fix | Applied (the second option): a missing reason is a stage 10 `required_fields_missing` violation on `reason`, so no new code is needed. Guard `requires_reason` · `TestReopenNeedsReason` |
| plan-end-lock-order-no-test | should-fix | Applied: `TestRevokeWaitsForInFlightWrite` holds a `ticket.update` between recheck and commit while `machine.revoke` runs. It is expected to fail without the guard on PostgreSQL and to pass on SQLite (section 9) |
| plan-guard-gaps | should-fix | Applied: a guard and a named test for admin-scoped revocation, A2's cross-workspace test (registry-driven), the invitation and reset links, disabling a principal, the unseen sweep, the 30-day web limit, the agent key, `428`, `426`, the long-poll limit and last use. `session.revoke` and `machine.reissue_code` now need an admin of every workspace they touch (sections 2, 4 and 9) |
| plan-cut-list-touches-demo | nit | Applied: `baton audit verify` is kept |
| plan-404-timing-dropped | nit | Applied: the out-of-scope path runs the unknown key's lookups in the same order, and the plan says timing is not measured |
| plan-enrolment-code-format | nit | Applied: the secret is Crockford base32 and the code splits at its last `_`. The missing `public_url` is listed as a design gap |
| plan-origin-comparison-undefined | nit | Applied: `Origin` must equal `public_url`'s origin or a `--dev-origin`. The demo passes `--public-url http://127.0.0.1:$port` and uses it for every request. A failed check got `401 unauthenticated`; rulings R12 and R25 made it `403 csrf_failed` |
| plan-feed-from-slice-3 | nit | Applied: decision 13 |
| plan-ui-critical-path | nit | Applied: P9 works in two passes, and accepts Playwright tests 1, 3, 4, 7, 8, 10 and 12 first. Test 12, the config page, joins the first pass because it is the only way to change a workflow |
| plan-ui-no-home | nit | Applied: `/` lists the caller's workspaces, and the app bar has a switcher (Playwright test 2) |
| plan-demo-nothing-to-look-at | nit | Applied: `--keep` |
| plan-acceptance-wording | nit | Applied: *usable* is defined for test 16, the `changed_since_seq` scan pins `as_of_seq`, the generated test has a credential-to-status mapping, and `token.list` and `machine.list` include uses not yet flushed |
| plan-golden-and-error-mapping | nit | Applied: the 200-byte budget names its exceptions (1 KB each), and the `NewError` override has a status table with one test per row (`415 unsupported_media_type` joins the slice 1 codes) |
| plan-event-actor-copies | nit | Applied: the hash covers the four copies, and `audit verify` and `check` compare them with the JSON. The tamper test edits every column. The copies get no index until a query needs one |
| plan-names-check-untracked | nit | Applied: untracked files that are not ignored are scanned too, and the test plants a match in one |
| plan-workflow-types-contract | nit | Applied (the second option): `workflow`'s exported config types are part of the contract, and P4's acceptance includes the drift check |
