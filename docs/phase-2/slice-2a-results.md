# Slice 2a results

**For the owner, first.** Slice 2a is built: the living summary is each ticket's description, typed entries collapse to one line saying why, the ticket page opens on the summary and the ticket's current state, and the guards slice 1 left pending refuse for real. A database slice 1 wrote upgrades in place: a test proves it on both engines from a populated slice 1 database built from slice 1's own last commit. The new demo passes on both engines. The one defect that blocked a clean run, an answer to a question already answered failing as a server error instead of being recorded as a collapsed reply, is fixed, with the rest of an independent review's seventeen findings (section 10): blank or invisible text no longer fills a required field, a human may move past a column's WIP limit on the record, a state may require the status's tag and evidence, and several entry rules are tighter. With them the full check run passes on both engines: the Go tests with the race detector, 563 guard cases, the UI's 140 tests and 42 guard cases, 108 browser tests per engine, both slices' demos and 1,000 soak rounds per engine, at eb8245a (section 8). Your demo server on port 8080 was not touched: its upgrade (O4) is the coordinator's step, and section 2 says what the rehearsal proves. Before it, count Project A's tickets in progress: Basic's in-progress column has a WIP limit of 6, agents' moves into a full column are refused, and a human in the web UI can now move past it, on the record (section 6).

This document is builder B3's (upgrade, demo and integration; plan section 10); section 10 and the updates the review's fixes made to sections 1, 3, 4, 5, 6 and 8 are the fixer's. It separates what was run, with its output (section 4), from what is inferred (section 5). Run on 2026-10-11 on one Apple laptop (arm64, macOS 26.5), shared with the other builders' jobs (the fixer's runs, later that day, had it to themselves); Go 1.27.1; SQLite 3.53.4 (in the pure-Go driver); PostgreSQL 17.11 on a throwaway cluster per run (`scripts/with-postgres.sh`, durable with `fsync_writethrough`); Node.js 26.0.0 and npm 11.12.1; Playwright 1.64.0. Raw outputs were kept on the machine and are not committed (B3 owns this file, not a results directory); the figures below are copied from them.

## 1. Acceptance checks (B3's part of plan sections 7, 8 and 10)

| Check | Result | Evidence |
|---|---|---|
| The upgrade fixture comes from the pinned slice 1 commit `4ccd427`, never the working tree (R37) | Pass | `scripts/make-upgrade-fixture.sh` extracts the commit with `git archive`, runs that commit's own `demo/slice-1.sh --keep` (all 16 steps passed), adds forty tickets through every state, stops the server and dumps every table (section 2) |
| `TestUpgradeFromSlice1World` passes on SQLite and PostgreSQL | Pass | `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -run TestUpgradeFromSlice1World ./internal/apitest` at 58890b2: "ok baton/internal/apitest 13.5s"; and in check-all's `go test -race` at e1ebb28, "ok baton/internal/apitest 60.4s" (section 8) |
| The upgrade test asserts R36's config defaults for PA and BASIC | Pass | `config.get` on both gives the severities `blocker, major, minor, nit` and no grants though neither stored config names them; and on PA's stored config a blocker finding blocks the move out of review and only its author or a human declines it. With `config_defaults`, `no_open_findings` or `entry_authority` switched off the test fails on both engines (section 2) |
| Each behaviour has a test that fails without it, with guard cases | Pass | `internal/apitest/testdata/guardcases.txt`: 8 cases, every one as expected among check-all's "563 cases in 19 packages; every case as expected" at eb8245a (section 8); first run alone at 70c29e1, "12 cases in 1 packages; every case as expected" (the 8 and the package's 4) |
| `demo/slice-2a.sh` passes on both engines | Pass | "demo passed", all 9 steps, on SQLite and on PostgreSQL (section 3), at e1ebb28 and again at eb8245a with step 7's late answer |
| The soak passes with section 7's additions, on both engines | Pass, after the fix | At e1ebb28 it stopped on `500 internal` from `entry.append` when an answer targeted an answered question; fixed in e766541 (section 10). At eb8245a, 1,000 rounds pass on each engine with no violation and no unexpected answer, its answer case targeting answered questions as well as open ones (section 4) |
| `scripts/check-all.sh` runs the new steps | Done | The 2a demo on both engines after slice 1's; `internal/entry` in the real-operations rerun |
| The names check | **Waived by the owner** | `scripts/check-names --require-bundle`: "skipped: list not available", exit 3, which check-all treats as a warning; the owner chose on 2026-10-10 not to provide the list, as for slice 1 |
| The README says what slice 2a is | Done | Status, the summary and each entry type, the guards, the keys, the markdown rules, agent examples, upgrading a data directory, regenerating the fixture |
| The integration run, both engines | Pass | `scripts/check-all.sh` from a clean extract of eb8245a: every step passes on both engines, the names check apart, which cannot run outside a git work tree and, run in the repository, is skipped under the owner's waiver (section 8). At e1ebb28 it had stopped at the soak, on the defect section 10 fixes |

## 2. The upgrade

**The fixture.** `internal/apitest/testdata/slice1-world.json` is a database written by slice 1's last commit: the slice 1 demo, then forty tickets through every state of the Basic workflow. In Project A, impl-1 (box-a) and a second agent, rev-1 (box-c), make the agents' moves and lead the human-only ones (approve, reject, won't fix, reopen); in BASIC, lead. It also has a second human, dev-1, who accepted an invitation; a personal token and the CLI session it started (so `credential.parent_id`, slice 1's last migration, is filled); label, assignee, priority and title changes; a wrong password; and refusals, which write nothing. 47 tickets (Project A: 6 backlog, 8 ready, 4 in progress, 5 in review, 4 awaiting approval, 3 approved, 5 done, 4 won't fix; BASIC: 2, 2, 1, 1, 0, 0, 1, 1), 219 events (instance 35, BASIC 24, PA 160), 17 credentials, 8 sessions, 51 idempotency records, 5 security-event buckets, at migration 01001. The script refuses to write a fixture that names a local path, this host, its user or an email address; it keeps lead's password, generated for that throwaway world, so the test can sign in.

**The test.** `TestUpgradeFromSlice1World` migrates a fresh database to 01001 with the migration files, inserts every row with parameters (one text file serves both engines), and checks that `baton migrate --plan` (`app.Migrate` with `plan`) lists exactly the migrations above 01001, which are 05000 to 05003. It then migrates, serves the app on the result with a fake clock after the fixture's last write, and checks:

- no event is written by the migrations or the start (219 before and after; each workspace's head and hash unchanged); every chain verifies; every check the app registers passes, the summaries' and entries' rows-against-events checks included;
- every ticket has an empty version-1 summary by the system actor at its own creation time, and no entry exists;
- every ticket's `state_entered_seq` is its latest `ticket.created` or `ticket.transitioned` event, computed from the fixture, and that event is the one slice 1 timed the state by (`state_entered_at`) and moved the ticket into the state it is in; `unsummarised_since` is empty;
- R36: `config.get` gives BASIC and PA the default severities and no grants;
- then, with lead signed in with the fixture's password and impl-1 and rev-1 given new machines through the real operations: an upgraded summary reads at version 1; an upgraded ready ticket without a goal moves on (it is flagged, not blocked); lead's summary edit gets version 2, and PA's first new event links to slice 1's head hash; impl-1 appends a note; a move into ready without a goal is refused `required_fields_missing` on `summary.goal`, then made with one, recording `ticket.transitioned` and `summary.updated`; rev-1's blocker finding blocks the move out of review on PA's stored config, which names no severities; impl-1 declining it gets `403 not_author`; rev-1 resolves it and the move is made; every chain still verifies and every check passes; and the current-state view flags the other upgraded ready ticket "fields missing for its state" (`summary.goal`).

**Its guard cases** (`internal/apitest/testdata/guardcases.txt`, on both engines): `config_defaults` (BASIC's `config.get` gives no severities), `summary_required` (the move into ready without a goal is applied), `no_open_findings` (the move past the open blocker is applied) and `entry_authority` (impl-1's decline of rev-1's finding is applied). They sit in `testdata/` because B3 owns that directory and B1 owns the package's own `guardcases.txt`; `scripts/guard-check.sh` discovers every `guardcases.txt`, so they run with the rest.

**The released migrations.** B1's `internal/store/migrations` pins slice 1's six files by SHA-256 and keeps every other migration above 01001 (`TestSlice1MigrationsUnchanged`, `TestNoMigrationBelowReleased`, 71c7264); the upgrade test's own copies of those checks, with the same hashes, were removed in favour of them (58890b2). Plan section 3 expected the next floor to be 05002; it is 05003, since B1 added `05003_summary_seq.sql` (two columns, no data).

**What this proves for your demo (O4), and what it does not.** It proves on both engines that a populated slice 1 database migrates, keeps every chain and check, and works with the 2a operations, from data slice 1's own code wrote. It does not touch your data: the fixture is not your database, and your server on 8080 was not stopped, backed up or migrated. The plan's steps for it stand (stop, back up, `baton migrate --plan`, then `migrate` and `audit verify` on a copy, then start on the original); the plan lists 05000 to 05003 now.

## 3. The demo

`demo/slice-2a.sh [--engine sqlite|postgres] [--keep]` follows `demo/slice-1.sh`: it builds baton, serves a fresh `--demo` instance on a free loopback port, completes setup as lead, and enrols impl-1 (implementer, box-a) and rev-1 (reviewer, box-c). Each step asserts its facts with `jq` and prints one line. The output on PostgreSQL at eb8245a, from check-all's run (SQLite's is the same but for ids; at e1ebb28 step 7 ended at lead's answer, and step 9 counted 11 entries and 1 reply):

```
[setup] baton serve --demo on postgres; lead set up; impl-1 on box-a (implementer) and rev-1 on box-c (reviewer) enrolled, in session
[1] PA-7 created with a goal; PA-8 refused ready (422 required_fields_missing on summary.goal, with who_can and fix_call); the fix_call with a goal moved it, recording summary.updated and ticket.transitioned
[2] PA-7 moved to ready (it has a goal), then to in-progress, with requires_claim and wip pending until slice 3's claims (the column's own WIP limit is real)
[3] status e_…2BFT, then correction e_…AFJQ of it: e_…2BFT is superseded (corrected, by e_…AFJQ), hidden by default and one line under state=all
[4] verified evidence without evidence: 422 evidence_required; with a CI link, e_…PBVX; again under the same key, e_…30V7, which supersedes it
[5] rev-1 found F1 (blocker); PA-7 to in-review without a summary edit: 422 summary_edit_required; with one: moved, recording summary.updated and ticket.transitioned
[6] to awaiting-approval with F1 open: 409 blocked, who_can names rev-1; impl-1 declining F1: 403 not_author; resolving it with 9c41e7a collapsed it; then moved, review_by_other and awaits_human pending
[7] impl-1 asked lead; rev-1's reply left it open; lead's answer on the web answered it; rev-1's later answer is a reply, collapsed, naming lead's
[8] hand-off e_…XWCF supersedes e_…E6ZS; a decision entry is reserved_entry_type from impl-1 and from lead alike (decisions arrive in slice 2b)
[9] unsummarised_since is set; view=current is 2371 bytes (12 entries, 4 current, collapsed: 1 answered, 1 before_handoff, 1 corrected, 2 reply, 1 resolved, 2 superseded); the server exited 0 on SIGTERM
[9] baton audit verify: every chain verifies (instance 17, BASIC 2, PA 43 events)
demo passed
```

Step 2 asserts both pending guards: under ruling R34 the column's WIP limit is real and the claim-based `wip` stays pending. Step 7's last answer, after lead's closed the question, is the defect the soak found (section 10): it is recorded, collapsed as a reply naming lead's answer. Step 9 reads `unsummarised_since` from the database itself (`sqlite3` or `psql`), since no operation shows it until the summary has been behind for 30 minutes. With `--keep` the demo then fills PA-9 with 200 mixed entries and leaves the server running; B3's `--keep` run at e1ebb28 printed "PA-9 holds 200 entries: 28 current, collapsed: 58 before_handoff, 19 corrected, 95 superseded".

## 4. Verified by running

Each line is a command run here on 2026-10-11, with what it printed.

- **The fixture**, `scripts/make-upgrade-fixture.sh`: "the slice 1 demo passed, all 16 steps", then the tickets and updates, then "wrote …/slice1-world.json: credential 17, credential_use 16, event 219, idempotency 51, instance 1, machine 3, membership 5, principal 4, security_event 5, session 8, session_seen 7, ticket 47, ticket_assignee 3, ticket_label 31, workspace 2" (about 10 s with Go's build cache warm). Committed in 2640bb6.
- **The upgrade test**, at c438892 and again at 58890b2: `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -race -count=1 -run TestUpgradeFromSlice1World ./internal/apitest`: "--- PASS: TestUpgradeFromSlice1World/sqlite", "--- PASS: TestUpgradeFromSlice1World/postgres". Before B1's operations existed (2640bb6) the migration facts already passed on both engines, the writes waiting behind a skip that 70c29e1 and c438892 removed.
- **Its guard cases**: at 70c29e1, `scripts/with-postgres.sh scripts/guard-check.sh ./internal/apitest`: "12 cases in 1 packages; every case as expected", every test of the package passing first with no PostgreSQL subtest skipped; at e1ebb28 the 8 are among check-all's 531, every one as expected (section 8). The first failures: `config_defaults`: "BASIC: config.get gives severities [] after the upgrade, want the defaults [blocker major minor nit] (the stored config names them: false)"; `summary_required`: the move into ready "200 … want a problem document"; `no_open_findings`: the move to awaiting-approval 200; `entry_authority`: the decline 200.
- **The real-operations rerun** with `internal/entry` added: `BATON_APITEST_REAL=1 BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 ./internal/entry ./internal/apitest`: "ok baton/internal/entry", "ok baton/internal/apitest".
- **The demo**: `demo/slice-2a.sh --engine sqlite` and `scripts/with-postgres.sh demo/slice-2a.sh --engine postgres`: "demo passed" on each (section 3); `demo/slice-2a.sh --engine sqlite --keep`: "demo passed", then PA-9's 200 entries, then the URL, handle and password; stopped with SIGTERM.
- **The soak, at e1ebb28** (`go run ./tools/soak -engine sqlite -rounds 1000`, and PostgreSQL under `scripts/with-postgres.sh`): **SOAK FAILED** on each, after 9,029 requests on SQLite and at round 226 (4,000 requests) on PostgreSQL, on "entry.append: 500 internal" for an answer whose target question was already answered: the defect section 10 fixes (e766541). With its answers kept to open questions, as a diagnostic, 1,000 rounds then passed on each engine.
- **The soak, after the review's fixes** (the fixer, at eb8245a's code, each run alone on the laptop, `-out` to a report): 1,000 rounds pass on each engine with no violation and no unexpected answer. Its answer case targets any of a ticket's questions, answered or not, the path that before the fix failed within a few hundred rounds; its entry moves follow the new rules (a closed entry is `transition_not_allowed` for everyone; an open finding or question is superseded only by a newer one of its type).

| | SQLite | PostgreSQL |
|---|---|---|
| Rounds; result | 1,000; pass | 1,000; pass |
| Wall time (operations + checks) | 51.5 s (49.9 + 1.6) | 42.4 s (41.0 + 1.3) |
| Requests; commits | 17,711; 7,520 | 17,633; 7,623 |
| Throughput over operation time | 355 requests/s; 151 commits/s | 430 requests/s; 186 commits/s |
| Lock wait p50 / p90 / p99 / max (ms) | 20.8 / 40.7 / 60.3 / 465.7 | 12.7 / 31.3 / 46.9 / 460.2 |
| Busy before the budget; internal errors; undeclared codes; lost connections; commits of unknown outcome | 0; 0; 0; 0; 0 | 0; 0; 0; 0; 0 |
| Invariant violations; unexpected answers | 0; 0 | 0; 0 |
| Events: entry.appended; entry.state_set; summary.updated | 1,920; 295; 1,305 | 1,986; 334; 1,352 |
| `403 not_author`; `409 blocked`; `409 wip_limit_reached` | 412; 116; 5 | 430; 105; 5 |
| `422 evidence_required`; `handoff_required`; `required_fields_missing`; `reserved_entry_type`; `summary_edit_required` | 258; 73; 66; 168; 37 | 240; 80; 60; 171; 43 |
| Refusals another writer's change explains; successes after another writer removed the block | 179; 3 | 200; 3 |

  These ran with nothing else on the laptop; B3's diagnostic runs at e1ebb28 shared it with the other builders' jobs, which is why their SQLite throughput was lower (161 requests/s). Once, in check-all at 099e5f7, the soak stopped on its own expectation rather than on the server: its stale `entry.set_state` sends the version read plus one, which is the entry's version once another worker has closed it, so the version check passes and the rules answer `transition_not_allowed`; eb8245a accepts that answer when the entry was closed at exactly the version sent (section 8).
- **The soak bites** (B3, at e1ebb28). Built with the `guardtest` tag (the diagnostic build), 200-round runs with each new guard switched off failed, at the round shown, with the first message shown in short:

| Guard off | Round | First failure |
|---|---|---|
| `summary_required` | 5 | a move backlog to ready "applied, but the ticket as read calls for [required_fields_missing]" |
| `summary_stays_filled` | 7 | summary.update emptying the goal in ready "applied, but this case calls for required_fields_missing" |
| `requires_summary_edit` | 58 | an agent's move in-progress to in-review applied without the edit |
| `requires_handoff` | 12 | an agent's move on PB's review edge applied without a hand-off |
| `no_open_findings` | 75 | a move to awaiting-approval applied past an open blocker |
| `no_open_questions` | 63 | a move on PB's review edge applied past an open question |
| `column_wip` | 16 (seed 2) | a move into the full in-progress column applied; with seed 1 the defect's 500 came first (round 124), and with seed 3 the column did not fill in 200 rounds |
| `entry_authority` | 5 | an agent withdrew another's entry: 200, not `not_author` |
| `reserved_decision` | 6 | "decision entries: 1" (the after-round check) |
| `evidence_key` | 21 | `500 internal`: without the supersede, the second current evidence of a key meets the unique index |
| `verified_evidence` | 8 | a verified status without evidence applied |
| `decline_reason` | 64 | a decline without a reason applied |

  Before 6f93d63, three of these (`summary_required`, `summary_stays_filled`, `column_wip`) passed 200 rounds: the soak accepted an unpredicted success whenever a second reading differed, which a busy workspace nearly always does. It now accepts one only when an event another writer recorded between the reading and the write explains it.
- **The integration run**: section 8.

## 5. Inferred, not verified

- **That your demo's database upgrades as the fixture does.** Both were written by slice 1's code, and the fixture covers every table and every state; but your data was not read or touched (O4 is the coordinator's step).
- **That ticket.create should not count against the first column's WIP limit.** Section 10 decides it from design 4.2's wording ("a column limit counts tickets moving in"); the design does not say so of creation outright.
- **The never-cut set at the new limits (R35), as a model.** Appendix H4's script, adapted to 2a's view (section 7), gives 6,346 bytes against 12 KB (8,995 without the view's cut of evidence addresses). It models the view's shape; B1's `TestGoldenSizes2a` measures the real one (section 7).
- **That the README's upgrade steps work on PostgreSQL with `pg_dump`.** The upgrade itself was run on PostgreSQL; the backup command was not.
- Durations and throughput come from one shared laptop.

## 6. Open points

| Point | Where | What is needed |
|---|---|---|
| ~~An answer to an answered question fails with 500~~ **Fixed** in e766541: only an answer that closes its question closes it, and the entry check reads `question_state` as the state after the answer. `TestOnlyAddresseeAnswerCloses` covers a second answer, a retry under its key, another agent's answer and an answer to a withdrawn question (guard `reply_after_close`); the soak passes 1,000 rounds on each engine (section 4) | The fixer (section 10) | Nothing |
| The upgrade test's guard cases live in `internal/apitest/testdata/guardcases.txt`, beside the package's own file, which B1 owns | B3, B1 | Move the 8 lines into `internal/apitest/guardcases.txt` if one file per package is preferred; the guard check runs them either way |
| Once your demo is upgraded, the released migrations are 05000 to 05003 | B1 (`internal/store/migrations`), B3 (`upgrade_test.go`) | Raise `lastReleased` to 5003 in both places and pin 05000 to 05003 by hash |
| The names check against the owner's list | — | Waived by the owner (2026-10-10); run `BATON_NAMES_FILE=… BATON_REQUIRE_NAMES=1 scripts/check-names --require-bundle --history` where the list lives, before any push |
| Raw outputs (the check-all log, the soak reports) are not committed | B3, the coordinator | B3 owns this file, not a results directory; the figures are copied here. Add a `slice-2a-results/` directory if the raw files are wanted, redacted as slice 1's were |
| The screenshot pass is B2's; its temporary spec (`web/e2e/zz-screens.spec.ts`) was left uncommitted in the working tree, as slice 1's was | B2 | B2's own report |
| **Before upgrading your demo (O4), count Project A's tickets in progress.** The fixer could not read your data (it may not). Basic's in-progress column has a WIP limit of 6, real since ruling R34: above it agents' moves in are refused, and a human in the web UI may move past it on the record (`confirm_wip`, section 10) | The coordinator | The count, in the O4 notes, before `migrate` |
| `ticket.create` does not count against the first column's WIP limit (section 10) | The coordinator | Keep it, or ask for creation to count, with the same human confirmation |
| The review's two new UI states have browser tests (the WIP dialog in Chromium at 1280×800 and 390×844 and in WebKit; the editor after *No tag* in Chromium at both sizes), but no screenshot pass in both themes, as plan section 6 asks of new states | B2's convention | A screenshot pass of the two |
| A move refused for a required tag or evidence (`summary.status_confidence`, `summary.status_evidence`) shows the refusal; the move dialog has no input for them, so the user edits the summary first | The UI | An input in the move dialog, if such configs are wanted |
| The demo shows the late answer (step 7) but not `confirm_wip`; `e2e/31-wip.spec.ts` and `TestHumanConfirmsPastColumnWIP` do | B3 | A demo step, if wanted |

## 7. R35: the never-cut set and the C4 budget at the new limits

**The never-cut set, modelled.** Appendix H4's script, adapted to slice 2a's view. A status's evidence may now be a web address of up to 1,000 characters (ruling 10), at most 3 in the view, which B1's 34348a6 cuts to 100 characters each there, marked `truncated` (`summary.get` returns them whole); the hand-off reaches the view only through `stopped_at`, `next` and `work`, with its writer as a compact actor, never its 16,384-byte body; and the flags (summary behind; 30 required fields of 40 characters and the six summary fields missing) and the activity counts are new. Compact JSON, every object marked `truncated`, Latin at the limits:

```
Header and summary (3 entry ids)     2,486
Header and summary (3 URLs, whole)   5,474
Header and summary (3 URLs, cut)     2,825
Last hand-off                        1,776
Flags                                1,520
Activity counts                        225
Total of parts (URLs cut)            6,346
As one object                        6,343
Bound (C1, never-cut)               12,288
View budget (C2)                    16,384
```

Without the address cut the set would be 8,995 bytes, still within 12 KB; with it, 6,346. This models the view's shape; B1's golden test measures the view itself.

<details>
<summary>The script (Python 3, standard library only)</summary>

```python
# Baton slice 2a: the current-state view's never-cut set at the slice 2a write limits
# (ruling R35), after appendix H4's script. Every text value is at its limit (Latin,
# 1 byte a character); every object carries "truncated": true. Compact JSON.
# What changed from H4: a status's evidence is a web address of up to 1,000
# characters (or an entry id), at most 3 in the view (slice 2a plan, ruling 10);
# the hand-off reaches the view only through stopped_at, next and work, never its
# 16,384-byte body (R35), with its writer as a compact actor; the flags (summary
# behind; fields missing for the state) and the activity counts are new.
import json
def t(n): return "x" * n
ID = "e_" + "0" * 26
TS = 1791715443733                           # a time, in UTC milliseconds as the API sends it
H = t(40)
TK = "ABCDEFGHIJ-999999"
CUT = {"truncated": True}
def size(o): return len(json.dumps(o, separators=(",", ":"), ensure_ascii=False).encode())
URL = "https://" + t(1000 - 8)              # a web address at its 1,000-character limit
CUT_URL = URL[:100]                          # as the view cuts it (34348a6): 100 characters, marked
actor = {"principal": "p_" + "0" * 26, "handle": H, "kind": "agent", "credential": "session_token",
         "role": H, "machine": "m_" + "0" * 26, "host_label": H, "session": "s_" + "0" * 26}
edited = {"at": TS, "seq": 999999999, "by": actor}

def header_summary(evidence):
    return {
      "ticket": {"key": TK, "title": t(200), "state": H, "type": H, "priority": H, "version": 999999, **CUT},
      "summary": {"goal": t(300), "status": t(600), "status_confidence": "verified",
                  "status_evidence": evidence, "next_step": t(300), "notes": t(200),
                  "version": 999999, "edited": edited, **CUT}}

parts_ids = {
  "Header and summary (3 entry ids)": header_summary([{"entry": ID}] * 3),
}
parts_whole = {
  "Header and summary (3 URLs, whole)": header_summary([{"url": URL, "url_kind": "pull_request"}] * 3),
}
parts = {
  "Header and summary (3 URLs, cut)": header_summary([{"url": CUT_URL, "url_kind": "pull_request", **CUT}] * 3),
  "Last hand-off": {"last_handoff": {
      "id": ID, "created_at": TS, "by": actor, "stopped_at": t(400), "next": [t(150)] * 4,
      "work": {"branch": t(100), "head": "f" * 40, "paths": [t(60)] * 2}, **CUT}},
  "Flags": {"flags": {"summary_behind": {"since": TS, "cause": "transition", "seq": 999999999},
                      "fields_missing": [t(40)] * 30 + ["summary." + s for s in
                                         ["goal", "status", "status_confidence", "status_evidence", "next_step", "notes"]]}},
  "Activity counts": {"activity": {"total": 999999, "current": 999999,
      "collapsed": {r: 999999 for r in ["superseded", "corrected", "resolved", "declined", "withdrawn",
                                          "answered", "reply", "before_handoff", "aged"]}}},
}
total = 0
for name, p in {**parts_ids, **parts_whole, **parts}.items():
    print(f"{name:34s} {size(p):6,d}")
for p in parts.values():
    total += size(p)
whole = {k: v for p in parts.values() for k, v in p.items()}
print(f"{'Total of parts (URLs cut)':34s} {total:6,d}")
print(f"{'As one object':34s} {size(whole):6,d}")
print(f"{'Bound (C1, never-cut)':34s} {12*1024:6,d}")
print(f"{'View budget (C2)':34s} {16*1024:6,d}")
```

</details>

**The never-cut set, measured.** B1's `TestGoldenSizes2a` (`internal/ticket/size2a_test.go`) builds the view at the write limits, the status re-tagged with 10 addresses of 1,000 characters, and logs its size and its never-cut parts. At e1ebb28, on SQLite and PostgreSQL alike:

| Text | `view=current` | Never-cut parts | Header; summary; last hand-off; flags; activity |
|---|---|---|---|
| Latin, 48 entries | 16,164 | 4,329 | 208; 2,212; 1,695; 2; 80 |
| A three-byte script, 2,000 entries | 16,281 | 9,493 | 604; 4,996; 3,675; 2; 84 |
| Escaped text, 48 entries | 16,155 | 7,919 | 483; 4,152; 3,070; 2; 80 |
| A character JSON escapes to six bytes, 48 entries | 16,083 | 4,299, after C1's overflow cut | 208; 2,200; 1,677; 2; 80 |

Each view is within 16 KB and each never-cut set within 12 KB, which the test asserts; the parts it cuts are counted under `omitted` (the status's evidence beyond 3, and C2's cut order). Its flags are empty there (2 bytes), where the model above fills them.

**The C4 line budget, measured.** At 1280×800 the top screen has 36 lines of 20 pixels in each column. B2's `e2e/25-summary-first.spec.ts` (a913a95) checks each block against its own cap with every field at its limit, in Chromium and WebKit, Latin and a three-byte script, both themes, and reports the heights: header 70 pixels (the title 48), summary 160 (8 lines), flags 20; findings, questions and evidence 80 each (3 rows and "+n"); the hand-off 20; the left column ends at 362 pixels and the right at 370, of 800. In lines: left 12 of 36 (header 3, summary 8, flags 1), right 13 (findings 4, questions 4, evidence 4, hand-off 1). With the later slices' blocks at their caps (decisions 19, waits 5, items 6, links 1) and the half-line gaps, the columns reach 32.5 and 28 of 36, as C4 computed; each block is held to its own cap now, so a later block cannot take another's lines.

## 8. The integration run

**`BATON_REQUIRE_PG=1 PG_BIN=… scripts/check-all.sh`**, run by the fixer on 2026-10-11 from a clean `git archive` of eb8245a (the head of every code change; only this document was committed after it), with the screen kept awake (`caffeinate -dims`) and nothing else running: **every step passes on both engines, in 1,838 s**; the last step, the names check, cannot run in an extract and was run by hand in the repository.

1. gofmt and `go vet`: clean (2 s).
2. `go test -race` on both engines: all 26 packages with tests pass, no PostgreSQL subtest skipped (381 s). The API suite on the real operations, both engines, 8 packages: all pass (194 s).
3. The guard check: "563 cases in 19 packages; every case as expected" (991 s): slice 2a's 531 and the review's 32 (section 10). "3 case(s) marked ok*", all slice 1's guards: `read_detach` on both engines and `text_validation` on PostgreSQL (B3's run had the SQLite `read_detach` and the `text_validation` case; this time the PostgreSQL `read_detach` case also failed first on a 500); `reply_after_close`, whose guard-off failure is the 500 it prevents, is not among them.
4. API drift: none (4 s).
5. In `web/`: `npm ci`, the type-check, "Tests 140 passed (140)" in 20 files, the build, and "guard-check: 42 cases as expected" (22 s).
6. `go build` with the UI embedded (1 s).
7. Playwright 1.64 against that binary: "108 passed" on SQLite (58 s) and on PostgreSQL (68 s), WebKit included: slice 2a's 103 and the review's 5 (`31-wip` in three projects, and *No tag* in `27-summary-edit` in two).
8. The demos: slice 1's and slice 2a's, "demo passed" on each engine (3 s each).
9. The soak, 1,000 rounds: "1000 rounds passed" on SQLite (17,830 requests, 7,631 commits, 319 requests/s; 59 s) and on PostgreSQL (17,617 requests, 7,711 commits, 422 requests/s; 45 s). Section 4 gives a full report of each engine's run at the same code.
10. The names check: in the extract, "checknames: --repo is not inside a git work tree", so check-all reports it failed and exits 1. Run by hand in the repository, as B3 did, `scripts/check-names --require-bundle` prints "skipped: list not available" and exits 3, which check-all treats as a warning: the owner waived the list on 2026-10-10.

Two earlier runs by the fixer stopped short, and each was fixed forward with a new commit. At 01c4963 the real-operations rerun failed `TestHumanConfirmsPastColumnWIP`: its human CLI session, inserted directly by a test helper, has no `session.started`, which that rerun's checks find (099e5f7 asks only an agent). At 099e5f7 every step passed until the soak on SQLite, which stopped after 22 s on a race in its own expectations, not on the server (section 4; eb8245a).

## 9. How to rerun

```sh
scripts/make-upgrade-fixture.sh                                   # remake the fixture from 4ccd427
BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -run TestUpgradeFromSlice1World ./internal/apitest
scripts/with-postgres.sh scripts/guard-check.sh ./internal/apitest
demo/slice-2a.sh --engine sqlite [--keep]
scripts/with-postgres.sh demo/slice-2a.sh --engine postgres
go run ./tools/soak -engine sqlite -rounds 1000
scripts/with-postgres.sh go run ./tools/soak -engine postgres -rounds 1000
BATON_REQUIRE_PG=1 PG_BIN=/path/to/postgresql/bin scripts/check-all.sh
```

## 10. Review

*This section is the fixer's.* An independent review of slice 2a at 7c45fcf raised seventeen findings: one blocker, ten should-fixes and six nits. The fixer, who may touch any path, fixed sixteen, four of them in a variant said below, and answered one nit by measuring it and changing the plan's wording. None was declined. Each fix has a test that fails without it, with a guard case on both engines (or in the UI's cases), and each guard case was run with its guard off before it was committed. No migration was added, so the released floor is still 01001 and an upgrade still lists 05000 to 05003.

| Finding | Severity | Disposition | What changed | Test · guard; commit |
|---|---|---|---|---|
| r-answer-500 | blocker | Fixed as asked | `entry.append` closes a question only when the answer closes it (`t.closes`); any other answer is a reply recorded with the question's state as it stands. The entry check now reads `question_state` as the question's state after the answer, so a reply to an answered question replays clean | `TestOnlyAddresseeAnswerCloses` adds the addressee's second answer, the same request again under its key (200, `replayed`, the same entry), another agent's answer, and an answer to a withdrawn question; each late answer collapses as a reply naming the closing answer · `reply_after_close`; e766541. The demo's step 7 shows it (1658926); the soak passes 1,000 rounds on each engine (section 4) |
| r-blank-handoff | should-fix | Fixed as asked | `workflow.Blank`: a text is blank when it holds only white space of any kind or characters that render as nothing (Unicode Cf such as U+200B and U+FEFF, control characters, variation selectors, default-ignorable fillers such as U+3164, and U+2800). It is used for every required text: an entry's required fields (a hand-off's `stopped_at`, an evidence key, a severity, a target), entry bodies, a decline's reason, an edge's reason, ticket text fields, `SummaryFilled`, `emptiedRequired` and `createSummaryRules`. (`strings.TrimSpace` already stripped U+00A0 and U+3000; the gaps were `given()` testing `!= ""`, and format characters) | `TestBlankEntryTextRefused` (stopped_at of a space, U+3000 or U+200B; bodies of U+200B and of U+00A0; a decline's reason of U+2060: each refused naming its field, nothing stored), `TestInvisibleTextFillsNothing` (a blank hand-off refused, the move still `handoff_required`, then made after a real one), `TestBlankText` · `visible_text`; 2c53f94 |
| r-whitespace-edit | should-fix | Fixed, in a variant | `diffSummary` counts a field as unchanged when its new text reads the same: equal once invisible characters, each line's trailing white space and the blank lines at either end are left out (`workflow.VisibleText`). `{"notes": " "}`, a trailing space or a U+200B after the status record nothing and satisfy no `requires_summary_edit`. Line breaks and the spaces inside a line still count, because markdown renders them ("- a - b" to "- a" and "- b" on two lines turns a line into a list); dropping them would lose real edits. An agent can always change a word to pass the guard, and the revision then names who did | `TestWhitespaceEditIsNoEdit` (four edits of white space answered `unchanged` at the same version; the move still `summary_edit_required`; the same words as a list are an edit and the move is made), `TestVisibleText` · `whitespace_edit`; 2c53f94 |
| r-invisible-goal | should-fix | Fixed as asked | As r-blank-handoff: a goal of U+200B, or of U+00A0 and U+3000, is no goal | `TestInvisibleTextFillsNothing` (created with such a goal, the ticket cannot enter ready; `summary.update` setting the goal to U+200B in ready is refused and the goal is kept), `TestBlankEntryTextRefused` · `visible_text`; 2c53f94 |
| r-required-confidence | should-fix | Fixed by supporting them | The summary's fields as the guard, the view's `fields_missing` and `summary.update` read them now include the tag (`status_confidence`) and the evidence (`status_evidence`, filled with one reference or more), as `workflow.Ticket.Summary`'s comment already described. `emptiedRequired` now counts every required field an edit changes and leaves blank, so in such a state the tag cannot be cleared, a new status cannot drop the tag and evidence, and the evidence cannot be emptied. A fix_call offers values the API takes (`inferred`, and one `{"url": "…"}`) | `TestRequiredTagAndEvidence` (the move refused naming both; made once the summary has them; three clearing edits refused naming the tag or evidence; a ticket already in ready flagged in the view, not blocked) · `summary_tag_fields`; 6d82ee2. The move dialog has no input for a tag or evidence, so a move refused for them shows the refusal and the user edits the summary first (section 6) |
| r-refusal-budget | should-fix | Fixed as asked | `fitRefusal` cuts `who_can` last: roles and principals from the end of the longer list, keeping one, counted under `omitted.who_can`. `entry.get` names who may make each move whole | `TestGoldenSizes2a` adds 20 granted roles of 40 characters and four open questions to a 40-character role on the edge 29 blockers already block: 2,038 bytes without the cut, 1,535 with it, in all four scripts; and the `not_author` refusal under the same grants, 1,366 bytes · `fit_who_can`; dfa9475, 01c4963 |
| r-wip-no-human-override | should-fix | Fixed; creation decided | `confirm_wip` on `ticket.transition`, from a human in a web session only (stage 7: `403 human_only` otherwise), moves past a column's WIP limit; `ticket.transitioned` records `confirmed_wip` (the column, its limit and its count). `wip_limit_reached` names humans in a web session in `who_can`, and its fix says how. The move dialog says how full the column is, lists its tickets as links, and offers *Keep it here* or *Move anyway (recorded)*. **`ticket.create` does not count against the first column**: design 4.2's column limit counts tickets moving in, and creating a ticket is no move; refusing it would turn the first column's limit into a cap on filing work. The coordinator may reverse this | `TestHumanConfirmsPastColumnWIP` (a create into a full backlog is made; an agent's `confirm_wip` is `human_only`; lead without it is refused; with it the move is made and recorded), `TestColumnWIP` (the evaluator passes a human's web session only, not an agent or a human's token) · `wip_confirm_floor`, `wip_confirm_recorded`; `e2e/31-wip.spec.ts`; 2b72fa5, 099e5f7. O4: section 6 |
| r-viewer-addressee | should-fix | Fixed as asked | A question to a handle goes only to a member who can write: a viewer or a disabled principal is `422 no_eligible_answerer` with `who_can`, as the role and `any_human` branches were. A blocked refusal's `who_can` names only people who can still write, read under the lock | `TestAddresseeMustWrite`, `TestBlockedNamesOnlyWriters` (an addressee made a viewer after being asked is not named; the asker is) · `addressee_writes`, `blocked_names_writers`; 831a766 |
| r-finding-resolves-itself | should-fix | Fixed as asked | `resolution.entry` must name an entry newer than the finding (so never the finding itself) that was not withdrawn | `TestResolutionEntryIsNewer` (itself, an older note and a withdrawn note refused, the finding still open; a newer evidence entry resolves it) · `resolve_newer`; 831a766. The move form offers only such entries (`ui_entry_move_candidates`) |
| r-correction-kills-handoff | should-fix | Fixed, by carrying it forward | A correction no longer supersedes a hand-off: the hand-off stays current for `requires_handoff` and the view's last hand-off, and `entry.get` lists the correction against it. A newer hand-off is what replaces one. Chosen over refusing the correction, since the page offers *Correct* on every entry and fixing a typo should not cost the ticket its hand-off | `TestCorrectionKeepsHandoffCurrent` (the correction supersedes nothing; the view's last hand-off is the original; a move through `requires_handoff` is made) · `correction_keeps_handoff`; 831a766 |
| r-ui-clear-tag | should-fix | Fixed as asked | `status_confidence: "none"` clears the tag and keeps the status, recorded as `set.status_confidence: null`; the editor sends it for *No tag* on a status it keeps | `summaryPatch (ui_summary_clear_tag)` · `ui_summary_clear_tag`; `e2e/27-summary-edit.spec.ts`, "No tag takes the tag off a status it keeps, with its evidence" (the save sends `none` and `[]`; the page and `summary.get` show no tag); 6d82ee2 |
| r-row-min-excerpt | nit | Answered by the plan's wording, measured | Cutting `target` and `why.by` would break the page's links from a row to the entries it names, so plan section 5 now says the excerpt takes what the fixed fields leave: at least 40 bytes where they leave room, 21 at the least | `TestRowWorstCases` builds the review's five rows: each 360 bytes, keeping its target and why, with excerpts of 21, 32, 27, 24 and 23 bytes; a current note keeps 130 · `entry_row_fit`; dfa9475, 44a40f9 |
| r-supersede-is-reasonless-decline | nit | Fixed as asked | An open finding or question is superseded only by a newer entry of its own type that was not withdrawn: a restatement. Other entries are superseded by any newer entry, as before. The soak accepts `invalid_reference` for a supersede whose newer entry another worker withdrew first | `TestSupersedeOpenNeedsSameType` · `supersede_same_type`; 831a766. The move form offers only such entries |
| r-asker-self-answers | nit | Fixed as asked | Accepting an answer its asker wrote is `422 invalid_reference` on `answer`, its fix pointing to withdrawing the question | `TestAskerCannotAcceptOwnReply` · `asker_self_answer`; 831a766. The move form leaves the asker's own replies out |
| r-not-author-before-closed | nit | Fixed as asked | Stage 7 passes a move of a closed entry to stage 10, so everyone, author or not, gets `transition_not_allowed`. The soak's closed-entry case now expects it for every caller | `TestClosedEntryMovesForNoOne` · `closed_before_author`; 831a766 |
| r-board-wip-copy | nit | Fixed as asked | The board's count says "WIP limit n: a move into a full column is refused, unless a human confirms it, on the record", and the move flow handles `wip_limit_reached` (r-wip-no-human-override). The refusal's detail now says "holds 1 ticket", not "1 tickets" | `e2e/31-wip.spec.ts` checks the dialog and the tooltip; 2b72fa5 |
| r-plan-entry-paths | nit | Fixed in the documents | Plan section 2 and the phase 1 API reference give `/v1/tickets/{key}/entries/{id}` and its `/state`; the reference gains `entry.get`; the plan gains "Changes after the independent review", which lists every contract change above | 44a40f9 |
