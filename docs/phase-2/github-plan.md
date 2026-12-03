# GitHub step build plan

**Summary.** The owner's O8, on 2c's links and external waits. Pull requests link to tickets, by hand or by a key in the branch or title, with live status on ticket and card. Signed webhooks close external waits, even when the event came first. Rules move tickets as the integration's principal, never past the floor; a refused move is a *Check* row. An opt-in, one-way mirror publishes five fields to a GitHub issue that links back. Three builders: server; UI; outbound, mirror and a fake GitHub.

- **Status:** proposed on 2026-10-12 under O8; built after slice 2c is confirmed. All of it is inferred from code and documents, not run (a CPU hold was in force).
- **Inputs:** the brief ("no outbound calls except the integrations a workspace turns on"); design 2, 3, 7, 9; appendix A2, A5, A12, A13, B, C, E5, F14, G10; O8; the [2b](slice-2b-plan.md), [follow-up](slice-2b-followup-plan.md) and [2c](slice-2c-plan.md) plans and rulings; the code at 1438e7c.

## 1. Scope

| In this step | Left for later |
|---|---|
| Pull-request, commit, run and branch links with live status; auto-linking | **Slice 4:** redaction, re-publishing the mirror through this step's hook |
| `POST /v1/inbound/github`; external waits closing on a match, A5's arrived-first case included | **Slice 5:** the generic `/v1/inbound/{integration}` (F14), outgoing webhooks, MCP tools, reusing this step's parts |
| Per-workflow rules; refusals as *Check* rows; setup by proposal | Several repositories per workspace; GitHub Apps; CI evidence entries |
| The one-way mirror, off by default; the outbound queue; E5 secrets | Reading anything back from GitHub |

## 2. Operations

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428) are not repeated; every 403 carries `who_can`.

| Operation | HTTP | Credential · rules | Further refusals | Events |
|---|---|---|---|---|
| `integration.enable` | `POST /v1/workspaces/{ws}/integrations` | Web, floor, admin; key; **proposable**. `repository` (`owner/name`), `responsible` (the approver by default). Creates the row, an agent principal `github-<ws>` (member here only, role `integration`) and a webhook secret (`bt_wh_`, 256 bits) shown once to the approving human, even from a proposal (`Reissue: integration.rotate_secret`) | `integration_exists`, `secret_key_missing` | `integration.enabled`, `principal.created`, `member.added` |
| `integration.update` | `PATCH /v1/integrations/{id}` | Web, floor, admin; version; proposable. `mirror`, `link_base`, `responsible`; resume | `token_missing`, `confirmation_required` (public repository; another `link_base`) | `integration.updated`, `.resumed` |
| `integration.set_token` | `POST …/{id}/token` | Web, floor, admin; **never proposable**. `token` (type `secret`), `expires_on`; a job then reads the repository's id and visibility, outside the transaction | `secret_key_missing` | `integration.token_set` (fingerprint) |
| `integration.rotate_secret` | `POST …/{id}/secret` | Web, floor, admin; the old secret verifies 24 h more | — | `integration.secret_rotated` |
| `integration.disable` | `POST …/{id}/disable` | Web, floor, admin; proposable; reason. Deliveries get 401, queued calls drop, issues stay | — | `integration.disabled` |
| `integration.list`, `.get` | `GET /v1/workspaces/{ws}/integrations`, `/v1/integrations/{id}` | Read; fingerprints, never secrets | — | — |
| `mirror.withdraw` | `POST /v1/tickets/{key}/mirror/withdraw` | Web, floor, admin; reason. The issue becomes a closed stub, never published again | — | `mirror.withdrawn` |
| `inbound.github` | `POST /v1/inbound/github?hook={id}` | A raw route: section 4's order, then `inbound.record`; 202 (F14) | 401 `unauthenticated`, 413 `too_large`, 429 `rate_limited` | — |
| `inbound.record` | Internal (no route, tool or command; `ExecuteAs` as the integration) | Key `gh:<delivery>`; up to 4 tuples: live status, external waits, auto-links, `inbound_ref`, rule jobs; events stamped with 2c's audience (holder, assignees) | `idempotency_key_reused` (a security event) | `inbound.received`, `wait.satisfied`, `link.added` |
| `integration.record` | Internal | The worker's outcomes | — | `integration.move_refused`, `.paused`, `.resumed`, `.repository_pinned`; `mirror.issue_created` |
| `ticket.transition` (changed) | As 2c | Admits `Inbound` for rule moves, keyed `gh:<delivery>:<ticket>:<rule>` | As 2c | As 2c |
| `wait.add`, `link.add` (changed) | As 2c | GitHub refs must use a form below; under the lock, an external wait already matched in `inbound_ref` is created satisfied (`already_satisfied`, `by_event_seq`); a link in the repository takes `ext_ref` and its status from there | `validation_failed` | As 2c |
| `config.change`, `.validate` (changed) | As before | `github: {rules, auto_link}`; `validate` warns of rules the workflow always refuses | `config_invalid` | As before |

**The adapter** (`github.Map`, pure) gives at most 4 tuples `{event, ref, status, url, at}`; `url` is rebuilt from parsed ids, `at` is the payload's own time:

| GitHub event · action | `event` | `ref` | `status` |
|---|---|---|---|
| `pull_request` opened, reopened, ready_for_review | `pr.opened` | `#88`, `sha:<head>`, `branch:<ref>` | `open`, `draft` |
| converted_to_draft · synchronize | `pr.draft` · `pr.pushed` | `#88`, the head | `draft` · as before |
| closed, merged · not merged | `pr.merged` · `pr.closed` | `#88`, merge commit | `merged` · `closed` |
| `check_suite`, `check_run` completed | `checks.completed`, `check.completed` | `sha:<head>` | conclusion |
| `workflow_run` requested, in_progress · completed | `run.started` · `run.completed` | `sha:<head>`, `run:<id>` | `in_progress` · conclusion |
| `push` | `push` | `branch:<name>` | head (7) |
| `ping`; `pull_request` edited | none: connects; auto-links | — | — |
| anything else (`issues`, `issue_comment`, …) | ignored, no command: nothing is read back | — | — |

**Wait refs:** a hex prefix of 7 to 40 characters, `#88`, `branch:<name>` or `run:<id>`; no `status` matches any.

**Rules** (workspace config; the seed has none):

```yaml
github:
  auto_link: {branch: true, title: true, body: false}
  rules:
    - {when: pr.opened, move_to: in-review, fill: {head_revision: head_sha}}
    - {when: pr.merged, move_to: done, fill: {merged_revision: merge_commit_sha}, all_prs: true}
```

`when`: `pr.opened` (never a draft; ready-for-review counts), `pr.merged`, `pr.closed`, `checks.completed`; `from` optional; a ticket already there is skipped. `fill` writes `head_sha`, `merge_commit_sha` or `pr_url` into agent-writable fields. `all_prs`: a merge moves only when the ticket's other pull requests are merged or closed. **Closed unmerged:** status `closed`, no move or fill, waits on `pr.merged` stay open, assignees get *FYI*. **A refused move** is recorded (`integration.move_refused`) as a *Check* row for the responsible human, once per (ticket, rule, pull request, code). On Basic, opened-to-in-review is always refused (summary edit, verification) and merged-to-done passes only from `approved`, so the human approval stays in front.

**Auto-linking** reads branch and title (body if on): this workspace's key only, any case in branches, at most 5 open tickets per pull request; links carry `auto: true`; a removed one is never re-added.

## 3. Data model and migrations

| Table | Columns (beyond the conventions) | Indexes |
|---|---|---|
| `integration` | `id` (`ig_`), `kind`, `principal_id`, `repo_owner`, `repo_name`, `repo_id` (pinned), `api_base`, `responsible`, `mirror`, `link_base`, `state`, `paused_reason` | Unique (ws, kind) where live |
| `integration_secret` | `integration_id`, `kind` (webhook, token), `ciphertext`, `nonce`, `key_id`, `fingerprint`, `expires_at`, `retired_at` | (integration, kind) where live |
| `inbound_ref` | `ref`, `event`, `status`, `url`, `at`, `seq` | Unique (ws, ref, event) |
| `inbound_seen` | `body_sha256`, `delivery`, `at`; in the command, outside the hash; swept at 30 days | Unique (integration, `body_sha256`) |
| `link` | `ext_ref`, `auto`, `live_pr`, `live_checks`, `live_head`, `live_at`; live columns outside the version (an E3 exception, as a claim's `expires_at`) | (ws, `ext_ref`) where live |
| `rule_job`, `outbound_job` | Written in the command, outside the hash (as 2c's `event_audience`); marked done as bookkeeping; one pending `outbound_job` per ticket | (state, `next_at`) |
| `outbound_call` | Bookkeeping: time, method, path template, status, duration, attempt, body hash; never a body or token; 30 days | (integration, at) |
| `mirror_issue` | `ticket_id`, `number`, `published_hash`, `synced_at`, `withdrawn_at` | Unique (ws, ticket) |
| `principal` | `integration_id` | — |

**Migrations** `09000_integration.sql`, `09001_inbound.sql`, `09002_link_live.sql`, `09003_queues.sql`, `09004_mirror_issue.sql`: no data rewritten, no event (I1). The contract pins every `08*` at the confirmed 2c commit, `lastReleased` 8006 (R55). **Checks:** the new rows replay their events; no secret column holds a known plaintext; each integration principal belongs to its own workspace only.

## 4. Guards and authority

| Rule | Test · guard |
|---|---|
| The integration acts only as its principal: `Inbound` is admitted by `inbound.record` and `ticket.transition` alone; scopes read and write only | `TestInboundCredAdmission` (slice 1's wrong-credential test, extended) · `inbound_admission` |
| Never the floor: a rule naming a human-only edge, an active state (it holds no claim) or a human-only field is `config_invalid`; a move is an agent's, never confirmed past waits or WIP | `TestIntegrationNeverPassesFloor` · `integration_floor`, `rule_no_active`, `rule_fill_fields` |
| A refused move is one *Check* row; the link still updates; one move per delivery and rule | `TestRefusedMoveIsCheck` · `rule_refusal_check`, `rule_refusal_dedupe`; `TestRuleMoveOnce` · `rule_move_once` |
| Agents propose `enable`, `update`, `disable`, `config.change`; never `set_token` | `TestIntegrationProposal` · `integration_proposal`, `token_not_proposable` |
| Off by default: no outbound connection in a suite that never turns the mirror on | `TestNoOutboundWhenOff` (a dial counter) · `mirror_default_off` |
| I18: one integration touches one workspace; auto-linking reads its key alone | `TestAutoLinkOwnWorkspace` · `auto_link_workspace` |

**Security.** Inbound order: (1) the hook id from a cache, an unknown one answered as a bad signature; (2) 120 a minute per integration and address (A13), back-off after 5 failures; (3) a 1 MB `MaxBytesReader`; (4) HMAC-SHA256 of the raw body against `X-Hub-Signature-256`, constant time, current or previous secret; (5) parse; (6) repository id; (7) body hash; (8) map; (9) `inbound.record`. Failures go to the security-event stream (A3).

| Threat | Mitigation | Test · guard |
|---|---|---|
| Forged sender | Steps 1 to 4 before any parse | `TestVerifyBeforeParse` (bad JSON, bad signature: 401; a parser spy never runs) · `inbound_verify_first`; `TestUnknownHookLooksBad` · `inbound_no_enumeration` |
| Replay | Delivery id as key (7 days); body hash (30 days); monotonic `at`, so an old payload never regresses a status or moves a ticket | `TestReplay` · `inbound_replay_delivery`, `inbound_replay_body`, `live_status_monotonic` |
| Size and rate | Steps 2 and 3, before the HMAC | `TestInboundBodyCap` · `inbound_body_cap`; `TestInboundRate` · `inbound_rate` |
| Spoofed repository | The id must equal the one pinned by the first matching ping or token check | `TestSpoofedRepository` · `inbound_repo_pin` |
| SSRF in link URLs | Nothing dials a link's URL; requests are built from parsed ids. The client (G10) allows only the configured API host, refuses private, loopback and link-local addresses unless an operator allow-lists a range, resolves once, never follows a redirect to another host | `TestOutboundAllowList` · `outbound_allowlist`, `outbound_no_redirect`, `outbound_resolve_once` |
| Leaks into the mirror | A pure renderer over five fields; mentions, issue references and images neutralised; a public repository needs a tick; secrets sealed with AAD (table, row, kind), never in events, replies or logs | `TestMirrorSentinel` (canaries in notes, entries, decisions, attachment names, labels: in no outbound body) · `mirror_fields_only`; `TestMirrorNeutralised` · `mirror_neutralise`; `TestSecretAtRest` · `secret_encrypted`, `secret_aad` |
| The public URL | Setup warns when `public_url` is loopback or private; the README's proxy recipe exposes only the inbound path; `--inbound-host` admits one more host for `/v1/inbound/*` only | `TestInboundHostOnlyInbound` · `inbound_host_scope` |

**Outbound** never runs in a write transaction: the client refuses a context inside a command (`core.InCommand`). Back-off doubles from 1 minute to 1 hour, for 24 hours, then the integration pauses (`integration.paused`, a *Check* row); `Retry-After` is honoured; a 401 pauses at once. **Fail closed (R33):** `app.New` refuses to start without `wait`'s external source or `core`'s mirror observer.

## 5. Budgets

At the write limits (R14), golden tests in Latin, a three-byte script, quote-heavy text and a six-byte escape (`github_fit`):

| Response | Budget | How it holds |
|---|---|---|
| Acknowledgements, the inbound reply | 200 bytes; 1 KB with a secret (C2) | 5 ids and a count |
| `integration.get` | 4 KB | Last 10 deliveries and calls, then a count |
| Rows (integrations, calls, links, *Check*) | 360 bytes; pages of 20 or 8 KB | Live fields are enums and a 7-character head; the URL is cut first |
| Board card | 360 bytes | A 30-byte chip; the title cut first (headroom inferred from code, not run) |
| Never-cut set | Unchanged (R61) | Links sit in the cut part; asserted |
| Mirror issue | Title 256 characters; body 4 KB | `PA-42 · <title>` |

## 6. UI

**Setup** (`/w/:ws/admin/integrations`): repository; payload URL and secret, shown once with *Copy*; the events to tick on GitHub; "waiting for ping… connected 10:41"; the public-URL warning; auto-link switches; rules with presets and `validate`'s warnings; the mirror switch with a token field naming the least scopes and the public-repository tick; deliveries, calls, queue depth, a paused banner with *Resume*. The follow-up's **proposal card** shows `integration.*` in words.

**Ticket page:** link chips in text and shape, not colour alone ("PR 88 · open · checks passing", "auto"), with *Remove*; "satisfied by run.completed success · 10:41" on waits; "issue 123 · synced 10:41" with *Withdraw from mirror*. **Board:** the chip, live within 2 s. **Needs me:** *Check* rows for refused moves ("PR 88 merged; PA-42 is in in-review, and done needs approval") and pauses; *FYI* for closed-unmerged pull requests. **Acceptance includes a screenshot pass** of every new state at 1280×800 and 390×844 in Chromium and 1280×800 in WebKit, both themes, every fault fixed and listed.

## 7. Tests

Every database test runs on both engines and fails with its guard off (`guardcases.txt`). No test uses the network. **The fake GitHub** (`tools/fakegithub`, also in process on loopback, admitted by the test config's operator range) serves the issue and repository calls, records every request, scripts faults (401, a secondary limit with `Retry-After`, 429, 500, slowness, a cross-host redirect) and sends signed **recorded payloads**. These are hand-written from GitHub's documented shapes (inferred, not recorded live): one per adapter row, plus a foreign repository, malformed JSON under a good signature, an oversized body, `issues` and `issue_comment`.

| Fact (O8) | Test · guard |
|---|---|
| A draft on `pa-7-rounding` links to PA-7 as draft and moves nothing; ready-for-review tries the rule | `TestPullRequestLifecycle` · `auto_link_sources`, `rule_draft`; `e2e/56-pr-links` |
| A run completed before the wait was added: the wait is created satisfied with the event's sequence (A5, F14); a failure keeps it open | `TestExternalArrivedFirst` · `external_arrived_first`, `external_status_match` |
| A merge moves an approved, unheld ticket to done with `merged_revision`; an in-review one gets lead a *Check* row; closed unmerged moves nothing | `TestMergeRules` · `rule_merged_fill`, `rule_closed_unmerged`, `rule_all_prs` |
| The mirror publishes five fields and a link back; closing closes the issue; nothing from GitHub changes Baton | `TestMirrorOneWay` · `mirror_close`, `no_read_back` |
| Outbound calls run outside the transaction, back off, are limited and recorded | `TestOutboundOutsideTx` · `outbound_outside_tx`; `TestOutboundBackoff` · `outbound_backoff`, `outbound_pause`, `outbound_rate`, `outbound_recorded` |

| Behaviour | Test · guard |
|---|---|
| Adapter | `TestAdapterRecorded` (each payload to its tuples; unknown actions ignored) · `adapter_map` |
| Auto-link | `TestAutoLink` (body off; 5 at most; closed skipped) · `auto_link_cap`; `TestAutoLinkRemovedStays` · `auto_link_removed` |
| Mirror | `TestMirrorCoalesce` · `mirror_coalesce`; `TestMirrorWithdraw` · `mirror_withdraw`; `TestMirrorRedactionHook` (a stub until slice 4) · `mirror_redaction` |
| Secrets, config | `TestSecretKeyRequired` · `secret_key_required`; `TestSecretNotInEvents` · `secret_not_in_events`; `TestRuleWarnings` · `rule_static_warning` |

**Upgrade** (`TestUpgradeFrom2cWorld`, both engines): a fixture from `make-upgrade-fixture.sh --slice 2c` at the confirmed 2c commit; `migrate --plan` lists 09000 to 09004; no event; chains and checks pass; links keep a null status. **Playwright** (after 2c's numbers): `55-github-setup`, `56-pr-links`, `57-integration-check`, `58-mirror`. **Soak** adds duplicate deliveries in parallel, statuses out of order and merges racing a human's move; each round checks one move per delivery, monotonic status and no wait satisfied twice.

## 8. The demo

`demo/github.sh [--engine sqlite|postgres] [--keep]` runs offline against the fake, set up as 2c's plus `coord-1` with `propose`; each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | `coord-1` proposes enabling `example-org/checkout` with both rules; `lead` approves; `coord-1` proposes a token | The secret once to `lead`; `not_proposable` |
| 2 | A ping; one from another repository | Connected; ignored, a security event |
| 3 | PA-7 "Fix rounding in checkout totals"; a draft on `pa-7-rounding` | Auto-linked, `draft`, no move |
| 4 | Ready for review | In lead's *Check* |
| 5 | A run on the head passes; `impl-1` then waits on it; a new head fails, then passes | Created satisfied; open, then satisfied |
| 6 | The delivery again; its body under a new id; a bad signature; 2 MB; 121 in a minute | Duplicate twice; 401; 413; 429 |
| 7 | `lead` approves PA-7; the merge arrives | Done, `merged_revision`, card merged |
| 8 | PA-8's pull request closes unmerged | No move; *FYI* |
| 9 | `lead` sets a token and turns the mirror on; PA-7 changes; a secondary limit; a 401 | One issue, no canary; retried; paused, in *Check* |
| 10 | A new token; an `issue_comment`; `audit verify` | Resumed; nothing read back; "demo passed" |

`--keep` leaves a connected integration and a paused mirror.

## 9. README

Status "GitHub step"; what it does and never does; enabling; least scopes; `BATON_SECRET_KEY`; exposing only the inbound path; rules; the mirror and GitHub's edit history (ruling 15); upgrading (back up, `migrate --plan`, `migrate`, `audit verify`).

## 10. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server** | `internal/api`, `problem`, `registry`, `core`, `workflow`, `wait`, `link`, `ticket`, `app`, `apitest` (but B3's files); new `internal/integration`, `internal/github` (adapter, signature, URLs, payloads), `internal/secret`; migrations `09*`; `api/openapi.json`; `web/src/api/schema.d.ts` | **First, a compiling contract commit:** specs, codes, `Inbound`, `Spec.Internal`, the interfaces below as stubs, migrations, pins, edges, the 2c commit named. **Then** sections 2 to 5 server side, with tests |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6, the Playwright specs, the screenshot pass |
| **B3 Outbound, mirror, integration** | new `internal/outbound`, `internal/mirror`; `tools/fakegithub`; `upgrade_test.go`, `testdata/`; `scripts/make-upgrade-fixture.sh`, `check-all.sh`; `tools/soak`; the demo; `README.md`; the results | After the contract: client, renderer, fake, fixture. After B1: the worker, soak, demo, integration run, results |

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
// registry: Inbound, a verified delivery; Spec.Internal runs only through ExecuteAs.
const Inbound Cred = …

// api
type InboundTuple struct{ Event, Ref, Status, URL string; At int64 }
type MirrorInput struct{ Key, Title, Goal, Status, State, Category, Link string } // nothing else

// github (B1), pure
func Verify(secrets [][]byte, body []byte, header string) bool
func Map(event string, body []byte) (d Delivery, mapped bool, err error)
func ParseURL(owner, repo, raw string) (extRef, kind string, ok bool)

// secret (B1)
func Seal(c *core.Cmd, o Owner, kind string, plain []byte) (fingerprint string, err error)
func Open(ctx context.Context, q store.Queryer, o Owner, kind string) ([][]byte, error)

// wait (B1)
type ExternalSource interface {
	Latest(ctx context.Context, q store.Queryer, ws int64, ref, event string) (*api.InboundTuple, int64, error)
}
func UseExternal(s ExternalSource)
func SatisfyExternal(c *core.Cmd, t api.InboundTuple) ([]Wait, error)

// core
func Observe(fn func(c *Cmd, ev []EventIn) error) // integration queues outbound_job rows
func InCommand(ctx context.Context) bool

// integration (B1), for mirror (B3)
func ReadMirrorInput(ctx context.Context, q store.Queryer, ws int64, ticketID string) (api.MirrorInput, error)
func Record(ctx context.Context, e *core.Engine, integrationID string, o Outcome) error

// outbound, mirror (B3)
type Client interface{ Do(ctx context.Context, r Request) (*Response, error) }
func Render(in api.MirrorInput) (title, body string)
```

New edges: `integration → ticket, wait, link, secret, github`; `mirror → integration, outbound, secret`; `needs → integration`, whose `needs.go` implements 2c's `Check` signature for refused moves and pauses; never the reverse. `app` registers integration after link, then mirror. Later migrations go above 09004, through B1.

## 11. Risks and cut lines

| Risk | Mitigation |
|---|---|
| GitHub's payloads drift | Few fields read; unknown actions ignored |
| The token leaks | Sealed, never returned; the lint's `known-key-prefix` refuses a pasted copy (D1) |
| A busy repository floods the log | Only mapped actions record; 120 a minute |
| Slice 3's lease refuses rule moves on claimed tickets | Intended, with no bypass: each is a *Check* row (inferred from code, not run) |

B1 is the critical path. **Cut lines, in order:** body auto-linking; `all_prs`; `--inbound-host` (the proxy recipe stays); `mirror.withdraw`; WebKit runs of the new specs; the whole mirror (the pull-request half ships alone).

## 12. Rulings needed

Each has the default this plan builds.

1. **Re-anchor (as R56)** at the confirmed 2c commit: pin `08*`, make the fixture there, list what changed.
2. **Pulled forward from slice 5, for GitHub only:** A12's inbound endpoint, G10's client and E5's secrets.
3. **One integration and one repository per workspace;** short refs resolve against it.
4. **`?hook=` names the integration;** an unknown id looks like a bad signature.
5. **The integration's principal** is an agent the enabling admin creates, not an operator; it never joins another workspace or holds a machine, token or session. The webhook secret goes to the approving human even from a proposal, unlike the follow-up's withheld machine code, because that human pastes it into GitHub.
6. **Each mapped delivery is one command** (I1) recording tuples, never the raw body; ignored events write nothing.
7. **Rule moves** run from durable jobs as the integration's `ticket.transition`, keyed by delivery; refusals become *Check* rows; no lease bypass.
8. **Rules live in workspace config,** proposable through `config.change`; never into active states, human-only edges or fields; the seed has none.
9. **Auto-linking:** branch and title on, body off; 5 per pull request; removed links stay removed.
10. **Live status comes from webhooks only,** never an outbound read, outside the link's version.
11. **The token** is fine-grained on the one repository: Issues read and write (Metadata read implied); only the mirror needs it; a human enters it. The names are checked against GitHub's documentation at the contract step (assumed, not checked).
12. **The mirror:** off by default; five fields under a "managed in Baton" banner, linking back from `link_base` (`public_url` by default); text neutralised; conversation locked. Tickets publish when they change, and *Mirror open tickets* adds the rest within the limit. Done closes as completed, closed as not planned. Disabling leaves issues as they are.
13. **Outbound:** back-off to 1 hour for 24 hours, then pause; 30 writes a minute and 400 an hour per token, under GitHub's documented secondary limits (assumed, not checked); a status-only call log for 30 days.
14. **Secrets:** AES-256-GCM, the key from `BATON_SECRET_KEY` or `--secret-key-file`, AAD binding row and kind; integration writes refused without it; exported sealed. They live in `integration_secret`, not as E1's hashed `inbound_secret` credential, since verifying an HMAC needs the key itself.
15. **Redaction:** the mirror projects current text, so slice 4's redaction re-publishes it; `mirror.withdraw` serves until then. GitHub keeps edit history Baton cannot erase: a redaction names the mirrored issues and gives the admin a *Check* row to delete the revision there.
16. **Codes:** new `422 integration_exists`, `secret_key_missing`, `token_missing`.

## Coordinator rulings (2026-10-12)

**R66.** All 16 rulings in section 12 are accepted with their defaults, as sharpened by R67 to R71.

| # | Ruling |
|---|---|
| R67 | **The secret key must never strand the integration.** `BATON_SECRET_KEY` (or `--secret-key-file`) is documented in the README's install and upgrade sections, and in the backup section as "back up the key apart from the database". A server that finds sealed secrets but has no key, or the wrong one, still starts. The GitHub integration shows "paused: secret key missing or changed" with the fix, and nothing else is affected. A test covers each case. |
| R68 | **The webhook secret is shown once, on the web.** The approving human sees it once on the web page. It is never put in an event, a log or a proposal reply. |
| R69 | **The mirror honours the brief's "no outbound calls except the integrations a workspace turns on".** The outbound queue runs only for a workspace whose mirror is on. A test asserts that no network dial happens with the integration off, using the client's dial hook. |
| R70 | **A refused rule move is visible on the ticket too.** It appears as a Check row for the responsible human (ruling 7) and as one line on the ticket's links block: "merged · not moved: done needs approval". |
| R71 | **The fixture and documentation are from GitHub's documented shapes, and say so.** The README names the fine-grained token's permissions, the webhook events to subscribe to, and the URL, with a step-by-step setup. A short manual check against a real repository is listed as optional for the owner. It is never run by an agent, since that would be outward-facing. |

## Rulings on the security review (2026-10-12, advisor checked)

**R78.** The security review (`github-security-review.md`, G-01 to G-25) is accepted, with these points:

| # | Ruling |
|---|---|
| R78a | **G-01 to G-03 are blockers and land in B1's contract commit:**
- G-01: a merge moves a ticket only for the approved head;
- G-02: a pull request from a fork, or from an author outside the repository, triggers nothing;
- G-03: runs and checks are named by source, and the aggregate is `checks.all`.

They change `InboundTuple` (adding `Source` and `Trigger`) and appendix A5's external wait condition. Slice 2c builds that condition as `{ref, event, status}`. The GitHub step extends it to add `source`, optional for the generic kinds and required for run and check waits on the connected repository, and 2c's existing waits stay valid. The contract commit records this as a change to A5. |
| R78b | **G-08: no new bookkeeping exception.** A verified delivery that cannot be recorded answers `503`, and GitHub's own redelivery retries it. A Check row lists the delivery ids if retries run out. I1's list of writes outside `execute` does not grow. |
| R78c | **G-14 goes to the owner as O9**, with the review's default planned: a fixed issue title, a 10-minute first-publish delay, Check rows for edit history, and "public and permanent". O8's wording in owner-sync is corrected: a redaction rewrites the issue, but GitHub keeps some history. |
| R78d | **G-17's https-only `link_base`** means the mirror cannot run against an `http://localhost` demo. That is acceptable, since the mirror is opt-in. The README and the setup page say so, and the demo runs the mirror only against the fake GitHub. |
| R78e | Every other should-fix and nit is accepted as the review wrote it. |

**See also (2026-10-13):** the [coordinator rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R87) bind this plan. The contract step reads them with the reviews they cite: the [security review](github-security-review.md) and the [consistency review](plan-consistency-review.md).

## Ruling on the owner's answer to O9 (2026-10-13)

**R89.** The mirror's publish delay is a workspace setting, `github.mirror.publish_delay_minutes`. It defaults to **2** and accepts 0 to 60. It is a debounce, not a one-off wait. Every saved change to a published field (goal, status or state) restarts the timer. A ticket is published once its published fields have been unchanged for the delay, so a burst of edits publishes once, after the last of them.
- **Drafts never leave the browser.** Baton's editors save only on an explicit *Save* (`summary.update` and the rest are commands). Text being typed and not yet saved is not on the server, so it cannot be mirrored. The delay covers the window after a save, when a person often fixes a typo or removes something pasted by mistake.
- **The title stays fixed** (`PA-42 · managed in Baton`, R78c), so a title never reaches GitHub's permanent timeline whatever the delay.
- **Tests:** `TestMirrorDebounce` (three saves inside the delay publish once, after the last; a save after publishing starts a new delay) and `TestMirrorDelaySetting` (0 publishes at the next tick; 61 is refused by `config_invalid`).

**Playwright numbers (R84c, R103 and R109):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91. **Rulings since this plan:** R91 to R109, mapped in [rulings-to-plans.md](rulings-to-plans.md). **Names (R113, 2026-10-16):** this plan takes the [rename step](rename-step-plan.md)'s names at its contract (R82): its section 2's map and its table of names for later slices (2.0b, ruling 29), such as `integration.agent_id` and `actor.integration_id`.
