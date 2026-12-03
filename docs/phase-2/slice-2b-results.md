# Slice 2b results

**For the owner, first.** Slice 2b's feed, audit, upgrade, demo and soak are built and pass on both engines. An agent waiting on the feed now reads a human's answer in the event itself, byte for byte; `baton audit verify` also checks that every answer matches the event that recorded it and every decision entry the answer that wrote it. A database slice 2a's last commit wrote, with entries of every type in every state, upgrades to slice 2b in place on both engines, writes no event, keeps every chain, and reads design 8's seed authority; the first decision on it blocks a move, lead's answer is stored byte for byte, and the move is made. The new demo passes on both engines, including deadlines that fall due while the server is stopped and apply once after the restart. The soak, with racing answers, batches, supersessions and the deadline job added, passes on both engines: after ruling R59 corrected one of its own expectations, all 12 runs passed, five seeds at 1,000 rounds and one at 2,000 rounds per engine (section 12). Your demo server on port 8080 was not touched. Before its upgrade (O4), note that **its agents' machines keep their scopes and so cannot answer decisions until an admin adds a machine with the `decide` scope for each** (section 7). **The integration run passes end to end on both engines.** Its first run (section 9) stopped at one step: two decision acceptance tests' helper, B1's, inserted a session that the identity check then found had no event. That fix landed as review r-18 (c4c0ed6) and the rerun passed (section 11), as did the run after R59 (section 12).

**After the review (section 11).** An independent review raised 19 findings, one a blocker: the deadline job's default could supersede a decision a human had ratified since the request was raised. All 19 are fixed, each with a test (one part of one nit, r-13's `decision.record`, was declined then and built under R59), and the helper that stopped `scripts/check-all.sh` is fixed too: **check-all passes end to end on both engines** (section 11).

**After the confirmation (section 12).** The independent confirmation reproduced every acceptance fact on both engines, but check-all's soak failed in some runs: an agent answering a request a human had just delegated to its role was rightly told to send a `final` (`422 transition_not_allowed`), which the soak did not expect. Ruling R59 kept the server as it is and corrected the soak. It also closed two rule gaps: an amendment adding tickets to `blocks`, and `decision.record`, now name each human-backed decision in force on those tickets, as a raise does. And it committed the screenshot pass as an on-demand Playwright project, so check-all runs the same 145 browser tests per engine whatever the working tree holds. After it, the soak passed 12 runs of 12 and check-all passed end to end.

This document is builder B3's (feed, audit, upgrade, demo and integration; plan section 10). It separates what was run, with its output (section 4), from what is inferred (section 5). Run on 2026-10-11 and, after the pause at the weekly usage limit, on 2026-10-12, on one Apple laptop (arm64, macOS 26.5.2), shared with the other builders' jobs; Go 1.27.1; SQLite 3.53.4 (in the pure-Go driver); PostgreSQL 17.11 on a throwaway cluster per run (`scripts/with-postgres.sh`, durable with `fsync_writethrough`); Node.js 26.0.0, npm 11.12.1, Playwright 1.64.0; Python 3.9.6 for the never-cut model. Because the other builders were editing the shared working tree while B3 worked, B3 ran its tests in a separate worktree checked out at a commit, with only its own files copied in; every figure below names the commit it ran at. Raw outputs were kept on the machine and are not committed (B3 owns this file, not a results directory).

## 1. Acceptance checks (B3's part of plan sections 2, 3, 5, 7, 8 and 10)

| Check | Result | Evidence |
|---|---|---|
| The feed's compact `decision.answered`, `.recorded` and `.defaulted` events carry the answer as data, verbatim, without `full=true` | Pass | `TestCompactAnswerEventsVerbatim` (combining marks, CRLF, U+200B, emoji with a skin tone, quotes, markup and U+2028, through core and over HTTP), `TestAnswerAtLimitsFillsPageAlone`; guard `verbatim_feed` (7b8d85e). Through the real handlers: B1's `TestPhoneChangeUnblocksVerbatim` cites the same guard, and demo step 3 hashes the event's text and comment |
| A decision's events name it by its key (PA-D7) | Pass | `TestDecisionEventsNamedByKey`, guard `feed_decision_key` (7b8d85e); demo step 3 asserts `.object == "PA-D1"` |
| `baton audit verify` adds the two insert-only checks (E7, I13) | Pass | `TestAuditVerifyCatchesEditedAnswer` and `TestAuditVerifyCatchesEditedDecisionEntry`, guards `answer_audit` and `decision_entry_audit` (3fb6349, f9d0fb6). Both checks are in `check.Foundation()`, so every test world, the soak and the demo's `audit verify` run them on the decision package's real rows |
| The upgrade fixture comes from the pinned slice 2a commit `dbea7c1` with `git archive`, never the working tree | Pass | `scripts/make-upgrade-fixture.sh --slice 2a` (ac5e458), section 2 |
| `TestUpgradeFromSlice2aWorld` passes on SQLite and PostgreSQL | Pass | Section 4; its writes (a raise, a refused move, lead's answer, the move) ran unconditionally from c76c74c |
| The slice 1 upgrade test runs to the new head | Pass | `TestUpgradeFromSlice1World` lists every migration above 01001, 06000 to 06003 included, and passes on both engines (section 4) |
| R35: the never-cut set re-run with decisions (H4) | Pass (modelled and measured) | Modelled at 10,314 bytes against 12,288; measured by B1's `TestGoldenSizes2b` at 9,321 at most (three-byte script, 2,000 entries), the view at 10,065 of 16,384. The decisions block was over C1's 3,450-byte row: 3,926 modelled, 3,470 measured in Latin with its 10 keys listed (section 8); review r-19 raised the row to 3,950 bytes (section 11) |
| Each behaviour has a test that fails without it, with guard cases on both engines | Pass | `internal/feed`: 45 cases as expected, 8 of them new; `internal/check`: 4 new; `internal/apitest`: 22, 10 of them slice 2b's (section 4). Across the code at 074edc3: "698 cases in 22 packages; every case as expected" (section 9) |
| The soak adds raises, amends, racing answers, rival supersessions, batches, closes and the deadline job, with the round checks the plan names | Pass | 1,000 rounds on each engine (sections 4 and 9); after R59's correction of one expectation, 12 runs of 12, five seeds at 1,000 rounds and one at 2,000 per engine (section 12). With nine of ten new guards off it fails within 35 rounds, and with B1's later `authority_before_closed` off it fails at round 9 |
| `demo/slice-2b.sh` passes on both engines | Pass | All 10 steps, "demo passed" (section 3) |
| `scripts/check-all.sh` runs the new steps | Done | The 2b demo on both engines; `internal/decision` in the real-operations rerun (207f2a0); 45 minutes for its Go test steps, since `internal/ticket` under `-race` passed the default 10 (8ac4200) |
| The README says what slice 2b is | Done | 0c2559b |
| The integration run, both engines | Pass | At 074edc3 and 7989ef8 every check-all step passed on both engines except the real-operations rerun, where two decision acceptance tests failed on their human CLI helper (section 9). That fix landed as review r-18 (c4c0ed6), and the rerun passed: check-all passed end to end at cf905fb (section 11) and again after R59 (section 12) |
| The names check | **Waived by the owner** | As for slices 1 and 2a |

## 2. The upgrade from slice 2a

**The fixture.** `internal/apitest/testdata/slice2a-world.json` is a database written by slice 2a's last commit, dbea7c1. `scripts/make-upgrade-fixture.sh --slice 2a` extracts that commit with `git archive`, runs its own `demo/slice-2a.sh --engine sqlite --keep` (all 9 steps, then PA-9's 200 entries), and then, against the same server and with that commit's own command line and API, adds: dev-1 by invitation; a personal token of lead's and the CLI session it starts; 26 Project A tickets (PA-10 to PA-35) through every state of the Basic workflow, the agents impl-1 (box-a) and rev-1 (box-c) making the agents' moves and lead the human-only ones, with the 2a guards met (a goal before ready, an agent's summary edit into review); a move past an open blocker finding, refused until rev-1 resolves it; on one ticket, entries of every type in every state: notes current, withdrawn, superseded and corrected; statuses and evidence superseded; evidence withdrawn; two hand-offs; questions open, answered by a role's holder, answered for `any_human` and then replied to late, withdrawn, superseded by a newer one, and a reply the asker accepted; on another, findings open, resolved by a revision, a web address and an entry, declined by their author and by a human, withdrawn and superseded; summary edits with a `verified` tag, evidence and markdown notes, then the tag cleared; the in-progress column filled to its WIP limit, an agent's move into it refused and lead's made with `confirm_wip`; BASIC's 8 tickets by lead, each with a note; label, priority, assignee and title changes; and refusals, which write nothing (a stale update, a human-only field, a move no edge allows, a move into ready without a goal, a `decision` entry). It then stops the server, checks the database is at migration 05003, and dumps every table.

Its contents: 47 tickets (PA: 7 backlog, 8 ready, 7 in progress, 5 in review, 4 awaiting approval, 2 approved, 4 done, 2 won't fix; BASIC: 2, 2, 1, 1, 0, 0, 1, 1), 486 events, 256 entries (answer 7; correction 21; evidence 6 current, 39 superseded, 1 withdrawn; finding 22 open, 5 resolved, 2 declined, 1 withdrawn, 1 superseded; hand-off 3 current, 21 superseded; note 53 current, 21 superseded, 1 withdrawn; question 2 open, 4 answered, 1 superseded, 1 withdrawn; status 3 current, 41 superseded), 47 summaries, 13 credentials, 6 sessions, 305 idempotency records, and one `ticket.transitioned` recording `confirmed_wip`. The script still refuses to write a fixture naming a local path, this host, its user or an email address. `--slice 1`, the default, is unchanged: run to a scratch file it produced the same table counts as the committed slice 1 fixture.

**The test.** `TestUpgradeFromSlice2aWorld` migrates a fresh database to 05003 with the migration files, inserts every row with parameters (an entry's `superseded_by`, which names a newer entry, is set once every entry is in, since PostgreSQL checks the foreign key per statement), and checks that `baton migrate --plan` lists every migration above 05003, 06000 to 06003 first. It then migrates, serves the app with a fake clock after the fixture's last write, and checks:

- no event is written by the migrations or the start (486 before and after; each workspace's head and hash unchanged); every chain verifies and every check the app registers passes, the entries' and the new decision, wait and insert-only checks included;
- the decision, answer and wait tables are empty; every workspace numbers its decisions from 1; all 256 entries are byte-identical to the fixture's (body, fields, state) and none names a decision or an answer; 06003's insert-only triggers exist (2 on SQLite, 3 on PostgreSQL);
- every machine and credential keeps the scopes slice 2a stored, none gaining `decide` (ruling 5);
- R36: PA's and BASIC's stored configs name no `decision_kinds`, `raise_rules` or `answers_need_web` and read design 8's seed, through the stored config and through `config.get`;
- then impl-1 (given a new machine through the real operations) raises a request with no kind to lead, blocking an upgraded ticket in review: it is PA-D1, stored as the seed's `agent_default_kind`, `scope`, human-only, and its first event's `prev_hash` is slice 2a's head hash; impl-1's move out of review is refused `409 blocked` naming PA-D1; lead answers `change` on the web with words holding a combining mark, CRLF, U+200B and an emoji, which the answer row and the ticket's decision entry hold byte for byte; the move is made; every chain still verifies and every check passes.

**Its guard cases** (`internal/apitest/testdata/guardcases.txt`, both engines): `authority_defaults` ("BASIC's stored config reads the decision kinds [], want design 8's seed"), `answer_triggers` ("the upgraded database has 0 of decision_answer's 2 insert-only triggers"; 3 on PostgreSQL), `no_open_waits` (the move past the open request is applied), `answer_closes_waits` (after lead's answer the ticket is still blocked) and `decision_entry_verbatim` (the stored text reads "Keep é" composed: a normaliser's rewrite). A `raise_rules` case was tried and dropped: the test still passes with it off, since a request with no kind does not go through the raise rules' check.

**What this proves for your demo (O4), and what it does not.** It proves on both engines that a populated slice 2a database migrates with no event and no rewritten row, keeps every chain and check, and works with slice 2b's operations, from data slice 2a's own code wrote. It does not touch your data: the fixture is not your database, and your server on 8080 was not stopped, backed up or migrated. `baton migrate --plan` on it should list 06000 to 06003.

## 3. The demo

`demo/slice-2b.sh [--engine sqlite|postgres] [--keep]` (ea2b1bc) is set up as slice 2a's, with the agents' machines enrolled with `read`, `write` and `decide`. Each step asserts its facts with `jq` and prints one line. The output on PostgreSQL at 405c4ca (SQLite's is the same; the integration run's are in section 9):

```
[setup] baton serve --demo on postgres; lead set up; impl-1 on box-a (implementer) and rev-1 on box-c (reviewer) enrolled with read, write and decide, in session; PA-7 to PA-10 in ready
[1] impl-1 raised PA-D1 (scope, to role:owner) blocking PA-7; its move to in-progress: 409 blocked, naming PA-D1, owed by lead
[2] rev-1's answers to PA-D1 and to PA-D2 (technical, to lead): 403 human_only_decision naming lead, twice; PA-D2's apply_default stored as escalate; impl-1's decision entry: reserved_entry_type; its decision.record: 403 human_only
[3] lead answered PA-D1 (change, with a comment) on the web; impl-1's long-poll on decision.* returned within 0.01 s of the reply, text and comment hashing as sent (sha256 659e02edd291…, 0e761063597c…); the entry on PA-7 matches; PA-7 moved
[4] impl-1 asked role:reviewer PA-D3 (technical, ratification asked); impl-1's own answer: 403 self_answer; rev-1's answer unblocked PA-8, which moved; lead ratified it
[5] lead delegated PA-D4 to role:reviewer; rev-1's final without reasoning: 422 reasoning_required; with reasoning and evidence: a resolved delegation; lead overrode it
[6] PA-D5 supersedes PA-D1 (stored as reversal) and lead answered it: PA-D1 superseded, its entry on PA-7 collapsed; the rival successor PA-D6: 409 supersession_conflict naming PA-D5
[7] a drill kind (2 s min_deadline); PA-D7 (apply_default, to role:reviewer) and PA-D8 (to lead, stored as escalate) fell due while the server was stopped; after the restart PA-D7 was defaulted once, by the system, with no words, and PA-D8 escalated, still blocking PA-10
[8] lead's batch of three: 200, with PA-D9 201, PA-D10 409 version_conflict (amended since read) and PA-D11 422 redaction_lint storing nothing; lead's edited words for PA-D11 stored byte for byte
[9] reclassifying PA-D3, human-backed once ratified: 422 transition_not_allowed; lead reclassified PA-D7 (defaulted) to scope: successor PA-D12 in lead's name, blocking PA-9 again; queues: lead 5, rev-1 0 (no human-only request); q=gift card finds PA-D1's words verbatim, superseded by PA-D5
[10] PA-10 closed: PA-D13 and PA-D8, which blocked only it, are moot; PA-7's view=current is 1692 bytes; the server exited 0 on SIGTERM
[10] baton audit verify: every chain verifies (instance 17, BASIC 2, PA 80 events), and 10 answers and their entries match their events
demo passed
```

After that run step 9 also raises a technical request to role:reviewer and asserts that rev-1's queue holds it and none of the human-only ones (the line then reads "rev-1 1 (PA-D13, to role:reviewer; no human-only request)", and the later keys move up by one).

**Where the demo departs from the plan's table.** The decision numbers differ from the table's (the rival successor of step 6 takes PA-D6, so the drill requests are PA-D7 and PA-D8): each line names the keys it made. Step 9 cannot reclassify PA-D3 as the table says: lead ratified it in step 4, which makes it human-backed (appendix A6: "answered, recorded, overridden or ratified by a human in a web session"), and a human-backed decision "cannot be reclassified, only reversed". The demo shows that refusal and reclassifies the defaulted drill request instead, which A6 allows ("for one whose effective answer came from an agent, a personal token or a default"); its successor blocks PA-9 again, as the table's successor blocked PA-8.

`--keep` then raises 30 more decisions of every kind and urgency, the first with every field at its limit (a 300-character question, six options with 80-character labels, 300-character explanations and 200-character trade-offs, 4,096 bytes of context, 10 evidence addresses); B3's run printed "30 more decisions raised, of every kind and urgency, one at every limit; lead's queue holds 29" and left the server running until stopped.

## 4. Verified by running

Each line is a command run here on 2026-10-11, with what it printed.

- **The fixture**, `scripts/make-upgrade-fixture.sh --slice 2a` (about 22 s): "[extract] extracted dbea7c1 (dbea7c1c802e) with git archive", "[slice 2a demo] the slice 2a demo passed, all 9 steps, and PA-9's 200 entries", "[tickets] Project A: 26 more tickets, PA-10 to PA-35, through every state; a move past an open blocker refused", "[entries] entries on PA-18 (…) and PA-20 (…)", "[wip] the in-progress column filled; impl-1's move of PA-39 refused (wip_limit_reached); lead's, confirmed, made", "[basic] BASIC: 8 tickets by lead, each with a note", "[dump] wrote …/slice2a-world.json: credential 13, credential_use 12, entry 256, event 486, idempotency 305, instance 1, machine 2, membership 5, principal 4, security_event 2, session 6, session_seen 5, summary 47, ticket 47, ticket_assignee 3, ticket_label 25, workspace 2". Its first run stopped on its own mistake (an agent's second summary edit into review repeated the first's words, which is no edit, so the move was refused `summary_edit_required`); each edit's words now differ. `--slice 1 --out` a scratch file: the same counts as the committed slice 1 fixture (credential 17, event 219, ticket 47, …).
- **The upgrade tests**, at 0c2559b: `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 ./internal/feed ./internal/check ./internal/cli ./internal/apitest ./internal/decision`: "ok baton/internal/feed 39.9s", "ok baton/internal/check 28.7s", "ok baton/internal/cli 11.3s", "ok baton/internal/apitest 24.4s", "ok baton/internal/decision 45.1s". Before B1's operations existed (ac5e458) the migration facts already passed on both engines, the writes waiting behind a `Built` check that c76c74c removed.
- **The guard cases**, `scripts/with-postgres.sh scripts/guard-check.sh` per package, every test passing first with no PostgreSQL subtest skipped: `./internal/feed` at 7b8d85e, "45 cases in 1 packages; every case as expected", the new ones failing first with "a compact decision.answered event's data is <nil> <nil>: the answer is not in it", "event 1 (decision.raised) names decision "d_01M4…", want PA-D1", "decision.answered at the limits did not come whole (0 bytes of data)" and, with `page_bytes` off, "page 0 holds 4 events in 51407 bytes, over 16384"; `./internal/check` and `./internal/feed` at f9d0fb6, "49 cases in 2 packages; every case as expected", the check cases failing first with "the check did not catch da_9: its text differs: <nil>" and "the check did not catch e_9: its text differs: <nil>"; `./internal/apitest` at 405c4ca with c76c74c's test, every slice 2b case and slice 1's 8 as expected (the run's only mismatches were the dropped `raise_rules` cases, section 2). The integration run's guard check repeats every package's cases (section 9).
- **The demo**, at 405c4ca with ea2b1bc's script: `demo/slice-2b.sh --engine sqlite` and `scripts/with-postgres.sh demo/slice-2b.sh --engine postgres`: "demo passed" on each (section 3); `--keep` on SQLite: "demo passed", the 30 decisions, the URL, handle and password; stopped with SIGTERM. The owner's server on 8080 still answered `/readyz` 200 afterwards; no B3 run used port 8080 or 8765.
- **The soak** (`go run ./tools/soak -engine … -rounds 1000 -out …`), the server's code at 405c4ca and the soak's at the commit named, each run sharing the laptop with the other builders' jobs:

| | SQLite (seed 1, soak f975a8c) | SQLite (seed 2, soak aad08e2) | PostgreSQL (seed 1, soak aad08e2) |
|---|---|---|---|
| Rounds; result | 1,000; pass | 1,000; pass | 1,000; pass |
| Wall time | 77.3 s | 75.9 s | 56.6 s |
| Requests; commits | 18,047; 7,453 | 18,046; 7,377 | 17,882; 7,419 |
| Throughput over operation time | 249 requests/s; 103 commits/s | 256 requests/s; 105 commits/s | 346 requests/s; 144 commits/s |
| Lock wait p50 / p90 / p99 / max (ms) | 25.9 / 55.4 / 170.6 / 495.5 | 26.0 / 57.6 / 103.4 / 401.8 | 13.9 / 35.9 / 78.6 / 484.9 |
| Busy before the budget; internal errors; undeclared codes; commits of unknown outcome | 0; 0; 0; 0 | 0; 0; 0; 0 | 0; 0; 0; 0 |
| Invariant violations; unexpected answers | 0; 0 | 0; 0 | 0; 0 |
| decision.raised; .answered; .defaulted; .escalated; .moot; .superseded; .overridden | 399; 351; 40; 49; 24; 38; 8 | 387; 346; 51; 51; 15; 39; 12 | 387; 371; 33; 41; 17; 35; 7 |
| wait.added; .satisfied; .cancelled | 73; 46; 27 | 46; 30; 15 | 57; 38; 18 |

  The seed-1 SQLite run's case counts: agents' answers 60 accepted, 12 finals accepted, 305 `human_only_decision`, 101 `self_answer`, 76 `not_addressee`, 221 `decision_closed`; humans' 47 option, 54 change, 45 other, 26 delegate and 7 override answers accepted, 20 `human_only_decision`; 59 batches with a result per item, 13 of them sent again with every applied item replayed; 391 raises, 81 `supersedes_or_unrelated_required`, 78 `ticket_closed`; 37 amends and 60 `not_raiser`; 87 agents' queues read; 25 moves of a decision entry refused `reserved_entry_type`. The soak was fixed four times on the way, each on its own expectations, not the server: an agent's queue lists a human-only request delegated for it to finalise; a delegate's final on a human-only kind is accepted (and the round check now says so); a replayed batch item answers 200; and an agent's answer to a request that supersedes a decision a human answered after the raise meets the reversal check made again at answer time (aad08e2, from the PostgreSQL run's round 401). A fifth, under ruling R59, accepts the `final` the server asks of an agent holding the role a request was just delegated to (section 12).
- **The soak bites.** Built with the `guardtest` tag (the server's code at 405c4ca, the soak's at aad08e2), 300-round SQLite runs with each guard off:

| Guard off | Round | First failure |
|---|---|---|
| `effective_authority` | 18 | an agent's answer to a human-only request is not refused `human_only_decision` (it got `not_addressee`) |
| `addressee_human_only` | 18 | the same, for a request made human-only by its addressee |
| `self_answer` | 14 | an agent's answer to its principal's own request is not refused `self_answer` |
| `close_cancels_waits` | 33 | "open waits on a done or closed ticket (I17): 1" |
| `answer_closes_waits` | 13 | "open decision waits on a decision that no longer waits: 1" |
| `no_open_waits` | 20 | a move ready to in-progress applied though the ticket as read is blocked, and no change since explains it |
| `decision_entry_verbatim` | 35 | "decision entries against their answers: … its text differs from its answer" |
| `escalate_not_default` | 13 | "defaults applied before their deadline, or to a request only humans may answer: 1" |
| `default_system` | 14 | "defaults not by the system, or with words: 1" |
| `authority_before_closed` (B1's, fc554eb; the soak at 842a94b, 400 rounds) | 9 | "decision.answer by impl-1: decision_closed, not the answer this case calls for ([self_answer])" |
| `supersede_once` | — | 300 rounds pass: rival supersessions answered at the same moment are rare in the soak, and the unique index (E6) backs the guard; B1's `TestTwoAnswersOneSupersedes` races them directly |

## 5. Inferred, not verified

- **That your demo's database upgrades as the fixture does.** Both were written by slice 2a's code (yours was upgraded from slice 1 to 2a, which the slice 1 fixture's test also covers to the new head); your data was not read or touched (O4 is the coordinator's step).
- **The never-cut set at every field's limit at once (R35)** (section 8). The model sets every field at its limit; the measured run sets the fields `TestGoldenSizes2b` sets, so the two bracket the real bound rather than prove it for every combination.
- **That the deadline job behaves the same on a real clock as on the soak's fake one.** The demo's step 7 runs it on the real clock across a restart; the soak's runs it as the fake clock jumps.
- Durations and throughput come from one laptop shared with two other builders' jobs.

## 6. Findings for the other builders and the coordinator

| Finding | Where | Evidence | Suggested |
|---|---|---|---|
| **`scripts/check-all.sh` stops at its real-operations rerun (step 2b).** With `BATON_APITEST_REAL=1`, `TestAgentAsksAgentHumanRatifies` (A2) and `TestAgentCannotRecordOwnerDecision` (S5) fail on both engines with `check "a session without its session.started": 1 found`. Their `humanCLI` helper inserts the human CLI session's credential and session rows directly, so the real world's identity check finds a session with no event; both pass without the variable. `internal/entry`'s identical helper passes only because its one test that uses it never calls `Check` | B1 (`internal/decision/helpers_test.go`) | `BATON_APITEST_REAL=1 go test -run 'TestAgentAsksAgentHumanRatifies\|TestAgentCannotRecordOwnerDecision' ./internal/decision` at 7811902: both fail at `acceptance_test.go:186` and `:304`; without the variable, `ok`. The same failure stopped B3's check-all on 11 October | When `w.Real()`, start the session as the CLI does (`token.create` on lead's web session, then `session.start` with the personal token), or skip `Check` there, as the entry test does. **Fixed** in c4c0ed6 (review r-18), the rerun passing (section 11) |
| An agent the authority refuses gets `409 decision_closed` (with the answer) before `403 human_only_decision` or `self_answer` when the request is already closed. Design 1.1 orders authority before the version stage, and plan section 4 sends those three refusals to the security-event stream, which then misses these attempts | B1 (`internal/decision`) | 136 of the seed-1 soak's agents' refused answers; the soak counts them under "decision_closed before the authority's refusal" and accepts them only for a request closed before or after the call | Check the authority before the closed state, or decide that `decision_closed` is right there and say so in A6. **Fixed** by B1 in fc554eb (guard `authority_before_closed`). The soak now refuses `decision_closed` there (842a94b): 400 SQLite rounds passed, 51 of them such answers, all refused by the authority; with the guard off it fails at round 9 ("decision_closed, not the answer this case calls for ([self_answer])") |
| A `human_only_decision` detail reads "PA-D3 is a 'drill' decision, addressed to lead,; in PA only any human member may answer it." (",;") | B1 | The soak's first PostgreSQL failure log | Drop the stray comma. **Fixed** by B1 in fc554eb |
| C1's row for decisions in force (3,450 bytes) predates 2b's fields: with kind, state, urgency, addressee, the option's label and `via_token`, the block models at 3,926 bytes, and measures 3,470 in Latin once the ticket lists the 10 keys the block allows. `TestGoldenSizes2b` asserts the row only with 3 keys listed, so it passes | The appendix (C1); B1 (`internal/decision/size_test.go`) | Section 8: a scratch copy of the test with 15 decisions in force fails its own assertion at 3,470 bytes | Update C1's row (the 12 KB and 16 KB bounds still hold), and have the test fill the 10 keys before it asserts. **Fixed** in e0eb2e9 (review r-19): the row is 3,950 bytes |
| Plan section 8's step 9 reclassifies PA-D3 after step 4 ratified it, which A6 forbids | The plan | Section 3 | Fix the table, as the demo does |

## 7. Open points

| Point | Where | What is needed |
|---|---|---|
| ~~check-all exits 1 at its real-operations rerun~~ **Resolved** in c4c0ed6 (review r-18): check-all passes end to end | — | Section 11 |
| ~~C1's 3,450-byte row for decisions in force is exceeded at the limits~~ **Resolved** in e0eb2e9 (review r-19): the row is 3,950 bytes and the golden test asserts it with the 10 keys listed | — | Section 11 |
| ~~`decision.amend` adding tickets to `blocks` does not apply `decision.raise`'s `supersedes_or_unrelated_required` rule~~ **Resolved** in a979749 (R59) | — | Section 12 |
| ~~`decision.record` cannot name every human-backed decision on its tickets: it has no `unrelated_to`~~ **Resolved** in d4bd7f4 (R59): it takes `unrelated_to` | — | Section 12 |
| R50 (`others_may_answer`, the owner's answer to O6) is not in this build | B1, in the follow-up R50 names | Nothing in B3's part now: R50 reads an absent setting as `true`, and no upgraded workspace stores one |
| **Your demo's agents cannot answer decisions after the upgrade.** Their machines keep `read` and `write`; `decide` is a new scope that `write` does not imply (ruling 5), and no operation changes a machine's scopes, so an admin adds a machine with `decide` for each agent, the agent enrols it, and the admin revokes the old one | The coordinator, at O4 | The re-enrolment, or a `machine.update` of scopes if wanted |
| Once your demo is upgraded, the released migrations are 06000 to 06003 | B1 (`internal/store/migrations`), B3 (`upgrade_test.go`) | Raise `lastReleased` to 6003 and pin 06000 to 06003 by hash; the slice 2a fixture's test lists every migration above 05003 and keeps working |
| The upgrade test's guard cases live in `internal/apitest/testdata/guardcases.txt`, beside the package's own file, which B1 owns | B3, B1 | As in slice 2a: move them if one file per package is preferred |
| The names check against the owner's list | — | Waived by the owner (2026-10-10) |
| Raw outputs (the check-all log, the soak reports) are not committed | B3, the coordinator | As in slice 2a |

## 8. R35: the never-cut set at the slice 2b limits

**Modelled.** Appendix H4's script, adapted to slice 2a's view (its results, section 7) and now to slice 2b's: the decisions block (plan section 5; C1) at its limits, with the contract's field names (`api.CurrentDecisions`, `api.DecisionBrief`, `api.DecisionAnswerBrief`): 3 decisions with text (a 40-character kind, the state, the question cut to 160 characters, the urgency, a `role:` addressee of 45 characters, the option's 8-character key and 80-character label, the answer's text and comment cut to 200 each, the answerer, the date, `via_token`, `supersedes`), then 10 more keys and two counts. The decision package's view names the answerer by handle, kind, credential, host label and session (`internal/decision/current.go`), the "compact by" rows. Compact JSON, every object marked `truncated`, Latin at the limits:

```
Header and summary (3 URLs, cut)    2,825
Last hand-off                       1,776
Flags                               1,520
Activity counts                       267
Decisions (3 in force)              4,328   (the answerer's whole identity)
Decisions (3 open)                  1,556
One decision in force               1,349
One open request                      425
Total of parts                     10,716
As one object                      10,712
Decisions bound (C1)                3,450
Bound (C1, never-cut)              12,288
View budget (C2)                   16,384
Decisions (3 in force, compact by)  3,926
Total, compact by                  10,314
```

The never-cut set stays within 12 KB: 10,314 bytes with the answerer as the view gives it, 10,716 with its whole identity. The decisions block alone outgrows C1's 3,450-byte row by 476 bytes, because 2b's brief adds the kind, state, urgency, addressee, the option's label and `via_token` to H4's shape (section 6). Activity counts gain the `overridden` and `reclassified` reasons.

**Measured, on 12 October.** B1's `TestGoldenSizes2b` builds the real view at the write limits (a 40-character kind and role addressee, 80-character option labels, the answer's text and comment at 4,096 bytes, 40-character handles and host labels). Run at 7811902 on SQLite with `-v`, it logged, for the ticket with three decisions in force (and 2,000 entries in the three-byte script):

| Text | `view=current` | Never-cut | Decisions block | Block shape |
|---|---|---|---|---|
| Latin | 5,044 | 4,303 | 3,347 | 3 with text, 3 more, 1 superseded |
| Three-byte | 10,065 | 9,321 | 7,367 | the same |
| Quote-heavy | 8,515 | 7,774 | 6,128 | the same |
| Control (six-byte escape) | 5,638 | 4,880 | 3,911 | the same |

Every view is within 16 KB and every never-cut set within 12 KB, as R35 needs. The test's Latin block, 3,347 bytes, is within C1's row only because the ticket lists 3 more keys, not the 10 the block allows. In a scratch copy of the test (not committed) that answers 15 decisions in force on the ticket instead of 4, and skips the 2,000 entries, the block listed 3 with text, 10 more keys and a count of 4, and the test's own assertion failed: "the decisions block is 3470 bytes; C1 bounds it at 3,450". The view was then 5,169 bytes and its never-cut set 4,428 in Latin, and 10,182 and 9,440 in the three-byte script, so both of R35's bounds still hold. The model's 3,926 bytes is the block with every field at its limit and the longest key the plan allows; the measured 3,470 is the block the decision package builds at the test's limits. Both are over C1's 3,450-byte row (section 6), which review r-19 raised to 3,950 bytes (section 11).

<details>
<summary>The script (Python 3, standard library only)</summary>

```python
# Baton slice 2b: the current-state view's never-cut set at the slice 2b write
# limits (ruling R35), after appendix H4's script and slice 2a's. Every text
# value is at its limit (Latin, 1 byte a character); every object carries
# "truncated": true. Compact JSON.
# What changed from 2a: the decisions block (slice 2b plan, section 5; C1):
# open requests blocking the ticket, then those in force, at most 3 with
# text (question cut to 160 characters; the option's key and label; the
# answer's text and comment cut to 200 each, never reworded; the answerer;
# the date; supersedes), then up to 10 more as keys, a count of the rest,
# and a count of superseded decisions. Field names are the contract's
# (api.CurrentDecisions, api.DecisionBrief, api.DecisionAnswerBrief).
import json
def t(n): return "x" * n
ID = "e_" + "0" * 26
TS = 1791715443733                           # a time, in UTC milliseconds as the API sends it
H = t(40)
TK = "ABCDEFGHIJ-999999"
DK = "ABCDEFGHIJ-D99999"                     # H4's longest decision key
CUT = {"truncated": True}
def size(o): return len(json.dumps(o, separators=(",", ":"), ensure_ascii=False).encode())
URL = "https://" + t(1000 - 8)
CUT_URL = URL[:100]
actor = {"principal": "p_" + "0" * 26, "handle": H, "kind": "agent", "credential": "session_token",
         "role": H, "machine": "m_" + "0" * 26, "host_label": H, "session": "s_" + "0" * 26}
edited = {"at": TS, "seq": 999999999, "by": actor}

def header_summary(evidence):
    return {
      "ticket": {"key": TK, "title": t(200), "state": H, "type": H, "priority": H, "version": 999999, **CUT},
      "summary": {"goal": t(300), "status": t(600), "status_confidence": "verified",
                  "status_evidence": evidence, "next_step": t(300), "notes": t(200),
                  "version": 999999, "edited": edited, **CUT}}

answer = {"kind": "override", "option": t(8), "label": t(80), "text": t(200), "comment": t(200),
          "by": actor, "at": TS, "via_token": True, **CUT}
in_force = {"key": DK, "kind": H, "state": "answered", "question": t(160), "urgency": "urgent",
            "addressee": "role:" + H, "answer": answer, "supersedes": DK, **CUT}
open_req = {"key": DK, "kind": H, "state": "delegated", "question": t(160), "urgency": "urgent",
            "deadline": TS, "addressee": "role:" + H, "supersedes": DK, **CUT}
def decisions(rows):
    return {"decisions": {"decisions": rows, "more": [DK] * 10, "more_count": 999999, "superseded": 999999}}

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
                                          "answered", "reply", "before_handoff", "aged", "overridden", "reclassified"]}}},
  "Decisions (3 in force)": decisions([in_force] * 3),
}
alt = {
  "Decisions (3 open)": decisions([open_req] * 3),
  "One decision in force": in_force,
  "One open request": open_req,
}
total = 0
for name, p in {**parts, **alt}.items():
    print(f"{name:34s} {size(p):6,d}")
for p in parts.values():
    total += size(p)
whole = {k: v for p in parts.values() for k, v in p.items()}
print(f"{'Total of parts':34s} {total:6,d}")
print(f"{'As one object':34s} {size(whole):6,d}")
print(f"{'Decisions bound (C1)':34s} {3450:6,d}")
print(f"{'Bound (C1, never-cut)':34s} {12*1024:6,d}")
print(f"{'View budget (C2)':34s} {16*1024:6,d}")

# The same block with the answerer as the feed's compact actor (handle,
# kind, credential, host label, session), as C1's measurement assumed
# (principal, kind, machine, session), rather than the whole identity.
compact = {"handle": H, "kind": "agent", "credential": "session_token", "host_label": H, "session": "s_" + "0" * 26}
in_force_c = dict(in_force, answer=dict(answer, by=compact))
print(f"{'Decisions (3 in force, compact by)':34s} {size(decisions([in_force_c] * 3)):6,d}")
print(f"{'Total, compact by':34s} {total - size(parts['Decisions (3 in force)']) + size(decisions([in_force_c] * 3)):6,d}")
```

</details>

**On screen.** The decisions block's C4 budget (19 lines, the left column 32.5 of 36) is B2's to measure in `e2e/36-decision-ticket` (S8, the block at its cap).

## 9. The integration run

Run on 12 October, after the pause at the weekly usage limit, in B3's own worktree checked out at a commit (never the shared working tree), with B1 and B2 still building on the same laptop. Every PostgreSQL step ran on a throwaway 17.11 cluster through `scripts/with-postgres.sh`, with `BATON_REQUIRE_PG=1`, so a skipped PostgreSQL subtest would have failed. `scripts/check-all.sh` stops at its first failure, so once it stopped, B3 ran each of its steps on its own, with the same commands, through a scratch runner that keeps going (not committed). No step used port 8080 or 8765. After the run, the owner's server on 8080 was the same process, started on 11 October, and still answered `/readyz` with 200.

**check-all at 7811902** (the head at the resume). Step 1 passed. Step 2, `go test -race` on both engines, failed after 638 s: `internal/ticket` hit `go test`'s default limit, "panic: test timed out after 10m0s", 1 s into `TestSummaryCannotEmptyGoal/postgres`; every other package passed. This was not a hang. The package took 569 s on 11 October and 678 s at 074edc3, with other builds sharing the laptop. check-all now gives its Go test steps 45 minutes (8ac4200). `scripts/check-all.sh --quick` at 920dbf5, which runs that change's SQLite step, exited 0 in 140 s: gofmt and vet, `go test` on SQLite (93 s), API drift and the UI steps.

**Every step at 074edc3.** This head has B1's fixes (fc554eb, 69f0122, 074edc3), B2's screenshot-pass fixes (eebe06c), the soak's tighter check (842a94b) and the time-out (8ac4200):

| Step | Result | Output |
|---|---|---|
| 1. gofmt and go vet | Pass | 2 s |
| 2a. `go test -race`, both engines | Pass | 708 s, every package `ok`: `internal/decision` 448 s, `internal/ticket` 678 s (over the old 10-minute limit), `internal/apitest` 129 s (both upgrade tests), `internal/feed` 180 s, `internal/check` 129 s |
| 2b. The API suite on the real operations (`BATON_APITEST_REAL=1`), both engines | **Fail** | `internal/decision` (271 s): `TestAgentAsksAgentHumanRatifies` and `TestAgentCannotRecordOwnerDecision`, `check "a session without its session.started": 1 found` (`acceptance_test.go:186`, `:315`), on each engine. The other 8 packages `ok`. See section 6, first row; fixed by review r-18, after which this step passed (section 11) |
| 3. Guard check, both engines | Pass | "698 cases in 22 packages; every case as expected" (1,240 s). Four cases are marked ok\*, meaning they failed first on a 500 or a panic. Two are slice 1's known cases (`read_detach` on SQLite, `text_validation` on PostgreSQL; slice 1's results, section 5). Two are new: `supersede_once` on each engine. A fifth, `read_detach` on PostgreSQL, slice 2a's known variant (slice 2a's results, section 8), fails first on a 500 in some runs, as at the confirmation (section 12); it did not in this one. With that guard off, the losing successor's answer meets E6's unique index and gets `500 internal` instead of `409 supersession_conflict`, so the index is the backstop the plan names |
| 4. API drift | Pass | 4 s |
| 5. UI: `npm ci`, type-check, unit tests, build, UI guard cases | Pass | 22 test files, 180 tests; "guard-check: 57 cases as expected" |
| 6. baton with the UI | Pass | |
| 7. Playwright, SQLite then PostgreSQL | Pass | 133 passed (1.4 min); 133 passed (1.5 min) |
| 8. The demos, each engine | Pass | slices 1, 2a and 2b, "demo passed" six times. Slice 2b's lines on PostgreSQL are section 3's in the later form that section 3 describes: step 9 reads "rev-1 1 (PA-D13, to role:reviewer; no human-only request)", step 10 moots PA-D14 and PA-D8, and PA has 81 events |
| 9. The soak, 1,000 rounds per engine | Pass | the table below |
| 10. Names check | Skipped | exit 3, "skipped: list not available". The check is waived by the owner, and check-all counts this as a warning unless `BATON_REQUIRE_NAMES=1` |

| Soak at 074edc3 (seed 1) | SQLite 3.53.4 | PostgreSQL 17.11 |
|---|---|---|
| Rounds; result; wall time | 1,000; pass; 54 s | 1,000; pass; 54 s |
| Requests; commits | 18,002; 7,420 | 17,897; 7,560 |
| Throughput over operation time | 352 requests/s; 145 commits/s | 356 requests/s; 150 commits/s |
| Lock wait p50 / p90 / p99 / max (ms) | 21.0 / 41.2 / 63.3 / 491.8 | 13.4 / 32.5 / 49.0 / 498.7 |
| Busy before the budget; internal errors; undeclared codes; commits of unknown outcome | 0; 0; 0; 0 | 0; 0; 0; 0 |
| Invariant violations; unexpected answers | 0; 0 | 0; 0 |
| decision.raised; .answered; .defaulted; .escalated; .moot; .superseded; .overridden | 383; 342; 40; 47; 18; 38; 3 | 386; 366; 32; 53; 24; 36; 5 |
| wait.added; .satisfied; .cancelled | 63; 42; 20 | 59; 34; 25 |
| Agents the authority refuses, on a request read closed: refused `human_only_decision`; `self_answer` (never `decision_closed`) | 75; 57 | 121; 51 |

**At 7989ef8**, which only adds B2's WebKit runs of specs 34 to 39 (the specs and their fixtures), B3 ran steps 4 to 7 again. API drift passed. The UI step passed with 180 tests and 57 guard cases. Playwright had **143 passed** on SQLite (1.5 min) and **143 passed** on PostgreSQL (1.7 min). Steps 1 to 3 and 8 to 10 are unchanged from 074edc3, since no Go code, demo or soak changed.

**The fix for step 2b, tried in scratch.** In a scratch worktree at 7989ef8 (not committed: the file is B1's), `humanCLI` was changed to start the session through the operations when `w.Real()`. Lead's web session calls `token.create` with the scopes `read`, `write` and `decide` on PA and PB, and the personal token then calls `session.start` from the helper's address. With that change, `BATON_APITEST_REAL=1` on both engines passed the two tests and then the whole `internal/decision` package (`ok`, 52 s). The change, at the top of `humanCLI` in `internal/decision/helpers_test.go`:

```go
func (w *world) humanCLI(handle string) *apitest.Client {
	w.t.Helper()
	if w.Real() && handle == apitest.LeadHandle {
		// Through the operations, as the CLI starts it.
		const addr = "10.200.0.10"
		var tok api.TokenCreateOut
		w.lead.Call("token.create", nil, body{"label": "cli", "workspaces": []string{"PA", "PB"}, "scopes": []string{"read", "write", "decide"},
			"expires_in_days": 365}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &tok)
		var s api.SessionStartOut
		w.Token(tok.PersonalToken).From(addr).Call("session.start", nil, body{"acting_roles": map[string]string{"PA": "owner"},
			"install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "host_label": "box-d", "client_version": "1.0.0"}).
			WantStatus(w.t, http.StatusCreated).JSON(w.t, &s)
		c := w.Token(s.SessionToken).From(addr)
		c.Handle, c.Kind, c.SessionID = handle, "human", s.Session.ID
		c.CredentialID = w.text("SELECT credential_id FROM session WHERE id = ?", s.Session.ID)
		return c
	}
	// … the inserted world's rows, unchanged …
```

Both callers pass `"lead"`. A helper for any handle would need that human's own web session to call `token.create`.

**Verdict, at 7989ef8.** Every check-all step passed on both engines except one: step 2b failed on the decision acceptance tests' human CLI helper (B1's), so `scripts/check-all.sh` exited 1 there. Each step passed when run on its own, step 2b only with the scratch fix. **Since then** that fix landed as review r-18 (c4c0ed6), and check-all passed end to end in one run at cf905fb (section 11) and after R59 (section 12).

## 10. How to rerun

```sh
scripts/make-upgrade-fixture.sh --slice 2a                        # remake the 2a fixture from dbea7c1
BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -run 'TestUpgradeFrom' ./internal/apitest
scripts/with-postgres.sh scripts/guard-check.sh ./internal/apitest ./internal/feed ./internal/check
demo/slice-2b.sh --engine sqlite [--keep]
scripts/with-postgres.sh demo/slice-2b.sh --engine postgres
go run ./tools/soak -engine sqlite -rounds 1000
scripts/with-postgres.sh go run ./tools/soak -engine postgres -rounds 1000 -seed 2   # -seed picks the run's random seed (default 1)
go build -tags guardtest -o /tmp/soak-guard ./tools/soak && BATON_GUARD_OFF=no_open_waits /tmp/soak-guard -engine sqlite -rounds 300
BATON_REQUIRE_PG=1 PG_BIN=/path/to/postgresql/bin scripts/check-all.sh
npm --prefix web run e2e:screens                                  # the screenshot pass, on demand (R59)
```

## 11. Review

An independent review of slice 2b at a45ad65 raised 19 findings: 1 blocker, 6 should-fix and 12 nits. The fix phase (12 October, from b889219) fixed all 19; one part of one nit (r-13's `decision.record`) was declined, with its reason below, and later built under ruling R59 (section 12). Each fix has a test that fails without it and, where a guard can switch it off, a guard case on both engines; each guard-off failure below was seen before its commit. Nothing here touched the owner's server on port 8080 or used port 8765.

| # | Severity | Disposition | What changed | Test · guard (failure with the guard off) | Commit |
|---|---|---|---|---|---|
| r-1 | blocker | Fixed | The deadline job reads the superseded decision's effective answer again under the lock; if a human has backed it since the raise (a ratify leaves the effective answer id as it was), no default applies and the request escalates, `decision.escalated`'s `why` naming the superseded decision. Only a later reversal supersedes a human-backed answer | `TestDefaultNeverSupersedesHumanBacked` · `default_reversal` ("d2 past its deadline: defaulted, escalated_at 0, 1 answers; want open, escalated, none") | 2e8553b |
| r-2 | should-fix | Fixed | An amendment naming an addressee that takes the effective authority from human-only to agent-answerable is `422 field_immutable` on `addressee`, for any raiser; an addressee that keeps it human-only, or one a stricter kind in the same amendment keeps so, is accepted | `TestAmendCannotLoosenAuthority` · `amend_authority` (the amendment answered 200) | 2654e09 |
| r-3 | should-fix | Fixed, the reviewer's first option | Reclassifying an answer whose blocking ratification kept its waits open cancels them (reason "decision reclassified", which moots nothing) and adds a wait on the successor for each ticket. Withdrawing that successor restores the old answer with its ratification still pending, so its waits are added back on it. The check "an open decision wait on a decision no longer open" now counts one on a decision marked reclassified | `TestReclassifyMovesBlockingWaits` · `reclassify_moves_waits` ("waits created []; want one on PA-1") | 5ee3304 |
| r-4 | should-fix | Fixed | A batch item's `version_conflict` fits 1.5 KB whole, `current` included: `current`'s question and option labels are cut on a character boundary, never reworded, marked `truncated`, its key and version kept; then `events_since`, counted under `omitted`. A single refusal's `current` is unchanged (C2) | `TestGoldenSizes2b` adds a batch of 50 version conflicts per script: 69,153, 68,753, 70,303 and 79,103 bytes (Latin, three-byte, escaped, control) of 81,920, each item within 1,536 · `batch_item_fit` | 91a81bd |
| r-5 | should-fix | Fixed | The deadline job's candidates leave out a pending ratification on a decision marked reclassified. The ratification column is untouched, so if the successor is withdrawn the old ratification is due again and stands at the next tick | `TestReclassifiedRatificationNotDue` (two ticks after 8 days: no lock, no event) · `deadline_reclassified` ("two ticks with nothing due took 2 locks") | fdf397a |
| r-6 | should-fix | Fixed | `agentsCan`: some agent other than the raiser's principal, who can write, is the addressee with a role the kind admits, or holds the addressed role when the kind admits agents in it. A default applies only then; `who_can` names an agent role or handle only then; the view's `human_only` and a human's `waiting_on=me` treat such a request as human-only. `effective()` is unchanged, so the refusal codes (`human_only_decision`, `not_addressee`, `self_answer`) and the token rule stay as they were | `TestNoDefaultWhereNoAgentMayAnswer` (process to role reviewer; technical to a role only the raiser holds) · `agents_can` ("a process request to role:reviewer: changed []"). `TestWaitingOnMe` now expects rev-1's own request to role reviewer, which only rev-1 holds, in lead's queue | ba2fa60 |
| r-7 | nit | Fixed | A human member who can write, on the web, withdraws a request addressed to `any_human` | `TestWithdrawAnyHuman` · `withdraw_any_human` (403 `not_raiser`) | 2d5fe5c |
| r-8 | nit | Fixed, both parts | Past its deadline a delegated decision escalates (the job never applies the default a human chose to delegate instead of), and it is listed in the queue of the humans who may take it back, the admins included (2d1301f). `delegate_to` naming the agent raiser's own principal, or a role only it holds, is `422 no_eligible_answerer` | `TestDelegatedDeadlineEscalates` · `delegated_escalates` ("delegated, escalated_at 0, overdue true"), `delegate_not_raiser` (the delegation answered 201) | 52f1d96 |
| r-9 | nit | Fixed | An amendment with a new default clears an escalation; `decision.amended` records `unescalated: true`, which the replay check reads | `TestAmendedDefaultAppliesAfterEscalation` · `amend_unescalates` | 147b43a |
| r-10 | nit | Fixed | `option`, `text` and `reasoning` on a `ratify` or a `delegate` are each `400 validation_failed`, with stage 10's other rules; a comment is kept. The UI never sends them | `TestRatifyAndDelegateChooseNothing` · `stray_fields` | e2ccb71 |
| r-11 | nit | Fixed | `decision.take` still refuses nothing, but records a take only from a caller who may answer the decision as it stands; any other caller gets 200 naming whoever has it, if anyone, and nothing is written, also under an idempotency key, whose retry replays it (2d1301f). Its summary and `taken_by`'s description say so; `api/openapi.json` and `schema.d.ts` regenerated | `TestTakeOnlyByWhoMayAnswer` · `take_admitted` | 956ae78 |
| r-12 | nit | Fixed | A `409 blocked` names, as owing a decision wait, the ratifier of a pending blocking ratification; otherwise the party's members the effective authority admits (for a delegated decision, the delegate's, never the agent raiser's principal), or, if none, the humans who may answer; and the admins after escalation | `TestBlockedNamesWhoMayAct` · `owed_by_acts` ("owed by map[party:role:reviewer principals:[rev-1]]; want lead") | d520178 |
| r-13 | nit | Fixed for `decision.raise`; declined for `decision.record`, then built under R59 | A request blocking tickets that carry human-backed decisions in force names each, in `supersedes` or `unrelated_to`; the refusal's `in_force` lists those left out, by number. `decision.record` is unchanged: it has no `unrelated_to`, and its `supersedes` names one decision, so requiring each would need a new field (an API change past this review); it still requires `supersedes` when its tickets carry one. **Built under R59** (d4bd7f4): `decision.record` takes `unrelated_to` and names each, as a raise does (section 12) | `TestUnrelatedToNamesEach` · `unrelated_each` (the raise answered 201) | ef7f19b |
| r-14 | nit | Fixed | Batch mode reads each workspace present in the batch once, its decision kinds and the members it may delegate to, and judges each card by its own | Playwright 34, "a batch offers each card the delegates of its own workspace" (desktop and phone), which fails on the old code ("expect(locator).toHaveCount(expected) failed"). No UI guard: the browser tests run the production build, where every UI guard is on | 81dfb09 |
| r-15 | nit | Fixed | The fix list comes from the matches, so a match inside another (a user name inside a home path) is listed with its fix, though marks cannot nest | `lintFixes` in `decisions.test.ts` · `ui_lint_every_fix` | 9b1f4a1 |
| r-16 | nit | Fixed in the UI, as the finding allows | "Delegated to" reads "role reviewer; taken back by lead, who answered directly", or "…, who answered: a resolved delegation". `delegated_to` is left as stored, so the API, the replay check and the soak are unchanged | `delegationText` · `ui_delegation_taken_back` | 9b1f4a1 |
| r-17 | nit | Fixed | `TestBatchItemOutcomeUnknown` (internal/core): the item ends `500 outcome_unknown`, retryable, the items after it apply, and the retried batch replays them and applies it once. On PostgreSQL a deferred constraint trigger makes its `COMMIT` itself fail. SQLite cannot fail a `COMMIT` and recover (a deferred foreign key leaves the transaction open on a pooled connection), so there the item's command returns the problem a failed `COMMIT` gets | `TestBatchItemOutcomeUnknown` · `batch_continues` ("the batch answered 200 with 2 results") | cf905fb |
| r-18 | should-fix | Fixed, section 9's change | In the real-operations world, `humanCLI` starts lead's CLI session through `token.create` and `session.start` | `BATON_APITEST_REAL=1` on both engines: both tests pass | c4c0ed6 |
| r-19 | nit | Fixed | Appendix C1's row for decisions in force is 3,950 bytes (the model's 3,926 with slice 2b's fields, section 8), the never-cut total 11,233 measured and 11,350 bounded, still within 12 KB; design's change table records it. `TestGoldenSizes2b` puts 14 decisions in force on the ticket, so the block lists 3 with text, 10 keys and a count of 1, and asserts 3,950 in Latin (measured 3,468) and the 10 keys | `TestGoldenSizes2b` · `decision_fit` | e0eb2e9 |

**Found while fixing.** `decision.amend` could add tickets to `blocks` without the `supersedes_or_unrelated_required` rule `decision.raise` applies; it was outside the review's findings and left as an open point, then fixed under R59 (a979749, section 12). The plan's section 5 now reads C1's 3,950 bytes too (R59).

**Verified by running, at cf905fb** (every fix above), on 12 October, on the same laptop, in the shared working tree with no other builder running. Before the full run, each new test passed on both engines, failed with its guard off as quoted in the table, and the soak (1,000 SQLite rounds, pass, 17,921 requests) and the 2b demo on SQLite passed. Then `BATON_REQUIRE_PG=1 PG_BIN=/path/to/postgresql/bin scripts/check-all.sh` (PostgreSQL 17.11 on throwaway clusters) **exited 0, every step passing, in 2,521 s**:

```
  ok       gofmt and go vet (3 s)
  ok       go test -race on both engines (462 s)
  ok       API suite on the real operations, both engines (241 s)
  ok       guard check (1304 s)
  ok       API drift (4 s)
  ok       web: npm ci, type-check, unit tests, build, guard cases (33 s)
  ok       build baton with the UI (1 s)
  ok       Playwright: install the browsers (0 s)
  ok       Playwright on SQLite (135 s)
  ok       Playwright on PostgreSQL (155 s)
  ok       slice 1 demo on SQLite (4 s)
  ok       slice 1 demo on PostgreSQL (3 s)
  ok       slice 2a demo on SQLite (4 s)
  ok       slice 2a demo on PostgreSQL (4 s)
  ok       slice 2b demo on SQLite (22 s)
  ok       slice 2b demo on PostgreSQL (22 s)
  ok       soak on SQLite (67 s)
  ok       soak on PostgreSQL (56 s)
  ok       names check (1 s)
  warning: the names check was skipped: no list is available (BATON_REQUIRE_NAMES=1 makes this a failure)
```

- **Step 2b, the real-operations rerun, now passes** on both engines: `internal/decision` `ok` in 131 s, and the other 8 packages `ok` (r-18).
- **The guard check:** "728 cases in 22 packages; every case as expected", 30 more than section 9's 698 (14 new decision guards and core's `batch_continues`, each on both engines). Five cases can be marked ok\*: slice 1's `read_detach` (SQLite) and `text_validation` (PostgreSQL), `supersede_once` on each engine (section 9), and `read_detach` on PostgreSQL, slice 2a's known variant, which fails first on a 500 in some runs. This run marked the first four; the confirmation's run of the same 728 cases, at b11bb50, marked all five (section 12).
- **The UI step:** 22 test files, 182 tests; "guard-check: 59 cases as expected" (57 before, with `ui_lint_every_fix` and `ui_delegation_taken_back`).
- **Playwright: 151 passed on SQLite (2.2 min) and 151 on PostgreSQL (2.5 min).** The committed suite is 145 tests per engine: section 9's 143 and the new batch test on the desktop and phone projects. The other six were runs of `web/e2e/zz-screens.spec.ts`, B2's screenshot pass, then untracked, which check-all's `playwright test` picked up from the working tree. Under R59 it is committed as the on-demand projects `screens` (section 12), so the default run and check-all run 145 tests per engine whatever the working tree holds.
- **The 2b demo** printed the same ten steps as section 3's later form on both engines, "demo passed"; on PostgreSQL step 1 still names PA-D1 owed by lead, step 7 still defaults PA-D7 (the drill kind, answerable by any agent, to role reviewer, which rev-1 holds: an agent other than the raiser may answer it, so r-6 leaves its default) and escalates PA-D8, and step 10 ends "PA 81 events, and 10 answers and their entries match their events".
- **The soak:** 1,000 rounds on each engine, pass: SQLite 18,006 requests and 7,304 commits; PostgreSQL 17,898 and 7,526, the soak unchanged by the fix phase. The confirmation later found it failing in some runs on its own expectation, which R59 fixed (section 12).
- The owner's demo server on port 8080 was not stopped, used or read; no step used port 8080 or 8765.

**After the run, at 2d1301f.** Two follow-ups landed after cf905fb, both in `internal/decision` only: an escalated delegated decision is listed in the queue of the humans who may take it back (r-8), and a keyed `decision.take` from a caller who may not answer writes nothing and replays on retry (r-11). At 2d1301f these were run again: `go test ./internal/decision` on both engines, `ok` (57 s), and on the real operations, `ok` (62 s); `scripts/guard-check.sh ./internal/decision` on both engines, "124 cases in 1 packages; every case as expected" (the two ok\* are `supersede_once`, as above); the soak, 1,000 rounds on each engine, pass (SQLite 18,098 requests, PostgreSQL 17,894). The full check-all above ran at cf905fb.

## 12. The R59 round

The confirmation of slice 2b, at b11bb50, reproduced every acceptance fact on both engines, the upgrade from the 2a fixture, the demo, 728 guard cases (five marked ok\*, section 11) and 145 browser tests per engine. It did not reproduce a clean check-all: in some of its soak runs, check-all's own on SQLite among them, an agent's answer got `422 transition_not_allowed` where the soak expected `403 human_only_decision`. A human had delegated the human-only request to role reviewer between the agent's reading and its answer, and the agent's session acts as reviewer, so the server rightly told it to send a `final`. Ruling R59 (plan, after R50) kept the server as it is and set one narrow round, done here on 12 October on the same laptop, in the shared working tree, with no other builder running. The owner's server on port 8080 was not stopped, used or read; no step used port 8080 or 8765.

| R59 item | What changed | Test · guard, or evidence | Commit |
|---|---|---|---|
| The soak | After an agent's answer is refused `transition_not_allowed`, the soak reads the request again, as it does after `decision_closed`, and accepts the refusal only from an agent that did not raise the request, when the request is now delegated to the role its session acts in and that delegation was recorded after the version the soak read. Each agent session's acting role is kept for this. Every other expectation is unchanged, and such answers are counted as their own case. The server's answer path is unchanged | The soak runs and the probe below | 1fd509a |
| `decision.amend` | Tickets an amendment adds to `blocks` name each human-backed decision in force on them, in the request's `supersedes` or in the `unrelated_to` it will hold (sent with the amendment, or stored from the raise); otherwise `422 supersedes_or_unrelated_required` on `fields.unrelated_to`, its `in_force` naming those left out, and nothing changes. Tickets it already blocks are not judged again | `TestAmendBlocksNamesInForce` · `supersedes_required`, `unrelated_each`, both engines (either guard off: "decision.amend: 200 …, want a problem document") | a979749 |
| `decision.record` | An optional `unrelated_to` beside `supersedes`, each key a decision of the workspace (`invalid_reference` otherwise), stored on the decision and in `decision.recorded`. Each human-backed decision in force on its tickets is named in one of the two, else `422 supersedes_or_unrelated_required`; `supersedes` alone no longer stands for the others. `api/openapi.json` and `web/src/api/schema.d.ts` regenerated | `TestRecordNamesEach` · `supersedes_required`, `unrelated_each`, both engines (either guard off: "decision.record: 201 …, want a problem document"); `TestGoldenSizes2b`'s record names the decision it leaves in force | d4bd7f4 |
| The screenshot pass | `web/e2e/zz-screens.spec.ts` is committed. It runs in the projects `screens` (Chromium at 1280×800), `screens-phone` (390×844) and `screens-webkit` (WebKit at 1280×800), which are `default: false`; the three default projects ignore the file. `npm --prefix web run e2e:screens` runs all three | `playwright test --list`: "Total: 145 tests in 39 files", none of them the screenshot pass; with `--project 'screens*'`: 6 tests | 9a966bc |
| The documents | This document says one thing throughout: r-18 landed and the rerun passed; five cases can be ok\*; 145 browser tests per engine; the soak as measured below. This section; the plan's section 2 rows for `decision.amend` and `decision.record`. The plan's section 5 already read 3,950 bytes (11be26e) | — | f8dbcff and this section's commit |

**Verified by running**, every command at the commit named, with what it printed.

- **The new tests**, at 1fd509a: `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -run 'TestAmendBlocksNamesInForce|TestRecordNamesEach|TestUnrelatedToNamesEach|TestGoldenSizes2b|TestHumanRecordsDecision|TestAmendOnlyTightens|TestSupersedesOrUnrelated' ./internal/decision`: "ok baton/internal/decision 30.5s". Built with `-tags guardtest`, each new test with `BATON_GUARD_OFF=supersedes_required` and then `unrelated_each` failed on both engines: the amendment answered 200 (`lifecycle_test.go:226` and `:227`), the record 201 (`:372`), each where the test wants `supersedes_or_unrelated_required`.
- **API drift**, at 1fd509a: `scripts/check-api-drift.sh`: "API drift: none; api/openapi.json and web/src/api/schema.d.ts match the registry".
- **The screenshot pass on demand**, at 9a966bc: `BATON_E2E_BUILD=1 BATON_SCREENS=<scratch> npm --prefix web run e2e:screens` on SQLite: "Running 6 tests using 4 workers", "6 passed (47.8s)", 222 images written outside the repository.
- **The soak**, at 1fd509a (later commits change no Go code): `go run ./tools/soak -engine E -seed N -rounds R -out …`, run as a built binary, one run at a time, each PostgreSQL run on its own throwaway 17.11 cluster through `scripts/with-postgres.sh`; SQLite 3.53.4. **All 12 runs passed: 5 seeds at 1,000 rounds and one at 2,000 rounds per engine, 14,000 rounds in all.**

| Engine | Seed | Rounds | Result | Wall time | Requests; commits | Lock wait p50 / p90 / p99 / max (ms) | Busy before the budget; internal errors; undeclared codes; commits of unknown outcome | Invariant violations; unexpected answers | Agents' answers met by a delegation since the reading (R59's case) |
|---|---|---|---|---|---|---|---|---|---|
| SQLite | 1 | 1,000 | pass | 61 s | 18,047; 7,548 | 22.1 / 43.6 / 68.6 / 496.2 | 0; 0; 0; 0 | 0; 0 | 0 |
| PostgreSQL | 1 | 1,000 | pass | 52.6 s | 17,925; 7,522 | 13.9 / 34.2 / 55.1 / 491.5 | 0; 0; 0; 0 | 0; 0 | 0 |
| SQLite | 2 | 1,000 | pass | 61.3 s | 18,072; 7,503 | 22.2 / 43.5 / 69.4 / 492.3 | 0; 0; 0; 0 | 0; 0 | 0 |
| PostgreSQL | 2 | 1,000 | pass | 51.5 s | 18,020; 7,604 | 13.8 / 33.7 / 51.1 / 498.5 | 0; 0; 0; 0 | 0; 0 | 0 |
| SQLite | 3 | 1,000 | pass | 59.4 s | 17,972; 7,398 | 22 / 42.6 / 61.3 / 499.5 | 0; 0; 0; 0 | 0; 0 | 0 |
| PostgreSQL | 3 | 1,000 | pass | 55.5 s | 17,865; 7,464 | 13.6 / 33.8 / 55 / 498.8 | 0; 0; 0; 0 | 0; 0 | 1 |
| SQLite | 4 | 1,000 | pass | 60.2 s | 18,015; 7,580 | 22.3 / 43.4 / 64.2 / 366.5 | 0; 0; 0; 0 | 0; 0 | 0 |
| PostgreSQL | 4 | 1,000 | pass | 52.5 s | 17,896; 7,628 | 13.4 / 34.3 / 58.2 / 478.4 | 0; 0; 0; 0 | 0; 0 | 0 |
| SQLite | 5 | 1,000 | pass | 60.5 s | 17,963; 7,519 | 22.5 / 43.7 / 66.8 / 498.2 | 0; 0; 0; 0 | 0; 0 | 0 |
| PostgreSQL | 5 | 1,000 | pass | 52.2 s | 17,853; 7,465 | 13.1 / 33.2 / 67.9 / 495 | 0; 0; 0; 0 | 0; 0 | 0 |
| SQLite | 6 | 2,000 | pass | 131.6 s | 36,020; 14,893 | 22.5 / 43.9 / 71.2 / 484.9 | 0; 0; 0; 0 | 0; 0 | 1 |
| PostgreSQL | 6 | 2,000 | pass | 113.8 s | 35,753; 15,159 | 13.6 / 33.6 / 53.7 / 498.4 | 0; 0; 0; 0 | 0; 0 | 1 |

  Three runs met the race R59 is about, which failed the soak before this round: PostgreSQL seed 3 once, and each 2,000-round run once. Each time the soak read the request again, found it delegated to the role the agent's session acts in since the version it had read, and accepted `transition_not_allowed`. Every other answer was judged as before. Agents the authority refuses, on a request read closed, were refused `human_only_decision` 70 to 96 times and `self_answer` 27 to 65 times per 1,000-round run, never `decision_closed`.
- **The probe** (scratch, not committed). To see R59's case fire and the soak fail without it, a detached worktree at 9a966bc made humans delegate every open request they reach the delegate branch for (instead of 1 in 6), then ran 300 rounds per engine with seeds 1 and 2, with R59's acceptance in place and then switched off. In place: all four runs passed, the case accepted twice (PostgreSQL, both seeds). Switched off: two of the four failed, PostgreSQL seed 1 at round 21 and SQLite seed 2 at round 24, each with "decision.answer by impl-…: transition_not_allowed, not the answer this case calls for ([human_only_decision])"; the other two met no such race. The worktree was then removed.
- **check-all**, at f8dbcff (this section's commit only edits this document): `BATON_REQUIRE_PG=1 PG_BIN=/path/to/postgresql/bin scripts/check-all.sh` (PostgreSQL 17.11 on throwaway clusters) **exited 0, every step passing, in 2,435 s**:

```
  ok       gofmt and go vet (4 s)
  ok       go test -race on both engines (497 s)
  ok       API suite on the real operations, both engines (232 s)
  ok       guard check (1290 s)
  ok       API drift (4 s)
  ok       web: npm ci, type-check, unit tests, build, guard cases (31 s)
  ok       build baton with the UI (2 s)
  ok       Playwright: install the browsers (1 s)
  ok       Playwright on SQLite (91 s)
  ok       Playwright on PostgreSQL (113 s)
  ok       slice 1 demo on SQLite (4 s)
  ok       slice 1 demo on PostgreSQL (3 s)
  ok       slice 2a demo on SQLite (3 s)
  ok       slice 2a demo on PostgreSQL (5 s)
  ok       slice 2b demo on SQLite (20 s)
  ok       slice 2b demo on PostgreSQL (23 s)
  ok       soak on SQLite (59 s)
  ok       soak on PostgreSQL (52 s)
  ok       names check (1 s)
  warning: the names check was skipped: no list is available (BATON_REQUIRE_NAMES=1 makes this a failure)
```

  The real-operations rerun (r-18's step) passed on both engines, `internal/decision` `ok` in 131 s. The guard check: "736 cases in 22 packages; every case as expected", section 11's 728 and R59's 8 (the two new tests, each with `supersedes_required` and `unrelated_each` off, on both engines). This run marked four cases ok\*: `read_detach` on SQLite, `text_validation` on PostgreSQL and `supersede_once` on each engine; the fifth, PostgreSQL's `read_detach`, failed on its behaviour this time ("the pool opened 70 connections while reads were cancelled"). The UI step: 22 test files, 182 tests, "guard-check: 59 cases as expected". **Playwright: "Running 145 tests", "145 passed" on SQLite (1.5 min) and on PostgreSQL (1.8 min)**, with the screenshot pass now in the tree and left out. The 2b demo ended "PA 81 events, and 10 answers and their entries match their events", "demo passed", on each engine. The soak (seed 1): SQLite 18,002 requests and 7,530 commits, PostgreSQL 17,814 and 7,474, each "1000 rounds passed". After the run the owner's server on port 8080 was the same process, still listening.
