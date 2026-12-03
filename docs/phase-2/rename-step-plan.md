# Rename step build plan

> **Amended for R113 (2026-10-16).** The owner's answer to BAT-D7 ([R113](coordinator-rulings-2026-10-13.md)) is binding: clean everywhere. Neither "machine" nor "principal" stays anywhere, the database included, except in the one-off tool that converts our data and its tests. The migrations are edited in place, and the tool converts what exists once. So this amendment:
> - **strikes** the explicit-migration mechanism (old 3.1), migration 07100 and its record (old 3.2 and 3.3), the newer-database refusal, restore running 07100 (R109g #26), the actor mapped at the edge (old 3.5), and the kept actor key, credential kind and configuration keys (PS-04, old rulings 5 and 6), with every test, guard and ruling that served only them;
> - **adds** the size, counted first (2.0a), one word per concept (2.0b), every storage name (2.11), the tool (3.2, 3.9), the schema edited in place and the release guard (3.6, 3.7), the equivalence proof (3.8), and the floor kept byte for byte (section 11).
>
> **R114 applies too** (the owner's standing instruction of the same day): everything that describes Baton today is written as if it had always been so, with no "was", "formerly" or "renamed from" (R114a); the design's *Changes since approval* is folded into its body and removed (R114b); the tool and its tests are deleted from the tree in the commit that records the owner's cutover, and the name scans that stay name no word (R114c); the work records under `docs/phase-2/` keep their history (R114d). This plan is such a record, so it says what changed.
>
> **Sections changed:** the summary, status and inputs; *For the owner*; 1; 2 (2.0a and 2.0b new; 2.1 to 2.6 and 2.8 to 2.10 extended; 2.7 stands; the exclusions and the count rewritten; 2.11 new); 3 (3.1, 3.3 and 3.5 struck; 3.2 rewritten for the tool; 3.4 amended; 3.6 to 3.9 new); 4; 5 (5.1 and 5.2 rewritten, 5.3 amended); 6 (a note and one line); 7; 8; 9 (rulings renumbered, with a table of the 46 findings under R113); 10; 11 (new); the footers. Each changed section opens with an **R113** note. What R113 removes is struck through, with one line saying why. Ruling numbers are section 9's new ones; the two reviews' *Disposition* sections use the old.
>
> **How the counts were taken.** With `rg`, `grep`, `jq` and `git`, at 9da91cf: fd7416b's code plus contract 1's fixture. `phase-2-build`'s polish commits change only `web/src`, by one occurrence of each word. Nothing was built or run.
>
> **Revised after the two R113 reviews (2026-10-16).** [Completeness](rename-step-review-r113-completeness.md) (RC2-01 to RC2-15) and [the tool and the cutover](rename-step-review-r113-tool.md) (RT2-01 to RT2-21): all 36 accepted, each checked against the code at 4a03976, nothing run. Each review's *Disposition* section says where this plan changed; those two use this plan's ruling numbers. In short:
> - **Two outward values the map missed:** the party `principal:<handle>` becomes `actor:<handle>`, and the wait kind `principal` becomes `actor`, which the tool also rewrites inside stored configs (F27, C7, P21, R8; ruling 28). Names the design defines for later slices get their words now (2.0b; ruling 29).
> - **The cutover is one detached script per stop,** making every comparison itself, with a defined restore and a point of no return (5.1; ruling 13). `convert` checks per-table digests before it commits; the schema comparison and the residue scan run at the cutover too (3.2, 3.9; ruling 30). `configdir` is atomic, under the directory's lock (5.2; ruling 31). Old-format data is inventoried before the tool goes (ruling 32).
> - **The proofs are tightened:** verify-first matches `check.Verifier` and checks proposal hashes before recomputing them (3.2 step 1); the shapes test covers every type and JSON column the tool changes (section 7); the regenerated oracle gets R112's independent check (section 8; ruling 33); the residue scan's allowlist is an exact table (section 4; ruling 14).
> - **Smaller:** stored response bodies follow the new schemas (R3; ruling 6); letter checks in demos and tests (T3, T5, T10); Playwright 98 and a Vitest case match by fingerprint (section 7); the tree scan's exception is four files (ruling 11); the converted fixtures' `meta` (section 4; ruling 34); counts, *host*, the system actor (2.0a, 2.0b).
>
> **Sections changed by this revision:** the header, status, 2.0a, 2.0b, 2.1, 2.3 to 2.6, 2.8 to 2.11, 3.2, 3.7 to 3.9, 4, 5, 7, 8, 9, 10 and 11. The proposals plan's edits of section 10 are made in the commit that follows this revision, and five later plans gain a footer line there (section 10).

**Summary.** The API, the command line, the pages, the code and the stored data all speak the owner's words, one word per concept: a **person** is a human account, an **agent** an AI identity, a **connection** where an agent runs, a **member** a person or an agent in a workspace with a role, an **actor** a field that can name a person or an agent, and an **operator** as today (R97, R98, R113a). **Permissions** are what a connection may do; the field stays `scopes`. Nothing is released, so the migrations are **edited in place** and a fresh install creates the clean schema directly. A **one-off tool**, `tools/oneoff/rename`, never built into the baton binary, converts what already exists, once: the owner's database, every fixture in `testdata`, and agents' configuration directories. It is deleted from the tree, with its tests, in the commit that records the owner's cutover (R114c). It verifies every chain before it touches one, rewrites the events, actor records and rows, recomputes the chains, renames the schema, and gives the same bytes on every run. Its acceptance test is that a converted database's schema equals a fresh install's, on both engines. The fixtures and an oracle written apart from the tool come first (R109a, R112). Three builders: the server; the oracle, then the clients, web and docs; the tool and the schema.

~~The summary before R113: migration 07100, explicit, applied only by `baton migrate`; two builders.~~ Struck by R113b: no rename migration exists.

- **Status:** proposed on 2026-10-15 under R109b; revised the same day after two reviews, [integrity](rename-step-review-integrity.md) (RS-I01 to RS-I25) and [completeness](rename-step-review-completeness.md) (RS-C01 to RS-C21). Each review's *Disposition* section says where this plan changed. Ruled by R111 and R112. **Amended on 2026-10-16 for R113.** Two adversarial reviews followed, one on completeness against the code (schema included) and one on the tool and the live cutover; **revised the same day** for their 36 findings. Next: the coordinator's advisor check, then the build (R113d).
- **Branch:** built on `rename-step`, from fd7416b (the polish batch's code). It merges onto `phase-2-build` only after the polish batch is confirmed, with one `check-all` on the merged tree (R111b, kept by R113c). The proposals step is built after it, against the new names (R109b).
- **Inputs:**
  - the [rulings of 2026-10-13](coordinator-rulings-2026-10-13.md): R95(a) as revised, R97, R98, R102, R103, R109 in full, R111, R112, **R113**, which reverses R98's "humans and operators stay `principal.*`", R103's and R109c's migration 07100 with R109g #26, and R111a's rulings 5 and 6 with PS-04's kept actor key, and **R114**, documents, APIs and data that say only what is true now;
  - the [proposals step plan](proposals-step-plan.md), which this plan is carved out of, and its [review](proposals-step-review.md): PS-01 to PS-13, PS-27 and PS-33 touch the rename;
  - the [rulings map](rulings-to-plans.md) (section 12, and conflicts 8, 10, 11, 12 and 26) and the [cross-plan review](plan-consistency-review.md);
  - [owner-sync](owner-sync.md), BAT-D4, BAT-D7 and the R109 entry;
  - the [polish results](ui-polish-results.md), for the UI words already changed and the two server items left here;
  - [rename-step-results.md](rename-step-results.md): contract 1, the fixture at 5d2272e and its oracle under the old scope, which section 4 regenerates;
  - the code at fd7416b.
- **Nothing was run** to write this plan. File and line references are read from source at fd7416b. Every statement about behaviour is **inferred, not run**. Two facts come from outside the repository: PostgreSQL's lock level for `DISABLE TRIGGER` was read in its `ALTER TABLE` documentation, and goose's handling of unknown applied versions in goose v3.28.0's source (`internal/gooseutil/resolve.go`). **R113's amendment** read the code at 9da91cf the same way. Three facts about the engines are stated from their documentation as known, not re-read for it: PostgreSQL names constraints `<table>_pkey` and `<table>_<column>_fkey` and keeps a constraint's name when its table or column is renamed; PostgreSQL treats `connection` as a non-reserved keyword; SQLite's `ALTER TABLE … RENAME` rewrites the stored SQL of the table and of every table whose foreign keys name it, and renames its automatic indexes. 3.8's test proves all three on both engines.

**For the owner, in plain words** (rewritten for R113). You asked us to go clean everywhere: "Didn't we agree to remove machine and principal earlier? And just edit our current database as needed to avoid having to keep migration layers". You were right, and the plan now does exactly that:
- **No trace of either word.** Not in the API, the command line, the pages, the database (its tables, columns, events and stored records), the configuration files, the code, the tests, or the docs that describe Baton today. People are *people*, agents are *agents*, where an agent runs is a *connection*, and a field that can name either is an *actor*. The old words stay in one place only, and only for a while: the one-off tool that converts our data, since it must name what it converts. It is deleted once your data is converted; git's history keeps it.
- **No migration layer.** The database's setup files are edited in place, so a fresh install is clean from the start. Our existing data is converted once by a separate tool that is never part of Baton. No code in Baton reads an old name, and nothing is kept for compatibility.
- **What keeps its letters.** Ids and tokens already issued, such as each agent's connection token, keep their letters, so nothing has to be enrolled again. New ones get new letters.
- **Baton stops twice, briefly.** First for under a minute, to copy your data for a full rehearsal on the copy while your server keeps serving. Then, once the rehearsal passes, for the cutover: a backup, the conversion and its checks, a minute or two. Each stop is one script that runs on its own, so Baton comes back even if the agent running it is cut off. The coordinator starts it, as you allowed on 16 October. If any check fails, the script puts your backup and the old server back and starts Baton, and the question waits for you with Baton running.
- **Once the new Baton is up, we fix forward.** Going back after that would lose what was written since the backup, so it would be your call.
- **The cutover comes right after the merge,** when you are at a screen. Until then, no newer Baton is installed for you, since it could not read your data before the conversion.
- **After the upgrade, reload every open Baton tab,** your phone's included. Agents end their sessions before it and start new ones after.

~~The text this replaced said that 07100 rewrote the history once, that the actor key, the credential kind and the configuration keys kept their stored names, and that the server refused to start while 07100 was pending.~~ Struck by R113: none of that holds.

## 1. Scope

> **R113:** the database, the stored actor key, the credential kind and the configuration keys move from the right-hand column to the left; `principal` is renamed everywhere rather than kept for people; Go identifiers, guard names, test names and comments are renamed too.

| In this step | Not in this step, and why |
|---|---|
| Operations and routes: agent `principal.*` becomes `agent.*`, people's `principal.*` becomes `person.*`, `machine.*` becomes `connection.*`, `provision.machine_add` becomes `provision.connection_add` (2.1) | `baton enroll`, `/v1/enroll`, `enrolment.*` and the words "enrolment request" (R98) |
| Event types, object types, payload keys and values, and every event's actor record (2.2, 2.3) | `scopes` as a field name (R98). The UI says *Permissions* |
| Stored rows, and every table, column, index and constraint named for either word (2.4, 2.11) | The letters inside ids and tokens already issued: `m_`, `p_`, `bt_m_` (R113a; 2.11) |
| The API's fields, parameters, schema names, problem codes and credential names, and the OpenAPI document (2.5, 2.6) | `kind: human` (2.0b, ruling 18) |
| `api.ProposableOperations`, the `operation` enum and the web's `PROPOSAL_ROUTES` (2.7) | User text: labels, roles, titles, bodies, reasons, handles, host labels and idempotency keys keep every byte (PS-03) |
| The CLI's operation table, help, errors and output, and its configuration files (2.8, 5.2) | The proposals step's features: `scope.request`, `access.request`, workspace proposals and grants |
| The Go client (2.8), the web (2.9), the soak, the demos, the README and the docs that describe Baton today (2.10) | Dated records in `docs/` and `spike/` (ruling 25) |
| Go identifiers, file names, guard names, test names and comments, in every package (R113a; 2.10, 2.11) | — |
| The migrations, edited in place, and the release guard lifted and re-armed (3.6, 3.7) | — |
| The one-off tool, which converts the owner's database, every fixture and agents' configuration directories (3.2, 3.9) | — |
| Two server items the polish batch left (section 6) | — |

- ~~Table, column, index and migration file names: internal storage (R98).~~ Struck by R113a: storage is renamed too.
- ~~The stored actor key `machine` (PS-04, R109c). The API shows it as `connection`.~~ Struck by R113: the record says `connection`.
- ~~`principal` wherever it can name a human (R98).~~ Struck by R113: `person`, `actor` or `member` instead (2.0b).
- ~~The id prefix `m_` and the token prefix `bt_m_`.~~ Amended by R113a: issued ones keep their letters; new ones get new letters.
- ~~The stored credential kind `machine_token` (ruling 5) and the CLI configuration file's keys (ruling 6), by default.~~ Struck by R113: both are renamed.
- ~~Go identifiers in `internal/api` only; Go identifiers inside packages, guard names, test names and comments not.~~ Struck by R113a: all of them.

**MCP tool names.** No MCP bridge exists yet (slice 5), so nothing is renamed here. The new names (`provision_connection_add`, "connection token") are the [rulings map](rulings-to-plans.md)'s recommendation for slice 5 (rows 172 and 204). Slice 5's plan still says "machine token" (`slice-5-plan.md:70`) and takes the new words at its contract, under R82's rule (RS-C20).

## 2. The name map

> **R113:** the map now covers `principal` in every sense and every storage name. It opens with the size (2.0a) and the vocabulary (2.0b). Rows added for R113 are numbered on from each table's last; rows R113 changes say so. The exclusions keep only the tool's directory and the dated records.

Every old name below was found by reading the code at fd7416b (`grep -i machine`, `principal`, `enrol`, `scopes` over `internal/`, `cmd/`, `web/src`, `web/e2e`, `tools/`, `scripts/`, `demo/`, `api/openapi.json` and the README), and again at 9da91cf for R113 over every tracked file. No `machine` or `principal` remains outside the exclusions at the end of 2.10; the tree scan (section 7) checks every tracked file. Rulings 1 to 27 (section 9) decide the rows marked with their number.

### 2.0a The size, counted first (R113d)

Counted at 9da91cf, case-insensitive, every occurrence; a word inside a longer name counts once. "Go" excludes `internal/store/migrations`. The fixtures are `internal/apitest/testdata`.

| Area | Files with either word | `principal` | `machine` |
|---|---|---|---|
| Go, non-test (`internal/`, `cmd/`) | 113 of 209 | 1,190 | 1,405 |
| Go tests | 86 of 139 | 589 | 1,141 |
| Migrations (SQL, Go and the release test) | 12 of 21 | 46 | 54 |
| Fixtures, the kept configuration directory and the oracle | 6 | 4,318 | 3,360 |
| `guardcases.txt` (7 files, 54 lines) and `web/ui-guardcases.txt` | 8 | 10 | 58 |
| `web/src` (of it, the generated `schema.d.ts`) | 46 of 201 | 277 (89) | 518 (234) |
| `web/e2e` | 21 of 78 | 42 | 174 |
| `tools/soak` | 6 | 42 | 118 |
| `scripts/` (the fixture script, the oracle, `check-all.sh`) | 3 | 72 | 207 |
| `demo/` | 4 | 29 | 94 |
| `api/openapi.json` (generated) | 1 | 113 | 331 |
| README | 1 | 4 | 51 |
| `docs/` | 53 | 844 | 2,037 |
| `spike/`, phase 0's own module | 24 | 202 | 195 |
| **All tracked files** | **386 of 843** | | |

In Go non-test code, `principal` is 474 CamelCase identifiers, about 177 SQL names inside strings and 238 words in comments; `machine` is 532 identifiers, about 63 SQL names and 559 comment words. The rest are strings and doc text. Distinct Go tokens: 44 with `principal`, 117 with `machine`. Distinct web tokens outside `schema.d.ts`: 50.

**What is named for either word:**

| What | `principal` | `machine` | Where |
|---|---|---|---|
| Operations | 5 | 9 | 2.1 |
| Route paths | 3 | 6 | 2.1 |
| Event types; object types | 3; 1 | 5; 1 | 2.2 |
| Payload keys | 2: `principal`, `principal_created` | 2: `machine`, `machines_revoked` | 2.3 |
| Actor record keys and values | the key `principal` | the key `machine`; the value `machine_token` | 2.3, P20 |
| Stored values | `principal_disabled`; operation and event names in rows | `machine_token`, `machine_revoked`, `machine_mismatch`; operation and event names in rows | 2.4 |
| OpenAPI schemas; property names | 11; 3 | 21; 6 | 2.5 |
| Problem codes | 0 | 1 | 2.6 |
| Tables | 1 | 1 | 2.11 |
| Columns | 9 | 8 | 2.11 |
| Indexes | 6 | 5 | 2.11 |
| PostgreSQL's generated constraint names | 14 in all: 2 primary keys, 12 foreign keys | | 2.11 |
| Triggers and functions | 0 | 0 | 2.11 |
| Id prefixes; token kinds | `p`; none | `m`; `m` (`bt_m_`) | 2.11 |
| Tracked file paths | 2 | 6 | 2.11 |
| Guard names; guard descriptions | 0; 54 between them: 52 of the 357 Go guards (identity 28, proposal 6, decision 5, auth 3, and 10 in six other packages) and 2 web guards (`ui_proposal_approver`, `ui_access_by_kind`) | 4 | 2.10 |
| Grammar values a client or a config sends | the party `principal:<handle>`; the wait kind `principal` | — | 2.0b, F27, C7 |
| Go test functions | 2 | 11 | 2.10 |
| Web test ids | 2 | 8 | 2.9 |

The schema's 2 tables, 17 columns and 11 indexes are small. The bulk is about 4,300 occurrences in 199 Go files and the fixtures' 7,700, which the tool converts.

### 2.0b One word per concept (R113a)

The six words, and no other invented:

| Word | Means | Used for |
|---|---|---|
| **person** | a human account, the UI's *People* | operations, routes, events, fields and schemas that can only ever name a human |
| **agent** | an AI identity | the same, for agents only |
| **connection** | where an agent runs | everything that said `machine` |
| **member** | a person or an agent in a workspace, with a role | the id key of `member.*` events, whose object type is already `member` |
| **actor** | a field that can name a person, an agent or the system (the first-start and sweep actor, `core/types.go:96`) | every other field, column and record that can name either, and the table that holds both |
| **operator** | as today | unchanged |

**The rule** (ruling 16). An event's own object is named for its object type: `person`, `agent`, `member`, `connection`, as `grant.used` already names its `agent`. Anything else that can name a person or an agent is an `actor`. Anything that can only be a human is a `person`. The payload key `member` names a membership's holder; it is not the access level `member`, which stays a value beside `admin`, `viewer` and `agent` (`api/workspace.go:62`, `:183`, `:219`).

**The physical computer is the *host*** (RC2-13): the field `host_label`, the flag `--host-label`, R97's "host label". Text that meant the computer says *host*; "clean virtual machines" and "a paused virtual machine" say *VMs* (`design.md:466`, `api-reference.md:995`, `:1003`).

**Every place `principal` appears today, and what it becomes:**

| Where | Today | Becomes | Why |
|---|---|---|---|
| Operations | `principal.create`, `.list`, `.get`, `.update`, `.reset_link` | `person.*` (all five); `agent.create`, `.list`, `.get`, `.update` | Ruling 3's split, named. A reset link is a password's, so people only |
| Routes | `/v1/principals…` | `/v1/people…`, `/v1/agents…` | The UI's *People*; "people" is the plural of "person" |
| Event types | `principal.created`, `.updated`, `.password_changed` | `person.*` or `agent.*` by the row's kind (R112c); `password_changed` is people's only | Each type names one kind (ruling 1) |
| Object type | `principal`, on those events and `setup.completed` | `person` or `agent`, by the row `object_id` names | As above; `setup.completed` makes the operator, a person |
| Payload key `$.principal` | in `person.*` and `agent.*` events | `person`, `agent` | The event's own object |
| | in `member.added`, `.updated`, `.removed` | `member` | The event's own object |
| | in `session.started`, `session.ended`, `credential.issued` | `actor` | A session's or a credential's holder is either kind |
| Payload key `$.principal_created` | `enrolment.approved` | `agent_created` | Only agents are made there (F6) |
| Value `principal_disabled` | `session.ended`'s `end_reason`, `credential.revoked`'s `reason`, `session.end_reason` | `actor_disabled` | Both `person.update` and `agent.update` disable |
| The actor record (`event.actor`, `api.Actor`) | key `principal` | key `id` | The record is the actor; its id sits beside `handle` and `kind` (ruling 17) |
| API fields | `principal` in `SignedIn`, `AuthSessionOut`, `MeUpdateOut`, `MePasswordChangeOut`, `PrincipalResetLinkOut` | `person` | Only a person signs in on the web, changes a password or gets a reset link |
| | `principal`, `principals` in `principal.*` answers | `person`, `people`; `agent`, `agents` for agents (F7) | By the operation |
| | `principal` (a handle) in `SessionView`, `SessionRow` | `actor` | Either kind |
| | `principals` in `who_can` and a wait's `owed_by` | `actors` | Either kind |
| | `principal_created` | `agent_created` | F6 |
| A party a client names | `principal:<handle>` in `decision.list`'s `waiting_on` | `actor:<handle>` | Either kind (F27; ruling 28) |
| A wait kind | `principal` in `workflow.WaitKinds`, which a config's `no_open_waits` may name | `actor` | A wait owed by a named person or agent (C7, P21, R8; ruling 28) |
| Schemas | `Principal*` (11) | `Person*`; `Agent*` (F16) where an agent is meant | By the operation |
| Problem codes | none | — | — |
| Fix, detail and doc texts | "principal", "agent principal" | *person*, *agent* or *actor*, by meaning | C4, C6, F18 |
| Tables | `principal` | `actor` | It holds people and agents (ruling 16) |
| Columns | `principal_id` in `credential`, `session`, `security_event`, `idempotency`, `membership`, `ticket_assignee`; `event.actor_principal_id`; `entry.author_principal_id` | `actor_id`; `event.actor_id`; `entry.author_id` | Either kind |
| | `machine.principal_id` | `connection.agent_id` | A connection's owner is always an agent |
| Indexes | `principal_handle`, `principal_grant`, `credential_principal`, `session_principal`, `membership_principal`, `ticket_assignee_principal` | `actor_handle`, `actor_grant`, `credential_actor`, `session_actor`, `membership_actor`, `ticket_assignee_actor` | Named for their table and column, as today |
| Constraints (PostgreSQL) | `principal_pkey`, `…_principal_id_fkey` | `actor_pkey`, `…_actor_id_fkey`, `connection_agent_id_fkey` | The names a fresh install generates (2.11) |
| Triggers | none | — | — |
| The chain hash's field names | `actor_principal_id` (and `actor_machine_id`) in `store.Event.HashFields` | `actor_id` (and `actor_connection_id`) | The hash names its fields by column (ruling 19) |
| Go identifiers | `core.Actor.PrincipalID`, `store.Event.ActorPrincipalID`, `identity`'s `principal` row type, `clock.PrincipalPrefix`, `principalBy…`, `bindPrincipal` and the rest: 44 distinct tokens | `ID`, `ActorID`, an actor row type, `clock.ActorPrefix`, and so on, by this table's meanings | R113a |
| CLI | `session show`'s `s.Principal`; "a principal's handle" | follows the API | — |
| Web | `me.principal`, `usePrincipals`, `keys.principals`, `PrincipalView` and the other types, test ids `principal-conflict` and `principal-link`, the form id `principal-form`, the route `/admin/principals` | `me.person`, `usePeople` and `useAgents`, `keys.people`, `PersonView`, `person-conflict`, `person-link`, `person-form`; the route goes (ruling 26) | W9 to W13 |
| Tests and guards | `TestPrincipalRules`, `TestDisablePrincipalEndsAccess`, the floor test's pinned lists, guard descriptions | renamed; the pinned lists restated by 2.1's map (section 11) | T12 |
| Fixtures | every table, row and event | converted by the tool (section 4) | — |
| Docs | the README, `design.md`, `api-reference.md` | rewritten in the new words, as if always so; the design's *Changes since approval* folded into its body and removed | They describe Baton today (ruling 25, R114a, R114b) |

**Written as if always so** (R114a). Code, comments, OpenAPI descriptions, CLI help and errors, UI text, problem details, and test and guard names and descriptions say nothing of the old words: no "was", "formerly" or "renamed from", and no note for a name that no longer exists. Old-to-new notes live only in this plan, the rulings, owner-sync and the results.

**`kind: human` stays** (ruling 18). It is a value, not one of the two words. It sits in user-written workflow configs (`answerable_by: ["human", …]`, `workflow.WritableByHuman`, the `any_human` party), so changing it would rewrite user text, which PS-03 forbids. It is also the kind in every actor record and in `actor_kind`, a hash field, beside `agent` and `system`, and `system` is no person. Names built on it stay too: `responsible_human`, `human_backed`, "the human-only floor".

**Names the design defines for later slices** (RC2-11; ruling 29). T11 rewrites the design and the API reference in the new words, and they already define names that later slices build. Each gets its word here, by the rule above, so the design and the later builds agree. The later plans take these names at their contracts (R82; section 10).

| Name in the design today | Built by | Becomes | Why |
|---|---|---|---|
| the party `principal:<handle>` in `ticket.list`'s `waiting_on` and `owed.list`'s `party` | 2c | `actor:<handle>` | As `decision.list`'s (ruling 28) |
| the wait kind `principal`, its `KindPrincipal`, and "principal and role waits" | 2c | `actor`, `KindActor`, "actor and role waits" | As C7 |
| `owed_by.principals` | 2c | `owed_by.actors` | F23 |
| `claim.principal_id`, `claim.machine_id` | slice 3 | `claim.actor_id`, `claim.connection_id` | As `session`'s columns |
| `api.Holder`'s `Principal` and `Machine` | slice 3 | `Actor` and `Connection` (JSON `actor`, `connection`) | A holder is either kind (it carries `Human`), as `SessionView` (F22) |
| the digest's `my_principal_claims` | slice 3 | `my_other_claims` | The caller's other sessions' claims; it names no kind |
| config `limits.principals`; guard `wip_principal` | slice 3 | `limits.agents`; `wip_agent` | Claim limits count agents only (slice 3's ruling 3) |
| rate limits "per principal, across machines", "per machine"; guard `rate_principal` | slice 3 | "per actor, across connections", "per connection"; `rate_actor` | People are rate-limited too |
| `watcher.principal_id`; `read_marker.principal_id` | slice 5; the design | `actor_id` | A person or an agent may watch or read |
| `/v1/principals/{handle}/oidc`, `principal.oidc_linked`, `.oidc_unlinked`; `principal` gains `oidc_issuer`, `oidc_subject` | slice 5 | `/v1/people/{handle}/oidc`, `person.oidc_linked`, `.oidc_unlinked`; `actor` gains them | Only a person signs in |
| "the machine token" for MCP | slice 5 | "the connection token" | C3 |
| `integration.principal_id`; `principal.integration_id` | GitHub | `integration.agent_id`; `actor.integration_id` | The integration acts as an agent (GitHub ruling 5) |

### 2.1 Operations and routes

> **R113:** people's `principal.*` becomes `person.*` (O14 to O18), so no operation or route keeps the word. Ruling 3's split stands, under the new name.

Registered in `internal/api/register.go`; handlers in `internal/identity/machine.go`, `principal.go` and `grant.go`.

| # | Old | New | Route, old → new |
|---|---|---|---|
| O1 | `principal.create` with `kind: agent` (register.go:117) | `agent.create` (proposable) | `POST /v1/principals` → `POST /v1/agents` |
| O2 | `principal.list` with `kind=agent` (:122) | `agent.list` | `GET /v1/principals?kind=agent` → `GET /v1/agents` |
| O3 | `principal.get` of an agent (:127) | `agent.get` | `GET /v1/principals/{handle}` → `GET /v1/agents/{handle}` |
| O4 | `principal.update` of an agent (:132) | `agent.update` (ruling 2) | `PATCH /v1/principals/{handle}` → `PATCH /v1/agents/{handle}` |
| O5 | `machine.add` (:206) | `connection.add` | `POST /v1/machines` → `POST /v1/agents/{handle}/connections` |
| O6 | `machine.list` (:212) | `connection.list` (ruling 4) | `GET /v1/machines` → `GET /v1/connections` |
| O7 | `machine.get` (:217) | `connection.get` | `GET /v1/machines/{id}` → `GET /v1/agents/{handle}/connections/{id}` |
| O8 | `machine.reissue_code` (:222) | `connection.reissue_code` | `…/machines/{id}/enrolment-code` → `…/agents/{handle}/connections/{id}/enrolment-code` |
| O9 | `machine.confirm` (:227) | `connection.confirm` | `…/machines/{id}/confirm` → `…/agents/{handle}/connections/{id}/confirm` |
| O10 | `machine.revoke` (:232) | `connection.revoke` | `…/machines/{id}/revoke` → `…/agents/{handle}/connections/{id}/revoke` |
| O11 | `machine.update` (:237) | `connection.update` | `PATCH /v1/machines/{id}` → `PATCH /v1/agents/{handle}/connections/{id}` |
| O12 | `machine.enroll` (:242) | `connection.enroll` | `POST /v1/enroll`, unchanged |
| O13 | `provision.machine_add` (:542) | `provision.connection_add` | `POST /v1/provision/machines` → `POST /v1/provision/connections` |
| O14 | `principal.create` of a person (:117) | `person.create` | `POST /v1/principals` → `POST /v1/people` |
| O15 | `principal.list` (:122) | `person.list` | `GET /v1/principals` → `GET /v1/people` |
| O16 | `principal.get` of a person (:127) | `person.get` | `GET /v1/principals/{handle}` → `GET /v1/people/{handle}` |
| O17 | `principal.update` of a person (:132) | `person.update` | `PATCH /v1/principals/{handle}` → `PATCH /v1/people/{handle}` |
| O18 | `principal.reset_link` (:138) | `person.reset_link` | `POST /v1/principals/{handle}/reset-link` → `POST /v1/people/{handle}/reset-link` |

**What moves with the routes.** (R113: what this list said of people's `principal.*` now holds of `person.*`.)
- **`person.*` is for people only** (ruling 3). `person.create` has no `kind` and is not proposable: only `agent.create` was ever proposable (`proposal/target.go:215`). `person.list` has no `kind` filter and lists no agent. `person.get` and `person.update` answer an agent's handle with the 404 an unknown handle gets, and the fix names `agent.get`.
- **Removing `kind` breaks human callers too** (RS-C06). `PrincipalCreateBody`, now `PersonCreateBody`, is a closed schema with `kind` required (`api/openapi.json`), so every caller that sends `"kind": "human"` is refused once it leaves. T3, T4, T5 and T8 list them by line. ~~A search for old routes finds none: `POST /v1/principals` stays valid for humans.~~ Struck by R113: it becomes `POST /v1/people`, so the old route's search finds these callers too.
- **`agent.*` keeps the access rules** `principal.*` has for agents today: create, an operator; list and get, an operator for every agent or an admin for the agents in its workspaces; update, an operator, on the web. `agent.update` changes `display_name` and `disabled`, as `principal.update` does for an agent today. `person.*` keeps the rules `principal.*` has for people.
- **Every refusal about an agent names `agent.*`** (RS-C07). The fixes that send an agent to `principal.create` or `principal.update` (`identity/machine.go:244`, `:248`; `grant.go:305`, `:329`) name `agent.create` and `agent.update`, and "Name an agent principal" (`machine.go:246`; `grant.go:325`, `:327`) becomes "Name an agent". A refusal about a person names `person.*`. C4 and C6 list them.
- **Server admin and the member dialog read both lists** (ruling 3, RS-C05). Server admin lists people with `person.list` and agents with `agent.list`, shows a whole row with `person.get` or `agent.get`, creates through `person.create` or `agent.create` from its *Kind* choice, issues reset links with `person.reset_link`, and disables and enables an agent with `agent.update` and a person with `person.update`. It is the only web page that disables an agent. The member dialog finds a typed handle's kind in `agent.list`. W7 lists the sites.
- **A connection's agent moves into the path.** `connection.add` drops `agent` from its body. The id-addressed operations refuse a `{handle}` that does not own `{id}` with the 404 an unknown id gets (guard `connection_handle`).
- **`connection.list` stays instance-wide** at `GET /v1/connections`, with its `workspace` and `responsible` filters and a new `agent` filter, because Team and the account page read every connection in one call (ruling 4).
- **`provision.connection_add` keeps `agent` in its body**, as `provision.member_add` does.
- **Names derived from an operation follow it** (RC2-12): the OpenAPI tag is the operation's prefix (`httpapi/huma.go:423`; today 8 operations are tagged `machine` and 5 `principal`), so the tags become `connection`, `person` and `agent`; and every registry `Reissue` hint names the new operations (`api/register.go:245`'s "machine.revoke then machine.add" becomes "connection.revoke then connection.add").

### 2.2 Event types and object types

> **R113:** people's events are renamed too (E10 to E13), so no stored type or object type keeps `principal`. E7 to E13 all decide the kind from the row `object_id` names (R112c). The new type `history.rewritten` is struck (ruling 20).

Written in `internal/identity/machine.go` (lines 313, 451, 566, 645, 816, 895), `grant.go:703`, `enrolment.go:1512`, `principal.go:69`, `account.go:161`, `:165`, `:581` and `:597`, `grant.go:810` and `enrolment.go:1478`.

| # | Old | New |
|---|---|---|
| E1 | `machine.added` | `connection.added` |
| E2 | `machine.confirmed` | `connection.confirmed` |
| E3 | `machine.updated` | `connection.updated` |
| E4 | `machine.enrolled` | `connection.enrolled` |
| E5 | `machine.revoked` | `connection.revoked` |
| E6 | `object_type` `machine` | `connection` |
| E7 | `principal.created` of a principal whose row says `kind = 'agent'` (ruling 1; R112c: the row, not the payload, so a redacted one is renamed too) | `agent.created` |
| E8 | `principal.updated` of a principal whose row says `kind = 'agent'` (ruling 1) | `agent.updated` |
| E9 | `object_type` `principal` on E7 and E8 (ruling 1) | `agent` |
| E10 | `principal.created` of a principal whose row says `kind = 'human'` (R113; R112c's rule) | `person.created` |
| E11 | `principal.updated` of a principal whose row says `kind = 'human'` | `person.updated` |
| E12 | `principal.password_changed`: people only, since an agent has no password | `person.password_changed` |
| E13 | `object_type` `principal` on E10 to E12 and on `setup.completed` (`account.go:161`) | `person` |

`setup.completed`, `member.*`, `session.*`, `credential.*`, `grant.*` and `enrolment.*` keep their types. ~~`principal.created` and `principal.updated` of humans and `principal.password_changed` keep their types. One new type, `history.rewritten`, records the rewrite (section 3.3).~~ Struck by R113: E10 to E12 rename them, and no record event is written (ruling 20).

**Every path that makes an agent writes `agent.created`, and every path that makes a person `person.created`** (ruling 1, RS-C04): `agent.create` (`identity/principal.go:69` today), `enrolment.approve` (`enrolment.go:1478`) and a grant's new agent (`grant.go:810`) for agents; `person.create` (`principal.go:69`) and `setup.complete` (`account.go:165`) for people. So the registry's `Events` lists change: `agent.create` declares `agent.created` and `proposal.approved`; `person.create` (`api/register.go:121` today) declares `person.created` and `credential.issued` and drops `proposal.approved`, since it is not proposable; `enrolment.approve` (`:471`) and `provision.member_add` (`:552`) list `agent.created`; `setup.complete` (`:89`) lists `person.created`; `person.update` (`:136`) and `me.update` (`:110`) list `person.updated`, and `agent.update` `agent.updated`; `me.password_change` (`:115`) and `password.link_accept` (`:147`) list `person.password_changed`. `TestActorEventsDeclared` (was `TestAgentEventsDeclared`) asserts that every operation that may make or change an agent declares `agent.*`, and a person `person.*`. The identity check that every principal row has its `principal.created` (`identity/check.go:22`) splits by kind: people need `person.created`, agents `agent.created`. ~~Since `principal.created` stays a valid name, no names scan can flag it.~~ Struck by R113: the tree scan flags it anywhere.

### 2.3 Payload keys and values

> **R113:** P13 to P20 are new: the `principal` keys of people's, members', sessions' and credentials' events, the stored credential kind, `principal_disabled`, and every event's actor record. "Not rewritten" loses the actor record and the credential kind. The column rule lets the tool change the actor record, and every event's hashes. The R113 review added P21, the wait kind inside a stored config (RC2-02).

Paths are absolute, from the payload's root. Nothing is renamed "at any depth" (PS-03). A config's labels, entry fields and decision options keep every byte.

| # | Path | Old → new | In events |
|---|---|---|---|
| P1 | `$.machine` | key → `$.connection` | `connection.added`, `.confirmed`, `.updated`, `.enrolled`, `.revoked`; `session.started` (`session.go:298`); `session.ended` (`rows.go:314`); `credential.issued` (`rows.go:364`); `enrolment.approved` (`enrolment.go:1543`); `grant.used` (`grant.go:712`); `proposal.collected` (`proposal/collect.go:32`) |
| P2 | `$.machines_revoked` | key → `$.connections_revoked` | `grant.revoked`, `grant.cascaded` (`grant.go:1138`) |
| P3 | `$.principal_created` | key → `$.agent_created` | `enrolment.approved` |
| P4 | `$.principal` | key → `$.agent` | `agent.created`, `agent.updated` (ruling 1) |
| P5 | `$.operation` | value `provision.machine_add` → `provision.connection_add` | `grant.used` |
| P6 | `$.end_reason` | value `machine_revoked` → `connection_revoked` | `session.ended` |
| P7 | `$.operation` | values `principal.create` → `agent.create`, `machine.add` → `connection.add`, `machine.update` → `connection.update`, `machine.revoke` → `connection.revoke` | `proposal.created`, `proposal.approved` |
| P8 | `$.result_type` | values as E1 to E5 and E7 | `proposal.approved` (`proposal/hook.go:42`) |
| P9 | `$.params` | gains `handle`: the agent of the connection (`connection.update`, `.revoke`) or `body.agent` (`connection.add`) | `proposal.created` |
| P10 | `$.body` | `connection.add` drops `agent`; `agent.create` drops `kind` | `proposal.created` |
| P11 | `$.body_hash` | recomputed: SHA-256 of canonical `{"params", "body"}`, as `core.ProposalHash` does (`core/proposal.go:130`) | `proposal.created` |
| P12 | `$.reason` | value `machine_revoked` → `connection_revoked` (RS-C01, RS-I08). `revokeCreds` writes the end reason there when a connection is revoked (`identity/machine.go:808`, `rows.go:407`); the slice 1 fixture holds two. Other reasons (`revoked`, `reissued`, `replaced`, `principal_disabled`) are untouched | `credential.revoked` |
| P13 | `$.principal` | key → `$.person` | `person.created`, `person.updated`, `person.password_changed` (`identity/account.go:545`, `:580`, `:598`) |
| P14 | `$.principal` | key → `$.member` | `member.added`, `member.updated`, `member.removed` (`identity/enrolment.go:1594`, `:1629`; `grant.go:1167`, `:1188`; `account.go:178`; `workspace/payload.go:32`, `:48`, `:58`) |
| P15 | `$.principal` | key → `$.actor` | `session.started` (`identity/session.go:295`, `account.go:51`), `session.ended` (`rows.go:312`), `credential.issued` (`rows.go:364`) |
| P16 | `$.kind` | value `machine_token` → `connection_token` (old ruling 5 struck) | `credential.issued`, `credential.revoked` |
| P17 | `$.started_with.credential` | value `machine_token` → `connection_token` (old ruling 5 struck) | `session.started` |
| P18 | `$.end_reason` | value `principal_disabled` → `actor_disabled` | `session.ended` |
| P19 | `$.reason` | value `principal_disabled` → `actor_disabled` (`identity/principal.go:331`) | `credential.revoked` |
| P20 | **The actor record**: the `actor` column, not the payload (`core/events.go:30`) | key `principal` → `id` (ruling 17); key `machine` → `connection`; the value `machine_token` of `credential` → `connection_token`. Every other key keeps every byte (PS-04 struck) | every event that holds them. In the four fixtures, 1,308 of 1,316 events hold `principal`, 811 hold `machine`, and none holds `machine_token` |
| P21 | `$.config.workflow.transitions[].guards.no_open_waits[]` in `config.changed`, and `$.body.config.workflow.transitions[].guards.no_open_waits[]` in `proposal.created` | an element whose whole value is `principal` → `actor` (ruling 28). Every other byte of the config is kept. The workspace module's check re-validates the stored config (`workspace/check.go:197`), so a kind the new code does not know would fail `audit verify` | `config.changed`, `proposal.created`. None in the four fixtures; a hand-built case (section 7) |

**Not rewritten:**
- ~~the actor JSON of any event (PS-04);~~ struck by R113: P20 rewrites it.
- ~~`$.kind` in `credential.issued` and `credential.revoked` (ruling 5);~~ struck by R113: P16.
- ~~`$.started_with.credential` in `session.started`, which holds the actor's credential kind (ruling 5)…~~ struck by R113: P17.
- the user text inside payloads: a connection's or grant's revoke `$.reason` (such as "Machine retired"), config labels and roles, ticket, entry and decision text (PS-03), every path of section 4's allowlist;
- every key and value of an event no row above matches;
- a redacted event's payload and `payload_hash` (PS-09, R112c; 3.2 step 3).

**Which columns the tool may change** (RS-I10, amended by R113). This rule is stated once here; the oracle, the tool's tests and the upgrade tests cite it:
- in a matched, unredacted event: `type`, `object_type`, `payload` and `payload_hash`;
- in a matched, redacted event: `type` and `object_type` only (PS-09);
- in every event whose actor record holds a P20 key or value, redacted or not: `actor`;
- in **every** event of every stream, from seq 1: `prev_hash` and `hash`, since the chain hash's own field names change (ruling 19);
- the four actor columns keep their values; only their names change (2.11);
- nothing else, in any event. A rewritten payload or actor record is exactly `canon.Marshal` of its new value.

~~In every event from the stream's first matched event on: `prev_hash` and `hash`.~~ Struck by R113: every event's hash changes, so no stream's head stays put.

**What the new code writes** (RS-I25). The tool's output and the new code's events have the same keys, so no type has two shapes. Every key written today stays; only the names in this map change:

| Event | Payload keys the new code writes | Written today by |
|---|---|---|
| `connection.added` | `connection`, `agent`, `host_label`, `workspaces`, `scopes`, `address_binding`, `responsible`; plus `grant` on a grant's use, `request` on an approved request | `identity/machine.go:313`, `grant.go:703`, `enrolment.go:1510` |
| `connection.confirmed` | `connection`, `responsible` | `machine.go:451` |
| `connection.updated` | `connection`, `scopes`, `was` (`scopes`); plus `sessions_ended` when sessions ended | `machine.go:540` to `:566` |
| `connection.enrolled` | `connection`, `install_id`, `host_label`; plus `request` from a request | `machine.go:625` to `:645` |
| `connection.revoked` | `connection`, `revoked`, `reason`, `workspaces_removed`; plus `sessions_ended` on a full revoke | `machine.go:816`, `:895` |
| `agent.created` | `agent`, `kind`, `handle`, `display_name`, `operator` (kept as written today: `kind` is always `agent`, `operator` always false) | `identity/account.go:544` (`principalPayload`) |
| `agent.updated` | `agent`, `handle`, `changes` | `account.go:580` |
| `person.created` | `person`, `kind`, `handle`, `display_name`, `operator` (`kind` is always `human`, as written today) | `account.go:544` |
| `person.updated` | `person`, `handle`, `changes` | `account.go:580` |
| `person.password_changed` | `person`, `handle`, `via` | `account.go:598` |
| `member.added` | `member`, `handle`, `kind`, `access`, `roles`; plus `grant`, `request` or the proposal stamp, as today | `workspace/payload.go:32`, `identity/enrolment.go:1594`, `account.go:178` |
| `member.updated`, `member.removed` | `member`, `handle`, and the rest as today | `workspace/payload.go:48`, `:58`; `grant.go:1167`, `:1188`; `enrolment.go:1629` |
| `session.started` | `session`, `kind`, `actor`, `started_with`, and the rest as today; `connection` on an agent run | `identity/session.go:295`, `account.go:51` |
| `session.ended` | `session`, `kind`, `actor`, `end_reason`; `connection` on an agent run | `rows.go:312` |
| `credential.issued` | `credential`, `kind`, `actor`, and the rest as today; `connection` for a connection token | `rows.go:364` |
| every event's actor record | `id`, `kind`, `handle`, `credential`, `credential_id`, `connection`, `host_label`, `session`, and the rest as today | `core.ActorJSON` (`core/events.go:30`) |

6.2's `confirm` is **not recorded** in `connection.added` or `.updated`. The server refuses a change unless `confirm` lists every power it adds, so the powers confirmed are always the ones `scopes` adds over `was.scopes`, and the event already says so. No key exists only after the conversion. `TestRenamedShapesMatchNewWrites` compares, for **every event type whose payload or actor record the tool changes** (renamed or not: `session.*`, `credential.*`, `member.*`, `enrolment.approved`, `grant.*`, `proposal.*` included) and each writer, a converted event's keys with those of one the new code writes, an approved write with an approved write (R112e's G8). It does the same for the JSON columns R1 and R3 rewrite (section 7; RT2-08).

### 2.4 Stored rows

> **R113:** R2 gains `principal_disabled`; R3 renames every operation, people's included, rewrites `response_body` (ruling 6), and stops on a failed lookup instead of keeping an old name; R5 moves into the tool; R6 and R7 are new. Every table, column and index named for either word is renamed as well (2.11). The R113 review gave R3 its per-schema table and its rule for `target` and removed properties (RC2-08, RT2-08), and added R8, the wait kind in stored configs (RC2-02).

Rows are not hash-chained. These hold a name the API returns, or a name another row or event must match. The tool changes only the values named here, and the names 2.11 lists. It never changes a row's `version`, `updated_at` or `updated_by` (RS-I11): a rename is not a change to the object, and `proposal.Replay` compares each whole row, `version` included, with its events (`proposal/check.go:298`).

| # | Table and column | Change |
|---|---|---|
| R1 | `proposal`: `operation`, `params`, `body`, `body_hash` | As P7, P9, P10 and P11, for every proposal in every state (PS-05) |
| R2 | `session.end_reason` | `machine_revoked` → `connection_revoked`, as P6; `principal_disabled` → `actor_disabled`, as P18 (`SessionView.end_reason` returns it) |
| R3 | `idempotency`: `op`, `target` and `response_body` | `op` is renamed as 2.1, with two rules, since a record keeps the path parameters (`target`, `core/execute.go:171`) and the body only as a hash (RS-C14):<ul><li>`principal.create` becomes `agent.create` when `response_body.principal.kind` is `agent` and `person.create` when it is `human`; if the body holds no kind, the principal row named by `response_body.principal.handle` decides;</li><li>`principal.update` becomes `agent.update` or `person.update` by the principal row named by `target.handle`;</li><li>every other old operation maps one to one (2.1).</li></ul>A lookup that finds nothing stops the tool with an error naming the record, since an old name may not stay (R113). `target` gains `handle`, the handle of the connection's agent, for the connection id operations (O7 to O11), as P9 adds it to a proposal's `params`, so a record's `target` is what the new code writes; every other `target` is kept (ruling 6; RT2-08). `response_body` is rewritten by **R3's schema table** below, walking the body along the old OpenAPI document's schema for the record's operation (the tool's frozen copy, 3.9), so no key is renamed at any depth and user text inside a body is never touched. `request_hash`, `key` and `event_seq` are left as recorded (PS-10, RS-I13). `replay` compares the request hash, which covers the old operation's name and path (`core/idempotency.go:71`, `:97`), so a renamed operation's record never replays and answers `422 idempotency_key_reused` with its rewritten `op`, `target` and answer; an unrenamed one's (such as `entry.append`) replays its rewritten body. ~~`target`, `request_hash` and `response_body` are left as recorded (ruling 11).~~ Struck by R113 for `response_body`, and by ruling 6 for the connection operations' `target` |
| R4 | `security_event`: `code`, and the code inside `bucket` | `machine_mismatch` → `connection_mismatch`, only in rows `WHERE code = 'machine_mismatch'` (RS-I18). The bucket key is `minute|who|address|code|rule` (`secevent/stream.go:69`), and `who` can hold a typed handle, so the tool replaces the key's exact suffix `|machine_mismatch|<rule_id>`, read from the row's `rule_id`, never a substring |
| R5 | `instance.min_client_version` | Raised to `0.2.0-dev` when it is empty or lower. The tool runs only on existing data, so it always applies; a fresh install's stays empty (PS-10, ruling 5) |
| R6 | The stored credential kind `machine_token`: `credential.kind`, `decision.raised_credential`, `decision_answer.credential`, `proposal.proposed_credential` | → `connection_token` (old ruling 5 struck). `decision_answer` is insert-only (06003's triggers), so the tool lifts and restores its update trigger as it does the event table's (3.2) |
| R7 | The partial index `credential_live_per_machine`, whose predicate is `kind IN ('machine_token', 'enrolment_code')` | Dropped and made again, after R6, as `credential_live_per_connection` with `'connection_token'` (2.11) |
| R8 | The wait kind inside stored configs: `workspace.config`, and the `config` of a `config.change` proposal's `body` | As P21: an element of `workflow.transitions[].guards.no_open_waits` whose whole value is `principal` becomes `actor`. `workspace.config` stays exactly `canon.Marshal` of its last `config.changed`'s `$.config`, which the workspace check compares (`workspace/check.go:191`). `check` prints how many configs name it (3.9), so the owner's count is known at the rehearsal; the four fixtures hold none (ruling 28) |

**R3's schema table** (RC2-08, RT2-08). How each old schema a stored answer can hold is rewritten. In the four fixtures, 59 records hold either word, from `principal.create` (21), `machine.add` (21), `enrolment.approve`, `machine.revoke` and `principal.update` (3 each), `provision.member_add` and `provision.machine_add` (2 each), and `grant.revoke`, `machine.update`, `machine.confirm` and `proposal.collect` (1 each).

| Old schema, wherever the walk meets it | Property or value, old → new |
|---|---|
| `PrincipalCreateOut`, `PrincipalGetOut`, `PrincipalUpdateOut` | `principal` → `person` or `agent`, by the operation R3 chose; inside it, `kind` is **dropped** (F8, F16) |
| `SignedIn`, `AuthSessionOut`, `MeUpdateOut`, `MePasswordChangeOut`, `PrincipalResetLinkOut` | `principal` → `person` (F19) |
| `Actor`, wherever it sits (`changed.by`, `raised.by`, an event in an answer) | `principal` → `id`; `machine` → `connection`; `credential`'s value `machine_token` → `connection_token` (F21, C3) |
| `SessionView`, `SessionRow` | `principal` → `actor`; `machine` → `connection`; `end_reason`'s values as R2 (F22, F1, C2, C5) |
| `Machine*Out`, `ProposalCollectOut`, `ProvisionMachineAddOut`, `EnrolmentApproveOut`, `EnrolmentStatusOut`, `EnrolmentRequestView`, `ProvisionMemberAddOut`, `GrantUse` | `machine` → `connection`; `machine_token` → `connection_token`; `agent_machines`, `agent_machines_count` → `agent_connections`, `agent_connections_count`; `principal_created` → `agent_created`; `GrantUse.operation`'s value `provision.machine_add` → `provision.connection_add` (F1 to F6, P5) |
| `GrantRevokeOut` | `machines_revoked` → `connections_revoked` (F5) |
| `MachineListOut`, `PrincipalListOut`, `WhoCan`, `OwedBy` | `machines` → `connections`; `principals` → `people`, `agents` or `actors` (F2, F7, F20, F23). Reads and refusals keep no record, so none is expected |

**A property the new schema removes is dropped** from the stored body: `kind` in people's and agents' answers. So a stored answer has exactly the shape the new code's answer for the same operation has, which `TestRenamedShapesMatchNewWrites` checks (section 7). A property this table does not name is kept byte for byte. If the walk meets a key or an enum value naming either word that this table does not map, the tool stops, naming the record and the path: a gap here is a plan gap (R90).


### 2.5 API fields, parameters and schema names

> **R113:** F8 names the person schemas; F17's pattern changes (F25); F19 to F26 are new, for every `principal` field and schema. The R113 review added F27, the party grammar (RC2-01), and settled `kind` for the agent schemas (F16).

| # | Old | New | Where |
|---|---|---|---|
| F1 | `machine` (a field) | `connection` | `MachineAddOut`, `…ConfirmOut`, `…EnrollOut`, `…GetOut`, `…ReissueCodeOut`, `…RevokeOut`, `…UpdateOut`, `ProposalCollectOut`, `ProvisionMachineAddOut`, `EnrolmentApproveOut`, `EnrolmentStatusOut`, `EnrolmentRequestView`, `GrantUse`, `SessionView` and `Actor` (`api/machine.go`, `enrolment.go:82`, `:178`, `:241`, `grant.go:129`, `proposal.go:211`, `common.go:127`) |
| F2 | `machines` | `connections` | `MachineListOut` |
| F3 | `machine_token` (a field) | `connection_token` | `MachineEnrollOut` (`api/machine.go:253`) |
| F4 | `agent_machines`, `agent_machines_count` | `agent_connections`, `agent_connections_count` | `EnrolmentRequestView` (`enrolment.go:155`) |
| F5 | `machines_revoked` | `connections_revoked` | `GrantRevokeOut` (`grant.go:159`) |
| F6 | `principal_created` | `agent_created` | `EnrolmentApproveOut`, `ProvisionMemberAddOut` (`grant.go:230`) |
| F7 | `principal`, `principals` in agent answers | `agent`, `agents` | the new `AgentCreateOut`, `AgentGetOut`, `AgentUpdateOut`, `AgentListOut` |
| F8 | `kind` | removed. Breaking for human callers as well, which must stop sending it (2.1, RS-C06) | `PersonCreateBody`, `PersonCreated`, `PersonView`, `PersonListIn`, which were `Principal*` (ruling 3; F24) |
| F9 | `agent` in `MachineAddBody` | removed: the path's `{handle}` | `api/machine.go:20` |
| F10 | query `machine` | `connection` | `SessionListIn` (`api/machine.go:360`) |
| F11 | — | query `agent` | `connection.list` (ruling 4) |
| F12 | — | path `{handle}` | O5, O7 to O11 |
| F13 | — | body `confirm` | `connection.add`, `connection.update` (section 6.2) |
| F14 | — | `invitation`, `invitation_expires_at` | `PersonView` (section 6.1) |
| F15 | Schema names `Machine*` (19) and `ProvisionMachineAdd*` (2) | `Connection*`, `ProvisionConnectionAdd*` | `internal/api`; the OpenAPI components and `schema.d.ts` follow |
| F16 | Agent use of `Principal*` schemas | `AgentCreateBody`, `AgentCreateOut`, `AgentCreated`, `AgentView`, `AgentListIn`, `AgentListOut`, `AgentGetOut`, `AgentUpdateBody`, `AgentUpdateOut`, `AgentUpdated`. None carries `kind`, as F8 for people: each operation names one kind (ruling 3; RC2-08) | `internal/api/identity.go` |
| F17 | `PatternMachineID` | `PatternConnectionID`; the pattern `^m_…` is unchanged | `api/common.go:23` |
| F18 | Every `doc:` string, summary, description, `enum` and `example` that says *machine*, and every one that says *agent principal* | *connection*, or *host* where it means the computer (2.0b); *agent* | `internal/api`, `httpapi/huma.go:352` and `:368`, `workflow/config.go:57`, `workflow/floor.go:164`; `GrantUse.Operation`'s enum `provision.machine_add` (`api/grant.go:126`); the example "Machine retired" (`api/machine.go:187`); "agent principal" at `api/grant.go:32`, `:133`, `:220` and `register.go:118` (RS-C19) |
| F19 | `principal` in the signed-in person's answers: `SignedIn` and `AuthSessionOut` (a `PrincipalView`), `MeUpdateOut` and `MePasswordChangeOut` (a `PrincipalRef`), `PrincipalResetLinkOut` (a handle) | `person` | `api/identity.go:15`, `:113`, `:136`, `:156`, `:270` |
| F20 | `principal`, `principals` in people's answers | `person`, `people` | `PersonCreateOut`, `PersonGetOut`, `PersonUpdateOut`, `PersonListOut` (`api/identity.go:182`, `:209`, `:224`, `:248`) |
| F21 | `principal` in the actor | `id` (ruling 17) | `Actor` (`api/common.go:119`), and so every `changed.by`, `raised.by`, feed event and version conflict |
| F22 | `principal`, a handle | `actor` | `SessionView`, `SessionRow` (`api/machine.go:311`, `:383`) |
| F23 | `principals` | `actors` | `WhoCan` (`problem/problem.go:56`), `OwedBy` (`wait/wait.go:358`) |
| F24 | Schema names `Principal*` (11) | `Person*`; the agent ones are F16's | `internal/api/identity.go`; the OpenAPI components and `schema.d.ts` follow |
| F25 | F17's pattern `^m_…` | `PatternConnectionID` accepts `^(c|m)_…`: new ids are `c_`, issued ones keep `m_` (ruling 21). Amends F17's "unchanged" | `api/common.go:23`, the five path patterns in `api/machine.go`, and the `connection` query (F10) |
| F26 | `end_reason`'s doc text `principal_disabled` | `actor_disabled` | `api/machine.go:322`, `:390`; `api/common.go:179` |
| F27 | `PatternWaitingOn`'s `principal:<handle>`, and `decision.list`'s `waiting_on` doc "me, principal:<handle> or role:<label>" (RC2-01) | `actor:<handle>`, by 2.0b's rule, since the party can be a person or an agent (ruling 28). The pattern keeps its name; its doc says "me, actor:<handle> or role:<label>" | `api/common.go:63` to `:65`; `api/decision.go:659`; the parser `decision/read.go:617` to `:630` (`partyOf`); the tests `api/api_test.go:501`, `decision/queue_test.go:34`, `:74`; `api-reference.md:88` (T11); OpenAPI follows (T1) |

### 2.6 Problem codes, enum values and credential names

> **R113:** C3 now covers the stored credential kind too, with nothing mapped at an edge; C5 and C6 are new. The R113 review added C7, the wait kind (RC2-02).

| # | Old | New | Where |
|---|---|---|---|
| C1 | `machine_mismatch` | `connection_mismatch` | `problem/codes.go:19`, `constructors.go:44`; refused at `auth/identify.go:266`, `:356`; `identity/session.go`; read by `cli/session.go:426` |
| C2 | end reason `machine_revoked` | `connection_revoked` | `auth/identify.go:64`; R2, P6 |
| C3 | credential name `machine_token`, in the API **and in storage** (R113: old ruling 5 struck) | `connection_token` | `registry/spec.go:196` (`credNames`: OpenAPI `x-baton.credentials`, `baton ops`); `core/stages.go:133`, where `credName(registry.Machine)` puts `core.CredMachineToken` into `who_can.credential` (`:298`; RS-C10); `core/types.go:28`; `auth/token.go:32`, `:47` (`credKinds`, `rowKinds`); `auth/identify.go:272`; the SQL that names the row kind (`identity/machine.go:557`, `:650`, `:808`, `:1092`; `identity/principal.go:332`; `apitest/cast.go:174`; `apitest/real.go:294`); R6 and R7's stored values; `web/src/lib/format.ts:117`. ~~The actor's `credential` at the edge (PS-04).~~ Struck: the stored value is the API's |
| C4 | Fix, detail and computed texts that say *machine*, and fixes that send an agent to `principal.*` | *connection*, or *host*; `agent.create`, `agent.update`, "Name an agent" | `problem/codes.go:105`, `:158`; `core/stages.go:112` (`credLabel`, "machine token" in details and in the fix at `:278`, RS-C10), `:287`, `:291`; `auth/identify.go:294`, `:356`, `:443`, `:563`, `:575`; `proposal/collect.go:67` to `:101`, `floor.go:61`, `:100`, `target.go:308`, `:316`, `hook.go:122`, `what.go:141` to `:163`; `httpapi/host.go:29`; in `identity` (RS-C03): `SetTarget("machine", …)` at `machine.go:421`, `:720`, `:788` (a version conflict says "machine m_… is at version 3", `core/cmd.go:355`), `notFound("Machine", …)` at `machine.go:360`, `:419`, `:433`, `:779`, `:786`, `issue.go:32` to `:45`, `session.go:76`, `:416`, `grant.go:616`, and the refusals of 2.1 (`machine.go:244` to `:248`, `grant.go:305` to `:329`, RS-C07). They are listed by line for the builder; the tree scan reads every string they are built from, and Playwright 98 every response body the pages provoke |
| C5 | end reason and revoke reason `principal_disabled` | `actor_disabled` | `auth/identify.go:66` (`EndPrincipalDisabled`), `:486`; `identity/principal.go:326`, `:331`; `problem/constructors.go:37`; `web/src/lib/problem.ts`; R2, P18, P19, F26 |
| C6 | Texts that say *principal* | *person*, *agent* or *actor*, by meaning: "The token's principal … is disabled" (`auth/identify.go:441`); "Act in a role the principal holds" (`problem/codes.go:106`, `constructors.go:53`); "an agent raiser's principal" (`codes.go:142`); the version conflict's "principal p_… is at version 3" (`SetTarget("principal", …)`, `identity/principal.go:226`, `account.go:281`); every `doc:` string, summary and example that says *principal* | `internal/`. As for C4, the tree scan (section 7) now reads all prose, so a missed one fails |
| C7 | The wait kind `principal`, which a config's `no_open_waits` may name (RC2-02) | `actor` (ruling 28) | `workflow/validate.go:31` (`WaitKinds`) and the 422 detail that lists them (`:153` to `:154`); the comment at `wait/wait.go:34` to `:35`; `design.md:151`, `:250` and `api-reference.md:73`, `:166`, `:558` (T11). Stored configs are converted by P21 and R8 |

### 2.7 Proposals

> **R113:** stands. Q1 already reads `agent.create`; Q5's guard is renamed `proposal_own_connection` (T12).

| # | Old | New | Where |
|---|---|---|---|
| Q1 | `ProposableOperations` = `principal.create,member.add,member.update,member.remove,machine.add,machine.update,machine.revoke,config.change` | `agent.create,member.add,member.update,member.remove,connection.add,connection.update,connection.revoke,config.change` | `api/proposal.go:14` |
| Q2 | The `operation` enum of `proposal.create` | as Q1 | `api/proposal.go:27` |
| Q3 | `PROPOSAL_ROUTES` keys and paths | `agent.create` → `POST /v1/agents`; `connection.add` → `POST /v1/agents/{handle}/connections`; `connection.update` → `PATCH /v1/agents/{handle}/connections/{id}`; `connection.revoke` → `…/revoke` | `web/src/lib/approvals.ts:338` |
| Q4 | The switches on operation names | the new names, none of the old | `proposal/what.go:43` to `:62`, `read.go:52` to `:108`, `target.go:215` to `:310`, `collect.go:66`, `:88`; `web/src/lib/approvals.ts:557` to `:565`; `pages/Proposal.tsx:137` (RS-C12) |
| Q5 | The floor check `proposal_own_machine` reads `body.agent` (`proposal/floor.go:60`), which F9 removes | It compares `params.handle` with the proposer, at creation and again at approval, and its refusal names the field `params.handle` (`:63`). `floorProblem` already receives the params (`hook.go:139`). `TestMachineProposalOnlyForProposer` (`guardcases.txt:71`, `:72`) is re-pointed at a proposal whose path names another agent (RS-C09) | `proposal/floor.go:60` to `:63` |

### 2.8 CLI and Go client

> **R113:** L5, L7 and L8 change: the configuration files are converted by the tool, with no key kept (old ruling 6 struck). The rest stands.

| # | Old | New | Where |
|---|---|---|---|
| L1 | `baton call`'s own-command entry `"machine.enroll": "baton enroll"` | `"connection.enroll"` | `cli/call.go:36` |
| L2 | `baton ops` rows and its CREDENTIALS column | the registry's new names (2.1, C3) | `cli/ops.go` |
| L3 | `baton enroll --json` output key `machine` | `connection` | `cli/enroll.go:30` |
| L4 | Help and error text: "Enrol this machine", "the machine token", "holds no machine token", "the machine's token scopes", "an agent's machine acts in one role", "enrol this machine again" | "Enrol this host as a connection", "the connection token", "the connection's permissions (scopes)", "an agent's connection acts in one role", "enrol this host again"; `client/client.go:146`'s "a host that is not this machine" says "a host that is not this one". `configdir.go:249` says "`<file>` holds no server or connection token" and names no remedy: during the cutover the remedy is 5.2's command, never a new enrolment, and the CLI may not say so (R114a), so the notice does (5.3; RT2-09) | `cli/enroll.go:57` to `:206`, `:257`; `session.go:56` to `:229`; `call.go:83`, `:142`, `:326`; `configdir.go:249`, `:276`; `client/client.go:146` (RS-C13, RC2-12). The tree scan reads every string these are built from, so a missed one fails; the list is for the builder |
| L5 | The held credential's word "machine token" | "connection token" | `cli/call.go:326`; `cli/session.go:31` (`credMachine`). `session.json`'s `credential` says `connection_token` once the tool converts the file or the next `baton session start` writes it (5.2). ~~Until then `baton session show` prints "machine token" for an old file.~~ Struck by R113: no old file is left |
| L6 | `client.Enroll` calling `machine.enroll` | `connection.enroll` | `client/ops.go:122`. The client's table is built from the contract, so `TestCLIAndClientTablesAgree` covers the rest |
| L7 | Configuration file keys `machine` and `machine_token` (`credentials.json`) | `connection` and `connection_token` (R113: old ruling 6 struck). The tool converts every existing file once (5.2); no code reads the old keys. The struct inside is `api.ConnectionEnrolled` (F15), with every JSON tag kept (`id`, `agent`, `host_label` and the rest, `api/machine.go:260`), so only the two keys change | `cli/configdir.go:87`, `:88` |
| L8 | `session.json`'s nested `session.machine` and `session.principal` (an `api.SessionView`, `configdir.go:99`) | `session.connection` and `session.actor` (F22). The tool converts a held file; nothing branches on them (RS-I19) | `cli/configdir.go:99` |
| L9 | `baton enroll` sends no client version | It sends `client_version` (`cli.Version`) in `connection.enroll`'s body, which the server now requires (5.2, RS-I06) | `cli/enroll.go:144`; `client/ops.go:122` |

Flags keep their names: `--scope` (the field is `scopes`), `--agent` and `--host-label`.

### 2.9 Web

> **R113:** W7 names `person.*`; W9 to W13 are new; the internal web names are renamed too, since R113a leaves no exception for them.

| # | Old | New | Where |
|---|---|---|---|
| W1 | Calls to `/v1/machines…` and agent calls to `/v1/principals…`; `session.list`'s `machine=` query | 2.1's routes; `connection=` (F10) | `api/queries.ts:55`, `:84`, `:99` to `:101`; `pages/Me.tsx:146` to `:185`; `Team.tsx:150`, `:427`; `team/Connections.tsx:101`, `:105`, `:343`; `AdminGrants.tsx:345`; `ServerAdmin.tsx:77`, `:78`, `:89`, `:245`; `team/MemberDialogs.tsx:99` to `:103` |
| W2 | Query keys `machine.list:…`, `machine.list:${ws}:grantee`, `${keys.team}:machines`, `machine.provenance:${sig}`; the invalidation after an approval, which names `machine.` and `principal.` | `connection.list:…`, `connection.list:${ws}:grantee`, `${keys.team}:connections`, `connection.provenance:${sig}`; the invalidation names `connection.`, `person.` and `agent.`, so `agent.list` is fresh after an approval makes an agent (RS-C04, RS-C12, RC2-03) | `api/queries.ts:16`, `:83`; `AdminGrants.tsx:344`; `team/Connections.tsx:579`; `pages/approve/requests.ts:87` |
| W3 | Type aliases `MachineView`, `MachineRow`, `MachineAddOut` | `Connection…` | `api/types.ts:37` |
| W4 | Response fields of 2.5 | the new fields. The regenerated `schema.d.ts` makes every old field a type error, so `tsc` finds the rest | `lib/team.ts`, `lib/addressees.ts`, `lib/approvals.ts:220`, `:522`, `pages/Approve.tsx:200`; `team/Connections.tsx:586`, `:593` (`u.machine`, `v.machine`); `Team.tsx:428` (`r.machine`); `Me.tsx:185`; `AdminGrants.tsx:379` (`machines_revoked`); `approve/RequestCard.tsx:198` (`agent_machines`) (RS-C12) |
| W5 | Event words `'machine.confirmed'`, `'machine.revoked'`; operation patterns `machine.revoke`, `machine.reissue_code`; the end-reason key `machine_revoked`; the visible text "; no live machine" | the new names, with words for `agent.created`, `agent.updated`, `agent.create`, `agent.update`, the `person.*` names (W12) and every `connection.*` operation; the key `connection_revoked` **replaces** `machine_revoked`, never beside it; "; no live connection" (RS-C04, RS-C12). ~~And `history.rewritten`.~~ Struck by R113: no such event (ruling 20) | `lib/problem.ts:24` to `:26`, `:57` onwards; `pages/Login.tsx:15`; `approve/RequestCard.tsx:198` |
| W6 | Test ids `machine`, `machine-status`, `machine-came-in`, `machine-workspaces`, `machine-last-use`, `machine-rescope`, `my-machine`, `grant-grantee-machines` | `connection…`, `my-connection`, `grant-grantee-connections` | `team/Connections.tsx`, `Me.tsx:192`, `AdminGrants.tsx:351`, and every spec that reads them |
| W7 | Team, Server admin and the member dialog read `principal.list` for everyone, and Server admin sends `principal.*` for agents | `person.list` for people and `agent.list` for agents. Server admin: the list, the whole row (`person.get` or `agent.get`), *Create* by its *Kind* choice (`person.create` or `agent.create`), *Reset link* (`person.reset_link`), and *Disable* and *Enable* through `person.update` or `agent.update` (ruling 3, RS-C05). The member dialog reads `agent.list` for a typed handle's kind | `pages/Team.tsx`, `lib/team.ts`; `pages/ServerAdmin.tsx:77` to `:104`, `:155` to `:196`, `:235` to `:252`; `team/MemberDialogs.tsx:99` to `:103` |
| W8 | `schema.d.ts` | regenerated | `scripts/gen-api.sh` |
| W9 | The signed-in person, `me.principal` (from `SignedIn` and `auth.session`) | `me.person` (F19) | `session.tsx`, `components/AppBar.tsx`, `pages/Me.tsx`, `pages/Home.tsx`, and every other read: 38 reads of `me.principal` or `.principal.` outside tests |
| W10 | `usePrincipals`, `keys.principals`, `principals.data`, `wholePrincipal`, `principalKey`, and the types `PrincipalView`, `PrincipalRef` and `Principal…Out` | `usePeople` and `useAgents`, `keys.people` and `keys.agents`, `PersonView` and the rest | `api/queries.ts`, `api/types.ts`, `lib/team.ts`, `lib/members.ts`, `pages/ServerAdmin.tsx`, `team/MemberDialogs.tsx` |
| W11 | Test ids `principal-conflict`, `principal-link`; the form id `principal-form` | `person-conflict`, `person-link`, `person-form` | `pages/ServerAdmin.tsx:129`, `:222`, `:275`, `:281`; `e2e/18-accounts.spec.ts:31`, `:54`, `:80`, `:86` |
| W12 | `who_can.principals` and `owed_by.principals`; the actor's `principal` (F21); the event words `'principal.updated'`, `'principal.password_changed'`; the operation patterns `principal.create`, `principal.reset_link`; `principal_disabled`'s sign-in words | `actors`; `id`; `'person.updated'`, `'person.password_changed'`; `person.create`, `person.reset_link`; `actor_disabled` | `lib/problem.ts:24`, `:25`, `:56`, `:57`, `:103`; `lib/entries.ts`; `pages/Ticket.tsx`; `components/MoveFlow.tsx`; `pages/RaiseDecision.tsx` |
| W13 | The routes `/w/:ws/admin/machines` and `/admin/principals`, kept by R102 as redirects | Removed (ruling 26; R114a: no compatibility for names that no longer exist). An old bookmark lands on the app's unknown-page view | `web/src/App.tsx:47` to `:69` |

**Internal web names** (amended by R113). Object keys that are not API fields (`keys.machines`, `keys.myMachines`, `teamRows`'s `machines` input, `DecideScope.machines`), CSS module classes (`.machines`, `.machine`, `.machineHead`) and DOM ids (`add-machine`) are renamed too: the tree scan reads every file. ~~They are internal, like Go identifiers inside packages (RS-C02); B2 may rename them while there; no scan requires it.~~ Struck by R113a. Test ids stay in W6 and W11.

### 2.10 Tests, demos, soak, scripts and documents

> **R113:** T6's upgrade section is no longer rewritten for explicit migrations; T9 to T12 are new: the rename demo and the old fixture script move into the tool's directory, the phase-1 docs are rewritten, and file, guard and test names are renamed.

| # | What | Change |
|---|---|---|
| T1 | `api/openapi.json` | Regenerated. `scripts/check-api-drift.sh` is unchanged and catches drift |
| T2 | `tools/soak/*.go` | Operation names and fields (`ops.go:58`, `:301`, `:1064`; `world.go:262` to `:393`; `followup.go:62` to `:586`). `world.go:262` stops sending `kind` for a human (RS-C06). The report's key `machine_revocations` (`main.go:485`) becomes `connection_revocations` (RS-C19) |
| T3 | `demo/slice-1.sh`, `slice-2a.sh`, `slice-2b.sh`, `slice-2b-followup.sh` | Routes, operations, fields, the SQL that reads event types (`slice-2b-followup.sh:507`) and the security codes it lists (`:727`). A connection given `decide` sends `confirm`. Also, found by reading rather than by route (RS-C06, RS-C08, RS-C19):<ul><li>`slice-2b-followup.sh:420` stops sending `kind` for a human;</li><li>its check that `coord-1` does not exist yet (`:458`, `:459`) reads `GET /v1/agents/coord-1`, since `principal.get` answers 404 for every agent after ruling 3 and would pass whether or not the agent exists;</li><li>`slice-1.sh:381` and `:388` expect and print `connection_revoked`;</li><li>letter checks that ruling 21 changes, which no name scan can find (RC2-05): `slice-1.sh:260` and `slice-2b-followup.sh:495` check `startswith("c_")`; `slice-2b-followup.sh:591` checks `proposed_by`'s `a_`; `slice-1.sh:281`'s check that `baton enroll` printed no token looks for the issued token itself, read from `credentials.json`, and for any `bt_[a-z]+_` secret, never one letter, since `grep -q 'bt_m_'` would pass whatever a `bt_c_` enrolment prints</li></ul> |
| T4 | `web/e2e/support/api.ts`, `support/approve.ts` and the specs that use old routes or test ids (09, 10, 14, 18, 20, 21, 42, 43, 45, p02, p08, p18, p19, zz-screens) | New routes, fields and ids. `10-machines.spec.ts` becomes `10-connections.spec.ts`, keeping its number. By line (RS-C05, RS-C06, RS-C08):<ul><li>human creations stop sending `kind`: `support/api.ts:168`, `p08-notices.spec.ts:27`;</li><li>the "nothing exists yet" checks read `/v1/agents/{handle}`: `42-approve-request.spec.ts:21`, `:151`, `45-grants.spec.ts:23`;</li><li>`support/api.ts:148` to `:150` decides whether to create an agent from `agent.list`, and creates it with `agent.create`;</li><li>`09-members.spec.ts:18` to `:20` (the member dialog's kind) and `18-accounts.spec.ts:25` (Server admin's *Kind* select) follow W7</li></ul> |
| T5 | Go tests that call old operations or assert old names (`internal/apitest`, `api` (`api_test.go`, `floor_test.go`), `httpapi` (`harness_test.go`, `errors_test.go`), `identity`, `proposal`, `core`, `feed`, `decision` (`acceptance_test.go:153`), `secevent` (`secevent_test.go:129`, `:168`), `cli`, `client`) | New names (RS-C16). Human creations stop sending `kind`: `apitest/real.go:245`, `identity/flow_test.go:32`, `:114`, `helpers_test.go:95`, `size_test.go:103`, `:150`, `:275`, `review_test.go:162`, `principal_test.go:101`, `:102` (RS-C06). Letter checks (RC2-05): `identity/machine_test.go:52` and `enrolment_test.go:237` expect a new token's `bt_c_`; `cli/configdir_test.go:233` and `enroll_request_test.go:140` look for the token the fake issued, not for one letter, and the fakes (`cli/fake_test.go:90`, `enroll_request_test.go:60`) issue `bt_c_` tokens whose text names neither word. `httpapi/harness_test.go:57`'s `machineDead` ("machine-dead") is renamed: the tree scan reads test names and values too |
| T6 | README | Sections on enrolment, proposals, grants, the command line and upgrading (lines 3, 14 to 17, 44, 75, 106 to 168, 194 to 222) take the new words. Line 3's "for an agent the machine" becomes "the connection" (RS-C19). ~~The upgrade section is rewritten for explicit migrations (PS-02, RS-C17): stop the service, back up, `baton serve` refuses while an explicit migration is pending, `baton migrate --plan`, `baton migrate`…~~ Struck by R113b: there are none. The upgrade section keeps its steps ("upgrades the database it finds in place", `:194`; "Start the server as before", `:199`), which are right again, and gains `baton audit verify` running every check. It says nothing of the one-off tool, which converts only our own data (3.9): this cutover's steps live in the results and owner-sync (R114c) |
| T7 | Seed text "enrolling an agent machine", "A new agent machine is enrolled" | "enrolling an agent", "A new agent connection is enrolled" (`seed/data.go:79`, `:80`) |
| T8 | Client versions hard-coded where a session starts on an upgraded database: `internal/apitest/real.go:300` (`"apitest"`) and the upgrade tests' helpers | Send `cli.Version` (`0.2.0-dev`), or R5's 426 refuses them. Fresh databases keep an empty minimum, so `web/e2e/support/api.ts:134` (`0.1.0`), the soak (`1.0.0`) and the demos (`0.1.0`) need no change. Every enrolment sends `client_version` (RS-I06): `apitest`, the soak, the demos and `web/e2e/support` |
| T9 | `demo/rename-step.sh`, as section 7 planned it | Not written under `demo/`. It drives 5d2272e's binary, which speaks the old words, so it is the tool's demo: `tools/oneoff/rename/demo.sh` (3.9, 7) |
| T10 | `scripts/make-upgrade-fixture.sh` (1,447 lines; 177 occurrences) and `scripts/rename-oracle.jq` (101) | They drive the pinned commits' binaries or state the old names, so they move into the tool's directory: the four old worlds as `make-old-worlds.sh`, the oracle as `oracle/oracle.jq` (section 4). `scripts/make-upgrade-fixture.sh` keeps its generic half (extract a commit, build it, run its demo, dump the tables), in the new words, for the next step's fixture, with no slice of its own yet. Its letter check at `:1144` (`startswith("m_")`) moves with the old worlds, where it is right; the generic half checks no letter (RC2-05) |
| T11 | `docs/phase-1/design.md` (66 occurrences) and `api-reference.md` (159) | Rewritten in the new words as if always so (ruling 25, R114a). The design's *Changes since approval* is folded into its body where it still holds, and removed (R114b). Appendix E7 states the chain hash's field names as they are (ruling 19). Names for later slices take 2.0b's table (ruling 29); the computer is the *host* and virtual machines are *VMs* (2.0b). The reasons, and that our data was converted once, stay in R113, R114 and owner-sync |
| T12 | File paths (2.11); the guard names `machine_update`, `machine_update_narrow`, `proposal_own_machine` and `proposal_machine_scopes`, and the 54 guard descriptions that name either word (52 Go, 2 web; 2.0a); 13 Go test functions; the 54 `guardcases.txt` lines and `web/ui-guardcases.txt`'s one | Renamed (R113a): `connection_update`, `connection_update_narrow`, `proposal_own_connection`, `proposal_connection_scopes`, and the tests by the same rule. Each guard case keeps its test and its failure; guard-check runs every case again (section 8). Descriptions and comments say only what is true now (R114a) |

**Exclusions, each with its reason** (rewritten for R113: only the tool's directory, issued letters, user text and dated records remain).

| Kept | Reason |
|---|---|
| `tools/oneoff/rename/`, until the commit that records the owner's cutover deletes it: the tool, its tests, its inputs (the four fixtures and the configuration directory as their commits wrote them, a frozen copy of the migrations and of `api/openapi.json` at fd7416b), the oracle, the old-world fixture script, the floor's golden file and the tool's demo | R113a: the tool must name what it converts; R114c: then it goes (ruling 24) |
| Ids and tokens already issued: `m_…`, `p_…` and `bt_m_…`, in stored rows, events, configuration files and agents' hands | R113a: opaque letters; changing them would void every token (ruling 21). Neither letter spells a word |
| User text, in stored data and fixtures: config labels and roles, ticket, entry and decision text, revoke, deny and decide reasons, handles, display names, host labels, client-reported strings, idempotency keys | PS-03, R112d. The residue scan's allowlist names each path exactly (section 4). The tree scan passes over the four converted world files, which the residue scan reads through that allowlist (section 7) |
| Dated records: `docs/phase-2` (rulings, owner-sync, plans, reviews, results and logs), which R114d names; and `docs/phase-0`, `docs/phase-1/review-log.md` and `spike/`, which ruling 25 reads as records too, for the coordinator to rule (RC2-15) | A record of what was said and done. Plans not yet built take the new words at their own contracts (R82), with 2.0b's names for later slices (ruling 29) |

Struck from the old list, each with why:
- ~~Tables `machine`, columns `machine_id`, `actor_machine_id`, …, indexes `machine_install`, …, and migration file names (R98)~~ — R113b: 2.11 renames them.
- ~~The stored actor key `machine` and its `credential` value `machine_token` (PS-04)~~ — R113: P20.
- ~~The credential row kind `machine_token`, its partial unique index, `$.kind` in `credential.*` and `$.started_with.credential` (ruling 5)~~ — R113: R6, R7, P16, P17.
- ~~The id prefix `m_` and the token prefix `bt_m_`~~ — amended by R113a: issued ones are kept above; new ones are `c_` and `bt_c_` (2.11).
- ~~The CLI configuration file's two keys (ruling 6)~~ — R113: L7.
- ~~The UI route `/w/:ws/admin/machines` and its redirect (R102)~~ — R113a: W13, ruling 26.
- ~~"machine" meaning the computer, in comments~~ — R113a: text says *host*, comments included (2.0b).
- ~~Guard names and descriptions, Go test names, Go identifiers inside packages, comments~~ — R113a: T12.
- ~~Web object keys, CSS module classes and DOM ids~~ — R113a: 2.9.
- ~~User text inside payloads~~ — kept above, unchanged in substance.
- ~~`spike/`~~ — now with the dated records (ruling 25).
- ~~The pinned fixtures, the fixture script's world building, and the rename demo's first steps~~ — moved into the tool's directory (T9, T10).
- ~~`docs/` history, owner-sync's log~~ — now the dated records above.
- ~~`idempotency.request_hash` and `response_body` (ruling 11)~~ — `response_body` is rewritten (R3, ruling 6); `request_hash` is a hash and holds no word.

**Count** (rewritten for R113; four rows added by its review). The map has 133 rows (O1 to O18, E1 to E13, P1 to P21, R1 to R8, F1 to F27, C1 to C7, Q1 to Q5, L1 to L9, W1 to W13, T1 to T12), 2.11's storage names, 2.0b's table of names for later slices, and 4 exclusions. They name these distinct old names:

| Kind | Old names |
|---|---|
| Operations | 14: `principal.create`, `.list`, `.get`, `.update`, `.reset_link`; `machine.add`, `.list`, `.get`, `.reissue_code`, `.confirm`, `.revoke`, `.update`, `.enroll`; `provision.machine_add` |
| Routes | 9 |
| Event types; object types | 8; 2 |
| Keys (API fields, payload keys, the actor record, the query parameter) | 9: `principal`, `principals`, `principal_created`, `machine`, `machines`, `machine_token`, `agent_machines`, `agent_machines_count`, `machines_revoked` |
| Values | 4: `machine_revoked`, `machine_mismatch`, `machine_token`, `principal_disabled` |
| Grammar values | 2: the party prefix `principal:` (F27) and the wait kind `principal` (C7) |
| Fields removed | 2: `kind` (people's operations), `agent` (`connection.add`'s body) |
| Schema names; Go pattern name | 32; 1 |
| Storage names | 2 tables, 17 columns, 11 indexes, 14 PostgreSQL constraint names (2.11) |
| File paths; guard names; Go test functions | 8; 4; 13 |
| Web identifiers | the old 15, plus those W9 to W12 list |
| Others | 7: the CLI's word "machine token", the spec file `10-machines`, the seed text, the visible text "no live machine", the soak report's key `machine_revocations`, and the two redirected routes |

Five rows are rules for prose rather than names: F18, C4, C6, L4 and T11.

### 2.11 Storage names (new, R113b)

The migrations are edited in place (3.6), so a fresh install creates these names; the tool renames them in existing data (3.2 step 5). Both engines.

**Tables (2).**

| Old | New |
|---|---|
| `principal` | `actor` |
| `machine` | `connection` |

**Columns (17: 9 named for `principal`, 8 for `machine`).**

| Table, new name | Old | New |
|---|---|---|
| `connection` | `principal_id` | `agent_id` |
| `credential` | `principal_id`, `machine_id` | `actor_id`, `connection_id` |
| `session` | `principal_id`, `machine_id` | `actor_id`, `connection_id` |
| `security_event` | `principal_id` | `actor_id` |
| `event` | `actor_principal_id`, `actor_machine_id` | `actor_id`, `actor_connection_id` |
| `idempotency` | `principal_id`, in its primary key | `actor_id` |
| `membership` | `principal_id`, in its primary key | `actor_id` |
| `ticket_assignee` | `principal_id`, in its primary key | `actor_id` |
| `entry` | `author_principal_id`, `author_machine_id` | `author_id`, `author_connection_id` |
| `decision` | `raised_machine_id` | `raised_connection_id` |
| `decision_answer` | `machine_id` | `connection_id` |
| `enrolment_request` | `machine_id` | `connection_id` |
| `proposal` | `proposed_machine_id` | `proposed_connection_id` |

`responsible_human`, in `connection` and `session`, keeps its name: `human` is the kind (ruling 18). Nine foreign keys point at `actor` (`connection.agent_id`, `connection.responsible_human`, `credential`, `session`, `membership`, `ticket_assignee`, `proposal.proposed_by`, `provisioning_grant.grantee` and `.granted_by`) and three at `connection` (`credential`, `session`, `enrolment_request`).

**Indexes (11).**

| Old | New | Made in |
|---|---|---|
| `principal_handle` | `actor_handle` | 00001 |
| `principal_grant` | `actor_grant` | 07003 |
| `machine_install`, partial since 01000 | `connection_install` | 00001, 01000 |
| `machine_responsible` | `connection_responsible` | 00001 |
| `machine_grant` | `connection_grant` | 07003 |
| `credential_live_per_machine` | `credential_live_per_connection`, predicate `kind IN ('connection_token', 'enrolment_code')` (R7) | 00001 |
| `credential_principal` | `credential_actor` | 00001 |
| `session_principal` | `session_actor` | 00001 |
| `session_machine` | `session_connection` | 00001 |
| `membership_principal` | `membership_actor` | 00002 |
| `ticket_assignee_principal` | `ticket_assignee_actor` | 00002 |

**PostgreSQL's generated constraint names (14).** PostgreSQL names a constraint when it is made, as `<table>_pkey` or `<table>_<column>_fkey`, and keeps the name through a rename. So a converted database would keep `machine_pkey` where a fresh install has `connection_pkey`. The tool renames each to the name a fresh install generates:

| Old | New |
|---|---|
| `principal_pkey`, `machine_pkey` | `actor_pkey`, `connection_pkey` |
| `machine_principal_id_fkey`, `machine_responsible_human_fkey`, `machine_grant_id_fkey`, `machine_request_id_fkey` | `connection_agent_id_fkey`, `connection_responsible_human_fkey`, `connection_grant_id_fkey`, `connection_request_id_fkey` |
| `principal_grant_id_fkey` | `actor_grant_id_fkey` |
| `credential_principal_id_fkey`, `credential_machine_id_fkey` | `credential_actor_id_fkey`, `credential_connection_id_fkey` |
| `session_principal_id_fkey`, `session_machine_id_fkey` | `session_actor_id_fkey`, `session_connection_id_fkey` |
| `membership_principal_id_fkey`, `ticket_assignee_principal_id_fkey` | `membership_actor_id_fkey`, `ticket_assignee_actor_id_fkey` |
| `enrolment_request_machine_id_fkey` | `enrolment_request_connection_id_fkey` |

The tool does not hard-code this table. It reads `pg_constraint` and renames a constraint only when its name is exactly the convention's name for its old table and columns, giving it the convention's name for the new ones. PostgreSQL 18 also names NOT NULL constraints (`<table>_<column>_not_null`); the same rule covers them on a server that has them. 3.8 compares `pg_dump` on whichever PostgreSQL `with-postgres.sh` finds (17 in CI). SQLite's constraints have no names, and its automatic indexes (`sqlite_autoindex_principal_1`) follow a table rename.

**Triggers and functions.** None is named for either word, and none reads a renamed column: `event_no_update`, `event_no_delete`, `event_no_truncate`, `event_append_only()`, `decision_answer_no_update`, `_no_delete`, `_no_truncate` and `decision_answer_insert_only()` keep their names and text. The tool lifts and restores the two update triggers (3.2 steps 2 and 6).

**Ids and tokens** (ruling 21).

| What | Issued today, kept | New |
|---|---|---|
| Connection ids | `m_…` | `c_…` (`clock.ConnectionPrefix`) |
| Connection tokens | `bt_m_…` | `bt_c_…` (`auth.KindConnection`) |
| Person and agent ids | `p_…` | `a_…` (`clock.ActorPrefix`) |

Checked for collisions. The id prefixes in use are `p`, `m`, `cr`, `s`, `t`, `se` (`clock/id.go:23` to `:28`), `d`, `da` (`decision/decision.go:30`), `e` (`entry/model.go:23`), `w` (`wait/wait.go:52`), `er` (`identity/enrolment.go:45`), `g` (`identity/grant.go:47`) and `pr` (`proposal/create.go:16`). The token kinds are `s`, `m`, `p`, `w`, `e`, `r`, `su`, `in` and `rs` (`auth/token.go:17` to `:25`). Neither `a` nor `c` is among them. `clock.ValidID` matches the prefix with its `_`, so `c_` never matches `cr_`; lint's token rule takes any one- or two-letter kind (`lint/secrets.go:27`). In the product, two places check a letter, and both accept the old one beside the new: the connection id pattern (F25), and `auth`'s `rowKinds`, where `m` and `c` both name a `connection_token` row. No product code checks an actor id's letter. Demos, scripts and tests do check letters, and no name scan can find those checks, so T3, T5 and T10 list them by line (RC2-05).

**Files (8).**

| Old | New |
|---|---|
| `internal/api/machine.go` | `internal/api/connection.go` |
| `internal/identity/machine.go`, `machine_test.go`, `machine_update_test.go` | `connection.go`, `connection_test.go`, `connection_update_test.go` |
| `internal/identity/principal.go`, `principal_test.go` | `person.go` and `agent.go`, by the split; `person_test.go` |
| `internal/store/migrations/01000_machine_install_live.sql` | `01000_connection_install_live.sql`. goose keys on the number, never the name, so an applied database is unaffected |
| `web/e2e/10-machines.spec.ts` | `10-connections.spec.ts` (T4) |

## 3. The schema and the one-off tool (R113b; was "Migration 07100, explicit")

> **R113:** no rename migration exists. 3.1, 3.3 and 3.5 are struck, one line per item. 3.2 now describes the tool, which keeps 07100's safety rules: verify first, one transaction, triggers lifted and restored, determinism, redaction by the row. 3.4 is amended. 3.6 to 3.9 are new: the migrations edited in place, the release guard, the equivalence proof, and where the tool lives.

### 3.1 ~~Explicit migrations, in general (PS-02, R109c)~~

Struck by R113b, which builds no explicit-migration mechanism. Each part, with why:
- ~~**Marking**: `registerExplicit`, `migrations.Explicit`, `migrations.Known`, `store.Migration`'s `Explicit` and `Note`.~~ No migration is explicit.
- ~~**Reading what is pending without goose**: `store.MigrationState` (RS-I23).~~ It served `serve`'s refusal and `audit verify`'s pending check; neither exists.
- ~~**Who applies one**: `store.Open`'s *Implicit*, *All*, *UpTo* and *None* modes.~~ `store.Open` keeps the two forms it has; *UpTo* fell with restore across the rename (section 4).
- ~~**A new database is not an upgrade** (ruling 7, RS-I15).~~ Nothing needs telling apart: a fresh install runs the edited migrations.
- ~~**A database newer than the binary is refused** (RS-I03, ruling 18).~~ Each binary fails at start on the other's data (3.2, *Neither binary serves the other's data*).
- ~~**What `baton serve` says** while 07100 is pending, and exit 2.~~ Nothing is ever pending.
- ~~**`baton migrate --plan` marks explicit migrations** (PS-33's note).~~ The tool's `check` prints its counts instead (3.9).
- ~~**`baton migrate` prints each rewritten stream's heads.**~~ The tool's report does (3.2 step 7).
- ~~**`audit verify` skips the module checks while an explicit migration is pending.**~~ Nothing is pending.
- ~~**The launch agent**: a swapped binary would loop on the refusal, harmlessly.~~ 5.1 disables the launch agent for both stops, and a binary on the other's data exits at start.

**What stands from 3.1: `baton audit verify` runs every check** (RS-I01, ruling 8). Today it runs the chain verifier and three insert-only checks (`cli/audit.go:116` to `:198`). From this step:
- it also runs `check.Foundation()` and every module's `Checks`, taken from `app.Modules()` without `app.New`, so nothing migrates. One line per check, as for the insert-only ones;
- they run inside one read-only transaction, a snapshot on both engines (a read transaction on SQLite's WAL; `REPEATABLE READ READ ONLY` on PostgreSQL), so a write beside them never shows as a break. It still needs no instance lock;
- `proposal.Replay` also compares `params` (`proposal/check.go:270` reads none today, though `proposal.created` records them, `create.go:36`), since R1 and P9 rewrite `params` on both sides;
- every stream's line prints its head's hash ("PA: 120 events verify, head 3f2a…"), and `--json` gains `head_hash`, so the owner can compare it with the tool's report.

`TestAuditVerifyRunsEveryCheck` (was `TestAuditVerifyPendingChainsOnly`) asserts it on a read-only open of a converted fixture: the module checks run and pass, and `proposal.Replay` refuses a row whose `params` differ from its event's.

### 3.2 What the tool does (rewritten for R113; was "What 07100 does")

`tools/oneoff/rename` (3.9). On a database it runs in **one transaction**, on both engines, under the **instance lock**: it opens with `store.Open`'s `SkipMigrate`, which takes the lock (a lock file beside SQLite's database, a held connection on PostgreSQL, `store/instancelock.go:33`) and applies nothing. So a running server makes it fail at once. It reads no clock. In order:

0. **Know the input.** goose's version table must hold 07003 as its highest version; the tables `principal` and `machine` must exist, and `actor` and `connection` must not. On its own output it says "already converted; nothing to do" and exits 0, writing nothing. Anything else, such as an older version or a mixed schema, is refused with exit 1, naming what it found. An older database is first upgraded to 07003 by the binary that wrote it (ruling 22).
1. **Verify everything it will rewrite, first** (PS-06, kept by R113b; RS-I14; RT2-06, RT2-07). The rule: **every hash the tool recomputes, it verifies first under the old formula.** Its requirement is parity with `check.Verifier.Verify` (`check/verify.go:76` to `:141`), under the old field names, plus two checks that verifier does not make:
   - **the streams** are every distinct `workspace_id` in `event`, not the rows of `workspace` (`check.Streams` reads only that table, `:40`, and `event.workspace_id` has no foreign key, `00003_events.sql`). A stream other than the instance's that names no `workspace` row is refused, so "verify every chain" and "rewrite every event" cover the same events;
   - sequence numbers start at 1 with no gap;
   - each `prev_hash` is the previous event's `hash`;
   - each unredacted event's `payload_hash` is the SHA-256 of its canonical payload;
   - each `hash` is the chain hash of its fields, **under the old field names** (`actor_principal_id`, `actor_machine_id`);
   - the stream's head is its last event, as two checks: `MAX(seq)` equals `event_seq`, and that event's `hash` equals `head_hash`. `check.Verifier` reads only up to the head (`check/verify.go:85`), so an event past the head is caught only by the first;
   - each event's `at` is not below the previous one's;
   - the four actor columns agree with the actor JSON (`actorAgrees`);
   - a redacted event's payload is exactly the redaction marker (`redactionMarker`, `:173` to `:185`), and a later `redaction.applied` names it with its payload hash (`nameRedactions`, `:191` to `:215`). These are the only checks on a redacted payload, and the `redacted` column sits outside the chain hash, so setting it is exactly the edit they catch;
   - **every proposal's hash** (RT2-07): the row's `body_hash`, and its `proposal.created` event's `$.body_hash`, each equal the old formula over that row's or event's `params` and `body`; and the row's `operation`, `params` and `body` equal the event's. Approval refuses on a hash mismatch (`proposal/hook.go:125`), so recomputing an unverified hash would launder an edited body.

   On any break it stops, naming the stream and sequence number, or the proposal ("found a broken chain in PA at seq 41 (payload hash differs); nothing was changed"), and writes nothing. The tool carries its own copies of the old and the new chain-hash field lists and of `core.ProposalHash`'s formula; tests pin the new ones against `store.Event.HashFields` and `core.ProposalHash` (ruling 19). Since it is a second verifier beside `check.Verifier`, its test is table-driven, one case per break `check/verify.go` detects plus the two above (section 7).

   With `--expect-before FILE` (ruling 30), it then computes every table's **digest** (below) and refuses, writing nothing, unless they equal the file's.
2. **Lift the two update triggers** (PS-07, RS-I21): `event_no_update` and, for R6, `decision_answer_no_update`, each only when it exists (the guards `event_triggers` and `answer_triggers` may have left none). On SQLite the tool reads each trigger's `sql` from `sqlite_master`, keeps it, and drops the trigger. On PostgreSQL, `ALTER TABLE … DISABLE TRIGGER`. The delete and truncate triggers are never touched.
3. **Rewrite every event**, the instance stream first, then workspaces by id, each by sequence number:
   - **matched by 2.2 or 2.3 and not redacted:** decode the payload with `UseNumber`, apply the absolute paths, re-encode it canonically, and recompute `payload_hash`;
   - **matched and redacted** (PS-09, R112c): rename `type` and `object_type` only, deciding a person's or an agent's type from the row `object_id` names, and keep `payload` and `payload_hash`, which a later `redaction.applied` names;
   - **not matched:** keep `payload` and `payload_hash` byte for byte;
   - **the actor record** (P20), redacted or not: rename its keys and value and re-encode it canonically;
   - then set `prev_hash` to the rewritten previous event's `hash`, and recompute `hash` under the new field names. Every event's `hash` changes, from seq 1 in every stream.

   Then each stream's `head_hash` becomes its last event's new hash. `event_seq` and `last_now` do not change, since no event is added (ruling 20).
4. **Rewrite the rows** of 2.4: proposals (R1), sessions (R2), idempotency records (R3), security events (R4), the instance (R5), the stored credential kind (R6) and the wait kind in stored configs (R8). Only the values 2.4 names, never `version`, `updated_at` or `updated_by` (RS-I11).
5. **Rename the schema** (2.11): the 2 tables, 17 columns and 11 indexes, with R7's index made again under its new predicate, and on PostgreSQL the 14 generated constraint names. SQLite: `ALTER TABLE … RENAME TO` and `RENAME COLUMN … TO`, which rewrite the stored SQL of the table and of every table whose foreign keys name it; SQLite cannot rename an index, so each is dropped and made again under its new name, as the edited migrations make it. PostgreSQL: `ALTER TABLE … RENAME`, `ALTER INDEX … RENAME` and `ALTER TABLE … RENAME CONSTRAINT`.
6. **Restore the triggers** exactly: on SQLite by running each kept `sql` byte for byte; on PostgreSQL `ENABLE TRIGGER`, reusing the existing functions.
7. **Check and report, before COMMIT** (RT2-04, RT2-16). It computes every table's digest after the conversion. With `--expect-after FILE` it rolls everything back unless they equal the file's. It then writes the report to a temporary file beside `--report FILE`, and commits; only after the commit does it rename the report into place and print it. So no committed conversion lacks its report, and no conversion that differs from the rehearsed one commits. The report holds:
   - for each stream, its old head (sequence number and hash) and its new head hash;
   - the counts: events whose `type`, `object_type`, `payload` or actor record changed (R112a's definition, with the actor record added), events rehashed, rows changed per table, schema names renamed, and configs whose wait kind changed (R8);
   - every table's digest, before and after;
   - the tool's own commit and whether its tree was modified, read from `debug.ReadBuildInfo`'s `vcs.revision` and `vcs.modified`.

   The coordinator keeps the owner's report with the backup and records it in the results (ruling 20). 5.1's script refuses a report whose tool was built from a modified tree, or from any commit but the merged one.

**Digests** (ruling 30). A table's digest is its row count and the SHA-256 of its rows, each as canonical JSON of its column names and values, in primary-key order. Every table is digested, goose's version table included, except SQLite's `sqlite_sequence`. A digest is logical, so it is the same however the file's pages and its WAL lie: comparing files byte for byte would not be, since even a read-only SQLite open may checkpoint the WAL (RS-I17). `check` prints the before-digests, `convert` both, and `digest` (3.9) prints them for any database without changing it.

**Neither binary serves the other's data** (read in the code; inferred, not run). goose keys on the version number alone, and both binaries know 00001 to 07003, so neither finds a migration pending. `app.New` then starts each module in order (`app/app.go:48`). Identity's `Start` (`identity/module.go:69`) calls `operatorExists` (`identity/account.go:635`), whose `SELECT COUNT(*) FROM principal …` fails on a converted database, as the new binary's `FROM actor …` fails on an old one. `app.New` returns the error and `baton serve` exits non-zero before any module writes: the seed module, the only one that writes at start, runs after identity. The old binary's `baton audit verify` also fails, at its first check, which selects `actor_principal_id`. One old command does not fail: the **old binary's `baton migrate`** finds nothing pending and exits 0 without touching a table. That is harmless, and 5.1's rule that the backup is restored before the old binary runs covers it. The rehearsal proves both start failures on copies (5.1, R11).

**Transactions.** Everything above is one transaction on both engines: the verify, the triggers, every event and row, the schema and the heads. Any error rolls all of it back (PS-08; `TestToolRollsBack`). On PostgreSQL `DISABLE TRIGGER` takes SHARE ROW EXCLUSIVE on its table and each rename ACCESS EXCLUSIVE, until commit (RS-I16); the instance lock already excludes a server. On SQLite all of it runs in one transaction with `legacy_alter_table` off, its default.

**Determinism** (RS-I02, kept). Everything the tool writes is a function of what it reads: no clock, no new ids, sorted iteration, canonical JSON. Two copies of one database convert to the same bytes, heads included (`TestToolDeterministic`).

**Fixtures and configuration directories** take the same rewrite core: `fixture` converts a JSON fixture (section 4), and `configdir` a CLI configuration directory in place. `fixture` needs no lock and writes OUT through a temporary file and a rename. `configdir` takes the directory's own `.lock`, as the CLI does, and is atomic per directory (5.2; ruling 31).

### 3.3 ~~The record in each stream (R109c, PS-06; ruling 9)~~

Struck by R113 with migration 07100. R109c's "records each stream's old and new head in its event" meant 07100's event (old ruling 9). No `history.rewritten` event is written (ruling 20): its payload named a migration that no longer exists, and its type would be one the new code knows only because of the conversion. The link between the old chains and the new is the tool's report (3.2 step 7), the kept backup and determinism: anyone holding the backup can run the tool again and get the same heads. R112a's and R112b's definitions for that event's `events_changed` and `at` fall with it; R112a's count is now the report's. RS-I24's `object_id` falls too.

### 3.4 Both engines (amended for R113)

The same Go code runs on both. Differences are limited to the trigger statements (steps 2 and 6), reading the trigger list (`sqlite_master`, `pg_trigger`), indexes made again on SQLite and renamed on PostgreSQL, and PostgreSQL's constraint names (step 5). Payloads are TEXT on both, canonical JSON. Every tool test runs on SQLite and PostgreSQL.

### 3.5 ~~The actor at the edge (PS-04)~~

Struck by R113: the stored actor record says `id` and `connection` (P20), the API's own words, so nothing maps between them. `api.ActorFromStored` and the guard `actor_edge` are not built. RS-C11's decode sites (`feed/read.go:434`, `entry/model.go:198`, `ticket/transition.go:731`, `identity/grant.go:1349`, `identity/enrolment.go:1101`, `proposal/read.go:395`, `decision/model.go:428` to `:438`, `decision/read.go:135` to `:138`) keep decoding the stored record straight into `api.Actor`, as they do today. Decision answers, built from columns (`decision/answer.go:698`), read the renamed columns. `TestActorShownAsConnection` stays as a plain read test (section 7).

### 3.6 The migrations, edited in place (new, R113b)

Nothing is released, so the files are edited and a fresh install creates the clean schema directly. The SQL files are shared by both engines; the two Go migrations, 00004 and 06003, name neither word and do not change.

| File | What changes |
|---|---|
| `00001_instance.sql` | the tables `actor` and `connection`; every column and index of 2.11 made there; `credential_live_per_connection`'s predicate; the comments; the `Down` section |
| `00002_workspace.sql` | `membership.actor_id`, `ticket_assignee.actor_id`, their indexes and references; the `Down` section |
| `00003_events.sql` | `event.actor_id`, `event.actor_connection_id`, `idempotency.actor_id`; the comment "(workspace, actor)" |
| `01000_machine_install_live.sql`, renamed `01000_connection_install_live.sql` | `connection_install` on `connection (agent_id, install_id)`, both directions; the comment |
| `01001_credential_parent.sql` | its comment only |
| `05000_summary_entry.sql` | `entry.author_id`, `entry.author_connection_id`; the comment |
| `06000_decision.sql` | `decision.raised_connection_id`, `decision_answer.connection_id` |
| `07000_enrolment_request.sql` | `enrolment_request.connection_id`, referring to `connection`; the comments |
| `07001_proposal.sql` | `proposal.proposed_connection_id`; `proposed_by` refers to `actor`; the comments |
| `07002_grant.sql` | `grantee` and `granted_by` refer to `actor`; the comments |
| `07003_made_by.sql` | `ALTER TABLE connection` and `ALTER TABLE actor`; the indexes `connection_grant` and `actor_grant`; the comment; the `Down` section |

11 files change, one of them renamed; 7 do not (`00004`, `05001` to `05003`, `06001` to `06003`). Each edit renames only: no type, default, constraint or column order changes, which 3.8 proves. The comments in `migrations.go` and `05_released_test.go` that name either word change with them, and every comment says only what is true now (R114a).

### 3.7 The release guard, lifted and re-armed (new, R113b)

`internal/store/migrations/05_released_test.go` pins 14 files by SHA-256 and sets `lastReleased` to 6003. ~~This step pins 07000 to 07003 at 5d2272e (old 8).~~ Struck: those files change.
- **Lifted** in B3's schema commit (section 8): `released` is emptied, and `TestSlice1MigrationsUnchanged` and `TestNoMigrationBelowReleased` skip with the reason "lifted for R113b until the rename step's confirmation". The commit says so.
- **Re-armed** at the step's confirmation, its comments saying only what is true then (R114a): `released` pins all 18 files, 00001 to 07003, with their clean contents and `01000_connection_install_live.sql` under its new name, and `lastReleased` becomes 7003. The confirmer checks it by name, and the merge waits for it.
- **At the re-arm, the two Go migrations' pins are checked** (RT2-20): `05_released_test.go` declares no guard and no guard case names its tests, so while lifted the guard is two skips that guard-check never notices, and `00004` and `06003` are unpinned with the rest. The confirmer checks that their SHA-256s equal today's pins (`05_released_test.go:28` and `:38`), since 3.6 says they do not change.
- **The re-arm comes before the owner's rehearsal** (section 8). If R10 then finds the owner's copy unequal to a fresh install, the fix goes into the tool, which still exists then; never into a pinned migration, and the guard is never lifted again.
- After that, the old rule holds again: a released file never changes, and history is never rewritten after release (R98).

### 3.8 The equivalence proof (new, R113b)

The tool's acceptance test, `TestConvertedEqualsFresh`, on both engines:
1. **Old:** a database built with the tool's frozen copy of the old SQL migrations (the 16 SQL files of 00001 to 07003 at fd7416b) plus the live Go migrations 00004 and 06003, which 3.6 leaves unchanged, and loaded with the old follow-up fixture's rows, as `loadFixture` loads one (`upgrade_test.go:192`). The two Go files are never copied: each declares a guard, `guard.Declare` panics on a second declaration (`guard/guard.go:47`), and Go builds no package under `testdata` (RT2-15).
2. **Converted:** the tool's `convert` on it.
3. **Fresh:** an empty database built with the edited migrations, up to 07003.
4. **Compare the schemas** with the normalisation the tool's `schema-diff` command shares (3.9; RT2-05, RT2-14):
   - **SQLite:** every `sqlite_master` row except SQLite's own, `sqlite_sequence` and goose's table, by type and name, its `sql` normalised by removing double quotes around identifiers (SQLite's rename quotes the names it writes) and making each run of whitespace one space. Then, table by table, `PRAGMA table_xinfo` and `foreign_key_list` compared exactly, and `index_list` and `index_xinfo` compared as sets keyed by index name, without `seq`: the tool drops and remakes 11 indexes, so their creation order differs from a fresh install's. It asserts that no `sqlite_stat*` table exists, since a table rename does not update one and nothing in Baton runs `ANALYZE`. `sqlite_sequence` is excluded because goose's version table is `AUTOINCREMENT` (goose v3.28.0, `internal/dialects/sqlite3.go:20`), so it counts every migration a database ever applied. A table that refers to `actor` or `connection` is covered by both halves.
   - **PostgreSQL:** `pg_dump --schema-only --no-owner --no-privileges` of each, by a `pg_dump` of the server's major version. Removed before comparing: header comments, `SET` and `set_config` lines, the `\restrict` and `\unrestrict` lines recent releases print with a random key (stated from PostgreSQL's release notes, not run), and goose's table with its identity sequence and constraints (`internal/dialects/postgres.go:21`). Then compared line for line.

   They must be equal.
5. **Compare the data:** the converted database's rows equal those of the **Fresh** database loaded with the tool's `fixture` output for the same fixture, table by table, goose's table excepted. So the database path and the JSON path agree. Both sides are the tool's, so this proves only that agreement; what the new code would have written is `TestRenamedShapesMatchNewWrites`'s (section 7), and the oracle's independent statement is `TestToolMatchesOracle`'s (section 4; RT2-08).

The same schema comparison runs, through `schema-diff`, on the owner's rehearsal copy and at the cutover, each against a fresh install (5.1). The oracle and the residue scan must also pass (section 4).

### 3.9 Where the tool lives, its inputs and its tests (new, R113b)

- **Where:** `tools/oneoff/rename/`, a `package main` in the main module, as `tools/soak` is. No package outside its directory imports it (`TestToolNotImported`), so it is never built into `cmd/baton`. It is built with `go build -o <scratch>/baton-rename ./tools/oneoff/rename`, or run with `go run` in its tests.
- **Language:** Go, so it shares `canon`, the two database drivers and `store.Open`'s instance lock with Baton.
- **Commands and inputs** (ruling 22, as amended by ruling 30):

| Command | Input | Does |
|---|---|---|
| `check --data DIR` or `--database-url URL`, `[--wait D]` | a SQLite data directory, or a PostgreSQL database, at 07003 with the old names | steps 0 and 1, then the report's counts and the before-digests; writes nothing. It takes the lock, so it proves no server holds the data. With `--wait`, a lock held by a server that is still shutting down is retried until D passes (RT2-01). It also prints, by allowlisted path, how many user-text values name either word, and how many configs name the wait kind `principal` (RC2-04, R8). The allowlist is written in the new names; the tool, which may name the old ones, maps each entry to the old table, column and event type it reads |
| `check --lock-only --wait D` | the same | takes the instance lock, retrying for up to D, releases it, and reads nothing else: the rehearsal's proof that the server has exited before its copy (RT2-19) |
| `convert --data DIR` or `--database-url URL`, `[--report FILE] [--expect-before FILE] [--expect-after FILE]` | the same | steps 0 to 7, in one transaction; with the `--expect` files, it commits only if the digests match (3.2 steps 1 and 7) |
| `digest --data DIR` or `--database-url URL` | any Baton database, old or converted | every table's digest; writes nothing, takes no lock. It serves R9, the restore's check and the cutover's comparisons |
| `schema-diff A B` | two data directories, or two database URLs | 3.8's schema comparison, with the same normalisation as `TestConvertedEqualsFresh`; exit 0 only if equal, else each difference (RT2-05) |
| `fixture IN OUT` | a JSON fixture in `internal/apitest/testdata`'s form, at any of its migrations (01001, 05003, 06003, 07003) | steps 1, 3 and 4 on its rows, then its table and column keys renamed (2.11), and its `meta` as section 4 says; writes OUT. No lock and no database |
| `configdir DIR` | a CLI configuration directory | 5.2's rewrite of `credentials.json` and `session.json`, in place, under the directory's lock, atomic per directory |

- **The stop-window script** (ruling 13): `tools/oneoff/rename/window.sh`, 5.1's mechanism. It is not a launch agent, and writes no persistent state of its own beyond its log.
- **Determinism:** canonical JSON out; tables and rows in the input's order; no clock.
- **Redacted events:** R112c's rule, by the person's or agent's row, on all three data inputs.
- **It runs like an upgrade:** a backup, `check`, a run on a copy, then `baton audit verify` with every check, the residue scan and `schema-diff` on the copy, and only then the live run, whose digests must equal the copy's (5.1).
- **The owner's TOOL** is built once from the merged commit, with `go build`, so `vcs.revision` is stamped; its report must say that commit, unmodified (3.2 step 7; RT2-16). It is kept beside BACKUP, a place another session can read and run, and the notice gives its path (5.3). The results record how to rebuild it from git (ruling 32).
- **Its tests** (section 7) run on both engines through `scripts/with-postgres.sh`.
- **Its directory holds** (ruling 24): the tool and its tests; `testdata/`, with the four fixtures and the configuration directory as their commits wrote them (moved from `internal/apitest/testdata/`), and frozen copies of the 16 SQL migrations and of `api/openapi.json` at fd7416b (for 3.8 and for R3's response bodies; the two Go migrations are the live ones, RT2-15); `oracle/` (section 4); `floor/`, the floor's golden file (section 11); `notes/`, the fixed `note` text of each converted fixture (section 4); `make-old-worlds.sh` (T10); `window.sh` (5.1); `demo.sh` (T9, section 7).
- **Its end** (R114c): the commit that records the owner's cutover in the results deletes the whole directory, and `check-all` stops running its tests and demo. Before that commit, every old-format database on the owner's Mac is either converted or kept beside a built TOOL (ruling 32). Git's history keeps it. The name scans, which stay, live elsewhere and name no word (section 7).

## 4. The fixtures, the oracle and the scans (R109a; amended for R113)

> **R113:** every fixture is converted by the tool, not only the follow-up's, and the upgrade tests load converted fixtures; there is no cross-rename upgrade. The oracle is regenerated from the amended section 2, over all four fixtures, under R112's independence rules. The residue scan forbids both words anywhere outside user text. The old fixtures, the oracle and the scans move into the tool's directory, since they name the old words. Restore across the rename is struck.

~~**Before 07100 is written,** the contract's first commit adds a fixture and its oracle, and nothing else.~~ Done at a9f3cbf and ruled by R112 ([results](rename-step-results.md)). Under R113 the same order holds for the tool: the inputs and the regenerated oracle come before the tool's rewrite body exists (section 8).

The fixture's description stands as built at contract 1; under R113 it is the tool's input (R113c).

**The fixture.** `scripts/make-upgrade-fixture.sh --slice followup` extracts 5d2272e, the follow-up's confirmed commit, with `git archive`. It writes `internal/apitest/testdata/followup-world.json` at migration 07003 for `TestUpgradeFromFollowupWorld`. As for the earlier slices, it builds that commit's own binary and runs its own demo, `demo/slice-2b-followup.sh --engine sqlite --keep`: its ten steps already leave an approved and a denied enrolment request, a request picked up from another install (`machine_mismatch`), an approved `config.change` and `machine.update` proposal, a grant used twice and revoked with cascade, and the flood's security events. Then, through that commit's own API and CLI, it adds:

| What | Shapes and states |
|---|---|
| **Proposals** of every proposable operation: `principal.create` (agent), `member.add`, `.update`, `.remove`, `machine.add`, `.update`, `.revoke`, `config.change` | Each pending, approved (stamped), denied and withdrawn. A `machine.add` approved and collected, and one approved and not collected. Expired ones are pending rows read past `expires_at`: the test reads them at the fixture's time and again 8 days later |
| **Grants** | One live with uses: a connection for an existing agent, a new agent, an existing member's added role. One revoked with cascade (the demo's) |
| **Enrolment requests** | Pending, approved and picked up, approved and never picked up (reads `pickup_expired` once its deadline passes), denied. An expired one is a pending row read past its expiry |
| **Connections** | One with each permission set: read; read and write; with decide; with propose; with provision. One never enrolled. One revoked, whose session ended `machine_revoked`. One with a workspace removed by an admin of only one. One whose session ended `scopes_narrowed` |
| **Principals** | An agent disabled and enabled again (`principal.updated` of an agent). A human whose display name changed (`principal.updated` of a human, which must stay as it is) |
| **User text** (PS-03) | A config with a role and a label named `machine`. A ticket summary, a note's body, a decision option and an answer containing the word "machine" and the text `"machine": 1` |
| **Keyed calls** | `machine.add`, `.update` and `.revoke` with idempotency keys, within the 7 days their records last |
| **A quiet workspace** | A second workspace with tickets and decisions and no proposal, whose head must not move |
| **A configuration directory** | One enrolled agent's directory, a throwaway world's, kept beside the fixture for the configuration test (ruling 6). Its token is an accepted throwaway secret, like lead's password today: it opens nothing but that fixture's world. The names check and the pre-push scan look for names and paths, not tokens. Git does not keep its 0700 and 0600 modes, and its `credentials.json` names the fixture run's loopback URL, which `baton session start` insists on (`cli/session.go:174` to `:179`; `configdir.go:151`, `:182`, `:318`). So every user copies it to a temporary directory, sets 0700 and 0600, and rewrites `server` in the copy to the world it serves, a key ruling 6 does not protect (RS-C15) |

It refuses to write a fixture that names a local path, this host, its user or an email address, as it does today.

Under R113 the quiet workspace's head **does** move: every event's hash changes (ruling 19). It still shows that a stream with no matched payload changes only its actor records and hashes.

**Where the inputs go.** B2's first R113 commit moves, unchanged, `slice1-world.json`, `slice2a-world.json`, `slice2b-world.json`, `followup-world.json`, `followup-configdir/` and `followup-rename-oracle.json` (as the record of the old scope) from `internal/apitest/testdata/` into `tools/oneoff/rename/testdata/`; `scripts/rename-oracle.jq` into `tools/oneoff/rename/oracle/`; and the old worlds of `scripts/make-upgrade-fixture.sh` into `tools/oneoff/rename/make-old-worlds.sh` (T10). `internal/apitest/testdata/` then holds only converted files and `guardcases.txt`.

**Every fixture is converted** by the tool's `fixture IN OUT`, never by hand: the four worlds, and the configuration directory with `configdir` on a copy. The converted files keep their names in `internal/apitest/testdata/`. Their `meta` holds `migration`, `events` and a `note`, and nothing else (ruling 34; RT2-17): `source_commit`, `source_short` and `made_by` would name a script and a commit that no longer produce the file once the tool is deleted (R114a, R114c). `fixture` writes the `note` from a fixed text in `tools/oneoff/rename/notes/`, describing the world as it is and saying nothing of a conversion, so no file is edited by hand. The residue scan reads `meta`, so a note never quotes the world's user text and names neither word ("a label and a ticket title that hold the words the scans look for" is as far as it goes). `logins` is kept. The provenance goes in the results instead: each input's source commit, its SHA-256 and the tool's report. The upgrade tests identify a fixture by its file name and `migration`, not by `source_short` (`upgrade_test.go:49` to `:53`, `:122`; B1). B3 converts them; the tool's test proves each equals the oracle's statement.

**What the upgrade tests become.** There is no cross-rename upgrade. Each `TestUpgradeFrom…World` loads its **converted** fixture into a database built with the edited migrations up to the fixture's own version (`loadFixture`, `upgrade_test.go:192`). So slice 1's still upgrades from 01001, 2a's from 05003 and 2b's from 06003, through 05000 to 07003 under the clean names; then each test verifies every chain, runs every check and serves the world, as today. The follow-up's loads at 07003, verifies and serves. ~~`--plan` ends with 07100; `baton migrate` applies it; one `history.rewritten` per changed stream.~~ Struck by R113: 07100 does not exist.

**The oracle, regenerated** (R113c). `tools/oneoff/rename/oracle/oracle.jq`, which was `scripts/rename-oracle.jq`, reads each **old** fixture and writes its expected conversion, `oracle/<fixture>.json`, for all four. It follows 2.3's column rule, as amended, and states:
- for every event: its new `type`, `object_type`, payload and actor record, by stream and sequence number, and whether its payload is kept byte for byte;
- every row of every table, under its new table and column names, with R1 to R7's values;
- the report's counts (3.2 step 7), by R112a's definition with the actor record added;
- no hash (R112e's G1). The test takes `payload_hash`, `prev_hash`, `hash`, `head_hash` and `body_hash` from the tool's output and proves them with `check.Verifier` and `core.ProposalHash`.

`TestToolMatchesOracle` compares the tool's `fixture` output with the oracle's for all four fixtures, each rewritten payload and actor record byte for byte with `canon.Marshal` of the oracle's value. RS-I10's reason stands: the verifier checks only that `payload_hash` is the hash of the stored bytes, so a rewrite through `encoding/json`, which escapes `<`, `>` and `&`, would otherwise pass.

**Why it is independent of the tool** (R112's rules, unchanged):
- **A different author.** B2 writes the oracle; B3 writes the tool. B3 never edits the oracle or its jq program, and B2 never reads the tool's tables while writing it.
- **A different source.** It is written from this plan's section 2, not from the code.
- **A different language.** jq over the fixture's rows, not Go.
- **Written first.** It is committed before the tool's rewrite body exists, so it cannot be fitted to the tool's output.

R112's definitions stand: R112a (the counts, with the actor record added), R112c (the row decides a person's or an agent's type, for E7 to E13 and for P8), R112d (the user-text allowlist), R112e's G1, G5, G6 and G8, and R112f's four untaken paths, which become the tool's unit cases. G4's kept directory moves to `tools/oneoff/rename/testdata/followup-configdir/`; its converted form stays at the old path. G2 and G3, the `--plan` line and `history.rewritten`'s count, fall with 07100.

When the oracle and the tool disagree, the triage reads section 2. A gap in it is a plan gap, which the coordinator rules on (R90).

**The regenerated oracle is checked independently, as R112 did** (ruling 33; RT2-12). It covers four fixtures, P13 to P21 (the actor record alone is in 1,308 of 1,316 events), R3's walk and R6 to R8, so one reader's reading of section 2 is worth more than before. Before B3's rewrite body lands, a second reader, neither B2 nor B3, writes its own implementation of 2.2 to 2.4 and R3's table from this plan alone, runs it on the four fixtures, diffs its output with the oracle's, and checks a sample of statements by hand. The result goes in the results; each difference is a plan gap the coordinator rules on (R90).

**The residue scan, independent of section 2** (RS-I09, amended by R113). `tools/namescan/residue_test.go`, B2's, reads no rename table, and names no word: it matches by fingerprint, as the tree scan does (section 7), so it stays after the tool is deleted (R114c). It forbids **both words, case-insensitive, as any substring**, everywhere in the data except user text:
- every table, column, index, constraint and trigger name (SQLite's `sqlite_master`; PostgreSQL's catalogs), and every JSON fixture's table and column keys and its `meta`;
- every key, at any depth, and every string value, of every event's payload and actor record, and of every JSON column (`proposal.params` and `body`, `idempotency.target` and `response_body`, `session.acting_roles` and the rest), except where the allowlist makes a key user text (R117a, R118);
- every other text column, whole.

Ids, tokens and hashes cannot match by chance: Crockford's base32 has no I, L, O or U, and hashes are hex.

**Its allowlist is exact, and lives in the code** (ruling 14; RC2-04, RT2-21; R117a; R118). `tools/namescan/allowlist.go` is the table, in the new names, since the scan reads converted data. It has two parts:
- *Rows*: a table, a column, and where in a JSON column;
- *Payloads*: an event type and its paths.

A place lists where a string may hold either word. The allowlist covers every place a chosen name is copied (R117a): handles, display names, workspace keys and the ticket, decision and proposal keys built from them, host labels, labels, a config's type, state, kind and role names, and every free-text field.

A place whose last segment is `*` makes the **key** there user text too, as with a config's field names, a ticket's field names and `session.started`'s `acting_roles` keys. `**` and `@name` never free a key. Every other key is a name the scan may forbid.

The allowlist was built from the schema's free-text columns, a walk of every payload path in the four fixtures, and every API field that stores a chosen name. Adding a place needs the coordinator.

`TestAllowlistCoversTextFields` (B2's, in `tools/namescan`) keeps it complete as features are added. Every field in `internal/api` tagged `lint:"text"` or `lint:"json"`, and every `lint:"identifier"` field whose pattern is a chosen name (172 today), maps to a place for each row or path it is stored in, or is listed in the test as never stored, with why.

**It runs** on every converted fixture, on both engines after loading, and, with `BATON_RESIDUE_DATA=DIR`, read-only on a data directory: on the owner's rehearsal copy, and at the cutover on CHECK and on DIR (5.1). At the contract's first stage it is checked against all four fixtures as the oracle states them, so a gap shows before the build. `check` prints the owner's user-text counts by path before any copy is converted (3.9). ~~Values are matched whole, not as substrings, so user text that contains the word "machine" never matches.~~ Struck by R113: outside user text, no substring may match.

The tree scan, which reads the code, is section 7's.

~~**Restore (R109g #26, RS-I15).** Slice 5's restore migrates `UpTo` the export's version, so an export from before this step runs 07100.~~ Struck by R113b: restore never runs a rename. Slice 5's restore handles only exports made after this step, and `UpTo` is not built.

## 5. Existing installs and clients

> **R113:** 5.1 is rewritten for the tool, and the coordinator runs `launchctl` itself (the owner allowed it on 2026-10-16), still never leaving the server stopped. 5.2 is rewritten: configuration directories are converted once, not kept. 5.3 follows them.

### 5.1 The owner's upgrade

> ~~**Amended by R111c:** the launchctl steps (R1, R4, C2 and C9) may be the owner's to run with `!`.~~ Struck by R113c: the owner allowed the coordinator to run `launchctl` for upgrades. R111c's other rules stand: the rehearsal and the cutover are each scheduled when the owner is at a screen, and R1 never starts unless R4 can follow at once.

> **Revised for the R113 reviews** (RT2-01 to RT2-05, RT2-10, RT2-11, RT2-13, RT2-19; rulings 13, 30 and 32). Each stop is one detached script that makes every comparison itself and restores on any failure. The rehearsal's stop only proves the lock free and copies. Comparisons are logical digests, made by the tool before it commits. The schema comparison and the residue scan run at the cutover too. The restore is one procedure, with a point of no return after it. Binaries are swapped by rename, and old-format data is inventoried before the tool goes.

The owner's database is a SQLite data directory at 07003: the follow-up's upgrade was done on 2026-10-13, after a trial on a copy, with a backup kept (owner-sync). The coordinator runs this with the owner after the step is confirmed and merged, **right after the merge** (ruling 32). Any surprise on the live data stops for the owner (R90), with the server serving.

It has two parts (RS-I22). The **rehearsal** converts a copy while the owner's server serves; it stops the server for under a minute, to take the copy. The **cutover** comes later, after the rehearsal passed and the notice went out, and stops the server for a minute or two. No step waits for anyone with the server stopped: each stop is followed at once by its start, or by a restore and a start (owner-sync, 2026-10-13).

DIR is the data directory, LABEL the launch agent's label, PLIST its file and `<uid>` the owner's user id. OLD is the binary the plist runs today, its `ProgramArguments` path; NEW is this step's build; TOOL is the tool (3.9). "The poll" is: `launchctl print gui/<uid>/LABEL` and `GET /readyz` for up to 60 s; if either fails, `launchctl kickstart -k gui/<uid>/LABEL` and poll again; if that fails too, log it.

**Each stop is one script** (ruling 13; RT2-01). `tools/oneoff/rename/window.sh rehearsal` or `cutover` runs the steps marked *script* below. The coordinator starts it detached (`nohup`, in its own process group, its log beside BACKUP), so it finishes whatever happens to the session that started it: usage limits have stopped this project's agents mid-work three times, and Baton was once left down for nearly three hours while an agent waited (owner-sync, 2026-10-13). The coordinator reads its log. The script:
- runs its window's steps in order and makes every comparison itself, from the tool's JSON output, so no step waits on a reader;
- on any failure, on its deadline, or on a trap (EXIT, INT, TERM, HUP), runs the restore below, which ends with `enable`, `bootstrap` and the poll;
- ends its log with how the window ended: "served by NEW", "restored; served by OLD", or what failed;
- refuses to start unless TOOL's and NEW's commits are the merged commit, unmodified (3.2 step 7).

Its deadline comes from the rehearsal: three times what R7's conversion and R8's verify took on A, and at least 5 minutes. It is not a launch agent, which R111c refused as persistence, and leaves no state but its log. That it outlives the session is inferred, not run here; the tool's demo proves it against a stub `launchctl`: it ends the shell that started the script mid-window and checks the script still finishes, and that a deadline restores and restarts. One case it cannot cover is a reboot of the Mac mid-window, which leaves the launch agent disabled. The owner is at a screen for both windows (R111c), and owner-sync gives the remedy: the restore's steps if C7 had run, then `launchctl enable gui/<uid>/LABEL` and `launchctl bootstrap gui/<uid> PLIST`.

**Before either window,** with Baton serving: build TOOL and NEW from the merged commit with `go build`; prebuild the residue scan (`go test -c -o <scratch>/namescan.test ./tools/namescan`); and make FRESH with NEW `baton migrate --data FRESH` on an empty directory. Nothing is built while Baton is stopped (RT2-05).

**Rehearsal, with the server serving.**

| Step | Command | Expect |
|---|---|---|
| R1 | *script:* `launchctl disable gui/<uid>/LABEL`, then `launchctl bootout gui/<uid>/LABEL` | The server stops; neither KeepAlive nor a login starts it (RS-I04) |
| R2 | *script:* TOOL `check --lock-only --data DIR --wait 60s` | The lock is free, so the server has exited. Nothing else is read: the full verify runs on the copy (R6), so the stop stays short (RT2-19) |
| R3 | *script:* copy DIR whole to REHEARSAL, dated, beside it: `baton.db`, with `-wal` and `-shm` when present | — |
| R4 | *script:* `launchctl enable gui/<uid>/LABEL`, `launchctl bootstrap gui/<uid> PLIST`, the poll | OLD serves DIR again, unchanged. Down for under a minute |
| R5 | Copy REHEARSAL to A, B and C. REHEARSAL itself is never opened, since a read-only SQLite open may still checkpoint its WAL (`store.go:146` to `:159`, RS-I17) | — |
| R6 | TOOL `check --data A`, kept as A.check.json; then, once it has exited, OLD `baton audit verify --data A` | Every chain verifies, by the tool's parity checks and by the old binary's. The before-digests, the user-text counts by path and the configs naming the wait kind print (RC2-04, R8). Note each stream's head: the baseline |
| R7 | TOOL `convert --data A --report A.json --expect-before A.check.json`, timed | The chains verify first; the report's old heads equal R6's |
| R8 | NEW `baton audit verify --data A`, timed | Every chain and **every check** passes, the module checks included (RS-I01); each head equals the report's new one |
| R9 | TOOL `convert --data B --expect-before A.check.json --expect-after A.json` | It commits, so B's conversion equals A's, table by table, heads included (RS-I02, RT2-04) |
| R10 | TOOL `schema-diff A FRESH`; `BATON_RESIDUE_DATA=A <scratch>/namescan.test -test.run TestResidue -test.count=1` | Equal schemas; no old word outside user text (RS-I09, RT2-05) |
| R11 | NEW `baton serve --data C --listen 127.0.0.1:<spare port>`, C being unconverted; then OLD `baton serve --data A --listen 127.0.0.1:<another spare port>` | Each exits non-zero at start, naming the missing table (`actor`, then `principal`), and neither writes (3.2). The spare ports mean that, were either to start, it would not take the live server's agents (RS-I05) |
| R12 | NEW `baton serve --data A --listen 127.0.0.1:<spare port>`. Copy one of the coordinator's configuration directories to COPY, run TOOL `configdir COPY`, set `server` in COPY's `credentials.json` to A's URL, then `baton --config-dir COPY session start`, `baton --config-dir COPY call connection.list` and `baton --config-dir COPY call machine.list`. The web check signs in in a private window, never in the owner's usual browser profile | The session starts from the converted directory with its old `bt_m_` token; `connection.list` answers; `machine.list` fails with "no operation", exit 1; Team loads. The live directory is never touched, and the live sign-in cookie, which is host-only and port-blind (`auth/web.go:77` to `:80`), is never replaced (RS-I05) |
| R13 | Stop A's server; delete A, B, C and COPY. Keep FRESH for the cutover | — |

The module checks have never run against the owner's database: before this step, `audit verify` did not run them. A failure at R8 may therefore be older than the conversion. It is triaged under R90, with the server serving, before any cutover. OLD's `audit verify` lacks those checks, so R6 and R8 together are the baseline. ~~NEW skips them while 07100 is pending, and 07100 cannot import `check`.~~ Struck: nothing is pending.

**Cutover, short, after the notice (5.3).**

| Step | Command | Expect |
|---|---|---|
| C1 | Agents, the coordinator's and another session's, stop their watchers, run `baton session end`, and leave no enrolment in flight (RS-I06, RS-I07). The coordinator lists its own configuration directories (5.2) | Confirmed on each session's ticket |
| C2 | *script:* `launchctl disable gui/<uid>/LABEL`, then `launchctl bootout gui/<uid>/LABEL` | The server stops and stays stopped |
| C3 | *script:* TOOL `check --data DIR --wait 60s`, kept as C3.json | No server holds DIR (a server still shutting down is waited for: the lock is non-blocking, `store/instancelock_flock.go:22`); every chain verifies; the before-digests |
| C4 | *script:* copy DIR whole to BACKUP, dated, beside it: `baton.db`, with `-wal` and `-shm` when present. BACKUP is never opened again. Copy BACKUP to CHECK | — |
| C5 | *script:* TOOL `convert --data CHECK --report CHECK.json --expect-before C3.json`; NEW `baton audit verify --data CHECK`; TOOL `schema-diff CHECK FRESH`; the residue scan on CHECK | As R7, R8 and R10, on data written since the rehearsal (RT2-05). Any failure restores and stops for the owner |
| C6 | *script:* install NEW by rename: `mv` OLD to `OLD.prev`, copy NEW to a temporary name in OLD's directory, and `mv` it to OLD's path. Then `<that path> version` | It prints `0.2.0-dev` and the merged commit. Copying over an executable in place can leave a stale cached code signature on macOS, and the next exec is killed (RT2-13; from platform documentation, not run) |
| C7 | *script:* TOOL `convert --data DIR --report <DIR's report, kept with BACKUP> --expect-before C3.json --expect-after CHECK.json` | It commits only if DIR is unchanged since C3 and its conversion equals CHECK's, table by table (RS-I04, RT2-04) |
| C8 | *script:* NEW `baton audit verify --data DIR`; TOOL `schema-diff DIR FRESH`; the residue scan, read-only, on DIR | Every chain and every check passes; equal schemas; no old word outside user text |
| C9 | *script:* `launchctl enable gui/<uid>/LABEL`, `launchctl bootstrap gui/<uid> PLIST`, the poll | The server serves; the web loads. Its first good `/readyz` is **the point of no return** (below) |
| C10 | After the script: the coordinator runs TOOL `configdir` on each of its own directories and starts new sessions with NEW. Another session runs its one-line command (5.2) and starts new sessions. Scripts and watchers switch to the new names. The owner reloads every open Baton tab, the phone's included (RS-I07) | Every session starts from a converted directory with its old token; every page speaks the new names |

**The restore** (RT2-02). There is one. The script runs it on any failure from C2 until C9's first good `/readyz`; after that it runs only if the owner chooses a rollback. Before C7, DIR is unchanged (C3 to C5 write nothing to it), so only steps 5 and 6 apply. From C7 on, all six, in order:
1. If C9's `bootstrap` has run: `launchctl disable`, then `bootout`, then TOOL `check --lock-only --wait 60s`. KeepAlive restarts a server within about 10 s, and one started into a missing or half-copied DIR does not fail: it makes the directory (`app/app.go:95`), migrates an empty database (`store/store.go:129` to `:139`) and writes a setup link (`identity/account.go:641` to `:652`), so a fresh, empty Baton would serve at the owner's URL.
2. Move DIR aside whole, renamed and dated, and keep it for triage. Never delete it.
3. Copy BACKUP whole to DIR's path, so that DIR holds exactly BACKUP's files and no `-wal` or `-shm` of its own. A converted WAL left beside a restored database would be replayed onto it at the next open (SQLite runs in WAL mode, `store/store.go:149`; the replay is inferred from SQLite's WAL design, not run).
4. TOOL `digest --data DIR`, whose digests must equal C3's before-digests.
5. If C6 has run: put OLD back by rename (`mv OLD.prev` to OLD's path), then `<path> version`.
6. `launchctl enable`, `bootstrap`, the poll.

OLD would not serve a converted DIR (3.2), but the restore comes first anyway, so OLD meets only its own data, and its `baton migrate` never sees a converted one. Then stop for the owner, with the server serving.

**The point of no return** (ruling 13; RT2-03) is C9's first good `/readyz`. From then on NEW writes to DIR: the owner's actions, agents' sessions, and enrolments that issue `bt_c_` tokens. C10 converts directories, which OLD cannot read (`cli/configdir.go:249`). So from then on we **fix forward**, with Baton serving. A rollback is the owner's decision. It loses every write since C4: each stream's events after its C3 head, which the coordinator lists by sequence number, and every token issued since C9, whose agents must enrol again. If the owner chooses it, every agent ends its session, the restore runs in full, and every converted configuration directory is put back from its `.bak` (5.2). The notice says so (5.3). The choice stays open until the commit that records the cutover, which closes it; the `.bak` files go then (ruling 31).

**If C10 fails for one directory** (RT2-10), Baton keeps serving. Triage the cause, fix the tool if needed, and run `configdir` again: it is atomic, so the directory is either as it was or converted (5.2). Never enrol again, and never put the old file back while NEW serves: the new CLI cannot read it, and the old CLI gets `426 client_too_old`.

**Old-format data outlives the tool** (ruling 32; RT2-11). BACKUP, REHEARSAL and the earlier backups that owner-sync's "To reverse" cells name (the follow-up's and slice 2b's) are in the old format, which NEW cannot serve, and the tool is deleted at the cutover's record (R114c). So:
- **before the commit that records the cutover,** the coordinator lists every Baton data directory and database on the Mac. For each, it either converts a copy with TOOL and verifies it with NEW's `audit verify`, or keeps a built TOOL beside it, with TOOL's commit. It records in the results how to rebuild TOOL from git, and updates owner-sync's rollback cells to match;
- **between the merge and the cutover,** no binary built from a commit at or after the merge is installed for the owner: it would fail at start on the owner's data, and KeepAlive would restart it in a loop. The README's upgrade section is right for every database but the owner's unconverted one. Hence the cutover right after the merge.

### 5.2 Configuration directories (rewritten for R113)

~~**By default (ruling 6, PS-12):** the configuration file's keys are internal storage, like table names, and keep their names.~~ Struck by R113 with old ruling 6: the keys are renamed, and the tool converts every directory once.

**What `configdir DIR` does,** in place, **atomically per directory and under the directory's lock** (ruling 31; RT2-09, RT2-10). The CLI holds the directory's `.lock`, an exclusive `flock`, for `session start`, `session end` and `enroll` (`cli/configdir.go:57` to `:76`), because two writers once lost a token (finding cli-concurrent-starts-orphan). `credentials.json` holds the only copy of the connection token (`:83` to `:89`). So:
1. it takes `.lock` as the CLI does, and refuses if another command holds it past a short wait;
2. it decides **per file** whether that file is already converted, and reads every file it will change; a file it cannot read is refused, naming it, and nothing is written;
3. it writes each converted file to a temporary file in DIR at 0600, and fsyncs it;
4. it links, or copies, each original to `<name>.bak` at 0600, and fsyncs it; an existing `.bak` with other content is refused;
5. it renames `session.json`'s temporary file over it, then `credentials.json`'s **last**, and fsyncs DIR.

So a run stopped at any point leaves `credentials.json` either as it was or converted, never missing, and a second run finishes the job. The conversions:
- `credentials.json`: the key `machine` becomes `connection`, and `machine_token` becomes `connection_token`. The object under `connection` (an `api.ConnectionEnrolled`: `id`, `agent`, `host_label`, `workspaces`, `responsible`, `version`) and the token keep every byte, their `m_` and `bt_m_` letters included (RS-I19). `server`, `ca_file` and `install_id` are untouched.
- `session.json`, when present: `credential`'s value `machine_token` becomes `connection_token`, `session.machine` becomes `session.connection`, and `session.principal` becomes `session.actor` (L5, L8). C1 ends every session first, so this only keeps the file readable.
- `install-id`, and `request.json` (written only with a guard off, `cli/enroll.go:362`), name neither word and are left alone.
- A directory whose files are all converted is left as it is, and the tool says so.

**The `.bak` files** (RC2-09) keep the old keys and a copy of the live token, so each is written at 0600 and deleted once it can no longer be needed: when the commit that records the cutover is made, since until then the owner may choose a rollback, which puts every directory back from them (5.1). Each directory's owner deletes its own: the coordinator its own, at that commit; another session its own, when the coordinator's last note asks it (5.3), and the results record its reply.

`TestConvertedConfigDirStarts` (was `TestConfigDirFromFollowupStillStarts`; RS-C15): a copy of the converted kept directory, with 0700 and 0600 modes and `server` rewritten, starts a session on a converted world. `TestConfigDirConverted` is the tool's (section 7).

**Whose directories.**
- **The coordinator's own:** one per connection it runs from; R96 counts three, one per workspace it works in. It lists them at C1 from its own notes, and converts each at C10. No path is written here.
- **Another session's:** that session converts its own, with one command, which the notice gives with TOOL's place on this Mac:

  `<TOOL> configdir "<its configuration directory>"`

  the directory it passes as `--config-dir`, or `$BATON_CONFIG_DIR`. If it runs the new CLI on an unconverted directory first, `baton session start` exits 4 with "credentials.json holds no server or connection token" (L4); the fix is the command above, never a new enrolment, which would spend an admin's approval and leave the old connection's token unused.
- **The fixture's:** converted by B3 into `internal/apitest/testdata/followup-configdir/` (section 4).

**What changes for agents after the upgrade:**
- ~~`credentials.json` still holds `machine` and `machine_token`; the new CLI reads exactly those keys.~~ Struck: it holds `connection` and `connection_token` once converted.
- The names agents send change. `baton call machine.list` now fails in the CLI with `no operation "machine.list": baton ops lists them`, exit 1. A script or watcher that names an old operation, route or field must switch to 2.1's names; `baton ops` lists the new ones.
- A binary built before this step cannot read a converted directory: it exits 4, finding no `machine_token`. With an unconverted one it gets `426 client_too_old` at `baton session start`, naming `0.2.0-dev` (R5, ruling 5). The fix is the new binary and the command above.

**Sessions and pages that outlive the restart** (RS-I07). Sessions are rows: a restart does not end them, and `min_client_version` is read only at `session.start` (`identity/session.go:46`, `:66`); the server never reads `Baton-Client`. So an agent that kept a session started with the old binary would map `machine.list` to `GET /v1/machines`, now a bare 404, while unrenamed operations kept working: a partial, silent break. A browser tab loaded before the upgrade, the owner's phone included, keeps the old pages and calls `/v1/machines` and `/v1/principals?kind=agent`, which get 404 (`index.html` is served `no-cache`, `httpapi/ui.go:115` to `:131`, which helps only on a reload). Hence C1's `baton session end` and C10's new sessions and reloaded tabs, and the notice says so.

**An old `baton enroll` after the upgrade** (RS-I06). `connection.enroll` keeps `POST /v1/enroll`, so an old binary still reaches it, and the answer's `machine_token` is now `connection_token` (F3). The old CLI checks the token only after the server has spent the code (`cli/enroll.go:151`), so it would leave a connection enrolled with a token nobody holds. `min_client_version` is checked only at `session.start`. So:
- `ConnectionEnrollBody` gains a required `client_version`. An old CLI never sends it, and Huma refuses its body with 422 before the code is read;
- with the field present, `connection.enroll` refuses a version below `min_client_version` with `426 client_too_old`, also before the code is spent;
- `TestEnrollNeedsClientVersion`: an enrolment without `client_version`, and one at `0.1.0-dev` on an upgraded database, both leave the code unspent;
- C1 and the notice ask that no enrolment be in flight across the upgrade.

~~**If ruling 6 renames the keys instead,** each directory's owner renames the two keys by hand or enrols again.~~ Struck: that is now the plan, done by the tool, with no hand edit and no new enrolment.

### 5.3 The notice to other sessions

> **R113:** the notice gives the configuration-directory command instead of "they keep working". Its review added the error not to obey, the point of no return and the `.bak` files (RT2-03, RT2-09, RC2-09).

Before R1, before C1, again after C9, and last when the cutover is recorded, the coordinator writes a note in Baton itself, on the ticket each other session's watcher follows in its own workspace. The note never names that session's project. It says:
- when Baton stops, and for how long: under a minute for the rehearsal's copy, a minute or two for the cutover;
- before the cutover: stop watchers, run `baton session end`, and leave no enrolment in flight;
- that operations, routes, events and fields are renamed, linking this plan's section 2;
- that the binary must be the new one, since an old one cannot read a converted directory, and gets `426 client_too_old` at `session start` and 422 at `enroll`;
- that a session started before the upgrade must be ended, and a new one started with the new binary; until then renamed calls get 404;
- that each configuration directory is converted once, with 5.2's command and TOOL's path on this Mac, after Baton is back and before the next session; tokens keep working, so no one enrols again. ~~That configuration directories and tokens keep working (or, under ruling 6's alternative, the one-time edit).~~ Struck by R113;
- in plain words: if `baton session start` says "holds no server or connection token", run that command; **never enrol again** during the cutover;
- that once the new Baton is up we fix forward, and a rollback, the owner's call, would end every session and put every directory back from its `.bak`;
- in the last note, once the cutover is recorded: delete the two `.bak` files `configdir` left (`credentials.json.bak`, and `session.json.bak` if present), and reply on the ticket when done;
- that a script calling `machine.*` or `principal.*` fails with "no operation", and what to call instead.

## 6. The two server items from the polish batch

> **R113:** both stand. Read `PrincipalView` as `PersonView`, `principal.list` and `principal.get` as `person.list` and `person.get`, `principal.reset_link` as `person.reset_link`, and `TestPrincipalInvitationState` as `TestPersonInvitationState`. "07100's risk" in the table reads "the tool's"; 6.2's last line changes below.

| Item | Decision | Why |
|---|---|---|
| **1. Pending invitations** (R102; audit F32): `PrincipalView` cannot say whether a person's invitation is still unused | **In this step** | This step already rewrites `principal.*` and `PrincipalView` (ruling 3) and regenerates the API once. The field is a read, computed from the person's credential rows: no event, no migration, no floor path, so it adds nothing to 07100's risk. Team's *Waiting for you* slot and the *Pending* chip exist already and wait only for it. The proposals step adds request rows, not invitations |
| **2. The confirmation flag** for powerful permissions (R95(a) as revised): `machine.add` and `machine.update` take none, so the confirmation is the page's alone | **In this step** | R95(a) says "the server still refuses without it", and today it does not: a gap in a server rule, not a UI wish. The step changes both operations' bodies and paths anyway, so the API changes once. The proposals step builds on the flag at once: PS-14 for `scope.request` approvals, PS-19 for `connection.join`. It copies `enrolment.approve`'s `confirm`, so the pattern is proven |

Both are cut lines (section 9): if either threatens the step, it moves to the proposals step, and that plan says so.

**6.1 The field.**
- `PrincipalView` gains `invitation`: `pending` while an invitation link is unused and unexpired, `expired` once the latest one expired unused, and absent once the person has set a password.
- With `pending` comes `invitation_expires_at`.
- `principal.list` and `principal.get` return it to whoever sees the row: an operator, or an admin for the people in its workspaces.
- On Team, *Waiting for you* lists pending invitations. An operator gets *Reissue link* (`principal.reset_link`); an admin is told to ask an operator. The *Pending* chip counts them, and Server admin shows *invited* (F32).
- Test `TestPrincipalInvitationState`, guard `invitation_pending`.

**6.2 The flag.**
- `connection.add` and `connection.update` take `confirm`: a list of `decide`, `propose` and `provision`. Each of those powers the change adds must be listed. For `connection.add` that is every one in `scopes`; for `connection.update`, every one not held before.
- A change missing one gets `422 confirmation_required`, naming what is missing, with the code's existing fix.
- `ProposalBody()` clears `confirm`, as it clears `proposal`, so stored bodies and hashes do not change. On a proposal's approval, the approver sends it.
- The events do not record `confirm`: the powers confirmed are exactly those `scopes` adds, which the event already holds, so `connection.added` and `.updated` keep one shape across the conversion (2.3, RS-I25). ~~"across 07100"~~ (R113).
- Taking a power away needs nothing. `provision.connection_add` is unchanged: a grant's ceiling never holds `propose` or `provision`.
- The web already confirms at *Save* (`PermissionConfirm`); it now sends `confirm`. The proposal card on `/p/:key` shows each added power's consequence and sends `confirm` with its single *Approve*, as the `/approve` card does (R92, R95(a)).
- Test `TestConnectionPowersNeedConfirm`, guard `connection_confirm`; Vitest guard `ui_connection_confirm_sent`.

## 7. Tests and guards

> **R113:** 07100's tests become the tool's, in `tools/oneoff/rename/`, on both engines. The explicit mechanism's, the newer-database refusal's, the record's and the actor edge's tests are struck. `TestNoOldNames` becomes one scan of every tracked file and, with the residue and bundle scans, moves to `tools/namescan/`, where they match by fingerprint and name no word, so they outlive the tool (R114c). The upgrade tests load converted fixtures. The rename demo is the tool's.

> **The R113 reviews** add: verify-first's parity cases and the proposal-hash case; the digest, `schema-diff`, wait-kind and atomic `configdir` tests; the shapes test over every changed type and JSON column; Playwright 98 and a Vitest case that name no word; the tree scan's exception narrowed to four files; the allowlist's completeness test; the window script in the demo (RC2-06, RC2-07, RT2-04 to RT2-10, RT2-21).

> **R112c and R112f** (kept, now the tool's): `TestToolRedactedEvent` covers a redacted agent's and a redacted person's `principal.created`; hand-built cases cover R3's fallback by handle, `grant.cascaded`, idempotency records of `machine.list`, `.get`, `.reissue_code` and `.enroll`, and a redacted event of each renamed type. **R112d:** the residue scan's allowlist holds ticket labels and the configuration inside a proposal's body (section 4).

Every database test runs on both engines and fails with its guard off. Each guard case is added to its package's `guardcases.txt` with the test it fails; the tool has its own.

**The tool's tests** (`tools/oneoff/rename`, B3's; deleted with the tool at the cutover's commit, R114c):

| Test | Guard | What fails with the guard off |
|---|---|---|
| `TestToolRefusesTamperedChain` (PS-06, RS-I14; was `TestRenameRefusesTamperedChain`): table-driven; its requirement is parity with `check/verify.go`, one case per break it detects, plus the tool's own: an edited payload; an edited `type` or `object_type`; an actor column that disagrees with the actor JSON; a deleted event, leaving a gap; a head naming the wrong hash; an event past the head; a time that runs backwards; a redacted event whose payload is not the marker; a redacted event no later `redaction.applied` names; an event whose `workspace_id` names no stream (RT2-06); a proposal row whose `body` was edited after its hash, and one whose `operation`, `params` or `body` differ from its `proposal.created` (RT2-07). In each, `check` and `convert` stop, every table stays byte for byte as it was, and `fixture` writes nothing | `rename_verify_first` | The tool skips its verify, rewrites the tampered event, and the result verifies |
| `TestConvertedEqualsFresh` (3.8): equal schemas on both engines, and the database and JSON paths give the same rows | `rename_schema` | One index keeps its old name |
| `TestToolMatchesOracle` (section 4): for each of the four fixtures, the `fixture` output equals the oracle's; its hashes are proved by `check.Verifier` and `core.ProposalHash` | `rename_rehash` | `prev_hash` and `hash` are left as they were |
| `TestToolProposalHash` (PS-05; was `TestRenamedProposalHashMatches`): for each proposable operation, the tool's `body_hash` equals `core.ProposalHash` of the decoded new input; a converted pending proposal is then approved end to end | `rename_proposal_hash` | `body_hash` is not recomputed |
| `TestToolLeavesUserText` (PS-03): the config, entry, decision, answer, label and reason texts containing "machine" keep every byte | `rename_absolute_paths` | The tool renames keys at any depth |
| `TestToolRedactedEvent` (PS-09, R112c): a redacted `machine.added`, a redacted agent's and a redacted person's `principal.created`, and their `redaction.applied`, built from rows, still verify, take their new types, and still name each other | `rename_redacted` | The redacted payload is renamed and rehashed |
| `TestToolRestoresTriggers` (PS-07, RS-I21): afterwards UPDATE and DELETE (and TRUNCATE on PostgreSQL) of `event` and `decision_answer` are refused; on SQLite each trigger's `sql` is byte-identical; `pg_trigger` lists all six | `rename_triggers` | `event_no_update` is not restored |
| `TestToolResponseBodies` (ruling 6): a converted record of a renamed operation refuses a retry with `422 idempotency_key_reused` carrying the rewritten answer and `target`; one of `entry.append` replays it; user text inside a body keeps every byte; `kind` is gone from people's and agents' answers; a connection operation's `target` holds `handle`; a body holding a key R3's table does not map stops the tool | `rename_response_bodies` | Bodies are left as recorded |
| `TestToolDigests` (ruling 30; RT2-04, RT2-16): `convert --expect-before` with one changed row in any table refuses before writing; `--expect-after` naming another conversion rolls back before COMMIT, leaving every table, trigger and the schema as they were; the report exists only after a commit; `digest` of a database equals its `check` before-digests | `rename_expect_digests` | `convert` commits whatever the digests say |

**Without a guard** (the tool's):
- `TestToolDeterministic` (RS-I02): two copies convert to byte-identical tables, heads included; two runs of `fixture` give the same bytes;
- `TestToolRollsBack` (PS-08): an unparseable matched payload makes `convert` fail, and tables, hashes, triggers, schema and goose's version are unchanged;
- `TestToolSecondRunNoop`: on its own output, "already converted", and nothing written;
- `TestToolRefusesOtherStates`: a database at 06003, or one holding `actor` beside `principal`, is refused, with nothing written;
- `TestToolChangesOnlyNames` (PS-11, RS-I10, RS-I11): every event column outside 2.3's rule, and every row value outside 2.4's, is unchanged, `version`, `updated_at` and `updated_by` included;
- `TestToolHashFieldsPinned` (ruling 19): the tool's new field list equals `store.Event.HashFields`'s keys, and its proposal hash `core.ProposalHash`;
- `TestToolNotImported` (3.9);
- `TestNameScanFingerprints`: `tools/namescan`'s stored lengths and SHA-256s are the two words' (R114c);
- `TestConfigDirConverted` (5.2; RT2-09, RT2-10): the kept old directory converts; a second run changes nothing; each `<name>.bak` holds the old file at 0600; a held `.lock` makes it refuse; a run stopped after each step (a fault injected between the renames) leaves `credentials.json` readable, old or converted, and a second run completes it; a `.bak` with other content is refused;
- `TestSchemaDiff` (3.8; RT2-14): `schema-diff` passes two schemas that differ only in index creation order, `sqlite_sequence`, goose's rows and `pg_dump`'s `\restrict` lines, and fails on one index name, one column and one constraint name;
- `TestToolWaitKindInConfig` (P21, R8; ruling 28): a hand-built config naming the wait kind `principal`, in `workspace.config`, a `config.changed` and a pending `config.change` proposal, converts to `actor` with every other byte kept; the workspace check then passes, and the proposal's `body_hash` is recomputed;
- `TestWindowScript` (5.1; RT2-01, RT2-02, RT2-13): `window.sh` against a stub `launchctl` and a fake server: a failure at each step from C3 to C8 restores in order and serves OLD; a deadline does the same; ending the shell that started it does not stop it; a stuck `bootout` is waited for; a failed `/readyz` leads to `kickstart -k`;
- R112f's hand-built cases (above).

**Struck tests**, each with why:
- ~~`TestServeRefusesExplicitMigration`, guard `explicit_migration`~~ — no explicit mechanism (R113b).
- ~~`TestFreshDatabaseRunsExplicit`, guard `explicit_fresh_db`~~ — the same.
- ~~`TestOpenRefusesNewerDatabase`, guard `newer_db_refused`~~ — no newer-database refusal (R113b).
- ~~`TestMigrationStateReadOnly`~~ — no `store.MigrationState`.
- ~~`TestMigratePlanSaysRewrite`~~ — no migration to describe; the tool's `check` prints its counts.
- ~~`TestRenameRecordsHeads`, guard `rename_history_event`; `TestHistoryRewrittenColumns`~~ — no record event (ruling 20).
- ~~`TestActorShownAsConnection`'s source test, guard `actor_edge`~~ — nothing maps at an edge (3.5). Its read half stays, below.
- ~~`TestRenameRaisesMinClientVersion`, guard `rename_min_client`~~ — R5 is the tool's: `TestToolMatchesOracle` states the instance row, and `TestEnrollNeedsClientVersion` and the upgrade tests meet the 426.
- ~~`TestRenameMigrationChains`, guard `rename_rehash`~~ — the guard moves to `TestToolMatchesOracle`; the upgrade tests verify every converted fixture.
- ~~`TestConfigDirFromFollowupStillStarts`~~ — becomes `TestConvertedConfigDirStarts` (5.2).
- ~~`TestImportGraph`'s new edge `store/migrations → canon` (PS-13)~~ — no migration hashes anything.
- ~~`TestNoMigrationBelowReleased` with 07000 to 07003 pinned at 5d2272e~~ — lifted, then re-armed with 18 clean files (3.7).

**Baton's own tests** (B1's unless noted):

| Test | Guard | What fails with the guard off |
|---|---|---|
| `TestPersonOpsArePeopleOnly` (RS-C07; was `TestPrincipalOpsAreHumanOnly`): `person.get` and `person.update` of an agent's handle get 404; `person.list` lists no agent; `person.create` cannot make one; `agent.get` of a person's handle gets 404, and `agent.list` lists no person; no refusal about an agent names `person.*` | `agent_split` | `person.get` returns agents |
| `TestConnectionPathOwnsID`: `/v1/agents/rev-1/connections/<impl-1's id>` gets 404 for get, update, revoke, confirm and reissue | `connection_handle` | The handle is ignored |
| `TestConnectionPowersNeedConfirm` (6.2): add and update without `confirm` for each power; a proposal approved without it | `connection_confirm` | The server accepts them |
| `TestPersonInvitationState` (6.1; was `TestPrincipalInvitationState`): pending, expired, and gone after acceptance; an admin sees it only for people in its workspaces | `invitation_pending` | The field is absent |
| `TestEnrollNeedsClientVersion` (RS-I06): an enrolment without `client_version`, and one at `0.1.0-dev` on a converted database, both leave the code unspent | `enroll_client_version` | The old CLI's enrolment spends the code |
| `TestConnectionProposalOnlyForProposer` (Q5, RS-C09; was `TestMachineProposalOnlyForProposer`): a `connection.add` proposal whose path names another agent is refused at creation and at approval, on `params.handle` | `proposal_own_connection` (was `proposal_own_machine`) | The proposal is accepted |
| `TestFloorSetOnlyGrows`, its pinned lists restated by 2.1's map, and `TestFloorUnchanged` (section 11) | `floor_pinned` (kept) | The floor shrinks |

**Without a guard** (Baton's):
- `TestActorShownAsConnection` (RS-C11), the read half: an agent's event read through `event.read?full=true`, a ticket, an entry, a decision answer, and `decision.get`'s `raised.by` and `changed.by` show `id`, `connection` and `connection_token`;
- `TestAgentUpdateKeepsDisplayNameAndEnable` (ruling 2);
- `TestActorEventsDeclared` (RS-C04; was `TestAgentEventsDeclared`; 2.2);
- `TestRenamedShapesMatchNewWrites` (RS-I25, R112e's G8; widened by RT2-08): for **every event type whose payload or actor record the tool changes**, renamed or not, and each writer, a converted fixture's event keys equal those the new code writes in-process, an approved write with an approved write; and likewise for the JSON columns R1 and R3 rewrite (`proposal.params` and `body`, `idempotency.target` and `response_body`), against what the new code stores for the same operation. Keys are compared recursively for the objects the API defines, never inside user text such as a config;
- `TestAuditVerifyRunsEveryCheck` (3.1, ruling 8);
- `TestChainHashGoldenVector` (`core/chain_test.go:37`), re-pinned once under the new field names and actor keys (ruling 19);
- `TestConvertedConfigDirStarts` (5.2);
- `TestNoMigrationBelowReleased` and `TestSlice1MigrationsUnchanged`, re-armed (3.7).

**`TestNoOldNames`, now one tree scan** (B2's, `tools/namescan/names_test.go`; RS-C03 amended). R113a forbids both words everywhere, so one scan of every tracked file (`git ls-files`, or a walk of the checkout when `.git` is absent) replaces the seven. It fails on either word, case-insensitive, as any substring, in any path or content. **It names neither word** (R114c): it holds each word's length and SHA-256, lowercases each file, finds candidate windows with a rolling hash, and confirms them with SHA-256, in one linear pass over about 7.5 MB. Its scope is the product, everything that describes Baton as it is (R114a), so the dated records of ruling 25 (`docs/phase-0/`, `docs/phase-1/review-log.md`, `docs/phase-2/`, `spike/`) are outside it (R114d). Within that scope:
- `tools/oneoff/rename/` is passed over until the commit that records the owner's cutover deletes it; from then on, nothing is (R114c);
- exactly four files are passed over in `internal/apitest/testdata/`: `slice1-world.json`, `slice2a-world.json`, `slice2b-world.json` and `followup-world.json`, which the residue scan reads instead, with its allowlist, since their user text (a label `machine`, a ticket titled with the word) is kept by PS-03 (ruling 11). Everything else there, `guardcases.txt` and the converted `followup-configdir/` included, is read as any file, so a key left in `credentials.json` fails (RC2-07).

Comments, prose, SQL, test names, guard names and descriptions, CSS classes and file names are all read. The old scans 1, 3, 5 and 7 (the registry, problem codes, CLI output and Go literals) are covered, since all they read comes from tracked source; scan 4, the migrated databases, is the residue scan's. A seeded case plants a stand-in word, with its own fingerprint, in a scratch file, which the matcher must report; the tool's `TestNameScanFingerprints` checks, while the tool exists, that the stored fingerprints are the two words'. Adding an exception needs the coordinator. ~~The allowlist of 2.10's exclusions: the pinned migrations, 07100's file, the stored credential kind's sites, the stored actor key's, `configdir.go`'s two tags, `App.tsx`'s redirect, the fixture script, the oracle, `testdata/`, `spike/` and `docs/`.~~ Struck by R113: none of them keeps an old name, but for the exceptions above.

**The bundle scan** (RS-C02, kept): `web/scripts/check-bundle.mjs` would have to name the words, so the scan of the built bundle moves to `tools/namescan/bundle_test.go`, by fingerprint. It reads `web/dist`, says it is skipped when no bundle is built, and `check-all` runs it after the UI build. Its seeded case plants the stand-in word in a scratch bundle.

**`tools/namescan`'s other tests** (B2's): `TestResidue` (section 4), `TestAllowlistCoversTextFields` (section 4; RT2-21) and `TestRecordedPages` (Playwright 98; RC2-06). Each has a seeded case and names no word.

**The existing upgrade tests** (`internal/apitest/upgrade_test.go`), restated for R113 (section 4):
- each loads its **converted** fixture at its own version with the edited migrations, identifying it by file name and `meta.migration`, not `source_short` (section 4; ruling 34); `--plan` lists every migration above it, up to 07003; `baton migrate` applies them;
- no event is added, and every stream's head is the converted fixture's;
- every chain verifies and every check passes; the fake clock starts at the fixture's last time plus 60 s (`:340`), as today;
- the table lists (`:88`, `:93`, `:100`) and every name the tests assert take the new words.

**`TestUpgradeFromFollowupWorld`,** on both engines (amended):
1. loads the converted fixture at 07003;
2. ~~checks that serving refuses~~ — struck: nothing is pending;
3. ~~checks `--plan` and migrates~~ — struck: nothing is pending at 07003; it opens and serves;
4. ~~compares with the oracle~~ — moved to `TestToolMatchesOracle`, which reads the same converted file;
5. verifies every chain, and runs every check;
6. reads the expired states at the fixture's time plus 8 days;
7. then works end to end: approves a converted pending `connection.update` proposal (with `confirm`), collects an approved `connection.add` proposal within its hour, starts a session from a copy of the converted configuration directory with its old `bt_m_` token (RS-C15), lists connections, adds a connection and checks its id is `c_…` and its token `bt_c_…`, and makes a person and an agent with `a_…` ids (ruling 21).

**Playwright.** R103 gives the proposals step 92 to 96. Slice 3 takes 100 to 109 (R84c as corrected). `web/e2e` holds 01 to 46, p01 to p22 and zz. So 97 to 99 clash with nothing:
- **`97-connections`:** on Team and Server admin, as lead:
  - add an agent (`agent.create`), then a connection with decide; the confirmation sends `confirm` to `/v1/agents/{handle}/connections`;
  - enrol it through the API helper; open *Details*; add propose (confirmed); revoke;
  - approve a `connection.update` proposal that adds decide from `/p/:key`, its card stating the consequence and sending `confirm`;
  - on Server admin, disable the agent and enable it again, through `agent.update` (RS-C05), and issue a person's reset link through `person.reset_link`;
  - ~~`/w/PA/admin/machines` still lands on Team (R102).~~ Struck by R113: the redirect goes (ruling 26).
- **`98-no-old-names`:** an operator, then PA's admin, walks every page on a desktop and a phone. It records every request's path, every JSON body and every page's visible text to a file in the run's temporary directory, and checks it recorded each page. `tools/namescan`'s `TestRecordedPages` then scans that file by fingerprint, so the spec names no word (R114c; RC2-06), and `check-all` runs it right after Playwright. No exception is needed: the e2e world is seeded only from tracked source (`web/e2e/support`, `internal/seed`), which the tree scan already keeps clean.
- **`99-pending-invitations`:**
  - an operator invites a person; *Waiting for you* lists the invitation with its expiry, the *Pending* chip counts it, and Server admin shows *invited*;
  - an expired one says so, with *Reissue link* for the operator only;
  - after acceptance it leaves;
  - PA's admin sees only PA's people.

**Vitest:**
- `lib/approvals.test.ts`: `PROPOSAL_ROUTES` and the approver rules under the new names;
- `ui_connection_confirm_sent`, a new guard: with it off, the page does not send `confirm`, and the test fails;
- `ui_invitation_pending`, a new guard: with it off, *Waiting for you* drops invitations;
- `lib/team.test.ts`: people and agents from two reads;
- `lib/problem.test.ts`: words for `agent.*`, `person.*` and `connection.*`, and the sign-in texts of `connection_revoked` and `actor_disabled`. It asserts only the new keys; the tree scan already forbids the old ones in `problem.ts` (RC2-06).

**The tool's demo,** `tools/oneoff/rename/demo.sh [--engine sqlite|postgres] [--keep]` (was `demo/rename-step.sh`; T9), is the owner's upgrade rehearsed with real binaries:
1. Build 5d2272e's binary and world, through `make-old-worlds.sh --slice followup --keep-dir DIR`, which keeps the stopped data directory and the agent's configuration directory.
2. TOOL `check` on a copy; OLD `audit verify` on it; the heads print.
3. NEW `baton serve --listen` on a spare port, on the unconverted copy, exits non-zero at start (3.2).
4. TOOL `convert` on the copy; NEW `audit verify` passes with every check; the report's old heads match step 2.
5. A second copy converts to byte-identical tables, heads included.
6. OLD `baton serve` on the converted copy exits non-zero at start.
7. NEW serves the converted copy:
   - TOOL `configdir` on a copy of the old configuration directory, with its modes set and `server` rewritten; it starts a session;
   - `baton call connection.list` works;
   - `baton call machine.list` fails with "no operation", exit 1;
   - the old binary's `baton enroll` gets 422, with the code left unspent. ~~The old binary's `baton session start` gets 426.~~ Struck: an old binary cannot read a converted directory, so it stops on the file first (5.2).
8. `window.sh cutover` against a stub `launchctl` on a third copy, with OLD and NEW as built here: it converts, swaps the binaries by rename and serves NEW; run again with a fault injected at C8, it restores and serves OLD, and the restored copy's digests equal its C3's (RT2-01, RT2-02).
9. "demo passed".

`check-all` runs it on both engines, after the other demos. It builds 5d2272e once per run, cached by commit in the run's temporary directory and shared by both engines (R111a). It needs the repository's history: `.github/workflows/check-all.yml` checks out shallow today (`:41`, no `fetch-depth`), so B2 adds `fetch-depth: 0` (RS-C21). The demo fails, never skips, when the commit is missing.

**The soak** runs its 1,000 rounds per engine under the new names, with `confirm` where a round adds decide, and its round numbers refreshed. It needs no new case: the rename changes names, not races.

## 8. Builders and checks

> **R113:** three builders, not two. B3, new, edits the schema and writes the tool. B1 keeps the server, without 07100 or the explicit mechanism. B2 keeps the oracle, now regenerated, adds the scans, and keeps the clients, the web and the docs. R111b's sequencing stands (R113c): one heavy pipeline at a time, the web after the polish batch lands, built on `rename-step` and merged after polish is confirmed, with one `check-all` on the merged tree. The order now starts with the tool's inputs, the oracle and the schema. Its review adds the oracle's independent check (ruling 33), the two stored-key readers to the contract commit (RC2-12), and the inventory and `.bak` deletion to the cutover's record (rulings 31, 32).

> ~~**Amended by R111b**: contract, then B1, then B2 without the web; rebase; B2's web; one check-all; review; fixes; confirmation; fast-forward merge.~~ Superseded by the order below, which keeps every rule of R111b and adds B3.

**The size** (2.0a): about 4,300 occurrences in 199 Go files, 1,000 in 67 web files, 11 migration files, and four fixtures with a configuration directory. Most Go changes are mechanical (identifiers through `gopls rename`, SQL names, event and field names), checked by the tree scan; the risk sits in the tool, the split of `principal`, and the floor. Three builders with disjoint files fit that. A fourth would share the server's packages, whose names change together.

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server** | `internal/` except `internal/store/migrations/`, `internal/apitest/testdata/`, `internal/cli/` and `internal/client/`; `cmd/`; `api/openapi.json`; `web/src/api/schema.d.ts`; their `guardcases.txt`; the facts the docs pass needs (the chain hash's field names for appendix E7); the floor's golden file in `tools/oneoff/rename/floor/` (section 11) | The compiling contract commit; every server name of section 2 and the Go side of 2.11 (SQL text, identifiers, file names); the chain hash's field names and golden vector (ruling 19); the new letters (ruling 21); `audit verify`'s checks; the person and agent split; `connection.enroll`'s `client_version`; 6.1 and 6.2 on the server; the floor kept (section 11); the upgrade tests restated (`internal/apitest/upgrade_test.go`) |
| **B2 Oracle, scans, clients, web and docs** | `tools/oneoff/rename/oracle/`, `tools/oneoff/rename/make-old-worlds.sh`; `tools/namescan/`; `scripts/` (the generic fixture script, `check-all.sh`); `.github/workflows/check-all.yml`; `internal/cli/`; `internal/client/`; `web/` except `schema.d.ts`, `web/ui-guardcases.txt` included; `tools/soak/`; `demo/`; the README; `docs/phase-1/design.md` and `api-reference.md`, with *Changes since approval* folded in and removed (R114b); `docs/phase-2/rename-step-results.md` | The moves of the old inputs (section 4); the regenerated oracle; the residue, tree and bundle scans, with `TestAllowlistCoversTextFields` and `TestRecordedPages`; the CLI, client and web under the new names; 6.1 and 6.2 in the UI; Playwright 97 to 99; the soak and the four demos; `fetch-depth: 0`; R90's triage records |
| **B3 Tool and schema** | `tools/oneoff/rename/` except `oracle/`, `floor/` and `make-old-worlds.sh`; `internal/store/migrations/`; `internal/apitest/testdata/` | The edited migrations and the release guard, lifted, then re-armed at the confirmation (3.6, 3.7); the tool (3.2, 3.9), its `window.sh` (5.1) and its tests (section 7); the converted fixtures, their `notes/`, and the configuration directory (section 4); the tool's demo |

`internal/apitest`'s other files (`real.go`, `cast.go`, `upgrade_test.go` and the rest) are B1's; `testdata/` alone is B3's. `tools/oneoff/rename/testdata/` is B3's once B2's first commit has moved the inputs there.

**The contract stage, in this order:**
1. **The inputs and the oracle** (B2), alone; docs, `git mv` and jq only. The old fixtures, configuration directory, old oracle, oracle script and old-world script move into `tools/oneoff/rename/`; the oracle is rewritten from section 2 as amended and run on all four fixtures; the tree and residue scans are written in `tools/namescan/`, by fingerprint, with their seeded cases passing (the scans themselves fail until the build ends). The residue scan's allowlist is checked against the oracle's statement of all four converted fixtures, so a missing entry shows now (RC2-04). Then **the oracle's independent check** (ruling 33; RT2-12): a second reader, neither B2 nor B3, implements 2.2 to 2.4 and R3's table from this plan alone, diffs its output with the oracle's on all four fixtures, and checks a sample by hand; the result goes in the results, and each difference is ruled on (R90) before B3's rewrite body lands.
2. **The schema** (B3): the 11 migration files edited, one renamed, and the release guard lifted (3.6, 3.7); the tool's skeleton with steps 0, 1, 2, 5 and 6, and `TestConvertedEqualsFresh`'s schema half passing on both engines. Its rewrite body is a stub that errors. This commit needs no server code, since the tool carries its own field lists (ruling 19).
3. **One compiling contract commit** (B1), as PS-27 requires:
   - every API name of section 2, the registry, the problem codes and `api.ProposableOperations`;
   - the shared Go names across the whole tree, so every package compiles: `core.Actor`'s fields, `store.Event`'s fields and `HashFields` keys with the golden vector re-pinned, `clock`'s and `auth`'s letters, `registry.Connection`, the `api` schemas;
   - every SQL string's table and column names, since the tree's tests now run on the edited schema;
   - the identity checks under the new event names, split by kind (`identity/check.go:22`, `:24`, `:76`, whose `LIKE '%"machine":"…'` becomes `"connection"`; RS-C04); the registry's `Events` lists and `TestActorEventsDeclared`;
   - the two other readers of stored keys (RC2-12): `check/verify.go:145` to `:165` (`actorAgrees` decodes the actor record's `principal` and `machine`, and names both columns in its errors) and `workspace/check.go:257` (decodes `member.*`'s `principal`);
   - `who_can.credential` and `credLabel` under C3 and C4;
   - `audit verify`'s module checks;
   - the regenerated OpenAPI and `schema.d.ts`.

   The commit lists what it reconciled since fd7416b. The upgrade tests fail until B3's converted fixtures land.

~~2. **The explicit mechanism** (B1), proved by a test-only explicit migration, pinning 07000 to 07003 at 5d2272e.~~ Struck by R113b. ~~3's last item: 07100 registered as explicit, with its table, its verify and a stub.~~ Struck with 07100.

**Then, committing after each group,** with light checks only (typecheck, Vitest with two workers, a build, and `go test` of the touched packages on both engines through `scripts/with-postgres.sh`; R111b):
- **B3:** the tool's rewrite (steps 3, 4 and 7), `fixture` and `configdir`; its tests against the oracle; the converted fixtures and directory into `internal/apitest/testdata/`; the tool's demo.
- **B1:** the server, package by package (identity first, then proposal, decision, feed, entry, ticket, workspace, secevent and the rest); the upgrade tests on the converted fixtures; 6.1 and 6.2.
- **B2:** the CLI and client; the soak; the four demos; the README and the phase-1 docs. The web waits for polish (R111b).

**Then** (R111b, kept):
1. Once the polish batch is confirmed, `rename-step` is rebased onto `phase-2-build`, and B2 renames the web.
2. **`scripts/check-all.sh`,** end to end on both engines, once, on that tree (R90 makes the screenshot pass its own step). It gains the tool's tests, the three scans and the tool's demo on each engine. Guard-check runs every guard case, the renamed ones included.
3. **An adversarial review** by a fresh reader, aimed at the tool (verify first, laundering, triggers, atomicity, redaction, determinism, the equivalence test, PostgreSQL's constraint names, response bodies), the split of `principal`, the floor by name (section 11), the tree scan's exceptions, and the oracle's independence.
4. **Fix rounds,** then **a fresh confirmation** by an agent that did not build: `check-all`, the guard cases, the tool's demo, a rehearsal of 5.1 on a copy of a fixture world, and the release guard re-armed (3.7).
5. **A fast-forward merge** onto `phase-2-build`.
6. **The owner's upgrade** (5.1), right after the merge (ruling 32), with the coordinator, and every configuration directory converted (5.2).
7. **Before the cutover is recorded:** the inventory of old-format data, each converted or kept beside a built TOOL, how to rebuild TOOL recorded in the results, and owner-sync's rollback cells updated (ruling 32).
8. **The commit that records the cutover** in the results (B3, with the coordinator) deletes `tools/oneoff/rename/` and drops the tool from `check-all` (R114c). The tree scan then passes over nothing in its scope but the four world files. At that commit the coordinator deletes its own `.bak` files and asks the other session to delete its own (5.3); the results record both (ruling 31).

~~`check-all` runs again after the merge, and its result goes in the results.~~ R111b's single `check-all` on the merged tree replaces it.

**R90's failure triage** applies throughout. Every failed check gets a record: what failed, its kind (product, tooling, environment, plan or ruling gap), the evidence, the fix and the re-run. A failure on the owner's live data, or in the rehearsal on its copy, is a stop for the owner, with the owner's server serving (5.1). Heavy runs wait out another session's timing windows.

**Pins** (rewritten for R113). ~~This step pins 07000 to 07003. 07100 is pinned by the commit that records 5.1's cutover (RS-I20).~~ Struck: no 07100 exists, and 07000 to 07003 change. The confirmation pins the 18 clean files, 00001 to 07003, and sets `lastReleased` to 7003 (3.7). The chain's field names are pinned by `TestChainHashGoldenVector`, re-pinned once under the new names (ruling 19) and never again after release. The proposals step's contract finds 00001 to 07003 pinned.

## 9. Risks, cut lines and rulings

> **R113:** the risks of an explicit migration go and those of a one-off tool come in. The rulings are renumbered: 15 of the old 21 stand or change, 6 are struck, and 12 are new (16 to 27). A table at the end says what R113 does to each of the reviews' 46 findings.
>
> **The R113 reviews** add rulings 28 to 34 and change 3, 6, 11, 13, 14, 16, 22, 23, 24 and 25; their risks are added below.

| Risk | Mitigation |
|---|---|
| The conversion damages the owner's history | Verify first, one transaction, a backup, a rehearsal on a copy, `audit verify` with every check, the residue scan and the schema comparison on the copy, and determinism checked twice. A stop for the owner on any surprise (R90), with the server serving |
| It launders earlier tampering | Verify first, and stop (PS-06); one test case per kind of break (RS-I14) |
| A binary runs on the other's data mid-upgrade | The launch agent is disabled and booted out for both stops (RS-I04); each binary exits at start on the other's data (3.2); the tool's lock check at R2 and C3 |
| The old binary's `baton migrate` exits 0 on converted data | It writes nothing; 5.1 restores the backup before OLD returns, so it never meets converted data |
| The server is down while a question waits for the owner | The rehearsal runs on a copy with the server serving; the cutover is short, and on failure restores and restarts first (RS-I22) |
| The agent running a stop is cut off mid-window, leaving Baton stopped and disabled | Each stop is one detached script with a deadline and traps, which restores and restarts on any failure, polls `/readyz` and falls back to `kickstart -k` (RT2-01; ruling 13). A reboot mid-window is the one case left: the owner is at a screen, and owner-sync has the remedy |
| The restore damages the data it restores, or a KeepAlive restart serves an empty Baton in the middle of it | One restore, in order: stop the agent if it was started, move DIR aside, copy BACKUP whole so no WAL of the converted database stays, check its digests, then start (RT2-02) |
| A late rollback silently loses writes and tokens | The point of no return is C9's first good `/readyz`; after it we fix forward, and a rollback is the owner's call, with what it loses listed (RT2-03) |
| A binary swapped in place is killed at exec | Binaries are swapped by rename, and each swap, the rollback's included, runs `version` before `bootstrap` (RT2-13) |
| Old-format backups cannot be served once the tool is gone, or a post-merge binary meets unconverted data | The inventory before the cutover's record, a kept TOOL or a converted copy for each; no post-merge binary installed before the cutover, which follows the merge (RT2-11; ruling 32) |
| `audit verify` passes without checking the rewritten rows | It runs every check (RS-I01) |
| Checks that never ran on the owner's database fail for an older reason | Found at R8, with the server serving, and triaged under R90 before any cutover |
| The live run differs from the rehearsed one, in events or in rows | The tool reads no clock; C7 commits only if DIR's before-digests equal C3's and its after-digests equal CHECK's, every table included (RS-I02, RT2-04; ruling 30) |
| Data written between the rehearsal and the cutover holds a shape the rehearsal never saw | `schema-diff` and the residue scan run on CHECK at C5 and on DIR at C8 (RT2-05) |
| The tool launders tampering verify-first does not see | Parity with `check.Verifier`, streams read from `event`, and every proposal hash verified before it is recomputed (RT2-06, RT2-07) |
| A converted database differs from a fresh install | 3.8's test on both engines, and R10 on the owner's copy |
| PostgreSQL keeps old constraint names | The tool derives the new names from the convention and renames them (2.11); 3.8 compares `pg_dump` |
| `connection` as a table name | A non-reserved keyword in PostgreSQL and no keyword in SQLite, so it is legal unquoted; every test builds the schema on both engines. If either engine refused it, the fallback is `agent_connection`, a ruling |
| A missed name, or one added later | The tree scan over every tracked file in the product (substrings, comments and prose included), the residue scan, the bundle scan and Playwright 98; all three scans outlive the tool, naming no word (R114c) |
| A scan by fingerprint misses or misfires | Each scan's seeded case plants a stand-in word with its own fingerprint, which the matcher must report; a match is confirmed by SHA-256 before it is reported; and while the tool exists, its `TestNameScanFingerprints` checks the stored fingerprints against the two words themselves |
| A renamed event type with two shapes | 2.3's table of what the new code writes; `TestRenamedShapesMatchNewWrites` (RS-I25) |
| User text renamed by accident | Absolute paths only (PS-03); response bodies walked by schema, never at any depth; `TestToolLeavesUserText`; the residue scan's user-text allowlist |
| Pending proposals stop matching | P9 to P11 and R1; `TestToolProposalHash`; a converted proposal approved end to end; `version` never changed (RS-I11) |
| The oracle is fitted to the tool, or shares a gap with it | Written first, by another builder, in another language, from this plan; then checked by a second reader's own implementation (ruling 33); and the shapes test compares converted data with what the new code writes, which reads neither (RT2-08) |
| The residue scan stops the owner's rehearsal on correct user text | An exact allowlist from the schema and every payload path, checked on all four fixtures at the contract, kept complete by `TestAllowlistCoversTextFields`; `check` prints the owner's counts before any conversion (RC2-04, RT2-21) |
| Agents and another session break silently | The notice (5.3); sessions ended before the cutover and tabs reloaded after (RS-I07); directories converted with one command; 426 and 422 for old binaries (RS-I06); "no operation" in the CLI |
| A configuration directory is damaged, or loses its token in a race | `configdir` takes the CLI's directory lock and is atomic per directory, `credentials.json` renamed last; `<name>.bak` at 0600; R12 rehearses it on a copy; agents are told never to enrol on the "no connection token" error (RT2-09, RT2-10; ruling 31) |
| The release guard is left lifted | The confirmation re-arms it by name, and the merge waits for it (3.7) |
| The floor changes by accident | Section 11: no compared value changes; `TestFloorSetOnlyGrows` restated, and `TestFloorUnchanged`'s golden file of every operation's floor, credentials and access |
| Every event's hash changes, so heads noted before the upgrade go stale | The report keeps old and new heads beside the backup; agents' cursors are sequence numbers, which do not change, since no event is added |
| The size, about 4,300 Go occurrences | Mechanical renames with `gopls rename`; the tree scan as the check; one compiling contract commit; B1 package by package |
| Conflicts with the polish batch's later work | Mechanical renames, re-applied at the rebase; one `check-all` after it |
| A retry across the upgrade | A renamed operation's record answers 422 with its rewritten original; an unrenamed one replays it (ruling 6) |
| PostgreSQL's trigger and rename locks | SHARE ROW EXCLUSIVE and ACCESS EXCLUSIVE until commit; the instance lock excludes a server (RS-I16) |

B3 and B1 are the critical path. **Cut lines, in order.** The rename itself, the clean schema and the conversion are the owner's (BAT-D4, BAT-D7, R98, R113) and are never cut. Nor are the safety items that guard the owner's data: verify first, one transaction, the backup and the rehearsal, `audit verify` with every check (RS-I01), the residue scan and the equivalence test (RS-I02 to RS-I07, RS-I22), and the stop-window script, the digests and the restore (rulings 13, 30).
1. 6.1's UI: the field stays, and the rows move to the proposals step.
2. 6.2: moves to the proposals step whole, and that plan says so.
3. 6.1's field.
4. The tool's demo on PostgreSQL: the tool's Go tests still run on both engines.
5. New actor ids' letter `a_` (ruling 21): new ids keep `p_`, which names neither word.

**Rulings needed,** each with the default this plan builds, renumbered for R113. Each says whether it stands, changed or is new.

1. **Agents' and people's events are renamed** (changed). `principal.created` and `.updated` become `agent.*` or `person.*` by the row's kind (R112c), with object types and id keys to match; `principal.password_changed` becomes `person.password_changed`. Every path that makes an agent writes `agent.created`, and a person `person.created`. The payload keeps every other key as written today (2.2, 2.3). ~~*Alternative:* keep `principal.*` for agents' events.~~ Struck: R113 leaves no `principal` type.
2. **`agent.update`, not `agent.disable`** (stands). R98's table names `agent.disable`. `principal.update` today also renames an agent's display name and re-enables it, which `agent.disable` alone would lose. *Alternative:* `agent.disable` and `agent.enable`, with display names fixed at creation.
3. **`person.*` is for people only** (changed: it was `principal.*`). `kind` leaves its body, list filter and views; an agent's handle gets 404 there, with a fix naming `agent.get`. Removing `kind` breaks human callers too, which the T rows list. Team, Server admin and the member dialog read `person.list` and `agent.list`; Server admin disables and enables an agent through `agent.update`, since it is the only page that does (RS-C05, RS-C06). **Revised by the R113 review (RC2-08):** the agent schemas carry no `kind` either (F16), since each operation names one kind.
4. **Routes** (stands, extended). `connection.list` stays instance-wide at `GET /v1/connections`, with a new `agent` filter. The id operations sit under `/v1/agents/{handle}/connections/{id}` and refuse a handle that does not own the id. `connection.enroll` stays at `/v1/enroll`. `provision.connection_add` sits at `/v1/provision/connections`, keeping `agent` in its body. `person.*` sits at `/v1/people`, `/v1/people/{handle}` and `/v1/people/{handle}/reset-link`.
5. **The binary's default version becomes `0.2.0-dev`, and the tool raises `min_client_version` to it** (stands; was 10, moved from 07100 to the tool). A fresh install keeps an empty minimum, so tests, demos and the soak keep working.
6. **Idempotency records: `op`, `response_body` and the connection operations' `target` are rewritten; other targets, `request_hash`, `key` and `event_seq` stay** (changed; was 11; revised as below). R3's rules choose `person.*` or `agent.*`; a lookup that finds nothing stops the tool. A response body is rewritten property by property along the old OpenAPI schema of its operation, never at any depth. A retry of a renamed operation across the upgrade gets `422 idempotency_key_reused` with the rewritten answer; one of an unrenamed operation replays it. The records cannot simply go: the foundation check "a keyed event without its idempotency record" (`check/check.go:88`) needs every one. *Alternative:* expire every record and blank its body; simpler, but a deterministic key used again after the cutover would then run twice and break that check. **Revised by the R113 review (RC2-08, RT2-08):** R3's schema table says how each stored answer is rewritten: the object key follows the operation R3 chose, and a property the new schema removes (`kind`) is dropped, so a stored answer has the new code's shape; a key the table does not map stops the tool. `target` gains `handle` for the connection id operations, as P9 does for proposals, so it too is what the new code writes; other targets stay. *Alternative:* keep removed properties and leave `target` as recorded; then a 422's original answer and target show shapes the API no longer has.
7. **Rows rewritten beside the events** (changed; was 12): proposals, sessions, idempotency records and security events as before, plus the stored credential kind in four columns (R6) and its index (R7); only the values 2.4 names, never `version` or `updated_*` (RS-I11).
8. **`audit verify` runs every check** (changed; was 13): the foundation's and every module's, read-only, in one snapshot, beside a running server; every stream's head hash printed; `proposal.Replay` comparing `params`. ~~While an explicit migration is pending it skips the module checks.~~ Struck: none is ever pending.
9. **Both polish server items are built here** (stands; was 14), each a cut line.
10. **Numbers** (changed; was 15). No 07100 exists. The proposals step keeps 07101 to 07104 as its plan numbers them, leaving 07100 unused, and its `07104_machine_widened.sql` is named `07104_connection_widened.sql` (section 10). This step pins 00001 to 07003 with `lastReleased` 7003, at its confirmation (3.7). Playwright 97 to 99. *Alternative:* the proposals step takes 07100 to 07103.
11. **The tree scan names no word and has almost no exceptions** (changed; was 16). It matches by fingerprint (R114c). Its scope is the product (R114a), so the dated records are outside it (R114d). Within it, the tool's directory is passed over until the cutover's commit deletes it, and the converted fixtures are read by the residue scan with its user-text allowlist. Any addition goes through the coordinator. *Alternative:* none for the fixtures that keeps PS-03; R114c's "no exclusions at all" is met only if their kept user text counts as the residue scan's, not the tree scan's. **Revised by the R113 review (RC2-06, RC2-07):** the exception in `internal/apitest/testdata/` is exactly the four world files, so the converted configuration directory and `guardcases.txt` are read as any file; Playwright 98 and `lib/problem.test.ts` name no word (98 records what it saw for `TestRecordedPages` to scan by fingerprint).
12. **`connection.enroll` requires `client_version`** (stands; was 17) and refuses one below `min_client_version` with 426, before the code is spent (RS-I06).
13. **The owner's upgrade is a rehearsal on a copy with the server serving, then a short cutover** (changed; was 19): rewritten for the tool (5.1). The coordinator runs `launchctl` (R113c); configuration directories are converted at C10. **Revised by the R113 review (RT2-01 to RT2-03, RT2-10, RT2-13, RT2-19):** each stop is one detached script, `window.sh`, which makes every comparison itself and, on any failure, deadline or signal, runs the one restore and restarts; the rehearsal's stop only proves the lock free and copies; binaries are swapped by rename; the point of no return is C9's first good `/readyz`, after which we fix forward and a rollback is the owner's call; a failed `configdir` is fixed and rerun, never undone, while NEW serves. *Alternative:* the coordinator runs each step by hand, which leaves Baton stopped and disabled if the session is cut off; or an online SQLite backup instead of the rehearsal's stop, which would change R113c's "two short stops" and is not taken.
14. **A residue scan independent of section 2** (changed; was 20): both words, case-insensitive, as any substring, anywhere outside user text, schema names included; in `tools/namescan/`, by fingerprint, so it outlives the tool. **Revised by the R113 review (RC2-04, RT2-21):** its allowlist is an exact table of (table, column, path) and (event type, path), built from the schema's free-text columns and every payload path, with `no_open_waits` carved out of configs; it is checked on all four fixtures at the contract; `TestAllowlistCoversTextFields` keeps it complete; and `check` prints the owner's user-text counts by path before any conversion. It runs at the rehearsal and at the cutover (ruling 30).
15. **`confirm` is not recorded in `connection.added` or `.updated`** (stands; was 21; RS-I25).
16. **The words for `principal`** (new; 2.0b). An event's own object is named for its type (`person`, `agent`, `member`); any other field that can name either kind is `actor`; anything only a human can be is `person`. The table that holds both is `actor`; a connection's owner column is `agent_id`; the others are `actor_id`. *Alternative:* split the table into `person` and `agent`; rejected, since nine foreign keys point at it for either kind, and a split would change behaviour, not names. **Revised by the R113 review (RC2-13, RC2-14):** an actor may also be the system; the payload key `member` names a membership's holder, not the access level; and the computer is the *host*, never *computer* or *machine*.
17. **The actor record's id key is `id`** (new; P20, F21): the record is the actor, and `id` sits beside `handle` and `kind`. *Alternative:* `actor`, which repeats the record's own name inside it.
18. **`kind: human` stays** (new; R113a's default): it is user text in workflow configs, a hash field's value, and the floor's comparison (2.0b, section 11).
19. **The chain hash's field names follow the columns** (new): `actor_id` and `actor_connection_id` in `store.Event.HashFields`. Every event in every stream is rehashed from seq 1, `TestChainHashGoldenVector` is re-pinned once, and `design.md`'s appendix E7 states the field names as they are (T11, R114a). The tool carries its own old and new field lists, pinned against Baton's by a test, so it can be built before the server. *Alternative:* keep the two old names as string literals in the hash; that leaves the words in the code, which R113a forbids.
20. **No record event in the chain** (new; replaces old ruling 9). The tool's report records every stream's old and new heads, kept with the backup and in the results; anyone with the backup can run the tool again and get the same bytes. No event is added, so sequence numbers and agents' cursors do not move. *Alternative:* an event at the end of each stream, of a type the code would then know forever.
21. **New letters** (new; 2.11): new connection ids `c_`, new connection tokens `bt_c_`, new person and agent ids `a_`. Issued `m_`, `bt_m_` and `p_` stay valid: the connection id pattern accepts `c` and `m`, and `auth` maps the token letters `c` and `m` to a `connection_token` row. Nothing else reads a letter. *Alternative:* keep `p` for new actor ids, which spells neither word and is checked nowhere, so one table does not mix two letters (cut line 5).
22. **The tool's form** (new; 3.9): Go, at `tools/oneoff/rename`, in the main module, never imported by the binary. It converts a database only at 07003 (an older one is first upgraded by the binary that wrote it), a JSON fixture at any of its versions, and a configuration directory in place. **Revised by the R113 review (RT2-04, RT2-05, RT2-15, RT2-16, RT2-19):** it also has `digest`, `schema-diff`, `check --lock-only --wait` and `convert --expect-before/--expect-after`; its frozen migrations are the 16 SQL files only, built with the live Go migrations; the owner's TOOL is built with `go build` from the merged commit and its report names that commit, unmodified.
23. **The release guard is lifted for the step and re-armed at its confirmation** (new; 3.7), with all 18 files pinned and `lastReleased` 7003. **Revised by the R113 review (RT2-20):** at the re-arm the confirmer checks that 00004's and 06003's SHA-256s equal today's pins; a mismatch found later, at R10, is fixed in the tool, never in a pinned migration, and the guard is never lifted again.
24. **Where the old words may still be written, and for how long** (new; ruled by R114c): only `tools/oneoff/rename/`, holding the tool, its tests and inputs, the oracle, the floor's golden file and the tool's demo; and only until the commit that records the owner's cutover, which deletes it. The scans that stay (`tools/namescan/`) name no word. **Revised by the R113 review:** the directory also holds `window.sh` and `notes/` (3.9).
25. **Docs** (new; R114). The README, `docs/phase-1/design.md` and `api-reference.md` describe Baton today, and are rewritten in the new words as if always so; the design's *Changes since approval* is folded into its body and removed (R114a, R114b). Dated records keep their words (R114d): `docs/phase-0/`, `docs/phase-1/review-log.md`, `docs/phase-2/`'s rulings, owner-sync, plans, reviews, results and logs, and `spike/`. Plans not yet built take the new words at their own contracts (R82). `docs/phase-0/` and `spike/` are phase 0's record, read here as dated records too. *Alternative:* also rewrite the unbuilt plans now, or delete `spike/`. **Revised by the R113 review (RC2-15, RC2-11):** R114d names only `docs/phase-2/`; reading `docs/phase-0/`, `docs/phase-1/review-log.md` and `spike/` as dated records too is this ruling's proposal, for the coordinator to rule. T11 writes 2.0b's names for later slices (ruling 29).
26. **R102's two old-route redirects go** (new): `/w/:ws/admin/machines` and `/admin/principals` are removed under R113a ("not in the UI") and R114a ("no compatibility notes for names that no longer exist"). An old bookmark lands on the app's unknown-page view. R102 was the owner's answer to BAT-D5, so the owner is told in owner-sync. *Alternative:* keep both redirects as the web's only exception.
27. **Every fixture is converted, and the upgrade tests load converted fixtures** (new; section 4). No cross-rename upgrade remains; each fixture still migrates up from its own version through the edited migrations. The oracle covers all four fixtures.
28. **Party and wait-kind words** (new; RC2-01, RC2-02; F27, C7, P21, R8). The party `principal:<handle>` becomes `actor:<handle>` wherever a client names one (`decision.list` today; 2c's `ticket.list` and `owed.list`), and the wait kind `principal` becomes `actor`. The tool rewrites the wait kind inside stored configs at its exact path, since the workspace check re-validates every stored config (`workspace/check.go:197`), and `check` counts such configs first. *Alternative:* `member:<handle>`, which would misname a party outside the workspace; or stop for a ruling when a config names it, which leaves a config that fails `audit verify`.
29. **Names the design defines for later slices** (new; RC2-11; 2.0b's table). T11 writes them in the design and the API reference, and 2c, slices 3 and 5 and the GitHub plan take them at their contracts (R82; section 10). By 2.0b's rule, with one split: slice 3's claim limits count agents only, so `limits.agents` and `wip_agent`, while rate limits apply to people too, so `rate_actor`. *Alternative:* leave each later plan to choose at its contract; then the design written now and a later build can disagree.
30. **`convert` checks digests before it commits; the cutover runs every check** (new; RT2-04, RT2-05, RT2-16). `check` and the report give every table's row count and SHA-256 of canonical rows; `convert --expect-before/--expect-after` rolls back before COMMIT unless DIR equals C3's state and its conversion equals CHECK's; the report is written before COMMIT and renamed after. `schema-diff` and the prebuilt residue scan run on CHECK at C5 and on DIR at C8. *Alternative:* compare heads after the commit, which proves nothing about rows and comes after the point a restore is needed.
31. **`configdir` is atomic per directory, under the directory's lock; `.bak` files end with the cutover's record** (new; RC2-09, RT2-09, RT2-10). It takes the CLI's `.lock`, decides per file, writes temporary files and 0600 `.bak` copies, and renames `credentials.json` last. Each directory's owner deletes its `.bak` files at the commit that records the cutover, after which no rollback can need them; the other session is asked in the last note. *Alternative:* delete them once new sessions start, which would leave a rollback the owner may still choose with no directories to put back.
32. **Old-format data outlives the tool** (new; RT2-11). Before the cutover's record, every Baton data directory and database on the Mac is listed, and each is converted on a copy and verified with NEW, or kept beside a built TOOL with its commit; the results say how to rebuild TOOL, and owner-sync's rollback cells are updated. No binary built at or after the merge is installed for the owner before the cutover, which is scheduled right after the merge, at the owner's screen. *Alternative:* keep the tool in the tree until every old backup is gone, against R114c.
33. **The regenerated oracle gets R112's independent check** (new; RT2-12), by a second reader who is neither B2 nor B3, before B3's rewrite body lands, with its result in the results. *Alternative:* the coordinator's sample alone; on a quarter of this scope, R112's check found three plan issues.
34. **The converted fixtures' `meta` holds `migration`, `events` and `note` only** (new; RT2-17). `fixture` writes `note` from a fixed text in `tools/oneoff/rename/notes/`; the provenance (source commit, the input's SHA-256, the tool's report) goes in the results; the upgrade tests identify a fixture by file name and `migration`. *Alternative:* keep `source_short`, which spells no word but names a commit whose script no longer makes the file (R114a).

**Struck rulings**, each with why:
- ~~5. The stored credential kind `machine_token` stays.~~ R113 reverses R111a's ruling 5: R6, R7, P16, P17.
- ~~6. The CLI configuration file keeps its keys.~~ R113 reverses it: L7, 5.2.
- ~~7. An explicit migration runs on a new database.~~ No explicit mechanism (R113b).
- ~~8. `baton serve` exits 2 while an explicit migration is pending.~~ The same.
- ~~9. The record is a `history.rewritten` event in each changed stream.~~ It was 07100's record; ruling 20 replaces it.
- ~~18. `store.Open` refuses a database newer than the binary.~~ R113b: each binary exits at start on the other's data (3.2).

**Old numbers to new:** 1 → 1, 2 → 2, 3 → 3, 4 → 4, 10 → 5, 11 → 6, 12 → 7, 13 → 8, 14 → 9, 15 → 10, 16 → 11, 17 → 12, 19 → 13, 20 → 14, 21 → 15; 5, 6, 7, 8, 9 and 18 struck. "Ruling N" in this plan means the new number; the two first reviews' *Disposition* sections, R111 and R112 use the old, and the two R113 reviews' use the new.

**What needs the owner.** Ruling 26 removes redirects that R102, the owner's answer to BAT-D5, kept; R113's and R114's newer words decide it, so the owner is told rather than asked. The R113 reviews add four things the owner is **told**, in owner-sync and in "For the owner", none of which reverses an owner decision:
- after the cutover's first good `/readyz` we fix forward, and a rollback is the owner's call, losing every write since the backup (ruling 13);
- a reboot of the Mac in the middle of a stop window leaves Baton disabled, and owner-sync gives the one-line remedy (ruling 13);
- the cutover is scheduled right after the merge, at the owner's screen, and no newer Baton is installed for the owner before it (ruling 32);
- if the owner's workflow configs name the wait kind `principal`, the conversion changes that value to `actor`; the rehearsal's `check` says how many (ruling 28).

**For the coordinator, flagged** rather than buried:
- **one coined name** (ruling 29): the digest's `my_principal_claims` becomes `my_other_claims`. R113a invents no word, and this names no kind, only "the caller's other sessions"; the strict alternative, `my_actor_claims`, reads as if the caller had an actor;
- **ruling 25's reading** that `docs/phase-0/`, `docs/phase-1/review-log.md` and `spike/` are dated records, which R114d does not name;
- **RT2-19's online-snapshot alternative**, not taken, since it would replace R113c's two short stops.

Nothing else touches an owner decision; the coordinator rules on the rest.

**The reviews' 46 findings under R113.** "Stands" means the finding and its disposition hold as written.

| Finding | Under R113 |
|---|---|
| RS-I01 `audit verify` runs every check | Stands, without the pending skip (3.1, ruling 8) |
| RS-I02 `at` and determinism | Determinism stands, now the tool's (3.2); the record's `at` is struck with the record (3.3) |
| RS-I03 a newer database refused | Struck (R113b): each binary exits at start on the other's data |
| RS-I04 `disable` before `bootout`; DIR shown unchanged | Stands (5.1 R1, C2, C3, C7); "unchanged" is now shown by digests before COMMIT (ruling 30) |
| RS-I05 a spare port and a copied directory | Stands (R11, R12) |
| RS-I06 an old `baton enroll` | Stands (ruling 12) |
| RS-I07 sessions and pages outlive the restart | Stands (C1, C10) |
| RS-I08 two stored values missed | Changed: P12 stands; the value it kept, the credential kind, is renamed (P16, P17) |
| RS-I09 a residue scan apart from section 2 | Changed: both words, any substring, outside user text (section 4) |
| RS-I10 which columns may change | Changed: the actor record and every hash too (2.3) |
| RS-I11 no `version` or `updated_*` change | Stands |
| RS-I12 `--plan`'s note before 07000 to 07003 | Struck: no `--plan` note |
| RS-I13 R3's `target` | Changed: `response_body` is rewritten (ruling 6), and the connection id operations' `target` gains `handle`, as P9 does (RT2-08); other targets stand as recorded |
| RS-I14 a second verifier, one case per break | Stands, in the tool (3.2 step 1), now at parity with `check/verify.go` plus streams and proposal hashes (RT2-06, RT2-07) |
| RS-I15 restore and new databases | Struck with restore across the rename and the explicit mechanism |
| RS-I16 PostgreSQL's trigger lock | Stands, in the tool |
| RS-I17 the backup never opened | Stands (R5, C4); the restore copies BACKUP whole, never opening it (RT2-02) |
| RS-I18 the bucket rewrite anchored | Stands (R4, in the tool) |
| RS-I19 configuration files embed API types | Changed: the tool converts the two keys; the embedded type keeps its tags; `configdir` is atomic, under the directory's lock (5.2; ruling 31) |
| RS-I20 pin 07100 at the cutover | Struck: 3.7's re-arm replaces it |
| RS-I21 restore the trigger from its stored SQL | Stands, in the tool, for two triggers |
| RS-I22 rehearsal, then a short cutover | Stands (5.1), each stop now one detached script (ruling 13) |
| RS-I23 pending migrations read without goose | Struck |
| RS-I24 the record's `object_id` | Struck with the record |
| RS-I25 one shape per type | Stands, with people's, members', sessions' and credentials' types added (2.3) |
| RS-C01 `machine_revoked` in `credential.revoked` | Stands (P12); its kept-value half is struck (P16, P17) |
| RS-C02 the bundle scan; internal web names | The bundle scan moves to the tool's scans; "internal names are not renamed" is struck (2.9) |
| RS-C03 scan 7, its allowlist and seeded cases | Changed: one tree scan, with a seeded case; C4's and C6's sites still listed |
| RS-C04 ruling 1's knock-ons | Stands, extended to people (2.2) |
| RS-C05 Server admin and the member dialog | Stands, under `person.*` |
| RS-C06 removing `kind` breaks human callers | Stands |
| RS-C07 refusals naming `principal.*` for agents | Stands, extended to `person.*` |
| RS-C08 checks that pass vacuously | Stands, extended to the letter checks ruling 21 changes (T3, T5, T10; RC2-05) |
| RS-C09 the floor check on `body.agent` | Stands (Q5) |
| RS-C10 `who_can.credential` | Stands; the stored value is renamed too (C3) |
| RS-C11 actor decode sites | Changed: nothing maps; the sites decode the new keys as they are (3.5) |
| RS-C12 web names | Stands, extended (W9 to W13) |
| RS-C13 CLI text, `configdir.go`, guard descriptions | Changed: nothing is excepted; the tree scan reads all of it, so L4's list is for the builder, not the whole set (RC2-12) |
| RS-C14 R3 by the response body | Stands, extended to `person.create`; a failed lookup stops the tool; R3 gains its schema table (RC2-08) |
| RS-C15 the kept directory as committed | Stands, on the converted copy (5.2) |
| RS-C16 owners for four places | Stands (section 8), but design.md's *Changes since approval* entry is struck by R114b: B2's docs pass folds that section into the body |
| RS-C17 PS-02, PS-13 and PS-33 remainders | Changed: the parts this plan carried (the `store/migrations → canon` edge, `--plan`'s note, the explicit README) fall with 07100; the proposals step keeps its parts (section 10) |
| RS-C18 2c's second `TestUpgradeFromFollowupWorld` | Stands |
| RS-C19 small names | Stands |
| RS-C20 slice 5 and the footers | Stands |
| RS-C21 `fetch-depth: 0` | Stands |

## 10. What moves out of the proposals step plan

> **R113:** the edits made to [`proposals-step-plan.md`](proposals-step-plan.md) on 2026-10-15 still hold, except where they name 07100, the explicit mechanism or a kept old name. Those are listed below. The reviser made them on 2026-10-16, in the commit after the R113 reviews' dispositions, together with the lines RC2-10 found; if the coordinator's ruling on this plan changes one, that plan follows in the same commit.

[`proposals-step-plan.md`](proposals-step-plan.md) was edited in the same change as this plan. It now:
- says in its summary and status that R98's rename is this step, built first, and that it is built against the new names, re-anchored on this step's confirmed commit;
- drops row 5 of its scope ("R98: the API, CLI, events and fixtures renamed; the one-off history tool") and its paragraph on R98's rename in the contract;
- renumbers its migrations to `07101_proposal_origin.sql`, `07102_workspace_grant.sql`, `07103_instance_settings.sql` and `07104_machine_widened.sql`, says 07100 is this step's, and finds 07000 to 07003 and 07100 already pinned by this step, with `lastReleased` 7100 (RS-I20, RS-C20);
- replaces "R98 needs no migration" with "07101 to 07104 only add columns with defaults; 07100, the rename step's, rewrote history once (R103)";
- moves `TestNoOldNames` and `TestRenameToolChains` here (the second is this plan's `TestRenameMigrationChains`), and takes its upgrade fixture from this step's confirmed commit (`--slice rename`, `TestUpgradeFromRenameWorld`), with no tool;
- drops the rename tool from its README step, from B1's contract commit and from B3's ownership (`oneoff/`, regenerated fixtures);
- drops the rename risk and "R98 is the owner's and is not cut" from its cut lines;
- states that R95(a)'s `confirm` flag exists on `connection.add` and `.update` from this step (section 6.2, if ruling 9 stands);
- updates rulings 1, 2 and 12 and its footer: ruling 1's 2c range is 08000 to 08007 (R109g #13), and ruling 2's slice 3 numbers are 100 to 109 (R103) (RS-C20).

**R113's further edits to that plan** (made; RC2-10 found the lines the first list missed):
- its migrations keep 07101 to 07104, with 07100 unused (ruling 10), and `07104_machine_widened.sql` becomes `07104_connection_widened.sql`, altering `connection`, not `machine`; every migration it adds names the new tables and columns (2.11);
- "07100, the rename step's, rewrote history once (R103)" becomes "the rename step converted our existing data once with a one-off tool, and edited the migrations in place (R113)";
- it finds 00001 to 07003 pinned, with `lastReleased` 7003, not 7100 (3.7);
- ~~`TestRenameToolChains`, this plan's `TestRenameMigrationChains`~~ is struck (section 7); `TestNoOldNames` is this step's tree scan, in `tools/namescan/`, naming no word, which every later step runs;
- its upgrade fixture (`--slice rename`) is made with `scripts/make-upgrade-fixture.sh`'s generic half in the new words (T10), from this step's confirmed commit;
- its words are 2.0b's: person, agent, connection, member, actor, operator; it says no `principal` and no `machine`, and its README step adds only its own migrations to an upgrade section with no explicit step;
- by line, as RC2-10 lists them: line 16's "Table and Go names stay internal" goes (R113a); scope row 5 (line 27) no longer names 07100; line 66's "migration 07100 rewrites the stored history once" says the rename step converted our data once; the new column at line 72, `proposal.machine_id` (the request's connection), is `proposal.connection_id`, beside the existing `proposed_connection_id`, with its index (`connection_id`, `origin`, `state`); line 76's table `machine` is `connection`; line 78's "renumbered for the rename step's 07100" says 07100 is unused; line 184's "the 07100 tests" are the rename step's tool tests, deleted at its cutover; line 197's "four principals" are four actors; line 221's README step drops "These migrations are not explicit"; line 242's "`store/migrations → canon`" half is struck; rulings 1 (line 265) and 12 (line 276) no longer name 07100.

**What stays the proposals step's, by name** (RS-C17, amended by R113). Everything else in it, PS-14 to PS-26 included, and two remainders of findings:
- **PS-13's second half:** the `workspace → identity` edge, with `provision.workspace_create` in `internal/workspace`. ~~This plan carries the first half, `store/migrations → canon` and `ChainFields`.~~ Struck by R113: no migration hashes anything; the tool carries its own field lists (ruling 19).
- **PS-33's second change:** a test that the new workspace's id is above every locked id, on both engines. ~~This plan carries the first, `--plan`'s note.~~ Struck by R113.
- ~~**PS-02's README half:** this plan rewrites the README's upgrade section (T6).~~ Struck by R113: there is no explicit step to document; the proposals step's README adds only its own migrations.

**2c's plan** gets PS-27's one-line note, at its line 128 (RS-C18): its fixture and its upgrade test's name follow the step it re-anchors on (R109b), and `TestUpgradeFromFollowupWorld` is this step's. Anchored on the proposals step, whose fixture is at 07104, its `--plan` lists 08000 to 08007 (R109g #13). ~~R113 changes nothing there.~~ Corrected by RC2-11: 2c builds the wait kind and the party grammar this step renames (`slice-2c-plan.md:23` to `:25`, `:34`, `:36`, `:44`, `:170`), so it takes `actor` and `actor:<handle>` (ruling 28) and 2.0b's other names at its contract.

**The later plans** (ruling 29). 2c, slices 3, 4 and 5 and the GitHub plan each gain one footer line, made with the proposals plan's edits: they take this step's names (2.1) and 2.0b's table of names for later slices at their contracts (R82). Their bodies keep their words until then, as dated plans (R114d).

## 11. The human-only web-session floor, kept byte for byte (new, R113c)

The floor is the owner's decision: only a person, in a web session, does what is on it. The rename must keep its semantics exactly, and the reviews check this by name.

**What the floor compares.** Three values, none of which changes: the credential row kind `web_session`, the actor kind `human` (ruling 18), and the session kind `web`. And one rule: a web session's secret travels only as the cookie. Nothing the floor compares is a name this step changes.

**Where its checks read `principal` or `machine` today** (read at 9da91cf):

| Site | What it reads today | After the rename |
|---|---|---|
| `identity/account.go:200` to `:211`, `auth.login` | loads the row by handle from `principal` and refuses unless `p.Kind == core.KindHuman`, not disabled, with the password matching (`:206`); writes the `web_session` credential and the `web` session with `principal_id` (`:39`, `:43`); the actor `{PrincipalID, Kind: KindHuman, Cred: CredWebSession}` (`:48`); `session.started`'s `principal` (`:51`) | the same row from `actor`, the same comparisons; `actor_id`; `core.Actor.ID`; the payload's `actor` |
| `auth/identify.go:145` to `:174`, `credSelect` | joins `principal p ON p.id = c.principal_id` and `machine m ON m.id = c.machine_id`; reads `p.kind` into `PrincipalKind` | joins `actor` on `c.actor_id` and `connection` on `c.connection_id`; the field `ActorKind` |
| `auth/identify.go:193`, `:411`, `:412` | the actor from `r.PrincipalID` and `r.PrincipalKind`; `Operator` only when `PrincipalKind == core.KindHuman` | `r.ActorID`, `r.ActorKind`; the same comparison |
| `auth/identify.go:224` to `:226` | a `bt_w_` secret only as the cookie, any other only as a bearer | unchanged |
| `auth/identify.go:272`; `auth/token.go:18`, `:32`, `:47` | `case "machine_token"`; `KindMachine = "m"`; `credKinds`, `rowKinds` | `connection_token`; `KindConnection = "c"`, with `m` also naming a `connection_token` row (ruling 21) |
| `auth/identify.go:441` to `:443`, `:486`, `:488` | "The token's principal … is disabled"; "Machine … was revoked"; `EndPrincipalDisabled`, `EndMachineRevoked` | person-or-agent words; `actor_disabled`, `connection_revoked` |
| `core/stages.go:111`, `:132`, `:148`, `:261` | `credLabel(registry.Machine)`, "machine token"; `credName(registry.Machine)`, `CredMachineToken`; `needsWeb`, which admits only `CredWebSession` to a floor operation; the credential-kind table's `registry.Machine` row | `registry.Connection`, "connection token", `CredConnectionToken`; `needsWeb` unchanged |
| `registry/spec.go:125`, `:188`, `:196` | `IsFloor`; `ReadCreds = Web | Session | Machine`; `credNames`' `{Machine, "machine_token"}` | `IsFloor` unchanged; `Connection`; `{Connection, "connection_token"}` |
| `core/cmd.go:199`, `:499`, `:506`, `:626` | `Cred == CredWebSession && Kind == KindHuman`; who_can's operators, `SELECT handle FROM principal WHERE operator = 1 AND kind = 'human'` | the same comparisons; `FROM actor` |
| `identity/account.go:126`, `:637`; `identity/principal.go:240`; `proposal/target.go:382` | `FROM principal … kind = 'human'` | `FROM actor`, the same predicate |
| `proposal/hook.go:58`; `proposal/read.go:44`, `:203`, `:315`; `ticket/model.go:251`; `decision/answer.go:642`; `workflow/evaluate.go:315`, `:335` | `Actor.Kind` and `Actor.Cred` only | unchanged |
| `api/floor_test.go:14` to `:23` (`floorAt2b`, `followupFloor`), `TestFloorSetOnlyGrows`, guard `floor_pinned` | 12 `principal.*` and `machine.*` names among the pinned floor operations | restated by 2.1's map: each old name replaced by every name it became (`principal.create` by `person.create` and `agent.create`, and so on) |
| `api/openapi.json` | `x-baton.floor` on 35 operations; `credentials` listing `machine_token` | 39 floor operations, since the five `principal.*` become five `person.*` and four `agent.*`; `connection_token` |

**How the rename keeps it byte for byte.**
- The values compared (`web_session`, `human`, `web`) and every comparison stay exactly as they are; only the table, column, field and constant names around them change.
- `TestFloorSetOnlyGrows` keeps its guard and its rules: the floor only grows; every floor operation accepts a web session alone; every proposable operation is on the floor. Its pinned lists are restated by the map.
- **New, `TestFloorUnchanged`.** A golden file, written by B1 from the registry at fd7416b before any rename, lists every operation's name, `IsFloor()`, `Creds.Kinds()`, `Access` and `Scope`, and the maps that decide a credential's kind, which ruling 21 edits and nothing else pins (RT2-18): each token letter to its row kind (`rowKinds`, `auth/token.go:45` to `:55`), each row kind to the actor's credential (`credKinds`, `:29` to `:43`), and each actor credential to the registry's, which the floor compares (`credKind`, `core/stages.go:77` to `:98`). After the rename, `m` and `c` both map to `connection_token`, and only `w` to `web_session`. The test maps its old names through 2.1, and `machine_token` to `connection_token`, and requires the new registry to match it exactly: no operation enters or leaves the floor, and none gains or loses a credential kind or an access level. The file names old operations, so it lives in `tools/oneoff/rename/floor/`, and the test there imports `internal/api`; guard `floor_pinned` fails it too. It is a one-time proof, deleted with the tool (R114c); `TestFloorSetOnlyGrows`, in the new names, stays as the floor's guard.
- The floor's guard cases (`floor_pinned`, `floor_op`, `floor_scope`, `cred_kind`, `access_level`, `proposal_floor`, `ratify_floor`, `record_floor`, `whocan_operators`) keep failing with their guards off; guard-check runs them all.
- Playwright and the demos keep their floor checks: an agent's token is refused on every floor operation.
- The adversarial review checks the floor by name (section 8).

---

**See also.**
- [Rulings of 2026-10-13](coordinator-rulings-2026-10-13.md): R95(a) revised, R97, R98, R102, R109a to R109c, R109g #1 and #13, R111, R112, **R113** and **R114**. ~~R103's 07100 and R109g #26~~, reversed by R113.
- [Proposals step plan](proposals-step-plan.md) and its [review](proposals-step-review.md): PS-01 to PS-13, PS-27, PS-33.
- This plan's reviews: [integrity](rename-step-review-integrity.md) (RS-I01 to RS-I25) and [completeness](rename-step-review-completeness.md) (RS-C01 to RS-C21), each with its *Disposition*; section 9's table says what R113 does to each.
- Under R113: [completeness](rename-step-review-r113-completeness.md) (RC2-01 to RC2-15) and [the tool and the cutover](rename-step-review-r113-tool.md) (RT2-01 to RT2-21), each with its *Disposition*.
- [Rename step results](rename-step-results.md): contract 1, R112's check, and from now on the tool's reports.
- [Rulings map](rulings-to-plans.md), section 12, rows 172 and 204, and conflicts 8, 10, 11, 12 and 26.
- [2c plan](slice-2c-plan.md), line 128. [Polish results](ui-polish-results.md), the R98 words and R95(a) rows. [Owner-sync](owner-sync.md), BAT-D4, BAT-D7, the launch agent (2026-10-13, 20:41), the server left stopped while waiting (2026-10-13), and `launchctl` allowed for upgrades (2026-10-16).

**Playwright numbers (R84c, R103, R109 and this plan):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83; slice 5 84 to 91.

**Rulings this plan carries:** R95(a) as revised (the server's flag), R97, R98 as R113 completes it, R102 (pending invitations; its two old-route redirects removed by R113a, ruling 26), R109a, R109b, R109c's PS-06 (verify first) and PS-14, R109g #13 (2c's range), R111b, R111c's never-stopped rule, R112, R113 and R114. ~~R103 (07100), R109c's explicit migrations and PS-04, R109g #26 (restore)~~: reversed by R113.
