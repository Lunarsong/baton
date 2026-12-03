# Rename step results

This document records what the rename step built, each check run with its result, and an R90 triage record for every failure. It follows the [rename step plan](rename-step-plan.md) as amended for R113 and revised, its reviews' *Disposition* sections, and rulings R113, R114 and R115. Builder B2 (the oracle, the scans, the clients, the web and the docs) keeps it; B1 and B3 add their own sections, each in a commit of its own.

Runs are on one Apple laptop (arm64), with Go 1.27.1, jq 1.7.1 and PostgreSQL 17 (started by `scripts/with-postgres.sh` on a free port), shared with the polish batch's checks and another session's timing windows. Until the Check phase (R115c step 7, *Full checks* below), only light checks run here, under R111b and R115c: no Playwright, no screens, no `check-all`, no soak, no Docker, no `go test ./...`. The owner's server on 8080 and the design site on 8765 were not touched.

## Contract 1: the inputs, the oracle and the scans

Plan section 8, contract item 1 (R115c, step 1): docs, `git mv`, jq, and the scans with their own tests. Three commits on `rename-step`, then this record:

| Commit | What |
|---|---|
| 47815b9 | The old inputs move into `tools/oneoff/rename/`, unchanged |
| fc8dc33 | The oracle, rewritten from section 2 as amended, and its statement of all four fixtures |
| 31b6c68 | `tools/namescan`: the tree scan and the residue scan, by fingerprint, with their seeded cases |

### The inputs

Moved by `git mv`, with no content change (each rename in 47815b9 shows 0 changed lines):

| Now | Was |
|---|---|
| `tools/oneoff/rename/testdata/slice1-world.json`, `slice2a-world.json`, `slice2b-world.json`, `followup-world.json` | `internal/apitest/testdata/`, the same names |
| `tools/oneoff/rename/testdata/followup-configdir/` (`credentials.json`, `install-id`) | `internal/apitest/testdata/followup-configdir/` |
| `tools/oneoff/rename/testdata/followup-rename-oracle.json`, the old scope's oracle, kept as its record until the directory goes (R114c) | `internal/apitest/testdata/` |
| `tools/oneoff/rename/oracle/oracle.jq`, then rewritten (below) | `scripts/rename-oracle.jq` |
| `tools/oneoff/rename/make-old-worlds.sh` | `scripts/make-upgrade-fixture.sh` |

`internal/apitest/testdata/` now holds only `guardcases.txt` until B3's converted fixtures land, so the upgrade tests fail until then, as section 8 expects.

**Provenance** (ruling 34: the converted fixtures' `meta` drops it, so it is kept here). Each world was made by the old-world script's slice of the same name from its pinned commit: the commit extracted with `git archive`, its own binary and demo, then the world written through its own API and command line, then every table dumped.

| Input | Source commit | Migration | Events | SHA-256 |
|---|---|---|---|---|
| `slice1-world.json` | 4ccd427 (4ccd4270d2dbc4edf855d88f303b4a3c1991716d) | 01001 | 219 | `428e05ccc5fad6b4c318bf2e5546e571eff2902f37e1a084e0c03fef1a3bb796` |
| `slice2a-world.json` | dbea7c1 (dbea7c1c802e68cb839cc1357be3fc0e72416bc7) | 05003 | 486 | `265128d1b7af1d7f2ed6ab0dfb8f87a9e2ca81cba7ff3658b4b424702513b42a` |
| `slice2b-world.json` | caa6ff5 (caa6ff5e8317a5762e8e935eba789d1882619776) | 06003 | 354 | `02b8f8d31029191058282935c3b0dc36e6563f23329cb579297673d19380c2ea` |
| `followup-world.json` | 5d2272e (5d2272e08900768ba2140a474ceac9595e9213b4), made at a9f3cbf | 07003 | 257 | `3413f5b1d17a9242f0e26cf587c27d22670e46bf88d5d9e3cf3d799438867a3a` |
| `followup-configdir/credentials.json` | 5d2272e: coord-1's box-k, its session ended | — | — | `40ca4c5090d03dcf1c7a30a7dbd03feab2f12242ffc4f0adfd1c631beb26a940` |
| `followup-configdir/install-id` | the same | — | — | `20f62a8f9e83da588b5b0330e9bf53c6a9c18a666d78265b484c2d65cdb476b9` |
| `followup-rename-oracle.json` | the old scope's oracle | — | — | `a9d0c43af0c0fd6832553c11bcb39b945da7c0f8696654e95c7263d95a9d07e6` |

**What the follow-up world holds** (section 4's table). Proposals PA-P1 to PA-P34, all by coord-1 in PA: every proposable operation, each pending, denied, withdrawn and approved, every approval stamped; one `connection.add` approved, collected and enrolled (box-k2), and one approved and not collected (PA-P24). Grants: one live grant used three times (box-g for rev-1, the new agent impl-6, rev-1's added role), one revoked with cascade, and one live and unused. Enrolment requests pending, approved and picked up, approved and never picked up, denied, and one refused at pickup from another install. Connections with every permission set, never enrolled, revoked with a live session, narrowed with a live session, and one whose workspace an admin of only one removed. impl-4, an agent, disabled and enabled again; pat, a person, renamed. User text holding the word the scans look for: PA's config label and a decision kind's role, a ticket's title, label and goal, a summary, a note, a decision's question and option, an answer's comment, and revoke reasons. 128 idempotency records. BASIC, a second workspace with tickets and a decision and no proposal. The configuration directory is coord-1's box-k, its session ended; its token opens nothing but that world, which is gone.

Row counts: 257 events; 34 proposals; 8 enrolment requests; 3 grants; 17 connections; 17 actors (14 agents, 3 people); 14 memberships; 14 sessions; 51 credentials; 128 idempotency records; 15 security events; 10 tickets; 5 decisions; 4 answers; 2 entries; 2 workspaces.

### The oracle

`tools/oneoff/rename/oracle/oracle.jq` is written from the plan's section 2 as amended (2.1 to 2.4 and 2.11), with R112 and R115b, by B2, in jq, before any of the tool's rewrite body exists. Every rename table is data at the top of the file, row by row, citing its plan row. No Go of the tool was read; none exists yet. While writing the oracle and placing the scans, B2 read `internal/canon/canon.go` (for how a canonical value is compared, which made the oracle state values rather than text), `internal/store/store.go` (for the residue scan's read-only open), `internal/app/importgraph_test.go`, and the doc comments of `core.ProposalHash` and `store.Event.HashFields`. No rename rule came from any of them: P11 and ruling 19 state the two hashes' inputs.

From `tools/oneoff/rename`, `jq -r -f oracle/oracle.jq testdata/<fixture>.json > oracle/<fixture>.json`, for each of the four, each at its own migration (R115b.1). Each statement holds:
- `about`: the input, the plan sections it follows, the value forms below, and `left`, every name of the old vocabulary the statement still holds outside user text (table and column names, event types and object types, keys at any depth of payloads, actor records and JSON columns, and name-holding values). It is empty for all four;
- `meta`: `migration` and `events`; the `note` is the fixed text in `notes/` (ruling 34);
- `logins`, as read;
- `counts`: the report's counts (3.2 step 7), by R112a's definition with the actor record added;
- `streams`: each stream's events, its changed events, its old head (sequence number and hash) and its new head, whose hash is unstated;
- `events`: every event (R115b.3), by stream and sequence number: new type and object type, what they were when they change, `redacted`, `payload_kept` and `actor_changed`;
- `tables`: every row of every table, in the input's order, under its new table and column names, with R1 to R8's values. One row per line.

A value in `tables` is a string, number or null that the converted fixture holds exactly; or `{"canon": V}`, meaning the converted fixture holds `canon.Marshal(V)` (with `"unstated": ["body_hash"]` when V leaves out a recomputed proposal hash); or `{"unstated": WHY}`, a hash the oracle does not state (R112e's G1), with the check that proves it: `check.Verifier` for `payload_hash`, `prev_hash`, `hash` and the heads, `core.ProposalHash` for `body_hash`. The first event's empty `prev_hash` is stated.

Every lookup comes from the fixture: an actor's kind by id (E7 to E13, R112c) or by handle (R3), a connection's agent (P9, R3's target), a workspace's key and id (stream names, P8), and the event a `proposal.approved` names (P8). A lookup that finds nothing stops the oracle with an error.

**What it states for the four fixtures.** "Changed" is R112a's: the type, the object type, the payload or the actor record changes. Every event is rehashed.

| Fixture | Migration | Events | Changed | Type | Object type | Payload | Actor record | Payload kept | Streams (events) |
|---|---|---|---|---|---|---|---|---|---|
| slice1 | 01001 | 219 | 219 | 12 | 13 | 37 | 219 | 182 | instance 35, BASIC 24, PA 160 |
| slice2a | 05003 | 486 | 486 | 9 | 10 | 26 | 486 | 460 | instance 24, BASIC 32, PA 430 |
| slice2b | 06003 | 354 | 354 | 12 | 13 | 32 | 354 | 322 | instance 30, BASIC 32, PA 292 |
| followup | 07003 | 257 | 249 | 57 | 58 | 159 | 249 | 98 | instance 136, BASIC 11, PA 110 |

Across the four, 1,308 of 1,316 actor records change, as P20 counts. The eight that do not are the follow-up's `enrolment.requested` events, made by a host with no token, whose records name neither an actor nor a connection. Every stream's head moves.

| Fixture | R1 proposals | R2 sessions | R3 idempotency | R4 security events | R5 instance | R6 credential kind | R8 configs | Heads | Tables / columns renamed |
|---|---|---|---|---|---|---|---|---|---|
| slice1 | 0 | 1 | 6 | 0 | 1 | 3 | 0 | 3 | 2 / 11 |
| slice2a | 0 | 0 | 5 | 0 | 1 | 2 | 0 | 3 | 2 / 13 |
| slice2b | 0 | 0 | 7 | 0 | 1 | 3 | 0 | 3 | 2 / 15 |
| followup | 17 | 2 | 41 | 1 | 1 | 11 | 0 | 3 | 2 / 16 |

A fixture renames only the columns its rows hold: an empty table carries no column keys (the follow-up's `ticket_assignee` and `wait`), and older migrations lack later tables. In the follow-up, R3 changes 41 records: 34 renamed operations (12 `connection.add`, 10 `agent.create`, 2 `person.create`, 2 `agent.update`, 1 `person.update`, 3 `connection.revoke`, 1 `connection.update`, 1 `connection.confirm`, 2 `provision.connection_add`), whose answers follow R3's schema table (`kind` dropped from people's and agents' answers), and the answers of `enrolment.approve` (3), `provision.member_add` (2), `grant.revoke` (1) and `proposal.collect` (1). The five connection id records gain `handle` in their `target`.

**The paths the four fixtures never take,** run on a scratch copy of the follow-up, never committed:
- instance seq 126, prop-1's `principal.created`, redacted with the marker shape: it becomes `agent.created`, object type `agent`, with its payload and `payload_hash` kept byte for byte; PA-P7's `proposal.approved` still says `agent.created` (R112c, P8);
- the wait kind `principal` added to PA's `workspace.config`, its last `config.changed` and a pending `config.change` proposal (row and `proposal.created`): each becomes `actor`, every other byte kept, the proposal's `body_hash` unstated, and R8's four counts are 1 each (P21, R8);
- a `principal.create` record whose answer holds no `kind`: decided by the actor row its handle names, the same statement as with the kind (R3's fallback).

### The scans

`tools/namescan` names neither word (R114c). It holds each word's fingerprint: its length, a rolling hash and the SHA-256 of its lowercase bytes. The matcher lowercases its input (ASCII), finds candidate windows by rolling hash in one linear pass, and confirms each by SHA-256. A report gives a position and a word's number, never text. `namescan.Words`, `NewFingerprint`, the allowlist and `Residue` are exported, so the tool's `TestNameScanFingerprints` and its `check` can use them.

- **`TestNoOldNames`**, the tree scan: the path and content of every file `git ls-files` lists (with `GIT_OPTIONAL_LOCKS=0`), or of a walk when there is no `.git`. Outside its scope are the dated records (`docs/phase-0/`, `docs/phase-1/review-log.md`, `docs/phase-2/`, `spike/`); passed over are `tools/oneoff/rename/` and exactly the four world files in `internal/apitest/testdata/`.
- **`TestResidue`**, the residue scan: every stored name (tables, columns, indexes, constraints, triggers, the stored schema text, a fixture's table and column keys and its `meta`), every key at any depth of every JSON value, and every string outside the allowlist's exact places (`tools/namescan/allowlist.go`, section 4's two tables in the new names). By default it reads the four converted world files, which must all exist. `BATON_RESIDUE_DATA=DIR` reads a SQLite data directory read-only, `BATON_RESIDUE_DATABASE_URL` a PostgreSQL database in one read-only snapshot, and `BATON_RESIDUE_FIXTURES=DIR` every fixture in a directory. It logs, by allowlisted place, how many user-text values hold a word.
- **Seeded cases**, with stand-in words of their own fingerprints: the matcher (case, substrings, adjacent and overlapping windows, a rolling-hash match refused by SHA-256); a scratch tree, walked and as a git repository, with every exception and its boundary (`tools/oneoff/renamed/` is read); a scratch fixture with a word at every kind of place, allowed and forbidden; and scratch SQLite and PostgreSQL databases whose table, column, index and trigger names hold the word.

Both scans fail until the build ends, as the plan expects.

### The residue allowlist against the oracle (RC2-04)

`oracle/as-fixture.jq` turns each statement into the fixture it states (`{"canon": V}` as V's JSON text, an unstated hash and the note as empty strings). `TestResidue` with `BATON_RESIDUE_FIXTURES` on those four passes: no finding. User text that holds the word, by allowlisted place, in the follow-up: `connection.revoke_reason` 2, `decision.options` 2, `decision.question` 1, `decision.search_text` 1, `decision_answer.comment` 1, `entry.body` 1, `summary.goal` 2, `summary.status` 1, `ticket.title` 2, `ticket_label.label` 1, `workspace.config` 2 (a label and a decision kind's role), `proposal.body` 7 (the same in three proposed configs, and a reason), `idempotency.key` 19, and in events `event.idempotency_key` 19 and the payloads of `config.changed`, `connection.revoked`, `decision.raised`, `decision.answered`, `entry.appended`, `proposal.created`, `summary.updated` and `ticket.created`. Slices 1, 2a and 2b hold the word only in a ticket's title and goal, a revoke reason and idempotency keys.

As a control, the same scan on the four old fixtures reports 2,895 findings: the old tables, columns, types, actor keys, payload keys, credential kinds and notes.

### Checks run

| Check | Result |
|---|---|
| The moves (47815b9): nine renames, each with no changed line | Pass |
| `jq -r -f oracle/oracle.jq` on each of the four fixtures; the output parses as JSON (`jq -e .`) | Pass, 4 of 4 |
| `about.left` of each statement | Empty, 4 of 4 |
| The oracle run twice on each fixture, compared with `cmp` | Byte-identical, 4 of 4 |
| A separate jq check of each statement against its input (scratch, not committed): the same tables, renamed, and row counts; every column outside 2.3's and 2.4's rules equal to the input; kept payloads, payload hashes and actor records byte for byte; every actor record holding a P20 key changes, and no other; every hash unstated; the `events` list agrees with the rows; the counts add up; no table, column, type or key names either word | Pass, 4 of 4. On a copy with five values tampered, it reported each |
| P20's count: actor records that change across the four | 1,308 of 1,316, as the plan states |
| The scratch copy for the untaken paths (above) | Pass |
| `go build ./...` | Pass |
| `gofmt -l tools/namescan`, `go vet ./tools/namescan` | Clean |
| `go test -run TestImportGraph ./internal/app`, for the new package's place in the import graph | Pass |
| `go test ./tools/namescan`, the seeded and matcher cases (9) | Pass; the PostgreSQL case skips without `BATON_TEST_PG_URL` |
| `scripts/with-postgres.sh go test -run TestResidueSeededPostgres ./tools/namescan` | Pass, on PostgreSQL 17 |
| `TestNoOldNames` on the tree | Fails, as expected until the build ends: 6,520 matches in 301 of 723 files read. `grep -oi` over the same files counts 6,512 in their contents, and 8 paths hold a word: 6,520, the same |
| `TestResidue`, default | Fails, as expected: the four converted world files do not exist until B3 converts them |
| `TestResidue` on the oracle's four statements (RC2-04) | Pass, no finding |
| `TestResidue` on the four old fixtures (control) | 2,895 findings |
| A scan of every new and changed file for local paths, the owner's names and login, and email addresses | Pass: none |
| `scripts/check-names` | Not run: no private names list is present in this worktree, so it would print "skipped" |

### R90 triage

**T1. The allowlist check's first run.**
- *What failed:* the shell command that wrote the oracle's four fixture forms stopped before writing any: `no matches found` for `rm -f <scratch>/asfix/*.json`.
- *Kind:* environment: zsh refuses a glob that matches nothing, and the scratch directory was new.
- *Evidence:* the shell's message, exit 1, and an empty directory.
- *Fix:* the command no longer removes files from a new directory.
- *Re-run:* the four forms were written and the check passed.

**T2. The control's first run.**
- *What failed:* `TestResidue` with `BATON_RESIDUE_FIXTURES=tools/oneoff/rename/testdata` reported an error instead of findings.
- *Kind:* tooling, the run's setup: that directory also holds the old scope's oracle, which is not a fixture, and `ReadFixture` refuses it ("no tables").
- *Evidence:* the test's output.
- *Fix:* the control reads a scratch directory holding only the four old worlds.
- *Re-run:* 2,895 findings, as above.

Nothing in the product failed. The two scans' failures on the tree and on the missing converted fixtures are the state the plan expects at this stage, not failures to triage.

### Plan gaps

Each with the choice taken, the one closest to the plan's intent. None changes an owner decision or the owner's data. Each needs the coordinator's ruling, which the oracle follows.

**G9. A `connection.add` record's `target`.** R3 and ruling 6 give `handle` to the target of the connection id operations only (O7 to O11) and keep every other target, "so a record's target is what the new code writes". But `connection.add`'s new route, `POST /v1/agents/{handle}/connections` (O5), has `{handle}` in its path too, so the new code's target for it holds `handle`, while the 21 converted `connection.add` records keep `{}`. *Taken:* the plan's letter: only O7 to O11 gain `handle`. *If ruled the other way:* the handle comes from the record's answer (`connection.id`, then that connection's agent), and the oracle is regenerated. `TestRenamedShapesMatchNewWrites` compares targets, so it meets this either way.

**G10. "Rows changed per table"** in the report (3.2 step 7) is not defined. Every event row changes (its hashes), as do every workspace and the instance (their heads). *Taken:* the oracle states both readings: `rows_changed`, any value that differs, hashes and heads included; and `rows_changed_by_rule`, R1 to R8 and the heads apart. B3's report should print the one the coordinator rules, or both.

**G11. Rewritten JSON columns are canonical.** 2.3 says a rewritten payload or actor record is exactly `canon.Marshal` of its new value, and R8 says the same of `workspace.config`; R1 and R3 do not say it of `proposal.params` and `body` or `idempotency.target` and `response_body`. Every stored JSON column in the four fixtures is already canonical (checked with jq). *Taken:* the oracle states a rewritten JSON column as `canon.Marshal` of its new value, and an unchanged one byte for byte.

**G12. R3 for `principal.get` and `principal.list` records.** R3 decides `principal.create` and `principal.update` and maps "every other old operation one to one", which these two are not, since each becomes a person's or an agent's operation. Reads keep no record, and the four fixtures hold none. *Taken:* `principal.get` by the row `target.handle` names, as `principal.update`; a `principal.list` record stops the oracle. The plan's hand-built cases (R112f) cover the connection reads only.

**G13. P8 names every new type.** P8 says `$.result_type` takes "values as E1 to E5 and E7". *Taken:* the oracle looks up the event an approval names, checks its old type, and writes that event's new type, so any of E1 to E13 would follow; only E1 to E5 and E7 occur, since only agents are proposed.

**G14. The residue scan's readings of section 4.** *Taken:*
- in a database, it also reads the stored schema text (SQLite's `sqlite_master.sql`; PostgreSQL's index, constraint and trigger definitions and function sources), not only the names, so R7's partial index predicate is read too;
- a fixture's `logins` (handles and their throwaway passwords) are user text and are not read; its `meta` is read whole;
- a wait's `target`, `owed_by` and `owed_to` (the party rule): the part after the first colon is user text and the prefix is not; a string with no colon (an id or a key) is user text whole;
- `idempotency.response_body`'s "strings under X at any depth" is the string's nearest key, array indexes aside.

**R112's gaps as they stand now.** G1 holds: the oracle states no hash, and names the check that proves each. G2 and G3 fell with migration 07100 (R113b). G4: the kept directory is at `tools/oneoff/rename/testdata/followup-configdir/`, and its converted form, B3's, at the old path. G5 holds: the role named for the word comes through the decision kind `hardware`, in the follow-up only. G6 holds, for any old type an approval names (G13). G7 holds: ticket labels and a proposal's config are in the allowlist. G8 holds, for B1's shapes test.

### Not in contract 1

B2's later groups (plan section 8, "Then, committing after each group"):
- `scripts/make-upgrade-fixture.sh`'s generic half in the new words (T10); until then the script is absent, and the README still names it (T6, B2's docs pass);
- `make-old-worlds.sh`'s own default paths and help, which still name its old place, and the `--keep-dir DIR` option the tool's demo needs (section 7);
- `TestResidue` on both engines after loading each converted fixture, which needs B3's edited migrations and a loader;
- the bundle scan, `TestAllowlistCoversTextFields` and `TestRecordedPages` (section 7).

### The oracle's independent check (ruling 33)

R115c, step 2, on 2026-10-16, before B3's rewrite body (f4e751d). The second reader was neither B2 nor B3. It read the plan as it stood at d693f73 (last changed at 72fd933) with R115, and the oracle's statements as at fc8dc33. From the plan alone, it wrote its own implementation of 2.2 to 2.4, R3's table and 2.11's storage names, in Python, and ran it on the four fixtures. It then compared its output with the oracle's statements:
- every table, row and column, each canonical JSON value compared as a value;
- each event statement with its `was`, and each stream's statement, all but the new head's hash;
- every count, the logins and the meta.

A column the oracle leaves unstated must be a hash column, and the second reader's rewrite must change it. Its files are in the session's scratch directory, not in the tree.

| Check | Result |
|---|---|
| Its output against the oracle's, on the four fixtures | No difference |
| Statements checked by hand (R116) | 144, no mismatch |
| A fifth world, made from the follow-up fixture with the cases no fixture holds (see the note below), run through both | One difference, a count: `R1_proposals` is 18 in the oracle's statement and 17 in the second reader's (G90, under *Review round 3*) |

The fifth world's cases: seven redacted events; `principal_disabled` as a session's end reason and as a revocation's reason; an actor recorded with credential `machine_token`; the wait kind `principal` in PA's config, in its last `config.changed` and in proposal PA-P34; two R3 records found by handle; and a `grant.cascaded` event. Its chains were then recomputed.

**R116a's 21 targets.** 9dd1e6d, after the check, regenerated 21 `connection.add` records' `target` (*R116a: the oracle, regenerated*, under *Build: B2*). No reader but B2 has checked those 21 values. B2 checked them with `diff` and `cmp`. The tool's R3 agrees with them, but it follows the same method R116a sets out: the connection id from the stored answer, then that connection's agent. So the agreement shows that both follow the ruling, not that two readers reached the same values independently.

On 2026-10-20, the second reader's own comparison was run again, on its output from the check, unchanged:
- against the oracle's statements at fc8dc33, it finds no difference, so the check's result is reproduced;
- against the oracle's statements as they stand (unchanged since 9dd1e6d), it finds 21 differences and nothing else. Each is a `connection.add` record's `target`: `{"handle": …}` in the oracle's statement, `{}` in the second reader's.

So everything else the oracle states still carries the second reader's result. The 21 values are listed below by the row's place in the fixture's `idempotency` table (counting from 0), with the agent's handle:

| Fixture | Rows and handles |
|---|---|
| slice1 | 2 impl-1; 3 impl-1; 9 rev-1 |
| slice2a | 2 impl-1; 5 rev-1 |
| slice2b | 2 impl-1; 5 rev-1; 148 rev-1; 149 impl-1 |
| followup | 6 impl-1; 40 rev-1; 41, 42 and 43 rev-2; 44, 45 and 46 impl-1; 47 and 48 rev-1; 125 and 127 coord-1 |

*Needed at the confirmation* (R115c step 9): a reader who is neither B2 nor B3 checks these 21 by hand against the old fixtures.

## Contract 2: the schema and the tool's skeleton (B3)

Plan section 8, contract item 2 (R115c, step 3): the 11 migration files edited in place and one renamed (3.6), the release guard lifted (3.7), and the tool's skeleton in `tools/oneoff/rename/` (3.2, 3.9) with steps 0, 1, 2, 5 and 6, its rewrite a stub that errors, and `TestConvertedEqualsFresh`'s schema half passing on both engines (3.8). Two commits on `rename-step`, then this record:

| Commit | What |
|---|---|
| 18dd731 | The migrations edited in place, `01000` renamed, the release guard lifted |
| ad7186a | The tool's skeleton, its frozen inputs, three tests and two guards |

Between 18dd731 and B1's contract commit the server's SQL still names the old tables, so the server's database tests fail (R115c); neither builder fixes the other's area.

### The schema (18dd731)

The 11 files of 3.6 now create 2.11's names directly: the tables `actor` and `connection`; the 17 columns; the 11 indexes, with `credential_live_per_connection`'s predicate naming `connection_token`; and every `REFERENCES` to the two tables. `01000_machine_install_live.sql` is `01000_connection_install_live.sql`. Each edit renames only; whitespace in two `CREATE TABLE` blocks (`entry`, `proposal`) is realigned for the longer column names, which the schema comparison normalises. Comments that named either word say what is true now (R114a); the enrolment request's says *a host asking to be let in as a new connection* (2.0b). `00004`, `06003` and the other five files are unchanged. No SQL file names either word (`grep -i`), and the tree scan's count fell from 6,520 matches in 301 files to 6,419 in 289, none in `internal/store/migrations/`.

**The release guard, lifted** (3.7). `released` is empty, `lastReleased` is 0, and `TestSlice1MigrationsUnchanged` and `TestNoMigrationBelowReleased` skip with "lifted for R113b until the rename step's confirmation". For the re-arm's check (RT2-20), the two Go migrations' pins before the lift, which their files still equal at 18dd731:

| File | SHA-256 |
|---|---|
| `00004_event_append_only.go` | `ab58ec6e7756ef55e9aef7c148788b029468b79263e067e6157b2c9274bc1c6e` |
| `06003_answer_insert_only.go` | `36ee9b07efcd54a934a96b418906e086c567522381efeae94ebe17eeb50e143a` |

### The tool's skeleton (ad7186a)

`tools/oneoff/rename`, a `package main` in the main module, never imported. It carries its own names (2.11's tables, columns and indexes) and both chain-hash field lists (ruling 19), and reads no server code but `store.Open`'s instance lock and `canon`.

| Command | State |
|---|---|
| `check --data DIR` or `--database-url URL`, `[--wait D] [--lock-only]` | Built: steps 0 and 1 under the instance lock, writing nothing; prints each stream's events and head hash and the proposals verified. The counts and before-digests come with step 7 |
| `convert …` | Steps 0, 1 and 2 run, then the rewrite's stub refuses ("the rewrite of events and rows (3.2 steps 3, 4 and 7) is not built yet; nothing was changed") and everything rolls back. `--report` and `--expect-*` are accepted and not yet acted on |
| `schema-diff A B` | Built: 3.8's comparison, the one the test uses |
| `digest`, `fixture`, `configdir` | Refuse: not built yet |

What each built step does:
- **Step 0** reads goose's highest version (07003 only) and the schema: every old table and the 17 old columns, and no new one, is the input; the reverse is the tool's own output ("already converted; nothing to do", exit 0); anything else is refused, naming what it found. A data directory without `baton.db` is refused before anything is opened, so no empty database is made.
- **Step 1** verifies, under the old field names, everything `check.Verifier.Verify` does (gap-free sequence numbers from 1, `prev_hash`, payload hash of unredacted events, chain hash, times, `actorAgrees` on the old keys, the redaction marker, and every redacted event named by a later `redaction.applied`), plus the stream's head as two checks (last seq and its hash), the streams read from `event` (a `workspace_id` with no workspace row is refused, RT2-06), and every proposal's `body_hash` in its row and its `proposal.created`, with the row's operation, params and body equal to the event's (RT2-07). A break stops it: "found a broken chain in PA at seq 10 (payload hash differs); nothing was changed".
- **Steps 2 and 6** lift `event_no_update` and `decision_answer_no_update` when present (SQLite: the stored statement kept and the trigger dropped, then run again byte for byte; PostgreSQL: `DISABLE` and `ENABLE`, refusing a trigger in any other state than enabled or disabled).
- **Step 5** renames the 17 columns, then the 2 tables, then the 11 indexes. SQLite cannot rename an index, so each is dropped and made again from SQLite's own statement, which by then names the new table and columns, under its new name; R7's literal `'machine_token'` becomes `'connection_token'`, and must occur exactly once. PostgreSQL renames 10 indexes in place and remakes R7's from `pg_get_indexdef`. On PostgreSQL it then reads `pg_constraint` and renames each constraint whose name is exactly the convention's (PostgreSQL's `makeObjectName`: `_pkey`, `_fkey`, `_key`, and `_not_null` on PostgreSQL 18) for its old table and columns. It refuses SQLite's `legacy_alter_table` on.

The whole is one transaction (`convertDB`). `TestConvertedEqualsFresh` runs it with an internal option that skips the stub, steps 0, 1, 2, 5 and 6 only; the command line never sets it.

**Frozen inputs** (3.9; RT2-15), in `tools/oneoff/rename/testdata/`:
- `migrations/`: the 16 SQL files at fd7416b (fd7416b740758535a7f62125998fa705abc43556), extracted with `git show`. The migrations had not changed between fd7416b and d693f73 (`git diff` empty), and 12 of the 16 equal the release guard's old pins byte for byte; 07000 to 07003 were never pinned. The old schema is built from them and the live Go migrations.
- `openapi.json`: `api/openapi.json` at fd7416b, SHA-256 `c6b000da005bfdacfca9002a7b62f7d4e4084e329be58194ef396579f5c87de2`, for R3's response bodies, frozen before B1 regenerates the live one.

**Tests**, each on both engines (`testenv.ForEach`):
- `TestConvertedEqualsFresh` (3.8, the schema half), guard `rename_schema` ("the tool leaves the index principal_handle under its old name"). It builds the old follow-up world (frozen SQL plus the live Go migrations up to 07003, then every row of `followup-world.json`), checks that the full `convert` stops at the stub with every trigger still on, converts the schema, and compares it with a fresh install made by the edited migrations up to 07003. Proven rather than assumed: before, the old database holds all 14 constraint names of the plan's table in 2.11 (PostgreSQL) or `sqlite_autoindex_principal_1` and `sqlite_autoindex_machine_1` (SQLite); after, each new name and none of the old, with no constraint or automatic index naming either word, and the tool renamed exactly 2 tables, 17 columns, 11 indexes and 14 constraints (0 on SQLite). The triggers are all back (4 on SQLite, 6 on PostgreSQL), and a second run answers "already converted".
- `TestSchemaDiff` (RT2-14): two fresh installs that differ only in an index made last, an extra goose row (which also moves `sqlite_sequence`) and `pg_dump`'s `\restrict` keys compare equal; one index name, one column, one constraint name (PostgreSQL) and a `sqlite_stat1` table (SQLite, after `ANALYZE`) each differ.
- `TestToolRefusesTamperedChain` (PS-06, RS-I14, RT2-06, RT2-07), guard `rename_verify_first`: the untouched world's `check` verifies 3 streams and 34 proposals; then 14 tampered worlds, each tampered before loading: an edited payload, type and object type; an actor column unlike its record (re-chained, so only that check fails); a deleted event; a head naming the wrong hash; an event past the head; a time running backwards (re-chained); a redacted event without the marker; a redacted event no `redaction.applied` names; a stream naming no workspace; a proposal body edited after its hash; a proposal row whose body (re-hashed) or operation differs from its `proposal.created`. In each, `check` exits 1 naming the break, `convert` returns it, and the schema is as it was.

**How the comparison is known to be substantive.** On SQLite each side has 97 `sqlite_master` rows and 23 tables; on PostgreSQL each `pg_dump` has 1,505 lines, 629 after normalisation, and its `\restrict` and `\unrestrict` lines (pg_dump 17.11 prints them) and goose's table, identity sequence and key are removed. `schema-diff` refuses an empty schema rather than calling two of them equal.

### Checks run

| Check | Result |
|---|---|
| `git diff fd7416b d693f73 -- internal/store/migrations api/openapi.json` | Empty: the frozen copies are the inputs as the plan dates them |
| The 12 pinned frozen SQL files against the old `released` map | Equal |
| `go build ./...` | Pass |
| `gofmt -l` and `go vet` on `internal/store/migrations` and `tools/oneoff/rename` | Clean |
| `scripts/with-postgres.sh go test ./internal/store/migrations`, `BATON_REQUIRE_PG=1` | Pass: `TestAnswersInsertOnly` on both engines; the two release tests skip |
| `scripts/with-postgres.sh go test ./tools/oneoff/rename`, `BATON_REQUIRE_PG=1`, PostgreSQL 17 | Pass, both engines: `TestConvertedEqualsFresh`, `TestSchemaDiff` (6 cases), `TestToolRefusesTamperedChain` (14 cases and the control) |
| `go test -tags guardtest`, `BATON_GUARD_OFF=rename_schema`, `TestConvertedEqualsFresh` | Fails on both engines, as it must: `principal_handle` only in A, `actor_handle` only in B, and 10 indexes renamed |
| `go test -tags guardtest`, `BATON_GUARD_OFF=rename_verify_first`, `TestToolRefusesTamperedChain` | Fails on both engines, as it must: all 14 cases (check exits 0, convert reaches the stub) |
| `go test -tags guardtest ./tools/oneoff/rename`, every guard on | Pass |
| The command line by hand, on scratch copies of the old follow-up world (SQLite) | `check` exit 0, the 3 streams' heads and 34 proposals; `check --lock-only` 0; `convert` 1, the stub's refusal, rolled back; `schema-diff` against a fresh install 1 before the conversion and 0 ("the schemas are equal") after; `check` of the converted copy and of a fresh install 0, "already converted"; `check` of a directory without a database 1, with nothing made; `check` naming no database 2, with the usage; `digest` 1, not built |
| `go test -run TestNoOldNames ./tools/namescan` (B2's) | Fails, as expected until the build ends: 6,419 matches in 289 places, none in the migrations |
| `go test -run TestImportGraph ./internal/app` | Fails: "tools/oneoff/rename imports canon", "imports store". A plan gap, G15 |
| `go test ./internal/store` (B1's), SQLite | Fails, as R115c expects: "table event has no column named actor_principal_id" until B1's contract commit |
| A scan of every new and changed file for local paths, the owner's names and login, and email addresses | None |

### R90 triage

**T3. The column realignment's first run.**
- *What failed:* the helper that realigned `entry`'s and `proposal`'s column blocks after the longer names wrote `TEXT     NOT NULL` and `TEXT  ,`.
- *Kind:* tooling, a one-off helper script of B3's: its pattern kept the old padding.
- *Evidence:* the diff of both files.
- *Fix:* the helper rewritten to strip the old padding.
- *Re-run:* the columns align; the equivalence test passes (its comparison normalises white space in any case).

**T4. The tool's commit, first attempt.**
- *What failed:* `git commit` refused: `pathspec '… …' did not match any files`.
- *Kind:* environment: zsh does not split an unquoted variable into words, so the list of paths reached git as one path.
- *Evidence:* git's message; nothing was committed.
- *Fix:* the paths listed in the command itself.
- *Re-run:* ad7186a.

**T5. The verify guard's case stopped at its control.**
- *What failed:* with `rename_verify_first` off, `TestToolRefusesTamperedChain` failed on its untouched-world control with `t.Fatalf`, so no tampered case ran.
- *Kind:* tooling, the test's own shape.
- *Evidence:* the guard-off run's output.
- *Fix:* the control reports with `t.Errorf`, so every case runs.
- *Re-run:* all 14 cases fail with the guard off on both engines, and pass with it on.

**T6. `TestImportGraph`.** A plan gap, G15 below. Not fixed here: the file is B1's.

### Plan gaps

Each with the choice taken, closest to the plan's intent. None changes an owner decision or the owner's data.

**G15. The import graph does not place the tool.** 3.9 says the tool shares `canon` and `store.Open`'s instance lock with Baton, but `TestImportGraph` (`internal/app/importgraph_test.go`) allows a tool only `app`, `api` and `client`, plus a per-tool `toolExtra` that names only `tools/soak`. So it fails with "tools/oneoff/rename imports canon" and "imports store". *Taken:* the tool imports both, as the plan says. *Needed:* `toolExtra["tools/oneoff/rename"] = {"store", "canon"}` in B1's file, or the coordinator's placement; test-only imports (`store/migrations`, `testenv`) are not counted by the test. The floor's sub-package (`tools/oneoff/rename/floor`, B1's) imports `api`, which tools may already.

**G16. `lastReleased` while lifted.** 3.7 says `released` is emptied and both tests skip; it says nothing of `lastReleased`. *Taken:* 0, so the lifted file states no release at all; the re-arm sets 7003.

**G17. Step 1's streams.** 3.2 says the streams are "every distinct `workspace_id` in `event`, not the rows of `workspace`". *Taken:* both, with the instance stream: every workspace row is verified as `check.Streams` does (a workspace with no events must have head (0, "")), and a `workspace_id` in `event` with no workspace row is refused. The union covers what either reading covers.

**G18. A redacted `proposal.created`.** RT2-07 compares a proposal row with its event, but a redacted event's payload is the marker. *Taken:* the row's own `body_hash` is still verified against its params and body; the comparison with the event is skipped for a redacted one. None of the four fixtures holds one.

**G19. The follow-up world's foreign-key cycles.** Its rows hold two cycles that a loader checked per statement (PostgreSQL) cannot insert in any table order: `principal.grant_id` and `provisioning_grant.grantee`; `machine.request_id`, `enrolment_request.machine_id` and `credential.machine_id`. *Taken:* the tool's test loader defers `principal.grant_id` and `machine.request_id` (and `entry` and `decision`'s self-references, as `upgrade_test.go` does), setting them once every row is in. For B1: `loadFixture` (`upgrade_test.go:192`) has no follow-up spec yet; `TestUpgradeFromFollowupWorld` needs the same two deferrals, under the new names (`actor.grant_id`, `connection.request_id`).

PostgreSQL 18's `_not_null` constraint names follow the same rule in the code, but only PostgreSQL 17 ran here (the one `with-postgres.sh` finds, and CI's), so that branch is unexercised.

### Not in contract 2

B3's later group (plan section 8, "Then, committing after each group"):
- steps 3, 4 and 7: the rewrite of events and rows, the digests, `--expect-before` and `--expect-after`, and the report; `digest`, `fixture` and `configdir`; `check`'s counts, before-digests and user-text counts;
- `TestConvertedEqualsFresh`'s data half, `TestToolMatchesOracle` and the other tests of section 7, among them `TestToolHashFieldsPinned`, which needs B1's new `store.Event.HashFields`, and `TestToolNotImported`;
- `notes/`, the converted fixtures and configuration directory in `internal/apitest/testdata/`, `window.sh` and `demo.sh`.

The next stage is B1's compiling contract commit (R115c, step 4).

## Contract 3: the server's compiling contract (B1)

Plan section 8, contract item 3 (PS-27; R115c, step 4). Two commits on `rename-step`, then this record:

| Commit | What |
|---|---|
| 36d90a9 | `tools/oneoff/rename/floor/floor.json`, the floor's golden file, written from the registry before the rename (section 11) |
| ce11f73 | The compiling contract commit: every server name of section 2, the shared Go names, the SQL, the readers of stored keys, `audit verify`'s checks, the regenerated OpenAPI and `schema.d.ts` |

### The floor's golden file (36d90a9)

`internal/api`, `internal/registry`, `internal/auth` and `internal/core` had not changed between fd7416b and 01f4076 (`git diff` empty), so the registry read before the rename is fd7416b's. The file lists every operation (83: 82 routed, 1 system) with `IsFloor()`, `Creds.Kinds()`, `Access` and `Scope`, 35 of them on the floor; `auth.rowKinds` and `auth.credKinds`; and `core.credKind` for every actor credential and kind. The maps are unexported, so they were read by throwaway in-package tests, deleted before the commit. `TestFloorUnchanged` is B1's next group.

### The contract (ce11f73)

What it holds, by the contract's list:
- **Every API name of section 2.** `person.create`, `.list`, `.get`, `.update` and `.reset_link` at `/v1/people`, people only; `agent.create` (proposable), `.list`, `.get` and `.update` at `/v1/agents`; `connection.add` at `POST /v1/agents/{handle}/connections`, and the id operations at `/v1/agents/{handle}/connections/{id}`, where a handle that is not the connection's agent's reads as an unknown id; `connection.list` at `/v1/connections` with an `agent` filter; `connection.enroll` at `/v1/enroll`; `provision.connection_add` at `/v1/provision/connections`. The `Person*`, `Agent*` and `Connection*` schemas (F1 to F27), with `kind` gone from both kinds' schemas and `agent` from `connection.add`'s body; the party `actor:<handle>` and the wait kind `actor`; `connection_mismatch`, `connection_token`, `connection_revoked` and `actor_disabled` (C1 to C7); `api.ProposableOperations` and every proposal switch (Q1 to Q4), and the floor check on `params.handle` (Q5). The registry's `Events` lists follow 2.2, which the new `TestActorEventsDeclared` checks.
- **Events and records.** `person.*` or `agent.*` by the actor's kind, object types `person` and `agent` (`setup.completed`'s is `person`); payload keys `person`, `agent`, `member` (the `member.*` events) and `actor` (`session.*`, `credential.issued`); `agent_created`; every event's actor record says `id` and `connection`.
- **The shared Go names.** `core.Actor.ID` and `ConnectionID`; `store.Event.ActorID` and `ActorConnectionID`, whose `HashFields` keys are `actor_id` and `actor_connection_id`; `clock.ActorPrefix` `a` and `ConnectionPrefix` `c`; `auth.KindConnection` `c`, with `auth.KindConnectionM` (`m`) accepted as a connection token and never issued (ruling 21); `registry.Connection`; the `api` schemas.
- **The golden vector.** `TestChainHashGoldenVector` is pinned at `cf98a0038364ccd6f77adde66433789885c0b3b6bdc0c3cd4555cda4ecd17ade`, the independent check's value. It was recomputed here from the formula first (the vector's canonical JSON with the actor record's keys `id` and `connection` and the hash's keys `actor_id` and `actor_connection_id`, its values unchanged, through `shasum -a 256`), and the code produces the same value. With the letters `a_01` and `c_01` instead it would be `810fd5f0…`: the vector keeps issued letters, as ruling 21 does.
- **Every SQL string** names the tables `actor` and `connection` and the renamed columns, `connection.agent_id` wherever a connection's agent is meant (found by a scan of every string literal that names the `connection` table, then by reading).
- **The identity checks split by kind:** "a person without their person.created" and "an agent without its agent.created"; the grant audit's substring `"connection":"`.
- **The two other readers of stored keys (RC2-12):** `check`'s `actorAgrees` decodes `id` and `connection` and names `actor_id` and `actor_connection_id` in its errors; the workspace member replay decodes `member`.
- **`who_can.credential` and `credLabel`:** `connection_token` and "connection token"; `who_can.actors`.
- **`audit verify`'s module checks (3.1, ruling 8):** `app.AuditChecks()`, the foundation's checks and every module's from `app.Modules()` without `app.New`, and `app.AuditSnapshot`, which runs a function in one read-only transaction (a read transaction on SQLite's WAL; `REPEATABLE READ READ ONLY` on PostgreSQL). `proposal.Replay` compares `params` as well as the body. The CLI's call to them, and the head hash it prints, are B2's (`internal/cli/audit.go`).
- **Files (2.11):** `internal/api/connection.go`; `internal/identity/connection.go`, `connection_test.go`, `connection_update_test.go`; `person.go` and the new `agent.go` for the split; `person_test.go`.
- **The regenerated OpenAPI and `schema.d.ts`**, by `scripts/gen-api.sh`: 86 operations, 39 of them on the floor, as section 11 counts (the five old identity operations became five `person.*` and four `agent.*`). Neither file names either word.
- **The import graph (B3's G15):** `toolExtra["tools/oneoff/rename"] = {"store", "canon"}` in `internal/app/importgraph_test.go`, which says the entry goes when the tool does.

**Facts for the docs pass (T11, appendix E7).** The chain hash covers the actor JSON and its four copied columns under the keys `actor_id`, `actor_kind`, `actor_session_id` and `actor_connection_id`; the actor record's keys are `id`, `kind`, `handle`, `credential`, `credential_id`, `connection`, `host_label`, `host_label_reported`, `session`, `role`, `roles`, `responsible`, `client`, `model`, `harness`, `harness_version`. New ids are `a_` (people and agents) and `c_` (connections); new connection tokens `bt_c_`.

**Outside B1's files, identifier references only** (plan gap G20): `internal/cli` (`call.go`, `configdir.go`, `enroll.go`, `session.go`, `configdir_test.go`, `cut_test.go`, `enroll_request_test.go`, `fake_test.go`), `internal/client` (`ops.go`, `client_test.go`) and `tools/soak` (`followup.go`, `ops.go`, `world.go`): renamed types and fields, and `gofmt`'s realignment. No string, help text, JSON key or behaviour of theirs changed. `tools/oneoff/rename` needed nothing.

### Checks run

| Check | Result |
|---|---|
| `go build ./...` | Pass |
| `gofmt -l` on every Go file; `go vet ./...` | Clean |
| Silent collisions: the `shadow` analyzer (`golang.org/x/tools` v0.51.0, from the module cache) on the tree before the commit (a `git archive` of 36d90a9) and after, compared by file and message | No new shadowing by a renamed name: every difference is an `err` report, the renamed files' under their new names, two more in `connection.go`'s new code, one in `app/local.go`, and two fewer in `person.go` |
| `TestChainHashGoldenVector` | Pass, at the independent check's value |
| `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -count=1 -p 1`, one package at a time, PostgreSQL 17 and SQLite: `clock`, `canon`, `registry`, `problem`, `store`, `check`, `auth`, `workflow`, `lint`, `watermark`, `seed`, `core`, `api`, `workspace`, `identity`, `proposal`, `decision`, `entry`, `feed`, `secevent`, `httpapi`, `app`, `ticket` | Pass, every package, both engines |
| The same for `internal/apitest` | Every test passes but `TestUpgradeFromSlice1World`, `TestUpgradeFromSlice2aWorld` and `TestUpgradeFromSlice2bWorld`, which fail only because `internal/apitest/testdata/` holds none of the converted fixtures yet ("open testdata/slice1-world.json: no such file or directory"), as section 8 expects |
| Every `guardcases.txt` line in B1's packages names a test that exists | Pass |
| `TestNoOldNames` (B2's) on the tree | Fails, as expected until the build ends: 1,374 matches in 94 places, from 6,419 in 289. None in B1's or B3's files: what is left is B2's (`web/src` 45 files, `web/e2e` 21, `internal/cli` 9, `tools/soak` 6, `internal/client` 4, `demo` 4, `docs/phase-1` 2, the README, `scripts/`, `web/ui-guardcases.txt`) |
| `npm --prefix web run typecheck` | Not run: the worktree has no `web/node_modules`, and the web waits for the Web phase (R111b). The regenerated `schema.d.ts` makes the web's old names type errors, as W4 expects |
| A scan of the diff and the commit message for local paths, the owner's names and login, and email addresses | None |

### R90 triage

**T7. The first build after the mechanical pass.**
- *What failed:* `go build` refused `internal/core/cmd.go`: "actor redeclared in this block", where `var actor, principal, session string` had become two variables named `actor`.
- *Kind:* tooling: B1's rename script, which renamed a local variable onto an existing one.
- *Evidence:* the compiler's message.
- *Fix:* the id variable is `actorID`. Silent collisions of the same kind, a renamed variable shadowing one still used, would compile, so the `shadow` comparison above was added.
- *Re-run:* the build passes, and the comparison finds none.

**T8. The field fixer changed nothing at first.**
- *What failed:* B1's helper that renames a field at the compiler's reported positions left every `c.Actor.ActorID` as it was.
- *Kind:* tooling: the compiler reports a selector's position at the field, not at the start of the expression, which the helper assumed.
- *Evidence:* its "LEFT" lines, each pointing at `ActorID`.
- *Fix:* the helper also matches the field at the reported column.
- *Re-run:* every site renamed, and the build passes.

**T9. Identifier fixes in the CLI did not apply.**
- *What failed:* `sed 's/api\.MachineEnrolled\b/…/'` left the CLI's references unchanged.
- *Kind:* environment: macOS `sed` has no `\b`.
- *Evidence:* the next build's same errors.
- *Fix:* `perl -pi`.
- *Re-run:* `internal/cli` builds and vets.

**T10. A stray binary in the worktree.**
- *What failed:* `go build ./tools/soak`, run to see its errors, wrote a binary named `soak` at the worktree's root.
- *Kind:* tooling: `go build` of a single main package writes its binary.
- *Evidence:* `git status`.
- *Fix:* deleted before the commit; the commit names its paths, so it could not have been committed.
- *Re-run:* the tree is clean.

**T11. Tests after the rename.** Each a test's expectation or B1's own miss, none in older code:
- `internal/seed` panicked at start: `agent.create`, `.list`, `.get` and `.update` had no typed mount in `internal/httpapi/huma.go`. *Kind:* product, B1's miss. *Fix:* the four mounts. *Re-run:* pass.
- `internal/identity`: `person.reset_link` of an agent's handle answers the 404 of an unknown handle (ruling 3), where the test expected 400; the checks test inserted only an agent without its event, so the person check could not fail; two enrolments expected a `bt_m_` token where new ones are `bt_c_` (ruling 21, T5). *Kind:* the tests' expectations. *Fix:* the tests follow the plan. *Re-run:* pass, both engines.
- `internal/proposal`: a `person.create` proposal is refused by `proposal.create`'s schema (400), since the operation is outside the proposable set; the test expected 422. The operator-flag case cannot be sent at all, since `agent.create` has no operator field. *Kind:* the test's expectation (plan gap G25). *Fix:* `person.create` joins the schema-refused case; the operator case goes. *Re-run:* pass.
- `internal/core`: `TestEventActorSurvivesRename` looked for a connection id starting `m_`; the fixture makes new ones, `c_`. *Kind:* the test's letter check (RC2-05). *Fix:* `c_`. *Re-run:* pass.
- `internal/httpapi`: `TestSchemaRefusalFits` posted to `/v1/connections`. *Kind:* the test's route. *Fix:* `/v1/agents/impl-1/connections`. *Re-run:* pass.
- `internal/apitest`: `TestRealEnvBuildsThroughOperations` counted one event type; the real world's lead is a person. *Kind:* the test's expectation. *Fix:* it counts `person.created` and `agent.created`. *Re-run:* pass.
- `internal/api`: `TestOpenAPIMatchesCommit`, until `scripts/gen-api.sh` ran after the last doc change. *Kind:* the expected regeneration. *Re-run:* pass.

### Plan gaps

Each with the choice taken, closest to the plan's intent. None changes an owner decision or the owner's data.

**G20. Ownership and "across the whole tree".** Section 8's contract item renames "the shared Go names across the whole tree, so every package compiles", and `go build ./...` must pass, but `internal/cli`, `internal/client` and `tools/soak` are B2's. Type and field names cannot be aliased away. *Taken:* in B2's files, Go identifier references only, as a `gopls` rename would change them (listed above); every string, JSON key, help text and behaviour stays for B2's group.

**G21. The agent view's fields.** F16 says the agent schemas carry no `kind`; it says nothing of `operator` and `theme`, which `PrincipalView` had. *Taken:* `AgentView` holds `handle`, `display_name`, `disabled`, `version` and `truncated`: an agent is never an operator and has no theme of its own. No stored answer holds a view (reads keep no idempotency record), so R3's schema table is unaffected.

**G22. `person.*` and `agent.*` 404s.** 2.1 says an agent's handle gets, from `person.get` and `person.update`, the 404 an unknown handle gets, with a fix naming `agent.get`. *Taken:* the fix is the same for both, so the answer tells nothing apart: `person.*` names `agent.get`, and `agent.*` names `person.get`. `person.reset_link` follows `person.*`: an agent's handle is that 404, where it was a 400 "agents have no password".

**G23. `connection.add`'s agent, now in the path.** *Taken:* an unknown, human or disabled agent stays 422 `invalid_reference`, naming the field `handle`, as it named `agent`; only the id operations answer 404 for a handle that is not the connection's agent's.

**G24. Tests that name a connection by its id.** About 100 test calls name a connection by `id` alone. *Taken:* the test harness (`apitest.Client.Call`) fills `{handle}` with the connection's agent's handle, read from the store, when a connection path's parameters name only the id, and says so in its comment; tests about the handle pass it themselves. Proposals and their approvals carry `handle` explicitly, since it is in the proposal's hash.

**G25. Proposals of `person.create` and of the operator flag.** `person.create` is not proposable, so `proposal.create`'s schema refuses it (400), not `not_proposable` (422); and `agent.create` has no operator field, so "no proposal may give the operator flag" can no longer be sent. *Taken:* the test checks the first as an operation outside the set and drops the second; `notProposable` keeps its member and access rules.

**G26. Paging people.** `TestGoldenSizes` paged `principal.list` across more than one 8 KB page; people alone do not fill one. *Taken:* paging is checked on `agent.list` (sixty agents), and every `person.list` and `agent.list` row against the row budget.

**G27. The letter `m` for tokens.** Ruling 21 has `auth` accept `m` and `c` for a connection token. *Taken:* the constant `auth.KindConnectionM`, whose comment says Baton accepts it and never issues it; `TestTokenFormats` still lists only the kinds Baton issues.

**G28. G9, a `connection.add` record's `target`, as the code now writes it.** `core.Execute` records an idempotency record's `target` as the canonical JSON of the operation's path parameters (`core/execute.go:170` to `:171`). `connection.add`'s path is now `/v1/agents/{handle}/connections`, so the new code writes `{"handle":"<agent>"}` for it, as for O7 to O11. The oracle and the tool's R3 give `handle` to O7 to O11 only (contract 1's choice under G9), so a converted `connection.add` record would keep `{}`, a shape the new code never writes, and `TestRenamedShapesMatchNewWrites` would fail on it. *Needed:* the coordinator's ruling on G9 before B3's rewrite body lands; the reading closest to RT2-08's intent ("so a record's target is what the new code writes") gives `connection.add`'s records `handle` too, from the record's answer (`connection.id`, then that connection's agent), with the oracle regenerated.

### Not in this commit

B1's next group (plan section 8, "Then, committing after each group"), with light checks:
- 6.1, pending invitations: the `PersonView` fields are in the schema; filling them, guard `invitation_pending` and `TestPersonInvitationState`;
- 6.2, `confirm`: in both bodies and cleared from proposal bodies (`ProposalBody`); its rule, guard `connection_confirm` and `TestConnectionPowersNeedConfirm`;
- `connection.enroll`'s `client_version`: required by the schema now; the 426 below the minimum, guard `enroll_client_version` and `TestEnrollNeedsClientVersion`;
- guards and tests for what this commit built: `agent_split` with `TestPersonOpsArePeopleOnly`, `connection_handle` with `TestConnectionPathOwnsID`, `TestFloorUnchanged`, `TestAuditVerifyRunsEveryCheck`, `TestActorShownAsConnection`, `TestAgentUpdateKeepsDisplayNameAndEnable`, `TestRenamedShapesMatchNewWrites`;
- the upgrade tests restated for the converted fixtures (`meta`, file names, T8's client versions), `TestUpgradeFromFollowupWorld` and `TestConvertedConfigDirStarts`, once B3's fixtures land.

The CLI, client, soak, demos, web and docs take the new names in B2's groups.

## Build: B2

B2's groups after the contract (plan section 8, "Then, committing after each group"; R115c, step 5), with light checks only. The web waits for the merge (R111b, R115c step 6).

### R116a: the oracle, regenerated (9dd1e6d)

A connection is added at `POST /v1/agents/{handle}/connections`, so the new code records `{"handle": <agent>}` as a `connection.add` record's `target`. The oracle now states the same for every converted `connection.add` record: it reads the connection id from the record's stored answer (`response_body.machine.id` in the old fixture), then that connection's agent, and stops if either lookup finds nothing. The connection id operations (O7 to O11) keep reading the id from the target itself.

**For B3's R3:** the 21 `connection.add` records across the four fixtures now hold `target` as `canon.Marshal({"handle": <agent>})`; nothing else in any statement changed.

| Fixture | `connection.add` records whose `target` gains `handle` | Other lines changed |
|---|---|---|
| slice1 | 3 (impl-1, impl-1, rev-1) | 0 |
| slice2a | 2 (impl-1, rev-1) | 0 |
| slice2b | 4 (impl-1, rev-1, rev-1, impl-1) | 0 |
| followup | 12 (impl-1 4, rev-1 3, rev-2 3, coord-1 2) | 0 |

The counts are unchanged: those records were already counted in R3's column, since their `op` and answer change too.

| Check | Result |
|---|---|
| `jq -r -f oracle/oracle.jq` on each of the four fixtures; `jq -e .` on each output | Pass, 4 of 4 |
| `about.left` of each statement | Empty, 4 of 4 |
| The oracle run twice more on each fixture, compared with `cmp` | Byte-identical, 4 of 4 |
| `diff` against the statements before: every changed line is a `connection.add` record, and only its `target` | Pass: 21 lines, none other |
| `TestResidue` with `BATON_RESIDUE_FIXTURES` on the four statements as fixtures (`oracle/as-fixture.jq`) | Pass, no finding: `idempotency.target`'s `handle` is allowlisted |

### What B2 built after R116a

| Commit | What |
|---|---|
| 6f3c299 | The CLI and the Go client: `credentials.json` holds `connection` and `connection_token`; `session.json`'s `credential` is `connection_token`; `baton enroll` prints `connection` and sends `client_version` (L3, L9); `baton call` leaves `connection.enroll` to `baton enroll` (L1); help, errors and guard descriptions say *connection*, *host* and *connection token* (L4, L5); `configdir.go`'s "holds no server or connection token" names no remedy (RT2-09). The binary's version is `0.2.0-dev` (ruling 5). The fakes issue `bt_c_` tokens, and the tests look for the token issued and for any `bt_[a-z]+_` secret, never one letter (T5). `baton audit verify` verifies every stream and runs every check in one snapshot, printing each stream's head hash (`head_hash` in `--json`; 3.1, ruling 8) |
| 120e2cd | The soak: `person.create` and `agent.create` without `kind`; `connection.add` under the agent's path, confirming `decide`, `propose` and `provision`; the id operations name the agent; `connection.enroll` sends `client_version`; the proposals are `connection.update` (params with `handle`) and `agent.create`; the SQL reads `actor` and `connection`; the report's key is `connection_revocations` (T2) |
| ea8c6c1 | The four demos (T3): agents at `/v1/agents`, people at `/v1/people`, no `kind`; connections under the agent's path, `confirm: ["decide"]` where one is given decide; `connection_revoked`, `connection_mismatch`; new ids checked for `c_` and `a_` (`slice-1.sh`, `slice-2b-followup.sh`); `baton enroll`'s output checked for the token it stored and for any secret; coord-1's absence read from `agent.get`; the follow-up's `connection.update` approval refused `confirmation_required` until the approver confirms `decide`; every demo's `audit verify` step checks every check and each head hash |
| bc73910 | `check-all.sh` runs the bundle scan after the UI's build, the recorded-pages scan after Playwright on SQLite, and the tool's demo on each engine after the other demos; the tool's tests and the tree and residue scans run in step 2's `go test` on both engines. `check-all.yml` checks out with `fetch-depth: 0` (RS-C21). `tools/namescan` gains `TestBundle` and `TestRecordedPages`, by fingerprint, each with a seeded case. `scripts/make-upgrade-fixture.sh` is the generic half again (T10). `make-old-worlds.sh` names its own place and gains `--keep-dir DIR` for the tool's demo |
| 4cb3281 | The README (T6): enrolment, proposals, grants, the command line, the security notes and the demos in the new words; the powers a connection's scopes confirm; the upgrade section's `audit verify` running every check and printing each head; the upgrade fixtures and the generic fixture script as they are; the vocabulary scans. Nothing of the one-off tool (R114c) |
| 82e4deb | `docs/phase-1/design.md` and `api-reference.md` (T11): *person*, *agent*, *connection*, *actor*, *member*, *host* and *VMs*, as if always so; the party `actor:<handle>` and the wait kind `actor`; 2.0b's names for later slices (`my_other_claims`, per-actor and per-connection rate limits, the claim's and watcher's `actor_id`, the agent WIP scope); E7 names the chain hash's keys and the actor record's (ruling 19, from contract 3's facts); A3 states the powers rule (6.2) and `connection.enroll`'s `client_version`. The design's *Changes since approval* is gone (R114b): its rows were already in the body or the appendix, but for four folded in now (G32) |
| 7b2150c | `baton audit verify` prints the report of B1's `app.AuditVerify` (13ea3c3), the function `TestAuditVerifyRunsEveryCheck` covers, instead of a second copy of it |
| 28c1914 | `TestAllowlistCoversTextFields` (section 4; RT2-21): each of `internal/api`'s 118 `lint:"text"` fields mapped to the rows and payload paths it is stored at, each checked against the residue scan's allowlist, or listed as never stored with why (7: a read's path parameter, three handles stored as ids, three reasons linted and dropped). It fails on 31 places the allowlist does not name (G41). A seeded case pins the place reader |

### Checks run (B2's build)

| Check | Result |
|---|---|
| `scripts/with-postgres.sh go test -count=1 -p 1 ./internal/cli`, `BATON_REQUIRE_PG=1`, PostgreSQL 17 and SQLite | Pass (after 6f3c299, and again after 7b2150c) |
| `go test -count=1 ./internal/client` | Pass |
| Guard-off runs (`go test -tags guardtest`, `BATON_GUARD_OFF`): `cli_audit_read_only` (TestAuditVerify), `cli_call_own_command`, `cli_session_first`, `cli_request_code_memory`, `cli_end_unstored`, `cli_private_files`, `client_plain_http` | Each test fails with its guard off, as it must; all pass with every guard on |
| `gofmt -l`, `go vet` on `internal/cli`, `internal/client`, `tools/soak`, `tools/namescan` | Clean |
| `go build ./...`; `go build -o /dev/null ./tools/soak`; `go test ./tools/soak` | Pass; the soak has no test files, so its unit check is the build and vet (G37). The soak was not run (R115c) |
| `demo/slice-1.sh --engine sqlite` | Pass: "every one of its 60 checks finds nothing" |
| `demo/slice-2a.sh --engine sqlite` | Pass |
| `demo/slice-2b.sh --engine sqlite` | Pass |
| `demo/slice-2b-followup.sh --engine sqlite` | Pass, with `confirmation_required` before the approver confirms `decide` (G39) |
| `tools/oneoff/rename/make-old-worlds.sh --slice followup --out <scratch> --keep-dir <scratch>` | Pass: 5d2272e's world rebuilt in 20 s; the kept directory holds `data/` (its `baton.db`), `baton` and `configdir/` (`credentials.json`, `install-id`, at 0600) |
| `scripts/make-upgrade-fixture.sh --commit fd7416b --demo slice-1.sh --out <scratch> --world <a probe>` | Pass: a fixture at 07003 with 46 events; `meta` holds the commit, the migration, the events and the note. Without its flags it prints its usage and exits 2 |
| `go test ./tools/namescan`: `TestBundleSeeded`, `TestRecordedPagesSeeded` and the earlier seeded and matcher cases | Pass. `TestBundle` skips with no bundle, and fails with `BATON_REQUIRE_BUNDLE=1`; `TestRecordedPages` skips without `BATON_RECORDED_PAGES`, and fails on a missing or empty file |
| `bash -n` on every changed script; `check-all.sh`'s steps read, not run (R115c) | Pass |
| The never-cut sketch in the appendix (H4), extracted and run with Python 3.9.6, before and after its keys were renamed | Before: the recorded 2,334 and 10,739, reproduced. After: claims 2,332, total of parts 10,737, as one object 10,733, which the appendix now states (G30) |
| `grep -i` for both words in `README.md`, `docs/phase-1/design.md`, `docs/phase-1/api-reference.md`, `demo/`, `scripts/`, `tools/soak`, `internal/cli`, `internal/client` | None |
| `TestAllowlistCoversTextFields` | Fails on 31 places, as G41 lists, for the coordinator's ruling. `TestPlaceAllowedSeeded` passes. The places were read from the code's payload structs and row writes, and from every string path the four worlds store (the oracle's statements as fixtures) |
| `TestResidue` on B3's four converted world files (fe2e7eb), as JSON | Pass: no finding. User text holding a word, by allowlisted place, as the oracle's statements showed (contract 1) |
| `TestNoOldNames` on the tree, at 7b2150c | Fails, as expected until the web phase: 690 matches in 67 files, all under `web/` (`web/src` 45 files and 472 matches, `web/e2e` 21 and 217, `web/ui-guardcases.txt` 1), from 1,374 in 94 at contract 3. None in B2's other files, or B1's or B3's |
| A scan of every changed file and commit message for local paths, the owner's names and login, and email addresses | None |

### R90 triage (B2's build)

**T12. `TestAuditVerify` would not compile after its rewrite.**
- *What failed:* `go vet ./internal/cli`: "appendEvents redeclared in this block".
- *Kind:* tooling: B2's splice took the test's end from the first `// appendEvents` comment, which comes before the test, so the helper was copied twice.
- *Evidence:* the vet error; `git diff --stat` showed 144 lines added to `local_test.go`.
- *Fix:* the file rebuilt from its committed version with only the test replaced.
- *Re-run:* vet clean; the package passes on both engines.

**T13. The guard-off loop reported every guard as passing.**
- *What failed:* a loop of `set -- $g` over "guard test" pairs ran `go test` with the whole pair as the guard's name, so every test passed.
- *Kind:* environment: zsh does not split an unquoted variable into words.
- *Evidence:* every line said "PASSED (bad)", and the guard names printed whole.
- *Fix:* the loop run under `bash -c`.
- *Re-run:* each test fails with its guard off.

**T14. The seeded scans' first run.**
- *What failed:* `TestBundleSeeded` and `TestRecordedPagesSeeded` expected columns two past the real ones.
- *Kind:* tooling: B2's own count of the seeded lines' columns.
- *Evidence:* the tests' got and want, then the columns counted by hand character by character.
- *Fix:* the wants follow the counted columns.
- *Re-run:* pass.

**T15. The old-world script lost its `--out` handling while it was edited.**
- *What failed:* nothing ran; reading the edit back showed that the replacement meant to move the `--out` block had deleted it, `cd` to the repository included.
- *Kind:* tooling: B2's edit script.
- *Evidence:* the script's text after the edit.
- *Fix:* the block restored with `--keep-dir`'s, and `cd` to the repository from the script's new place.
- *Re-run:* `--help`, a bad `--slice` (exit 2) and a full follow-up world with `--keep-dir` into the scratchpad all behave.

**T16. A context search failed.**
- *What failed:* `grep -o -E '.{0,160}word.{0,160}'` stopped with "exceeds complexity limits".
- *Kind:* environment: the shell's `grep` is ugrep, which refuses that pattern.
- *Fix:* the contexts printed with Python. Nothing in the product was involved.

### Plan gaps (B2's build)

Each with the choice taken, closest to the plan's intent. None changes an owner decision or the owner's data.

**G29. The CLI's version.** Ruling 5 makes the binary's default version `0.2.0-dev`, and T8 names `cli.Version`, which lives in B2's `internal/cli/version.go`. *Taken:* B2 set it with the CLI group, so B1's harness and upgrade tests can send it.

**G30. Evidence whose input the rename changes.** The appendix's H4 records a script and its output, run on 2026-10-09; ruling 29 renames two keys of its claim sketch and the answerer's record. *Taken:* the keys renamed as 2.0b names them (`actor`, `connection`; the answerer as an actor record, `handle` and `connection`), the script run again with the same Python, and its output, the C1 row it backs (2,334 to 2,332) and the C1 total (11,233 to 11,231) restated, with the run dated 2026-10-16. The review log, a dated record, keeps the old figure.

**G31. The design's status line.** R114b removes *Changes since approval*; the status line said the design was "revised on 2026-10-10 … (below)" and when question 6 was answered. *Taken:* the status keeps the approval and its date and drops the revision history, as R114a reads; section 19 keeps the owner's dated answers.

**G32. Changes since approval, folded.** Of its 37 rows, 33 were already in the design's body or the appendix, where each row's "(where)" pointed. Four were not, and are folded in where they hold, each checked against the code: a delegated decision keeps its deadline and escalates, never taking its default, and a decision an agent raised is never delegated to that agent or a role only it holds (slice 2b review r-8: design 8, appendix A6); `ratify` and `delegate` carry only a comment (r-10: design 8, A6); `session.list`'s and `connection.list`'s cursors are keysets (budgets-03: A7); `decision.take` is recorded only for a caller who may answer the decision, and any other caller is told who has it (r-11: A2). Row 4's `current: null` did not hold (slice 1 plan ruling R2 replaced it with `took_over: false`, which the body states), so nothing of it was folded.

**G33. The generic fixture script's `meta`.** Ruling 34 strips the converted fixtures' provenance, since the tool that makes them goes. A fixture `scripts/make-upgrade-fixture.sh` makes is made by that script from that commit. *Taken:* its `meta` holds `source_commit`, `made_by`, `migration`, `events` and `note`; a step's own world is added with `--world FILE`, run against the kept server with the server's URL, lead's password, the commit's binary and the demo's directory in its environment.

**G34. What Playwright 98 writes.** Section 7 says 98 records "to a file in the run's temporary directory" for `TestRecordedPages`. *Taken:* the file is the one `BATON_RECORDED_PAGES` names, one record per line, which `check-all.sh` sets for the SQLite run and passes to the scan. The web phase's spec writes there; the scan fails when the file is missing or empty.

**G35. The tool's tests and two scans in `check-all`.** Section 8 has `check-all` gain "the tool's tests, the three scans and the tool's demo". The tool's tests, `TestNoOldNames` and `TestResidue` are in the main module, so step 2's `go test` on both engines already runs them. *Taken:* no second run; the header says they run there. The bundle scan follows the UI's build, the recorded-pages scan follows Playwright on SQLite, and the tool's demo follows the other demos, each a step of its own.

**G36. The README's status.** Its status names the slice 2b follow-up's plan as the current step's. That is not the rename's to change, and the polish batch has not touched the README. *Taken:* left as it is, for the merge and the next step.

**G37. "Unit-test" the soak.** `tools/soak` has no test files. *Taken:* `go build`, `go vet` and `go test` (which reports no test files); the soak itself was not run (R115c).

**G38. `--keep-dir`'s contents.** Section 7's demo step 1 keeps "the stopped data directory and the agent's configuration directory"; steps 2, 3, 6 and 7 also run the old binary. *Taken:* `--keep-dir` keeps the old binary too, as `DIR/baton`.

**G39. The demos ran on a shared work tree.** They build `cmd/baton` from the work tree, which held B1's uncommitted server edits at the time (its group with `confirm` and `client_version`, committed as 19ffc25). *Taken:* recorded; the follow-up demo's `confirmation_required` step depends on 6.2, which 19ffc25 holds.

**G40. Two copies of audit verify.** B1's 13ea3c3 added `app.AuditVerify`, the logic B2's 6f3c299 had put in the CLI. *Taken:* the CLI prints `app.AuditVerify`'s report (7b2150c), so the test of section 7 covers what the command runs.

**G41. The allowlist misses places where user text is stored** (needs the coordinator: section 4 says adding an entry does). `TestAllowlistCoversTextFields` finds 31 places, in seven groups. None holds either word in the four worlds (the residue scan passes on the oracle's statements), but the owner's data could, and the residue scan would then stop the rehearsal at R10 or the cutover at C5:
- **keys that hold a workspace's key:** a decision's key at `idempotency.target`'s `key` (from the six decision operations with a `{key}`), at `$.key` of `decision.amended`, `.answered`, `.reclassified`, `.reopened`, `.taken` and `.withdrawn`, and at a batch answer's `results[].key`; a workspace key at `proposal.params`'s `ws` and `proposal.created`'s `$.params.ws`. `workspace.key` is user text in the table, so its copies are too. The same holds of keys the test does not reach, since a workspace key is not a `lint:"text"` field: ticket keys in payloads, `workspaces[]` lists, and `session.acting_roles`, whose JSON keys are workspace keys and which the scan reads as names;
- **`decision.recorded`**, which `Payloads` does not list at all: `$.question`, `$.context`, `$.kind`, `$.source` and `$.answer`'s `text`, `comment` and `source` (its payload is `decision.raised`'s with the answer beside it);
- **`decision_answer.source`**, a recorded decision's source, a column the `decision_answer` row does not list;
- **`decision.answered`'s `$.client_hint`** (the row's `client_hint` is listed);
- **`decision.reopened`'s and `decision.withdrawn`'s `$.reason`**, two types `Payloads` does not list;
- **`enrolment_request.requested`'s `note`** (the `--note` a device sends);
- **`ticket.created`'s `$.assignees[].handle`**, and **`ticket.updated`'s `$.set.type` and `$.was.type`**.

*Taken:* the test states each place and fails on it; nothing is added to the allowlist without the coordinator. *Proposed:* add each place above to `tools/namescan/allowlist.go` (B2 makes the edit once ruled); for the workspace-key copies, rule whether a workspace key is user text wherever it is copied, or a name the scan may forbid, since the name rule restricts no name.

**G42. Where the residue scan reads a loaded fixture.** Section 4 runs it "on every converted fixture, on both engines after loading". Loading a fixture at its migration, with the follow-up's foreign-key cycles deferred (G19), is `loadFixture` in B1's `internal/apitest/upgrade_test.go`, a test helper `tools/namescan` cannot import. *Taken:* none yet. *Proposed:* B1's upgrade tests, which load each converted fixture on both engines, run `namescan.Residue` on the loaded database; the scan's two database readers, in `tools/namescan`'s tests today, would move into the package for that, and `TestImportGraph` would need `internal/apitest`'s tests to import `tools/namescan`. Or the loader moves to a package both may import. The coordinator chooses.

### Not done by B2 yet

- **The web** (2.9, W1 to W13; 6.1 and 6.2 in the UI; Playwright 97 to 99; `web/scripts/check-bundle.mjs`'s words; `web/ui-guardcases.txt`): it waits for the polish batch and the merge (R111b, R115c step 6).
- **The tool's demo** is B3's (section 8); `check-all.sh` already runs it, and `make-old-worlds.sh --keep-dir` serves its step 1.

## Build: B1

B1's groups after the contract (plan section 8, "Then, committing after each group"; R115c, step 5), with light checks only: the server's guards and tests for what contract 3 built, 6.1 and 6.2, `connection.enroll`'s `client_version`, `audit verify`'s report, the floor kept, and the upgrade tests on the converted fixtures. Contract 3 had already renamed every server name package by package; this build found no word of either kind left in B1's files, and each package's tests pass on both engines.

### What B1 built

| Commit | What |
|---|---|
| 19ffc25 | **Guards for the split and the path** (2.1): `agent_split` (off: `person.*` and `agent.*` read an actor of either kind) with `TestPersonOpsArePeopleOnly`; `connection_handle` (off: `/v1/agents/{handle}/connections/{id}` answers for any handle) with `TestConnectionPathOwnsID`, which passes the wrong handle itself rather than through the harness's fill (G24); `TestAgentUpdateKeepsDisplayNameAndEnable` (ruling 2). **6.2:** `connection.add` refuses each of decide, propose and provision its scopes give, and `connection.update` each it adds, unless `confirm` lists it: `422 confirmation_required` with `needed`, recorded in the security-event stream as `enrolment.approve`'s is, and nothing written; an approval of a proposal sends `confirm` too, since `ProposalBody` clears it (guard `connection_confirm`, `TestConnectionPowersNeedConfirm`). **5.2:** `connection.enroll` refuses a `client_version` below `min_client_version` with `426 client_too_old` in its Authorize phase, before the code is spent (guard `enroll_client_version`, `TestEnrollNeedsClientVersion`); a body without `client_version` is the schema's refusal. **6.1:** `person.list` and `person.get` fill `invitation` and `invitation_expires_at` from the person's latest invitation or password-reset link, while they have no password (guard `invitation_pending`, `TestPersonInvitationState`). Two grant refusals say "is a person", as every other refusal about a human account does (2.0b). The harness confirms the powers it gives. `connection.add`, `.update` and `.enroll` list the new codes; OpenAPI and `schema.d.ts` regenerated |
| 13ea3c3 | **`app.AuditVerify`** (3.1, ruling 8): one snapshot (`AuditSnapshot`), every stream with its head's hash, every check but the chain's, returned as a report, so a client needs no store (B2's 7b2150c prints it). `TestAuditVerifyRunsEveryCheck` runs it on a read-only open beside a running server: every stream and every module's checks run and pass, and a proposal row whose `params` were edited fails the proposal replay alone, naming `params`. `World.OpenReadOnly` opens a world's database as `audit verify` does. **The floor** (section 11): `TestFloorUnchanged` in `tools/oneoff/rename/floor/` maps `floor.json` through 2.1's map and C3, and requires the registry to match it exactly, 87 operations, 39 on the floor; and the three credential maps, with `c` and `m` both a connection token and `w` alone a web session (ruling 21). It reads the maps through read-only accessors, `auth.RowKinds`, `auth.CredKinds` and `core.CredKindOf` (G45). `floor_pinned` off fails it (the floor's own `guardcases.txt`). **`TestActorShownAsConnection`** (3.5's read half): event.read with `full=true`, `ticket.get` with `full=true`, and `decision.get`'s `raised.by`, `changed.by` and answer show an agent's `id`, `connection` and session token; the compact forms show none of the ids |
| b6366da | **The upgrade tests on the converted fixtures** (section 4, section 7): `meta` read as `migration`, `events` and `note`; each fixture identified by its file and `migration` (ruling 34); the follow-up's spec, with G19's deferrals (`actor.grant_id`, `connection.request_id`) set once every table's rows are in. **`TestUpgradeFromFollowupWorld`**, on both engines: loaded at 07003 with nothing pending; no event added and every head the fixture's; every chain, every check and `app.AuditVerify` on a read-only open pass; lead approves the pending `connection.update` proposal, refused until it confirms `decide`; coord-1 starts a session with its kept directory's `bt_m_` token and collects its approved `connection.add` proposal within the hour; `connection.list` lists every live connection; a new connection is `c_` with a `bt_c_` token, a new person and agent `a_`; eight days on, the pending proposals read `expired`, the pending requests `expired` and the approved ones never picked up `pickup_expired`. **`TestConvertedConfigDirStarts`**: a 0700/0600 copy of the converted directory, its `server` set to the world, starts a session with `baton session start` (in process, `cli.Main`) and the session reads. **`TestRenamedShapesMatchNewWrites`** (G50). The world's agents send `apitest.ClientVersion`, pinned to `cli.Version` (G46) |
| 95f4f1e | The follow-up world meets its minimum client version: `0.1.0-dev` gets 426 at `session.start` and at `connection.enroll` |

**For the web phase (B2):** a refused add or update answers `422 confirmation_required`, whose `needed` lists the powers to confirm; `PersonView`'s `invitation` is `pending` (with `invitation_expires_at`) or `expired`, and absent once the person has a password.

### Checks run (B1's build)

| Check | Result |
|---|---|
| `go build ./...` | Pass at each commit, but for a while mid-build (T17) |
| `gofmt -l`, `go vet` on every touched package | Clean |
| `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -count=1 -p 1`, one package at a time, PostgreSQL 17 and SQLite: `identity`, `api`, `proposal`, `decision`, `httpapi`, `auth`, `core`, `app`, `apitest`, `clock`, `canon`, `registry`, `problem`, `store`, `check`, `workflow`, `lint`, `watermark`, `seed`, `workspace`, `entry`, `feed`, `secevent`, `ticket`, `tools/oneoff/rename/floor` | Pass, every package, both engines (`app` once B2's 7b2150c was in, T18) |
| The upgrade tests, `TestConvertedConfigDirStarts` and `TestRenamedShapesMatchNewWrites`, before B3's fixtures landed: the test binary run from a scratch directory whose `testdata/` held the four fixtures the tool's `fixture` made at f4e751d, and the kept directory with its two keys renamed by hand | Pass, both engines. B3's fe2e7eb then committed the four fixtures byte-identical to those (`cmp`), and the package passes in place |
| `TestRenamedShapesMatchNewWrites`, against a copy of the converted fixtures with one payload key, one actor key and one stored answer's key changed | Fails on exactly those three shapes, so the comparison is not vacuous. Unchanged: 95 shapes in 55 groups, all written by the server |
| Guard-off runs (`go test -tags guardtest`, `BATON_GUARD_OFF`): `agent_split`, `connection_handle`, `connection_confirm`, `enroll_client_version`, `invitation_pending` (each on both engines) and `floor_pinned` on `TestFloorUnchanged` | Each test fails with its guard off, as it must, and passes with every guard on |
| Every case of the `guardcases.txt` files of the packages B1's changes reach, one test at a time with its guards off: `identity` 204, `apitest` 4, `apitest/testdata` 24 (B3's), `proposal` 55, `api` 4, `core` 89, `app` 12, `decision` 134, `httpapi` 41, `workspace` 22, `secevent` 6, `tools/oneoff/rename/floor` 1 | 596 cases, no mismatch |
| `scripts/gen-api.sh`, then `TestOpenAPIMatchesCommit` | Regenerated; pass |
| `TestImportGraph` | Pass at the end (T18) |
| A scan of every changed file and commit message for local paths, the owner's names and login, email addresses, either word, and "formerly" or "renamed from" | None |

### R90 triage (B1's build)

**T17. `go build ./...` failed in the tool.**
- *What failed:* "too many arguments in call to verifyFirst" in `tools/oneoff/rename`.
- *Kind:* environment: B3's uncommitted edits in the shared work tree, mid-change.
- *Evidence:* `git status` showed `tools/oneoff/rename/*.go` modified and untracked, none of them B1's.
- *Fix:* none of B1's; `go build ./internal/... ./cmd/...` meanwhile.
- *Re-run:* `go build ./...` passes once B3 committed.

**T18. `TestImportGraph`: "internal/cli imports store".**
- *What failed:* the graph test, after B2's 6f3c299.
- *Kind:* plan gap in B1's own contract: `app.AuditSnapshot` hands its callback a `store.Queryer`, so a CLI using it needs `store`, which the fixed graph does not let `cli` import.
- *Evidence:* `internal/cli/audit.go`'s imports and the graph's `cli` row.
- *Fix:* `app.AuditVerify` (13ea3c3) returns the whole report; B2 switched the CLI to it (7b2150c, G40). The graph was not widened.
- *Re-run:* pass.

**T19. `TestConnectionUpdateScopes`: 422 `confirmation_required`.**
- *Kind:* the test's expectation: it adds `decide` without `confirm`, which 6.2 now refuses.
- *Fix:* it confirms `decide`. *Re-run:* pass, both engines.

**T20. `TestOpenAPIMatchesCommit`** after the `Errors` lists changed. *Kind:* the expected regeneration. *Fix:* `scripts/gen-api.sh`. *Re-run:* pass.

**T21. Expectations of B1's new tests.** Each found on the first run, each the test's, none the server's:
- `TestPersonInvitationState` expected 200 from `person.reset_link`, which creates (201);
- `TestActorShownAsConnection` decoded the compact page into the struct the full page had filled, so the ids survived the decode (`encoding/json` merges into an existing slice's elements); and its entry said `kind` where the body takes `type`;
- `TestAuditVerifyRunsEveryCheck` expected three streams; a real world has BASIC too;
- `TestUpgradeFromFollowupWorld` expected the instance's head unmoved, but lead's sign-in records `session.started` after the load; and its eight days were idle time, which ended lead's web session (12 hours unseen), so they are `Advance`'s;
- `TestRenamedShapesMatchNewWrites`'s world: the grant had to name `rev-1` among its `agents`, and a `config.change` proposal that changed nothing wrote no `config.changed`.
- *Fix:* each test follows the server. *Re-run:* pass, both engines.

**T22. Tooling.** A commit naming its paths through a variable failed in zsh (as T4); the paths are named in the command. B1's scratch guard runner used `declare -A`, which macOS's bash 3.2 lacks; it uses a string. Nothing in the product was involved.

### Plan gaps (B1's build)

Each with the choice taken, closest to the plan's intent. None changes an owner decision or the owner's data.

**G43. `confirmation_required`'s fix.** 6.2 says a missing power is refused "with the code's existing fix", which is the enrolment card's: "Type the code the device shows and tick each warning listed, then resend." No code is typed when adding or changing a connection. *Taken:* the same code, its `needed` naming each power, with a fix of its own: "Show the person what each power in needed allows, then resend with each listed in confirm." It is recorded in the security-event stream, as the code's other refusals are.

**G44. An invitation's state.** 6.1 names `pending` and `expired`. *Taken:* only a person with no password has one, read from their latest invitation or password-reset link, so a link reissued with `person.reset_link` reads `pending`; a link revoked unused (a disabled person's, or one replaced) reads `expired`, since it can no longer be used; a person with no link has none.

**G45. Reading the floor's credential maps.** `TestFloorUnchanged` lives in `tools/oneoff/rename/floor/` (section 11), but `auth.rowKinds`, `auth.credKinds` and `core.credKind` are unexported, and a test inside those packages would have to name the old words to map them. *Taken:* three read-only accessors, `auth.RowKinds` and `auth.CredKinds` (copies) and `core.CredKindOf`. They outlive the tool; nothing else uses them yet.

**G46. The harness's client version.** T8 says the harness sends `cli.Version`, but `internal/apitest` may not import `internal/cli` (the import graph). *Taken:* `apitest.ClientVersion`, `0.2.0-dev`, which a test file pins to `cli.Version` (`TestClientVersionIsTheCLIs`).

**G47. `connection_token` in a read.** `TestActorShownAsConnection` is to show `id`, `connection` and `connection_token`. Only the instance stream's `session.started` holds an actor whose credential is `connection_token`, and no read serves the instance stream's events. *Taken:* the reads show `id` and `connection`, and `connection_token` where a read names it: `who_can.credential` of a refusal asking for a connection token.

**G48. "On a converted database" for `TestEnrollNeedsClientVersion`.** *Taken:* the identity test sets the instance's minimum to `0.2.0-dev` on a fresh world, as the tool does (R5); `TestUpgradeFromFollowupWorld` meets the 426 on the converted world itself.

**G49. A missing `client_version`.** 5.2 says Huma refuses the body "with 422"; Baton answers a schema refusal `400 validation_failed`. *Taken:* the test expects 400, with the code unspent, which is what the plan relies on.

**G50. What `TestRenamedShapesMatchNewWrites` compares.** *Taken:* a shape is an object's sorted keys, recursively, with each list's distinct element shapes; a `config` and `acting_roles` (whose keys are workspace keys) are opaque. It compares every actor record, grouped by its kind and credential; the payloads of 2.3's event types (P1 to P21), unredacted; every proposal's `params` and `body`, by operation; and the `target` and `response_body` of every record of R3's operations. Every shape the four converted fixtures hold must be one the server writes in a world driven through each writer those records came from: direct keyed writes, a grant's three kinds of use and its cascade, a new agent's and an existing agent's enrolment requests approved with keys and one picked up, a proposal of each of the eight proposable operations approved, a person's link, sign-in and CLI session, and the session sweep. New shapes the fixtures lack are allowed.

**G51. The follow-up test's order.** Section 7 lists the expired states (step 6) before the end-to-end steps (step 7), but those approve a pending proposal and collect one within its hour, which eight days would close. *Taken:* step 7 first, then step 6.

**G52. `TestAuditVerifyRunsEveryCheck`'s two halves.** Section 7 asserts, on a read-only open of a converted fixture, that the module checks run and pass and that `proposal.Replay` refuses a row whose `params` differ from its event's. *Taken:* the refusal is shown on a fresh world, where a proposal is made for the purpose (`TestAuditVerifyRunsEveryCheck`, which also checks that every module's checks run); the converted follow-up world's run, every check passing on a read-only open, is in `TestUpgradeFromFollowupWorld`, before and after its writes.

**G42 (B2's) is B1's to build once ruled:** the upgrade tests load every converted fixture on both engines, so either choice there runs the residue scan in them.

### Not done by B1

- **The residue scan on each loaded fixture** (G42): waits for the coordinator's choice.
- The web's 6.1 and 6.2, the release guard's re-arm and the tool are B2's and B3's.

## Build: B3

Plan section 8's B3 group (R115c, step 5), after R116: the tool's rewrite (3.2 steps 3, 4 and 7) with `digest`, `schema-diff`, `check --lock-only` and `convert --expect-before/--expect-after` (ruling 22 as amended by 30; RT2-04, RT2-05), `fixture` (each fixture at its own migration, R115b.1), `configdir` (ruling 31; RT2-09, RT2-10), `window.sh` (5.1; ruling 13; RT2-01, RT2-02, RT2-13), the tool's tests of section 7, the converted fixtures and configuration directory, and the tool's demo. R116a's target is built: a `connection.add` record's `target` gains the handle of the agent of the connection its answer names.

| Commit | What |
|---|---|
| f4e751d | The rewrite core and `fixture`; `TestToolMatchesOracle` |
| 5b4c368 | The rows half of `TestConvertedEqualsFresh`, the unit tests of section 7 and five guards |
| d06333d | `TestToolResponseBodies`, with the new code serving a converted world |
| 6039912 | `configdir` and `TestConfigDirConverted` |
| fe2e7eb | The four converted fixtures and the converted configuration directory, in `internal/apitest/testdata/` |
| 357fe66 | `window.sh` and `TestWindowScript` |
| 7177e7d | `demo.sh`; the residue scan on each loaded fixture; `TestConvertedFixturesCommitted` |
| 1a2ab24 | The rehash guard's case runs the whole oracle test |

### The tool

**One rewrite core for both inputs.** A database's tables or a fixture's are read into one in-memory form (`world.go`); verify-first (step 1), the rewrite (steps 3 and 4) and the counts run on it whatever it came from, so `convert` and `fixture` are one code, and `TestConvertedEqualsFresh` shows the two paths give the same rows. `convert` then writes each changed value back by its row's primary key, under the old names, before step 5 renames the schema; a fixture's table and column keys are renamed in place. The rules are tables in `rules.go`, written from section 2 (2.1 to 2.4, P1 to P21, R1 to R8); the oracle's statements were read only as the test's comparison, never its jq.

- **Events (step 3).** Every event's new type and object type is decided first (E1 to E13, by the row `object_id` names, R112c), so an approval can name the new type of an event in a stream not yet rewritten (P8, G13). Then, stream by stream from seq 1, the instance's first: an unredacted event's payload by the absolute paths of its new type (P1 to P21; a payload no rule changes keeps its bytes); a redacted event keeps its payload and payload hash (PS-09); every actor record by P20; every `prev_hash` and `hash` under the new field names (ruling 19); then each stream's head.
- **Rows (step 4).** R1 (proposals, with P7, P9, P10, P11 and P21, `body_hash` recomputed), R2, R3, R4 (the bucket's exact suffix), R5 (Baton's own version comparison), R6 and R8. R3 chooses a record's operation by 2.1, a person's or an agent's by its answer's kind or the row its handle or target names (G12), and stops when no row decides; it walks each answer along the frozen OpenAPI document's schema for its old operation (`responses.go`), renaming by R3's schema table, dropping `kind` in people's and agents' answers, and stopping, naming the record and the path, on a key or an enum value naming either word that the table does not map.
- **Step 7.** Every table's digest before and after (below); `--expect-before` refuses before any write, `--expect-after` rolls back before COMMIT; the report is written beside `--report` before COMMIT and renamed into place after it; it holds each stream's old and new heads, the counts (R112a's, with the actor record, and both of G10's readings), the schema names renamed, both digests, and the tool's `vcs.revision` and `vcs.modified`.
- **Digests.** A table's digest is its row count and the SHA-256 of its rows, each the canonical JSON of its column names and values followed by a newline, in primary-key order; the order is sorted in Go (integers by value, text by bytes), so both engines' collations give one. Every table is digested, goose's included, but SQLite's own.
- **Commands.** `check` prints JSON: the verified streams and proposals, the counts the conversion would give (worked out in memory, writing nothing), the before-digests, the user-text values that hold a word by allowlisted place, and any residue finding; `check --lock-only --wait D`; `convert`, `digest` and `version` print JSON too; `schema-diff` as contract 2 built it; `fixture IN OUT`; `configdir DIR`.

**The counts on the four fixtures** equal the oracle's statements exactly (contract 1's tables), the four together: 1,316 events, 1,308 changed, every one rehashed, every stream's head moved. The follow-up's conversion by `convert`, on both engines and in the demo's world from the same commit: 257 events, 249 changed (type 57, object type 58, payload 159, actor record 249), 98 payloads kept; rows changed by rule: proposals 17, sessions 2, idempotency records 41, security events 1, the instance 1, credential kinds 11, configs 0, heads 3.

**`configdir`** takes the CLI's `.lock` (a local copy of its `flock`, since the tool may not import `internal/cli`), decides per file, writes temporary files at 0600, keeps each original as a 0600 `.bak` (refusing one with other content), renames `session.json` then `credentials.json` last, and syncs the directory. It renames the keys in place, every other byte kept, in the order and indentation the CLI writes, so a converted `credentials.json` is what the new CLI writes for the same connection.

**`window.sh`** is 5.1's two stops: the rehearsal's R1 to R4 and the cutover's C2 to C9, every comparison made from the tool's JSON output; on any failure, its deadline (a watchdog sends TERM to it and its children) or INT, TERM or HUP before C9's first good `/readyz`, the one restore in order, logging each of its six steps; binaries swapped by rename, with `version` run after; the poll with its `kickstart -k` fallback; and `--detach`, which starts it again with `nohup` in a process group of its own. It refuses to stop anything unless TOOL's and NEW's builds are the `--commit` given, unmodified. Its log ends with how the window ended.

### The converted fixtures

Made by the tool's `fixture` from the inputs in `tools/oneoff/rename/testdata/` (contract 1's provenance table), and by `configdir` on a copy of the kept directory. Their `meta` is `migration`, `events` and the note in `tools/oneoff/rename/notes/` (ruling 34), which quotes no user text and names neither word. `TestConvertedFixturesCommitted` pins each committed file to the tool's output, byte for byte.

| File | Migration | Events | SHA-256 |
|---|---|---|---|
| `slice1-world.json` | 01001 | 219 | `5f1b3ca1b672dd347e6b8ef82aa655b18874cccc0084d7e156efd64edcf61b23` |
| `slice2a-world.json` | 05003 | 486 | `ccd04877eef21e1ada946875ce6af6fbcf5dce35fafe1b5f634f54c24b153281` |
| `slice2b-world.json` | 06003 | 354 | `edd3891df5cc4aed8294749299c94fc2dc7bbe7bbe3b0472a2d65ad250e56376` |
| `followup-world.json` | 07003 | 257 | `4911a9ecb77cde4e798576f68f8ad38dfd9e53cda0919aa70357c86382bc7654` |
| `followup-configdir/credentials.json` | — | — | `d761a437a211b8fbf32ee2397a2eb800480f42803fcf7f7aa75a37500d73921a` |
| `followup-configdir/install-id` | — | — | `20f62a8f9e83da588b5b0330e9bf53c6a9c18a666d78265b484c2d65cdb476b9` (unchanged) |

The converted directory holds `credentials.json` and `install-id` alone: no `.bak` and no `.lock`, which the tree scan would read.

### The tests (section 7)

Every database test runs on SQLite and PostgreSQL. Guards and their cases are in `tools/oneoff/rename/guardcases.txt`.

| Test | Guard | Shows |
|---|---|---|
| `TestToolMatchesOracle` | `rename_rehash` | Each fixture's output equals the oracle's statement: 55,616 values, every table, row and column, every rewritten payload and actor record byte for byte, every event's type, object type and flags, every count; the hashes the oracle leaves unstated proved by `check.Verifier` and by `core.ProposalHash` of each proposal's typed input, on each engine after loading; and the residue scan on each loaded database |
| `TestConvertedEqualsFresh` | `rename_schema` | The converted follow-up world's schema is a fresh install's; its rows are a fresh install's loaded with `fixture`'s output; every check of `baton audit verify` passes on it |
| `TestToolRefusesTamperedChain` | `rename_verify_first` | Contract 2's 14 cases, now read through the world |
| `TestToolProposalHash` | `rename_proposal_hash` | Every converted proposal, of all eight proposable operations, row and event, has `core.ProposalHash`'s hash |
| `TestToolLeavesUserText` | `rename_absolute_paths` | Every value of the allowlist's whole columns and every payload no rule names keeps its bytes; a ticket's own field named for the word is kept |
| `TestToolRedactedEvent` | `rename_redacted` | A redacted connection's, agent's and person's created event take their new types, keep marker and hash, and still verify with their `redaction.applied` |
| `TestToolRestoresTriggers` | `rename_triggers` | UPDATE, DELETE and TRUNCATE refused after; SQLite's statements byte-identical; PostgreSQL's six enabled |
| `TestToolDigests` | `rename_expect_digests` | One changed row refused before writing; another conversion's after-digests roll back, triggers and schema as they were; no report without a commit; `digest` equals `check` |
| `TestToolResponseBodies` | `rename_response_bodies` | Served by the new code: a retry of `connection.add`'s keyed call gets 422 `idempotency_key_reused` with the rewritten op, target and answer; `enrolment.approve`'s replays its rewritten answer; a converted pending `agent.create` proposal is approved end to end |
| `TestToolDeterministic`, `TestToolRollsBack`, `TestToolSecondRunNoop`, `TestToolRefusesOtherStates`, `TestToolChangesOnlyNames`, `TestToolHashFieldsPinned`, `TestToolNotImported`, `TestNameScanFingerprints`, `TestToolWaitKindInConfig`, `TestToolRecordOps` (R112f's cases), `TestConfigDirConverted`, `TestSchemaDiff`, `TestWindowScript`, `TestConvertedFixturesCommitted` | — | As section 7 states each |

`TestWindowScript` runs `window.sh` against this test binary standing in for `launchctl`, the old and new `baton`, the tool and the residue scan: a cutover; a fault after each of C3 to C8, each restoring in order and serving the old binary on the data as it was; a stall past the deadline; a run started with `--detach` whose shell and process group are ended; a server that holds the lock 3 s after `bootout`; a first `/readyz` that never answers, and `kickstart -k`; a build of another commit, refused with nothing stopped; and the rehearsal.

### The demo

`tools/oneoff/rename/demo.sh [--engine sqlite|postgres] [--keep]`, section 7's nine steps, with 5d2272e's binary and world from `make-old-worlds.sh --keep-dir`, this tree's `baton` and the tool. On PostgreSQL the old world's rows are loaded, every foreign key off, into a database the old binary migrated; step 8 runs on SQLite whichever engine, as the owner's data is. `RENAME_DEMO_CACHE=DIR` keeps step 1's world by commit for a second run.

### Checks run (B3's build)

| Check | Result |
|---|---|
| `go build ./...`; `gofmt -l` and `go vet` on `tools/oneoff/rename` | Pass; clean |
| `scripts/with-postgres.sh go test -count=1 -p 1 ./tools/oneoff/rename`, `BATON_REQUIRE_PG=1`, PostgreSQL 17 | Pass, both engines, 108 tests and subtests, none skipped, in about 105 s |
| `scripts/with-postgres.sh scripts/guard-check.sh ./tools/oneoff/rename` | 14 cases, every one as expected; every test passes with every guard on |
| `tools/oneoff/rename/demo.sh --engine sqlite` | `demo passed` |
| `scripts/with-postgres.sh tools/oneoff/rename/demo.sh --engine postgres` | `demo passed`; each stream's new head equals the SQLite run's |
| `go test -run TestResidue ./tools/namescan` (B2's), on the four converted files | Pass, no finding |
| `go test -run TestNoOldNames ./tools/namescan` (B2's) | Fails only under `web/`, the web phase's; none in `internal/store/migrations` or `internal/apitest/testdata` |
| `go test -run TestImportGraph ./internal/app` | Pass: the tool imports `tools/namescan`, which the graph allows a tool's sibling |
| `scripts/with-postgres.sh go test -run 'TestUpgrade|TestConvertedConfigDirStarts|TestRenamedShapesMatchNewWrites' ./internal/apitest` (B1's, on B3's fixtures) | Pass, both engines |
| A scan of every new and changed file for local paths, the owner's names and login, and email addresses | None |

The demo and the old world's build ran with `GOFLAGS=-p=2`, beside the polish batch's checks.

### R90 triage (B3's build)

**T23. PostgreSQL: "cached plan must not change result type".**
- *What failed:* `TestConvertedEqualsFresh` on PostgreSQL, at the after-digests.
- *Kind:* product, the tool's: the digests read `SELECT * FROM event` before and after the columns were renamed in the same transaction, and the driver reused its prepared statement.
- *Evidence:* SQLSTATE 0A000 from the second read.
- *Fix:* each table is read by its named columns, so a renamed column changes the statement.
- *Re-run:* pass, both engines.

**T24. `TestConfigDirConverted`: `session.json` kept its old actor key.**
- *Kind:* product, the tool's: `rename(machine) || rename(principal)` stopped at the first.
- *Evidence:* the test's comparison of the converted file with the expected one.
- *Fix:* both renames run. *Re-run:* pass.

**T25. `window.sh --detach` never started.**
- *Kind:* product, the script's: `nohup` looked the relative script name up on `PATH`.
- *Evidence:* "nohup: window.sh: No such file or directory" in the log.
- *Fix:* it runs `bash` on the script's absolute path. *Re-run:* the detached case passes.

**T26. guard-check: `rename_rehash` had no result.**
- *Kind:* tooling, the case's form: `TestToolMatchesOracle` loads each fixture on both engines inside the fixture's own subtest, so `TestToolMatchesOracle/<engine>` names no test.
- *Fix:* the case runs the whole test, engine `none`. *Re-run:* fails with the guard off, as expected.

**T27. The demo's step 7: `baton call connection.list` got 403 `human_only`.**
- *Kind:* plan gap, G53.
- *Fix:* the demo shows the session with `baton session show`, whose answer names the connection. *Re-run:* pass.

**T28. The demo's step 7: the old CLI's enrolment got 400, not 422.**
- *Kind:* plan gap, B1's G49 (a schema refusal is `400 validation_failed`).
- *Fix:* the demo checks that the refusal names `client_version` and that the code is unspent. *Re-run:* pass.

**T29. The demo on PostgreSQL: the old binary's `migrate` refused.**
- *Kind:* tooling, the demo's: `baton migrate` and `serve` need `--data` beside `--database-url`.
- *Fix:* the demo gives baton a data directory; the tool takes the URL alone. *Re-run:* pass.

**T30. Tests' own expectations.** `check`'s output became JSON, which the tamper test read as text; the oracle test's first event-count comparison formatted its two sides differently. *Kind:* the tests'. *Fix:* each reads the output as it is. *Re-run:* pass.

**T31. A stray binary.** `go build ./tools/oneoff/rename/` wrote `rename` at the worktree's root (as T10). *Kind:* tooling. *Fix:* deleted; builds use `-o`. Never committed.

### Plan gaps (B3's build)

Each with the choice taken, closest to the plan's intent. None changes an owner decision or the owner's data.

**G53. `connection.list` is a person's.** 5.1's R12 and section 7's demo step 7 have `baton --config-dir COPY call connection.list` answer from an agent's converted directory, but `connection.list` is on the human-only floor, so the agent's session gets 403 `human_only`. *Taken:* the demo runs `baton session show`, whose answer names the session's connection and `connection_token`, and checks it names neither word. *Needed:* R12 at the owner's rehearsal should do the same, or read `connection.list` as a person; the coordinator's.

**G54. The tool's interface beyond the command table.** 5.1 has the script compare "from the tool's JSON output" and refuse builds of another commit. *Taken:* `check`, `convert`, `digest` and a `version` command print JSON (`version` is new: the script reads TOOL's commit from it); `--expect-before` reads a check's or a report's digests, `--expect-after` a report's. `window.sh` reads `LAUNCHCTL`, `WINDOW_FAULT`, `WINDOW_SHORT_DEADLINE` and `WINDOW_ALLOW_MODIFIED` for the tool's tests and demo, each documented as never for the owner's run.

**G55. `check`'s user-text counts.** 3.9 says the tool maps each allowlist entry to the old table, column and event type it reads. *Taken:* `check` converts in memory, writing nothing, and runs the residue scan (`namescan.Residue`) on the result, whose allowlisted counts are the same values; it also lists any residue finding, which the rehearsal's own scan would report.

**G56. `fixture` on its own output.** *Taken:* as step 0 for a database: "already converted; nothing to do", OUT not written, exit 0; a fixture holding old and new tables is refused.

**G57. R3's walk.** *Taken:* `kind` is dropped under `person` in `SignedIn` and `AuthSessionOut` too, since `PersonView` has none (F8); a property the frozen schema lacks (an older slice's answer) is kept as it is unless a key at or under it names either word, which stops the tool; a map's keys (`acting_roles`) are data.

**G58. The restore's step 4 failing.** 5.1 says the restored DIR's digests must equal C3's, and that no step leaves the server stopped. *Taken:* a mismatch is logged as a fault, the restore still puts OLD back and starts it, and the log ends "restored with a fault: served by OLD; stop for the owner".

**G59. Where two of section 7's checks run.** `TestToolProposalHash`'s "approved end to end" runs in `TestToolResponseBodies`, on the same served world. Its replay of an unrenamed operation uses `enrolment.approve`, whose answer the tool rewrites (`entry.append`'s answers hold no word); the fixture keeps no request body, so the test sets that record's `request_hash` to its own request's, in the old world before conversion.

**G60. The window script's test and demo.** `TestWindowScript` stands this test binary in for `launchctl` and both binaries, so it runs in seconds per case; the demo's step 8 runs the real old and new binaries under a stub `launchctl`, on SQLite whichever engine.

**G61. The residue scan after loading (B2's G42).** *Taken, while the tool exists:* `TestToolMatchesOracle` runs `namescan.Residue` on each converted fixture loaded on both engines (table and column names and every row; index and constraint names are B2's database reader's). The permanent home stays the coordinator's choice under G42.

**G62. One build of 5d2272e per `check-all`.** The demo reads `RENAME_DEMO_CACHE`; `check-all.sh` (B2's) runs it on each engine without one, so 5d2272e is built twice. *For B2:* export `RENAME_DEMO_CACHE` to a directory in the run's temporary directory for both demo steps (R111a).

**G63. `rename_absolute_paths`.** Its absence renames the keys `machine` and `principal` at any depth; no world holds such a key in user text, so `TestToolLeavesUserText` adds a ticket field named for the word, re-chained, to see it kept.

### Not done by B3 yet

- The release guard's re-arm (3.7): at the step's confirmation, with all 18 files pinned and the two Go migrations' SHA-256s checked against contract 2's.
- The commit that records the owner's cutover and deletes `tools/oneoff/rename/` (R114c), with the coordinator.
- PostgreSQL 18's `_not_null` constraint branch of step 5 is still unexercised: `with-postgres.sh` finds PostgreSQL 17, as CI does.

## Build: B1, R117

B1's part of R117: the floor's permanent proof (R117c) and the residue scan on each loaded fixture in the upgrade tests (R117b), with light checks only.

### What B1 built (R117)

| Commit | What |
|---|---|
| 0d36815 | **R117c.** `TestFloorPinned` in `internal/auth`, guarded by `floor_pinned` (`internal/auth/guardcases.txt`). It reads `internal/auth/testdata/floor.json`, in the current words, and requires the registry's floor to match it exactly: 39 operations, each with its credential kinds, access and scope, each accepting a web session alone. It pins the three credential maps through their readers: each token letter's row kind (`auth.RowKinds`; `c` and `m` a connection token, `w` alone a web session), each row kind's actor credential (`auth.CredKinds`), and each actor credential and kind's registry kind (`core.CredKindOf`), so only a web session is admitted as the web |
| 8952ac0 | **R117b.** The upgrade tests run the residue scan on each loaded converted fixture, on both engines: `upgradedWorld` loads the fixture at its migration, then `residueScan` reads the database read-only through `namescan.ReadSQLite` or `namescan.ReadPostgres` and runs `namescan.Residue` with `namescan.Default()`. Every finding fails the test. The scan must read every table the fixture holds, with as many rows, and at least one string. All four fixtures go through `upgradedWorld`, so all four are scanned on both engines |

### Checks run (B1, R117)

| Check | Result |
|---|---|
| `go build ./internal/... ./cmd/...`; `gofmt -l` and `go vet` on `internal/auth` and `internal/apitest` | Pass; clean |
| `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -count=1 -p 1 ./internal/auth`, PostgreSQL 17 and SQLite | Pass. `TestFloorPinned`: 39 operations on the floor, 39 in the file |
| `TestFloorPinned` with `floor_pinned` off (`-tags guardtest`, `BATON_GUARD_OFF=floor_pinned`) | Fails, as it must: 17 operations left on the floor, and each one that left is named |
| `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -count=1 -p 1 ./internal/apitest`, PostgreSQL 17 and SQLite | Pass, with B2's readers (c68b427); also before, with the readers supplied as T32 says |
| The upgrade tests' residue scan, per fixture and engine (SQLite, then PostgreSQL) | slice 1: 280 and 401 names, 8253 and 8252 strings; slice 2a: 347 and 496 names, 23757 and 23756 strings; slice 2b: 480 and 686 names, 16623 and 16622 strings; follow-up: 577 and 829 names, 13345 and 13344 strings. No finding; 10, 8, 12 and 83 strings of user text hold a word |
| The scan is not vacuous: the test binary run from a scratch directory whose `testdata/` held the fixtures, with one key added to a slice 1 event's payload and one security event's `code`, each holding a word | `TestUpgradeFromSlice1World` fails on exactly those two, with B2's readers and before: the payload key (word 1) and `security_event[0].code` (word 2) |
| `TestImportGraph` | Pass |
| `TestNoOldNames` (the tree scan) | Fails: 690 matches in 67 files, every one under `web/`, which the web phase renames (T33). `namescan.ScanFile` on each file B1 changed for R117, and on its commit messages: no finding |
| A scan of the changed files and commit messages for local paths, the owner's names and login, email addresses, and "formerly" or "renamed from" | None |

### R90 triage (B1, R117)

**T32. The readers R117b names were not yet exported.**
- *What failed:* `go vet ./internal/apitest`: `namescan.ReadSQLite` and `namescan.ReadPostgres` undefined.
- *Kind:* plan sequencing: R117b has B2 export the readers from `tools/namescan`, B2's area; they were `readSQLite` and `readPostgres` in its `residue_test.go`.
- *Evidence:* `tools/namescan`'s files at 0d36815.
- *Fix:* B1 edited nothing of B2's. Until B2's c68b427, B1's runs compiled `internal/apitest` against the two readers as B2 is to export them, copied from `residue_test.go` into a non-test file supplied through `go test -overlay`, outside the work tree: `func ReadSQLite(path string) (Dataset, error)` and `func ReadPostgres(dsn string) (Dataset, error)`, in a non-test file of package `namescan`, with `readRows` and the two drivers' imports.
- *Re-run:* with B2's c68b427 in, and nothing supplied: `go vet` clean, and `internal/apitest` passes on both engines, every fixture scanned. B1 committed 8952ac0 after that run.

**T33. `TestNoOldNames` fails in the web.**
- *Kind:* plan: the web is renamed in the web phase, after polish (R115c, R117e).
- *Evidence:* every match is under `web/`, B2's area; none is in a file B1 changed (`namescan.ScanFile`, above).
- *Fix:* none of B1's. *Re-run:* at the web phase.

**T34. The build stopped mid-R117b.**
- *Kind:* environment: the session's usage limit stopped it after 0d36815, with `upgrade_test.go` changed and uncommitted.
- *Evidence:* the work tree's diff, the same as a snapshot kept on a backup branch.
- *Fix:* resumed from that diff, rechecked from the start: `internal/auth` re-run on both engines and with its guard off.
- *Re-run:* pass, as above.

### Plan gaps (B1, R117)

**G64. Where the upgrade tests reach the residue scan (R117b).** R117b moves the readers into an internal package only if the import graph forbids `internal/apitest`'s tests importing `tools/namescan`. *Taken:* the edge stays, and the scan stays in `tools/namescan`. `TestImportGraph` reads each package's own imports, not its tests', and `internal/apitest`'s tests already import `internal/cli`, which its own code may not (G46). An internal package holding only the readers would not remove the edge either, since they return `namescan.Dataset` for `namescan.Residue`. `tools/namescan` stays after the cutover, so the scan's home is permanent.

## Build: B2, R117

B2's part of R117: the allowlist under R117a, the residue scan's database readers for the upgrade tests (R117b), and one build of the rename demo's old world per `check-all` (R117e, G62), with light checks only. G41 and G42 are done: the allowlist names every place a chosen name is stored, and B1's upgrade tests scan each loaded fixture on both engines (8952ac0).

### What B2 built (R117)

| Commit | What |
|---|---|
| c68b427 | **R117b.** `namescan.ReadSQLite(path)` and `namescan.ReadPostgres(dsn)`, each returning a `Dataset`, move from `residue_test.go` into `tools/namescan/read.go`, with `readRows` and both database drivers. `TestResidue`'s `BATON_RESIDUE_DATA` and `BATON_RESIDUE_DATABASE_URL` and the seeded database tests read through them; B1's `residueScan` calls them (8952ac0) |
| 5123817 | **R117a.** The allowlist gains 158 places, 20 of them keys, and one rule for every payload, each read from the code that writes it. The 31 places of G41; every other copy of a workspace key and the ticket, decision and proposal keys built from it (in events, `idempotency.target` and `response_body`, proposals' `params` and bodies, enrolment requests' `workspaces[].workspace`, `workspaces[]` lists); `decision.recorded`'s request and answer, as `decision.raised` and `decision.answered` carry them; the decision events' ticket and decision keys (`blocks[]`, `unblocked[]`, `cancelled[]`, `tickets[]`, `supersedes`, `superseded`, `restored`, `reclassified_to`, `by`, `entries[].ticket`); `grant.created`'s agent handles; `member.updated`'s `roles_removed[]`; a decision's `source`, `ratified_by` and `taken_by` ("rev-1 on box-c"), in the row, in `decision.taken` and in a stored response; `ticket.updated`'s `set.fields` and `was.fields`; and the proposal key core stamps on every event of an approved command (`EveryPayload`). A key is user text at a place whose last segment is `*`: a config's field and column names, a ticket's field names and a table field's column names, and the workspace keys keying `session.started`'s `acting_roles`. `TestAllowlistCoversTextFields` also reads `lint:"json"` fields and the `lint:"identifier"` fields whose pattern is a chosen name: 172 fields, each mapped to where it and the names built from it are stored. `TestResidueSeeded` plants the stand-in in user-text keys, let through, and in fixed keys beside them, still reported |
| b73f7b5 | **G62.** `check-all.sh` runs both rename demo steps with `RENAME_DEMO_CACHE` in the run's temporary directory, so the first builds 5d2272e and its world and the second copies them |

### Checks run (B2, R117)

| Check | Result |
|---|---|
| `go build ./...`; `gofmt -l` and `go vet` on `tools/namescan` | Pass; clean |
| `go vet ./internal/apitest` with c68b427 and B1's upgrade test, then uncommitted, calling the readers | Clean |
| `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, `go test -count=1 -p 1 -skip TestNoOldNames ./tools/namescan`, PostgreSQL 17 and SQLite | Pass after c68b427 and again after 5123817; `TestResidueSeededPostgres` runs, not skipped |
| `TestAllowlistCoversTextFields` | Pass: 172 fields, 165 mapped, 7 never stored |
| The coverage test is not vacuous: `ws` dropped from `idempotency.target` and `columns.*` from `workspace.config`, then restored | Fails on 9 places, naming each, among them `ConfigChangeBody.config` at `key row workspace.config columns.*` |
| `TestResidueSeeded`, with user-text keys and fixed keys | Pass: the keys a person chose let through (`ticket.fields key wombat_check`, `… wombat_check.[].wombat_col`, `workspace.config key fields.wombat_notes`, `session.started`'s `acting_roles.WOMBAT`, the stamped `proposal`); a key outside them reported (`ticket[0].fields key notes.wombat`, `workspace[0].config key fields.wombat_notes.wombat`) |
| `TestResidue` on the four converted fixtures | Pass, no finding. User text holding a word: 10, 8, 12 and 68 strings, at the same places as before 5123817, which only adds places |
| A one-off check, not committed: every string and key in the four fixtures that is or holds a chosen name (workspace keys and names, handles, display names, host labels, role and ticket labels, a config's type, state, field, column, kind, priority and severity names, and the keys built from workspace keys), read against the allowlist | Before 5123817: 89 places it did not name (77 strings, 12 keys), beside 6 of Baton's own names that equal a chosen one. After, with names of four characters or more also matched inside longer strings: none, beside 34 of Baton's own names that equal or contain a chosen one (`urgency`'s values, `entry.type`'s `evidence`, the states `approved`, `changed[].why`, end reasons and codes, the keys `scopes`, `evidence` and `result_*`), which stay forbidden |
| B3's `TestToolLeavesUserText` and `TestToolMatchesOracle`, which read the allowlist, through `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, PostgreSQL 17 and SQLite | Pass, every subtest run on both engines. The residue scan on each converted fixture once loaded: no finding; 10, 8, 12 and 83 user-text values hold a word. 5123817 only adds places and user-text keys, so no scan of B1's or B3's can find more than before |
| `bash -n scripts/check-all.sh` | Pass |
| `RENAME_DEMO_CACHE=<scratch> tools/oneoff/rename/demo.sh --engine sqlite`, twice, then the same through `scripts/with-postgres.sh … --engine postgres` (`GOFLAGS=-p=2`) | `demo passed`, 3 of 3. The first: "make-old-worlds.sh built 5d2272e…'s binary and world", 36 s; the second, 13 s, and the PostgreSQL run, 20 s: "the old world from the cache" |
| `TestNoOldNames` (the tree scan) | Fails, as expected until the web phase: 690 matches in 67 files, all under `web/` (T39) |
| A scan of every changed file and commit message for local paths, the owner's names and login, email addresses, and "formerly" or "renamed from" | None |

### R90 triage (B2, R117)

**T35. `TestAllowlistCoversTextFields` failed on 31 places.**
- *Kind:* plan gap, G41, ruled by R117a.
- *Evidence:* the 31 lines of the test's output, 25 places.
- *Fix:* 5123817.
- *Re-run:* pass, on both engines.

**T36. `TestPlaceAllowedSeeded` failed after the allowlist grew.**
- *What failed:* `placeAllowed("event ticket.created key") = true; want false`.
- *Kind:* tooling: the seeded case pinned a ticket key as a name the scan forbids, which R117a makes user text.
- *Fix:* the case wants true; Baton's own `ticket.transitioned pending_guards[]` and `agent.created proposed_by` are pinned false, with key cases on each side.
- *Re-run:* pass.

**T37. Two vet failures mid-edit.**
- *What failed:* `go vet ./tools/namescan`: "undefined: fmt" in `read.go`, then "undefined: EveryPayload" in `residue.go`.
- *Kind:* tooling: B2's moves; `read.go`'s imports lacked `fmt`, and `residue.go` named `EveryPayload` before `allowlist.go` declared it.
- *Fix:* the import added; the declaration added with the allowlist.
- *Re-run:* vet clean.

**T38. The one-off place check panicked.**
- *What failed:* "index out of range [1] with length 1" in the scratch test reading the place list.
- *Kind:* tooling: B2's scratch check, on a line with no values; nothing committed.
- *Fix:* each line padded before it was split.
- *Re-run:* the listing as recorded above.

**T39. `TestNoOldNames` fails in the web.**
- *Kind:* plan: the web is renamed in the web phase (R115c, R117e), as T33.
- *Evidence:* every match is under `web/`; none is in a file B2 changed for R117.
- *Fix:* none yet. *Re-run:* at the web phase.

### Plan gaps (B2, R117)

Each with the choice taken, closest to the plan's intent. None changes an owner decision or the owner's data.

**G65. R117a reaches past its list.** The ruling names 31 places, `workspaces[]` lists and `acting_roles`' keys, under the rule that a name a person chooses is user text wherever it is copied. The code and the four worlds show many more copies: a ticket key alone is copied to more than twenty places. *Taken:* every copy found joins, each read from the code that writes it (158 places, one rule for every payload); `TestAllowlistCoversTextFields` pins them (G68). *Needed:* the plan's section 4 lists the allowlist's rows and payload paths, and describes `TestAllowlistCoversTextFields` as reading `lint:"text"` fields; it no longer matches the code, for the coordinator to amend.

**G66. Keys as user text.** The scan checked every key, and the allowlist could only name strings; R117a makes some keys user text. *Taken:* a place whose last segment is `*` also makes the key there user text. `**` and `@name` do not, so a config's own keys, a response's and every other fixed key are still checked; a ticket field holding an object keyed by a word is still reported. *Needed:* section 4's "the key above it never may", and its list of what the scan forbids ("every key, at any depth"), for the coordinator to amend with G65.

**G67. The session row's `acting_roles` is keyed by workspace id.** G41 said the session row's keys are workspace keys; the row holds `{"2": "implementer"}`, and only `session.started`'s payload keys `acting_roles` by workspace key. *Taken:* the payload's keys are user text; the row's values already were, and its keys, digits, stay checked.

**G68. The test that pins the new places.** `TestAllowlistCoversTextFields` read only `lint:"text"` fields, so places a workspace key or a ticket key reaches had no pin. *Taken:* it also reads `lint:"json"` fields and the identifiers whose pattern is one of `chosenNames` (a workspace, ticket, decision or proposal key; an addressee or a delegate; an option key), and its place reader gains `key row …`, `key event …` and `object_id TYPE`. Other identifiers (ids, idempotency keys, versions, codes, Baton's enumerations) are not names a person chooses for Baton to store. A new pattern for a chosen name joins `chosenNames`.

**G69. `grant.created` carries the agents' handles.** The test listed `GrantCreateBody.agents` as never stored, "stored as their ids"; `provisioning_grant.agents` holds ids, but `grant.created`'s payload holds handles. *Taken:* mapped to `grant.created`'s `agents[]`, which the allowlist names.

**G70. The proposal key on every event of an approval.** Core stamps `proposal` on every event an approved command records (R82g), whatever its type. *Taken:* `EveryPayload`, places allowed in every payload, so a new proposable operation needs no entry; `proposed_by`, an id, stays checked.

**G71. Fields that mix Baton's names with a person's.** A raise's `changed[]` names what was stored other than as sent: for `kind`, `sent` and `stored` are decision kinds; for `on_deadline`, Baton's own values. *Taken:* `sent` and `stored` join; `why` (`raise_rules`, `reversal`, `human_only`) and `urgency` stay checked.

### Not done by B2 yet

- **The web** (2.9, W1 to W13; 6.1 and 6.2 in the UI; Playwright 97 to 99; `web/scripts/check-bundle.mjs`'s words; `web/ui-guardcases.txt`): it waits for the polish batch and the merge (R111b, R115c step 6).

## Tests

- `TestReplayWithholdsSecret` in `internal/core` (its idempotency and event checks) and in `internal/httpapi` (its idempotency check) look for a stored `bt_` secret in Go (`containing`), exact and case-sensitive on both engines: `LIKE '%bt_%'` read `_` as any one character and SQLite's `LIKE` ignores case, so a row holding an id with `BT` in it failed the check: 7 of 300 runs on SQLite for core's, 6 of 300 for httpapi's. A token planted in an idempotency body and in an event payload fails each check on both engines; without it, each test passes 300 runs on SQLite and 20 on PostgreSQL. The other `LIKE` patterns in the tests look for a handle, a reason, an id or a trigger name, not a secret, and stay as they are.

## Merge

R115c step 6, its first half: the confirmed polish batch merged into `rename-step`, never rebased. B2's web follows.

| Commit | What |
|---|---|
| e8aaa1e | `phase-2-build` at 46b597e (the polish batch, confirmed at 644924a and installed on the owner's demo, with owner-sync's note of it) merged into `rename-step` at a7a7b23. Their base is fd7416b |

**The gate (R115b.2).** `git log --oneline fd7416b..phase-2-build -- internal/store/migrations` is empty, checked before the merge and again at 46b597e. No polish commit touches the migrations, so "07003" is still the merged tree's last migration before the rename, and the tool's input version is unchanged.

**What each side changed since fd7416b.**
- *The polish batch:* 322 files, all under `web/` (the app, its unit tests, the Playwright specs, `web/ui-guardcases.txt`) or `docs/` (calm's and warm's mock-ups in `docs/design/`, the goals-and-arcs exploration in `docs/explorations/`, its results, the rulings and owner-sync). No Go file, no migration, not `api/openapi.json` and not `web/src/api/schema.d.ts`.
- *The rename:* in `web/`, only `schema.d.ts`, regenerated by B1's contract. In `docs/`, the phase-1 docs and the phase-2 plans, reviews, results and rulings. Not owner-sync.

**Conflicts.** One, in `docs/phase-2/coordinator-rulings-2026-10-13.md`, where both sides appended after R109. Both are kept, in order of number and date: R110 (polish), R111 to R120 (the rename), then R121 and R122 (polish). The merged file only adds lines to each side's version: 124 to the rename's, 359 to the polish batch's. owner-sync changed on the polish side only, and merged as it is. No Go file and no web file conflicted, so the rule that the rename's Go and the polish batch's web files win had nothing to decide: the merged `web/` is the polish batch's, with the rename's `schema.d.ts`.

### Checks run (merge)

| Check | Result |
|---|---|
| R115b.2's gate, before the merge and at 46b597e | Empty: pass |
| `git diff --cached --check` before the merge commit, and a search for conflict markers in the rulings | Clean; none |
| The files the merge changes on the rename's side, over Go, SQL, `go.mod`, `go.sum`, `cmd/`, `internal/`, `api/`, `tools/`, `scripts/`, `.github/` and `demo/` | None. The merge changes no Go package, so there is no package to `go test`, vet or format |
| `go build ./...` | Pass |
| `go test -count=1 -run '^TestNoOldNames$' ./tools/namescan` (the tree scan) | Fails: 810 matches in 99 files, of 846 read. 775 matches in 77 files are under `web/` (690 in 67 before the merge), as expected until the web phase. 35 are in 22 files the polish batch added under `docs/design/` and `docs/explorations/` (T40, G72) |
| `npm --prefix web run typecheck` | Not run: this worktree has no `web/node_modules`, and B2's web phase installs them. The regenerated `schema.d.ts` makes the web's old names type errors until then, as W4 expects |
| A scan of the merge's message and this section for local paths, the owner's names and login, email addresses, other projects' names, and "formerly" or "renamed from" | None |

### R90 triage (merge)

**T40. `TestNoOldNames` fails in the web and in the polish batch's design docs.**
- *What failed:* the tree scan on the merged tree, 810 matches in 99 files.
- *Kind:* plan. The 77 files under `web/` are the web phase's (R115c step 6, as T39). The 22 under `docs/design/calm/`, `docs/design/warm/` and `docs/explorations/goals-and-arcs/` are a plan gap (G72).
- *Evidence:* the scan's report, by file: `docs/design/calm/` 15 matches in 5 files (`team.html` 11), `docs/design/warm/` 8 in 5, `docs/explorations/` 12 in 12. All are word 1: an icon's id and its uses on every mock-up page, Team's connection counts and labels, and "machinery" in the exploration's text.
- *Fix:* none in the merge, which owns neither area. *Re-run:* at the web phase, after a ruling on G72.

### Plan gaps (merge)

None changes an owner decision or the owner's data.

**G72. The polish batch's design docs are in the tree scan's scope, and no builder owns them.** `docs/design/` (calm's and warm's mock-ups) and `docs/explorations/` (the goals-and-arcs exploration) came in with the merge. The plan's section 8 gives neither to a builder, and the scan's `DatedRecords` names neither, so both are in its scope and fail it. *Taken:* nothing edited, since the merge owns neither; both stay in the scope as the code reads it. *Closest to the plan's intent, for the coordinator to rule:* the mock-ups are the web's layout spec, and R114a, in the owner's words, covers designs, so they take the current words in the web phase, by B2 with the web. The exploration is a dated proposal, like the plans under `docs/phase-2/` (R114d), so either it joins `DatedRecords` (B2's `tools/namescan`) or its one word and icon ids are reworded. The blend's mock-ups (`docs/design/blend/`, on its own branch) will meet the same scan when they land.

## Web: B2

R115c step 6, its second half: the web in the new words (plan 2.9, W1 to W13), 6.1 and 6.2 in the UI, their Vitest guards, and Playwright 97 to 99, with light checks only (R111b, R115c). The polish batch's look and words are kept wherever they held no old word (R122c). The Check phase runs Playwright.

### What B2 built (web)

| Commit | What |
|---|---|
| 19f8375 | **The app.** `types.ts`, `queries.ts` and `session.tsx` take the new schemas: `PersonView`, `AgentView`, `Connection*`; `usePeople` (with a workspace), `useAgents`, `useConnections`, `useAllConnections`, `wholePerson`, `wholeAgent`; `keys.people`, `keys.agents`, `keys.connections`, `keys.myConnections`; `me.person` (W9, W10). A connection's own operations go to `/v1/agents/{handle}/connections/{id}…`, from the row's `agent`; `connection.add` sends no `agent`; `session.list` takes `connection=` (W1). Team, Server admin, the member and connection dialogs, the account page, grants, the raise form, the request card and approving read `person.list` and `agent.list` where they read one list (W7): Server admin lists both, by handle, and creates, disables, enables and issues reset links by the row's kind; the member dialog finds an agent's handle in `agent.list`. `who_can.actors`, `owed_by.actors`, `agent_connections`, `agent_created`, `connections_revoked`, `GrantUse.connection`, `provision.connection_add` (W4, W12). Event and operation words, `connection_revoked` and `actor_disabled` at sign-in (moved with `endedText` into `lib/problem.ts`), the connection token's name (W5). `PROPOSAL_ROUTES`, the operation labels, the titles from the server's sentences and the approver rules under the new names (Q3, Q4); a connection proposal's `handle` reads "agent" in its params line. Test ids, CSS module classes, the host icon (`Host`, as R123's `i-host`), form ids and query keys (W2, W6, W11; *Internal web names*); the invalidation after an approval names `connection.`, `person.` and `agent.`. The two old-route redirects go (W13, ruling 26). Comments and guard descriptions say only what is true now (R114a). **6.2:** `connectionConfirm` gives each power a change adds; Add connection, Save permissions and the approval of a `connection.add` or `connection.update` proposal send it as `confirm` (guard `ui_connection_confirm_sent`). **6.1:** Team reads `person.list` for an admin or an operator; Waiting for you lists the people whose invitation is unused, with when the link expires or that it expired, Reissue link (`person.reset_link`) for an operator and "Ask an operator to reissue the link." for an admin (guard `ui_invitation_pending`); the row is tagged Invited or Invitation expired, and Pending counts it; Server admin shows invited. Vitest: `approvals.test.ts` (routes, approver rules, titles, `connectionConfirm`), `team.test.ts` (people and agents from two reads, invitations), `problem.test.ts` (words for `person.*`, `agent.*` and `connection.*`, the sign-in texts; new keys only). `web/ui-guardcases.txt` gains both guards' cases |
| 2282589 | **The end-to-end specs.** `support/api.ts` makes agents with `agent.create` and people with `person.create` (no `kind`), adds connections under the agent's path confirming each power, enrols with `client_version`, and gives `connectionPath`, `powersOf`, `CLIENT_VERSION` and `acceptLink`; `AgentSession` holds `connectionId` and `connection`. `support/approve.ts` picks up with `client_version`. `10-machines.spec.ts` is `10-connections.spec.ts`, keeping its number; every spec reads the new routes, fields and test ids (T4), the "nothing exists yet" checks read `/v1/agents/{handle}`, and 14 and p18 lose the two old routes. **97-connections:** Enrol an agent sends `agent.create` and `confirm: ["decide"]` to `/v1/agents/impl-7/connections`, with no `agent` in the body; the connection enrols through the API and gets a `c_` id; Details lists its session; Edit permissions confirms propose and sends `confirm: ["propose"]`; Disconnect revokes under the connection's path and the session ends `connection_revoked`; a `connection.update` proposal adding decide shows decide's consequence on `/p/:key` and its approval sends `confirm: ["decide"]`; Server admin disables and enables an agent through `PATCH /v1/agents/impl-1` (`actor_disabled`) and issues a person's reset link through `POST /v1/people/dev-1/reset-link`. **98-no-old-names:** the signed-out pages, then 19 signed-in pages as lead and again as PA's admin, on the desktop and phone projects, each request's method and path, each JSON body sent and received, and each page's title and visible text recorded one JSON line per record to the file `BATON_RECORDED_PAGES` names; it checks every page was recorded with its words. **99-pending-invitations:** an operator invites a person (listed with its expiry, Invited, Pending counts it, Server admin shows invited); expired, PA's admin is told to ask an operator and the operator reissues the link; accepted, it leaves; PA's admin sees only PA's people's invitations, the operator every one |
| c50e3f9 | Words for `person.created`, `agent.created` and `connection.added`, and for `connection.enroll` and the person, agent and connection reads a refusal may name (W5) |
| ec70716 | Found reading the specs before the Check phase runs them: 98 waits for each page's loading shapes to go before it records the page's text; 97 reads the enrolled connection's row again before Details, as 10 does, since Team's poll may see it enrolled before its session starts; `agentOn` sends `confirm` only when the scopes give a power, as the app does |

### Checks run (web)

| Check | Result |
|---|---|
| `npm ci` in `web/` (this worktree had no `node_modules`) | 129 packages |
| `npm --prefix web run typecheck` (the app, and the e2e specs through `tsconfig.node.json`) | Pass, at c50e3f9. Before the work: 119 errors in 22 files, all from the regenerated `schema.d.ts` (W4) |
| `npx vitest run --maxWorkers=2` | Pass: 43 files, 387 tests |
| The touched guards' cases, each run as `scripts/guard-check.mjs` runs it (its file, `-t` the case's name, `BATON_GUARD_OFF` its guards), two workers: `ui_connection_confirm_sent` and `ui_invitation_pending` (new), `ui_proposal_approver`, `ui_access_by_kind`, `ui_team_shared_workspaces`, `ui_plain_words`, `ui_proposal_body_verbatim` | Each fails with its guard off, as its case expects. The whole guard-check was not run: it runs Vitest once per case (the Check phase's) |
| `npm --prefix web run build` | Built; `check-bundle: 6 files, no inline script or style, nothing from another origin` |
| `BATON_REQUIRE_BUNDLE=1 go test -count=1 -run '^TestBundle$' ./tools/namescan` (the bundle scan, on that build) | Pass: 6 files read, no finding |
| `go build ./...` | Pass |
| `go test -count=1 -run '^TestNoOldNames$' ./tools/namescan` (the tree scan) | Fails on exactly one match, in a font's licence text (G73), of 849 files read. Before the web phase: 775 matches in 77 files |
| `grep -riE` for both words over `web/` but `schema.d.ts` | Only the licence text |
| Playwright 97 to 99 and the renamed specs | Written, typechecked, not run (R111b, R115c: the Check phase runs them) |
| A scan of every changed file and each commit message for local paths, the owner's names and login, email addresses, other projects' names, and "formerly" or "renamed from" | None |

### R90 triage (web)

**T41. The typecheck failed with 119 errors before the web was touched.**
- *Kind:* plan: the regenerated `schema.d.ts` makes every old field a type error, as W4 expects.
- *Fix:* 19f8375. *Re-run:* pass.

**T42. Two rename scripts stopped on an assertion.**
- *What failed:* B2's edit scripts check that each text they replace is there; for `Connections.tsx` and `Team.tsx` the `me.principal` lines were already replaced by an earlier pass.
- *Kind:* tooling, B2's own.
- *Fix:* the scripts run without those lines; nothing had been written by the stopped runs. *Re-run:* applied, typecheck clean.

**T43. A shell rename changed nothing.**
- *What failed:* `sed -E 's/\b…/'` left every `me.principal` read in place.
- *Kind:* environment: macOS `sed` has no `\b`.
- *Fix:* the same replacement with `perl -pi`. *Re-run:* none left.

**T44. A scratch file landed outside the scratchpad.**
- *What failed:* nothing ran wrong, but an extract of `schema.d.ts`'s operations, written by a relative path from `web/`, was written beside the worktree in the coordinator's directory, not in the scratchpad: the worktree's path is a link into that directory, so `../../` from `web/` leaves it.
- *Kind:* environment and tooling.
- *Evidence:* the next relative path failed to open, naming the directory the link resolves to.
- *Fix:* the file moved back into the scratchpad within minutes; nothing else was written there or read from there; every later scratch path is absolute.

**T45. The e2e rename labelled person creations as `agent.create`.**
- *What failed:* reading the staged diff: B2's blanket replace of the old create operation's failure label also caught three `person.create` calls.
- *Kind:* tooling, B2's own. The label only names the call in a failure message.
- *Fix:* those three say `person.create`. *Re-run:* a search finds none left.

**T46. 98's first draft proposed giving propose.**
- *What failed:* found by reading `proposal/floor.go` before any run: a proposal may not give a connection propose or provision (`not_proposable`), so the world's proposal would have been refused.
- *Kind:* tooling, B2's spec.
- *Fix:* the proposal adds decide only, to a connection holding read and write.

### Plan gaps (web)

None changes an owner decision or the owner's data. G73 needs the coordinator.

**G73. A licence text holds word 1** (needs the coordinator: section 7 says adding an exception does). `web/src/fonts/OFL.txt`, the SIL Open Font License that ships with the self-hosted Inter (c357f1f, the polish batch's look), says "machine-readable metadata fields" at line 59. The licence is distributed verbatim, so it cannot be reworded. *Taken:* nothing edited; the tree scan fails on this one match. *Proposed:* the tree scan passes over third-party licence texts by exact path, as it does the four world files: they are not Baton's vocabulary, which is how R115a reads "no exclusions for vocabulary". R122d's licences for the blend's fonts will meet the same rule.

**G74. Where the bundle scan lives.** The task names "the bundle scan in `web/scripts/check-bundle.mjs`"; section 7 (amended for R113, kept by R115a) moves it to `tools/namescan/bundle_test.go`, by fingerprint, because `check-bundle.mjs` would have to name the words (R114c), and B2 built it there (bc73910). *Taken:* the plan's: `check-bundle.mjs` is unchanged and names neither word; `TestBundle` passes on this build.

**G75. Who reads `person.list` on Team.** 6.1 gives the invitation to whoever sees the person: an operator, or an admin for the people in their workspaces; Team read the account list only for an operator's All. *Taken:* Team reads `person.list` for an operator and for an admin (with `workspace=` when the page is scoped; under All, the people in their workspaces); a member who is no admin reads none, since `person.list` needs an admin. Those rows only add each person's invitation to the rows the member reads make; only an operator's All makes rows for accounts in no workspace, from `person.list` and `agent.list`, as before.

**G76. An invitation against the browser's clock.** *Taken:* Team reads a pending invitation past its `invitation_expires_at` as expired, as `requestState` does for a request, so the page turns at the expiry without a new read; 99 shows an expired invitation by moving the browser's clock, as 42 does for a pickup deadline.

**G77. Reissue link for a live invitation too.** 6.1 gives an operator Reissue link; 99 names it for an expired one. *Taken:* offered on every unused invitation, live or expired, since a lost link is the same need; the new link voids the earlier ones (`person.reset_link`). Invitations follow the requests in the panel, expired first, then the soonest to expire.

**G78. What an approval confirms.** 6.2: the card shows each added power's consequence and sends `confirm`. The card already states the consequence of every power the proposed scopes hold, marking the new ones. *Taken:* an approval confirms every power in the proposed scopes, so the page need not read the connection's scopes before sending; the server refuses only a missing added power (`identity/connection.go`, `unconfirmed`), and the proposal's hash leaves `confirm` out. Save on Team confirms only the powers it adds.

**G79. Kind on Server admin.** `PersonView` and `AgentView` carry no `kind` (F8, F16). *Taken:* each row's kind is the list it came from, shown as human or agent (ruling 18); the create form keeps its Kind choice, and its form id is `person-form` (W11) for either kind.

**G80. Names W6 and W11 do not list.** `machine-permissions` and the account page's group ids `my-machines-<group>` take the new word as the rest do (`connection-permissions`, `my-connections-<group>`); the screens pass names its proposal capture `proposal-connection-decide`; the new test ids are `account-invited`, `team-waiting-invitation`, `invitation-reissue` and `invitation-ask-operator`.

**G81. 98's record file across projects.** G34 takes the file `BATON_RECORDED_PAGES` names. The desktop and phone runs of 98 run at once. *Taken:* each run writes its records in one append at its end, so lines never interleave, and each record names its project; with no `BATON_RECORDED_PAGES`, the spec writes to its own output directory, and still checks it recorded each page.

**G82. Old routes in the specs.** 14 and p18 visited the two old routes. *Taken:* both leave the lists; no spec visits one to show the unknown-page view, since it would have to name the word.

**G83. The client versions the specs send.** T8 keeps `0.1.0` at session start; RS-I06 makes every enrolment send `client_version`. *Taken:* `CLIENT_VERSION` (`0.1.0`) at enrolment and session start, since a fresh install sets no minimum; a request's pickup sends `1.0.3`, as its request and session do.

### Not done by B2 (web)

- Playwright, the whole guard-check and `check-all`: the Check phase's (R115c step 7).
- G73's exception: the coordinator's.

## Full checks

R115c step 7: one `check-all` on the merged tree. Before it, the checks the rename had not yet run: Playwright on both engines with every default project, the screenshot pass, the tool's tests and its demo on both engines, and the three scans. They found four failures. Each was fixed at its cause, in the area of the builder who owns it. Then `check-all` passed end to end, on its first run, at 663948f.

| Commit | What |
|---|---|
| bd5d201 | **Web (B2's area).** Team's connection card: while Details is open, a row newer than the connection read whole (an edit of its permissions, a revoke) reads it whole again, so the card's state, workspaces and responsible human are current (T48). Spec 21: the agent's display name is in a four-byte script, so the agent's row is over its budget (T47) |
| 4956862 | **Web e2e (B2's area).** p26 waits for the new tab to reach the ticket's page (T49) |
| 663948f | **The tool's tests (B3's area).** `TestWindowScript/deadline` gives the steps before C7 30 s, and checks that the stall at C7 was reached (T50) |

### Checks run (full)

Every run used a binary built from the tree named, with the UI embedded, `BATON_E2E_UI=direct`, and PostgreSQL 17 through `scripts/with-postgres.sh` on a free port. Playwright ran with its four default workers.

| Check | At | Result |
|---|---|---|
| `go build ./...`, `gofmt -l`, `go vet ./...` | 7274dd2 | Clean |
| `scripts/check-api-drift.sh` | 7274dd2 | No drift |
| `go test ./tools/namescan` under `scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`: the tree scan (`TestNoOldNames`), the residue scan (`TestResidue`, with its seeded cases on both engines), the bundle scan (`TestBundle`, on a fresh build), and the seeded cases of each | 7274dd2 | Pass. Only `TestRecordedPages` skips here, since it needs a recording |
| Playwright on SQLite (desktop, phone and webkit), recording to `BATON_RECORDED_PAGES` | 7274dd2 | 405 passed, 2 failed (T47, T48), in 3.7 min |
| `TestRecordedPages` on that recording | 7274dd2 | Pass: 2,414 records, 671,249 bytes, no finding |
| Specs 10, 21 and 97 on SQLite, after the fixes | bd5d201 | 12 passed |
| Vitest | bd5d201 | 43 files, 387 tests |
| `npm run e2e:screens` on SQLite (screens, screens-phone and screens-webkit) | bd5d201 | 24 passed, in 1.4 min |
| Playwright on PostgreSQL (desktop, phone and webkit) | bd5d201 | 406 passed, 1 failed (T49), in 6.3 min |
| p26's new-tab test, 12 runs on each engine | 4956862 | 24 passed |
| The tool's tests (`./tools/oneoff/rename/...`), `-race`, both engines, `BATON_REQUIRE_PG=1` | 4956862 | `TestWindowScript/deadline` failed (T50). Every other test passed |
| The same | 663948f | Pass, in 540 s |
| `tools/oneoff/rename/demo.sh --engine sqlite`, then `--engine postgres` under `scripts/with-postgres.sh`, sharing one `RENAME_DEMO_CACHE` | 663948f | `demo passed` on each: 35 s (building 5d2272e's world), then 18 s (from the cache) |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh` | 663948f | **Every step ok, in 3,522 s.** Each step is in the next table |

**`check-all` at 663948f.** One run, every step:

| Step | Result | Time |
|---|---|---|
| gofmt and go vet | ok | 1 s |
| with-postgres.sh self-test | ok | 1 s |
| go test -race on both engines (among them the tool's tests, `tools/namescan`'s tree and residue scans, the upgrade tests on the converted fixtures, and `TestFloorPinned`) | ok | 725 s |
| API suite on the real operations, both engines | ok | 242 s |
| guard check: 940 cases in 26 packages, every one as expected, the rename's among them (`agent_split`, `connection_handle`, `connection_confirm`, `invitation_pending`, `enroll_client_version`, `proposal_own_connection`, `floor_pinned` and the tool's `rename_*`) | ok | 1,510 s |
| API drift | ok | 4 s |
| web: npm ci, type-check, Vitest (43 files, 387 tests), build, the UI's 88 guard cases | ok | 45 s |
| build baton with the UI | ok | 1 s |
| name scan of the built bundle | ok | 0 s |
| Playwright: install the browsers | ok | 1 s |
| Playwright on SQLite: 407 passed | ok | 207 s |
| name scan of the recorded pages | ok | 1 s |
| Playwright screens on SQLite: 24 passed | ok | 85 s |
| Playwright on PostgreSQL: 407 passed | ok | 435 s |
| slice 1 demo, on SQLite and on PostgreSQL | ok | 4 s, 3 s |
| slice 2a demo, on SQLite and on PostgreSQL | ok | 4 s, 4 s |
| slice 2b demo, on SQLite and on PostgreSQL | ok | 21 s, 22 s |
| slice 2b follow-up demo, on SQLite and on PostgreSQL | ok | 14 s, 15 s |
| rename tool demo, on SQLite and on PostgreSQL | ok | 36 s, 20 s |
| soak on SQLite: 1,000 rounds, 18,001 requests, 7,452 commits | ok | 64 s |
| soak on PostgreSQL: 1,000 rounds, 17,792 requests, 7,358 commits | ok | 56 s |
| names check | ok, with its usual local warning: no list of names is available here | 1 s |

The guard check marks 7 cases `ok*`: each fails as expected, but its first failure is a 500 or a panic. They are the same 7 cases, on the same tests, as in the polish batch's `check-all` at 0bee5be (914 cases then): `read_detach`, `text_validation`, `supersede_once` and `code_reissued`. None is new with the rename.

Each commit and this section were scanned for local paths, the owner's names and login, email addresses, other projects' names, and "formerly" or "renamed from". None was found.

### R90 triage (full)

| # | What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| T47 | Spec 21, "an agent and a token cut to their rows show whole on request" (desktop, SQLite): Server admin showed the agent's 80-character name whole, with no Show all | Tooling: the spec's world. The product is right. An agent's row carries no operator flag or theme (G21), so a 40-character handle and the name ("Wide" and 76 three-byte characters, 232 bytes) make a 315-byte row. That is under the 360-byte budget, so nothing is cut | The failure's snapshot shows the row whole. `fitAgentRow` cuts only over `core.RowBudget` | In B2's area: the agent's name is in a four-byte script (308 bytes), so its row is 391 bytes and is cut. The token's label keeps the three-byte script, since a token's row is still over its budget | bd5d201: 21 passes on desktop and phone, and in `check-all` on both engines |
| T48 | Spec 97, Disconnect: after the revoke, the card still said "enrolled just now" | Product: Team's connection card in the web, as the polish batch built it. While Details was open, the card read its state from the connection fetched whole when Details opened, and never fetched it again. So a revoke, or an edit of permissions, made while Details was open did not show. Spec 10 disconnects with Details closed and never met this. 97 opens Details first, as the plan's 97 asks | The screenshot shows the toast "box-c disconnected; 1 session ended", and the list read again (0 live sessions), with the state unchanged. The card computes `connectionStatus(whole ?? m, now)` | In B2's area: when the row's version is newer than the whole connection's, the card reads it whole again (`connection.get`). If that read is refused, Details closes | bd5d201: 97 and 10 pass on desktop and phone, and in `check-all` on both engines |
| T49 | p26, "F2: a Cmd-, Ctrl- or middle click on a card opens the full page in a new tab" (desktop, PostgreSQL): the new tab's path was `blank` | Tooling: a race in the spec. A new tab starts on about:blank, and `waitForLoadState` may return on that load, before the link's page. It does not depend on the engine: the test passed on SQLite on the same tree | "Expected: /t/PA-1, Received: blank" | In B2's area: the spec waits until the tab's URL is the ticket's (`waitForURL`), which still fails if the tab never gets there | 4956862: 12 runs on each engine pass, and it passes in `check-all` on both engines |
| T50 | `TestWindowScript/deadline` (the tool's tests, `-race`, both engines): the restore lacked "restore 2" | Tooling: the test's timing margin. Its 8 s deadline counts from the window's start. Under `-race`, on a shared host, the steps before C7 took longer than 8 s. So the deadline cut C5, not the stall the case injects at C7, and the restore rightly had less to undo | The window's log: the deadline passed during C5's convert, before any stall | In B3's area: the deadline is 30 s, and the case also checks that the stall at C7 was reached | 663948f: the case passes alone, then the tool's tests pass whole (540 s), and again in `check-all` (661 s) |

### Plan gaps (full)

None. No fix changes an owner decision, the human-only web-session floor, or the owner's data. The four fixes touch only `web/` (B2's area) and the tool's tests (B3's area).

### Next

R115c step 8, the adversarial review, starts from 663948f.

## Review round 1

R115c step 8: the adversarial review of 5965ea6 found eight findings: one blocker (RB1-01), four shoulds (RB1-02 to RB1-05) and three nits (RB1-06 to RB1-08). Each was fixed at its cause, in the area of the builder who owns it, and none was declined. One part of RB1-05 is the coordinator's: whether to rename `TestNoOldNames` and `98-no-old-names` (G86). Then `check-all` passed end to end, at 7367daf.

| Commit | What |
|---|---|
| 2e08bcd | **Store (B1's area; RB1-01).** `store.CheckSchema` refuses a database whose schema this build's migrations did not make: one with migrations applied but no table `actor`, which 00001 makes. It runs first in `Store.Migrate`, which `Open` calls, so `baton serve` and `baton migrate` reach it. It also runs in `app.Migrate` before the list, so `baton migrate --plan` refuses too. It only reads, and names the last migration the database reached. Guard `schema_known`, with `TestUnknownSchemaRefused` (store) and `TestCommandsRefuseUnknownSchema` (app), each on both engines. In each, a database migrated to 06003 whose `actor` then has another name is refused, goose's version stays 06003, and 07000's table is never made |
| 11d7947 | **Docs (B2's area; RB1-01).** The README's upgrade section and the API reference's G5: a build upgrades in place a database its own migrations made; any other is refused before anything is written. Step 2 lists the migrations by slice, in place of the upgrades from each earlier slice's build |
| f8ada0f | **The window (B3's area; RB1-02).** `window.sh`'s restore never starts OLD over data it cannot restore. If the server C9 started cannot be proved gone, restore 1 stops for the owner with DIR in place, NEW at OLD's path and the agent disabled. Restore 3 copies BACKUP only once restore 2 has moved DIR aside. If restore 2 could not, and DIR's digests are not C3's, the restore stops the same way. `TestWindowScript` gains three cases: C9's server never serves, the deadline passes during C9's poll, and C9's server outlives the restore's wait for the lock |
| a6a10b1 | **The tool's tests (B3's area; RB1-07).** `TestToolRefusesTamperedChain` gains four cases, for 18 on each engine: a `prev_hash` relinked with its hash recomputed, `redacted` set to 2, a `redaction.applied` naming the right seq with another payload hash, and a proposal whose `params` differ from its `proposal.created`'s. After each refusal every table's digest equals what it was before. `fixture` on the same world, as JSON, stops on the same break and writes no OUT |
| 8b4be38 | **Server (B1's area; RB1-04, RB1-05).** `TestFixtureShapesMatchNewWrites` and `TestKeptConfigDirStarts` take neutral names. Identity's guard cases say what they protect. The id and token letters are stated as they are (ruling 21). Each citation of the step's plan becomes the ruling or rule id it names. One test message in `core` names an earlier event's handle plainly |
| 640f287 | **Web, CLI and scans (B2's area; RB1-04, RB1-05).** The web's code, Vitest and e2e specs drop every note on what a look, a word or a name used to be, keeping the ruling each cites. The CLI, the web and the scans cite rule ids in place of the step's plan. `tools/namescan`'s `TestNoHistoryNotes` reads the tree scan's scope for such notes, with seeded cases, so a new one fails `go test` |
| 5886651 | **Web (B2's area; RB1-03).** Team's invitation row as calm draws it: a dashed face for a person not yet joined (`Avatar`'s `pending`), "Invitation for qa to PA, as a member", and a meta line, "Not yet accepted · the link expires in 1 d, …", or "Not accepted · the link expired and no longer works". Reissue link for an operator and "Ask an operator" for an admin stay (R121a). Spec 99 checks the row; the team screens pass adds the invitation, so `t01-team-pa-open` shows it on each project in both themes |
| a2da2c7 | **Scans (B2's area; T52).** `TestNoHistoryNotes` builds its matcher and its seeded lines in parts, so it never matches its own source, which it reads as a tracked file |
| 5021dc0 | **Web (B2's area; RB1-05, T53).** The UI guard cases `ui_connection_confirm_sent` and `ui_invitation_pending`, and their comments, cite R95(a) and R102, as the describes they name do since 640f287 |
| 2c59186 | **Web e2e (B2's area; T54).** `openThemed` sets lead's theme, then opens the page under it. The 16 places that opened a page and then reloaded it at once to set the theme use it, and specs 15 and 23 drop their own copies of the helper. `setTheme` stays for spec 25, which reloads a page that has shown its summary |

### Dispositions (review round 1)

| Finding | Severity | Disposition |
|---|---|---|
| RB1-01 | blocker | **Fixed** (2e08bcd, 11d7947). An old-format database at 06003 was made as the review made it: 46b597e's binary migrated an empty directory to 07003, then the Down sections of 07003 to 07000 ran and goose's rows from 07000 were deleted. On a copy, this tree's `baton migrate --plan`, `baton migrate` and `baton serve` each exit 1 with "this database's schema is not one this build makes or upgrades: its migrations are applied up to 06003, but it has no table actor. Nothing was changed; open it with the build that made it". The database's dump is unchanged and goose stays at 06003. 46b597e's binary still upgrades a copy to 07003, and a fresh directory still migrates to 07003. The review's half-migrated copy, at 07002, is refused the same way. The refusal holds at any version, so NEW on an old-format database at 07003, where nothing is pending, also exits at once naming `actor`, as 5.1's R11 and the tool's demo expect. With the guard off, both tests reproduce the half migration on both engines (goose at 07002 on SQLite, 07000 on PostgreSQL), so both fail. The plan's premise is recorded as G84, and the README is fixed. The inventory and owner-sync's cells are in *Next*, for the coordinator before C6 |
| RB1-02 | should | **Fixed** (f8ada0f), as the finding asks, plus one step: when DIR cannot be moved aside, the restore still compares DIR with C3's digests and goes on only if they are equal (G87) |
| RB1-03 | should | **Fixed** (5886651). Captured at 1280 and 390, light and dark, beside calm's `team.html`: the dashed face, the title's form and the meta line's form match; the actions are the ruling's. 6.1's field has no sender or sent time, so the meta line shows what it has (G85) |
| RB1-04 | should | **Fixed** (8b4be38, 640f287). The review's grep finds only user text: the slice 2a world's correction bodies, which the tree scan passes over as a world file. `TestNoHistoryNotes` is the check, in `go test` and so in `check-all`. *Corrected in review round 2 (RB2-01):* seven notes in six e2e specs remained, in forms the scan's matcher did not match, 13 more lines in other forms, and one note carried across two comment lines; round 2 removes them, widens the matcher and makes the scan read each line joined to the next |
| RB1-05 | should | **Fixed** (8b4be38, 640f287, 5021dc0), except the names `TestNoOldNames` and `98-no-old-names`, which the plan chose: kept until the coordinator rules (G86). R130 ruled, and 056027a renamed both. `internal/store/migrations/05_released_test.go`'s "lifted for R113b until the rename step's confirmation" goes at the re-arm (3.7), which rewrites that file |
| RB1-06 | nit | **Fixed in this record**: *Next* gives R12 in its R117d form. The plan, a dated record, is not edited |
| RB1-07 | nit | **Fixed** (a6a10b1) |
| RB1-08 | nit | **Fixed in this record**: *Next* lists what the recording commit changes besides the tool's directory |

### Checks run (review round 1)

Every PostgreSQL run used PostgreSQL 17 through `scripts/with-postgres.sh` on a free port. Playwright used a binary built from the tree named, with the UI embedded, and `BATON_E2E_UI=direct`.

| Check | At | Result |
|---|---|---|
| `go build ./...`, `gofmt -l`, `go vet ./...` | 5021dc0 | Clean |
| `TestUnknownSchemaRefused`, `TestCommandsRefuseUnknownSchema`, `TestFixtureShapesMatchNewWrites` and `TestKeptConfigDirStarts`, `-race`, `BATON_REQUIRE_PG=1` | a2da2c7 | Pass, on each engine |
| The two schema tests with `schema_known` off (`-tags guardtest`) | a2da2c7 | Both fail on each engine, as they should: goose reaches 07002 on SQLite and 07000 on PostgreSQL, and the tables after 06003 are made |
| The refusal end to end, on the old-format database at 06003 described under RB1-01 | a2da2c7 | `migrate --plan`, `migrate` and `serve` each exit 1 with the refusal; the dump's SHA-256 is unchanged |
| `go test ./tools/namescan`, `BATON_REQUIRE_PG=1` | a2da2c7 | Pass. `TestNoHistoryNotes` and `TestHistoryNoteSeeded` among them; only `TestRecordedPages` skips, since it needs a recording |
| UI guard cases (`npm run guard-check`) | a2da2c7 | 2 cases matched no test (T53) |
| Type-check, Vitest, UI guard cases | 5021dc0 | Clean; 43 files, 388 tests; 88 cases as expected |
| Playwright specs 10, 42, 97, 98 and 99 on SQLite (desktop, phone and webkit) | 5021dc0 | 21 passed |
| `npm run e2e:screens` on SQLite | 5021dc0 | 24 passed, in 85 s; `t01-team-pa-open` shows the invitation row in both themes on each project |
| The tool's tests (`./tools/oneoff/rename/...`), `-race`, both engines, `BATON_REQUIRE_PG=1` | a2da2c7 | Pass, in 579 s: `TestWindowScript`'s three cases and `TestToolRefusesTamperedChain`'s 18 on each engine among them |
| `tools/oneoff/rename/demo.sh --engine sqlite` | 5021dc0 | `demo passed`, in 35 s: NEW on the unconverted copy exits at start naming `actor`, and the window's cutover and its restore after a fault at C8 run as before |
| `check-all` at 5886651 | 5886651 | Stopped at step 2 (T52) |
| `check-all` at a2da2c7 | a2da2c7 | Cut off in step 2 when the session ended (environment), with every package it had reached passing. Not counted |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh` | 337d571 | Steps 1 to 7 ok up to the screens step, which failed (T54): the guard check 944 cases, every one as expected; Playwright on SQLite 407 passed; the screens 23 passed, 1 failed |
| The team screens case alone on WebKit, 15 runs in each theme | 337d571 | 29 passed, 1 stalled as in T54 |
| The same, 75 runs in each theme | 2c59186 | 150 passed |
| Playwright specs 15, 23, p24, p25, p26 and 25 on SQLite (desktop, phone and webkit), then `npm run e2e:screens` | 2c59186 | 77 passed; 24 passed, in 85 s |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh` | 7367daf | **Every step ok, in 3,725 s.** Each step is in the next table |

**`check-all` at 7367daf** (2c59186's code; its child changes only this record). One run, every step:

| Step | Result | Time |
|---|---|---|
| gofmt and go vet | ok | 1 s |
| with-postgres.sh self-test | ok | 1 s |
| go test -race on both engines (among them the tool's tests, `tools/namescan`'s scans with `TestNoHistoryNotes`, and the two schema tests) | ok | 788 s |
| API suite on the real operations, both engines | ok | 292 s |
| guard check: 944 cases in 26 packages, every one as expected, `schema_known`'s four among them | ok | 1,663 s |
| API drift | ok | 3 s |
| web: npm ci, type-check, Vitest (43 files, 388 tests), build, the UI's 88 guard cases | ok | 48 s |
| build baton with the UI | ok | 1 s |
| name scan of the built bundle | ok | 1 s |
| Playwright: install the browsers | ok | 0 s |
| Playwright on SQLite: 407 passed | ok | 211 s |
| name scan of the recorded pages | ok | 2 s |
| Playwright screens on SQLite: 24 passed | ok | 84 s |
| Playwright on PostgreSQL: 407 passed | ok | 374 s |
| slice 1 demo, on SQLite and on PostgreSQL | ok | 4 s, 3 s |
| slice 2a demo, on SQLite and on PostgreSQL | ok | 3 s, 4 s |
| slice 2b demo, on SQLite and on PostgreSQL | ok | 20 s, 22 s |
| slice 2b follow-up demo, on SQLite and on PostgreSQL | ok | 14 s, 14 s |
| rename tool demo, on SQLite and on PostgreSQL | ok | 34 s, 21 s |
| soak on SQLite: 1,000 rounds, 17,847 requests, 7,347 commits | ok | 65 s |
| soak on PostgreSQL: 1,000 rounds, 17,804 requests, 7,424 commits | ok | 51 s |
| names check | ok, with its usual local warning: no list of names is available here | 0 s |

The guard check marks 6 cases `ok*`, on the same guards as at 663948f: `read_detach` (an "any" case, on SQLite only this run), `text_validation`, `supersede_once` and `code_reissued`. None is new with this round.

Each commit and this section were scanned for local paths, the owner's names and login, email addresses, other projects' names, and "formerly" or "renamed from". None was found.

### R90 triage (review round 1)

| # | What failed | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|---|
| T51 | `TestNoHistoryNotes`, its first run before 640f287: two lines, `demo/slice-2a.sh:516` and `tools/soak/entries.go:285` | Tooling: the new scan's matcher was too broad. Both lines are user text the demo and the soak write, a correction's body ("that was the old index", "… basket"), not notes on Baton | The two lines | The matcher keeps only the notes R114a rules out ("the old look", "the old words", "its old name" and their kin) and drops a bare "was the old". A seeded case holds a correction's body as a non-match | The scan passes, and in `check-all` |
| T52 | `check-all` at 5886651, step 2: `TestNoHistoryNotes` found three lines in `tools/namescan/history_test.go` itself | Tooling: the scan reads every tracked file in scope, its own source included. Run before its first commit, the file was untracked, so `git ls-files` left it out and the scan passed | `history_test.go:19`, `:83` and `:84`: its matcher and two seeded lines held the phrases they look for | a2da2c7: the matcher and the seeded lines are built in parts. `check-all` stops at its first failed step, so its later steps ran in the next run | `go test ./tools/namescan` passes with the file tracked; then `check-all` from the start |
| T53 | The UI guard cases at a2da2c7: `ui_connection_confirm_sent` and `ui_invitation_pending` "matched no test" | Tooling: 640f287 gave the two Vitest describes the rulings they cite, and left their cases in `web/ui-guardcases.txt` naming the plan. `guard-check.mjs` matches a case by the start of the test's name, so neither case ran. No `check-all` had reached step 5 since | `MISMATCH … connectionConfirm (ui_connection_confirm_sent; rename step plan, 6.2) … matched no test`, and the same for `waitingInvitations` | 5021dc0: both cases name the describes as they are | 88 cases as expected; then in `check-all` |
| T54 | `check-all` at 337d571, the screens step: "team screens light" on WebKit timed out after 240 s in `page.reload` | Tooling: the specs' theme helper. `setTheme` reloaded the page the test had just opened, as the page started its first reads, and WebKit stalled that reload for good. Not the product: the server's log has no error, and the same case passed in 3.5 s in the other theme in the same run, and in this round's earlier screens pass | The trace: the reload's document request has no response; the first load's reads were cancelled; the old page stayed up, and every 15 s its reads were refused by WebKit "due to access control checks". Run alone, the case stalled once in 30 runs, in the dark theme | 2c59186: `openThemed` sets the theme, then opens the page, so no reload follows a page's first load at once | 150 runs, none stalled; the changed specs and the screens pass pass; then `check-all` from the start, every step ok at 7367daf |

### Plan gaps (review round 1)

None changes an owner decision, the human-only web-session floor, or the owner's data. G86 needs the coordinator, and *Next*'s amendment of ruling 32's inventory and owner-sync's cells is the coordinator's before C6.

**G84. Below 07003, NEW does not fail at start on old-format data: it half-migrated it** (RB1-01). 3.2 says "both binaries know 00001 to 07003, so neither finds a migration pending", and 5.1 that the earlier backups "are in the old format, which NEW cannot serve". Both hold only at 07003. goose keys on version numbers alone, so on an old-format database below 07003 NEW found the edited 07000 to 07003 pending and applied them: some committed, then one failed. *Taken:* the refusal above. It is the opposite direction from R113b's struck newer-database refusal, so that ruling is not reopened. It holds at any version, 07003 included. *Needed:* ruling 32's inventory and owner-sync's "To reverse" cells, amended as *Next* says, before C6.

**G85. Who sent an invitation, and when** (RB1-03). Calm's row says "Sent by lead · 2 days ago · not yet accepted". 6.1's field gives `invitation` and `invitation_expires_at` only. *Taken:* the meta line in the mock's form with what the API states, "Not yet accepted · the link expires in 1 d, 2026-10-20 23:36", and no server change. Workspaces are named by key, as the request rows beside it name them. A sender and a sent time would be new `PersonView` fields, a later step's.

**G86. The names `TestNoOldNames` and `98-no-old-names`** (RB1-05; needs the coordinator). The plan named both. The review asks whether they should say what they keep rather than what they forbid, for example `TestVocabulary` and `98-vocabulary`. *Taken:* kept as the plan names them until the coordinator rules. *Ruled* by R130 (2026-10-20; in the rulings on `phase-2-build`, which reach `rename-step` at its next merge): the vocabulary tests are named for what they check. 056027a renamed them `TestVocabulary` and `98-vocabulary`, with the README's and `tools/namescan`'s references.

**G87. A restore that cannot move DIR aside** (RB1-02). The finding makes restore 3 conditional on restore 2's `mv`. Then DIR is whatever C7 left: unchanged if C7 rolled back, converted if it committed. *Taken:* restore 4 still compares DIR's digests with C3's. If they are equal, the restore goes on and OLD serves DIR as it was, with the fault logged. Otherwise the restore stops for the owner as restore 1 does, with NEW at OLD's path and the agent disabled, so OLD never starts over converted data. G58's rule, OLD put back and started when the restored copy's digests disagree, stands for a DIR that was moved aside and copied. The two test-only settings this needs, `WINDOW_LOCK_WAIT` and `WINDOW_FAULT=deadline:<step>`, are documented with the others in the script's header.

### Next

R130 ruled on G84 to G87; for G86, 056027a renamed both tests. Then comes the next review round or the fresh confirmation (R115c steps 8 and 9).

**R12, in its R117d form**, for the rehearsal run from 5.1's table. NEW `baton serve --data A --listen 127.0.0.1:<spare port>`. Copy one of the coordinator's configuration directories to COPY, run TOOL `configdir COPY`, and set `server` in COPY's `credentials.json` to A's URL. Then:
- `baton --config-dir COPY session start --role <workspace>=<its role>`: the session starts with the directory's `bt_m_` token;
- `baton --config-dir COPY session show --json`: its `credential` is `connection_token`, and it names neither old word;
- `baton --config-dir COPY call ticket.list ws=<a workspace the agent is in>`: it answers, as one operation the agent may call;
- `baton --config-dir COPY call machine.list`: it fails with "no operation", exit 1;
- `connection.list`, which is on the human-only floor, is read on Team through a web sign-in in a private window, never in the owner's usual browser profile.

The live directory is never touched, and the live sign-in cookie is never replaced.

**Old-format data** (ruling 32, amended by G84; RB1-01). An old-format backup or copy below 07003 is opened only by a binary built before the merge, on a copy: the one that wrote it, or a later one of its line. That binary upgrades the copy to 07003, and TOOL converts that. NEW, installed from C6 on, refuses it and writes nothing. It is never put back by `mv` in DIR's place, and never opened by NEW. Owner-sync's "To reverse" cells for the follow-up's upgrade (`demo-data.bak-fu`, at 06003) and slice 2b's (`demo-data.bak-2b`, at 05003) say "Restore …". Before C6 the coordinator rewrites them to this, and the inventory lists each such backup with the binary that opens it.

**The recording commit** (R114c; plan section 8, step 8) deletes `tools/oneoff/rename/` and drops the tool's steps from `check-all`. In the same commit, each of these names the tool and changes with it:
- `tools/namescan/tree.go`: `PassedOver` and its comment ("the one-off conversion tool's directory"), which then lists nothing;
- `tools/namescan/namescan.go` (its comment on the one-off conversion tool), `namescan_test.go` (the tool's `TestNameScanFingerprints`) and `residue.go` (the conversion tool's check);
- `tools/namescan/names_test.go`: the seeded paths `tools/oneoff/rename/old.jq` and `tools/oneoff/renamed/x.txt`, the expected finding for the second, and the `InScope` case for `tools/oneoff/rename/oracle/oracle.jq`;
- `internal/app/importgraph_test.go`: the allowed edge for `tools/oneoff/rename` and its comment;
- `scripts/check-all.sh`: step 2's mention of the tool's tests, step 8's mention of its demo and `RENAME_DEMO_CACHE`, and the two demo steps with `rename_demo_cache`;
- `.github/workflows/check-all.yml`: `fetch-depth: 0`, if nothing but the tool's demo needs the history.

Afterwards `TestInScope` passes over nothing but the four world files and `OFL.txt`.

**At the re-arm** (3.7), `internal/store/migrations/05_released_test.go` loses "lifted for R113b until the rename step's confirmation" with the lift itself.

## Review round 2

R115c step 8: the second adversarial review, of 056027a, found four findings: two shoulds (RB2-01, RB2-02) and two nits (RB2-03, RB2-04). Each was fixed at its cause, in the area of the builder who owns it, and none was declined. Then `check-all` passed end to end, at 44e7627. Two plan gaps need the coordinator: owner-sync's remedy for the window's new stop (G88), and the form of a citation of the rename plan's rulings (G89).

| Commit | What |
|---|---|
| 0c0c8e0 | **Server (B1's area; RB2-01).** Five lines the widened scan found say what the guard or the test does: `core`'s comment on guard `prepare_unlocked` and `identity`'s on `grouped_refusal`, with no "the old order" or "the old shape"; `TestGrantNeverGivesPropose`, its comment in the test and its guard case name "a stored grant that names propose, which no request can create", with no "before ruling R82c" |
| 287ffee | **Web e2e, CLI and scans (B2's area; RB2-01).** The review's seven notes, on eight lines of six specs, keep their citations and lose the rest. Eight more lines go too: specs 25, 26, 36 and p09 say "the owner's report F3" without "since" or what the panel held before it (p09 on three lines), p21's title says "opens on its Answer tab", as it checks, in place of "opens on Decide, as before", and `baton audit verify`'s guard comment drops "as before read-only opens existed". `TestNoHistoryNotes`'s matcher takes R114a's phrases ("formerly", "renamed from", "was …, now", "was changed to", "since" or "before" a ruling, a round or the owner's report) and the forms the review found: "the old" and a part of a page with at most one word between, a citation followed by a clause in the past tense, "it was named" or "called" with a name, "R107 made it", and a count with "before" in brackets. `TestHistoryNoteSeeded` holds each line it found as a match, and 16 plain uses as non-matches: among them the two correction bodies, the UI's "Kind changed to …", "when it was a reply", "since it was called", "the old handle and host label", "the old answer" and a test's "was %d" message |
| 4c1e4dd | **The window (B3's area; RB2-02).** When restore 3 cannot copy BACKUP whole to DIR, the restore stops for the owner, as restore 1 and G87 do: DIR stays as the copy left it, DIR as C7 left it stays aside, NEW stays at OLD's path and the agent stays disabled. The log ends "BACKUP could not be copied to DIR; stop for the owner". The header's rule names the case. `TestWindowScript` gains three cases, each with a stand-in `mv` or `cp` first on the window's PATH, failing only for DIR: DIR not moved aside and as at C3 (C7's convert of DIR refused before it writes), served by OLD with the fault logged; DIR not moved aside and converted (a fault after C8), stopped with OLD never started; BACKUP's copy cut short (a fault after C8; the stand-in copies, then empties `baton.db`), stopped with DIR as C7 left it kept aside and OLD never started |
| 79320c5 | **Server (B1's area; RB2-03).** The rename plan's rulings, cited by number alone in 13 files of `api`, `apitest`, `app`, `auth`, `clock` and `identity`, are cited as R115a's: "R115a, ruling 8" |
| 35ea643 | **CLI and scans (B2's area; RB2-03).** The same in `internal/cli/audit.go` and `tools/namescan` (the allowlist, the residue scan and the tree scan's lists) |
| 56ddc1f | **Server (B1's area; RB2-01).** The grant rule's comment on propose says "even a stored one that names propose, which no request can create (ruling 9; R82c)", as its test and guard case do, with no "before ruling R82c". The note ran across two comment lines, and the scan read one line at a time |
| 44e7627 | **Scans (B2's area; RB2-01).** `TestNoHistoryNotes` also reads each line joined to the next, without the next line's indent and comment marker, and reports a note found so at its first line (`noteLines`). `TestHistoryNoteAcrossLines` holds the grant rule's two lines as one note, a note on a line of its own, and two pairs of plain lines that are not |

### Dispositions (review round 2)

| Finding | Severity | Disposition |
|---|---|---|
| RB2-01 | should | **Fixed** (0c0c8e0, 287ffee, 56ddc1f, 44e7627). Widened first, the matcher failed `TestNoHistoryNotes` at 056027a on 17 lines: the review's 8 (06-phone's note spans two), 4 more in specs 25, 26, 36 and p09, and 5 in `core` and `identity`. A sweep of the scope for forms no matcher could take safely ("as before", "no longer", "previously", "originally", "earlier", "new lines", counts in words) found 4 more: p09's "C4's new lines" and its second "(…; three before)", which the matcher now takes with counts from two to ten, p21's title and `audit.go`'s guard comment. "As before" inside four Go tests, meaning an earlier step of the same test, and the README's "Start the server as before", a step of its procedure, stay. A last sweep, joining each line of the scope to the next, found one note no line-by-line scan could see: the grant rule's comment on propose, with "before" ending one line and "ruling R82c" starting the next, the note 0c0c8e0 removed from its test and guard case. 56ddc1f removes it, and 44e7627 makes the scan join each line to the next; over bc650f3's tree that finds this note and nothing else. After the fixes the scan passes, and each seeded line still matches. RB1-04's row is corrected |
| RB2-02 | should | **Fixed** (4c1e4dd), as the finding asks, with one change to its first test. After a fault at C6 the restore never moves DIR: C7 has not started, so only restores 5 and 6 run, and the stand-in `mv` is never reached. The case that reaches G87's "as at C3" branch refuses C7's convert of DIR before it writes. Run against the script before the fix, the copy case took the review's path: restore 4 found the digests differ, restore 5 put OLD back, and restore 6 enabled and bootstrapped it over the emptied database; the log ended "the restore could not start the server". The two `mv` cases passed before the fix too, since G87's branch was built in f8ada0f; they now prove it. After the fix all three pass. G88 |
| RB2-03 | nit | **Fixed** (79320c5, 35ea643), in the finding's example form, "R115a, ruling N", for the coordinator to confirm or change (G89). Beyond the 18 citations 8b4be38 and 640f287 shortened, five more cited the plan's rulings by number alone: `identity/connection.go`'s `agent=` filter (ruling 4), `upgrade_test.go`'s new letters (21) and `tree.go`'s three (24, 25 and 11). Citations of other plans' rulings by number alone (slice 2a's, 2b's and the follow-up's, most with the plan named at the file's head) are older than this step and are left |
| RB2-04 | nit | **Fixed in this record.** R130 (2026-10-20, in the rulings on `phase-2-build`, which reach `rename-step` at its next merge) ruled G86: the vocabulary tests are named for what they check, and the coordinator renamed them in 056027a. G86's entry, RB1-05's row and round 1's *Next* say so |

### Checks run (review round 2)

Every PostgreSQL run used PostgreSQL 17 through `scripts/with-postgres.sh` on a free port. Playwright used a binary built from the tree named, with the UI embedded, and `BATON_E2E_UI=direct`.

| Check | At | Result |
|---|---|---|
| `TestNoHistoryNotes` and `TestHistoryNoteSeeded` with the widened matcher, on 056027a's other files | 056027a and the matcher | The scan fails, as it should, on the 17 lines under RB2-01; the seeded cases pass |
| `go test ./tools/namescan` | 35ea643 | Pass, `TestNoHistoryNotes` and `TestHistoryNoteSeeded` among them; only `TestRecordedPages` skips, since it needs a recording |
| `TestWindowScript`'s three new cases, on the script before the fix | 287ffee and the cases | "BACKUP not copied whole" fails, as the review says: OLD put back and started over the emptied database. The two `mv` cases pass |
| The same three, then `TestWindowScript` whole, without `-race` | 4c1e4dd | Pass; the whole test in 105 s |
| `go build ./...`, `gofmt -l`, `go vet` of each changed package | 35ea643 | Clean |
| Playwright specs 06, 25, 26, 28, 36, 42, p06, p09, p20 and p21 on SQLite (desktop, phone and webkit) | 35ea643 | 63 passed, in 45 s |
| The tool's tests (`./tools/oneoff/rename/...`), `-race`, both engines, `BATON_REQUIRE_PG=1` | 35ea643 | Pass, in 693 s, `TestWindowScript`'s three new cases among them |
| `tools/oneoff/rename/demo.sh --engine sqlite` | 35ea643 | `demo passed`, in 36 s: the cutover, and the restore after a fault at C8, run as before |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh` | bc650f3 (35ea643's code) | Every step ok, in 3,743 s. 56ddc1f and 44e7627 came after it, so the run of record is the next |
| `historyNotes`, each line joined to the next, over bc650f3's tree | bc650f3 and 44e7627's scan | One note: `internal/identity/grant.go:587` |
| `go test ./tools/namescan`; `TestGrantNeverGivesPropose` on SQLite; `go build ./...`, `gofmt -l` and `go vet` of both packages | 44e7627 | Pass; `TestNoHistoryNotes`, `TestHistoryNoteSeeded` and `TestHistoryNoteAcrossLines` among them; clean |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh` | 44e7627 | **Every step ok, in 3,750 s.** Each step is in the next table |

**`check-all` at 44e7627.** One run, every step:

| Step | Result | Time |
|---|---|---|
| gofmt and go vet | ok | 1 s |
| with-postgres.sh self-test | ok | 1 s |
| go test -race on both engines (among them the tool's tests, with `TestWindowScript`'s three new cases, and `tools/namescan`'s scans, with `TestNoHistoryNotes` joining each line to the next) | ok | 916 s |
| API suite on the real operations, both engines | ok | 271 s |
| guard check: 944 cases in 26 packages, every one as expected, `grant_no_admin`'s four among them | ok | 1,528 s |
| API drift | ok | 3 s |
| web: npm ci, type-check, Vitest (43 files, 388 tests), build, the UI's 88 guard cases | ok | 44 s |
| build baton with the UI | ok | 1 s |
| name scan of the built bundle | ok | 1 s |
| Playwright: install the browsers | ok | 0 s |
| Playwright on SQLite: 407 passed | ok | 212 s |
| name scan of the recorded pages | ok | 1 s |
| Playwright screens on SQLite: 24 passed | ok | 87 s |
| Playwright on PostgreSQL: 407 passed | ok | 429 s |
| slice 1 demo, on SQLite and on PostgreSQL | ok | 5 s, 5 s |
| slice 2a demo, on SQLite and on PostgreSQL | ok | 4 s, 5 s |
| slice 2b demo, on SQLite and on PostgreSQL | ok | 22 s, 21 s |
| slice 2b follow-up demo, on SQLite and on PostgreSQL | ok | 14 s, 15 s |
| rename tool demo, on SQLite and on PostgreSQL | ok | 34 s, 21 s |
| soak on SQLite: 1,000 rounds, 17,928 requests, 7,377 commits | ok | 58 s |
| soak on PostgreSQL: 1,000 rounds, 17,837 requests, 7,459 commits | ok | 51 s |
| names check | ok, with its usual local warning: no list of names is available here | 0 s |

The guard check marks 6 cases `ok*`, on the same guards as in round 1: `read_detach` (an "any" case, on SQLite only), `text_validation`, `supersede_once` and `code_reissued`. None is new with this round.

Each commit and this section were scanned for local paths, the owner's names and login, email addresses, other projects' names, and "formerly" or "renamed from". None was found.

### R90 triage (review round 2)

No check failed but the three runs above that were meant to find a fault before its fix: the widened scan on the notes it was widened to find, the joined scan on the grant rule's note, and the copy case on the script the review describes.

### Plan gaps (review round 2)

None changes an owner decision, the human-only web-session floor, or the owner's data. G88's remedy and G89's form are the coordinator's.

**G88. A restore whose copy of BACKUP fails** (RB2-02). 5.1's restore copies BACKUP whole at step 3, and says nothing of that copy failing; G58 then put OLD back and started it, whatever step 4 found. *Taken:* step 3's failure stops the restore as restore 1 and G87 do, under R130's ruling on G87: the restore never starts the old binary over data it cannot prove unconverted. G58 stands for a whole copy whose digests disagree with C3's. *Needed:* owner-sync's remedy for a window that stopped for the owner names this case: DIR as C7 left it is at `DIR.failed-<stamp>`, BACKUP is whole, and DIR holds a partial copy, which is moved aside before BACKUP is copied again.

**G89. How the code cites the rename plan's rulings** (RB2-03). The finding leaves the form to the coordinator. *Taken:* "R115a, ruling N", the finding's example: unique in the tree, and naming the coordinator ruling that accepted the plan's rulings, not the step. *Needed:* the coordinator confirms it or names another form, a mechanical change of 23 citations in 18 files.

### Next

The coordinator: G88's remedy in owner-sync, and G89's form. Then comes the next review round or the fresh confirmation (R115c steps 8 and 9).

## Review round 3

R115c step 8: the third adversarial review, of 0baa8e5, raised two findings: a should (RB3-01) and a nit (RB3-02). Each was fixed at its cause, in B2's area, and neither was declined. Then `check-all` passed end to end, at 5477ced. The independent check's fifth world found a difference that no record named until now: a count, not data (G90).

| Commit | What |
|---|---|
| 5477ced | **Web (B2's area; RB3-01).** Team's list draws a row's face with `Avatar`'s `pending` when the row is a person whose invitation is unused, live or expired, or an agent asking to join. `Team.module.css`'s `.pendingFace` is gone, so one mechanism draws the dashed face in Waiting for you and in the list. `Avatar`'s comments say whom `pending` draws. Spec 99 checks the dashed face on an invited person's row (`N1`), on an expired one's (`L1`), and its absence once the invitation is accepted. p18 checks it on the asking agent's row (`C1`), which its comment named and nothing checked |
| 30a9f87 | **Web (B2's area; RB3-01).** Team.tsx's comment on the face says what draws it: calm's list draws the dashed face for both, and Waiting for you draws an invited person's too, while it draws an asking agent's request with a solid face |
| This record | **RB3-02.** *The oracle's independent check (ruling 33)*, under contract 1: what the second reader read, implemented and compared, its result, and R116a's 21 targets, which only B2 has checked, listed for a third reader at the confirmation |

### Dispositions (review round 3)

| Finding | Severity | Disposition |
|---|---|---|
| RB3-01 | should | **Fixed** (5477ced), as the finding asks. Calm's `team.html` draws only an unused invitation's row. An expired one's row takes the dashed face too, because Waiting for you's expired item already draws it, and because the person has not joined in either state, which is what `pending` means. So one person has one face in both places. Run against the review's binary of 0baa8e5, the three new face checks fail on a missing `[data-pending]`, and the accepted case passes. After the fix, all pass. The review's captures, taken again from 5477ced (*Checks run*), differ from its captures of 0baa8e5 in two places on Team: qa's face, now dashed as `team.html:411` draws it, and the minutes of the link's expiry. Board, ticket and Decide are pixel-identical. Out of scope, as the finding says: calm's "Never" and "None yet" in the Last seen and Connections columns |
| RB3-02 | nit | **Fixed in this record.** The entry names the tree the second reader read, what it implemented (2.2 to 2.4, R3's table and 2.11) and what it compared, and gives its result: no difference on the four fixtures, and 144 statements checked by hand (R116). It says that R116a's 21 regenerated targets have been checked by B2 alone, since the tool follows the same method. The second reader's comparison was run again on its unchanged output from the check. Against fc8dc33's statements it finds no difference. Against today's, it finds exactly the 21 targets and nothing else. So the part that rests on B2 alone is those 21 values, and they are listed by fixture, row and handle. *Needed at the confirmation:* a reader who is neither B2 nor B3 checks them by hand. The second reader's fifth world shows one difference, in a count, which no record had named. It is G90 |

### Checks run (review round 3)

Playwright used a binary built from the tree named, with the UI embedded, and `BATON_E2E_UI=direct`, on SQLite outside `check-all`. `check-all`'s PostgreSQL steps used PostgreSQL 17 through `scripts/with-postgres.sh` on a free port.

| Check | At | Result |
|---|---|---|
| `npm run typecheck`; Vitest | 5477ced's code | Pass; 43 files, 388 tests |
| Playwright specs 99 and p18 (desktop, phone and webkit) | 5477ced's code | 14 passed |
| The four face checks, with the review's binary of 0baa8e5 (desktop) | 5477ced's specs | `N1`, `L1` and `C1` fail on a missing `[data-pending]`, as they should; the accepted case passes |
| `go test ./tools/namescan` | 5477ced's code | Pass |
| The review's fidelity captures, from `git archive` of 5477ced, with `vite build` and `go build` (board, ticket, Team, Team with impl-1 opened, Decide; 1280 and 390 wide; both themes; one worker) | 5477ced | Compared with the review's captures of 0baa8e5: board, ticket and Decide pixel-identical in all 12 pairs. Team, opened and closed, differs only in qa's face (28 px square, dashed, as calm draws it) and the expiry's minutes |
| The second reader's comparison, its unchanged output against the oracle's statements at fc8dc33 | fc8dc33 | No difference on the four fixtures |
| The same against the oracle's statements as they stand | 5477ced (oracle unchanged since 9dd1e6d) | 21 differences, each a `connection.add` record's `target`; nothing else |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh` | 5477ced | **Every step ok, in 3,883 s.** Each step is in the next table |
| `npm run typecheck`; `go test ./tools/namescan`; Playwright specs 99 and p18 (desktop, phone and webkit) | 30a9f87, after `check-all`: Team.tsx's comment on the face, only | Pass; 14 passed. The run of record stays 5477ced's |

**`check-all` at 5477ced.** One run, every step:

| Step | Result | Time |
|---|---|---|
| gofmt and go vet | ok | 1 s |
| with-postgres.sh self-test | ok | 3 s |
| go test -race on both engines (among them the tool's tests and `tools/namescan`'s scans) | ok | 918 s |
| API suite on the real operations, both engines | ok | 261 s |
| guard check: 944 cases in 26 packages, every one as expected | ok | 1,610 s |
| API drift | ok | 4 s |
| web: npm ci, type-check, Vitest (43 files, 388 tests), build, the UI's 88 guard cases | ok | 68 s |
| build baton with the UI | ok | 2 s |
| name scan of the built bundle | ok | 1 s |
| Playwright: install the browsers | ok | 0 s |
| Playwright on SQLite: 407 passed, specs 99 and p18 with their face checks among them | ok | 212 s |
| name scan of the recorded pages | ok | 1 s |
| Playwright screens on SQLite: 24 passed | ok | 91 s |
| Playwright on PostgreSQL: 407 passed | ok | 449 s |
| slice 1 demo, on SQLite and on PostgreSQL | ok | 3 s, 3 s |
| slice 2a demo, on SQLite and on PostgreSQL | ok | 3 s, 4 s |
| slice 2b demo, on SQLite and on PostgreSQL | ok | 21 s, 21 s |
| slice 2b follow-up demo, on SQLite and on PostgreSQL | ok | 14 s, 14 s |
| rename tool demo, on SQLite and on PostgreSQL | ok | 33 s, 20 s |
| soak on SQLite: 1,000 rounds, 17,988 requests, 7,414 commits | ok | 71 s |
| soak on PostgreSQL: 1,000 rounds, 17,855 requests, 7,575 commits | ok | 53 s |
| names check | ok, with its usual local warning: no list of names is available here | 1 s |

The guard check marks 6 cases `ok*`, on the same guards as in rounds 1 and 2: `read_detach` (an "any" case, on SQLite only), `text_validation`, `supersede_once` and `code_reissued`. None is new with this round.

Each commit and this section were scanned for local paths, the owner's names and login, email addresses, other projects' names, and "formerly" or "renamed from". None was found.

### R90 triage (review round 3)

No check failed but the run that was meant to find the fault before its fix: the four face checks with the review's binary of 0baa8e5, where the three that check a dashed face failed on the missing `[data-pending]`.

### Plan gaps (review round 3)

G90 changes no owner decision, the human-only web-session floor, or the owner's data: it is a count in the tool's report.

**G90. Which rule counts a proposal that only R8 changes** (the oracle's independent check, its fifth world). The plan's R1 row reads "as P7, P9, P10 and P11". R8 names the `config` of a `config.change` proposal's body. The oracle counts under `R1_proposals` any proposal whose operation, params or body differs. The tool counts under R1 any proposal its `proposal` rewrite changed, and that rewrite counts a renamed wait kind as a change. So both count a proposal that R8 alone changes twice: under R1, and under R8's `proposal.body`. The second reader counted it under R8 only, and that is the reading of the plan's R1 row. The oracle and the tool agree, so `TestToolMatchesOracle` cannot see the difference. The four fixtures hold no such proposal (R8's counts are 0 in each), and no stored value differs. *Taken:* no change, since the oracle is B2's and the tool B3's, and one changed alone would disagree with the other. *Needed:* the coordinator says which reading `rows_changed_by_rule` prints. For the plan's R1 row, `R1_proposals` leaves out a proposal whose only change is R8's: a change to one line in the oracle (B2) and one in the tool (B3). R8's row has `check` print how many configs name the wait kind (3.9; ruling 28), so the rehearsal shows whether the owner's data holds such a proposal.

### Next

The coordinator: G90's reading. At the confirmation (R115c step 9), a reader who is neither B2 nor B3 checks R116a's 21 targets by hand.

## Release guard

Plan 3.7, at the step's confirmation (R115c step 9): B3 re-arms the release guard, and the confirmer checks it by name. One commit, then this record:

| Commit | What |
|---|---|
| 9588347 | `internal/store/migrations/05_released_test.go`: `released` pins all 18 files by SHA-256, `lastReleased` is 7003, and both tests run |

### What B3 built (release guard)

- `released` pins the 18 files of 00001 to 07003: the 16 SQL files, among them `01000_connection_install_live.sql` under that name, and the two Go migrations, 00004 and 06003. Each pin is the file's SHA-256 at cf5d417. No commit since 18dd731 has changed the directory (`git diff 18dd731 cf5d417 -- internal/store/migrations` is empty), so these are the clean files as contract 2 edited them.
- `lastReleased` is 7003.
- The `lifted` constant and both `t.Skip` calls are gone, so `TestNoMigrationBelowReleased` and `TestSlice1MigrationsUnchanged` run.
- The comments say what the guard does (R114a). The opening comment states the rule, as before the lift. `released` is "the released migrations, by file, with each file's SHA-256: the SQL files and the Go migrations", and `lastReleased` "the highest released migration number". Nothing names the lift, R113b or the confirmation, so the notes in *Review round 1* (RB1-05) and its *Next* on "lifted for R113b until the rename step's confirmation" are met. The list of which slice's commit each pin came from, which the file carried before the lift, is not brought back: it said where the pins came from, not what the guard does.
- No guard case names the two tests, as RT2-20 noted, and the plan asks for none. The four faults under *Checks run* show that each test fails when it must.

| File | SHA-256 |
|---|---|
| `00001_instance.sql` | `d4ee97ddc46b727cc2847194aef9b534a8756e0ce51793614ec4a1ac684dee21` |
| `00002_workspace.sql` | `f42e20ecaf7707da64adb92e8026a27144a37536c164b6ec76fb4dfa23ddf89a` |
| `00003_events.sql` | `03edd4c5f786ae1ee9f7057d73e8bdad017f4869502779442d1be74084300538` |
| `00004_event_append_only.go` | `ab58ec6e7756ef55e9aef7c148788b029468b79263e067e6157b2c9274bc1c6e` |
| `01000_connection_install_live.sql` | `7001625b0246f79ccb98a0d10b4cf03b676cc74405befe9053e342dafde4499c` |
| `01001_credential_parent.sql` | `8c579f215875fef6b9a06c5fdba17451a25bbd6d4ff2918e90346e3cbf153427` |
| `05000_summary_entry.sql` | `5b3c6e5635bd8999fdf641cb742197f6a3fa3eaaf785d33d3aacae01bece530d` |
| `05001_ticket_2a.sql` | `3fd071e036dab6ccd0f590831cae52f0044767cd0ba302c04edf49b3104ba69f` |
| `05002_summary_backfill.sql` | `d765a1ab0605e893fd8fe0c73459bc1b210b1e3f4707f76c02d06f0590775955` |
| `05003_summary_seq.sql` | `dc68474447c0ba839de97bdbdbeae2ff628501deede6de7cb81f12920bba95a0` |
| `06000_decision.sql` | `f98722f7dda51a740dcb074dd49a47ba876dbf6b36414822fd5f02b0c28ce7f7` |
| `06001_wait.sql` | `4e6b6978cdd8549db48ca8986c6f99f53a18e8b5116ae8e7f703607e08074c04` |
| `06002_entry_decision.sql` | `7533fdcb03afdb9bf219688b3bf5a24ae168994ce983fde588183cfd01654b63` |
| `06003_answer_insert_only.go` | `36ee9b07efcd54a934a96b418906e086c567522381efeae94ebe17eeb50e143a` |
| `07000_enrolment_request.sql` | `20274f79e7f00c5d791057f4acad445c42cfa9a099d4a6af290d5c68707c3f39` |
| `07001_proposal.sql` | `f9e81e431a2afcf34751367e8890ec75b1969f3d5ab52c95fd057ec2bce7510a` |
| `07002_grant.sql` | `479bd5fe11f3762eaf84a3f22e8e631c6fdff9d55bac963132293338c18fb25c` |
| `07003_made_by.sql` | `b7e787958065109f8e80eeaf0ea6ff3291bc816ea9d72ff2fbf952ee6f2e03e0` |

**The Go migrations' pins** (RT2-20). `00004_event_append_only.go` and `06003_answer_insert_only.go` equal their pins from before the lift (`05_released_test.go:28` and `:38` at 18dd731^), the two SHA-256s contract 2 recorded. So do the other five files 3.6 leaves unchanged: 05001 to 05003, 06001 and 06002. Of the other seven files pinned before the lift, six were edited and 01000 was renamed; 07000 to 07003 were never pinned. That makes 11 files changed, as 3.6 says.

**The merged tree's 07003** (R115b, amendment 2). `git diff 18dd731^ 5bc42a5 -- internal/store/migrations` is empty: the migrations at `phase-2-build`'s head at the re-arm equal those in the tree before the lift. So 07003 is still the merged tree's last migration, and the pins are the merged tree's.

### Checks run (release guard)

The tests ran on the working tree that 9588347 committed. PostgreSQL 17.11 through `scripts/with-postgres.sh`, on a free port; Go 1.27.1.

| Check | Result |
|---|---|
| `shasum -a 256 -c` of the 18 pins as the file states them | 18 OK. The pinned names are exactly the 18 migration files in the directory |
| The pins from before the lift (18dd731^) against the files | 00004 and 06003 equal (RT2-20); 05001 to 05003, 06001 and 06002 equal; 00001, 00002, 00003, 01001, 05000 and 06000 differ; `01000_machine_install_live.sql` is absent |
| `git diff 18dd731 cf5d417 -- internal/store/migrations` | Empty |
| `git diff 18dd731^ 5bc42a5 -- internal/store/migrations` | Empty |
| `gofmt -l` and `go vet` on `internal/store/migrations`; `go build ./...` | Clean; pass |
| `go test -race -count=1 -v ./internal/store/migrations` | Pass: `TestNoMigrationBelowReleased` and `TestSlice1MigrationsUnchanged` pass, neither skips; `TestAnswersInsertOnly` on SQLite, its PostgreSQL case skipping with no database |
| `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -race -count=1 -v ./internal/store/migrations` | Pass: both release tests, and `TestAnswersInsertOnly` on SQLite and PostgreSQL. The release tests read files, not a database, so they run the same under either engine |
| Four faults, each through `go test -overlay` from a scratch directory, the tree untouched, `-run` on the two release tests | Each fails as it must, below |
| — 07003's pin with its last digit changed | `TestSlice1MigrationsUnchanged` fails: "07003_made_by.sql changed since it was released: SHA-256 …e0, released …e1; add a new migration instead". `TestNoMigrationBelowReleased` passes |
| — `07002_grant.sql` left out of `released` | `TestNoMigrationBelowReleased` fails: "migration 07002 is not released yet its number is at or below the last released, 07003" |
| — a Go migration registered at 06500 (an added file) | `TestNoMigrationBelowReleased` fails: "migration 06500 is not released yet its number is at or below the last released, 07003" |
| — a pin for `07004_gone.sql`, which does not exist | Both fail: "released migration 07004 is gone" and "open 07004_gone.sql: no such file or directory" |
| `go test ./tools/namescan` | Pass: the vocabulary and history-note scans read the new comments |
| A scan of 9588347 and this section for local paths, the owner's names and login, email addresses, other projects' names, and "formerly" or "renamed from" | None |

### R90 triage (release guard)

**T47. The old pins' extraction read 13 of 14.**
- *What failed:* the pattern that read the pins from before the lift out of 18dd731^'s file matched names of letters and underscores only, so it skipped `05001_ticket_2a.sql`.
- *Kind:* tooling, B3's own one-line check.
- *Evidence:* it counted 13 lines where the file holds 14 pins.
- *Fix:* the pattern admits digits in a name.
- *Re-run:* 14 pins read; the comparison as in *Checks run*.

**T48. The PostgreSQL run did not start.**
- *What failed:* one shell line ran the SQLite pass, then `echo ======`, then the PostgreSQL pass. zsh expands a word that starts with `=` to a command's path, found none, and stopped the line, so the PostgreSQL pass never ran.
- *Kind:* environment: zsh's `=` expansion, in B3's command line.
- *Evidence:* "===== not found" and exit 1, after the SQLite pass's `ok`.
- *Fix:* the PostgreSQL pass run as a command of its own.
- *Re-run:* pass, as in *Checks run*.

### Plan gaps (release guard)

Neither changes an owner decision or the owner's data.

**G91. `TestSlice1MigrationsUnchanged`'s name.** The test pins every released migration, 00001 to 07003, not only slice 1's, so its name says less than it checks, which R114a covers ("test and guard names and descriptions"). Plan 3.7 and section 7 name it as it is, and the confirmer checks the re-arm by name. *Taken:* kept, as G86 kept the plan's names until R130 ruled. *Needed:* the coordinator says whether it is named for what it checks, for example `TestReleasedMigrationsUnchanged`: one line in this file, which is B3's, and the plans and results keep their words (R114d).

### Next

The confirmer checks 3.7 by name (R115c step 9): the 18 pins against the files, `lastReleased` 7003, both tests running, and 00004's and 06003's pins equal to contract 2's. From here the guard is never lifted again (3.7): if the owner's rehearsal (R10) finds the owner's copy unequal to a fresh install, the fix goes into the tool. The coordinator: G91.

## Cutover (2026-10-20)

The owner authorized the cutover on 2026-10-20 ("Rename cutover: You can do it whenever you're ready"). It ran right after the merge, at the merged commit f352cc8, with TOOL and NEW built from it unmodified.

**Rehearsal (15:04).** `window.sh rehearsal` stopped the owner's server for about 2 seconds to copy its data, then served the old build again.

| Step | Result |
|---|---|
| R6 | TOOL `check`: state old, every chain verified. OLD `audit verify`: ok (instance 288, BASIC 4, PA 30, BAT 211, a third workspace 368 events) |
| R7 | `convert` committed in 0.49 s; its old heads equal R6's |
| R8 | NEW `audit verify` in 0.15 s: ok, all 60 module checks pass on the owner's data; every head equals the report's new head |
| R9 | A second copy converted with `--expect-before` and `--expect-after`: `baton.db` byte-identical to the first |
| R10 | `schema-diff` against a fresh install: equal. The residue scan: pass |
| R11 | NEW refuses the unconverted copy, naming the missing table; OLD refuses the converted one; neither changed a byte |
| R12 | NEW served the converted copy. A converted copy of a coordinator configuration directory started a session with its existing token; `connection.list` answered 403 human_only, and `machine.list` is "no operation" |

The deadline was 300 s, the minimum, since R7 and R8 together took under a second.

**Cutover (15:06:16 to 15:06:22).** Before it, the coordinator's watchers stopped and its three sessions ended, and the other session ended its own and confirmed. `window.sh cutover` ran C2 to C9 and ended "served by NEW": a stop of about 6 seconds. C5's checks on CHECK and C8's on the live data all passed (60 module checks, equal schemas, the residue scan). The live `audit verify` afterwards: ok.

**C10.** The coordinator converted its three configuration directories with `configdir` and started new sessions with their existing tokens; the other session converted its own and started a session, with no new enrolment. Every agent works on the renamed build.

**Old-format data (R115a, ruling 32).** Eleven Baton databases on the owner's machine are in the old format: the cutover's backup, the rehearsal's copy, and nine earlier backups and trial copies at 01001 to 07003. For each, a copy was upgraded to 07003 with the slice 2b follow-up's build, converted with TOOL, and verified with NEW's `audit verify`: all eleven pass. TOOL is kept beside the backups, with a note on how to open each. It can be rebuilt from this repository at f352cc8 with `go build ./tools/oneoff/rename`.

**This commit** records the cutover: the one-off tool leaves the repository, with its directory's place in the vocabulary scan's scope, the import graph's entry, and check-all's two demo steps. The release guard's test is named for what it checks, `TestReleasedMigrationsUnchanged` (G91). The coordinator's `.bak` files are deleted with it, and the other session is asked to delete its own.
