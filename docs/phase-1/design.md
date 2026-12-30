# Baton design (Phase 1)

**Summary.** Baton is one Go program (server, command-line interface, and a bridge for MCP, the Model Context Protocol that agent harnesses use to call tools) with an embedded React UI, on SQLite by default or PostgreSQL. Every write, from every interface, passes one function that checks identity, the redaction lint (which refuses local paths, user names, email addresses and tokens), authority, the claim, the version and the workflow. It then appends an event, hash-chained to the one before so edits can be detected, that is both the audit trail and the change feed. One lock statement, identical on both databases, serialises each workspace's writes. A claim (the exclusive right to work a ticket) belongs to one session, and its lease expires on server time, on the record. A ticket's current state is a bounded document whatever its history. Human answers are kept verbatim, and human-only actions need a signed-in web session that no API token replaces.

**How to read this.** Owners: sections 7, 8, 9, the deviations and 19. Builders: 1 to 6 and 10 to 13. Sections 15 to 17 check the design against the brief.

- **Status:** approved by the owner on 2026-10-09, after an independent review, a final review and a verification pass ([review log](review-log.md)); the owner's answers are in section 19. Phase 2 builds it; every limit is a proposed default.
- **Inputs:** the brief, the decision-request addendum, and the [Phase 0 evaluation](../phase-0/build-or-adopt.md) with the owner's decisions.
- **Appendix** ([api-reference.md](api-reference.md)): operations and identity (A), errors (B), budgets and UI (C), lint and redaction (D), fields (E), examples (F), deployment and tests (G), evidence (H).

**Terms.** *Person*: a human account. *Agent*: an AI identity. *Actor*: a field that can name a person, an agent or the system. *Member*: a person or an agent in a workspace, with an access level and role labels. *Operator*: a person who administers the instance's accounts and connections; an *admin* administers one workspace. *Connection*: where an agent runs: one install of the agent client on a *host*, with a generated *install id* and a host label. *Session*: one run of an agent process, or one human sign-in. *Claim*: a session's exclusive right to work a ticket, ended by its *lease* (time to live, TTL) unless a *heartbeat* renews it; the *reaper* records expired leases. *Event*: the immutable record of one write. *Version*: an integer each change to a row raises. *Idempotency key*: makes a retried write take effect once. *Wait*: why a ticket cannot move, and who owes the next step. *Floor*: what only a human in a web session may do. *Checkpoint*: a hand-off that keeps the claim. *WIP*: work in progress. *SSE*: server-sent events, a one-way HTTP stream; a *long-poll* is a request held open until something changes. *Spike*: a throwaway prototype of the riskiest mechanism, built before slice 1.

| Statement | Basis |
|---|---|
| No existing tracker can refuse a write for all of Baton's rules | Verified in Phase 0 |
| SQLite behaves as sections 1.3, 4 and 8 state | 28 checks passed on SQLite 3.51.0, 2026-10-09 (appendix H); slice 1 re-runs them on the Go driver |
| On PostgreSQL, a writer waiting on the lock row then sees the earlier commit | Verified by the spike on PostgreSQL 17 ([spike/RESULTS.md](../../spike/RESULTS.md)) |
| The lock carries far more than the assumed load (under 5 writes a second) | Verified by the spike on a shared laptop: 159 (SQLite) and 197 (PostgreSQL) durable commits a second; slice 3 measures on Linux |
| Each MCP tool profile fits 14 KB | Failed in the spike: 25,545 to 37,929 bytes (question 6) |
| 10 humans and 50 agent sessions, 4 bytes per token, stack scores | Assumed or judgement; slice 3 measures |

## 1. Write path and invariants

### 1.1 The pipeline

Every change to shared state is a command run in one transaction by `execute`, which every interface, importer and scheduled job calls. Each operation is declared once in an **operation registry** (schemas, capability, string fields, lease guard, handler) that generates the HTTP routes, OpenAPI, CLI and MCP tools (appendix A).

```
execute(op, input, credential):
  actor = identify(credential)                   # 1 actor, kind, credential, connection, session
  validate(op.schema, input)                     # 2 shape, sizes, valid UTF-8, no NUL
  preauthorize(actor, op, workspace(input))      # 2a scope, membership, capability; else 404
  if prior = idem.lookup(ws, actor, input.key):  # 3 a committed retry replays first
      return same_request(prior, op, input) ? replay(prior) : refuse(idempotency_key_reused)
  lint(op.string_fields(input), rules(ws))       # 4 pure, outside the lock
  tx = begin_write(ws); now = clock.now(tx)      # 5 workspace lock (1.3); time read after it
  recheck(actor); re-lint if the rules changed   #   revoked credential, ended session, lost role
  if prior = idem.lookup(ws, actor, input.key):  # 6 an in-flight duplicate waited: as step 3
      return same_request(prior, op, input) ? replay(prior) : refuse(idempotency_key_reused)
  authorize(actor, op, target, config(ws))       # 7 floor, authority, field rules
  check_lease(actor, op, target, now)            # 8 holder, liveness, idle limits (takeover: A4)
  check_version(input, target)                   # 9 rows and claims
  check_rules(op, input, target, config(ws))     # 10 workflow, waits, WIP, references: all at once
  changes = op.apply(tx, input, now)             # 11 conditional UPDATEs and inserts
  events.append(tx, actor, op, changes, now)     # 12 sequence, hash chain, idempotency record
  idem.put(tx, input.key, request_hash, resp)
  commit(tx); feed.advance(ws, seq)              # 13 wakes long-polls and streams
```

**Why this order.** Preauthorization comes first, so a caller outside a workspace learns nothing, not even which lint rules match. A committed retry replays before the lint, so a newer rule cannot refuse it; linting outside the lock keeps large logs from stalling writers. Authority precedes lease and version because a conflict reveals the current object. A takeover checks authority, then its expected claim id and version, then the holder's health (appendix A4). **System writes** (expiry, deadlines, archiving) use a `system` credential that never writes content.

### 1.2 Invariants

Each has a test that fails when its guard is off.

| Id | Invariant | Enforced by |
|---|---|---|
| I1 | Every change goes through `execute`, except migrations, restore, workspace purge and bookkeeping (appendix E, G8). | Store handle; CI |
| I2 | Events commit with their command and change only by a recorded redaction that keeps every hash; hashes cover each event's metadata. | Triggers; roles; anchored audit |
| I3 | Each workspace's event sequence is gap-free and in commit order. | The lock |
| I4 | Events carry the actor's full identity as at write time. | Copied, not joined |
| I5 | A ticket has at most one live claim. | Index and lock |
| I6 | Only the holding session renews, releases or writes under a claim; others take over or break it, on the record. | Session tokens |
| I7 | A claim is live exactly when active, unexpired and its session open; expiry is recorded once. | A conditional update |
| I8 | A claim stops renewing after the idle limit without progress, or 8 hours without a substantive change, both counted from no earlier than its run's start (4.1); an agent that lets go may start a new run, but no third in a row while nothing changes on the ticket, so no loop holds it for ever. | Lease stage |
| I9 | No claim leaves a WIP scope over its limit, counted after the command. | The lock |
| I10 | An update applies only to the version read, claims included. | Conditional update |
| I11 | An idempotency key maps to one operation, target, request and result. | Request hash |
| I12 | No stored text matched an active lint rule when written. | Lint; coverage test |
| I13 | Entry bodies and answers change only by redaction; `decision` entries come only from answers, byte-identical, and only a later decision or an override supersedes them. | Reserved type |
| I14 | Human-only actions need a web session; superseding a human-backed answer is human-only. | Authority stage |
| I15 | States change only along workflow edges with their guards; agents enter active states only holding the claim. | Rules and lease stages |
| I16 | A ticket is blocked exactly when it has an open wait; decision, ticket and approval waits stop forward moves unless a human confirms. | Guard |
| I17 | A done or closed ticket has no live claim or open wait. | Transition; refusals |
| I18 | Workspaces share nothing but identity, administered by operators. | Foreign keys |
| I19 | A `verified` tag carries evidence. | Rules stage |
| I20 | Snapshots, digests, pages and refusals stay within budget. | Write limits; size tests |
| I21 | Waits, parents and supersedes or duplicates links form no cycle. | Rules stage |
| I22 | One server process serves a database. | Instance lock |

### 1.3 One serialisation rule for both engines

Every write transaction starts with the same statement on both engines; a refused command leaves no change to workspace state. Other guarantees are conditional statements or unique keys, never `SELECT … FOR UPDATE`. Reads take no locks, run detached from the caller under a server-side limit, and use a short transaction per response or feed batch, never held across a wait.

```sql
UPDATE workspace SET lock_count = lock_count + 1 WHERE id = ? RETURNING event_seq, head_hash
```

On SQLite the statement runs on the one writer connection under `BEGIN IMMEDIATE`, which writers reach through an in-process gate in arrival order (for latency, not correctness); on PostgreSQL it takes a row lock held until commit, under READ COMMITTED (each statement sees what was committed before it began), granted in no fixed order, which does not matter at the assumed load. The 5 s *lock budget* bounds the command's whole wait, a writer connection's included; past it the command gets a retryable `503 busy`. PostgreSQL's `lock_timeout` bounds each lock attempt, not the total, so `statement_timeout` is set to the remaining budget before each lock statement; reads before the lock use their own pool and limit (appendix G16). One lock per workspace makes cross-row rules straight-line code; at 2 to 10 ms a transaction (a durable commit alone measured 4.7 to 6.6 ms on a macOS laptop) it allows 100 to 500 writes a second (per instance on SQLite), against under 5 assumed. Identity writes lock an `instance` row the same way (appendix A4).

**Races.** A second claim gets `409 claim_held` (the unique index alone gives the same, never a 500). Of two writes from one version, or two answers superseding one decision, the second changes no row and gets a 409. A mid-flight retry waits, then replays. Of the reaper and a claimer on one dead claim, only the one whose conditional expiry changed the row records it.

**Time-outs and commits.** Commands run detached from the caller under a server-side write time-out (15 s) whose deadline is checked just before `COMMIT`, which it never interrupts. A `COMMIT` that fails leaves the outcome unknown and answers `500 outcome_unknown`, safe to retry only under an idempotency key (appendix G16).

**Clock and process.** `now` is the later of the wall clock, read after the lock, and the previous `now`, so event times never run backwards; clock jumps are recorded (appendix G1). `baton serve` takes an exclusive instance lock before it migrates or serves, so a second process refuses to start and cannot race the migrations (question 4).

## 2. Data model

Every table has a sortable id and, if mutable, `version`; tickets and decisions also have keys such as `PA-42` and `PA-D7` (`PA` is the workspace key). Identity (`actor`, `connection`, `credential`, `session`) is instance-level; everything else carries `workspace_id` (appendix E).

| Entity | Key fields | Invariants |
|---|---|---|
| `workspace`, `membership` | Key; versioned config (workflow, types, labels, WIP limits, decision kinds, rules, timings); event sequence and chain head; members' access (admin, member, viewer, agent) and role labels | Admins edit config |
| `ticket` | Number, type, title, state, priority, parent, template fields, labels, assignees | I15, I17, I21 |
| `summary` | Goal, status, next step, notes; status confidence and evidence | Revisions in events |
| `entry` | Type, body, fields, confidence, evidence, evidence key, addressee, target, state, resolution | I13, I19 |
| `item`, `wait` | Item: text, state, owner, confidence, evidence, source decision. Wait: kind (ticket, decision, question, approval, actor, role, external), target, condition, owed by, owed to, state | I16 |
| `link` | Duplicates, relates-to, supersedes, or a typed URL (pull request, commit, branch, build, CI run) with live status | I21 |
| `claim` | Ticket, session, actor, connection, acting role, expiry, version, progress, state (active, released, expired, taken_over, broken, revoked) | I5 to I9 |
| `decision`, `decision_answer` | Section 8; answers hold verbatim text, comment, reasoning, evidence, actor identity | Insert-only answers |
| `event` | Sequence, time, actor, type, object, payload (canonical JSON: one fixed byte encoding per value, RFC 8785), hashes | I2 to I4 |
| Others | Attachments and blobs (per workspace), template versions, idempotency records, views, subscriptions, watchers, touch tables, security events | Immutable except by redaction |

**Deliberately not modelled:** a blocked *state*, blocks links, approvals and a stored list of what a decision blocks (all are waits, so nothing can disagree); comments (a `note`); activity, notification and summary-history tables (reads of the event log); teams (role labels).

## 3. Identity

**Four layers, on every write and claim:** the person or agent, with role labels per workspace (seed: owner, coordinator, implementer, reviewer, measurement, integration); for an agent, the connection (an install id generated once on its host, plus a host label such as `box-a`); the session (per process or run, with start time and an acting role per workspace); optionally the model and harness, as the client reports them. The UI shows "impl-1 (implementer) on box-b · session s_7K2F · model-x, harness-y 1.4 (reported) · responsible: lead".

The setup link creates the first **operator**; a **workspace admin** adds members, adds connections and issues tokens only within their workspaces.

**Tokens per connection.** An admin adds a connection to an agent member (host label, workspaces, scopes, expiry), names its **responsible human**, and gets a single-use enrolment code; `baton enroll --code <code> --host-label box-b` on that host exchanges it for a **connection token** bound to the install id. A connection token only starts sessions and reads. Of the scopes, `decide`, `propose` and `provision` are powers: adding a connection lists in `confirm` each one it gives, and changing its scopes each one the change adds, or is refused (`422 confirmation_required`), so the person giving a power has been shown what it allows. The acting role must be one of the agent's labels, and it alone sets authority, takeover and WIP. The **session token** is shown once, tied to the client's address (or its subnet, a block of neighbouring addresses; set per connection) and valid at most 24 hours; agent writes use it, so no identity field in a request is trusted. **Revoking** a token or connection ends its sessions, claims and streams in one recorded command.

**Sessions end** by the client (not while holding a claim on an active ticket without a hand-off), on revocation, at 24 hours, or after 30 minutes unseen with no live claim. A bridge that loses its network link does not end its session; a new session on that connection resumes its claims, recorded (appendix A3).

**Humans** sign in to the web UI with local accounts or optional OpenID Connect, through a short-lived, same-site cookie and a token against cross-site request forgery (CSRF); a workspace may also require a passkey (which an agent cannot use) for floor actions. **Personal tokens** run in a human CLI session ("lead via token on box-d"), never pass the floor, and are revocable by their owner. Agents cannot sign in to the UI. **Integrations** (CI, a code host) are agents with role `integration`.

## 4. Claims and concurrency

### 4.1 Leases

Defaults per workspace: agent leases 900 s (60 to 7,200 allowed), renewed every third of the lease; idle limit 2 hours, flagged "idle holder" after 1. A human's claim is held by their web session for 8 hours; no write of theirs extends it.

- **Claim** (`claim.take`), refused on done or closed tickets. A dead claim is first expired or revoked, and recorded (Expiry, below); WIP is checked; the claim may move the ticket (agents then send its version).
- **Renew (heartbeat)** names tickets (none means all). A plain renewal moves the expiry with no event; optional `progress` (a note, a work pointer, and `quiet_until` declaring a long step of up to 8 hours) is recorded and raises the claim version. Renewal stops (`idle`) after the idle limit without progress, or 8 hours without a substantive change (section 7), both counted over the claim's *run*: one agent's claims on the ticket, each within `run_gap` (2 hours, which no claimant can shorten) of the last, with nobody else's substantive change between. A stop ends the claim, and an agent that has let go of the ticket may claim it again at once, as a new run; after two runs on end in which nobody changed the ticket, only once it has stood free for `run_gap`, or the agent has recorded what it did (appendix A4).
- **Release.** Holder only; from an active state it needs a hand-off. `park: true` keeps the state while a wait is open ("parked on PA-D7") and puts the ticket first in its parker's ready list once the waits close. An active ticket left with no live claim or open wait is *unheld* and enters the ready lists of its assignees and its last claim's role, after parked work.
- **Takeover** needs `expected_claim_id`, `expected_claim_version` and a reason (stale: `409 claim_changed` with the latest progress). Open to humans, other sessions of the same actor and roles granted `claim.takeover` (seed: coordinator); any agent session needs an unhealthy holder or a recorded `force`, except when resuming on the holder's connection; only a human takes over a human's claim (an agent gets `403 human_only`).
- **Break.** A human ends a claim with a reason.
- **Expiry.** A claim is dead once `now >= expires_at` or its session has ended. The reaper (every 15 s), and any claim, takeover, session end, revocation, removal from a workspace or restore that finds a dead claim, first run `UPDATE claim SET state = 'expired' … WHERE id = ? AND state = 'active' AND expires_at <= :now`; only the caller that changed the row records `claim.expired`, ending the claim at its `expires_at`, with the holder, last progress and whether a hand-off exists. A claim dead only because its session ended is revoked instead (`claim.revoked`), as the reaper revokes it. Removal and restore then revoke the live claims they end (appendix A3, G8). A takeover that finds no live claim, none active or only a dead one, proceeds as a plain claim and answers `took_over: false`.

**Why the idle limits.** Heartbeats run in the background (an agent in a long build cannot send them), so without limits a stalled harness or looping agent would hold work forever.

**What the lease guards.** On a claimed or active ticket, an agent's summary edits, template-field updates, transitions and hand-offs need the live claim, so a stale holder never overwrites its successor; notes, questions, evidence, findings and waits need none. Leases never block humans.

### 4.2 WIP limits

Workspace, role and agent limits count live claims as they stand after the command, leaving out any claim it ends, so a takeover by the same agent and role never fails a limit. Role limits count the acting role fixed at claim time; a column limit counts tickets moving in. A human may drag past a column limit after confirming, on the record.

### 4.3 Optimistic versioning

Every mutable row and every claim carries a version (appendix E3). Updates send `expected_version`: missing gets `428 version_required`; stale gets `409 version_conflict` with `current` in compact form and up to 10 events since, each naming its actor. Clients merge; none retries a 409 by itself.

### 4.4 Idempotency

Every create takes an `idempotency_key`, required from agents, and every other write accepts one: an intent name such as `PA-42:note:build-log`. Keys are scoped to (workspace, actor), so a new session retrying its predecessor's write gets the original. The record holds the operation, target and a hash of the request's canonical JSON; any difference gets `422 idempotency_key_reused`. Keys last 7 days; importers rely on source ids.

## 5. Workflow

The workflow is part of the versioned workspace config. **States** belong to categories (backlog, ready, active, review, done, closed) that drive WIP, staleness, archiving and claims. **Transitions** are explicit edges with optional guards: `human_only`, `allowed_roles`, `required_fields`, `requires_claim`, `requires_summary_edit`, `requires_handoff`, `no_open` (findings by severity, items, questions), `no_open_waits` and `review_by_other`. An **`awaits_human`** state creates an `approval` wait owed by the human roles that may leave it.

- **Waits stop work:** the seed puts `no_open_waits` (decision, ticket, approval) on every edge into active, review and done states (`409 blocked`); a human may pass after confirming, on the record (appendix A5).
- **Required fields stay filled:** `ticket.update` refuses a value that breaks the current state's requirements.
- **Human-only fields** (`writable_by: human`) refuse token writes (seed: appendix E4).
- **Independent review:** `review_by_other` counts only a verdict from an actor that held no claim on the ticket since it last entered in-progress, and, for a ticket moved from ready straight to in-review, did not make that move; only a finding's author, a human or a granted role may decline it.
- **No cycles** among waits, parents and links.

**Seed workflow ("Basic", neutral, editable).**

| State | Category | To enter it |
|---|---|---|
| backlog | backlog | — |
| ready | ready | `summary.goal` set |
| in-progress | active | Agents hold the claim (claiming can move it); the workspace's agents hold at most 6 claims (`limits.workspace`) |
| in-review | review | From in-progress, or from ready with no claim; `fields.head_revision` (7 to 40 hex characters), `fields.verification` (table: check, result, evidence); summary edited |
| awaiting-approval | review, `awaits_human` | READY verdict from another actor; no open blocker findings |
| approved | review | **Human only** ("approve"), one tap; no open blocker findings |
| done | done | From approved, by anyone or an inbound merge event; `fields.merged_revision`, prefilled from the linked pull request; no open blocker findings |
| wont-fix | closed | **Human only**, from any open state, with a reason |

Also: in-review back to in-progress (any member); awaiting-approval back (**human only**, reject); done or wont-fix to ready (**human only**, reopen), reopening the `ticket` waits the close satisfied. Other moves get `422 transition_not_allowed`, listing allowed targets; board drags use the same operation.

**Templates** are versioned, with typed fields and markdown sections, validated on create; human members edit and activate them, and agents with `propose` propose versions. Seeds: bug report, design brief, review verdict (READY or NOT-READY with numbered findings), measurement (pass rule registered before runs), hand-off, pull request body, decision request.

## 6. Permissions

**Effective permission = membership access ∩ token scopes ∩ human-only floor ∩ decision authority ∩ lease and workflow guards.** Access levels: admin, member, viewer (humans) and agent; operators act at instance level. Humans act with all their role labels, an agent session with its acting role. Token scopes (`read`, `write`, `claim`, `decide`, `attach`, `propose`, `import`) are limited to named workspaces. `write` implies `read` and `claim`, read at authorisation, so no stored scope is rewritten; it implies no other. The **human-only floor** is not a scope, so no token carries it: only a web session passes (I14), and workspaces may only add to it.

| Capability | Admin | Member | Agent |
|---|---|---|---|
| Read; create and edit tickets, entries, items, waits, links, summaries; ordinary transitions; claim; raise decisions | yes | yes | under lease rules |
| Take over claims; propose templates; decline others' findings | yes | yes | if a role grants it; never a human's claim |
| Answer decisions | per authority rules | per authority rules | kinds open to agents, addressed or delegated to it or its role; never one it raised |
| **Floor:** break claims; human-only transitions and fields; answer human-only requests; record, ratify, override, delegate, reclassify (per the kind's rules); edit and activate templates | yes | yes | never |
| **Floor, admin only:** edit config, members, connections and tokens; redact | yes | no | never |

Viewers only read. A `403` names the rule and returns `who_can` and a `fix`; an object outside the caller's scope gets exactly the `404` of an unknown key. Every registry operation declares its permission or the server will not start, and a generated test calls each with every wrong kind of credential.

## 7. Anti-bloat

Each mechanism is enforced on the write path, not left to convention.

1. **Living summary:** goal, status and next step, edited in place, versioned and bounded. The current-state view is the hand-off snapshot (10.3), flagged **"summary behind"** when a state change or a status, evidence or hand-off entry is 30 minutes newer than the summary.
2. **Typed entries:** note, status, question, answer, decision, evidence, finding, correction, hand-off; filters by type, state, author kind and confidence give "only the owner's decisions" or "only open questions".
3. **Supersede, resolve, collapse.** Questions are open, answered or withdrawn; findings open, resolved (linking the change) or declined (with a reason). An entry collapses to one line saying why when superseded (by a newer status, hand-off or same-key evidence, a correction or a later decision), when closed, or when it is a note or correction older than the last hand-off or 14 days. Only its author withdraws an entry, and only a later decision or an override touches a `decision` entry. Nothing is deleted.
4. **Open-item checklists** carry an owner, confidence and evidence; `GET /v1/owed` gathers items, waits, questions and decisions across tickets, owed by or to me, an actor or a role.
5. **Waits close themselves** when their target closes, their decision or question is answered, the human-only move is made, or a matching inbound event arrives, even one that arrived first (appendix A5). Only `actor`, `role` and `external` waits close by hand; a human may cancel any wait, with a reason.
6. **Staleness and archiving,** computed on read. A *substantive change* is a summary revision, state change, evidence, hand-off, ticked item or new commit on a linked pull request, not a progress note. Active tickets without one for 24 hours, and review tickets and waits after 72, are stale (parked tickets excepted); decisions past deadline are overdue. Done and closed tickets leave the board after 7 days and are archived (still searchable) after 30.
7. **Digests.** *Since I last looked*: the net change per ticket since my read marker, plus answered decisions, new "needs me" items, lost claims and newly stale work, at most 50 lines. *Daily rollup* per workspace, built from summaries, at most 8 KB. *Session-start digest* for agents, at most 6 KB (appendix C3).
8. **Confidence tags** (`verified`, `inferred`, `assumed`) on summary status, entries, findings and items; `verified` needs evidence (I19).
9. **Redaction lint** on every string field of every command and every text attachment, with a registry test that no string input escapes it. Default rules (appendix D) target absolute local paths, user names in structural positions, email addresses and tokens. Baton ships no rule that matches product or project names and never restricts them; admins may add audited workspace rules (appendix D3). The lint **refuses, never rewrites**, naming the match and the fix; false positives get audited allow-list entries. If something gets through (a token in a screenshot), an admin's recorded redaction replaces every copy, files included, with a marker that keeps the chain verifiable.
10. **Pre-registration:** entries are immutable and ordered, so a pass rule provably predates its runs.

**The agent contract.** What the owner sees stays true because Baton makes agents feed it:

| Owner sees | Agents must | Baton enforces |
|---|---|---|
| Holder, connection, lease health | Hold a session, claim, make progress | Writes need a session token; leases expire; idle limits stop renewal |
| Status and next step | Edit the summary | Leaving an active state needs a summary edit; "summary behind" |
| The Dashboard | Raise decisions and questions as objects | Only structured objects appear there |
| Decisions quoted right | Cite decisions by key | Only Baton writes decision entries; keys open the verbatim answer |
| Resumable work | Checkpoint every 30 minutes of progress; hand off when stopping; park rather than poll | "Checkpoint behind"; release and session end need a hand-off; unheld work enters ready lists |

### Worked example: one long ticket, before and after

**Before:** an issue thread of 214 comments plus six draft files. Excerpt:

```
#1   agent-a   Taking this. Plan: reproduce, then fix rounding.
#3   agent-b   Picking this up.                                 (had not seen #1)
#4   agent-a   interim: rounding happens before the discount. PR soon.
#6   agent-b   Correction to #4: rounding is after the discount; the bug is gift-card order.
#20  owner     Gift card first for now.
#58  owner     Changing my mind: discount first, but the receipt shows the discount line first.
#59  agent-c   Owner chose discount first.                      (drops the receipt condition)
#131 agent-a   (usage limit; stopping)
#132 agent-c   Resuming? Where was this left? Reading the thread from the top...
#210 agent-a   Still holding this.                              (claim from #1, never released)
#214 agent-c   ready: see checkout-totals-ready.md
```

A human reads it all plus six files; an agent pays about 25,000 tokens (at an assumed 120 a comment).

**After:** the top of one screen; the API returns the same content as one bounded response.

```
PA-42  Checkout flow: wrong total when a discount code and a gift card are combined
in-progress · high · bug · holder: impl-1 on box-b, session s_7K2F · lease 11 min · summary v10, 6 min ago
GOAL     Order totals follow the decided rule for discount codes with gift cards.
STATUS   F3 fixed in 9c41e7a; CI running; 8 of 9 findings closed.     [verified]
NEXT     When CI passes, resolve F3 and move to in-review.
DECISIONS
  PA-D7  With a discount code and a gift card, which applies first?  (reversal; supersedes PA-D3)
         change of A · lead (human, web) · 2026-10-09 10:05
         "A, but list the discount above the gift card on the receipt."
         comment: "Check the email receipt too."
  +1 superseded (PA-D3)
WAITS     CI run for 9c41e7a · external · 5 min · owed to holder
ITEMS     1 open of 2
  [ ] Email receipt lists lines in the decided order   from PA-D7 · assumed
FINDINGS  1 open of 9
  [ ] F3  blocker  Zero-value lines round to -0.00     checkout/totals.go:88 · owner: holder
EVIDENCE  checkout-runs: 50 of 50 combined-code runs pass, receipts before/after [verified] · +1 key
HAND-OFF  09:41 impl-1 on box-a, session s_3QX9 (checkpoint): F3 reproduced; next: fix rounding
LINKS     pull request 88 (open, checks running) · blocks PA-50
ACTIVITY  214 entries: 9 current · 205 collapsed (96 older status and hand-off · 22 older evidence ·
          41 closed findings and questions · 1 superseded decision · 45 notes before the last hand-off) [expand]
```

| In the thread | In Baton |
|---|---|
| #3: two agents take one issue | The second claim is refused, naming the holder (I5) |
| #4 as loud as its correction #6 | #4 collapses under the correction |
| #20 or #58: which owner answer stands? | PA-D7 supersedes PA-D3, shown as such; neither is edited |
| #59 paraphrases the owner | Decision entries are Baton-written and byte-identical (I13); each key opens the verbatim answer |
| #132 re-reads everything to resume | One bounded snapshot (16 KB, about 4,000 tokens) with the checkpoint, progress notes and decisions in force |
| #210 asserts a claim from #1 | A holder without progress stops renewing at the idle limit; here box-b's recorded takeover came first |
| Six draft files | Templated hand-off and review entries |

## 8. Decision requests

**Raise** (any actor with `write`): question and context; 2 to 6 options with explanation and trade-off; recommendation and reason; default with deadline and action (`apply_default`, `escalate`, `keep_waiting`); addressee (a member, a role, or "any human"); `kind`, selecting the authority rule; urgency; evidence; blocked tickets, each getting a `decision` wait; tickets it is `about`, with no wait, whose answer is written on each; up to 4 `looks`, each a link with its kind and label for a person to look at first, and an option's `look` for a visual choice; optionally `requires_ratification` and `supersedes`. The addressee must be a member, so an admin adds the agent owning another project to ask it (appendix A6).

**The raiser cannot weaken the kind.** Of the kinds agents may answer, agents may raise only those `raise_rules` lists; otherwise their requests take the default (seed `scope`, human-only). A request to a human, to "any human" or to role owner is human-only whatever its kind. Amending may only tighten a kind, and a human with a stricter kind's authority may reclassify a request, which takes an agent's or a default's answer out of force at once (appendix A6 orders the kinds).

**States:** `open` → `answered`, `delegated` (then `answered`), `defaulted`, `withdrawn`, or `moot` when the last ticket it blocked closes; ratification, reclassification and supersession are markers. The raiser, or a human addressee with a reason, may withdraw.

**Answer kinds** (insert-only): `option` ("agree" picks the recommendation); `change` (option plus text); `other` (text); `delegate` (human, to an agent or a role); `final` (the delegate's choice, with reasoning and evidence); `ratify` and `override` (human); `default` (system, where allowed). Any answer may carry a comment; a `delegate` or a `ratify` carries only that, no option, words or reasoning. Human text is stored byte for byte; if the lint refuses, the human edits the words, never the system.

**Effects, in one transaction.** The effective answer is set and satisfied waits close. Superseding a **human-backed** decision (answered, recorded, overridden or ratified by a human in a web session) needs `reversal` authority, and only one answer can supersede a decision. A `decision` entry holding the text, comment and reasoning byte for byte, with the answerer's full identity, goes on every ticket waiting on the decision or carrying an earlier one in its chain (appendix A6).

**Authority rules,** per workspace, admin-edited from a web session; each edit is a recorded config version and applies to open requests from the next answer on. The seed (question 3):

```yaml
raise_rules: {agent_default_kind: scope, agent_kinds: [technical, process]}
decision_kinds:                     # strictest first
  reversal:          {answerable_by: human, roles: [owner], delegable: false, auto_default: false}
  product-direction: {answerable_by: human, roles: [owner], delegable: true, auto_default: false}
  merge:             {answerable_by: human, delegable: false, auto_default: false}
  scope:             {answerable_by: human, delegable: true, auto_default: false}
  process:           {answerable_by: [human, role:coordinator], ratification: required, auto_default: true, min_deadline: 24h}
  technical:         {answerable_by: any, delegable: true, auto_default: true, min_deadline: 4h, ratification: on_request}
```

**Always:** every answer kind and `decision.record` obey the request's *effective authority*, its kind's rule made human-only by the addressees above. Defaults apply only where agents may answer, never before `min_deadline`, so a request to a human escalates instead. No session of the agent that raised a request answers it, and config leaving a human-only kind unanswerable by any human is refused (appendix A6).

**Agent to agent.** An agent may address another agent or a role (the first valid answer wins), and the answer records the answerer, its connection and its session. Ratification, when the asker, the answerer or the kind asks for it, goes to the kind's `ratified_by` (default: the asker's responsible human) and blocks only if the kind says so (appendix A6).

**Override, delegation, deadlines.** A human with the kind's authority can override any agent answer, delegate's final or applied default; old entries collapse as "overridden" and holders are told. A delegated decision keeps its deadline: past it the request escalates, never taking its default, so the admins may take it back. A decision an agent raised is never delegated to that agent, or to a role only it holds (`422 no_eligible_answerer`). A human-backed answer is only superseded by a later `reversal`. A `final` needs reasoning and evidence and shows as a "resolved delegation". `decision.record` records a decision taken elsewhere in the recorder's own name. An applied default is a system answer, never anyone's words; `escalate` re-addresses an overdue decision to the role's humans and the admins.

**Queues, batching, search.** `GET /v1/decisions?waiting_on=me`, filtered by workspace (project), urgency, kind and age. `POST /v1/decisions/answers` takes up to 50 answers, each its own command. `?q=gift+card` searches everything, archived included, returning the verbatim words, who, when, why, the supersession chain and the tickets.

## 9. Human interface

Keyboard-first (appendix C5), dark by default with a light theme, in the Slate palette by default with Graphite beside it, each chosen per account; every signal has text or a shape as well as colour. Live from the feed, but nothing moves under the user: changes wait behind an "n updates" control.

- **The Dashboard** (home, across every workspace, filterable by workspace and urgency): *Decide*, *Ratify*, *Approve*, *Answer*, *Unblock*, *Review*, and *Check*, counted until acknowledged: applied defaults, resolved delegations, and the answers, stranded tickets, 8-hour stops and refused human-only attempts of agents I am responsible for; then *FYI*, never counted. Overdue first, each line stating the cost of delay. One count in the app bar sums what waits on me, and every page's title carries it (appendix C5).
- **Board:** columns with WIP counts; swimlanes by holder (default), assignee, role or label, showing live claims against each lane's limit. Cards show the holder, the assignee if different, the lease, waits and badges such as stale, unheld or stranded (appendix C5). Dragging runs the transition, asking for exactly the missing fields. The **Agents strip** groups live sessions by agent.
- **Ticket view:** a top screen of capped blocks, summary and decisions first, that fits 1280×800 at every write limit (appendix C4); below, the activity stream and an attachments gallery with inline images and side-by-side, slider or overlay comparison.
- **Decision cards** (batch mode and phone; appendix C5): option buttons with trade-offs, the recommendation marked but never preselected, *Change…*, *Other…*, *Delegate…* and a comment box; *Send* allows 10 s to undo.
- **Notifications** (UI; email or chat optional) are immediate only for urgent or overdue items addressed to me; the rest go to the digests (appendix C5).

## 10. API

### 10.1 Conventions

- **JSON under `/v1`,** OpenAPI 3.1 from the registry; v1 changes are additive. `expected_version` and `idempotency_key` travel in the body, so HTTP, CLI and MCP share one input shape.
- **Errors:** RFC 9457 problem details (a standard JSON error format) plus `code`, `fix`, `retryable` (true only when the identical request may later succeed) and, where relevant, `current`, `who_can` or `fix_call` (a corrected request); appendix B lists them. Session-token responses carry short `notices` (A4).
- **Compact reads:** pages of up to 20 rows (at most 200) or 8 KB, whichever comes first, with cursors; each row at most 360 bytes at the write limits, cut, counted and marked `truncated` where a value is long, with a read that returns it whole (appendix C2); `fields=`, `max_chars=`, `full=true`; filters such as `claimed_by=me`, `blocked_on=human`, `ready_for=me` and `changed_since_seq=`.
- **Feed:** a long-poll (`GET /v1/workspaces/{ws}/events?after=SEQ&wait=30`, or `GET /v1/events?after=PA:1131,PB:77` across several workspaces) or SSE stream of compact events, filtered by type, ticket, decision, actor kind or `addressed_to=me`, decision answers always verbatim; gap-free (I3), so a cursor never skips (appendix A9). **Webhooks** (slice 5) follow the log by cursor, signed with an HMAC (a keyed hash proving the sender): each subscription has a filter (event types, tickets), its cursor and a `secret` key; each delivery carries `Baton-Event-Seq`, `Baton-Epoch` and `Baton-Signature` (HMAC-SHA256 of the body); failed deliveries are retried with back-off for 24 hours, after which the subscription pauses (`webhook.paused`) and, once resumed, continues from its cursor; targets pass the outbound rules (appendix G10); a redaction's event lists the subscriptions that had already carried the text, and `/metrics` reports the delivery backlog. **Inbound events** from CI or a code host, posted to `POST /v1/inbound/{integration}`, update link status and close matching external waits: the signature, made with the integration's own key (a credential of kind `inbound_secret`, held as a `secret`), is checked before the body is parsed, a body is at most 1 MB, each integration and client address has its own rate limit of 120 a minute, adapters turn known CI and code-host payloads into `{event, ref, status, url}`, a delivery runs as the integration's agent in a short session and may add an `evidence` entry, and the source's delivery id makes a repeated delivery idempotent. **Rate limits** apply per credential, connection and actor.

### 10.2 Resources

Sessions; tickets (summary, transitions, snapshot, hand-off); claims; entries; items; waits and owed lists; links; decisions; events; search; lint; attachments; templates; imports; inbound events; administration (web only).

### 10.3 Agent-critical operations

Appendix F gives each, refusals included.

**The hand-off snapshot** (F4) is also the current-state view: the summary; the active and last claim with their latest progress notes and work pointer; the last hand-off's "stopped at, next, work"; waits; decisions in force, each with its question, the chosen option's label and the verbatim answer and comment; open items, questions and findings; latest evidence; links; the allowed next transitions. Its default budget is 16 KB (about 4,000 tokens). The parts never cut (summary, claims, last hand-off, waits, decisions in force) stay within 14 KB at the write limits; the rest is cut in a fixed order, each cut leaving a count (appendix C1, C2).

## 11. MCP and CLI

Tools and commands are generated from the registry (`claim_take`; `baton claim take PA-42 --ttl-s 900`; appendix A1). **Parity rule:** every operation a token can perform is one tool with the same input, schema and errors (a test checks); floor and admin operations are not tools, and the bridge manages sessions. Tools come in role profiles (appendix A11), whose size budget is question 6.

**`baton mcp`** (over standard input and output, stdio) starts its session when the connection opens, sends the agent contract and digest as its instructions, and fetches its tools from the server. **`/mcp`** serves the same over streamable HTTP, with the connection token on every request (appendix A11). **`baton run -- <command>`** holds one session while its child lives, heartbeating, and gives the child a local socket that adds the token, never the token itself (appendix A3, A11).

**The CLI** prints JSON off a terminal or with `--json` and uses distinct exit codes (appendix A).

## 12. Storage and deployment

- **One process, no external services,** serving API, UI, feed, MCP, jobs and webhooks. SQLite by default (write-ahead logging, `synchronous=FULL`, and on macOS `fullfsync` and `checkpoint_fullfsync`, without which a commit there is not durable) on a local filesystem; PostgreSQL 15 or later (assumed) through `database_url`, documented with `wal_sync_method=fsync_writethrough` on macOS (appendix G16); CI runs every test on both.
- **Attachments** on local disk or S3-compatible storage, keyed by workspace and SHA-256, with a type allow-list and bounded thumbnailing, streamed through Baton (appendix D, G9).
- **One-command install:** `docker compose up -d` (one service, a named volume, published on loopback) or `baton serve --data ./baton-data`. The first start prints a single-use setup link valid for an hour (no default password) and creates a neutral "Basic" workspace; `--demo` adds "Project A".
- **Upgrades, backup and restore:** migrations run at start after an automatic SQLite backup; `baton export` and `baton restore` move a verified snapshot of the instance or one workspace, which holds password and token hashes and so is a secret (appendix G8).
- **Security and no telemetry:** HTTPS behind two tested reverse-proxy configurations, with HSTS (browsers then refuse plain HTTP); CSRF protection; sanitised markdown; a strict content security policy; encrypted integration secrets. No update checks, analytics or remote fonts: all outbound traffic passes one client allowing only enabled destinations, and CI fails on any outbound connection (appendix G3, G4, G10). **Health:** `/healthz`, `/readyz`, structured logs.

## 13. Technology

**Choice: Go.** One static `baton` binary is server, CLI and MCP stdio bridge, released for Linux, macOS and Windows on amd64 and arm64 (the two common processor families). Key parts: Go 1.27; `net/http` with Huma v2 (OpenAPI 3.1, RFC 9457 errors, SSE); pure-Go SQLite (modernc.org/sqlite) and pgx v5 under bun v1.3, with the invariant statements hand-written; goose migrations; the official MCP Go SDK; cobra; a React 19, TypeScript and Vite UI; `testing/synctest` (a fake clock), testcontainers, Playwright.

**Why** (eleven weighted criteria, scored by judgement in appendix H2: Go 88%, .NET 84%, TypeScript 77%, Django 74%): with the pure-Go driver, every platform's binary cross-compiles from one CI runner without a C compiler, so the CLI is cheap to ship to every agent's host.

**Trade-offs.** Two languages, joined by the committed OpenAPI file (CI fails on drift; rules stay on the server). Hand-written SQLite table rebuilds, tested on both engines. Go cannot declare a type that is "one of these shapes", so entry and answer kinds need a type field and hand-written schemas. The pure-Go driver is slower; its C-based fallback, mattn/go-sqlite3, would lose one-runner builds. bun and Huma, kept by small teams, sit behind narrow interfaces. bun formats query arguments on the client, so pgx runs in its simple protocol; slice 1 confirms or changes this (appendix G16). No thumbnails for the newer HEIC and AVIF image formats. The spike passed, so .NET 10 with EF Core stays only the runner-up.

## 14. Migration and importers

Importers (slice 5) are API clients running as the human whose personal token (scope `import`) they use, so writes are attributed, authorised, linted and recorded.

- **One command per source issue.** Each source issue, with its entries, items and waits, is one `import.apply` command under the importer's own rate limit, so 300 issues are about 300 commands. The source id is kept in `import_source`, unique per workspace: a re-run by anyone, at any time, skips what exists ("already imported as PA-57"), and an edited plan item for an open ticket becomes an update carrying `expected_version`. A re-run never changes a ticket's state: a source issue whose state changed since the first run is reported skipped (`source_state_changed`, with both states) for a human to act on, and an edited plan item for an imported closed ticket is reported, not applied.
- **Plan, then apply.** `--plan` lists every lint match by file and line with an editable replacement, pre-filled with the rule's rewrite (a home path written with its home folder's variable, `<redacted>` for a token). `--apply plan` lints the edited text again, so nothing bypasses the lint; a comment that still fails is archived as a placeholder ("comment #57 withheld: rule home-path; plan line 412"). Unanswered questions to the owner become `question` entries with question waits; a reviewer may fill a `promote_to_decision` block (options, recommendation, default), and apply refuses an incomplete one, naming what is missing.
- **States without transitions.** `import.apply` creates each ticket directly in its state, recorded as `import.applied`, so no workflow edge is taken. The plan maps every source state, never to an active, review or human-only state; an open issue goes to `ready` only when the plan gives it a goal (which `ready` requires), and otherwise to backlog, and the target state's required fields are checked as on any create. A closed issue becomes an archived ticket in `done` or `wont-fix`, shown "imported closed", its required fields waived except `fields.merged_revision` (filled when the source links a merged pull request), and its human-only fields, such as the won't-fix reason, left empty, since a token cannot write them. It carries no waits, open items or open questions, so I17 holds: the source's open ones become collapsed notes and are reported unmapped ("open on a closed issue"). Such a ticket, and the imported-thread ticket, carry the `import_read_only` flag, and every write to them is refused `422 ticket_closed` except a human's reopen and an admin's redaction; the reopen clears the flag and `archived_at`, and its edge asks for any missing required fields. A ticket imported open and later closed in Baton is not read-only. An import never approves, merges or closes live work.
- **The report.** `import-report.json` and a readable summary give each source item its outcome (created, archived, merged, updated, skipped, withheld, refused or unmapped), its target key, a reason code, and its source file and line. Unmapped are, for markdown notes, files without an issue key, suffixes outside the map, unmatched front-matter fields, missing images, links to local files and conflicting drafts (images inside the folder become attachments); for threads and trackers, reactions, edit histories, milestones, unmapped users and custom fields; for every importer, open items, questions and waits on a closed issue.
- **Tests.** Slice 5's fixture inputs produce every outcome, and its demo runs an import.

**An existing thread's open items as tickets.**

1. **Archive** the thread as a read-only "imported thread" ticket in `done`, each comment a collapsed note.
2. **Propose.** `baton import thread FILE --plan plan.yaml` extracts candidates by deterministic cues (unticked checkboxes, "TODO", "blocked on", unanswered questions, unresolved findings, pull-request references), calling no language model. Each proposed ticket gets a title, goal, labels, source links, items, waits and questions, tagged `inferred`. Questions to the owner become `question` entries, which a reviewer may turn into decision requests by supplying options.
3. **Owner quotes become notes, never decisions,** imported only as exact substrings of the cited post, tagged "imported quote, unverified"; the owner can re-record one in a click.
4. **Claims are reported, not imported;** the new holder claims fresh.

**A folder of markdown issue notes.** Files are grouped by issue key (file name or front matter), so one issue's drafts ("started", "interim", "ready", "done", "gaps", "review") become one ticket; a configurable suffix map turns them into status entries, a hand-off with evidence, open items and a review verdict, and the newest status suggests the summary, flagged "imported, needs review".

**Threads and hosted trackers** arrive in one documented, neutral JSON format (issues, comments, authors, times, labels, states, links), which `baton import fetch --adapter <name>` produces on the person's own host, with their own credentials, so the server makes no outbound call (question 5). That a hosted tracker offers a full export file is assumed, not checked.

## 15. Failure modes and the features that remove them

Every feature appears in at least one row.

| Failure mode | Features that remove it |
|---|---|
| FM1 Current state buried under history | Bounded, versioned summary; the snapshot and top screen; "summary behind"; digests; archiving |
| FM2 One thread mixes every kind of post | Typed entries and filters; typed links, with live status |
| FM3 Superseded statements as loud as current ones | Supersession; corrections; evidence keys; closed findings and questions; collapse |
| FM4 Owner decisions hard to find, easy to misquote | Verbatim, Baton-written decision entries; one supersession chain; search |
| FM5 Claims never expire | Session leases; idle limits; recorded expiry, takeover, break; WIP limits |
| FM6 Unknown which agent, connection or session holds what | Layered identity on every event; scoped, revocable per-connection tokens; session tokens; holder swimlanes |
| FM7 Nobody sees what is blocked on the owner, waiting on others, or stale | Waits that stop moves; inbound CI and code-host events; open-item checklists; owed lists; "needs me"; staleness; parking |
| FM8 Draft files per issue | Templates; hand-off entries; markdown-notes importer |
| FM9 Parallel agents overwrite or duplicate | Row and claim versions; canonical request hashes; one lock rule |
| FM10 Unverified claims read as facts | Confidence tags; `verified` needs evidence; independent review |
| FM11 Paths, user names, emails or tokens leak | Refusing lint; redaction of every copy; encrypted secrets |
| FM12 Agents forge or exceed human authority | Web-session floor; configurable workflows, human-only edges and required fields; a permission on every operation; authority on every answer kind; raise rules; operators; anchored hash chain |
| FM13 Decisions between agents and humans live outside the tracker | Decision requests with defaults; agent-to-agent requests; queues; batching; phone cards with inline evidence; ratification, override, delegation |
| FM14 Agents pay tokens to read history or poll | HTTP API with OpenAPI, JSON CLI and MCP server from one registry; paged compact reads; budgets; digest; feed; notices; errors with `fix` |
| FM15 Stopped work is stranded, or resuming needs the whole history | Snapshot with progress notes; hand-offs and checkpoints; unheld work in ready lists; stranded flag; claims in the digest |
| FM16 Evidence is scattered and cannot be compared | Attachments with metadata and upload checks; comparison; thumbnails; deduplication; pre-registration |
| Required by the brief, no failure mode | Workspaces sharing no state; ticket fields, watchers and parents; board with drag; keyboard; themes; phone layout; live updates; saved views; notifications; local-account login; OpenID Connect; SQLite and PostgreSQL; disk and S3 storage; one-command install; backup; thread and tracker importers; webhooks; rate limits; CSRF; sanitised markdown; HTTPS; no telemetry |

## 16. Acceptance

One human (`lead`, through Playwright and the API) and agents `impl-1` (on box-a and box-b, enrolled separately), `rev-1` (box-c) and, for S4's variant, `impl-2`, on both engines. Appendix G lists what each test checks.

| Step | Mechanism |
|---|---|
| S1: two sessions race; exactly one wins | Lock and unique index (I5), each alone sufficient |
| S2: box-b cannot renew box-a's lease without a recorded takeover | Session tokens (I6) |
| S3: a dead agent's claim expires, recorded | Lease, reaper (I7, I8) |
| S4: another session, or another agent, resumes from the snapshot alone | Snapshot; ready lists |
| S5: an agent cannot record an owner decision | Floor; reserved entry type (I13, I14) |
| S6: the human decides in the UI; agents see it in the feed within 2 s | Verbatim answer event |
| S7: an absolute local path is refused, in text or an attachment | Lint (I12) |
| S8: 200 entries, current state on one screen, every field at its limit | Bounded top screen (I20) |
| A1: a phone "change" answer with a comment unblocks; the agent sees it verbatim | Section 8 |
| A2: agent asks agent; a human ratifies | Role addressing; ratification |
| A3: an agent answering a human-only decision is refused, even one mislabelled `technical` | Authority stage; raise rules |
| UI: keyboard only; ticket view usable in 1 s at 2,000 entries | Section 9 |
| Fresh install under ten minutes, binary and compose | Timed in CI on clean VMs |
| No motivating names | `scripts/check-names`, with its list kept outside the repository; it restricts nothing in Baton |

## 17. Phase 2 slices

Each slice switches on pipeline stages, each tested, and ships tests, a demo and a README update.

| Slice | Also builds | Demo |
|---|---|---|
| 0. Spike (5 days) | Lock, claims, versions, keys, feed and the session-ending race on both engines; tool-list size | No duplicate claims, no 5xx, and no refusal outside the case appendix B gives it, in 10,000 rounds per engine; passed ([results](../../spike/RESULTS.md)) |
| 1. Workspaces, tickets, workflow, board; authentication; identity | Registry, `execute`, hash chain; operators, connections, tokens; versions; lint hook; names check; `event.read` long-poll | Two connections for one agent; an agent refused a human-only move |
| 2. Summary, entries, decisions, items, waits, snapshot | Authority, ratification, override, delegation, deadlines; "needs me"; owed lists | A phone "change" answer unblocks a ticket |
| 3. Leases, WIP, versioning, idempotency, feed | Idle limits, takeover, restarts, parking; SSE and the multi-workspace feed; notices, including telling an account's owner of repeated sign-in failures (A3); load test | Race, kill, expire, resume |
| 4. Attachments, lint, confidence tags, templates | Thumbnails, comparison; lint coverage; redaction | Paste a screenshot, hit the lint, redact |
| 5. CLI and MCP, digests, webhooks and inbound events, export and restore, importers | Acceptance script | The acceptance scenario and an import |

Slice 5 also builds what delivery and export need:
- **Subscriptions.** A `subscription` row sends a digest by email or to a chat target: its kind, target, filter, secret, the last event sent (`cursor_seq`) and when it was paused. Mail goes out through the one outbound client.
- **Secrets.** A `secret` field type holds what Baton must use but never shows: a chat target's address, the mail server's credentials, integration tokens. Each is encrypted at rest under a key-encryption key from the server's environment, never the database; an event records its fingerprint, never the value; it is never returned after creation; the content lint skips it; and an export carries it encrypted, or leaves it out to be re-issued after a restore.
- **Exports and redaction.** A redaction's event names the exports that already carried the text, and later exports leave the bytes out and write a tombstone in their place.
- **Metrics.** An optional `/metrics` endpoint, off by default and loopback-only, reports lock waits, `503` counts, commits of unknown outcome, reaper lag, feed subscribers and free disk, and an operator System page shows the same.

Version columns, the lint hook and `event.read`'s long-poll arrive in slice 1, earlier than the brief's order: retrofitting costs more, and the live board needs the feed.

## 18. Risks

| Risk | Mitigation |
|---|---|
| The workspace lock limits throughput | Measured in slice 3; lint and hashing outside it; per-ticket locks as the escape |
| SQLite and PostgreSQL diverge | Dialect code only in migrations; every test on both; canonical payload bytes; round-trip tests |
| Lint false positives, or a secret gets through | Structural defaults; audited allow-lists; redaction of every copy |
| An agent uses a human's or another connection's credentials | Personal tokens never pass the floor and by default answer no request; cookies are short-lived and passkeys optional; children get a socket, not a token (appendix A3) |
| A copied connection token used alone | Not prevented, only detected alongside the original; keychain storage, per-connection revocation; hardware-held keys later |
| Address binding refuses working agents (shared addresses, private network tunnels (VPNs) that switch exits, IPv6 addresses that change for privacy) | Per-connection binding: subnet (default), exact or off (appendix A3) |
| A stuck harness, a server stop, clock steps, a second server | Idle and no-change limits; restarts extend live claims; a clock that never runs backward; the instance lock |
| Summaries go stale | "Summary behind"; a summary edit to leave an active state |
| Responses, tool lists and the log grow | Size tests at every limit; tool profiles; plain renewals write no event |
| Rubber-stamping; surprising defaults | Nothing preselected; human-only requests never take defaults; minimum deadlines; applied defaults in Check |
| Someone with database access edits history | Detected, not prevented: `baton audit verify` checks the chain against anchors kept outside the database |
| Scope (40,000 to 60,000 lines) | Usable slices; generated surfaces; the brief's non-goals |

## Deviations from the brief

- **Floor and admin operations cannot be scripted.** The brief wants a CLI and MCP server "exposing the same operations"; human-only actions, configuration, enrolment, token issue and redaction need a web session (question 2).
- **The audit log changes in one way:** a recorded redaction replaces leaked text with a marker; the hashes remain, the words do not.
- **Identity is shared across workspaces:** people, agents, connections and credentials are instance-level, administered by operators.
- **The launcher is recorded only when proven;** otherwise Baton names the responsible human, since it cannot authenticate who started an agent.

## 19. Questions for the owner

1. **Licence: MIT or Apache-2.0?** *Recommended: Apache-2.0,* for its explicit patent grant. The design does not depend on it. **Answer (2026-10-09): Apache-2.0.**
2. **May human-only and administrative actions require a signed-in web session** (phone included)? Then no token or script can record or answer an owner decision, approve a merge, close as won't-fix, add a connection, issue a token or edit workspace config. A copied browser cookie still defeats it; an optional passkey check per action closes that. *Recommended: yes, with the passkey check on for role owner.* **Answer (2026-10-09): yes.**
3. **Is the seed authority table in section 8 right?** Merge, product direction, reversal and scope, and any request addressed to a human, are human-only and never take a default (they escalate and stay blocked); the only agent-answerable kinds agents may raise are `technical` and `process`; an agent's answer awaiting ratification unblocks work unless its kind blocks. *Recommended: yes.* **Answer (2026-10-09): left to the design, so the seed stands as written. Admins can change it at any time, on the record (section 8).**
4. **Version 1 runs as one server program per database. If its host is down, Baton is down; there is no automatic second copy. Accept this for version 1?** *Recommended: yes;* a standby copy can come later. **Answer (2026-10-09): yes.**
5. **Which hosted tracker should the first importer adapter read?** *Recommended:* first the generic importer for Baton's documented JSON format, then one adapter for the code host whose issues the current protocol uses, reading its export file. Other trackers convert to the generic format. **Answer (2026-10-09): as recommended.**
6. **Answered on 2026-10-12: the recommendation below is accepted.** The question was: how should the MCP tools be offered, now that no profile fits the assumed 14 KB? The spike measured 25,545 to 37,929 bytes per profile (about 6,400 to 9,500 tokens), three of four over 14 KB even without descriptions and limits (appendix C2). *Recommended:* a compact `core` profile for the common agent loop (session start and digest; claim take, renew and release; hand-off; snapshot; summary update; entry append; decision list, raise and answer; feed read), kept under 14 KB (13,974 bytes measured with the spike's schemas); every other tool in groups that the bridge enables on demand, signalled to the client by MCP's `tools/list_changed` notification, which tells it to fetch the list again; shorter schemas that leave length limits to server validation; and the full profiles kept for clients that want them.
