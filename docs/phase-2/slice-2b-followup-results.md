# Slice 2b follow-up results

**For the owner, first.** Agents can now set up agents, and a human in a web session still authorises every step. A new machine runs `baton enroll --request`, shows a code, and waits; you type that code on `/approve`, read what it asks for, and approve, trim or deny it; the machine then picks its token up by itself, and the request's code never leaves its memory. An enrolled agent can propose an admin change, which changes nothing until you send it yourself, exactly as proposed; and you can give an agent a small, bounded grant to add machines and agents, which you can revoke with everything it made. All of it runs end to end in `demo/slice-2b-followup.sh` on both databases, and a database written by slice 2b's confirmed commit upgrades with no event and no rewritten row. The manual GitHub workflow is in `.github/workflows/check-all.yml`; GitHub shows its *Run workflow* button once the file is on `main`.

One thing the end-to-end run found that the API tests did not: the server refused a machine's `enrolment.request` with `403 csrf_failed`, because it held every write that takes no credential to its own origin, a rule written for the browser's sign-in (finding F1). The coordinator ruled (R82f), and since the fix round a request with no `Origin` is accepted, one naming another origin is still refused, and `baton enroll --request` no longer sends one (section 10).

This document is builder B3's (proposals, the command line, CI and integration; plan section 10). It separates what was run, with its output (section 4), from what is inferred (section 5). Run on 2026-10-12 on one Apple laptop (arm64, macOS 26.5.2), shared with the other two builders' jobs; Go 1.27.1; PostgreSQL 17.11 (Homebrew) in throwaway clusters through `scripts/with-postgres.sh`; SQLite through the pure-Go driver. The owner's server on 8080 was not stopped or touched, and no run used port 8080 or 8765.

## 1. Acceptance checks (B3's part of plan sections 2 to 10)

| Check | Result | Evidence |
|---|---|---|
| Proposals (1b): `proposal.create`, `.list`, `.get`, `.withdraw`, `.deny`, `.collect`; approval through the operation itself, consumed by the hook under the lock | Pass | `internal/proposal` (9fd3a1c, 890cd87); 11 tests on both engines, 25 guard cases (section 4) |
| A proposal writes itself and nothing else | Pass | `TestProposalChangesNothing` · `proposal_inert` |
| An agent's approval is refused before the proposal is read; with core's floor, credential-kind and access checks off, the hook alone still refuses it | Pass | `TestAgentCannotApproveWithProposal/agent` · `proposal_floor` (with `floor_op`, `cred_kind`, `access_level` off: passes; with `proposal_floor` off too: fails) and `/member` · `access_level` |
| The approval's body must be the proposed one (params and body hashed, RFC 8785) | Pass | `TestProposalBodyMustMatch` · `proposal_mismatch` |
| The approval runs as the human and names the proposer and its own event | Pass | `TestProposalApprovalRunsAsHuman` · `proposal_attribution` |
| Approve against approve and against deny or withdraw: one wins | Pass | `TestProposalConsumedOnce` (racing approvals included) · `proposal_once` |
| Not proposable: admin access, the operator flag, a human principal | Pass | `TestNotProposable` · `proposable_set` |
| Proposing needs `propose` | Pass | `TestProposeScope` · `token_scope`, and since the R88 round `propose_scope` (section 11) |
| A moved config reads stale and applies nothing; its diff path by path | Pass | `TestStaleConfigProposal` · `proposal_version`; `TestConfigDiff` · `proposal_diff` |
| A machine proposal's code to its proposer only, once, within the hour | Pass | `TestMachineCodeToProposerOnly` · `collect_once` (after B1's `IssueCode` and withheld code, cbb42f3) |
| Golden sizes: acknowledgements 200 bytes, rows 360, pages and cards 8 KB, collect 1 KB, refusals 1.5 KB, at the write limits in Latin, a three-byte script and quotes | Pass | `TestProposalGoldenSizes` · `proposal_fit`; collect's 1 KB in `TestMachineCodeToProposerOnly` |
| `baton enroll --request`: prints the code and URL, polls at the interval, stores the token as `enroll` does, keeps the request code in memory only | Pass | f155250, 2f2fca8; `TestEnrollRequestPicksUpTheToken` · `cli_request_code_memory`, `TestEnrollRequestPollsAtTheInterval` · `cli_poll_wait`, `TestEnrollRequestDeniedOrExpired`, `TestEnrollRequestFlags`; end to end in demo steps 1 to 3 |
| `TestCLIAndClientTablesAgree` | Pass | f155250; guards `cli_routed_only`, `client_routed_only` |
| `.github/workflows/check-all.yml` per section 7 and R58 | Done | 3c5e264: `workflow_dispatch` only, `permissions: contents: read`, four actions pinned by commit, no secrets; actionlint 1.7.12 clean (section 4). Not run on GitHub (section 5) |
| `with-postgres.sh` fallback | Pass | 3c5e264; `--self-test`, six cases, and three real runs (section 4) |
| The upgrade fixture from caa6ff5 with `git archive` | Pass | 2273089; section 2 |
| `TestUpgradeFromSlice2bWorld` on both engines | Pass | Section 2; guard cases `authority_defaults`, `grants_default_off`, `proposal_consume` |
| The soak: racing approvals and denials, pickups, grant uses at the limit; one approval per object, no token without pickup, `used_count` within `max_count` | Pass | 04181c2, 5f58ea4, c9e2242, e99ebaf, 8e89988: five seeds per engine at 1,000 rounds, 10 of 10 at e99ebaf, after two batches that stopped on the soak's own expectations (section 4); with `grant_count`, `proposal_once`, `approve_once` or `request_single_use` off it fails within 129 rounds at 5f58ea4, and within 130 at 55649d7 (section 11) |
| `demo/slice-2b-followup.sh` on both engines | Pass | 1fb0686, b70ab37; section 3 |
| `check-all.sh` adds the new demo on both engines | Pass | b98a0fb; it ran on both engines in section 8's run (and the self-test, 3c5e264; `internal/proposal` in the real-operations rerun) |
| README | Done | 899ca8f |
| The integration run, both engines | Pass | Section 8: `scripts/check-all.sh` at fbf7aa0 (8e89988's code), every step passing in 2,646 s, the guard check's 844 cases and Playwright's 185 tests on each engine; the names check skipped, as waived |
| The names check | **Waived by the owner** | As for slices 1, 2a and 2b |

## 2. The upgrade from slice 2b

**The fixture.** `internal/apitest/testdata/slice2b-world.json` is a database written by slice 2b's confirmed commit, caa6ff5 (ruling R55). `scripts/make-upgrade-fixture.sh --slice 2b` extracts that commit with `git archive`, runs that commit's own `demo/slice-2b.sh --engine sqlite --keep` (its ten steps, then 30 more decisions of every kind and urgency), then slice 2a's world on top with that commit's own command line and API (dev-1 by invitation; lead's personal token and CLI session; PA-11 to PA-36 through every state; entries of every type in every state on PA-19 and PA-21; the WIP limit; BASIC's eight tickets; label, priority, assignee and title changes and five refusals), and then machines whose scopes differ from the demo's read, write and decide: rev-1's box-r with read only, enrolled, and impl-1's box-d with read and write, never enrolled. It dumps the database at migration 06003: 354 events, 46 tickets, 48 entries, 44 decisions, 10 answers, 7 waits, 4 machines, 16 credentials, 4 principals, 2 workspaces. It refuses to write a fixture that names a local path, this host, its user or an email address; a `grep` for the owner's names and for `/Users/` and `/private/` finds none.

**The test.** `TestUpgradeFromSlice2bWorld` loads the fixture at 06003 (a decision's `superseded_by_id` and `reclassified_to_id` set once every decision is in, as PostgreSQL checks foreign keys per statement), checks that `baton migrate --plan` lists 07000, 07001, 07002 and 07003 first, migrates, serves the app on the result, and checks:

- no event is written (354 before and after; each workspace's head and hash unchanged); every chain verifies and every check passes;
- `enrolment_request`, `proposal` and `provisioning_grant` are empty, every workspace numbers its proposals from 1, and no machine, member or principal names a grant or a request;
- the decisions, answers, waits and entries are slice 2b's, the answers' text and comment byte for byte;
- every machine and token keeps its scopes (box-a and box-c `["decide","read","write"]`, box-r `["read"]`, box-d `["read","write"]`), none gaining `propose` or `provision`, and `machine.list` shows the same;
- PA's and BASIC's stored configs name neither setting, and read `others_may_answer` true and `provisioning_grants` false through `config.get`;
- then coord-1, given a machine with `propose` through the real operations, proposes turning `others_may_answer` off: it is PA-P1, its first event's `prev_hash` is slice 2b's head, PA still reads true; lead approves with the body as `proposal.get` shows it; PA reads false and PA-P1 is approved; the chains verify and every check passes again.

**Its guard cases** (`internal/apitest/testdata/guardcases.txt`, both engines): `authority_defaults` ("BASIC reads others_may_answer false and provisioning_grants false after the upgrade; want true and false"), `grants_default_off` ("… true and provisioning_grants true …") and `proposal_consume` ("PA-P1 is pending after its approval").

**What this proves for your demo (O4), and what it does not.** It proves on both engines that a populated slice 2b database migrates to the follow-up with no event and no rewritten row, and works with the follow-up's operations. It does not touch your data: your server on 8080 was not stopped, backed up or migrated.

## 3. The demo

`demo/slice-2b-followup.sh [--engine sqlite|postgres] [--keep]` is set up as slice 2b's, with a second human, pat; each step asserts its facts with `jq`. Its output on PostgreSQL at fbf7aa0, whose code is 8e89988's (`scripts/with-postgres.sh demo/slice-2b-followup.sh --engine postgres`, run in a `git archive` of that commit; SQLite's output is the same but for the code and the port):

```
engine: postgres
[setup] baton serve --demo on postgres; lead set up; pat invited to PA; impl-1 on box-a (read and write) in session; rev-1 a member
[1] box-k asks to enrol coord-1 (new) as PA's coordinator: code TXDZ-LQPT at http://127.0.0.1:29478/approve; no coord-1 principal, member or machine
[2] no code: confirmation_required; BASIC added: not_narrowing; with the code, decide dropped: 200, {"principal_created":true,"members_added":1}, no secret; box-k picked its token up in 5 s; machine.enrolled names the request; coord-1 in session
[3] impl-2's request denied: box-x exits 2, enrolment_denied, "Not one of ours"; box-y's picked up from another install id: machine_mismatch, and its code is void (401 from the right one)
[4] coord-1 proposed PA-P1 (a new label); making impl-1 admin: not_proposable; impl-1, no propose scope: scope_missing; coord-1 sending config.change with PA-P1: human_only; nothing changed
[5] a changed body: proposal_mismatch; as proposed: config.changed by lead, proposal.approved naming PA-P1 and coord-1; again: request_closed
[6] impl-1 without decide: scope_missing; coord-1 proposed PA-P2 (box-a's scopes + decide); lead approved; the live session kept its scopes; after a restart impl-1 answered PA-D1 (slice 2b's open point closed)
[7] granting with PA's switch off: grants_disabled; lead turned grants on and granted coord-1 (PA, read and write, implementer, new agents, 2 uses, 1 day); impl-4 added; decide, rev-1 and reviewer: grant_exceeded; box-m added for impl-4 and enrolled; a third use: grant_exceeded
[8] lead revoked the grant with cascade: box-m's session 401 session_ended, impl-4 removed from PA; the grant lists its 2 uses
[9] others_may_answer on: pat answered a request to lead (201); off: not_addressee, who_can naming lead
[10] the flood: 429 rate_limited at request 3 of 5; rate_limited, machine_mismatch, enrolment_denied, confirmation_required, not_narrowing, proposal_mismatch and grant_exceeded each recorded; baton audit verify passes
demo passed
```

**Where it departs from the plan's table.**

- Step 2's "the code then gets 401": `baton enroll --request` keeps the request's code in memory only, so the demo cannot send it again. It asserts instead that the request reads approved with `collected_at` set, that box-k's directory holds no `bt_r_` string, and that `machine.enrolled` names the request; step 3 shows a request's code refused (401) once void, from the demo's own `curl` request.
- Step 7's `grants_disabled` comes from lead's `grant.create` while PA's switch is off, not from coord-1's provisioning: a use names a grant, and a grant that is not the caller's is `422 invalid_reference` before any switch is read (B1's `loadUse`), so coord-1 cannot meet the switch before a grant exists.
- Step 10 checks the security events after stopping the server, which flushes them (they are written every 30 s); each of `rate_limited`, `machine_mismatch`, `enrolment_denied`, `confirmation_required`, `not_narrowing`, `proposal_mismatch` and `grant_exceeded` is recorded. The flood is refused at its third request: the first and third steps' three requests from the same loopback address count against the same 5 per 10 minutes.
- Requests carried the server's origin (finding F1) until the fix round; since R82f they carry none (section 10).

`--keep` leaves a pending request (from box-w, still waiting), a stale proposal and a live grant, prints both humans' passwords, and waits for Ctrl-C.

## 4. Verified by running

Each line is a command run here on 2026-10-12, with what it printed. Commits name the code the run used; a run against the working tree while B1 or B2 had uncommitted files says so.

- **Proposals**, `PG_BIN=/path/to/postgresql/bin scripts/with-postgres.sh go test -count=1 ./internal/proposal` at 890cd87: "ok baton/internal/proposal 10.573s" (11 tests, both engines). `BATON_APITEST_REAL=1 go test -count=1 ./internal/proposal` (worlds built through the real operations): "ok baton/internal/proposal 1.600s". Before the earlier copy's uncommitted work was committed (9fd3a1c), its ten tests passed on both engines as found ("ok baton/internal/proposal 6.201s"); this copy added the golden sizes, the agent and member subtests, the guard cases and `TestMachineCodeToProposerOnly`, and removed four unused helpers.
- **Proposals' guard cases**, `scripts/with-postgres.sh scripts/guard-check.sh ./internal/proposal` at 42662ea: "every test in ./internal/proposal … 46 passed, 0 PostgreSQL skipped" and "25 cases in 1 packages; every case as expected". First failures, for instance: `proposal_inert` "PA-P1: {… State …}" (stored approved); `floor_op,cred_kind,access_level,proposal_floor` "coord-1's approval: 200 {"config_version":2,…}" while `floor_op,cred_kind,access_level` alone passes (the hook still refuses); `proposal_mismatch` "config.change: 200 …, want a problem document"; `proposal_attribution` "PA-P1's proposal.approved: {… Proposer: ProposedBy: … ResultSeq:0}"; `proposal_once` "config.change: 409 version_conflict" (want request_closed); `proposable_set` "proposal.create: 201 …"; `token_scope` "proposal.create: 201 …"; `proposal_version` "after the move: stale false, state pending"; `proposal_diff` "diff paths [], want [labels[2] priorities[0] …]"; `proposal_fit` "lead's row 1 is 942 bytes; the budget is 360"; `collect_once` "proposal.collect: 201 …, want a problem document" (the collect an hour after its approval).
- **The command line**, `go test -count=1 ./internal/cli ./internal/client` at 2f2fca8: "ok baton/internal/cli 2.771s"; `scripts/with-postgres.sh scripts/guard-check.sh ./internal/cli ./internal/client` at f155250: "31 cases in 2 packages; every case as expected", the new ones failing first with "the CLI's registry declares decision.deadline, which only the server's own jobs run" (`cli_routed_only`), "the CLI's registry has 82 operations, the client's table 83" (`client_routed_only`), "the request's code is stored in [<tmp>/request.json]" (`cli_request_code_memory`) and "poll 1 came 6.34675ms after the last; want at least 100ms" (`cli_poll_wait`).
- **The request's origin (F1)**, a server built at 42662ea with `--public-url http://localhost:P`: `baton enroll --request --server http://127.0.0.1:P …` printed `403 csrf_failed: This request comes from another origin (http://127.0.0.1:P)`; with `--server http://localhost:P` it printed the user code and waited. Before 2f2fca8, against the demo's server, step 1 failed with "csrf_failed … This request names no origin".
- **The upgrade**, `scripts/with-postgres.sh go test -count=1 -run TestUpgradeFrom -v ./internal/apitest` at 2273089: "--- PASS: TestUpgradeFromSlice1World/sqlite (0.15s)", "…/postgres (0.72s)", "--- PASS: TestUpgradeFromSlice2aWorld/sqlite (0.16s)", "…/postgres (0.86s)", "--- PASS: TestUpgradeFromSlice2bWorld/sqlite (0.16s)", "…/postgres (0.58s)". `scripts/with-postgres.sh scripts/guard-check.sh ./internal/apitest`: "every test in ./internal/apitest … 33 passed, 0 PostgreSQL skipped", "28 cases in 1 packages; every case as expected", the three new cases on both engines as in section 2.
- **The fixture**, `scripts/make-upgrade-fixture.sh --slice 2b` (the second run; the first stopped at "machine.add box-d …: 422 … impl-1 is not an agent member of BASIC", and box-d now lists PA only): "[extract] extracted caa6ff5 (caa6ff5e8317) with git archive", "[slice 2b demo] the slice 2b demo passed, its 10 steps and 30 more decisions", "[tickets] Project A: 26 more tickets, PA-11 to PA-36, through every state; a move past an open blocker refused", "[entries] entries on PA-19 (…) and PA-21 (…)", "[wip] … lead's, confirmed, made", "[basic] BASIC: 8 tickets by lead, each with a note", "[updates] label, priority, assignee and title changes; …", "[machines] rev-1 enrolled box-r with read only; impl-1's box-d (read and write, exact binding) was added and never enrolled", "[stop] the server stopped", "[dump] wrote …/slice2b-world.json: credential 16, credential_use 13, decision 44, decision_answer 10, entry 48, event 354, idempotency 150, instance 1, machine 4, membership 5, principal 4, security_event 7, session 6, session_seen 5, summary 46, ticket 46, ticket_assignee 3, ticket_label 25, wait 7, workspace 2".
- **with-postgres.sh**, `scripts/with-postgres.sh --self-test`: "ok PG_BIN wins: PostgreSQL 15 in <tmp>/lib/15/bin (PG_BIN)", "ok PATH before the rest: PostgreSQL 17 in <tmp>/onpath (PATH)", "ok pg_config --bindir: PostgreSQL 16 in <tmp>/pgc/bin (pg_config --bindir)", "ok the newest of the library root: PostgreSQL 17 in <tmp>/lib/17/bin (the newest of <tmp>/lib)", "ok older than 15 refused: fail", "ok none found: fail", "with-postgres self-test: every case as expected". Real runs: with `PG_BIN`, "PostgreSQL 17 in <pg>/bin (PG_BIN)"; with only a link to `pg_config` on `PATH`, "PostgreSQL 17 in <cellar>/postgresql@17/17.11/bin (pg_config --bindir)" and the cluster started (`<pg>` is Homebrew's PostgreSQL 17, `<cellar>` its package directory); with neither, "initdb not found: not in PG_BIN, on PATH, in pg_config --bindir, or in /usr/lib/postgresql/*/bin; …", exit 2.
- **The workflow**, `go run github.com/rhysd/actionlint/cmd/actionlint@latest -shellcheck= .github/workflows/check-all.yml` (actionlint 1.7.12): no output, exit 0. `git ls-remote --tags` resolved actions/checkout v7.0.1 to 3d3c42e5aac5ba805825da76410c181273ba90b1, actions/setup-go v7.0.0 to b7ad1dad31e06c5925ef5d2fc7ad053ef454303e, actions/setup-node v7.1.0 to 949feb2413d6458794dcd2491c4babbbce0c15c1 and actions/upload-artifact v7.0.2 to cf430e030ddbb5b0abf93d22962f4752f3646cd9, none with a dereferenced `^{}` line (lightweight tags); each `action.yml` at those commits names the inputs the workflow uses and runs on `node24`.
- **The demo**, `demo/slice-2b-followup.sh --engine sqlite` and `scripts/with-postgres.sh demo/slice-2b-followup.sh --engine postgres`: steps 1 to 6 passed at 1fb0686 with steps 7 to 9 waiting for B1; all ten passed, "demo passed" on each engine, against the working tree with B1's grants not yet committed (b70ab37), and again at 5f58ea4 with them committed (45a9006). On PostgreSQL at fbf7aa0 (whose code is 8e89988's), in a `git archive` of that commit: "demo passed", the output in section 3. `--keep` on SQLite at d724a9b: "demo passed", "[keep] a pending request (code WNMD-QHWQ), the stale proposal PA-P3 and a live grant", `/readyz` 200, then SIGTERM. The owner's server on 8080 answered `/readyz` 200 before and after.
- **The soak**, `go run ./tools/soak -engine … -rounds 1000 -seed …` (a binary built from the soak's commit), five seeds per engine. Two earlier batches stopped on the soak's own expectations, each with the server doing what the plan asks:

  | Soak at | Run | Stopped at | The server's rule the soak had not expected | Fixed in |
  |---|---|---|---|---|
  | 5f58ea4 | SQLite, seed 101 | Round 953 | dev-1, who can approve no request, named 10 it could not see; the 11th `enrolment.get` was `429 rate_limited` ("10 misses per web session, then back-off", plan section 2) | c9e2242 |
  | c9e2242 | PostgreSQL, seed 104 | Round 874 | The devices asked and picked up from the slot machines' own addresses; their refused pickups (a spent code, one time in four by design) counted as failed enrolments from those addresses, so re-enrolling a revoked slot machine there was `429` | e99ebaf |
  | c9e2242 | PostgreSQL, seed 105 | Round 438 | Two of lead's sessions approved one `principal.create` proposal at once; the loser got `400 validation_failed` (the handle taken) before `409 request_closed` (finding F3) | 8e89988 |

  The batch at e99ebaf, every run passing:

  | | SQLite (5 seeds, 101 to 105) | PostgreSQL (5 seeds, 101 to 105) |
  |---|---|---|
  | Rounds; result | 1,000 each; 5 of 5 pass | 1,000 each; 5 of 5 pass |
  | Wall time per run | 61 to 76 s | 52 to 58 s |
  | Requests; commits per run | 17,708 to 18,017; 7,314 to 7,653 | 17,548 to 17,831; 7,503 to 7,585 |
  | Lock wait p50 / p90 / max (ms) | 21.6 to 24.0 / 42.1 to 48.0 / 457.7 to 498.5 | 12.8 to 13.4 / 32.6 to 34.4 / 485.0 to 499.1 |
  | Busy before the budget; internal errors; undeclared codes; violations; unexpected answers | 0; 0; 0; 0; 0 in every run | 0; 0; 0; 0; 0 in every run |
  | Proposals approved; denied; withdrawn (case checks) | 28 to 34; 24 to 33; 77 to 98 | 24 to 41; 28 to 31; 81 to 99 |
  | Requests approved; denied; picked up | 17 to 29; 4 to 6; 11 to 17 | 19 to 31; 7 to 9; 7 to 18 |
  | Grants created; revoked; uses | 16 to 26; 9 to 14; 27 to 46 | 18 to 32; 5 to 16; 25 to 55 |

  In seed 101's runs the races show in the answers: on SQLite, proposals' approvals of box-p's scopes 409 `request_closed` 12 times and `version_conflict` 10, `proposal.deny` `request_closed` 10, `enrolment.approve` `request_closed` 10, pickups refused (`401` for a spent code) 18 times and `409` after the deadline 19, `enrolment.request` `429` once, and `provision.member_add` `403 grant_exceeded` 156 times against 28 uses; PostgreSQL's are alike. 8e89988 only widens what the soak accepts for one case, so the batch's passes stand; the integration run's soak (section 8) runs at 8e89988.
- **The soak bites.** Built with the `guardtest` tag at 5f58ea4, 300-round SQLite runs with seed 5 and each guard off:

  | Guard off | Round | First failure |
  |---|---|---|
  | `grant_count` | 34 | "grants used past their max_count: 1" (a use answered `used_count` 3 of `max_count` 2) |
  | `proposal_once` | 27 | "proposals approved, denied or withdrawn more than once: 1" (machine.update approving PB-P1, decided already, applied) |
  | `approve_once` | 129 | "enrolment requests approved or denied more than once: 1" (a request denied already, approved again) |
  | `request_single_use` | 25 | a second pickup with a spent request code answered `machine_mismatch`, not a refusal of the code |

  These rounds are 5f58ea4's; the R88 round measured them again at 55649d7 (section 11).

## 5. Inferred, not verified

- **The workflow on GitHub.** It was checked with actionlint 1.7.12 and its action pins resolved with `git ls-remote` (each a lightweight tag, so the listed SHA is the commit), and the action inputs it uses were read from each action's `action.yml` at those commits. It has not run on GitHub: the button appears only once the file is on the default branch (R58). Its PostgreSQL install from the PostgreSQL apt repository, Playwright's `install-deps` and the 180-minute budget are inferred from the Ubuntu 24.04 image and slice 2b's check-all times, not observed.
- **with-postgres.sh on Debian or Ubuntu.** The `/usr/lib/postgresql/<major>/bin` search ran against fake installations in the self-test, and the `pg_config --bindir` search against Homebrew's PostgreSQL 17; neither ran on Linux.
- **That your demo's database upgrades as the fixture does.** Both were written by slice 2b's code; your data was not read or touched.
- Durations and throughput come from one laptop shared with two other builders' jobs.

## 6. Findings for the other builders and the coordinator

The fix round (section 10) settled F1 (R82f), F2 (R82g) and F4 (r-15: a collect after an admin's reissue is now `409 request_closed`, state `code_reissued`). F3 stands as written.

| # | Finding | Where | What |
|---|---|---|---|
| F1 | **A device's `enrolment.request` needs the server's origin.** `internal/httpapi`'s `needsSameOrigin` holds every write that takes no credential (`registry.None`) to the same-origin check, written for `auth.login` from a browser; a command-line request names no origin and was refused `403 csrf_failed` before any lock. The API tests did not see it, since apitest's anonymous client always sends `Origin`. | `internal/httpapi` (no builder of this follow-up owns it) | Workaround in B3's paths (2f2fca8): `baton enroll --request` sends `Origin: <--server>`, and the demo's device requests do too. Its consequence, verified: an agent whose `--server` is a loopback alias of the public URL (`http://127.0.0.1:8080` for `http://localhost:8080`) is refused `403 csrf_failed` with a browser's fix ("Reload the page…"), while every other command works from either name; the README says `--server` must be the public URL exactly (42662ea). A server that exempted `enrolment.request` (a device's operation, throttled and inert) would serve both. |
| F2 | **An approved operation's own events do not name the proposal.** The plan's section 2 says the approval's events name the proposal and proposer; `core.Cmd.Proposal` is set, but no handler or `Emit` copies it into, say, `config.changed`. `proposal.approved`, written in the same command, names the proposal, the proposer, the operation and the event (`result_seq`, `result_type`), and `audit verify` checks it. | `internal/core` or the handlers (B1) | Either stamp `proposal` and `proposed_by` on the command's events, or record in the plan that `proposal.approved` carries the link. The demo's step 5 asserts the link through `proposal.approved`. |
| F3 | Approving a `principal.create` proposal approved already is `400 validation_failed` (the handle is taken), not `409 request_closed`: the operation's own checks run before stage 7's proposal step. Nothing is applied either way. | core's stage order | None needed; the soak accepts both for that case. |
| F4 | `identity.IssueCode` for a machine that already holds a live code fails with `500 internal` (seen only with `collect_once` off, when `proposal.collect` asks twice). | `internal/identity` (B1) | A clear refusal would be better; unreachable with the guard on. |

## 7. Open points

| Point | Where | What is needed |
|---|---|---|
| F1 and F2 above | The coordinator | Ruled (R82f, R82g) and built in the fix round (section 10) |
| The names check against the owner's list | — | Waived by the owner (2026-10-10) |
| Raw outputs (the check-all log, the soak reports) are not committed | B3, the coordinator | As in slices 2a and 2b |

## 8. The integration run

**Verified by running, at fbf7aa0, whose code is 8e89988's** (fbf7aa0 and 407ba11 change only this document). It holds every builder's last code commit: B1's 2839689, B2's d7c4279 and B3's 8e89988. No builder committed during the run. It ran on 2026-10-12 from 21:25 to 22:10, in a `git archive` of fbf7aa0 unpacked into an empty scratch directory, not in the shared working tree. No other builder's job was running: at the start, `ps` listed only the owner's server. Every PostgreSQL step ran on its own throwaway 17.11 cluster through `scripts/with-postgres.sh`, with `BATON_REQUIRE_PG=1`, so a skipped PostgreSQL subtest would have failed.

`BATON_REQUIRE_PG=1 PG_BIN=/path/to/postgresql/bin scripts/check-all.sh` **passed every step but the last, in 2,646 s.** The names check stopped with "checknames: --repo is not inside a git work tree", because an unpacked archive is not a git work tree. A checkout on GitHub is one. Run next in the working tree at 342ff9c (clean, with fbf7aa0's code), `scripts/check-names --require-bundle` printed "skipped: list not available" and exited 3. check-all counts that as a warning, as in slices 1, 2a and 2b (the owner waived the names check).

```
Summary (2646 s):
  ok       gofmt and go vet (3 s)
  ok       with-postgres.sh self-test (2 s)
  ok       go test -race on both engines (469 s)
  ok       API suite on the real operations, both engines (246 s)
  ok       guard check (1409 s)
  ok       API drift (5 s)
  ok       web: npm ci, type-check, unit tests, build, guard cases (55 s)
  ok       build baton with the UI (1 s)
  ok       Playwright: install the browsers (1 s)
  ok       Playwright on SQLite (118 s)
  ok       Playwright on PostgreSQL (136 s)
  ok       slice 1 demo on SQLite (3 s)
  ok       slice 1 demo on PostgreSQL (3 s)
  ok       slice 2a demo on SQLite (3 s)
  ok       slice 2a demo on PostgreSQL (4 s)
  ok       slice 2b demo on SQLite (21 s)
  ok       slice 2b demo on PostgreSQL (21 s)
  ok       slice 2b follow-up demo on SQLite (14 s)
  ok       slice 2b follow-up demo on PostgreSQL (14 s)
  ok       soak on SQLite (59 s)
  ok       soak on PostgreSQL (53 s)
  FAILED   names check (6 s)      <- outside a git work tree; in one: "skipped: list not available", exit 3
```

- **The Go tests under `-race`, both engines.** Every package passed. The longest were `internal/ticket` at 441.0 s, `internal/identity` at 415.8 s and `internal/decision` at 412.0 s; `internal/proposal` took 126.7 s and `internal/cli` 42.6 s. In the rerun on the real operations, all ten packages passed, among them `internal/proposal` (51.8 s) and `internal/identity` (168.6 s).
- **The guard check.** First, each package's own tests passed with "0 PostgreSQL skipped": `internal/proposal` 46, `internal/identity` 276, `internal/cli` 73, `internal/client` 19, `internal/apitest` 33, `internal/core` 140 and `internal/decision` 173. Then it printed **"844 cases in 23 packages; every case as expected"**; slice 2b's last run had 736 cases in 22 packages. Four cases were marked ok\*: `read_detach` on SQLite, `text_validation` on PostgreSQL, and `supersede_once` on each engine. They are the same four as slice 2b's run, and none is the follow-up's. PostgreSQL's `read_detach` case failed on its behaviour ("uncancelled write: 503 busy … lost its database connection").
- **API drift**: "API drift: none; api/openapi.json and web/src/api/schema.d.ts match the registry".
- **The UI step** ran "Test Files 27 passed (27)" and "Tests 243 passed (243)", then "guard-check: 70 cases as expected"; slice 2b had 59. Among them were `ui_editor_insert_only`, `ui_editor_reuse`, `ui_md_task_no_input`, `ui_decide_unticked`, `ui_approve_ticks`, `ui_user_code_typed`, `ui_request_note_plain` and `ui_revoke_cascade`.
- **Playwright** printed "Running 185 tests using 4 workers", then **"185 passed (2.0m)" on SQLite and "185 passed (2.2m)" on PostgreSQL**; slice 2b had 145. The new specs, 40 to 46, are among them.
- **The demos** each ended "demo passed" on both engines. The follow-up demo's lines are section 3's, except for the user code and the port.
- **The soak**, seed 1 at 1,000 rounds:
  - SQLite: `{"pass":true,"engine":"sqlite","rounds":1000,"requests":17813,"commits":7346,"requests_per_s":354}`;
  - PostgreSQL: `{"pass":true,"engine":"postgres","rounds":1000,"requests":17839,"commits":7452,"requests_per_s":399}`.

  With section 4's batch, six seeds per engine have now passed 1,000 rounds each on this follow-up's soak.
- **The owner's server** on 8080 was the same process before and after, started on 12 October at 15:51. It answered `/readyz` with 200 at 21:25:42, before the run, and at 22:09:58, after it. No step used port 8080 or 8765.

## 9. How to rerun

```sh
PG_BIN=/path/to/postgresql/bin scripts/with-postgres.sh go test -count=1 ./internal/proposal ./internal/cli ./internal/client ./internal/apitest
PG_BIN=/path/to/postgresql/bin scripts/with-postgres.sh scripts/guard-check.sh ./internal/proposal ./internal/cli ./internal/client ./internal/apitest
scripts/with-postgres.sh --self-test
scripts/make-upgrade-fixture.sh --slice 2b
demo/slice-2b-followup.sh --engine sqlite
scripts/with-postgres.sh demo/slice-2b-followup.sh --engine postgres
go run ./tools/soak -engine sqlite -rounds 1000 -seed 101
scripts/with-postgres.sh go run ./tools/soak -engine postgres -rounds 1000 -seed 101
scripts/check-all.sh
```

## 10. Review: the fix round (2026-10-13)

**For the owner, first.** The review's two blockers are closed: an agent can no longer propose a machine for another agent (whose code it would then hold), nor a config change that lowers the human-only floor; both are refused when proposed, and again if an older proposal is approved. Every event an approval records now names the proposal and the agent that proposed it. Taking a scope away from a machine ends its live sessions at once. `propose` and `provision` start unticked on a request's card and each needs its tick; no grant gives either. A grant revoked without its cascade can be cascaded later, and the cascade also takes back roles a grant added. On the web you can now change a machine's scopes, `provision` included; the Decide badge counts waiting requests and proposals; dialogs ask before discarding typed text; and `/approve` says when a device missed its pickup. A device's `baton enroll --request` no longer needs to send an `Origin`. Of the 39 findings, 34 are fixed, 3 in part (r-10, r-12 and r-37, each saying what is left and why) and 2 declined with reasons (r-16, by ruling R86; r-39); the seven R82 rulings are all built.

The fixer applies the live review's 39 findings (r-01 to r-39, which check the [static security review](followup-static-review.md)'s S-01 to S-23 and the [UI critique](ui-critique-followup.md)'s C-01 to C-04 and others by running them) and the coordinator's rulings R82a to R82g ([rulings of 2026-10-13](coordinator-rulings-2026-10-13.md)), whether or not the review reports them. Each line says what was done, the test and guard that pin it, and the commit; a declined finding says why. Status "pending" means not yet worked.

| # | Finding (severity) | Ruling | Disposition | Test · guard | Commit |
|---|---|---|---|---|---|
| R82f | F1: `enrolment.request` without `Origin` accepted, a foreign `Origin` refused, `auth.login` unchanged; the CLI drops its workaround | R82f | Fixed. A spec flag, `OriginOptional`, set on `enrolment.request` only (the registry refuses it elsewhere): with neither `Origin` nor `Sec-Fetch-Site` the HTTP layer skips the same-origin check; any `Origin` that is not the server's, `null` included, or a cross-site `Sec-Fetch-Site`, is still `403 csrf_failed`. `baton enroll --request` and the demo's device requests send no `Origin`; the README no longer asks for the public URL exactly | `TestDeviceRequestNeedsNoOrigin` · `device_origin`, `csrf_origin`; `TestCookieWriteNeedsSameOrigin` (auth.login) unchanged; the CLI's `TestEnrollRequestPicksUpTheToken` checks no `Origin` is sent | this commit |
| r-01 | `machine.add` proposal for another agent (blocker) | R82a | Fixed. `proposal.create` refuses `422 not_proposable` (field `body.agent`) a `machine.add` whose agent is not the proposer, by handle, so the refusal tells nothing of other handles; the hook refuses one stored before the rule at approval, adding nothing. The card's line now ends "coord-1 collects its enrolment code" | `TestMachineProposalOnlyForProposer` · `proposal_own_machine` | this commit |
| r-02 | Floor-lowering `config.change` proposals (blocker) | R82b | Fixed. `workflow.FloorChanges` compares a proposed config with the one in force, kinds by name: a human-only move an agent could make, a field dropped from `human_only_fields`, `awaits_human` dropped, `answerable_by` widened to agents (or a new kind agents answer), a kind's roles, `delegable`, `auto_default`, ratification or `ratification_blocks` loosened, a `finding_decline` grant, `answers_need_web` off, `provisioning_grants` on. Any of them is `422 not_proposable` at `proposal.create`, naming three in the detail and every one that fits under `violations`, and again in the hook at approval, so a proposal stored before the rule applies nothing. Writing out a default, reordering kinds or tightening is proposable | `TestConfigProposalCannotLowerFloor` (a subtest per clause, `every_change`, `floor_kept` with the approval-time check) · `proposal_config_floor`; `TestFloorChanges` (workflow, pure) | this commit |
| r-03 | Approved command's events name the proposal (should-fix) | R82g | Fixed. `core.Cmd.Emit` adds `proposal` (the key) and `proposed_by` (the proposer's principal id) to the payload of every event an approving command records, `proposal.approved` included; `core.ProposalRef` carries the proposer's id. `proposal.approved` says `stamped: true`, and `audit verify` checks that such an approval's first event names it, and that every event naming a proposal names an approved one and its proposer; an approval recorded before the fix round has no `stamped` and is not held to it. This also settles F2 and X-12 | `TestApprovedEventsNameProposal` (config.changed, machine.added in the instance stream, proposal.approved; a direct change names none) · `proposal_stamp` (core's); core's `TestApprovalConsumesItsProposal` now relies on core's stamp | this commit |
| r-04 | `machine.update` narrowing ends live sessions (should-fix) | R82d | Fixed. When `machine.update` removes any scope, its Load locks the machine's live sessions' workspaces (`end_lock_order`) and its Apply ends them in the same command (`session.ended`, `end_reason` `scopes_narrowed`, a new `auth.EndScopesNarrowed`); `machine.updated` and the answer count them (`sessions_ended`). An added scope ends nothing and waits for the next session. The plan's section 2 line, the schema and the README say so | `TestMachineUpdateNarrowEndsSessions` (the answer and a write get `401 session_ended` at once; the next session has read only; widening ends nothing) · `machine_update_narrow` | this commit |
| r-05 | `propose` and `provision` unticked, server ticks (should-fix) | R82e | Fixed. `enrolment.approve` needs a `propose` and a `provision` tick, as it needs `decide`'s, whenever the grant holds them (the `confirm` enum gains both); on the card `initialGrant` starts all three unticked and each, once chosen, shows its warning to tick. The demo's step 2 ticks them; Playwright 42 checks they start unticked | `TestApproveNeedsTicks` · `scope_ticks`; `approvals.test.ts` (`initialGrant`) · `ui_decide_unticked` | this commit |
| r-06 | No grant gives `propose` (should-fix) | R82c | Fixed. `grant.create`'s and `provision.machine_add`'s scope enums are read, write and decide; `machineUseRules` refuses `propose` and `provision` whatever a grant stored before the fix names ("never given through a grant"); the grants page offers read, write and decide; plan sections 2 and 4 now say so | `TestGrantNeverGivesPropose` (the enums; a grant stored naming `propose` gives none; since the R88 round, a use sent below the schema reaches the grant rule, · `grant_no_admin`); `TestGrantDecideOnlyNamed` · `grant_decide` | this commit |
| r-07 | Cascade removes the roles a grant added (should-fix) | | Fixed. A member use that adds roles to a membership the grant did not make records them in `grant.used` as `roles_added`; a cascade takes back exactly those still held (`member.updated` naming the grant and `roles_removed`), counted in the answer's `roles_removed`; `audit verify` checks that each `roles_added` has the `member.updated` that added it | `TestGrantCascadeRoles` · `grant_cascade_roles` | this commit |
| r-08 | A later cascade (should-fix) | | Fixed. `grant.revoke` with `cascade` on a grant revoked already undoes what it made, recorded as `grant.cascaded` with the grant's own revocation unchanged; with nothing left, a repeat is terminal. `grant.get` counts what is still in place (`live_made`), and the grants page offers "Undo what it made" (cascade ticked and fixed) on any ended grant with something left, used up, expired or revoked | `TestGrantCascadeLater` · `grant_cascade_later`; Playwright 45's new test | this commit |
| r-09 | Proposer gone (should-fix) | | Fixed, the review's first option. A pending proposal whose proposer is disabled, no longer a member of its workspace, or holds no live (unrevoked, unexpired) machine listing it with `propose` reads `proposer_gone: true` on its row and card, and the hook refuses its approval `409 request_closed` (state `proposer_gone`) before anything applies; a human still denies it. The card shows "proposer gone" and a banner, and offers only Deny | `TestProposerGone` (machine revoked, principal disabled, member removed) · `proposer_gone` | this commit |
| r-10 | Global pending cap (should-fix) | | Fixed in part. The throttles and per-network cap count IPv6 per /48 (`auth.RequestKey`; IPv4 stays per /24), and the last 10 of the 50 pending places are kept for addresses seen before, so a flood from unseen networks no longer blocks a known device; a request whose address a local process named counts as unseen and by its peer (r-11). Not built: the Approve tab's "deny every pending request from this network", since rows carry no address and requests expire in 10 minutes; recorded for the polish batch | `TestRequestThrottleIPv6` · `throttle_48`; `TestPendingCap` · `pending_reserve` | this commit |
| r-11 | Address facts from a forwarding header (should-fix) | | Fixed, the review's first option. `--trusted-proxy` given sets `TrustedProxiesExplicit`; without it, an address a loopback peer names in a forwarding header carries that peer (`CredentialInput.Via`). Such a request keeps the address but records the peer (`via_proxy`), its card says "named by a local process at 127.0.0.1" (`client_address_via`) and reads it unseen, so approving needs the `new_address` tick; its throttle and pending cap count the peer, not the addresses it names. The API harness and the soak stand for a named proxy (explicit trust); one test uses the default. The README's agent-setup section says to name a real proxy | `TestForwardedAddressMarked` · `mark_via` | this commit |
| r-12 | Request retention, the note in the chain, SQL paging (should-fix) | | Fixed, the paging in part. `enrolment.requested` no longer carries the note (the row holds it); a new hourly job, `identity.request_sweep`, deletes requests that expired undecided more than 24 hours ago with their request codes, as bookkeeping (the plan's "nothing is swept" becomes this); denied and approved ones stay as a human's record. `enrolment.list` streams the rows in order, counting the visible ones for `total` and keeping only the page, so memory is the page's; the per-row visibility check, which reads each request's workspaces, keeps it from being a pure SQL `LIMIT` | `TestRequestSweep` (the note, two pages of expired, the sweep after 24 h, the checks) · `request_sweep` | this commit |
| r-13 | Request card's cross-workspace facts (should-fix) | | Fixed. The card's facts are the viewer's: `agent_exists` only for an agent in a workspace the viewer administers (an operator sees all), and never for a human's handle; otherwise a non-operator reads `agent_unknown`, the same whether or not the handle exists elsewhere; `agent_machines` lists only machines listing a workspace the viewer administers, counting the agent's others; `label_in_use` looks only there, and the approval's label tick follows the approver's card. The approval's own rules still use what exists (R54). The page reads an unseen agent as "not one you can see", which only Deny or an operator settles | `TestCardScope` · `card_scope`; `approvals.test.ts` (`agentCase`) | this commit |
| r-14 | Proposal read access on the web (should-fix) | | Fixed, the review's first option, as plan section 2 says ("Web: what the caller may approve"): `proposal.get` on the web applies `canApprove`, as `proposal.list` does, and anyone else gets the 404 of an unknown key, so a viewer or member no longer reads the body or the other workspaces a machine proposal names. `proposal.deny` keeps its 403 `access_required` for a member, as the plan's refusal table has it | `TestProposalLists` (a member and a viewer get 404, lead 200) · `proposal_read_scope` | this commit |
| r-15 | Collect after a reissue: 500 (should-fix) | | Fixed. `identity.IssueCode` refuses `409 request_closed` with state `code_reissued` when the machine already holds a live enrolment code (an admin's `machine.reissue_code`), naming that admin's code as the one to use; the admin's code is not voided. F4 is closed with it | `TestCollectAfterReissue` (and a keyed replay withholding the code) · `code_reissued` (its first failure is the 500 it restores, marked ok\*) | this commit |
| r-16 | Config diff's baseline (should-fix) | R86 | Declined here, by ruling R86: "X-07's server halves go to 2d, which builds `workflow.Diff`", and X-07's change is this one (the diff against `expected_version` in every state, a second "since then" diff on a stale card). Building it now would give the card a baseline 2d then replaces with its keyed diff. Meanwhile a stale card says so in a banner and cannot be approved (the approval is a version conflict that applies nothing), so the misleading diff cannot be acted on | — | — |
| r-17 | Scope widening through proposals (should-fix) | | Fixed, the review's second option: no machine proposal gives `propose` or `provision` (`422 not_proposable`, field `body.scopes`), at creation and approval, matching R82e and ruling 9; `decide` stays proposable (the demo's step 6). The card's line shows before and after: "Set machine box-a (impl-1)'s scopes from read, write to read, write, decide", and a `member.update` adds what the member holds now | `TestMachineProposalScopes` · `proposal_machine_scopes` | this commit |
| r-18 | Decide count ignores Approve (C-01, should-fix) | R83d | Fixed as R83d says: the app bar's Decide count adds the Approve tab's queue (pending requests and proposals) from the same query the tab reads (`useApproveQueue`), and `/decide` opens on Approve when Decide and Ratify are empty and something waits there. 2c's Needs me count builds on this | Playwright 42's new test (the badge reads 1 with a request waiting, and the Approve tab is chosen) | this commit |
| r-19 | Esc discards the editor's text (C-02, should-fix) | | Fixed. `ui/Dialog` takes `dirty`: Esc, × and a footer button marked `data-dialog-cancel` then ask "Discard your text? Keep editing · Discard", focused on Keep editing; Esc on the ask keeps editing. The entry composer, the move's field step, and the withdraw, amend and reopen dialogs pass it | Playwright 40's new test (Esc, × and Cancel each ask, keep the text, then Discard closes; an empty composer closes at once) | this commit |
| r-20 | Pickup deadline (C-03, should-fix) | | Fixed. `enrolment.get` gives an approved request's `pickup_by`, and once it passes unpicked reads `pickup_expired`; `/approve` stops polling at the deadline, says "box-k did not pick its token up by 10:52" and to reissue its code or revoke the machine on the Machines page, and the card's heading says "was approved" until the token is collected ("was let in" after) | `TestPickupExpired` · `pickup_expired`; `approvals.test.ts` (`requestState`); Playwright 42's new test (the browser's clock 20 minutes on) | this commit |
| r-21 | `provision` on the web (C-04, should-fix) | | Fixed. The Machines page has "Change scopes" (`machine.update`) on each live machine: the five scopes with what each does, `decide`, `propose` and `provision` each needing a tick when given, as on a request's card, and a note that taking one away ends the machine's live sessions (R82d). Add machine offers all five scopes. The grant form lists the grantee's machines in the workspace with their scopes, and says when none holds `provision` and where to give it | Playwright 45's new test (the warning, the tick, the machine's scopes after, the warning gone) | this commit |
| r-22 | Advertised undo key (C-25, should-fix) | | Fixed. The Send bar installs its own keys while shown: u undoes during the window, and Cmd or Ctrl+Enter sends when Send is allowed and the bar is the only one on the page (a card that takes the key itself, as a decision card does, comes first); the Approve batch's own u wiring is gone | Playwright 42's new test (u during a 4 s window leaves the request pending) | this commit |
| r-23 | "not in a web session" for a web human (nit) | | Fixed. `core.Actor.Describe` has a case for a human in a web session ("pat is signed in on the web"), and the two refusals say who the caller is not: "PA-D1 is addressed to lead; pat is not lead." (or "is not acting as reviewer" for a role) and "Only who could approve PA-P1 may deny it, and dev could not." | Pinned in `TestOthersMayAnswerSetting` (decision) and `TestProposalLists` | this commit |
| r-24 | Handle oracles (S-16, nit) | | Fixed. A `member.add` proposal is judged on its body alone: access `agent` only (a human's access is `not_proposable`, field `body.access`, whoever the handle names), and whether the handle exists is left to the approval, where a human reads it. A grant's use refuses a handle it does not cover in one form ("X is none of the agents the grant made and the agents it names") whether X names nobody, a human or another agent; a new agent's taken handle is refused without saying whose ("cannot be used for a new agent"), which any create must refuse | `TestMemberAddProposalHandles` · `proposal_handles_alike`; `TestUseAnswersHandlesAlike` · `handles_alike` | this commit |
| r-25 | Duplicate workspace keys (S-17, nit) | | Fixed. `enrolment.request` and `enrolment.approve` refuse a workspace named twice (`400 validation_failed`, field `workspaces`), and `byKey` counts a repeated key once | `TestRequestShape` · `request_shape` | this commit |
| r-26 | Bidi and controls in the note (S-18, nit) | | Fixed: the note refuses C0 and C1 control characters (tab and newline aside) and U+202A to U+202E and U+2066 to U+2069 (`400 validation_failed`, field `note`). The follow-up's golden size test now sends `<` where its escaped script had U+0001 | `TestRequestShape` · `request_shape` | this commit |
| r-27 | A denial names the admin (S-19, nit) | | Fixed: the device is told "A human denied …" with the reason, and `who_can` names no principal | `TestDenialNamesNoAdmin` · `denier_unnamed`; `TestApproveOnce` updated | this commit |
| r-28 | Pickup with binding off (S-20, nit) | | Fixed: the pickup itself is held to at least the requesting subnet; the binding `off` frees only the machine's token | `TestPickupBindingOff` · `pickup_subnet` | this commit |
| r-29 | Approving a void request (S-21, nit) | | Fixed: `enrolment.approve` refuses a request whose code is void with `409 request_closed`, state `void` | `TestApproveVoidRequest` · `approve_void` | this commit |
| r-30 | Provisioned machines' lifetime (S-22, nit) | | Fixed, without the optional ceiling. A machine made under a grant expires at the latest 90 days after the grant does, and then by default; a later `expires_in_days` is a broken limit (`grant_exceeded`, field `expires_in_days`). A grantor-set `machine_expiry_days` ceiling would need a new column and form field, left out: a human gives a longer-lived machine directly | `TestProvisionedMachineExpiry` · `provision_expiry` | this commit |
| r-31 | User code on approve (S-14, nit) | | Fixed: the user code is compared in constant time, a wrong one counts against the web session's misses, and a session past them waits (`429 rate_limited`) on approve as on `enrolment.get` and `.list` | `TestApproveCountsWrongCodes` · `approve_code_miss`; `TestApproveNeedsTheCode` updated | this commit |
| r-32 | Proposal card's `omitted` keys (S-12, nit) | | Fixed. `omitted` is now a named type in the schema (`diff_changes`, `diff_values_cut`, `body_bytes`), and the card and `bodyCut` read those names, so the type check pins them | The schema; `approvals.test.ts` (`bodyCut`) | this commit |
| r-33 | `user_code_prefilled` (S-13, nit) | | Fixed, the review's first option: the schema says the server records the tick in `enrolment.approved` but never requires it, since it cannot know where a code came from; the page still asks for it | The schema's doc (`api/openapi.json`) | this commit |
| r-34 | The workflow's `npx` and apt key (S-23, nit) | | Fixed. The workflow checks the PostgreSQL apt key's full fingerprint (`gpg --show-keys`) before trusting it, and installs Playwright's system dependencies with `npm ci` then `npx --no-install playwright install-deps`, so Playwright comes from the lockfile, integrity checked (its own `sudo apt-get` remains: it installs system packages). The fingerprint, B97B0AFCAA1A47F044F244A07FCC7D46ACCC4CF8, was read here from the key postgresql.org serves | actionlint 1.7.12: no output, exit 0 (not run on GitHub) | this commit |
| r-35 | Approver authority on the card (C-27, nit) | | Fixed. The request card knows the approver from the session: a non-operator facing a new agent is told "Creating the agent coord-1 needs an operator" and cannot choose Approve; a workspace the approver does not administer starts unticked, fixed and marked "not one you administer"; both are in `approveProblem`, so nothing waits out the 10-second undo to be refused | `approvals.test.ts` (`approverProblem`) · `ui_approver_authority` (UI guard check: 71 cases as expected) | this commit |
| r-36 | Revoke dialog's focus (C-32, nit) | | Fixed. The Revoke dialog focuses Why; Revoke stays enabled and an empty Why shows the field's error | Playwright 45's new test (focus, the error) | this commit |
| r-37 | Role typos (C-33, nit) | | Fixed in the grant form: it offers the role labels held in the workspace as choices and flags a label nobody holds ("Nobody here holds implmenter: check the spelling."). Not on the request card, whose roles name workspaces the card has no member list for: left to the polish batch, where owner-sync routes the critique's other findings; the server still takes any label, as `member.add` does | Playwright 45's r-21 test (the flag) | this commit |
| r-38 | Leaving the Approve batch (C-48, nit) | | Fixed with the same ask: "Back to the list" with unsent choices asks "Drop N choices, with the codes and reasons typed? Keep choosing · Drop them" | Playwright 44's new test | this commit |
| r-39 | The editor reuse test (R52, nit) | | Declined, with the review's own finding that no such text area exists today. A lint by label or name misfires on plain fields that share a markdown field's words by design (the hand-off's "Next steps", a decision's "Question"); the e2e alternative needs a list of every form that sends each markdown field, which is the manifest the unit test already checks, so it adds no independent check. Each manifest entry marked `none` says why. Recorded for the polish batch | — | — |

### What the fix round ran (2026-10-13)

Each line is a command run here, with what it printed. Go 1.27.1; PostgreSQL 17.11 (Homebrew) in throwaway clusters through `scripts/with-postgres.sh`; the same Apple laptop. No run used port 8080 or 8765; nothing listened on 8080 when the round began (00:54) or ended (03:45), so the owner's server was not running and was not touched.

- **While building,** each fix's package ran on both engines (`BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 …`) and each new guard was switched off by hand to see its test fail (`BATON_GUARD_OFF=<guard> go test -tags guardtest …`); the first failure of each is quoted in the guard check's output below. `scripts/with-postgres.sh scripts/guard-check.sh ./internal/proposal` after R82a and R82b: "39 cases in 1 packages; every case as expected".
- **The demo,** `demo/slice-2b-followup.sh --engine sqlite` and `scripts/with-postgres.sh demo/slice-2b-followup.sh --engine postgres` at ac5a4fa: "demo passed" on each; step 5 now reads "[5] a changed body: proposal_mismatch; as proposed: config.changed by lead naming PA-P1 and its proposer, proposal.approved naming PA-P1 and coord-1; again: request_closed".
- **The first integration run,** `BATON_REQUIRE_PG=1 PG_BIN=<pg>/bin scripts/check-all.sh` in a `git archive` of ac5a4fa, passed every step to the guard check ("908 cases in 23 packages; every case as expected") and the UI's ("Tests 248 passed (248)", "guard-check: 71 cases as expected"), then stopped at Playwright on SQLite: "5 failed", "188 passed (2.2m)". The causes, fixed in 2326522:
  - `10-machines` (desktop and phone): `getByLabel('Agent')` also matched the Add machine form's new `provision` label, "Adds machines and agents under a grant"; the spec now names the field exactly;
  - `43-approve-phishing` (desktop and phone): "198.51.100.7 · named by a local process at 127.0.0.1 · not seen before", the r-11 mark, since the end-to-end server trusted loopback only by default; it now names loopback with `--trusted-proxy`, as the API harness does;
  - `30-ticket-phone` (phone): choosing the composer's type, with nothing typed, made it ask before closing; it now asks only for typed text.
  The failed specs and every spec the round added then passed on SQLite against the working tree: "46 passed (27.2s)".
- **The integration run,** the same command in a `git archive` of 2326522 (whose code is the round's last; 483114c changes only this document), ran from 02:49 to 03:34:

  ```
  Summary (2703 s):
    ok       gofmt and go vet (2 s)
    ok       with-postgres.sh self-test (2 s)
    ok       go test -race on both engines (524 s)
    ok       API suite on the real operations, both engines (244 s)
    ok       guard check (1420 s)
    ok       API drift (5 s)
    ok       web: npm ci, type-check, unit tests, build, guard cases (32 s)
    ok       build baton with the UI (1 s)
    ok       Playwright: install the browsers (0 s)
    ok       Playwright on SQLite (113 s)
    ok       Playwright on PostgreSQL (154 s)
    ok       slice 1 demo on SQLite (3 s)
    ok       slice 1 demo on PostgreSQL (4 s)
    ok       slice 2a demo on SQLite (4 s)
    ok       slice 2a demo on PostgreSQL (4 s)
    ok       slice 2b demo on SQLite (20 s)
    ok       slice 2b demo on PostgreSQL (21 s)
    ok       slice 2b follow-up demo on SQLite (13 s)
    ok       slice 2b follow-up demo on PostgreSQL (14 s)
    ok       soak on SQLite (69 s)
    ok       soak on PostgreSQL (53 s)
    FAILED   names check (1 s)
  ```

  - The guard check: "908 cases in 23 packages; every case as expected" (844 before the round), each package's own tests first with "0 PostgreSQL skipped" (`internal/identity` 327, `internal/proposal` 89, `internal/core` 140, `internal/httpapi` 58, `internal/workflow` 47). Seven cases were marked ok\*: the four of slices 2b and the follow-up (`read_detach` on each engine, `text_validation` on PostgreSQL, `supersede_once` on each), and `code_reissued` on each engine, whose guard restores the 500 that r-15 removed, as its guard case says.
  - The UI: "Test Files 27 passed (27)", "Tests 248 passed (248)", "guard-check: 71 cases as expected".
  - Playwright: "193 passed (1.9m)" on SQLite and "193 passed (2.4m)" on PostgreSQL (185 before the round).
  - The soak, seed 1: `{"pass":true,"engine":"sqlite","rounds":1000,"requests":17943,"commits":7377,"requests_per_s":328}` and `{"pass":true,"engine":"postgres","rounds":1000,"requests":17800,"commits":7468,"requests_per_s":393}`.
  - The names check: "checknames: --repo is not inside a git work tree", since an unpacked archive is not one. In the work tree at 483114c, `scripts/check-names --require-bundle` printed "skipped: list not available" and exited 3. Waived by the owner, as before.
- **The soak, five more seeds per engine,** `soak -engine <engine> -rounds 1000 -seed <seed>` from a binary built at 483114c (PostgreSQL's under `scripts/with-postgres.sh`), every run "1000 rounds passed":

  | Engine | Seed | Requests | Commits | Wall (s) | Busy before the budget; internal errors; undeclared codes; violations; unexpected | Lock wait p50 / p90 / max (ms) |
  |---|---|---|---|---|---|---|
  | SQLite | 201 | 17,814 | 7,569 | 68 | 0; 0; 0; 0; 0 | 21.2 / 41.9 / 495.4 |
  | SQLite | 202 | 17,861 | 7,528 | 67 | 0; 0; 0; 0; 0 | 22.4 / 44.3 / 498.1 |
  | SQLite | 203 | 17,956 | 7,445 | 63 | 0; 0; 0; 0; 0 | 21.4 / 42.3 / 494.3 |
  | SQLite | 204 | 17,799 | 7,328 | 60 | 0; 0; 0; 0; 0 | 22.1 / 42.4 / 459.0 |
  | SQLite | 205 | 17,694 | 7,291 | 64 | 0; 0; 0; 0; 0 | 21.9 / 42.2 / 483.8 |
  | PostgreSQL | 201 | 17,748 | 7,594 | 48 | 0; 0; 0; 0; 0 | 12.6 / 31.4 / 496.5 |
  | PostgreSQL | 202 | 17,738 | 7,523 | 51 | 0; 0; 0; 0; 0 | 13.3 / 33.0 / 492.4 |
  | PostgreSQL | 203 | 17,806 | 7,666 | 53 | 0; 0; 0; 0; 0 | 12.7 / 31.9 / 494.8 |
  | PostgreSQL | 204 | 17,728 | 7,367 | 53 | 0; 0; 0; 0; 0 | 13.0 / 31.8 / 496.4 |
  | PostgreSQL | 205 | 17,632 | 7,496 | 48 | 0; 0; 0; 0; 0 | 12.5 / 31.6 / 455.6 |

**Inferred, not run.** The workflow's new key check and `npm ci` step were checked with actionlint (no output, exit 0) and the key's fingerprint against the key postgresql.org serves; the workflow has not run on GitHub. The owner's demo database was not read: a proposal pending there from before the round that the new rules refuse is refused when approved, and an approval recorded before R82g carries no `stamped` mark, so `audit verify` does not hold it to the stamp.

**Open after the round.** r-10's "deny every pending request from this network" and r-37's check of the request card's roles, for the polish batch; r-16's diff baseline for 2d (R86); r-39's lint, declined.

## 11. R88 round (2026-10-13)

**For the owner, first.** The confirmation's one blocker is gone: the on-demand screenshot test now answers the "Discard your text?" ask, captures it as a state of its own, and runs to the end, so every state ruling R53 lists is captured again, `/approve`'s expired state and the editor in the summary, move, raise and amend forms included. I looked at the images. The six small test gaps the confirmer listed are closed. And an operator, signed in on the web, can now list, read and deny any proposal in any workspace, even one they are not a member of, since operators act for the whole instance; approving still needs the operation's own access, so an operator who is not an admin of a workspace cannot approve its config change. That is the round's only product change. One thing for the polish batch: such an operator still sees Approve on a workspace proposal's card, and the server refuses it when sent.

Ruling R88 ([rulings of 2026-10-13](coordinator-rulings-2026-10-13.md)) asks for exactly three things, and this round did those and nothing else. Run on 2026-10-13 from 09:20, on the same Apple laptop; Go 1.27.1; PostgreSQL 17.11 (Homebrew) in throwaway clusters through `scripts/with-postgres.sh`. Nothing answered on 8080 when the round began or ended, and no run used port 8080 or 8765; the owner's demo data was not read.

| Item | What was done | Test · guard | Commit |
|---|---|---|---|
| The screenshot spec | After `editor-composer-preview`, Esc now waits for the ask (focused on Keep editing), captures `editor-composer-discard`, then Discard. Since R82e, `propose` starts unticked as `decide` does, so the first run showed the warnings state already "narrowed" and without propose's warning, and the narrowed step's untick of `propose` did nothing: the spec now ticks `propose` there too | `npm run e2e:screens`: 12 passed; 44 images per project and theme (38 before) | 55649d7 |
| `propose_scope`'s guard case | `TestProposeScope` is paired with core's `propose_scope` on both engines, beside `token_scope`, as plan section 7 pairs them | `propose_scope` (both engines) | cc62e94 |
| `ratification_blocks` | `TestFloorChanges` covers the clause: a kind whose pending ratification stops blocking is one floor change at `decision_kinds.process.ratification_blocks`; turning it on is none | Pure; with the clause removed by hand: "ratification_blocks dropped: []" | cc62e94 |
| `TestGrantNeverGivesPropose` | It now also sends the use to core itself, below the HTTP schema's enum that no request gets past, asking for `propose` and then `provision` under a grant stored naming `propose`: `403 grant_exceeded`, the `scopes` limit "propose is never given through a grant", and no machine | `grant_no_admin` (both engines); off: "a use asking for propose, past the schema: <nil>" | cc62e94 |
| `TestOthersMayAnswerSetting` | With the setting off, on requests addressed to pat, lead (not pat) sends a delegate's final (its plain answer to the same request is still `not_addressee`), a ratify (rev-1's final, `ratified_by` lead) and an override of rev-1's final | `others_may_answer` (unchanged); each case, made by hand to consult the setting, fails at its own line with `403 not_addressee` | cc62e94 |
| `TestAgentCannotApproveWithProposal/agent` | Wants `403 human_only` exactly; the `pass` guard row (core's checks off) still passes, since the hook's refusal is `human_only` too | `floor_op,cred_kind,access_level` pass; with `proposal_floor` also off, fail (both engines) | cc62e94 |
| The soak's rounds and the test-name line | Section 1 and section 4 point at the rounds measured again below. Plan section 7 now names `TestProposalKeyLocatesItsWorkspace` (in `internal/core`) | Below | cc62e94, this commit |
| Operators and proposals | `registry.Spec.OperatorReach`, set on `proposal.get` and `proposal.deny` (Validate refuses it off the proposal stream or where no web session sends the operation). For such an operation core lets a human operator in a web session (`Actor.ActsOnAnyProposal`) past stage 2a's membership 404, the access check and the member recheck under the lock; `proposal.list`, `.get` and `.deny` then admit an operator, or whoever could approve. The two summaries, `api/openapi.json`, `schema.d.ts` and plan section 2's rows say so | `TestOperatorReadsAndDeniesAnyProposal` · `operator_proposals` (both engines); `TestValidateOperatorReach` | 05ebee4 |

**`TestOperatorReadsAndDeniesAnyProposal`.** ops, an operator who is a member of no workspace, lists PA-P1 (a `config.change`) and PA-P2 (a `principal.create`), reads PA-P1 whole with its diff, and denies it: the card says denied by ops, and `audit verify` passes. Its approval of PA-P1, sent as `config.change`, is the 404 of a workspace it is not a member of, and PA's config does not move. PB's admin pat, who is no operator, and ops once lead takes its operator flag away, list nothing and get `404 not_found` from `proposal.get` and `proposal.deny`. With the guard off, it fails at "ops lists [PA-P2], want PA-P1 and PA-P2". Each part was also removed by hand on its own, and each made the test fail: the handler's operator case ("ops lists [PA-P2]"), core's reach ("proposal.get: 404"), and, for `proposal.deny`, the spec flag ("404"), the access check's exemption ("403 access_required … Writing in PA needs member, agent or admin access") and the recheck under the lock ("404"). An exemption added to `ReadCmd.Recheck` was taken out again before the commit, since only long-polls call it and none is on the proposal stream.

**Triage (ruling R90, written after this round's runs).** The failed checks this round met, each a tooling defect, none in the product:

| What failed | Kind | Evidence | Fix | The re-run that proved it |
|---|---|---|---|---|
| The confirmer's blocker: all six follow-up screens tests (three projects, two themes) timed out | Tooling: the spec was stale after r-19 | The confirmer's run at bf5e2c0: "6 failed, 6 passed (10.4m)", each at `zz-screens.spec.ts:434`, the "Discard your text?" ask holding the composer open | 55649d7: the spec answers the ask and captures it | `npm run e2e:screens`: "12 passed (1.2m)", 44 follow-up images per directory |
| The warnings state captured as already "narrowed", without propose's warning | Tooling: the spec was stale after R82e | Seen in the first run's `f03` to `f05` | 55649d7: the spec ticks `propose` as well as `decide` | The second run: "12 passed (1.2m)"; `f03` to `f05` show the request as asked, seven warnings |

### The screenshot pass

`npm --prefix web run e2e:screens` on SQLite, against the servers its fixtures start, with `BATON_E2E_BUILD=1` the first time (a fresh UI build) and `BATON_SCREENS` set to a scratch directory: "Running 12 tests using 4 workers", "12 passed (1.2m)", exit 0. The run after the propose tick: "12 passed (1.2m)" again, from 09:45:12 to 09:46:26. Each of the six directories, `<project>/<theme>` for the projects `screens` (Chromium, 1280×800), `screens-phone` (390×844) and `screens-webkit` (1280×800) and the themes `dark` and `light`, holds 44 follow-up images (`f01-…` to `f44-…`) beside 2b's 37. `BATON_SCREENS` defaults to `web/test-results/screens`. As in earlier rounds, the images are not committed.

| R53's state | Images |
|---|---|
| Code entry | `f01-approve-code`, `f02-approve-code-invalid` |
| Details with each warning: the code from a link, new address, label in use, new agent, binding off, `decide`, `propose` | `f03-approve-warnings`, `f04-approve-warnings-full`, `f05-approve-warnings-ticks` |
| Narrowed | `f06-approve-narrowed`, `f07-approve-narrowed-full`, `f08-approve-ready-to-send`, `f09-approve-sending` |
| Approved and waiting | `f10-approve-waiting` |
| Collected | `f11-approve-collected`, `f12-approve-collected-full` |
| Denied | `f13-approve-existing-agent`, `f14-approve-deny-reason`, `f15-approve-denied` |
| Expired | `f44-approve-expired` |
| R54's dead end | `f16-approve-blocked` |
| The proposal card: pending with its diff; ready; approved; the body as fields; denied; stale | `f21-proposal-config-diff`, `f22-proposal-config-diff-full`; `f23-proposal-ready`; `f24-proposal-approved`; `f25-proposal-member-fields`, `f26-proposal-machine-decide`; `f27-proposal-denied`; `f28-proposal-stale` |
| The Approve tab and its batch | `f17` to `f20` |
| "Others may answer"; the grants page | `f29`, `f30`; `f31` to `f36` |
| The editor: the composer (Write, Preview, the "Discard your text?" ask), the summary, a move, raise and amend | `f37-editor-composer-write`, `f38-editor-composer-preview`, `f39-editor-composer-discard`; `f40-editor-summary`; `f41-editor-move-dialog`; `f42-editor-raise-context`; `f43-editor-amend-context` |

**What I looked at.** Each of the 44 follow-up images in `screens/dark`, opened from one run or the other: `f01`, `f04`, `f07`, `f10`, `f11`, `f15`, `f16`, `f21`, `f24` to `f28` and `f39` to `f44` from the first, the rest from the second, whose only change is the warnings state (`f03` to `f05`). From the second run, also a sample of the other projects and themes: `f03` in `screens/light`, `f41` and `f44` in `screens-phone/dark`, `f39` in `screens-phone/light`, and `f43` in `screens-webkit/light`. Each shows its state as named: the expired card says "Expired at 09:52, unanswered: nothing was granted" and to have the device ask again; the ask reads "Discard your text? Keep editing · Discard" with Keep editing focused; the four editors show their toolbar and Write and Preview, with the amend form's context as typed. Noted, not changed (none is R88's):

- The first run's `f03` to `f05` showed the request badged "narrowed" before anything was narrowed: the spec's staleness above, now fixed.
- A full-page image taken after a scroll shows the sticky app bar or send bar part-way down (`f04`, `f07`, `f20`, `f22`), as 2b's do: an effect of full-page capture, not of the page.
- The grant reads "expires in 1 d" just after it is made (`f34`) and "expires in 24 h" after a reload (`f35`); on a stale card (`f28`) and R54's dead end (`f16`) the send bar keeps a dimmed Approve beside "deny it". For the polish batch.
- The stale card's diff is against the config in force, not the proposal's base: r-16, deferred to 2d by ruling R86, under its banner that approving applies nothing.

### What the round ran

- **The touched tests, both engines**, `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -run … -v` at the working tree that became cc62e94: "--- PASS: TestAgentCannotApproveWithProposal/postgres", "--- PASS: TestProposeScope/postgres", "--- PASS: TestGrantNeverGivesPropose/postgres", "--- PASS: TestOthersMayAnswerSetting/postgres" (and each `/sqlite`); `./internal/workflow` "ok".
- **Their guard cases by hand**, `BATON_GUARD_OFF=<guards> go test -tags guardtest -run <test>/<engine>`: `propose_scope` fails on both engines ("proposal.create: 201 … want a problem document"), as does `token_scope`; `floor_op,cred_kind,access_level` on `…/agent` passes, and with `proposal_floor` too fails on both ("config.change: 200 …"); `grant_no_admin` fails `TestGrantNeverGivesPropose` on both; `others_may_answer` fails `TestOthersMayAnswerSetting` on both ("decision.answer: 201 … want a problem document").
- **The product change's packages, both engines**, `BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 ./internal/proposal ./internal/core ./internal/registry ./internal/api ./internal/httpapi ./internal/app`: "ok baton/internal/proposal 92.772s", "ok baton/internal/core 135.953s", "ok baton/internal/registry 0.817s", "ok baton/internal/api 7.708s", "ok baton/internal/httpapi 85.360s", "ok baton/internal/app 35.605s". On the real operations (`BATON_APITEST_REAL=1`), `TestOperatorReadsAndDeniesAnyProposal`, `TestProposalLists`, `TestProposeScope` and `TestAgentCannotApproveWithProposal` passed on both engines. `operator_proposals` off: "ops lists [PA-P2], want PA-P1 and PA-P2" on each engine. `scripts/check-api-drift.sh` after `scripts/gen-api.sh`: "API drift: none; api/openapi.json and web/src/api/schema.d.ts match the registry".
- **The soak bites, again**, at 55649d7: `go build -tags guardtest ./tools/soak`, then `BATON_GUARD_OFF=<guard> soak -engine sqlite -rounds 300 -seed 5`, one run each, every one "SOAK FAILED":

  | Guard off | Round | First failure |
  |---|---|---|
  | `grant_count` | 109 | "grants used past their max_count: 1" (`used_count` 2 of `max_count` 1) |
  | `proposal_once` | 107 | "proposals approved, denied or withdrawn more than once: 1" (a `principal.create` approving PA-P4, decided already, applied) |
  | `approve_once` | 130 | "enrolment requests approved or denied more than once: 1" (an approval of a request denied already, applied) |
  | `request_single_use` | 128 | an unexpected answer: "machine.enroll by impl-2: machine_mismatch, not the answer this case calls for ([unauthenticated request_closed])" (a spent request code not refused) |

  The round varies from run to run with the same seed, since the soak's requests race: the confirmer's run at bf5e2c0 stopped at 54, 111, 127 and 251.
- **The integration run, once, end to end,** `BATON_REQUIRE_PG=1 PG_BIN=<pg>/bin scripts/check-all.sh` in the work tree at 55649d7 (clean; the round's last code commit), from 09:48 to 10:30, **exit 0 in 2,527 s**:

  ```
  Summary (2527 s):
    ok       gofmt and go vet (2 s)
    ok       with-postgres.sh self-test (2 s)
    ok       go test -race on both engines (472 s)
    ok       API suite on the real operations, both engines (228 s)
    ok       guard check (1338 s)
    ok       API drift (3 s)
    ok       web: npm ci, type-check, unit tests, build, guard cases (32 s)
    ok       build baton with the UI (1 s)
    ok       Playwright: install the browsers (1 s)
    ok       Playwright on SQLite (112 s)
    ok       Playwright on PostgreSQL (134 s)
    ok       slice 1 demo on SQLite (2 s)
    ok       slice 1 demo on PostgreSQL (3 s)
    ok       slice 2a demo on SQLite (2 s)
    ok       slice 2a demo on PostgreSQL (4 s)
    ok       slice 2b demo on SQLite (20 s)
    ok       slice 2b demo on PostgreSQL (21 s)
    ok       slice 2b follow-up demo on SQLite (13 s)
    ok       slice 2b follow-up demo on PostgreSQL (14 s)
    ok       soak on SQLite (65 s)
    ok       soak on PostgreSQL (57 s)
    ok       names check (1 s)
    warning: the names check was skipped: no list is available (BATON_REQUIRE_NAMES=1 makes this a failure)
  ```

  - The guard check: **"914 cases in 23 packages; every case as expected"** (908 before the round: the six new are `propose_scope` and `operator_proposals` on `TestProposeScope` and `TestOperatorReadsAndDeniesAnyProposal`, and `grant_no_admin` on `TestGrantNeverGivesPropose`, each on both engines, each failing first as quoted above). Each package's own tests first, with "0 PostgreSQL skipped": `internal/proposal` 92, `internal/identity` 327, `internal/core` 140, `internal/decision` 173, `internal/httpapi` 58, `internal/workflow` 47. The same seven cases as the fix round were marked ok\*: `read_detach` on each engine, `text_validation` on PostgreSQL, `supersede_once` on each, and `code_reissued` on each.
  - API drift: "API drift: none; api/openapi.json and web/src/api/schema.d.ts match the registry". The UI: "Test Files 27 passed (27)", "Tests 248 passed (248)", "guard-check: 71 cases as expected".
  - Playwright: "193 passed (1.9m)" on SQLite and "193 passed (2.1m)" on PostgreSQL. Every demo ended "demo passed", on both engines.
  - The soak, seed 1: `{"pass":true,"engine":"sqlite","rounds":1000,"requests":17899,"commits":7447,"requests_per_s":326}` and `{"pass":true,"engine":"postgres","rounds":1000,"requests":17832,"commits":7474,"requests_per_s":403}`.
  - The names check: "skipped: list not available", a warning, in a work tree; waived by the owner, as before.
  - Port 8080 gave no answer before the run or after it, so the owner's server was not running; no step used 8080 or 8765.

**Open after the round.** For the polish batch: the proposal card offers Approve to an operator who may read and deny a workspace proposal but not approve it, and the server refuses it when sent (the UI was not R88's to change); the grant's two wordings of the same expiry; the dimmed Approve beside "deny it" on a stale or blocked card. Unchanged from the fix round: r-10's and r-37's remainders for the polish batch, r-16 for 2d (R86), r-39 declined. Raw outputs (the check-all log, the soak reports and the screenshots) are not committed, as in earlier rounds.
