# Slice 5 build plan

**Summary.** Slice 5 opens Baton to agents' tools and the outside, and proves the brief end to end: a generated CLI, MCP with a core profile under 14 KiB and groups on demand (O1), and `baton run`; full-text search that keeps archived tickets findable, watchers, "since I last looked" and a daily rollup; opt-in webhooks, generic signed inbound events, email and chat notices, and OpenID Connect (OIDC) sign-in; export and restore with sealed secrets; importers led by Baton's JSON format; releases, compose, proxy recipes and a timed fresh install; and one acceptance script. Three builders: server; UI; agents and operations.

- **Status:** proposed on 2026-10-12 under the owner's authority; built after slice 4 is confirmed. Planned during a CPU hold: nothing was run, and every size and time is **inferred from code, not run**, except one fact read from source: the pinned SQLite driver includes FTS5.
- **Inputs:** the brief and addendum; design 1, 3, 4, 7, 11 to 17; appendix A, C, D6, E, G3 to G14; the accepted plans to [2d](slice-2d-plan.md) and the [GitHub step](github-plan.md); [owner-sync](owner-sync.md); [brief coverage](brief-coverage.md) with R77. The [slice 3](slice-3-plan.md) and [slice 4](slice-4-plan.md) plans landed while this was written: this plan takes what they leave to slice 5, uses slice 4's `textstore`, and says where it leans on them (ruling 1).

## 1. Scope

| In slice 5 | Left for later |
|---|---|
| **Agents:** a CLI command per operation; `baton mcp` and `/mcp` with core, groups and full profiles; `baton run` and `--launcher`; 2d's digest as MCP instructions; tools for proposals and grants (OD-17) | Named CI adapters; keychain storage (A3) |
| **Finding:** full-text search over live and archived tickets; the 30-day archive; watchers; "since I last looked"; the rollup with the chain anchor | Passkeys (gap 20, the owner's) |
| **Integrations:** webhooks; generic inbound; email and chat notices; OIDC sign-in | Accounts made on first OIDC sign-in |
| **Data:** export and restore, also the move between disk and S3 (G9); `baton-import/1` first (question 5), then notes, threads and one file adapter | Restores across format versions |
| **Operations:** binaries, image, compose; the fresh-install script; Caddy and nginx; `baton stats`, System page, `/metrics`; the sink; the acceptance script | |

It makes concrete brief coverage's slice-5 rows and gaps 1, 2 (archive), 8, 10, 11, 13 to 15, 17, 21 and 22.

## 2. Operations

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428) are not repeated. Every 403 carries `who_can`.

| Operation | HTTP | Credential · rules | Further refusals | Events |
|---|---|---|---|---|
| `search.query` | `GET /v1/workspaces/{ws}/search?q=&kind=&archived=` | read. Terms ANDed, the last a prefix; kinds ticket, entry, decision, item; archived included, marked; ordered by field, then newest | Schema (empty, over 200 characters) | — |
| `decision.list?q=`, `ticket.list` (changed) | As before | `q` uses the index (F22); `ticket.list` gains `archived` (off by default) and `watched_by=me` | — | — |
| `watch.set` | `POST /v1/tickets/{key}/watchers` | read scope for one's own row (a preference, not content); another member's only by a human admin; no change, no event | `not_member` | `watcher.added`, `.removed` |
| `changes.since`, `rollup.get` | `GET /v1/workspaces/{ws}/changes?since=`, `…/rollup?day=` | read. Net change per ticket since 2c's read marker, watched first; C3's rollup, ending with the anchor | — | — |
| `webhook.create`, `.update`, `.disable`, `.resume`, `.rotate_secret`, `.list`, `.get` | `/v1/workspaces/{ws}/webhooks`, `/v1/webhooks/{id}` | Web, floor, admin; create, update, disable **proposable**. `url` (https, sealed), `types`, `tickets`, `full`; the secret (`bt_wh_`) once to the approving human (R68); the rotated one signs 24 h more | `destination_refused`, `too_many_webhooks`, `secret_key_missing` | `webhook.created`, `.updated`, `.disabled`, `.resumed`, `.secret_rotated`; system `webhook.paused` |
| `integration.enable` (changed) | The GitHub step's | `kind: generic` with a `name`; up to 5 per workspace | As before | As before |
| `inbound.generic` | `POST /v1/inbound/generic?hook={id}` | The GitHub step's order (hook, rate, 1 MB, HMAC before parsing), then `inbound.record`; 202. Up to 4 tuples `{event, ref, status, url, at}` | 401, 413, 429 | `inbound.received`, `wait.satisfied` |
| `notify.set`, `.get` | `/v1/me/notify` | Web, one's own: email and chat URL (sealed, masked), quiet hours, rollup time per workspace, `test` | `channel_off`, `destination_refused` | `notify.updated` (fingerprints) |
| `smtp.set`, `oidc.provider_set` | `/v1/admin/smtp`, `/v1/admin/oidc/{id}` | Operator, floor, **never proposable**; secrets sealed; OIDC discovery fetched through G10's client | `oidc_discovery_failed`, `secret_key_missing` | `smtp.updated`, `oidc.provider_set` |
| `oidc.link`, `.unlink` | `POST /v1/principals/{handle}/oidc` | An operator for any human; a human for themselves, fresh from a password sign-in. Issuer and subject only | `oidc_subject_taken`, `access_required` | `principal.oidc_linked`, `.oidc_unlinked` |
| `auth.oidc_start`, `.oidc_callback` | `GET /v1/auth/oidc/{id}/…` | As `auth.login`. State, nonce, PKCE; the ID token fully checked; redirects to `public_url` only; a normal web session for the linked human | `oidc_not_linked`, `account_disabled` | `session.started` (`started_with: oidc`) |
| `import.apply` | `POST /v1/workspaces/{ws}/imports` | A personal token with `import`; key = source id. One source issue per command, in a mapped state, never active, review or human-only. Closed ones arrive archived and read-only: only a human's reopen (clearing both) or a redaction changes them (G13) | `import_state_refused`, `promote_incomplete`, `ticket_closed` | `import.applied` |
| `config.change` (changed) | As before | `notify.email` and `notify.chat`, off by default; `archive_after_days` | `config_invalid` | As before |
| `stats.get` | `GET /v1/admin/stats` | Operator: table sizes, queues, destinations, key status, last export. `/metrics` is off by default and loopback-only (G11) | — | — |

**The archive job** runs beside 2b's deadline job, one command per ticket (R48), recording `ticket.archived` for done or closed tickets past `archive_after_days`.

**Agent surfaces** add no operation:

- **CLI:** `baton <noun> <verb>` per token-callable operation, flags from the schema (A1); `baton call` stays.
- **MCP:** `baton mcp [--profile core|implementer|reviewer|coordinator|all] [--groups a,b]` on stdio, and `/mcp` on streamable HTTP (A11); each tool is its operation, unchanged. **Core** is question 6's twelve tools (`digest_get`, `claim_take`, `claim_renew`, `claim_release`, `handoff_write`, `snapshot_get`, `summary_update`, `entry_append`, `decision_list`, `decision_raise`, `decision_answer`, `event_read`) plus `tools_enable`, which adds a group and sends `tools/list_changed`. **Groups:** `tickets`, `work` (items, waits, links), `decisions`, `review`, `attachments`, `templates`, `find` (search, owed), `setup` (proposals, grant uses), `import`. Over `/mcp`, `attachment_upload` returns a one-time upload address valid 10 minutes (A11).
- **`baton run [--launcher FILE] -- <cmd>`** holds one session while the child lives (renewal as slice 3's plan defines). `BATON_SOCKET` (owner-only) adds the token, so `baton mcp` and the CLI under it start no session; it never sends `abandon`. `--launcher` co-signs `session.start` with the human's personal token, and only then is `launched_by` recorded.
- **Local:** `baton export [--workspace PA] [--drop-secrets] --out FILE`; `baton restore` (G8); `baton search rebuild`; `baton stats`; `baton audit anchors` and `verify --anchors`; `baton import json|notes|thread SRC --plan`, then `--apply`; `baton import convert --adapter github-archive FILE`, which reads a downloaded file and calls nothing.

## 3. Data model and migrations

| Table | Columns (beyond the conventions) | Notes |
|---|---|---|
| `ticket` | `archived_at`, `imported_from`, `import_read_only` | Outside the version (E3) |
| `watcher` | ticket, principal, `created_seq` | Unique (ws, ticket, principal) |
| `search_doc` | object kind and id, ticket, field, `terms`, `archived`, `seq` | Derived, written in the command outside the hash (as 2c's `event_audience`); FTS5 on SQLite, `to_tsvector('simple', terms)` under GIN on PostgreSQL |
| `webhook`, `webhook_delivery` | Sealed URL, filters, `cursor_seq`, `epoch`, `state`; deliveries as 30-day bookkeeping | As the GitHub step's `outbound_call` |
| `integration`, `inbound_ref` | `name`; unique (ws, kind) only for `github`; refs keyed by integration, old rows given the GitHub one | Two CI systems never satisfy each other's waits |
| `notify_channel`, `notify_outbox`, `smtp_config`, `oidc_provider` | Sealed destinations and secrets, quiet hours, rollup times; `principal` gains `oidc_issuer`, `oidc_subject` (E1) | No email or name claim is stored |
| `import_source`, `export_log` | `source_id`, ticket; each export's time, head sequence per workspace and manifest hash | Unique (ws, `source_id`); the log is bookkeeping |
| Secrets | The GitHub step's table gains `owner_kind` | AES-256-GCM with AAD (R66) |

**Migrations** `NN000_ticket_archive_import.sql`, `NN001_watcher.sql`, `NN002_search.go`, `NN003_search_backfill.go`, `NN004_webhook.sql`, `NN005_integration_generic.sql`, `NN006_notify.sql`, `NN007_oidc.sql`, `NN008_import_source.sql`, `NN009_secret_owner.sql` take the next thousand above slice 4's last migration (slices 3 and 4 number by placeholder too). The contract names `NN`, pins every earlier migration at slice 4's confirmed commit and sets `lastReleased` (R55). None writes an event (I1). **Checks:** watchers replay their events; each archived ticket has `ticket.archived` or `import.applied`; `search_consistent` (the index equals a rebuild); no secret column holds a known plaintext.

## 4. Guards and authority

| Rule | Test · guard |
|---|---|
| Each token-callable operation is one tool and one command with the same input; floor, admin and `Internal` ones are neither; a tool runs HTTP's `execute` as the session | `TestSurfaceParity` · `parity_tools`, `parity_cli`, `mcp_same_path` |
| `/mcp` checks the machine token on every request and refuses a browser `Origin` | `TestMCPHTTPAuth` · `mcp_token_each`, `mcp_origin` |
| `baton run`'s children never see the token; one session; `launched_by` only when co-signed | `TestRunSocket` · `run_no_token_env`, `run_one_session`; `TestLauncherCoSign` · `launcher_proven` |
| An OIDC session is a web session, so the floor holds; agents never link; state, nonce, PKCE and token checks | `TestOIDCIsWebSession` · `oidc_floor`, `oidc_human_only`, `oidc_no_claims`; `TestOIDCCallback` · `oidc_state`, `oidc_token_checks` |
| Destinations pass G10 (https, no private ranges unless allowed, one resolution, no cross-host redirect); nothing dials while off | `TestDestinationRules` · `dest_allowlist`; `TestNoOutboundWhenOff` (widened) · `notify_default_off`, `webhook_dial_on` |
| Webhooks: own workspace, filtered, in order from the cursor, signed, paused after 24 h, resumed from the cursor | `TestWebhookDelivery` · `webhook_scope`, `webhook_order`, `webhook_pause`, `webhook_resume_cursor` |
| Generic inbound verifies before parsing; refs are namespaced | `TestGenericInbound` · `inbound_verify_first`, `inbound_ref_namespace` |
| Secrets shown once, never clear in events, logs, replies or exports; SMTP, channel and OIDC secrets never proposable; a changed key pauses only what needs it (R67) | `TestSecretsNeverClear` · `secret_once`, `secret_not_proposable`, `export_sealed`, `key_change_pauses` |
| Imports act as the human, lint again, never pass the floor, skip on re-run | `TestImportApply` · `import_states`, `import_rerun`, `import_read_only` |
| Search shows only what the caller may read, alike on both engines; the archive takes only done or closed past the age; watching others needs a human admin | `TestSearchScope`, `TestSearchParity`, `TestArchiveJob`, `TestWatchAuthority` · `search_scope`, `search_parity`, `archive_age`, `archive_reopen`, `watch_self` |

**Fail closed (R33):** `app.New` refuses to start without the search indexer, the archive job or the delivery worker. **Redaction (D6):** `search_doc` is registered through slice 4's `textstore.Register` (a `CopyFinder` per indexed column), so a redaction rewrites it in the same command; the redaction's event names the webhooks whose cursor passed the text and the exports logged since it was written.

## 5. Budgets

At the write limits (R14), in four scripts (`s5_fit`):

| Response | Budget | How it holds |
|---|---|---|
| **Core `tools/list`** | **14,336 bytes (O1)** | `tools/toolsize` measures the real list as the SDK sends it, at the contract and at the end (`TestCoreProfileFits`). Trim order: core leaves C1 limits to the server (question 6), then one-line descriptions, then the largest tool moves to a group. The cap never rises |
| Each group · full profiles | 8 KiB · measured, no cap | A group over it splits; O1 keeps the full profiles |
| MCP instructions | 8 KiB | Contract 2 KiB, 2d's digest 6 KiB |
| Search rows · pages | 1 KB · 20 rows or 8 KB | Snippets of 280 characters, cut and marked |
| Since I last looked · rollup | 50 lines in 12 KB · 8 KB on the page | C2; the sent copy drops decision words (ruling 9) |
| Webhook delivery · notice message | 400 bytes compact · 4 KB | `full` as `event.read?full=true`; 10 notices, then a count |
| Acknowledgements | 200 bytes; 1 KB with a secret; `import.apply` 512 | 5 keys, then a count |

## 6. UI

Phone first, from the `web/src/ui` kit (with 2d's `Reorder` and `Diff`), `components/Secret` and `SettingSwitch`. The kit gains `SearchField` (the `/` key, debounce, a spoken count), its props documented (R52). Targets 44 pixels, theme tokens, text beside every colour.

- **Search** (`/`; `/w/:ws/search`): tickets, decisions (verbatim answer and why), entries, items; "archived" marked; kind and archive chips; `j`, `k`, Enter.
- **Ticket:** *Watch* ("Watching · 3"); "Archived 12 Oct" with *Reopen*; "Imported closed".
- **Board header:** "Since I last looked · 12" (watched first; *Mark all seen*, *Show again*, an earlier time); "Archived"; the rollup page ends with the anchor and *Copy*.
- **Settings → Notifications:** email and chat (masked), *Send test*, quiet hours, rollup times, which workspaces allow each.
- **Admin:** webhooks (types `Picker`, the secret once, deliveries, a paused banner with *Resume*); *Generic (any CI)* with a signed `curl` example; notice switches and the archive age beside 2d's board-leave age. **Operator:** sign-in providers with *Test discovery*, SMTP, System. **Sign-in:** "Sign in with …"; the account page links and unlinks identities.

**Acceptance includes the screenshot pass:** every new page and state (empty, full, at limits, refused, paused, secret once, sign-in failure) at 1280×800 and 390×844 in Chromium and 1280×800 in WebKit, both themes, every fault fixed. Then **the critic loop** on the six lenses (ease of use, coherency, polish, workflows, phone, accessibility), at most 3 rounds. The workflows critic walks: find a decision and why; watch a ticket and see its change; set up a webhook and resume it; see a CI close a wait; turn on email with quiet hours; approve a ticket after an OIDC sign-in; reopen an archived ticket.

## 7. Tests

Every database test runs on both engines and fails with its guard off (section 4's guards, plus those named here). Facts are asserted as rows, events and bytes:

| Fact | Test · guard |
|---|---|
| An agent on core runs the common loop within 14,336 bytes of list, enables `work`, adds a wait; its events equal HTTP's | `TestCoreLoopOverMCP` · `core_profile_fits` |
| A claim taken over MCP under `baton run` renews through the CLI in the same session (S2) | `TestRunMCPThenCLI` · `run_one_session` |
| Export, 50 events, restore: an old cursor gets `410 cursor_reset`; sessions and claims end (R4); chains verify; secrets return sealed, and under another key only what needs it pauses | `TestExportRestore` · `restore_epoch`, `restore_claims` |
| SQLite to PostgreSQL to SQLite gives identical JSON Lines, non-ASCII and maximum sizes included; an export from each confirmed slice restores | `TestRoundTripEngines`, `TestRestoreOldExports` · `export_canonical`, `restore_migrates` |
| Import fixtures give every G13 outcome; a re-run creates nothing | `TestImportOutcomes` · `import_outcomes` |
| "What did we decide about gift cards, and why" finds the verbatim answer, archived too, alike on both engines | `TestSearchFindsWhyArchived` · `search_archived` |
| A generic run closes a wait, even arriving first; another integration's ref does not | `TestGenericWaitNamespace` · `inbound_ref_namespace` |
| Notices group per 15 minutes and respect quiet hours; an OIDC session approves a human-only move | `TestNotifyGrouping`, `TestOIDCApproves` · `notify_group`, `oidc_floor` |

**Upgrade** (`TestUpgradeFromSlice4World`): no event; the backfill equals a rebuild; GitHub refs still match. **Playwright:** `search`, `since-looked`, `watch-archive`, `webhooks`, `notify`, `oidc`, `system`, `generic-ci`. **Soak** adds paused deliveries, searches racing writes (`search_consistent` each round), imports racing edits, mixed MCP and HTTP clients.

**Install, proxies, sink.**

- `scripts/release.sh`: six binaries (Linux, macOS, Windows; amd64, arm64), `SHA256SUMS`, a non-root image for both architectures; `deploy/compose.yaml`: one replica, a named volume, `127.0.0.1:8080`, a pinned tag.
- `scripts/fresh-install.sh --path binary|compose` serves the release on loopback (no publish needed). In a fresh config home and data directory it downloads, checks the sum, starts, creates the operator in Playwright, and stops the clock at the Basic board with `/readyz` 200; over 600 s fails. Locally that is a fresh home, not a fresh system; the manual workflow's runners are the clean machines.
- `.github/workflows/release.yml` (`workflow_dispatch` only) times the install on Ubuntu (both paths) and macOS, and smoke-runs Windows. Only its `publish` job, off by default, may write.
- `deploy/proxy/`: Caddy with automatic certificates (tested on its internal issuer) and nginx with a private authority. `scripts/proxy-check.sh` sends through each a 20 MB upload, a 5-minute SSE stream, an MCP session across connections and a sign-in, and checks HSTS.
- `tools/sink` records every DNS query and TCP connection; `scripts/sink-run.sh` runs a command in a Linux network namespace that reaches only the sink. Without one, the dial hook and `TestOnlyOutboundDials` stand in, reported as weaker.

### The acceptance script

`scripts/acceptance.sh [--engine sqlite|postgres|both] [--sink netns|inproc] [--install] [--require-names]` drives `tools/acceptance` (the agents, concurrently) and `web/e2e/acceptance.spec.ts` (lead) in "Project A". **The brief's cast:** `lead`, the human; `impl-1` on box-a and box-b (one account, two machines); `rev-1` on box-c; `impl-2` only for S4's variant (design 16). Background loops keep every agent working. It writes `acceptance-report.json`, marking each item passed, failed or waived, and restates the design's four deviations.

| Item | Step | Fact | From |
|---|---|---|---|
| Concurrency | Loops run throughout | Every event names principal, machine, session; no 500 | 1, 3 |
| S1 | 200 rounds per engine: box-a and box-b claim one ticket | One `claim.taken` a round, the rest `409 claim_held` | 3 |
| S2 | box-b renews box-a's claim; takes over while healthy, then idle | `not_holder`; `claim_held`; one takeover with both identities; `claim_lost` and a notice; MCP under `baton run` renews by CLI | 3, 5 |
| S3 | box-a checkpoints, then `kill -9` | One `claim.expired` at the logical time; idle limits; a 20-minute stop keeps claims (slice 3's plan) | 2d, 3 |
| S4 | box-b resumes from the snapshot, its client refusing history reads; `impl-2` finds released work by `ready_for=me` | The next step, needing the chosen option's label, succeeds first time | 2d, 3 |
| S5 | An agent's `decision.record` and `decision` entry; lead's token on a merge | 403 with `who_can`; `422 reserved_entry_type`; `human_only` | 2b |
| S6 | lead answers in the UI | Long-poll and SSE identical within 2 s | 2b, 3 |
| S7 | A local path in every text field, a text, a gzip and a UTF-16 attachment | `422 redaction_lint`; no row, event or blob | 1, 4 |
| S8 | 200 entries at the limits; 2,000; 214 over 5 days | The top block unscrolled at 1280×800, both themes; the API view the same size | 2a to 3 |
| A1 to A3, UI | G14's rows; the keyboard alone; C5's speeds | Words verbatim; refusals with `who_can` | 2b, 2c |
| Fresh install | Both paths | Each under 600 s | 5 |
| No outbound | The run under `sink-run.sh` | Nothing off loopback | 5 |
| Names | — | "waived by the owner (2026-10-10)"; `--require-names` fails without a list | 1 |

Slice 5's integration run runs it on both engines. **The acceptance run** is an independent confirmer's clean run with `--sink netns --install`, plus the release workflow's fresh installs.

## 8. The demo

Design 17's demo is "the acceptance scenario and an import". `demo/slice-5.sh [--engine sqlite|postgres] [--keep] [--quick]` is set up as 2d's, with the operator allowing loopback, and runs offline; each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | `impl-1` on core enables `work`; under `baton run --launcher` claims PA-7 "Fix rounding in checkout totals" over MCP and renews by CLI | List within the cap; one session; `launched_by` lead |
| 2 | lead imports `project-a.json` (12 issues, a lint match): plan, edit, apply, again; then a notes folder | Every outcome; closed ones archived and read-only; nothing new; drafts become one ticket |
| 3 | Search "gift card"; lead watches PA-7, `rev-1` adds a finding | The verbatim answer, archived too; PA-7 first since last looked; the anchor verifies |
| 4 | `coord-1` proposes a webhook; lead approves; the receiver stops | Secret once to lead; signed, in order; paused, resumed from the cursor |
| 5 | A generic run passes before `impl-1` waits; another integration sends the same ref | Created satisfied; ignored |
| 6 | lead turns chat notices on, with quiet hours; signs in through the fake OIDC provider and approves PA-9 | Grouped, held; a web session; an agent link refused |
| 7 | Export, 50 events, restore; again under another key; `audit verify` | `410 cursor_reset`; webhook paused, "secret key missing or changed" |
| 8 | The acceptance script on the same engine (skipped by `--quick`) | Every item passed, names waived; "demo passed" |

`--keep` leaves a paused webhook, a watched ticket and an import report.

## 9. README

Status "slice 5"; the install rewritten around checksummed binaries and compose with a pinned tag. New: HTTPS behind Caddy or nginx; `BATON_SECRET_KEY`; scheduled exports, the key kept apart, restore; connecting agents; importing; webhooks and signatures; generic CI; notices; OIDC; search; what Baton never sends; upgrading.

## 10. Work packages

| Builder | Owns | Delivers, in this order |
|---|---|---|
| **B1 Server** | `internal/api`, `problem`, `registry`, `core`, `ticket`, `entry`, `decision`, `workspace`, `identity`, `auth`, `integration`, `outbound`, `secret`, `app`, `apitest` (but B3's files); 2d's `digest` (changes, rollup); new `backup`, `search`, `archive`, `watch`, `webhook`, `notify`, `oidc`, `importer`; the migrations; `api/openapi.json`; `web/src/api/schema.d.ts` | **First, a compiling contract commit:** specs, codes, the interfaces below as fail-closed stubs, migrations and pins, the core list measured once. **Then:** export and restore (the owner's data first), search and archive, `import.apply`, watchers and digests, webhooks and generic inbound, notices, OIDC, stats |
| **B2 UI** | `web/` but `schema.d.ts` and the acceptance spec | Section 6, search first; Playwright; the screenshot pass and critic loop |
| **B3 Agents and operations** | `internal/cli`, `client`; new `mcp`, `run`, `importsrc`; `tools/toolsize`, `acceptance`, `sink`, `fakeoidc`, `receiver`, `soak`; `deploy/`, `scripts/`, the release workflow; `upgrade_test.go`, `testdata/`; the acceptance spec; `demo/`; `README.md`; results | After the contract: the core profile (O1), CLI and parity, `baton run`, import sources, release and install, proxies, sink, acceptance script. After B1: soak, upgrade, demo, integration run, results |

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
func TokenCallable() []api.Spec // registry: not floor, admin or Internal
func GroupOf(op string) string   // registry: "core", "work", …
func Terms(text string) string   // search: one normaliser for both engines
func Index(c *core.Cmd, d Doc) error
func Redact(c *core.Cmd, kind, id, field string) error // behind slice 4's CopyFinder
func Export(ctx context.Context, db *store.DB, o ExportOpts, w io.Writer) (Manifest, error)
func Restore(ctx context.Context, db *store.DB, o RestoreOpts, r io.Reader) (Manifest, error)
type ImportIssue struct{ SourceID, Title, State, Goal string; Labels []string; Comments []ImportComment } // api: baton-import/1
func Serve(ctx context.Context, t Transport, c *client.Client, p Profile) error // mcp (B3)
```

**New edges:** `search → store`, registered through `core.Observe`; `webhook`, `notify`, `oidc → outbound, secret`; `backup → store, secret`; `mcp`, `run`, `importsrc → client, api`; never the reverse.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| Core misses 14 KiB (two of its tools grew after the spike's 13,974 bytes), or clients ignore `tools/list_changed` (R9) | Measured at the contract; the trim order; `--groups`; the contract connects one harness on the build machine and records what it does |
| FTS5 and PostgreSQL disagree, or the index drifts | Go's terms and order; `TestSearchParity`; `search_consistent`; `search rebuild` |
| Webhooks or notices reach an internal service, or carry text out | G10's rules; off per workspace; limited bodies (ruling 9) |
| Slices 3 and 4 differ from this plan; the scope is the largest since slice 1 | Ruling 1; ordered delivery; ruling 2 |

**Cut lines, in order:** `/metrics`; client binaries at `/downloads/` (G3); the file adapter; email (chat stays); the thread importer; the System page (`baton stats` stays); OIDC self-linking; WebKit runs; OIDC itself (optional in the brief; the owner is told). **Never cut:** core and parity, export and restore, the JSON importer, search with the archive, webhooks and generic inbound, the fresh-install script, the proxy recipes, the acceptance script.

## 12. Rulings needed

Each has the default this plan builds.

1. **Re-anchor (as R56)** at slice 4's confirmed commit: read slices 3 and 4's plans, results and code, pin every migration, make the fixture, list the drift; where they differ from this plan, theirs stand.
2. **One contract, ordered delivery** (R57). The coordinator may split 5a and 5b at the contract if the core measurement forces a contract change.
3. **O1:** core plus `tools_enable`, the named groups, the trim order, never over 14,336 bytes; full profiles uncapped; `--groups` as the fallback. The CLI is generated from `TokenCallable()`, and the client's table stays pinned (OD-37).
4. **Search:** Go-normalised terms under FTS5 and `tsvector('simple')`, ordered by Baton; the index derived, outside the hash. `baton search rebuild`, under the instance lock, joins design 1's list of bookkeeping writes outside `execute` (as R76 did).
5. **Archive:** 30 days by default, never below 2d's board-leave age; not read-only (only imports are).
6. **Watchers:** one's own with read scope, another's by a human admin; human creators watch automatically.
7. **Webhooks:** proposable without the secret; URL sealed; at least once from a cursor; paused after 24 h; 10 per workspace.
8. **Generic inbound:** 5 per workspace; Baton's signed tuples; refs namespaced by integration.
9. **Notices** off per workspace; messages and the sent rollup carry keys, titles, states, links and the anchor, never decision words.
10. **Export:** secrets sealed with their key id; `--drop-secrets`; the index rebuilt on restore.
11. **OIDC:** issuer and subject only; no accounts on first sign-in; passwords stay.
12. **Importers:** `baton-import/1` first; one adapter converts a downloaded GitHub migration archive (contents assumed, not checked); the server calls nothing.
13. **Publication** only when a human ticks `publish`; agents never publish (as R71).
14. **Install and sink:** timed locally and on fresh runners, Windows smoke-run only; the sink in a Linux network namespace, else the dial hook and import rule, reported as weaker.
15. **Acceptance:** one script, the brief's cast, both engines, names reported as waived, run by an independent confirmer.
16. **New codes:** `destination_refused`, `too_many_webhooks`, `channel_off`, `oidc_not_linked`, `oidc_subject_taken`, `oidc_discovery_failed`, `import_state_refused`, `promote_incomplete`.

## Coordinator rulings (2026-10-12, advisor checked)

**R81.** The rulings in section 12 are accepted with their defaults, with these points:
- **Agents never dispatch GitHub Actions workflows or publish anything**; the owner may do either, for O2 and the unattended rules.
- **The fresh install is measured locally in a Docker container started from a clean base image.** That is the primary measurement, and the honest local stand-in for the brief's "fresh install". A run on a fresh GitHub runner, started by the owner, is a second data point, not a dependency.
- **The 5a and 5b split at the contract step is kept as an option.**

**See also (2026-10-13):** the [coordinator rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R87) bind this plan. The contract step reads them with the reviews they cite: the [consistency review](plan-consistency-review.md) and the [tracking evaluation](agent-tracking-evaluation.md).

**Playwright numbers (R84c, R103 and R109):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91. **Rulings since this plan:** R91 to R109, mapped in [rulings-to-plans.md](rulings-to-plans.md). **Names (R113, 2026-10-16):** this plan takes the [rename step](rename-step-plan.md)'s names at its contract (R82): its section 2's map and its table of names for later slices (2.0b, ruling 29), such as `/v1/people/{handle}/oidc`, `person.oidc_linked` and `.oidc_unlinked`, `oidc_issuer` and `oidc_subject` on `actor`, `watcher.actor_id`, and "the connection token" for MCP.
