# Cross-plan consistency review

**Summary.** This review read every plan from the slice 2b follow-up to slice 5 side by side, with their rulings and appendix A to C. It looked for places where two plans define the same thing differently, or where one plan changes an interface that a later plan still uses in its old form. It found **42 findings: 3 blockers, 23 should-fix and 16 nits.** The three blockers:

- **No machine can get the `claim` scope (X-01).** Slice 3 requires the scope, but no plan says how an existing machine, a machine made under a provisioning grant, or the web's machine forms ever get it. After the owner's in-place upgrade, every agent would stop.
- **`inbound_ref`'s unique key cannot hold G-03's per-source events (X-02).** The key would also need changing again for slice 5's per-integration refs.
- **The lease voids the owner's example GitHub rule (X-03).** After slice 3, "PR opened moves to in-review" can never move a ticket that is in an active state, because the integration never holds a claim.

At the end are the shared names as the plans now stand, and the migration numbers this review proposes.

- **Status:** written on 2026-10-13 during a CPU hold. It reads documents and code only. Every import edge, byte figure and test outcome here is **inferred from the plan text and code, not run**. No `go list`, build or test was run.
- **Inputs:**
  - [follow-up](slice-2b-followup-plan.md) with its [results](slice-2b-followup-results.md);
  - [UI audit](ui-polish-audit.md) and [UI critique](ui-critique-followup.md);
  - [2c](slice-2c-plan.md);
  - [GitHub](github-plan.md) and its [security review](github-security-review.md);
  - [2d](slice-2d-plan.md);
  - [3](slice-3-plan.md), [4](slice-4-plan.md) and [5](slice-5-plan.md);
  - [brief coverage](brief-coverage.md);
  - [owner-sync](owner-sync.md), O1 to O11;
  - the [appendix](../phase-1/api-reference.md) and [design](../phase-1/design.md);
  - the code at 7b94a06 (`internal/registry/spec.go`, `internal/problem/codes.go`, `internal/app/importgraph_test.go`, `internal/workflow/config.go`, `internal/store/migrations/`, `web/src/App.tsx`, `demo/`, `scripts/check-all.sh`).
- **Severity:**
  - A **blocker** must change before the affected plan's contract commit. Either the plan as written cannot be built consistently with an earlier one, or an owner decision would silently stop working.
  - A **should-fix** changes the plan before that step is confirmed.
  - A **nit** is wording, a number, or a stale line.
- **Owner** names whose contract step takes the change.

## Findings at a glance

| Id | Severity | Finding | Owner |
|---|---|---|---|
| X-01 | blocker | The `claim` scope has no way to reach any machine | Slice 3 contract (with 4 and 5) |
| X-02 | blocker | `inbound_ref`'s key cannot hold per-source or per-integration events | GitHub contract |
| X-03 | blocker (owner) | After slice 3, O8's example rule never fires from an active state | Owner-sync, GitHub, slice 3 |
| X-04 | should-fix | Who closes an external wait by hand: three rules | 2c contract |
| X-05 | should-fix | The external condition outgrows C1's limit and 2c's never-cut cut | 2c, GitHub |
| X-06 | should-fix | Slice 5's generic inbound keeps the pre-R78a tuple and a 503 nobody retries | Slice 5 |
| X-07 | should-fix | One config proposal, two pages and three diffs | Follow-up fix round or 2d |
| X-08 | should-fix | App-bar counts: C-01, R63, a 2c cut line and slice 3's bell | 2c, slice 3 |
| X-09 | should-fix | 2c's "Approve in one tap" against R64 | 2c |
| X-10 | should-fix | FYI and "since I last looked" move one read marker | 2c contract |
| X-11 | should-fix | The board-leave age R77 put in 2d is not in 2d, and slice 5 depends on it | 2d contract |
| X-12 | should-fix | F2 is unruled, but 2d, GitHub and slice 4 assume its first option | Follow-up fix round |
| X-13 | should-fix | Migration numbers are ambiguous from 2d on | Every contract |
| X-14 | should-fix | The count of bookkeeping writes, and R78b's sentence | GitHub, 2d, 4, 5 |
| X-15 | should-fix | `core.Observe` is one hook with three users | GitHub contract |
| X-16 | should-fix | Import edges the fixed graph will refuse, and one cycle risk | 3, GitHub, 4, 5 |
| X-17 | should-fix | The 360-byte board card has four contributors and no ledger | 2c, GitHub, 3 |
| X-18 | should-fix | O1's 14 KiB core list is measured only in slice 5 | 2d, 3, 4 |
| X-19 | should-fix | Slice 3's staleness flags are unbudgeted in the never-cut set | Slice 3 contract |
| X-20 | should-fix | C4's one-screen arithmetic changes under F04 and slice 4, and nobody redoes it | Polish batch, 3, 4 |
| X-21 | should-fix | Every earlier demo breaks under slice 3's lease | Slice 3 |
| X-22 | should-fix | The GitHub step leans on slice 4's lint | GitHub, slice 4 |
| X-23 | should-fix | The mirror's issue title follows O8's first wording, not O9's planned default | GitHub contract |
| X-24 | should-fix | No builder owns `internal/httpapi` or `internal/config` in three plans | GitHub, 4, 5 |
| X-25 | should-fix | Export and restore ignore earlier plans' derived and bookkeeping tables | Slice 5 contract |
| X-26 | should-fix | G-06 checks against the "pending ledger", which slice 3 empties | GitHub contract |
| X-27 | nit | 2d's rule retargeting predates R78 | 2d |
| X-28 | nit | `/` as a route and as a key; "Your workspaces" links | 2c, 5 |
| X-29 | nit | `secret_key_missing` is 422, but G-25's inbound case is 503 | GitHub |
| X-30 | nit | Inbound and outgoing secrets share the `bt_wh_` prefix | GitHub, 5 |
| X-31 | nit | Problem-code names and statuses drift | GitHub, 5 |
| X-32 | nit | Event names drift from A1 and A10 | 2c, 4, 5 |
| X-33 | nit | The inbound route's shape differs in A2, GitHub and slice 5 | GitHub |
| X-34 | nit | Overlapping words: notices, notifications, grants, View, Project | 2c, 3, 5, polish |
| X-35 | nit | Two controls for `others_may_answer` | 2d |
| X-36 | nit | Playwright numbers | Polish, 4, 5 |
| X-37 | nit | Stale lines that will mislead a builder | Each plan |
| X-38 | nit | S3 through the outbound client against the "no outbound" tests | 4, 5 |
| X-39 | nit | Two rate limiters | Slice 3 |
| X-40 | nit | The secret table's owner columns | GitHub |
| X-41 | nit | `session_seq`'s key against `notice_seq` | Slice 3 |
| X-42 | nit | 2d's budget test names 12 KB | 2c, 2d |

## Blockers

### X-01 · blocker · The `claim` scope has no way to reach any machine

**Evidence.**
- `slice-3-plan.md:28`: `claim.take` needs the `claim` scope.
- `slice-3-plan.md:36`: an agent's summary, field or move write on a claimed or active ticket needs the live claim.
- `slice-3-plan.md:158` and R79 (`:226-228`): after the upgrade, "agents must claim them before editing".
- `internal/registry/spec.go:236-260`: token scopes are `read`, `write`, `decide`, `propose` and `provision`. There is no `claim`, `attach` or `import`.
- `design.md:230`: the design's scopes include `claim`, `attach` and `import`.
- `slice-2b-followup-plan.md:49`: a grant's ceiling allows scopes "of read, write, decide, propose".
- `slice-4-plan.md:166`: `attach` is given explicitly: "existing tokens lack it until `machine.update` adds it".
- `slice-5-plan.md:37`: `import` on a personal token.
- `slice-5-plan.md:46`: four of the core profile's twelve tools are claim tools.

**What disagrees.** Slice 3 makes the lease real and requires `claim`, but no plan says how any of these gets it:
- an existing machine;
- a machine made under a provisioning grant;
- an approved enrolment request;
- the web's *Add machine* and *Change scopes* forms (C-04, C-13).

On the owner's demo, upgraded in place (O4), every agent would get `scope_missing` on `claim.take`. It would then get `claim_required` on every summary edit or move of an active ticket. Agent work stops until a human edits each machine.

Slice 4 chose the explicit pattern for `attach`. The follow-up's grant ceiling cannot even name `claim` or `attach`, so a machine made under a grant could never claim. That ceiling also lists `propose`, which the follow-up's own ruling 9 forbids a grant to give.

**Change.** Slice 3's contract picks one rule for the three later scopes. It records the rule in design.md's "Changes since approval" and in owner-sync.
- **Recommended:** `write` implies `claim` on machine tokens. A lease guards writes; it is not a new power. `attach` and `import` stay explicit, as slices 4 and 5 say. This departs from the explicit precedents of `decide` (2b) and `attach` (slice 4). It is recommended only because, unlike those two, a missing `claim` stops every agent's ordinary writes, not just a new ability.
- **If `claim` must be explicit:** the upgrade says how it is given. That means `machine.update` per machine, a README step, and the demo's agents updated in the upgrade itself.

Either way:
- `Scope.Token()`, the grant ceiling's scope list (minus `propose`), enrolment-request scopes, `SCOPE_WORDS` and the machine pickers learn `claim` and `attach`.
- A test proves that a machine made under a grant can claim.

### X-02 · blocker · `inbound_ref`'s key cannot hold per-source or per-integration events

**Evidence.**
- `github-plan.md:72`: `inbound_ref` is unique on (ws, ref, event).
- `github-security-review.md:98-103` (G-03): every tuple carries its source; a run or check wait must name one; `checks.all` is an aggregate over every suite on a head.
- `github-security-review.md:433-447`: `InboundTuple` gains `Source`, `Trigger`, `Head` and `Trusted`.
- `github-plan.md:274` (R78a): these land in B1's contract commit.
- `slice-5-plan.md:58`: refs keyed by integration, old rows given the GitHub one.
- `api-reference.md:168` (A5): `wait.add` checks against "the newest inbound event already recorded for that ref".

**What disagrees.** With (ws, ref, event) unique, two check apps' `checks.completed` on one head overwrite one row. A fast app's `success` would replace CI's `failure`. G-03's per-source matching and A5's arrived-first check then cannot both hold. `checks.all` also needs per-suite state for a head, and no table in the plan holds it. Slice 5 then changes the key again, with a backfill.

**Change.** The GitHub step's `09001_inbound.sql` defines:
- `inbound_ref` unique on (ws, `integration_id`, ref, event, `source`), with `source` empty for pull requests and pushes;
- `trigger`, `head` and `trusted` columns;
- per-suite rows, or a small `check_suite_state` table, from which `checks.all` is derived.

Slice 5's `NN005` then only adds generic integrations, with no rekeying.

### X-03 · blocker (owner) · After slice 3, O8's example rule never fires from an active state

**Evidence.**
- `api-reference.md:22` (A1): "an agent needs the live claim when the ticket is claimed or in an active state".
- `slice-3-plan.md:36`: stage 8 enforces this for moves.
- `slice-3-plan.md:79`: "the lease does" bind GitHub's rule moves.
- `github-plan.md:58`: the example rule `{when: pr.opened, move_to: in-review}`.
- `github-plan.md:62`: on Basic, opened-to-in-review is already always refused.
- `github-plan.md:226`: the risk row names only "claimed tickets".
- `github-plan.md:238` (ruling 5) and G-11: the integration principal never holds a machine, session or claim.
- Owner-sync, the O8 row: "PR opened moves to in-review".

**What disagrees.** The integration moves tickets as an agent. Once slice 3 lands, every `pr.opened` rule is refused `claim_required` when its ticket is in an active state, which is the normal case (`in-progress`). This holds on every workflow, not only for claimed tickets. Each refusal becomes a *Check* row (R70), so the owner's own example becomes a steady trickle of *Check* rows. `pr.merged` from `approved` still works while the ticket is unclaimed.

**Change.**
- Owner-sync records, as a reversible default under O8, that rules move tickets only from non-active states, such as "PR opened" from `ready` or a review state. The README's rule presets say the same.
- The GitHub step's `config.validate` warns about a rule whose `from`, or any state it can start from, is in the active category. After slice 3 it refuses such a rule, as G-06 refuses others.
- No lease bypass is proposed: ruling 7 (`github-plan.md:240`) rules one out.

## Should-fix

### X-04 · should-fix · Who closes an external wait by hand: three rules

**Evidence.**
- `api-reference.md:165` (A5): "By a human or the integration".
- `slice-2c-plan.md:24`: "external by a human or an agent acting as `integration`".
- `github-security-review.md:424` (G-25): once a workspace is connected, a wait on its repository is closed by hand only by a human, and the integration principal never acts by hand. Accepted by R78e (`github-plan.md:278`).
- `github-security-review.md:225` (G-11): a squatted principal holding role `integration` "lets close any external wait by hand".

**Change.** 2c builds the `external` row as "a human" only, since no 2c test needs the role close: demo step 6 closes the wait as `lead`. `wait_party` and `external_close` assert that an agent acting as `integration` gets `not_wait_party`. 2c's contract updates A5's row.

### X-05 · should-fix · The external condition outgrows C1's limit and 2c's never-cut cut

**Evidence.**
- `api-reference.md:356` (C1): a wait condition holds at most 200 characters.
- `slice-2c-plan.md:93`: the never-cut waits row cuts the condition to 100 characters.
- `github-security-review.md:128-131` (G-05): a full 40-hex SHA is required.
- `github-security-review.md:98-99` (G-03): `source` is `workflow:<path>` or `check:<app>/<name>`.

**What disagrees.** A condition such as `{"ref":"sha:<40 hex>","event":"checks.completed","status":"success","source":"workflow:.github/workflows/ci.yml"}` is about 130 characters. Cutting it at 100 drops the source, which is the field G-03 makes decisive, from the very view an agent resumes from. A long workflow path or check name can pass 200.

**Change.**
- The GitHub contract caps `source` at 100 characters and raises C1's stored limit to 300 for external conditions.
- 2c's never-cut waits row renders an external condition as fixed fields within the same 1,500 bytes, rather than cutting the JSON at 100: event, status, a 12-hex ref prefix and the source cut to 40.
- Golden sizes re-run with a maximal external condition.

### X-06 · should-fix · Slice 5's generic inbound keeps the pre-R78a tuple and a 503 nobody retries

**Evidence.**
- `slice-5-plan.md:32`: tuples `{event, ref, status, url, at}`, answered 202.
- `github-plan.md:274` (R78a): the tuple's new shape.
- `github-plan.md:275` (R78b): a verified delivery that cannot be recorded answers 503, "and GitHub's own redelivery retries it".
- `github-security-review.md:244-246` (G-12): replies are opaque, and slice 5's endpoint follows suit "unless its callers are always Baton members".
- `github-security-review.md:132` (G-05): the generic adapters keep short SHAs unless the coordinator rules otherwise.

**Change.** Slice 5's contract:
- defines the generic tuple as R78a's `InboundTuple`. `Source` is required for run and check events. `Trusted` is true for a signed sender. `Head` is filled when a full SHA is given.
- names the delivery-id header that keys idempotency;
- adopts G-12's opaque replies;
- shows the signed `curl` example retrying on 503 with the same delivery id, because a CI job does not redeliver as GitHub does;
- rules on G-05 for generic refs. Full SHAs are recommended, to keep one rule.

### X-07 · should-fix · One config proposal, two pages and three diffs

**Evidence.**
- `slice-2b-followup-plan.md:38`: `proposal.get` returns a diff (path, before, after) and `stale`. `/p/:key` is built (`web/src/App.tsx:47`).
- `slice-2c-plan.md:227` (R64): an *Approve* row opens "the same first-class detail the follow-up built".
- `slice-2d-plan.md:116`: an *Approve* row for a config proposal opens `?proposal=PA-P7` in the editor, diffed "against the current config from `config.validate`".
- `slice-2d-plan.md:126`: `ui/Diff.tsx` "(which the follow-up's proposal card adopts)".
- `slice-2d-plan.md:209-210`: `workflow.Diff` with keyed paths such as `states.in-review.label`.
- `ui-critique-followup.md:64` (C-28): the diff should be against the version `expected_version` names, in every state, from config history.
- `ui-critique-followup.md:65` (C-29): proposals need a `current` field.

**What disagrees.**
- The polish batch fixes C-28 server-side against `expected_version`. 2d then diffs against the current config, which C-28 shows misleads once the config moves.
- The two diffs key paths differently: `columns.in-review` and `labels[2]` against `states.in-review.label`.
- One proposal gets two detail pages with two baselines.

The polish batch cannot build any of this: it owns `web/` only. Owner-sync sends just C-01 to C-04 to the follow-up's server-side fix round, so the server halves of C-28 (`internal/proposal`) and C-29 (`current` on `proposal.get`) have no builder.

**Change.**
- The follow-up's fix round takes the server halves of C-28 and C-29 beside C-01 to C-04, or 2d's contract takes them. The "one diff" rule is written into that plan, not the polish batch's.
- One diff function. `workflow.Diff`, in 2d's keyed shape, is pulled forward into that server fix.
- `proposal.get` returns that diff against `expected_version`. A stale proposal adds a second "since then" diff.
- `/p/:key` stays the one detail page (R53, R64). For `config.change` it links to the editor's proposal mode, and 2d's `?proposal=` is reached from there, not from *Approve* rows.

### X-08 · should-fix · App-bar counts: C-01, R63, a 2c cut line and slice 3's bell

**Evidence.**
- `ui-critique-followup.md:37` (C-01): add the *Approve* queue to the Decide badge. Owner-sync routes this fix to the follow-up's fix round.
- `slice-2c-plan.md:226` (R63): "one count, Needs me's, not a second badge beside it".
- `slice-2c-plan.md:197`: a cut line, "the follow-up's requests in *Approve* (they stay on `/decide`)".
- `slice-3-plan.md:104`: a bell with its own count, "Notifications, 3 new".

**What disagrees.** If 2c takes that cut line, Needs me's single count drops machine requests and proposals. That is C-01's broken state again: a 10-minute request can expire unseen. Slice 3's bell is a second badge, which R63 rules out.

**Change.**
- 2c deletes that cut line. If it is ever taken, C-01's *Approve* count still joins the one count.
- Slice 3 either folds the bell's unread count into Needs me's count, leaving the bell unnumbered, or a coordinator ruling amends R63 to name the bell as the one exception.

### X-09 · should-fix · 2c's "Approve in one tap" against R64

**Evidence.**
- `slice-2c-plan.md:101`: "*Approve* in one tap through `MoveFlow`".
- `slice-2c-plan.md:227` (R64): "never a one-tap approval from a summary line", for an enrolment request, a proposal "or an approval wait".
- R53: the approval page is first-class.

**Change.** 2c's section 6 reads: "*Approve* opens the detail: `MoveFlow` for an approval wait; `/approve/:id` or `/p/:key` for the follow-up's items." `e2e/47-needs-me` asserts that no row approves without opening its detail.

### X-10 · should-fix · FYI and "since I last looked" move one read marker

**Evidence.**
- `api-reference.md:574` (E2): `read_marker` scopes are workspace or ticket.
- `api-reference.md:423` (C3): "since I last looked" uses the workspace marker, moved by *Mark all seen*.
- `slice-2c-plan.md:38`: `read_marker.set` with scope `workspace` for FYI, or `check`.
- `slice-2c-plan.md:61`: `check` holds a time, at ws 0.
- `slice-3-plan.md:40`: the bell's marker scope is `notify`.
- `slice-5-plan.md:29`: "net change per ticket since 2c's read marker".

**What disagrees.** FYI's *Dismiss* (2c) advances the workspace marker, which empties slice 5's "Since I last looked". Slice 5's *Mark all seen* empties FYI. The table's scopes are defined across three plans, some counting sequences and one counting time.

**Change.** 2c's `08005_read_marker.sql` declares the whole set now, with each scope's unit:
- `workspace`: C3's since-I-last-looked;
- `ticket`;
- `fyi`: 2c's FYI section;
- `check`: a time;
- `notify`: slice 3's bell.

FYI uses `fyi`. Later slices then add no marker migration.

### X-11 · should-fix · The board-leave age R77 put in 2d is not in 2d, and slice 5 depends on it

**Evidence.**
- `brief-coverage.md:443` (R77): "A board setting in the workflow editor, 7 days by default", assigned to 2d.
- Owner-sync, the "Brief coverage checked" row: "a configurable board-leave age in 2d".
- `slice-2d-plan.md`: no such setting. Line 252 treats "the board's 7-day rule" as a constant. The plan predates R77.
- `slice-5-plan.md:219`: the archive age is "never below 2d's board-leave age". Line 104 shows it "beside 2d's board-leave age".

**Change.**
- 2d adds a config field, for example `board.leave_after_days`, read as 7 when absent (R36). It sits on the editor's *States and columns* tab.
- `board.get` honours the field, and a golden test covers it.
- Slice 5's `archive_after_days` validation names that field.

### X-12 · should-fix · F2 is unruled, but 2d, GitHub and slice 4 assume its first option

**Evidence.**
- `slice-2b-followup-results.md:139` (F2): an approved operation's own events do not name the proposal. Two options are offered.
- `brief-coverage.md:386`: F2 awaits a ruling. None is recorded in `docs/phase-2/`.
- `slice-2d-plan.md:30`: `config.changed` adds "the follow-up's `proposal`".
- `slice-2d-plan.md:47`: `ticket.state_remapped` names the proposal and its proposer.
- `slice-2d-plan.md:169`: the demo asserts that `config.changed` names PA-P1 and `coord-1`.
- `github-plan.md:153` and `slice-4-plan.md:157`: demo steps approving proposals.

**Change.** The coordinator rules on F2 before 2c's contract. The recommended ruling is the first option: core stamps `proposal` and `proposed_by` on every event of an approving command, from `Cmd.Proposal`, and `audit verify` checks it. That is what 2d, the GitHub step and slice 4 already assume.

### X-13 · should-fix · Migration numbers are ambiguous from 2d on

**Evidence.**
- `internal/store/migrations/`: 07000 to 07003 are built.
- `slice-2c-plan.md:63`: 08000 to 08006.
- `github-plan.md:80`: 09000 to 09004.
- `slice-2d-plan.md:57`: `<n>_session_seq.sql`, "numbered above the GitHub step's last migration".
- `slice-3-plan.md:59`: `<n>` to `<n+4>`, above 2d's.
- `slice-4-plan.md:61`: "the next thousand above slice 3's last".
- `slice-5-plan.md:63`: `NN000`, the next thousand above slice 4's.

**What disagrees.** 2d's "above 09004" reads as 09005, inside the GitHub step's thousand. That number may be needed by R78's changes (G-03's suites, G-06's rule ids, G-16's visibility pin, G-21's mirror filter). Slice 3's numbers then follow from an unknown base.

**Change.** Fix the numbers now (table below):
- 2c: 08000 to 08006.
- GitHub: 09000 to 09004, amended in place for R78 since none is released; anything more from 09005.
- 2d: 10000.
- Slice 3: 11000 to 11004.
- Slice 4: 12000 to 12003.
- Slice 5: 13000 to 13009.

Each contract pins the earlier thousands (R55).

### X-14 · should-fix · The count of bookkeeping writes, and R78b's sentence

**Evidence.**
- `design.md:49`: four writes outside `execute`: the touch tables, the security-event stream, `credential.failed_attempts` and the setup link's credential row ("the fourth").
- `github-plan.md:73-76`: `inbound_seen` is written in the command; `rule_job` and `outbound_job` are "marked done as bookkeeping"; `outbound_call` is bookkeeping kept 30 days.
- `github-plan.md:275` (R78b): "I1's list of writes outside `execute` does not grow".
- `slice-2d-plan.md:268` (R76): `session_seq` is "the fifth".
- `slice-4-plan.md:45`, `:53` and ruling 14: thumbnails and `blob_job` are bookkeeping.
- `slice-5-plan.md:57`, `:60` and ruling 4: webhook deliveries, `export_log` and `search rebuild`.

**What disagrees.** The GitHub step's worker writes `outbound_call` and job state outside any command. So the list grows in the GitHub step, before 2d. R78b meant only G-08's rejected inbox. `session_seq` is then at least the sixth.

**Change.**
- The GitHub contract adds its writes to design section 1's list and to the I1 test. R78b is reworded to "no inbox".
- R76 says "a further bookkeeping write".
- Slices 4 and 5 add theirs the same way.
- The table below numbers them in build order.

### X-15 · should-fix · `core.Observe` is one hook with three users

**Evidence.**
- `github-plan.md:205`: `func Observe(fn func(c *Cmd, ev []EventIn) error)`, with "integration queues outbound_job rows".
- `slice-2d-plan.md:232`: a remap queues the mirror update through that hook.
- `slice-4-plan.md:98`: a redaction re-publishes "through the GitHub step's observer".
- `slice-5-plan.md:198`: `search` is "registered through `core.Observe`".

**What disagrees.** Written with a single function argument, like `UseProposals`, a second registration would silently replace the first. Slice 5's search would then disable the mirror, or the reverse.

**Change.** The GitHub contract makes `Observe` additive, for example `Observe(name string, fn …)`. Observers run in app's module order, each one fail-closed. A test lists them: integration, then search. A duplicate name panics at start.

### X-16 · should-fix · Import edges the fixed graph will refuse, and one cycle risk

All of this is inferred from plan text; `go list` was not run.

**Evidence.**
- `internal/app/importgraph_test.go:22-58`. `lint` is a leaf. `core` imports only store, canon, clock, problem, registry, lint and watermark. Features import each other only as listed, and an unplaced package fails the test.
- `slice-3-plan.md:171-183`: `HolderFunc` returns `*api.Holder` and is passed to `core.UseHolder`.
- `slice-3-plan.md:187`: httpapi reads `notice.For`.
- `github-plan.md:23`: `integration.enable` creates a principal and a member.
- `github-plan.md:34`: a link "takes `ext_ref` and its status from there", that is, from `inbound_ref`.
- `github-plan.md:217`: the edges include integration → link.
- `slice-4-plan.md:180`: `lint.ForWorkspace(…, q store.Queryer, …)`.
- `slice-4-plan.md:185-186`: `textstore.Register`, called from every package that stores text.
- `slice-5-plan.md:36` and `:198`: OIDC sign-in in `auth`, and the declared edges.

**What disagrees.** These edges are needed by the plan text but missing from its edge lists:

| Edge | Plan |
|---|---|
| core → api | Slice 3 |
| httpapi → notice | Slice 3 |
| integration → identity | GitHub |
| lint → store | Slice 4 |
| Every text-owning package → textstore | Slice 4 |
| oidc and auth, unplaced | Slice 5 |
| search → textstore, and the packages it indexes | Slice 5 |

If `link` reads `inbound_ref` through `integration`, then link → integration closes a cycle with integration → link.

**Change.**
- Each contract adds its edges to `importgraph_test.go`.
- Slice 3 defines `Holder` in core, so core never imports api, and passes notices to httpapi through a deps slot.
- The GitHub step gives `link` a hook (`link.UseExternal`, like `wait.UseExternal`). Never link → integration.
- Slice 5 places oidc → auth, and auth never imports oidc.

### X-17 · should-fix · The 360-byte board card has four contributors and no ledger

**Evidence.**
- `api-reference.md:388`: a list row holds at most 360 bytes.
- `slice-2c-plan.md:95`: the card adds the first open wait's kind.
- `github-plan.md:116`: "A 30-byte chip; the title cut first (headroom inferred from code, not run)".
- `slice-3-plan.md:94`: "Holder, lease and flags as enums; titles cut first".

**Change.**
- 2c's contract measures today's card at the write limits and records a ledger in C2: the fixed fields, then each slice's share (2c's wait kind, GitHub's 30 bytes, slice 3's holder, lease and flags).
- The ledger gives the title a floor, for example 60 bytes.
- Each slice's golden test asserts that floor. A slice that cannot fit cuts its own field, never the title below the floor.

### X-18 · should-fix · O1's 14 KiB core list is measured only in slice 5

**Evidence.**
- Owner-sync O1: a core MCP profile under 14 KiB.
- `slice-5-plan.md:46`: core's twelve tools.
- `slice-5-plan.md:88`: "The cap never rises".
- `slice-5-plan.md:204`: "two of its tools grew after the spike's 13,974 bytes".
- `api-reference.md:409-411`: core measured at 13,974 bytes. `decision_raise` (2,735), `handoff_write` (2,404) and `entry_append` (1,895) are among the largest tools.
- Slices that grow those tools:
  - `slice-2d-plan.md:26`: `handoff.write` takes `summary` and `transition`.
  - `slice-3-plan.md:29-34`: `claim.renew` takes `progress`; `handoff.write` takes `release` and `park`.
  - `slice-4-plan.md:42-43`: `template` on `entry.append` and `decision.raise`, and attachment references.

**Change.** From 2d's contract on, every contract runs a schema-size golden over the twelve core operations' input schemas, or `tools/toolsize` once it exists, and reports the total against 14,336 bytes. A slice that crosses the cap applies slice 5's trim order at that point, not in slice 5.

### X-19 · should-fix · Slice 3's staleness flags are unbudgeted in the never-cut set

**Evidence.**
- `slice-2c-plan.md:97`: 2b's never-cut model includes `flags` at 1,520 bytes, absent from C1. 2c caps `fields_missing` at 10 names.
- `slice-2c-plan.md:224`: R61.
- `slice-2d-plan.md:89`: "2d adds no never-cut part".
- `slice-3-plan.md:18` and `:89`: staleness flags are in scope; the claims block is 2,350 bytes, and "an overrun cuts the block itself".
- `api-reference.md:372`: C1's claims row holds only "the active claim's flags".

**What disagrees.** The ticket-level flags (stale, unheld, stranded, parked, self-reviewed, no substantive change) are in neither C1's claims row nor 2c's capped `flags`. If they land in the never-cut `flags` object, they spend bytes no plan reserved.

**Change.** Slice 3 carries the ticket flags as a fixed list of enums inside the claims block's 2,350 bytes, or budgets them explicitly against R61's figure. `TestGoldenSizes3` asserts that the whole never-cut set fits within R61's cap with every flag set.

### X-20 · should-fix · C4's one-screen arithmetic changes under F04 and slice 4, and nobody redoes it

**Evidence.**
- `api-reference.md:433` (C4): notes take 1 line.
- `api-reference.md:446-451`: the left column uses 32.5 of 36 lines, in two columns of about 600 pixels.
- `ui-polish-audit.md:50` (F04): notes become a full-width *Description* row clamped to about 8 lines, with summary and side columns at 2fr and 1fr.
- `brief-coverage.md:453` (R77's risk): the description block "stays inside C4's line budget".
- `slice-4-plan.md:120`: an image in the summary is a one-line thumbnail chip.
- `slice-3-plan.md:96`: S8 re-runs with the lease line.

**What disagrees.** F04's fix, as written, does not stay inside C4's budget. Slice 4's thumbnail chips then add lines inside notes.

**Change.**
- The polish batch's F04 fix writes the new C4 arithmetic into the appendix: lines for notes, column widths and lines spare. It keeps S8 green (`e2e/25`, `e2e/36`).
- Slice 4 counts each thumbnail chip as one of notes' lines inside that clamp.
- Slice 3 re-runs the arithmetic with the lease line.
- The appendix stays the one copy of the table, updated in each contract.

### X-21 · should-fix · Every earlier demo breaks under slice 3's lease

**Evidence.**
- `scripts/check-all.sh:165-172`: every slice's demo runs on the current build.
- `demo/slice-2a.sh:332-416`: box-a moves PA-7 through ready, in-progress and in-review without a claim. It fails first at line 334: Basic's `ready → in-progress` edge carries `requires_claim`, and line 336 asserts that the guard is still pending, which slice 3 makes false.
- `slice-2d-plan.md:162-165`: demo step 4, in which box-b edits the summary and moves PA-7 from the snapshot alone.
- `slice-3-plan.md:36` and `:164-166`: slice 3's B3 owns the demo and the scripts, but lists only slice 3's demo.

**Change.** Slice 3's work packages add one of two fixes:
- update each earlier demo (2a, 2b, the follow-up, 2c, GitHub, 2d) to `claim.take` before an agent writes to an active ticket; or
- run each demo in `check-all.sh` against its own confirmed commit.

The same sweep covers apitest fixtures and Playwright specs that write as agents.

### X-22 · should-fix · The GitHub step leans on slice 4's lint

**Evidence.**
- `github-plan.md:224`: a pasted token is refused by `known-key-prefix`.
- `github-security-review.md:457`: lists that among "what the plan already gets right".
- `github-security-review.md:213-215` (G-10): branch names are checked "against the workspace's current lint".
- `github-security-review.md:298` (G-15): the mirror re-lints "against the workspace's current rules".
- `slice-1-plan.md:376`: `known-key-prefix` waits for slice 4.
- `slice-4-plan.md:22` and ruling 7: workspace rules, and the ruleset that adds `known-key-prefix`.

**What disagrees.** The GitHub step comes two slices before slice 4. Until then, a pasted GitHub token is not refused, and G-10 and G-15 check only the default rules.

**Change.**
- The GitHub step either ships the code-hosting part of `known-key-prefix` (a neutral rule id, compiled in) or records the gap until slice 4 in its risk table and README.
- G-10 and G-15 run the default rules until slice 4.
- Slice 4's plan names the mirror's re-lint and the branch-name check as callers of `lint.ForWorkspace` and its rulesets.

### X-23 · should-fix · The mirror's issue title follows O8's first wording, not O9's planned default

**Evidence.**
- Owner-sync, the O9 row: a fixed title `PA-42 · managed in Baton`, the ticket's title in the body; "the default is planned".
- `github-plan.md:118`: the mirror issue's title is `PA-42 · <title>`, up to 256 characters.
- `github-plan.md:186`: `MirrorInput.Title`.
- `github-plan.md:276` (R78c).
- `github-security-review.md:283` (G-14).

**Change.**
- Section 5's row reads: "Title fixed: `<key> · managed in Baton`. Body 4 KB, holding title, goal, status, state and link, title first."
- `TestMirrorTitleFixed` joins the budget row.
- If the owner answers O9 differently, that row and slice 4's redaction text (`slice-4-plan.md:98`) change together.

### X-24 · should-fix · No builder owns `internal/httpapi` or `internal/config` in three plans

**Evidence.**
- `slice-2b-followup-results.md:138` (F1): the finding arose in `internal/httpapi`, which "no builder of this follow-up owns".
- `github-plan.md:174-176`: neither package is listed, yet the plan needs:
  - the raw inbound route (`:30`);
  - `--inbound-host` (`:103`);
  - G-09's body time-out on the raw route (`github-security-review.md:197`);
  - `--secret-key-file` (`:376`) and the `--link-base` allow-list (`:330`).
- `slice-4-plan.md:172-174`: the raw streaming route is "mounted", plus content headers and the instance's `storage`.
- `slice-5-plan.md:180-182`: `/mcp` and the OIDC redirects.
- `slice-3-plan.md:166`: slice 3's B3 does own `httpapi`.

**Change.** The GitHub step, slice 4 and slice 5 each list `internal/httpapi` and `internal/config` under the builder who writes the contract, as slice 3 does for B3.

### X-25 · should-fix · Export and restore ignore earlier plans' derived and bookkeeping tables

**Evidence.**
- `slice-5-plan.md:116` and ruling 10: secrets are exported sealed, and the search index is rebuilt.
- `slice-2c-plan.md:60-61`: `event_audience` and `read_marker`.
- `github-plan.md:73-77`: `inbound_seen`, `rule_job`, `outbound_job`, `outbound_call` and `mirror_issue`.
- `github-security-review.md:427` (G-25): after a restore, `inbound_seen` dates from the backup; offer `rotate_secret`.
- `slice-2d-plan.md:54`: `session_seq`.
- `slice-4-plan.md:53`: `blob_job`.

**What disagrees.**
- A restored pending `outbound_job` re-publishes to GitHub.
- A restored `inbound_seen` lets a delivery from between backup and restore pass.
- `event_audience` routes history outside the hash.

**Change.** Slice 5's export names one rule per table:

| Rule | Tables |
|---|---|
| Exported | `event_audience`, `mirror_issue`, `read_marker` |
| Rebuilt | `search_doc` |
| Dropped and derived again | `rule_job`; `outbound_job` (cancelled, with a *Check* row); `outbound_call`; `session_seq`; `blob_job` |

Restore offers `integration.rotate_secret` beside `--revoke-all-tokens` (G-25). `TestExportRestore` covers a pending mirror job.

### X-26 · should-fix · G-06 checks against the "pending ledger", which slice 3 empties

**Evidence.**
- `github-security-review.md:149` (G-06): `config.validate` refuses a rule whose edge carries "a guard on the pending ledger".
- `slice-2c-plan.md:81`: the ledger holds `requires_claim`, `review_by_other`, `wip` and `lease`.
- `slice-3-plan.md:77`: the ledger is pinned empty.

**Change.** G-06 names the guards themselves (`requires_claim`, `review_by_other`, claim-based `wip` and the lease), not the ledger, so the check keeps refusing after slice 3. `TestPendingGuardsSlice3` lists the GitHub rule check beside the ledger. This ties in with X-03.

## Nits

### X-27 · nit · 2d's rule retargeting predates R78

**Evidence.** `slice-2d-plan.md:114` refers to "its draft plan's `github.rules`" and retargets a rule "to the map's target". `github-security-review.md:150-151` (G-06) gives rules a stable `id` and moves into done only on `pr.merged`.

**Change.** The editor retargets `from` as well as `move_to`, keeps each rule's `id`, and re-runs the GitHub step's validation (G-06, X-03) in the same preview.

### X-28 · nit · `/` as a route and as a key; "Your workspaces" links

**Evidence.**
- `slice-5-plan.md:100`: "Search (`/`; `/w/:ws/search`)".
- `api-reference.md:457` (C5): `/` is the search key.
- `slice-2c-plan.md:101`: Needs me at `/`, workspaces at `/workspaces`.
- `web/src/App.tsx:39`: the index route is today's home.
- `web/src/pages/Setup.tsx:19`: falls back to `/`.
- `ui-polish-audit.md:58` (F12): links to "Your workspaces".

**Change.** Slice 5 writes "the `/` key". 2c moves every "Your workspaces" link and fallback to `/workspaces`.

### X-29 · nit · `secret_key_missing` is 422, but G-25's inbound case is 503

**Evidence.**
- `github-plan.md:249` (ruling 16): `422 secret_key_missing`.
- `github-security-review.md:422` (G-25): with the key missing, the inbound route answers 503 with `Retry-After`.
- `api-reference.md:279`: a registry test checks every code against the retryable rule.

**Change.** Name a retryable 503 code for the inbound case, for example `integration_paused`. Keep `secret_key_missing` as 422 for writes that must seal a secret.

### X-30 · nit · Inbound and outgoing secrets share the `bt_wh_` prefix

**Evidence.** `github-plan.md:23`: the GitHub step's webhook secret, which Baton verifies, is `bt_wh_`. `slice-5-plan.md:30`: outgoing webhooks' signing secret is also `bt_wh_`. `slice-5-plan.md:31-32`: generic inbound reuses the GitHub path.

**Change.** Keep `bt_wh_` for outgoing subscriptions, A12's "webhooks". Give secrets Baton verifies inbound their own prefix, for example `bt_ih_`, so a leaked secret's direction is clear. `token-baton`'s fixtures cover both.

### X-31 · nit · Problem-code names and statuses drift

**Evidence.**
- `slice-5-plan.md:36`: uses `account_disabled`, which is in neither ruling 16's list (`:230`) nor `internal/problem/codes.go`.
- `github-plan.md:249`: `422 integration_exists`, while `agent_exists` is 409 in `codes.go`.
- G-11 reuses `agent_exists`, whose default fix reads "Approve it as a machine for the existing agent".
- `confirmation_required`'s default fix names the device's code, yet `github-plan.md:24` reuses it for the public-repository tick.

**Change.**
- Slice 5 declares `account_disabled`, or answers `unauthenticated`.
- Existence clashes use 409 throughout: `integration_exists` becomes 409.
- Every reuse of an existing code supplies its own fix text.

### X-32 · nit · Event names drift from A1 and A10

**Evidence.**
- `api-reference.md:18`: an event is its operation's past tense.
- `api-reference.md:218`: A10 lists `template.proposed`.
- `slice-4-plan.md:41`: `template.propose` records `proposal.created`.
- `slice-5-plan.md:28`: `watch.set` records `watcher.added` and `watcher.removed`.
- `slice-5-plan.md:35`: `oidc.link` records `principal.oidc_linked`.
- `slice-2c-plan.md:25`: `wait.withdraw` records `wait.cancelled`.

**Change.** Each contract records its exception in A10, or renames the event. A10 drops `template.proposed`.

### X-33 · nit · The inbound route's shape differs in A2, GitHub and slice 5

**Evidence.**
- `api-reference.md:122`: `POST /v1/inbound/{integration}`.
- `github-plan.md:30`: `/v1/inbound/github?hook={id}`.
- `slice-5-plan.md:32`: `/v1/inbound/generic?hook={id}`.
- `github-plan.md:14`: "the generic `/v1/inbound/{integration}` (F14)".

**Change.** The GitHub contract writes A2 as `POST /v1/inbound/{kind}?hook={integration id}`.

### X-34 · nit · Overlapping words: notices, notifications, grants, View, Project

**Evidence.**
- `api-reference.md:155`: A4's notices ride on session replies.
- `slice-3-plan.md:40` and `:104`: the bell's "notifications", with marker scope `notify`.
- `slice-5-plan.md:33` and `:38`: `notify.*`, config `notify.email`, and "email and chat notices".
- `internal/workflow/config.go:33`: config `grants`, which slice 3 extends with `claim_takeover` (`slice-3-plan.md:57`).
- `ui-critique-followup.md:56` (C-20): keep "grant" for provisioning grants.
- `ui-polish-audit.md:60` (F14): a phone's lanes select goes behind a "View" button.
- `slice-3-plan.md:103`: a "View" select for saved views.
- `ui-polish-audit.md:63` (F17): Decide's filter is renamed from "Project" to "Workspace". `slice-2c-plan.md:101` still has Needs me's "Filters: project, urgency", following C5 (`api-reference.md:460`).

**Change.**
- Needs me's filter is labelled "Workspace", as F17 says.
- In UI words, "notices" means only A4's session notices, "notifications" means the bell, and slice 5's channels are "email and chat". The operations may stay `notify.*`.
- F14's button becomes "Lanes".
- Config `grants` stays, since it is built. The UI says "may take over" for `claim_takeover`.

### X-35 · nit · Two controls for `others_may_answer`

**Evidence.** `slice-2b-followup-plan.md:119`: Config's Authority section shows "Others may answer", an admin switch. `slice-2d-plan.md:112`: the editor's Authority tab edits `others_may_answer` too.

**Change.** One control per setting. The editor's Authority tab hosts the switch, and Config links to it. If that tab is cut (2d's first cut line), the follow-up's switch stays.

### X-36 · nit · Playwright numbers

**Evidence.**
- `web/e2e`: 01 to 46 are built.
- 2c: 47 to 54 (`slice-2c-plan.md:128`).
- GitHub: 55 to 58 (`github-plan.md:145`).
- 2d: 60 to 65 (`slice-2d-plan.md:152`).
- Slice 3: 66 to 75 (`slice-3-plan.md:128`).
- Slices 4 and 5 are unnumbered (`slice-4-plan.md:145`, `slice-5-plan.md:123`).
- The polish batch adds specs before 2c, with no numbers.

**Change.** The polish batch's specs take a prefix of their own, for example `p01-…`, so 2c keeps 47 to 54. Slice 4 takes 76 to 83, and slice 5 takes 84 to 91.

### X-37 · nit · Stale lines that will mislead a builder

**Evidence.**

| Line | Says | Now |
|---|---|---|
| `slice-4-plan.md:13` | "Slice 3 has no plan yet" | It has one |
| `slice-4-plan.md:238` | A review verdict seed, "cut if that shape differs" | Slice 3 defines `review.submit` at `slice-3-plan.md:33` |
| `slice-2c-plan.md:14` | Slice 5 brings "links' live status" | The GitHub step does |
| `slice-2c-plan.md:58` | `link.live_status`, "null until slice 5" | The GitHub step adds `live_*` columns instead (`github-plan.md:74`) |
| `brief-coverage.md:29` | "No plan file exists yet" for GitHub, 2d, 3, 4 and 5 | All exist |
| `ui-critique-followup.md:9` | "Not triaged yet" | Owner-sync routed it |
| `slice-2d-plan.md:266` (R74) | The editor joins "the polish batch's capture" | That batch ends before 2c |
| `slice-3-plan.md:135` | Linux "on ubuntu-24.04" | R79 (`:228`): a local Docker container |
| `slice-5-plan.md:128` | The fresh-install method | R81 (`:236`) replaced it |
| `github-plan.md:24` | `integration.update`, with `link_base`, is proposable | G-17 (`github-security-review.md:329`), accepted by R78e: `link_base` is never proposable |

**Change.** Each plan corrects its lines at its next edit. 2c drops `link.live_status` from `08001`, or the GitHub step uses that column rather than adding `live_*`.

### X-38 · nit · S3 through the outbound client against the "no outbound" tests

**Evidence.**
- `slice-4-plan.md:100`: S3 uses the GitHub step's outbound client.
- `github-plan.md:259` (R69): no network dial while the integration is off.
- `slice-5-plan.md:73`: `TestNoOutboundWhenOff` is widened.
- `slice-5-plan.md:150`: the acceptance run allows "nothing off loopback".

**Change.** Slice 4 classifies S3 as a destination the operator turned on (instance config, G9). Slice 5's widened test and the sink assert "no dial except the configured S3". The acceptance run stays on disk.

### X-39 · nit · Two rate limiters

**Evidence.** `github-plan.md:93`: step 2 limits inbound to 120 a minute per integration and address, and G-08 makes that two buckets. `slice-3-plan.md:20` and `:166`: a new `ratelimit` package for A13.

**Change.** Slice 3's `ratelimit` takes over the GitHub step's inbound limiter and the follow-up's request throttle rather than adding a third.

### X-40 · nit · The secret table's owner columns

**Evidence.** `github-plan.md:71`: `integration_secret` keyed by `integration_id`. `github-plan.md:194`: `secret.Seal(c, o Owner, …)`, with AAD binding table, row and kind. `slice-5-plan.md:61`: the table gains `owner_kind` (`NN009`).

**Change.** The GitHub step's `09000` creates the table with `owner_kind` and `owner_id`, named neutrally, so slice 5 only adds rows and never migrates sealed rows' AAD.

### X-41 · nit · `session_seq`'s key against `notice_seq`

**Evidence.** `slice-2d-plan.md:54`: `session_seq` is keyed by (session, workspace). `slice-3-plan.md:55` adds `notice_seq`. `slice-3-plan.md:216`: notices are derived "since the session's `notice_seq`".

**Change.** Slice 3 says whether `notice_seq` is per session and workspace, like the window, or per session, in which case it is a column on `session`.

### X-42 · nit · 2d's budget test names 12 KB

**Evidence.** `slice-2d-plan.md:142`: `TestSnapshotBudget` runs at "12, 16 and 64 KB and R61's floor". `api-reference.md:395` (C2): `budget=` ranges from 12 to 64 KB. `slice-2c-plan.md:224` (R61): the floor may rise to 14 KB.

**Change.** The test uses R61's floor plus one value below it, which must get a schema refusal. 2c's contract moves A2 and C2's range with R61.

## The order of builds, as the plans assume it

All the plans agree on one serial order:
1. The follow-up's fix round. The critique's C-01 to C-04 land here; F2 is ruled here (X-12).
2. Confirmation, the demo upgrade, and the coordinator's enrolment.
3. The polish batch.
4. 2c.
5. GitHub.
6. 2d.
7. 3.
8. 4.
9. 5.

The disagreements are only the stale lines in X-37 and R74's reference to a batch that will have ended.

Two contracts cannot run side by side: every plan's B1 owns `internal/api`, `problem`, `registry`, `core`, `app`, `apitest`, `api/openapi.json` and `schema.d.ts`.

What the plans leave free of that ownership is documents and pure code with no contract dependency. That includes:
- the GitHub step's adapter (`github.Map`, `Verify`, `ParseURL`) and the fake GitHub's recorded payloads;
- 2d's `workflow.Diff` and `StateProblems`.

Starting any of those early needs a coordinator ruling on ownership, and X-13's numbers fixed first.

## Not reviewed

O10 (`duplicates-and-related-design.md`) and O11 (`agent-tracking-evaluation.md`) are still being written. When they land, check them against the tables below at these touch points:
- `ticket.create`, which already changes in three places: 2c's `parent`, polish F05's `summary` and slice 4's `template`;
- 2c's `duplicates` and `relates-to` links;
- slice 5's search index;
- 2c's items, against notes' read-only checklists (R65).

## Shared names as the plans now stand

"Built" means present in the code at 7b94a06. A finding id marks a name this review proposes to change.

### Migrations

| Step | Files | Status |
|---|---|---|
| Follow-up | `07000_enrolment_request`, `07001_proposal`, `07002_grant`, `07003_made_by` | Built |
| 2c | `08000_item`, `08001_link`, `08002_ticket_parent`, `08003_wait_kinds`, `08004_event_audience`, `08005_read_marker` (X-10), `08006_approval_backfill.go` | Planned |
| GitHub | `09000_integration` (X-40), `09001_inbound` (X-02), `09002_link_live`, `09003_queues`, `09004_mirror_issue`; amended in place for R78 | Planned |
| 2d | `10000_session_seq` | Proposed (X-13) |
| 3 | `11000_claim`, `11001_ticket_activity`, `11002_view`, `11003_session_notice`, `11004_activity_backfill.go` | Proposed (X-13) |
| 4 | `12000_attachment`, `12001_lint`, `12002_template`, `12003_redaction.go` | Proposed (X-13) |
| 5 | `13000_ticket_archive_import` to `13009_secret_owner` (`13009` unneeded under X-40) | Proposed (X-13) |

### Token scopes

| Scope | Arrives | Status |
|---|---|---|
| `read`, `write`, `decide`, `propose`, `provision` | Slices 1, 2b and the follow-up | Built |
| `claim` | Slice 3 | No arrival path (X-01) |
| `attach` | Slice 4: explicit, through `machine.update` | Planned; grant ceiling can't name it (X-01) |
| `import` | Slice 5: personal tokens | Planned |

### Problem codes added after slice 2b

| Code | Status | Step |
|---|---|---|
| `enrolment_denied` | 403 | Follow-up, built |
| `grants_disabled`, `grant_exceeded` | 403 | Follow-up, built |
| `request_closed`, `agent_exists` | 409 | Follow-up, built |
| `not_narrowing`, `confirmation_required`, `not_proposable`, `proposal_mismatch` | 422 | Follow-up, built |
| `reserved_wait_kind`, `too_many_items`, `too_many_links` | 422 | 2c |
| `not_wait_party`, `not_item_owner` | 403 (appendix B) | 2c |
| `dependency_cycle` | 422 (appendix B) | 2c |
| `integration_exists` | 422; 409 proposed (X-31) | GitHub |
| `secret_key_missing`, `token_missing`, `integration_principal` | 422 | GitHub, G-11 |
| A retryable 503 for an inbound delivery without the key | Unnamed (X-29) | GitHub |
| `state_in_use`, `remap_invalid`, `remap_terminal`, `remap_too_large`, `category_in_use`, `approval_no_exit`, `dead_end_in_use` | Violations inside `config_invalid` | 2d |
| `claim_required` | 409 | 3 |
| `review_required`, `park_needs_wait`, `too_many_views` | 422 | 3 |
| `claim_held`, `not_holder`, `claim_lost`, `claim_expired`, `idle`, `claim_changed` | 409 (appendix B, not yet in code) | 3 |
| `cursor_reset` | 410 (appendix B, not yet in code) | 3 |
| `content_redacted`, `lint_pattern_invalid`, `template_invalid`, `redaction_too_large` | 422 | 4 |
| `lint_rules_changed` | 409 | 4 |
| `storage_unavailable` | 503 | 4 |
| `gone`, `too_large`, `unsupported_media_type` | 410, 413, 415 (reused) | 4 |
| `destination_refused`, `too_many_webhooks`, `channel_off`, `oidc_not_linked`, `oidc_subject_taken`, `oidc_discovery_failed`, `import_state_refused`, `promote_incomplete` | Status not yet given | 5 |
| `account_disabled` | Undeclared (X-31) | 5 |

### API routes added after slice 2b

| Step | Routes |
|---|---|
| Follow-up, built | `POST /v1/enrolment-requests`; `GET /v1/enrolment-requests/self`; `GET /v1/enrolment-requests[/{id}]`, `?user_code=`; `POST …/{id}/approve`, `…/{id}/deny`; `POST /v1/workspaces/{ws}/proposals`; `GET /v1/proposals[/{key}]`; `POST /v1/proposals/{key}/withdraw`, `/deny`, `/collect`; `PATCH /v1/machines/{id}`; `POST /v1/grants`; `GET /v1/grants[/{id}]`; `POST /v1/grants/{id}/revoke`; `POST /v1/provision/machines`, `/v1/provision/members` |
| 2c | `POST`, `GET /v1/tickets/{key}/waits`; `POST /v1/waits/{id}/close`, `/withdraw`, `/cancel`; `POST`, `GET /v1/tickets/{key}/items`; `PATCH /v1/items/{id}`; `POST`, `GET /v1/tickets/{key}/links`; `POST /v1/links/{id}/remove`; `GET /v1/owed`; `GET /v1/needs`; `POST /v1/read-markers` |
| GitHub | `POST`, `GET /v1/workspaces/{ws}/integrations`; `GET`, `PATCH /v1/integrations/{id}`; `POST /v1/integrations/{id}/token`, `/secret`, `/disable`; `POST /v1/tickets/{key}/mirror/withdraw`; `POST /v1/inbound/github?hook={id}` (X-33) |
| 2d | `GET /v1/tickets/{key}/snapshot?budget=`; `POST /v1/tickets/{key}/handoff`; `GET /v1/digest?since=`; `ticket.list?ready_for=me`; `PUT /v1/workspaces/{ws}/config` with `state_map` |
| 3 | `POST /v1/tickets/{key}/claim`, `…/claim/release`, `…/claim/takeover`, `…/claim/break`; `POST /v1/claims/renew`; `POST /v1/tickets/{key}/reviews`; `GET /v1/events?after=PA:1131,PB:77` and `…/events/stream`; `/v1/workspaces/{ws}/views[/{id}]`; `GET /v1/notifications`; `GET /v1/security-events` |
| 4 | `POST`, `GET /v1/tickets/{key}/attachments`; `GET /v1/attachments/{id}`, `…/content`, `…/thumbnail`; `POST /v1/lint/check`; `GET /v1/workspaces/{ws}/lint/scan`; `POST /v1/workspaces/{ws}/lint/rules`, `…/lint/allow`, `PATCH …/{id}`, `POST …/{id}/remove`; `POST /v1/admin/redactions/plan`, `/v1/admin/redactions`; `GET /v1/workspaces/{ws}/templates[/{key}]`; `POST …/templates/{key}`, `…/activate`, `…/retire`, `…/versions` |
| 5 | `GET /v1/workspaces/{ws}/search`; `POST /v1/tickets/{key}/watchers`; `GET /v1/workspaces/{ws}/changes`, `…/rollup`; `/v1/workspaces/{ws}/webhooks`, `/v1/webhooks/{id}`; `POST /v1/inbound/generic?hook={id}` (X-33); `/v1/me/notify`; `/v1/admin/smtp`, `/v1/admin/oidc/{id}`; `POST /v1/principals/{handle}/oidc`; `GET /v1/auth/oidc/{id}/…`; `POST /v1/workspaces/{ws}/imports`; `GET /v1/admin/stats`; `/mcp` |

### UI routes and keys

| Route or key | Step | Status |
|---|---|---|
| `/setup`, `/login`, `/invite`, `/reset`, `/w/:ws/board`, `/w/:ws/new`, `/w/:ws/decide/new`, `/decide`, `/d/:key`, `/t/:key`, `/me`, `/me/tokens`, `/admin/principals`, `/admin/workspaces`, `/w/:ws/admin/members`, `/w/:ws/admin/machines` | 1 to 2b | Built |
| `/approve`, `/approve/:id`, `/p/:key` (the one proposal detail, X-07), `/decide?tab=approve`, `/w/:ws/admin/grants` | Follow-up | Built |
| `/` | Today's home; Needs me from 2c (X-28) | Built, then changed |
| `/workspaces`, `/owed`, `/w/:ws/role/:label`; key `g n` | 2c | Planned |
| `/w/:ws/admin/integrations` | GitHub | Planned |
| `/w/:ws/admin/workflow`, reached from `/p/:key` for config proposals (X-07); `/w/:ws/admin/config` renamed *Advanced* | 2d | Planned |
| `/admin/security`; `?view=` on the board; the editor's *Limits and timings* tab | 3 | Planned |
| `/w/:ws/admin/lint`, `/w/:ws/templates` | 4 | Planned |
| `/w/:ws/search` and the `/` key; webhooks, SMTP, sign-in providers and System pages (routes not yet named) | 5 | Planned |
| Keys `?`, `g b`, `g d`, `c`, `j`, `k`, `m`, `u` | 1 to 2b | Built |

### Tables and columns added after slice 2b

| Step | New tables | New columns |
|---|---|---|
| Follow-up, built | `enrolment_request`, `proposal`, `grant` | `machine.grant_id`, `machine.request_id`, `membership.grant_id`, `principal.grant_id`, `workspace.next_proposal_no` |
| 2c | `item`, `link`, `event_audience`, `read_marker` (scopes, X-10) | `ticket.parent_id`; `link.live_status` (X-37) |
| GitHub | `integration`, `integration_secret` (X-40), `inbound_ref` (X-02), `inbound_seen`, `rule_job`, `outbound_job`, `outbound_call`, `mirror_issue` | `link.ext_ref`, `auto`, `live_pr`, `live_checks`, `live_head`, `live_at`; `principal.integration_id` |
| 2d | `session_seq` | Config: `State.label`, `State.description` |
| 3 | `claim`, `view` | `ticket.active_entered_at`, `substantive_at`, `substantive_by`; `session_seq.notice_seq` (X-41) |
| 4 | `blob`, `attachment`, `blob_job`, `lint_rule`, `lint_allow`, `lint_ruleset`, `template`, `template_version`, `redaction` | `ticket.template_version_id`, `workspace.lint_version` |
| 5 | `watcher`, `search_doc`, `webhook`, `webhook_delivery`, `notify_channel`, `notify_outbox`, `smtp_config`, `oidc_provider`, `import_source`, `export_log` | `ticket.archived_at`, `imported_from`, `import_read_only`; `integration.name`; `principal.oidc_issuer`, `oidc_subject` |

### Config fields added after slice 2b

| Field | Step | Status |
|---|---|---|
| `others_may_answer` (true when absent), `provisioning_grants` (false when absent) | Follow-up | Built |
| `github.rules` (each with an `id`, G-06), `github.auto_link`, `github.trusted_runs` | GitHub | Planned |
| `states[].label`, `states[].description` | 2d | Planned |
| A board-leave age, for example `board.leave_after_days` | 2d | Missing (X-11) |
| `limits`, `timings`, `grants.claim_takeover` | 3 | Planned |
| `attachments.unlinted_binaries`, `templates.editors`; the instance's `storage` | 4 | Planned |
| `notify.email`, `notify.chat`, `archive_after_days` | 5 | Planned |

### Prefixes and keys

| Kind | Names |
|---|---|
| Secrets | `bt_` (the `token-baton` rule); `bt_r_` (enrolment request); `bt_wh_` (GitHub's inbound secret, and slice 5's outgoing secret, X-30) |
| Ids | `er_`, `g_`, `i_`, `l_`, `ig_`, `at_`, `v_`, beside the built `e_`, `s_`, `m_` |
| Keys | Ticket `PA-7`, decision `PA-D7`, proposal `PA-P7` |

### Import edges between feature packages

No cycle is formed by the declared edges. X-16 lists the edges the plans need but do not declare.

| Step | Edges |
|---|---|
| Built | identity → auth; seed → workspace; entry → ticket; wait → ticket; decision → ticket, entry, wait; proposal → identity |
| 2c | entry → wait; item → ticket, decision; link → ticket, wait; needs → ticket, entry, wait, decision, item, secevent, identity |
| GitHub | integration → ticket, wait, link, secret, github, and identity (X-16); mirror → integration, outbound, secret; needs → integration; never link → integration (X-16) |
| 2d | digest → ticket, decision, needs, wait, seen; feed → seen; seen → store |
| 3 | claim → ticket, wait, api; notice → claim, decision, secevent; digest, needs, feed → claim; no core → api and no httpapi → notice (X-16) |
| 4 | attach → blobstore, thumb, decode, lint, ticket; redact → textstore, attach; template → workflow, proposal; blobstore → outbound; lint → store and every text owner → textstore (X-16) |
| 5 | search → store, core and textstore; webhook, notify, oidc → outbound, secret; backup → store, secret; mcp, run, importsrc → client, api; oidc → auth (X-16) |

### Bookkeeping writes outside `execute`, in build order (X-14)

| # | Write | Step |
|---|---|---|
| 1 | Touch tables (`session_seen`, `credential_use`; `read_marker` from 2c) | Slice 1 |
| 2 | The security-event stream | Slice 1 |
| 3 | `credential.failed_attempts` | Slice 1 (R17) |
| 4 | The setup link's credential row | Slice 1 |
| 5 | `outbound_call`; marking `rule_job` and `outbound_job` done | GitHub |
| 6 | `session_seq`, and slice 3's `notice_seq` | 2d (R76) |
| 7 | `blob_job` and thumbnail state | 4 |
| 8 | `webhook_delivery`, `export_log`, `notify_outbox`; `baton search rebuild` (a local command) | 5 |

Written inside the command but outside the hash, so not bookkeeping: `event_audience` (2c); `inbound_seen` and new job rows (GitHub); the ticket activity columns (3); `search_doc` (5).
