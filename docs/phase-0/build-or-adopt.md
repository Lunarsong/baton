# Phase 0: build or adopt

- **Status:** decided. On 2026-10-09 the owner accepted the recommendation to build Baton new. The outcome of each decision is recorded under [Decisions for the owner](#decisions-for-the-owner).
- **Date:** 2026-10-08.
- **Evidence:** every score below, with its source reference and the verifier's corrections, is in [scorecards.md](scorecards.md).

## Recommendation

**Build Baton new, on a mainstream web framework, and borrow named patterns from the closest candidates.** Do not adopt an existing tracker, and do not extend one. Forking Vikunja is the one credible alternative starting point. It saves part of the generic plumbing, at the price of an AGPL licence and a to-do data model that would have to be reworked. See [Fork as a starting point](#fork-as-a-starting-point).

1. **No candidate has Baton's core.** Rows D1 to D13 of the requirements cover the anti-bloat and decision model, which is why Baton exists. None of the 14 candidates fully implements any of the 13: there is no score of 3 on any D row.
   - The best, Paperclip, has partial versions of 8.
   - The next best, OneDev, has 5, and RT has 4.
   - The rest have 3 or fewer.
2. **Baton's rules cannot be added from outside.** These rules must hold for every write, including writes made in the tracker's own web UI:
   - the redaction lint refuses a write;
   - only a human may record an owner decision;
   - claims are leases held by a session;
   - a write based on an out-of-date copy is refused.

   No candidate offers a supported way to refuse a write before it is saved:

   | Candidate | How a plugin could refuse a write |
   |---|---|
   | Redmine, OpenProject, RT | Only by patching the host's core classes, and some internal paths still bypass the patch |
   | OneDev | Its plugin listener can refuse inside the write transaction, but misses bulk updates and file writes |
   | Windshift | Its validators can refuse workflow transitions only |
   | WeKan | Only by editing core |
   | The rest | They report a write only after it is saved |

   A proxy in front of the whole application can refuse text that fails the lint, even from the web UI where the UI calls the same API. It still cannot make version checks or work-in-progress limits safe against races, cannot see internal or plugin writes, and cannot show Baton's decisions, waits or summaries in the host's UI.
3. **The host data models conflict with Baton's.** The same conflicts recur:
   - identity is a user, with no machine or session;
   - one assignee field doubles as the claim holder;
   - activity is an editable, untyped comment stream, which is the failure mode Baton is replacing;
   - in Redmine, OpenProject, OneDev and Windshift, workflow states are shared by every project on the server;
   - most updates are last-write-wins.
4. **Forking the closest codebases saves little.** Four codebases were assessed as starting points:

   | Codebase | Verdict | Effort compared with a fresh build |
   |---|---|---|
   | Paperclip | Not a starting point | More |
   | Windshift | Weak | More |
   | Lific | Weak | About the same |
   | Vikunja | Viable | Somewhat less to about the same |

   Vikunja's saving is generic plumbing: accounts and tokens, attachments, and the MCP, CLI, webhook and export code. Baton's core is new work either way.
5. **A backend framework does not shorten the work.** Of the ten assessed, only Strapi Community Edition offers SQLite by default with PostgreSQL support, hooks that can refuse a write, and a stable versioning policy. Its content-management document model fights tracker semantics. It also has no realtime updates, no version checks, no stable OpenAPI spec, and its audit log is paid.

**The size comparison.** A fresh build of everything in the brief is of the order of 40,000 to 60,000 lines of non-test code across server, CLI, MCP server and web UI. That is my judgement, not a measurement.

The evaluators' adopt-and-extend sketches put Baton's own logic at about 6,000 to 20,000 lines as a plugin or gateway. A fork would mean 10,000 or more lines of changes to someone else's code. On paper, the host saves the generic third of a fresh build. In practice, the plugin pays that back:

- it must work around host behaviour, such as silently dropped fields, editable history and single assignees;
- it cannot make workflows per-workspace in Redmine or OpenProject, where statuses and workflows stay global;
- it must be re-ported at each major host release;
- it still needs its own UI for summaries, decisions and waits.

**The recommendation does not depend on the brief's later addendum on decision requests.** On the 45 base rows alone, the top three are Paperclip (59%), OneDev (56%) and RT (55%), and no candidate fully implements any of D1 to D10.

**What would change this recommendation:**

- **If the owner gives up the anti-bloat and decision model** and relies on conventions instead. On the remaining 35 rows the field is close: Paperclip and Windshift 63%, OpenProject 60%, OneDev and RT 59%, Redmine 58%. Each still fails something hard:
  - Paperclip binds claims to agent runs it launches itself;
  - Windshift has no claims, version checks or idempotent creates on tickets;
  - OpenProject and Redmine keep workflows global and have no claims;
  - OneDev's free edition needs a proprietary module;
  - RT has no one-command install.

  Redmine and OpenProject would then be the most practical bases for an in-process plugin.
- **If Paperclip moves its pipeline features onto its core issue model.** Those features are configurable stages, human-only exits, leases and versioned cases. It should then be re-evaluated before Phase 2.

## How the evaluation was done

1. **Requirements.** 45 rows come from the brief and 4 from its later addendum on decision requests, for 49 in all. Each row has a weight:
   - **3:** the reason Baton exists, or a hard constraint (24 rows);
   - **2:** important (18 rows);
   - **1:** useful (7 rows).
2. **Discovery.** Five search angles found 139 projects:
   - mainstream project trackers;
   - Kanban-first boards;
   - agent-native tools;
   - code-forge issue trackers;
   - help-desk systems and backend frameworks.

   Licence, release dates and footprint came from repository metadata and documentation, not memory.
3. **Shortlist.** 14 trackers and 10 backend frameworks went forward. [Excluded projects](#excluded-projects) lists the rest with reasons.
4. **Deep evaluation.** For each candidate:
   - An agent read the documentation and source, using read-only shallow clones. Nothing was built or run.
   - It scored every row 0 to 3, and walked the 12 [acceptance steps](scorecards.md#how-to-read-it).
   - A second agent then tried to refute the scorecard in both directions: overclaimed features, and features the first agent missed. Its corrections at medium or high confidence are applied; [scorecards.md](scorecards.md) lists every one.

   The addendum rows (D11 to D13 and G8) were scored in a separate pass. That pass verified a scorecard only where it claimed some support. For Plane, Vikunja, Kaneo, WeKan, Lific, Scrumboy and Mission Control, those four rows are single-agent scores.
5. **Fork as a starting point.** Four codebases were assessed as hard-fork seeds, each with its own verifier.
6. **An independent review of this report.** Three agents checked it before it was presented:
   - every number against the data;
   - fairness to the alternatives;
   - completeness against the brief, and hygiene.

   Their findings are folded in.
7. **My own checks.** I re-read these claims in upstream source myself:

   | Claim | Result |
   |---|---|
   | Paperclip's pipeline cases have leases that lapse after a set time (15 minutes by default, up to 24 hours), with a `lease_expired` event | Confirmed |
   | Redmine's API never exposes `lock_version` | Confirmed |
   | OpenProject skips its transition check when the type changes in the same write | Confirmed |
   | Plane's API lets the caller set `created_by` | Confirmed for issues only. Links mark it read-only, so the broader claim was overstated |
   | Vikunja checks "has this changed since you read it?" only on reads | Consistent with the code |
   | Every Vikunja source file carries a header naming Vikunja as copyright holder | Confirmed |

8. **Adjustments I made, applied consistently.** These are marked in [scorecards.md](scorecards.md#how-to-read-it):
   - **Paperclip A2 (install):** lowered from 3 to 2. A2 scores 3 only when SQLite is the default store, and Paperclip runs on embedded PostgreSQL.
   - **The gateway rule.** A gateway that holds the only tracker credentials can enforce rules about what agents do. So where a documented API exists, these rows score at least 1: identity on agent writes (B2), refusing agents human-only actions (B4), leases (E2) and idempotent creates (E4). A gateway cannot enforce rules that must also cover human writes, so WeKan's lint row (D10) drops to 0.
9. **Limits.**
   - No candidate was installed or run, so scores reflect documentation and source at the commits named.
   - Effort and line-count figures are judgements, not measurements.
   - Row C1 (isolated workspaces) scored 2 for every candidate. That hides that Redmine, OpenProject, OneDev and Windshift share workflow states across all projects.
   - Activity figures are as of 2026-10-08.

## Requirements and the failure modes they remove

| Rows | What they require | Failure mode in the current issue protocol |
|---|---|---|
| D1, D6, G2 | Living, versioned current-state summary; bounded hand-off snapshot | The current state is buried under its history |
| D2, D4 | Typed entries; superseded and resolved entries collapse | One thread mixes status, claims, corrections, questions and evidence; superseded statements stay as loud as current ones |
| D3, D11 to D13, G8 | First-class decisions: options, verbatim attributed answers, authority, ratification, delegation, queues | The owner's decisions are hard to find and easy to misquote |
| E2, B2 | Session-held leases with recorded expiry and takeover; layered agent identity | Claims never expire; nobody can tell which session on which machine holds what |
| C6, D5, D7, D8, G3 | Waits; open-item checklists; staleness; digests; a "needs me" view | Nobody sees at a glance what is blocked on the owner, waiting on someone else, or stale |
| F4, D2, D6 | Templates, typed entries and the hand-off snapshot instead of files | Several draft files per issue ("started", "interim", "ready", "done", "gaps", "review") |
| E3, E4 | Version checks on every write; idempotency keys | Parallel agents overwrite or duplicate each other |
| D9, D10 | Confidence tags; a redaction lint that rejects writes | Evidence hygiene: unverified claims read as facts, and local paths, names or tokens leak into the record |

The full 49-row table is in [scorecards.md](scorecards.md#requirement-key).

## Results

Each percentage is the candidate's weighted score over all 49 rows; 100% would mean every row native. The "rows present" columns count rows scoring 2 (native but partial, or through a maintained open-source plugin) or 3 (native). "Rows to build" counts rows scoring 0 or 1.

| Candidate | Licence | Weighted | Weight-3 rows present (of 24) | Anti-bloat rows present (of 13) | Rows to build (of 49) | SQLite and PostgreSQL | Plugin can refuse a write | Verdict |
|---|---|---|---|---|---|---|---|---|
| Paperclip | MIT | 59% | 19 | 8 | 11 | PostgreSQL only (embedded) | No | Closest model; an agent orchestrator, not a tracker |
| OneDev 16 | MIT core; a proprietary module ships in every build | 54% | 12 | 5 | 17 | PostgreSQL; embedded HSQLDB for demos, no SQLite | Partial (misses bulk updates and file writes) | Strong forge workflow; no MCP, version checks or feed |
| Request Tracker 6 | GPL-2.0 | 54% | 10 | 4 | 22 | PostgreSQL; SQLite for tests only | Partial (by patching core) | Strongest workflow core; no agent layer; heavy Perl stack |
| OpenProject (Community) | GPL-3.0 | 52% | 9 | 2 | 21 | PostgreSQL only | Partial (by patching core) | Mature; agent features in the paid edition |
| Windshift | AGPL-3.0 | 51% | 10 | 3 | 19 | Both | Transitions only | Good workflow and change feed; no claims or version checks |
| Redmine 7 | GPL-2.0 | 51% | 9 | 2 | 24 | Both (SQLite not for production) | Yes, by patching core (some bulk paths bypass it) | Best plugin surface; dated API; global workflows |
| Gitea / Forgejo | MIT / GPL-3.0 | 48% | 7 | 2 | 27 | Both | No | Reproduces the comment-stream failure mode |
| Vikunja 2 | AGPL-3.0 | 46% | 4 | 0 | 27 | Both | No | Best generic agent API; no core model |
| WeKan | MIT | 44% | 7 | 3 | 26 | Both (through FerretDB) | Only by editing core | Mature board; unsafe agent API |
| Lific | Apache-2.0 | 42% | 9 | 2 | 25 | SQLite only | No | Agent-native ideas; bots inherit human authority |
| Plane (Community) | AGPL-3.0 | 39% | 6 | 3 | 27 | PostgreSQL only (with Redis, RabbitMQ, MinIO) | No | Workflow, types and approvals are paid only |
| Kaneo | MIT | 38% | 5 | 1 | 28 | PostgreSQL only | No | Clean, light project tool; task-plus-comments model |
| Scrumboy | AGPL-3.0 | 32% | 4 | 0 | 33 | SQLite only | No | No activity model at all |
| Mission Control | MIT | 30% | 5 | 1 | 34 | SQLite only | No | Agent control plane; agents can forge approvals |

Two things matter more than the ranking:

- **No candidate scores 3 on any anti-bloat or decision row.** The "present" counts are all partial.
- **Many of the points are not features.** In the candidates near 50%, a fifth to a third of the points come from rows scoring 1. A 1 means "an extension could build this", which is work still to do.

**Acceptance scenario.** Counting steps that pass natively or by configuration, Paperclip covers 10 of the 12 and Windshift 7. No other candidate covers more than 4.

- Paperclip comes closest on S1 to S4, but only for agents it launches itself. S1 (race) passes. S3 (expiry) works through a reaper that watches its own runs, not a lease. S2 is partial: a new run takes over silently once the old one ends. S4 is also partial: its snapshot lacks decisions, evidence and a hand-off entry.
- No candidate passes S7 (a write containing a local path is refused) natively or by configuration.
- S8 (current state on one screen) holds natively for 8 candidates, and by convention for 5 more, by keeping the issue description current.
- Going by documentation, most candidates should meet S9 (install in under ten minutes), but none was installed or timed.

### Candidate notes

- **Paperclip.** The closest model by a wide margin:
  - an atomic claim on an issue, where the loser is refused;
  - idempotent issue creation;
  - documents that refuse a write based on an old revision;
  - question and confirmation threads with a "human only" answer policy;
  - a "/decisions" desk with inline answers, free text, project and severity filters, keyboard use, bundles and saved queues; this is the nearest existing thing to the owner's decision board;
  - a compact hand-off endpoint;
  - a pipeline subsystem with configurable stages, human-only exits, leases and versioned cases.

  But it is an orchestrator:
  - claims are bound to agent runs it launches;
  - its core issues have a fixed set of seven statuses and one assignee;
  - it rewrites secrets silently instead of refusing them;
  - its plugins run as separate programs that hear about a write only after it is saved.

  Telemetry is on by default, and the default install mode treats any local caller without a token as a human administrator.
- **OneDev 16.** A code forge with the best configurable issue workflow among the forges:
  - custom states and fields;
  - role-gated transitions and fields, enforced in its API;
  - configurable link types;
  - per-user "new since your last visit" marking;
  - code-review findings that record a reason and the commits they were resolved against.

  Against it:
  - every build bundles a proprietary module that the free edition needs at runtime;
  - the default database is a demonstration-grade embedded HSQLDB;
  - it removed its MCP mode in May 2026;
  - it has no version checks, idempotent creates or change feed;
  - one maintainer wrote about 94% of last year's commits.
- **Request Tracker 6.** The strongest workflow core: lifecycles per queue, with rights enforced in the data model, a full transaction history, and a good query language. Its "My Approvals" page answers many approvals in one submission, which is the batching the decision queue needs, but only as approve or deny. The agent layer is missing entirely. The API is weak: no idempotent creates, no feed, and it can report success even when part of an update failed. The stack is Perl, with about 170 CPAN dependencies.
- **OpenProject.** The free edition refuses a work-package write based on an out-of-date copy. It also has workflows per role and type, boards, signed webhooks and an OpenAPI spec. The MCP server, single sign-on and automations are paid. Statuses, types, workflows and custom fields are shared by the whole server. By default, edits made within five minutes merge into one history entry (this can be set to zero). The transition check can be bypassed by changing the type in the same write.
- **Redmine 7.** Of all the candidates, its plugins can refuse a write on the most paths, by patching core model validations, though some internal bulk updates bypass that. It has per-role workflows with required and read-only fields per status. But:
  - its API silently drops fields the caller may not set, and still reports success;
  - its API never tells clients a record's version, so they cannot detect a conflicting edit;
  - each user has one unscoped API key;
  - statuses and workflows are global.
- **Windshift.** One Go binary on SQLite or PostgreSQL, with:
  - workflow validators and approvals;
  - a change feed with a resumable cursor, plus server-sent events;
  - a JSON CLI that mints per-machine agent identities.

  It has no claims, version checks or idempotent creates on tickets. Agents inherit their owner's permissions. One maintainer writes about 20 commits a day, and it has not reached version 1.0.
- **Gitea / Forgejo.** Cheap and solid, with an official MCP server and bot accounts. But adopting it rebuilds the comment-stream protocol Baton replaces: one untyped, editable comment timeline, issues are only open or closed, and nothing can refuse a write.
- **Vikunja.** It has the best generic agent API, on a single binary:
  - an OpenAPI 3.1 spec, with standard machine-readable error bodies;
  - scoped, expiring tokens;
  - bot users;
  - a built-in MCP server.

  But updates are last-write-wins, and it has no change feed, no way to refuse a write, and no activity or decision model.
- **Lific.** Built for agents:
  - 31 MCP tools described in about 7,600 tokens;
  - per-harness bot identities;
  - waits on people;
  - a per-project briefing;
  - opt-in version checks inside the write transaction.

  It has no claims or assignees, bots carry their owner's full authority, statuses are a fixed list, and it is SQLite only. The codebase is six months old: about 67,000 lines of production Rust plus about 93,000 lines of tests.
- **Plane, Kaneo, Scrumboy, Mission Control and WeKan** score lower. In each, the agent-relevant features are paid, absent, or unsafe when agents write in parallel. Details are in [scorecards.md](scorecards.md).

None provides every identity layer on every write:

- Paperclip records the agent and its run, but not the machine.
- OneDev 16 records a run's machine and token only for its own built-in AI users, and not on the resulting writes.

None offers tokens scoped per workspace and per machine with a record of where they were last used.

## Licence, hosting cost and agent API quality

How to read the columns:

- **Monthly cost:** one budget virtual server sized to the project's stated minimum, at list prices, excluding backups. These are estimates; nothing was measured.
- **API rating:** the evaluating agent's overall judgement of the agent-facing API, without a fixed rubric. The four columns after it are the facts behind it.
- **Refuses stale writes:** whether the API refuses an update based on an out-of-date copy.
- **Feed:** a way to receive changes without polling everything.

| Candidate | Licence and edition split | Needs to run | Monthly cost (est.) | Outbound calls by default | API rating (1 to 5) | Refuses stale writes | Idempotent creates | Feed | MCP |
|---|---|---|---|---|---|---|---|---|---|
| Paperclip | MIT; hosted cloud only | Node; embedded PostgreSQL | $10–25 | **Telemetry on** | 3 | Documents and the issue claim only | Issues | WebSocket, no replay | Yes, a subset |
| OneDev 16 | MIT core; bundled proprietary module | Java; PostgreSQL recommended | $15–40 | Update-check image | 2 | No | No | No (webhooks, one attempt) | No (removed 2026) |
| Request Tracker 6 | GPL-2.0; no gating | Perl, a database, a web server, cron | $15–40 | None found | 2.5 | Opt-in, with a race | No | No (poll only) | Community only |
| OpenProject | GPL-3.0; paid edition unlocks MCP, SSO, automations | PostgreSQL, memcached, workers | $15–50 | Update badge | 3 | Work packages, without returning the current version | No | No | Paid only |
| Windshift | AGPL-3.0; Pro plugins by licence key | One binary, SQLite | $6–24 | None found | 3 | No | No | Cursor feed and SSE | Yes |
| Redmine 7 | GPL-2.0; paid plugins exist | Ruby, a database, a job backend | $6–25 | None | 2 | Issues only, with no detail in the refusal | No | No (Atom feeds, polling) | Community only |
| Gitea | MIT; separate paid Enterprise | One binary, SQLite | $5–12 | Update check | 3 | Issue body only | No | No | Official |
| Vikunja | AGPL-3.0; Pro features by licence key | One binary, SQLite | $5–12 | None | 3 | No | No | No | Built in |
| WeKan | MIT | App plus FerretDB on SQLite | $8–25 | FerretDB image checks for releases on each start | 2 | No | No | No | No |
| Lific | Apache-2.0 | One binary, SQLite | $4–6 | Web UI loads web fonts from a third-party host | 3 | Opt-in | No | Cursor polling | Built in |
| Plane | AGPL-3.0; workflows and types closed source | About 13 containers | $9–50 | **Telemetry on** | 2 | No | Racy | No | Official |
| Kaneo | MIT | PostgreSQL, an S3 store | $6–24 | None | 2 | No | No | Change notices only | Built in |
| Scrumboy | AGPL-3.0; contributor agreement allows relicensing | One binary, SQLite | $5–6 | None | 2 | No | No | Cookie-only SSE | Built in |
| Mission Control | MIT | One Node process, SQLite | $10–25 | Release check on every UI load | 2 | No | No | SSE, no replay | Yes, a subset |

## Why adopting and extending does not work here

The evaluators' sketches converged on three shapes. Each fails for a different reason.

1. **An in-process plugin** (Redmine; OneDev, partially; OpenProject or RT by patching internals). This is the only shape that can enforce Baton's rules on almost every write. But the plugin would contain nearly all of Baton:
   - sessions and machines;
   - leases;
   - typed entries;
   - decisions, waits and summaries;
   - idempotency;
   - the lint;
   - feed and snapshot endpoints;
   - its own UI views.

   On top of that, it must work around host behaviour: silently dropped fields, editable history, global workflows and single assignees. Such plugins break at each major host release.
2. **A gateway in front of the API** (Plane, Kaneo, Gitea, WeKan, Windshift, Vikunja, Scrumboy, Mission Control). The gateway owns Baton's state and mirrors a subset into the tracker. Agents are confined to the gateway, so it can enforce rules about agents: identity, leases, idempotent creates, and refusing human-only actions. Humans keep using the tracker's UI, so the gateway still cannot:
   - make version checks or work-in-progress limits safe against races with human edits;
   - lint writes that do not pass through it;
   - show decisions, waits or summaries in the tracker's UI.

   In practice, this is a new build with someone else's board in front of it.
3. **A fork** (Paperclip, Lific, Windshift and others). This is assessed separately below. A fork you own outright is a different proposition from extending a project you keep upgrading.

## Fork as a starting point

Here a fork means Baton takes a codebase outright: it does not track upstream, removes what conflicts, and grows Baton from what is left.

The four codebases were picked because each is closest in a different way:

- **Paperclip:** most features.
- **Windshift:** workflow and change feed on SQLite or PostgreSQL.
- **Lific:** the most agent-native.
- **Vikunja:** the cleanest agent API on SQLite and PostgreSQL.

Each assessment read the source and was checked by its own verifier. The percentages are judgements, not measurements; where the verifier disagreed, both views are shown.

| Codebase | Forking makes Baton | Stack | Size of what you inherit | Tests | One service layer under HTTP, MCP and CLI? | Kept / adapted / removed | Effort vs a fresh build | Verdict |
|---|---|---|---|---|---|---|---|---|
| Vikunja | AGPL-3.0-or-later; every inherited file keeps a header naming Vikunja | Go (Echo, Huma, xorm) and Vue 3 | About 111k lines of hand-written Go, plus about 62k lines of Vue and TypeScript | Extensive: about 1,400 Go test functions in about 93k lines; SQLite and PostgreSQL both run in CI | Mostly. One OpenAPI 3.1 v2 API; the MCP server replays calls through the same HTTP stack; the JSON CLI uses the API | 25% / 30% / 45% | Somewhat less (assessor); about the same (verifier) | Viable |
| Lific | Any licence; Apache-2.0 notices kept | Rust (axum, rusqlite) and Svelte | About 67k lines of production Rust (plus about 93k lines of tests), about 54k UI lines | Extensive: about 2,800 test functions | No. Core rules sit in a shared query layer, but REST, MCP and the CLI each run their own transactions and authorisation | 20% kept (assessor) or 0–5% (verifier) / 30% / 50% | About the same | Weak |
| Windshift | AGPL-3.0; its tests sit in a separate repository under their own licence | Go (standard library HTTP) and Svelte | About 950k lines in total | About 1,300 test files in the separate repository; almost none in the main one | Partly. Item writes share domain services, but authorisation and audit are duplicated across four API surfaces | 15% / 25% / 60% | More | Weak |
| Paperclip | Any licence; MIT notice kept | TypeScript (Express, Drizzle, PostgreSQL only) and React | About 1.3 million non-test lines | Extensive: about 2,700 test files | Partly. MCP and CLI are thin REST clients, but the issue route file alone is about 19k lines | 2% / 6% / 92% | More | Not a starting point |

**What the four have in common.** Baton's core is absent in all four, so it is new work whichever way Baton starts:

- the anti-bloat and decision model;
- session-held leases;
- version checks on every object;
- idempotent creates;
- layered identity;
- human-only authority;
- the rejecting lint.

A fork saves the generic tracker. The assessors put that at roughly 30% to 40% of a fresh build, before counting the cost of removing and reworking what conflicts.

**Vikunja is the only viable starting point.** What makes it attractive:

- one OpenAPI contract that feeds a generated client, the MCP server and the agent CLI;
- bot users owned by humans, with scoped, expiring tokens;
- SQLite and PostgreSQL parity tested in CI;
- dump and restore;
- a large test suite.

What it costs:

- **Licence.** Baton becomes AGPL-3.0-or-later.
- **Inherited notices.** Every inherited source file keeps a header naming Vikunja, and AGPL requires those notices to stay intact. Whether that is acceptable depends on decision 3 below.
- **The data model.** Its to-do model has to be reworked at the centre of a 30k-line models package: state is the bucket a task sits in on each view, plus a "done" flag; labels are global per user; comments are editable.
- **Removal.** About 45% of the code is removed or rewritten: the v1 API, CalDAV, importers, licence-key code, the to-do state model, comments, and most to-do views. That includes its Kanban board, which the assessment marks for rewrite.
- **Ownership.** Baton would inherit about 110,000 lines of Go written almost entirely by one person (about 96% of recent human commits), and would have to port upstream security fixes by hand.

The assessor estimated a marginal saving of about 10% to 20%. It said the saving drops to nothing if the team is not fluent in Go and Vue, or if most of the UI is rewritten for the summary-first ticket view and the decision queue. The verifier found errors in both directions that roughly cancel:

- **More ready than assessed:**
  - the frontend already uses the v2 client;
  - adding version checks touches 19 update methods, not about 40.
- **Less ready than assessed:**
  - webhooks need adapting rather than keeping;
  - the server does not sanitise stored rich text;
  - dump and restore need adapting.

The verifier judged "about the same" at least as defensible, with low confidence. Either way, the saving falls in the generic parts of Phase 2's slices 1, 4 and 5 (accounts and tokens; attachments; MCP, CLI, webhooks and export). It does not touch the core of slices 2 and 3.

**Conclusion.** A fresh build stays the recommendation. Forking Vikunja is worth choosing only if all of these hold:

- the owner accepts the AGPL licence;
- inherited notices are acceptable under decision 3;
- the team is fluent in Go and Vue.

## Backend frameworks a build could sit on

Ten were assessed: PocketBase, TrailBase, Grist, Supabase (self-hosted), Appwrite, Strapi Community Edition, Hasura v2, Parse Server, Baserow and Teable.

**None beats a mainstream web framework with an ORM.**

- **Strapi CE** is the only one that meets the database requirement and can refuse a write in-process. Its content-management document model fights tracker semantics, and it has no realtime updates, no version checks, no stable OpenAPI spec, and its audit log is paid.
- **PocketBase** has no PostgreSQL support and is still before version 1.0.
- **TrailBase** is alpha, and its PostgreSQL support is experimental.
- **The rest** have no SQLite, need several services, or cannot refuse a write in-process.

A framework would save generic plumbing: logins, file storage, an admin UI and realtime transport. Each of those is a library choice in a mainstream framework. What Baton is actually made of must be written by hand on any of them:

- leases;
- version checks;
- idempotency;
- human-only rules;
- the lint;
- layered identity;
- the audit log;
- one operation contract shared by HTTP, the CLI and MCP.

## Patterns worth borrowing

These are ideas to reuse in Baton's own design, with where each was observed. Reusing code needs a licence check:

- **MIT or Apache-2.0 code** (Paperclip, Lific, Gitea, Kaneo, WeKan) can be reused with attribution.
- **GPL or AGPL code** (RT, Redmine, OpenProject, Forgejo, Windshift, Vikunja, Plane, Scrumboy) can be copied only if Baton takes a compatible copyleft licence. Under the recommended licence, those projects provide ideas only.

The patterns:

- **Atomic claim.** Paperclip's issue checkout is a single conditional update, and the loser is refused. Its pipeline leases add a lease length, renewal and a `lease_expired` record. But pipeline claims are not atomic, and leases belong to the agent rather than the session, so take the lease fields, not the claim code.
- **Refusing out-of-date writes.**
  - Paperclip's documents take the revision the writer read, and refuse with the current revision if it is stale. Two simultaneous writes from the same revision probably fail with a server error rather than a clean refusal, so Baton must handle that case.
  - OpenProject refuses stale work-package writes, but does not return the current version.
  - Lific checks its version inside the write transaction.
- **Idempotent create.** Paperclip's MCP receipts store a request id and a hash of the arguments, and refuse reuse of the id with different arguments. Avoid its issue-create keys: they store no request hash, so a replay with different content silently returns the first issue.
- **Bounded resume snapshot:** Paperclip's `heartbeat-context` endpoint and Lific's 6,000-character briefing.
- **Questions with an answer policy:** Paperclip's thread interactions, whose answer policy can be anyone, anyone but the asker, or humans only. They are the nearest thing to D11 and D12.
- **Decision desk and batch answering:** Paperclip's "/decisions" desk (filters, keyboard use, bundles, saved queues) and RT's "My Approvals" page (one submission for many answers) together cover most of G8.
- **Change feed:** Windshift's cursor feed (`/items/changes`) is filled by database triggers, with server-sent events on top.
- **Per-machine agent identity:** Windshift's `ws` CLI mints an agent identity for each machine. OneDev keeps a per-run record (machine and token) for its own AI users.
- **Transition rights enforced in the data model:** RT lifecycles, and Redmine's per-role required and read-only fields per status.
- **Agent-facing API hygiene:**
  - Vikunja: one OpenAPI 3.1 contract feeding a generated client, MCP and CLI; standard machine-readable error bodies (RFC 9457); scoped, expiring tokens.
  - Lific: compact MCP tools, "did you mean" errors, and instructions sent when an MCP session starts.
- **Tamper evidence:** WeKan's hash-chained history.
- **Read-only fields enforced in the storage driver:** WeKan.
- **Bot accounts that cannot log in to the web UI:** Gitea and Windshift.
- **From excluded tools:** beads' ready-work queue and typed dependency links (including "supersedes"), and Backlog.md's decisions stored with the task.

## Excluded projects

These projects were found in discovery but not shortlisted. Facts were checked on 2026-10-08. MCP adapters for shortlisted tools are not listed separately.

| Reason | Projects |
|---|---|
| Licence is not OSI open source, or changed away from it | PLANKA (v2, 2025), Multica, Taskosaur (BUSL), agent-kanban (FSL), Agor (BUSL), Task Master (Commons Clause), MCP Agent Mail and beads_rust (MIT with a rider excluding named parties), Directus (2026), NocoDB (2026), NocoBase, Convex (FSL), Budibase (paid packages under BUSL), Eigenfocus, TaskTrove |
| No longer public, abandoned, or winding down | Tuleap Community Edition (no longer public as of 2026), Focalboard, Kanboard (maintenance mode), classic Taiga (effort moved to Tenzu, which is not yet an issue tracker), Trac, Bugzilla, Pagure (being retired), Tegon, Taskcafe, Restyaboard, TaskBoard, Nullboard, Vibe Kanban (sunset 2026), Trudesk, Peppermint, Helpy, OpenSupports, Faveo, undb, Shrimp Task Manager, Archon (pivoted), OTRS Community Edition |
| Too heavy, wrong database, too small, or no usable API | Huly (CockroachDB, Elasticsearch, Redpanda; no public HTTP API), GitLab CE (16 GB baseline; key tracker features paid), Phorge (MySQL only), Apache Allura (MongoDB and Solr), SourceHut todo, APITable, It's a Plan (telemetry on by default; several services), Leantime (agent access through paid plugins), Worklenz, ZenTao, ProjeQtOr, Collattice (one contributor), LokalBoards (MySQL only), osTicket, FreeScout, Libredesk, UVdesk, Chatwoot |
| Same class as a shortlisted candidate that represents it | MantisBT (Redmine); Zammad, Znuny, OTOBO, GLPI, iTop and Frappe Helpdesk (RT); Kan and 4ga Boards (Kaneo); Gogs (Gitea) |
| Not a multi-user server, or not a tracker | beads, Backlog.md, Trekker, ticket, Beans, Flux, kanban-mcp, kanban-pro, rhizome-mcp, Hermes Agent Kanban, Kanban by Cline, Agent Board, agent-kanban-board, agent-kanban, Gas Town, CCPM, Symphony, Aperant, Zagrosi, AgentRQ (needs an external sign-in provider), Agent-Kanban, kanban-agent-mcp, agentic-kanban (no licence), ai-crew-sync, agent-sync, Tasks.md, Kanri, tududi, Nextcloud Deck, Mattermost Boards, Operately, git-bug, Radicle, Tangled, Fossil, GitBucket, Harness, Kallithea, Kuzzle, Instant, Nhost |
| Not self-hostable | Hosted SaaS trackers, including the hosted code-host issue trackers the current protocol runs on |

## Decisions for the owner

1. **Build, adopt, or fork?**
   - *Recommended: build Baton new on a mainstream framework*, borrowing the patterns above. Phase 1 would then design it.
   - Adopting outright is not viable. No candidate passes the lint step, and the best adopt-and-extend base, Redmine or OpenProject with an in-process plugin, means writing most of Baton as a 10,000-to-20,000-line plugin on top of global workflows.
   - The credible alternative is forking Vikunja. It saves some generic plumbing, in exchange for the AGPL licence, inherited Vikunja notices, and reworking its to-do model.

   **Outcome (2026-10-09):** build new.
2. **Baton's own licence.** There are two real options:
   - **Apache-2.0 (permissive).** Anyone can modify and run Baton without having to publish their changes. MIT and Apache code can be reused with attribution. GPL and AGPL projects provide ideas only.
   - **AGPL-3.0-or-later (copyleft).** Anyone who runs a modified Baton for others over a network must offer them its source. AGPL code, such as Vikunja's or Windshift's, can also be reused. The Vikunja fork requires this licence.

   *Recommended: Apache-2.0.* Baton is meant to be self-hosted and adapted by different organisations, and the recommended build needs no GPL or AGPL code.

   **Outcome (2026-10-09):** with a new build, the choice narrows to two permissive licences, MIT or Apache-2.0. It will be decided before the first code is committed in Phase 2. It does not affect the design.
3. **What does the "no product names" rule cover?** The brief says no product, company or repository name may appear anywhere in the code, docs or seed data apart from Baton's own. Two things touch that rule:
   - These evaluation documents name the tools they compared. The appendix also names hosting providers and code hosts as evidence sources.
   - Reusing any third-party code means keeping its copyright notice. For MIT or Apache code, that notice can live in a single notices file. For the Vikunja fork, it sits in every inherited file.

   *Recommended:* read the rule as being about the projects and organisations Baton hosts. Allow third-party names in these Phase 0 documents and in one notices file, but keep them out of the code itself, which rules out the Vikunja fork. If the rule is meant literally, these two files move out of the repository before anything is pushed. Nothing has been pushed; there is no remote.

   **Outcome (2026-10-09), clarified by the owner:** the rule is narrower than its wording.
   - Baton's code, docs, defaults, seed data and examples must not mention the specific products and projects whose work led to Baton.
   - It is not a general ban on product names. Naming third-party tools, as these documents do, is fine.
   - Baton must never restrict product or project names in its UI, its APIs or the data people and agents write. The redaction lint targets local paths, user names, email addresses and tokens. It blocks a name only if a workspace adds a rule for it.
4. **Any language the team must, or must not, maintain?** This also decides whether the Vikunja fork saves anything: its assessor says the saving disappears if the team is not fluent in Go and Vue. *Recommended: no constraint now.* Phase 1 proposes a boring stack with its trade-offs.

   **Outcome (2026-10-09):** no constraint.
