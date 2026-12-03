# GitHub step: security review

**Summary.** This is an independent, adversarial review of the [GitHub step plan](github-plan.md) and its coordinator rulings R66 to R71. It checks the plan against the design's threat model, appendix A12, A13, E5 and G10, the follow-up's floor rules and the owner's O8. Most of the plan is sound. It verifies before it parses, rebuilds URLs from parsed ids, never proposes the token, and keeps every rule move on the ordinary agent path. **Three findings are blockers,** and each changes the contract commit's fixed interfaces:

- a merge can use up the human's approval for code the human never saw (G-01);
- pull requests from forks, which anyone can open on a public repository, drive auto-links and rules (G-02);
- any check or workflow on a commit satisfies a wait meant for CI (G-03).

Eighteen findings are should-fix and four are nits. One should-fix (G-14) needs the owner: GitHub keeps text that O8 says a redaction removes.

- **Status:** written on 2026-10-12 during the CPU hold, from documents and code only. Everything here is **inferred from code and documents, not run.** Statements about GitHub's behaviour are marked *(GitHub, assumed)*. They are GitHub's documented behaviour as the reviewer recalls it, not checked, which is R71's own position. Where an assumption matters, the change names the contract step's check against GitHub's documentation.
- **Inputs:** the plan with R66 to R71; design 1, 3 to 6, 12 and 15; appendix A3, A5, A8, A12, A13, D1, D6, E2, E5, F14, G3 and G10; the [follow-up plan](slice-2b-followup-plan.md) section 4; the [2c plan](slice-2c-plan.md); [owner-sync](owner-sync.md) O8; [brief coverage](brief-coverage.md) gaps 12 and 14; and the code at 80688f1 (`internal/secevent/stream.go`, `internal/core/idempotency.go`, `internal/httpapi/host.go`, `internal/app/app.go`, `internal/clock/id.go`).
- **Severity:** a *blocker* changes the plan before B1's contract commit, because the plan as written builds a hole in O8's guarantee or the floor, or lets someone with no Baton identity drive a write. A *should-fix* changes the plan before the step is confirmed. A *nit* is optional.
- **Form:** each change is a rule sentence plus `Test · guard`, as the plan writes them. It also says which accepted ruling it touches, and whether a coordinator ruling is enough or owner-sync is needed.

| Id | Severity | Finding | Touches |
|---|---|---|---|
| G-01 | blocker | A merge uses up the approval for a head the human never saw | Ruling 7, R70 |
| G-02 | blocker | Fork pull requests and outsiders drive auto-links, fills and rules | Ruling 9 |
| G-03 | blocker | Any check or workflow on a SHA satisfies a CI wait and fires rules | Adapter, wait refs, A5 |
| G-04 | should-fix | The monotonic `at` is set by the author, and old payloads have no age limit | Section 4, replay |
| G-05 | should-fix | Seven-character SHA prefixes can be ground | Wait refs, F14 |
| G-06 | should-fix | The rule grammar allows fills and moves the floor never sees | Ruling 8 |
| G-07 | should-fix | Auto-links fill a ticket's link cap and flood *Check* | Ruling 9, R70 |
| G-08 | should-fix | A legitimate delivery can be lost for good | Section 4 step 2, A13, ruling 10 |
| G-09 | should-fix | Slow and parallel bodies | Section 4 steps 2 and 3 |
| G-10 | should-fix | Attacker-chosen text, the lint and I12 | Ruling 6, I12 |
| G-11 | should-fix | The integration principal can be squatted, widened or given a machine | Ruling 5, ruling 16 |
| G-12 | should-fix | The reply to GitHub gives Baton's state to repository admins | Section 5, F14 |
| G-13 | should-fix | Neutralising markdown needs a method, not a list | Ruling 12 |
| G-14 | should-fix (owner) | O8's "a redaction removes the text" cannot be fully kept | Rulings 12 and 15, O8 |
| G-15 | should-fix | The mirror publishes text checked against old lint rules | Ruling 12 |
| G-16 | should-fix | The mirror's target can move: redirects, renames, visibility | Rulings 10 and 12, R69 |
| G-17 | should-fix | `link_base` is proposable, and it publishes the server's address | Ruling 12 |
| G-18 | should-fix | The token must reach only the host it was entered for | Ruling 14, G10 |
| G-19 | should-fix | Least privilege is advice, not a check | Ruling 11 |
| G-20 | should-fix | Key rotation, nonces and secret rotation are half-specified | Ruling 14, R67 |
| G-21 | should-fix | Agents can make Baton spam GitHub under a human's name | Rulings 12 and 13 |
| G-22 | nit | The hook-id oracle, and what `inbound_no_enumeration` claims | Ruling 4 |
| G-23 | nit | `Verify`'s edge cases | Section 4 step 4 |
| G-24 | nit | Pinning, and the hook cache after disable or rotation | Section 4 steps 1 and 6 |
| G-25 | nit | Smaller edges: a missing key, R69's test, hand closes, status-less waits, path tricks | R67, R69, 2c |

## Blockers

### G-01 · blocker · A merge uses up the human's approval for code the human never saw

**The plan says.** Section 2: "merged-to-done passes only from `approved`, so the human approval stays in front". The merge rule fills `merged_revision` from `merge_commit_sha`. `all_prs` "moves only when the ticket's other pull requests are merged or closed", and it is the second cut line. Ruling 7: rule moves run as the integration's `ticket.transition`. Nothing ties the approval to a revision.

**The attack.**
- *A push after approval.* PR 88's head is `9c41e7a…` when `lead` approves PA-42. The author pushes more commits, from a human account or an implementing agent's bot account, then merges. The rule moves PA-42 to done with the new merge's revision. The approval covered none of the new code. This is the case GitHub's own "dismiss stale approvals" setting exists for *(GitHub, assumed)*.
- *Another pull request.* Any collaborator opens PR 99, titled "PA-42 follow-up", which is auto-linked. They close PR 88, since write access closes any pull request *(GitHub, assumed)*, so `all_prs` holds. Then they merge 99, and PA-42 moves to done with 99's revision. Without `all_prs`, which is the first thing cut, PR 88 need not even be closed.

The human-only step is not passed. It is used up for a different change, which hollows out O8's "never passes a human-only step".

**The change.**
- A `pr.merged` rule moves a ticket only when the merged pull request's final head SHA equals, in full, the ticket's `fields.head_revision` at the move. That is the revision in-review required, and the one the reviewer and approver saw.
- On a mismatch, or with no `head_revision`, the ticket is not moved. It gets one *Check* row naming the pull request and both revisions: "PR 99 merged at 4be1f02; PA-42 was approved at 9c41e7a". R70 adds a line on the ticket. This fails safe: a human finishes the move by hand.
- A `fill` never overwrites a field that already holds a value.
- A `pr.pushed` on a linked pull request while the ticket is in a review-category state shows "head moved since review" on R70's line.
- The move's event payload names the pull request, its head and the delivery.
- `all_prs` stays as an extra condition, never as the protection.

`TestMergeNeedsApprovedHead` (a push after approval; another PR naming the key; the original closed first) · `rule_merge_head_bound`, `rule_fill_no_overwrite`. This touches ruling 7 and R70, and a coordinator ruling is enough. O8's "merged moves to done" still holds whenever the approved head is what merges.

### G-02 · blocker · Pull requests from forks, and from outsiders, drive auto-links, fills and rules

**The plan says.** Auto-linking "reads branch and title… this workspace's key only… at most 5 open tickets per pull request". Rules fire on `pr.opened` and fill `head_revision`. The spoofed-repository check pins the id of the *base* repository. The plan admits public repositories (the mirror has a tick for them).

**The attack.** On a public repository, anyone with a GitHub account can open a pull request from a fork. GitHub sends the signed `pull_request` event from the pinned base repository *(GitHub, assumed)*, so every step in section 4 passes.
- A stranger titles a pull request "PA-42 PA-43 PA-44 PA-45 PA-46" and repeats it 100 times. That makes 500 links and 500 rule jobs. The *Check* rows reach the responsible human one per pull request, because the dedupe key includes the pull request.
- On a workflow whose `pr.opened` edge has none of Basic's guards, a stranger moves tickets and writes their fork's head into `head_revision`. G-01's check then binds the approval to that revision.
- Fork pull requests' checks and workflow runs also report into the base repository with the fork's head SHA *(GitHub, assumed)*, which feeds G-03.

On a private repository the same holds for anyone who can read the repository and fork it.

**The change.**
- Auto-linking, fills and rule jobs act only on a pull request whose `head.repo.id` equals the pinned repository id **and** whose `author_association` is `OWNER`, `MEMBER` or `COLLABORATOR`. Both are read from the signed body.
- Other pull requests still update the live status of links a member added by hand. They are never auto-linked and never fire a rule.
- Runs and checks whose head repository is not the pinned one never satisfy a wait or fire a rule.
- `integration.get` counts the deliveries skipped this way.
- The contract step checks the field names against GitHub's documentation.

`TestForkPullRequestInert` (a fork's pull request naming five keys gives no link, no job and no *Check* row, while a hand-made link to it still shows its status) · `inbound_fork_inert`, `inbound_author_trusted`. This touches ruling 9, and a coordinator ruling is enough.

### G-03 · blocker · Any check or workflow on a SHA satisfies a wait meant for CI, and fires rules

**The plan says.** The adapter maps `check_suite` and `check_run` completed to `checks.completed` and `check.completed` on `sha:<head>`, with the conclusion as status. It maps `workflow_run` to `run.started` and `run.completed` on `sha:<head>` and `run:<id>`. Wait refs are a SHA prefix, `#88`, `branch:` or `run:<id>`. Rules may fire on `checks.completed`. The ticket chip says "checks passing". `InboundTuple` is `{Event, Ref, Status, URL, At}`, a fixed interface in the contract commit.

**The attack.**
1. Every GitHub App's check suite completes on its own. A fast one, such as a labeller or a licence bot, succeeds while the CI suite is still running. `checks.completed success` for the head then satisfies `{ref: 9c41e7a…, event: checks.completed, status: success}`, fires any `checks.completed` rule, and turns the chip to "checks passing" over a CI run that will fail.
2. A collaborator adds a short workflow on any branch. Its job token can create check runs with any name, conclusion and `completed_at` on any commit in the repository *(GitHub, assumed)*. That is a forged success on another author's head.
3. For `pull_request` runs, the workflow definition comes from the pull request itself *(GitHub, assumed)*. Its author can make the workflow named "CI" pass by editing it, and the name does not change.

`run:<id>` does not help, because nobody knows the id when the wait is added. A5's arrived-first case is exactly a wait added without it.

**The change.** This must land before the contract commit freezes `InboundTuple` and A5's condition shape.
1. Each tuple carries its source: `workflow:<path>` for workflow runs (from `workflow_run.path`, with its trigger event), and `check:<app-slug>/<name>` for check runs.
2. A wait condition or rule on a run or check event must name a source, so `{ref, event, status, source}`. Without one it is refused (`validation_failed` or `config_invalid`), with one exception: a new aggregate, `checks.all`, worked out per head. It is `success` only when every check suite seen on that head has completed and none failed, and `pending` while any is running. The chip reads only the aggregate.
3. Each tuple records its trigger. A run triggered by `pull_request` is shown as "workflow from the pull request" on the wait's satisfied line and on the chip. A workspace setting, `github.trusted_runs: push_only`, makes waits and rules ignore such runs.
4. The README says plainly that a workflow a pull request can edit proves only what that pull request says. It points to GitHub's required checks and code owners for `.github/workflows` *(GitHub, assumed)*.

`TestWaitNeedsNamedSource` · `external_source_named`. `TestChecksAggregate` (a fast app passes while CI fails: the wait is not satisfied and the chip says failing) · `checks_aggregate`. `TestPullRequestRunMarked` · `run_trigger_marked`. This touches the adapter table, "Wait refs", ruling 10 and A5's condition (an additive field). It needs a coordinator ruling and one line in appendix A5.

## Should-fix

### G-04 · should-fix · The monotonic clock is set by the author, and old payloads have no age limit

**The plan says.** "`at` is the payload's own time", and "monotonic `at`, so an old payload never regresses a status or moves a ticket". The delivery id is kept 7 days and the body hash 30.

**The attack.**
- The obvious payload time for a `push` is the head commit's timestamp, which the committer sets freely. A check run's `completed_at` is an input to the API that creates it *(GitHub, assumed)*. A collaborator pushes a commit dated 2099, or creates a check run "completed" in 2099. That tuple stays newest for good. Every later real status for the ref counts as older and is ignored, so the branch or head stays frozen at success and its rules never fire again.
- Nothing limits a payload's age. Repository admins can see full signed payloads in GitHub's delivery log *(GitHub, assumed)*, and proxy logs may hold them. After 30 days, such a body sent under a new delivery id passes both dedupe steps, and only `inbound_ref`'s stored times stand in its way.

**The change.**
- `at` is a time GitHub sets where the event has one. Each adapter row names its field, for a push `repository.pushed_at`, checked against GitHub's documentation at the contract step. Otherwise `at` is the receipt time.
- Every `at` is clamped to at most the receipt time, and equal times go to the later receipt.
- A payload whose `at` is more than 7 days before receipt is answered 202 and ignored. GitHub redelivers only recent deliveries *(GitHub, assumed)*, so the 30-day body hash then covers every payload Baton still acts on.

`TestFutureTimestampClamped` · `inbound_at_clamped`. `TestOldPayloadIgnored` · `inbound_max_age`.

### G-05 · should-fix · A seven-character prefix can be ground

**The plan says.** "Wait refs: a hex prefix of 7 to 40 characters." F14's example waits on `9c41e7a`.

**The attack.** Seven hex characters are 28 bits. A commit whose SHA starts with chosen digits takes seconds to minutes on ordinary hardware by varying the commit message (assumed). A collaborator pushes such a commit, with a passing workflow, on a throwaway branch. Its `run.completed success` satisfies `impl-1`'s wait on `9c41e7a`, or creates it satisfied if it arrived first. Large repositories also collide at 7 characters by accident.

**The change.**
- For refs in the connected repository, a SHA in a wait must be the full 40 characters. A shorter one gets `validation_failed`, with a `fix` naming `git rev-parse` on the agent's side.
- Displays still show 7 characters.
- Matching, and G-01's binding, compare full SHAs.
- F14's example keeps its short form for slice 5's generic CI adapters, unless the coordinator applies the same rule there.

`TestWaitRefFullSha` · `wait_ref_full_sha`.

### G-06 · should-fix · The rule grammar allows fills and moves the floor never sees

**The plan says.** `fill` "writes `head_sha`, `merge_commit_sha` or `pr_url` into agent-writable fields". `when` is one of four events, and `move_to` is any state reached without an active state or a human-only edge. `validate` *warns* of rules the workflow always refuses. Jobs are keyed `gh:<delivery>:<ticket>:<rule>`.

**The attack.**
- An agent proposes, and an admin approves from a YAML diff, `{when: checks.completed, from: approved, move_to: done, fill: {merged_revision: head_sha}}`. The ticket is then done with an *unmerged* head as its merged revision.
- On a custom workflow, `pr.closed` can move tickets into a closed-category state that is not human-only.
- Until slice 3, 2c's pending ledger (`requires_claim`, `review_by_other`, `wip`, `lease`) is not enforced. A rule into `awaiting-approval` therefore skips the independent review that edge will need, on every pull request, automatically.
- If `<rule>` is a list index, reordering the config makes a queued job run a different rule.

**The change.**
- Each fill source is bound to an event and a field type: `merge_commit_sha` only on `pr.merged` into a revision field, `head_sha` into a revision field, and `pr_url` into a URL field.
- A done-category target is allowed only `when: pr.merged`, and G-01 applies. A closed-category target is never allowed.
- `config.validate` *refuses* a rule whose edge carries a guard on the pending ledger, naming the guard. The pending-guards test lists rules beside the ledger.
- Each rule has a stable `id` of identifier type, and the job key uses it.
- The worker re-reads the rule and the integration's state when the job runs. It drops the job if either is gone or the integration is disabled.

`TestRuleGrammarBound` · `rule_fill_source`, `rule_done_only_merged`, `rule_pending_guard`. `TestRuleJobRereads` · `rule_job_reread`. This touches ruling 8, and a coordinator ruling is enough.

### G-07 · should-fix · Auto-links fill a ticket's link cap and flood *Check*

**The plan says.** At most 5 open tickets per pull request, and a removed link is never re-added. A refused move is recorded "once per (ticket, rule, pull request, code)". 2c caps live links per ticket at 50 (`too_many_links`).

**The attack.**
- A collaborator, or an agent with push rights, opens 50 small pull requests naming PA-42. PA-42 reaches the 50-link cap, so `lead` cannot add the real link by hand.
- Every pull request adds a *Check* row, and the ticket's links line, which is cut at C4's limit, shows junk.
- A loose matcher also links PA-420 for PA-42, or `xpa-7` for PA-7.

**The change.**
- Auto-links have their own cap of 5 live links per ticket, dropping the oldest closed or merged one first, and never count toward the 50.
- The key matcher needs a non-alphanumeric character or the string's edge on both sides, and accepts the workspace key in any case.
- *Check* rows for refused moves are one per (ticket, rule, code) per day, with a count and the latest pull request.
- Past 20 refused moves from one integration in an hour, the rows roll into one: "N moves refused from GitHub in the last hour".

`TestAutoLinkCapPerTicket` · `auto_link_ticket_cap`. `TestKeyBoundaries` · `auto_link_boundary`. `TestRefusalRowsRolled` · `rule_refusal_rollup`. This touches ruling 9 and R70.

### G-08 · should-fix · A legitimate delivery can be lost for good

**The plan says.** Step 2 allows "120 a minute per integration and address (A13), back-off after 5 failures". The reply refuses with 429 or 413. Ruling 10 says live status comes from webhooks only, and nothing is read back. `inbound.record` is a command, so it can answer `503 busy` or `500 outcome_unknown`.

**The attack.**
- GitHub does not retry a failed delivery by itself. A person can redeliver by hand for a few days *(GitHub, assumed)*. So any delivery answered 429, 413 or 5xx is gone: a lost `pr.merged` leaves PA-42 in `approved` for good, and a lost `run.completed` leaves a wait open.
- A collaborator can cause a burst. A matrix workflow of 200 jobs sends 200 `check_run` completions within a minute, which pushes GitHub's other deliveries past 120 a minute whenever they share an address.
- Behind the README's proxy recipe, every delivery shares the proxy's address unless the forwarding header is set. With the default `trusted_proxies` (loopback, "which trusts every local process", from `internal/config/config.go`) and a local tunnel that does not set the header, an attacker writes `X-Forwarded-For` and picks a new address for every request.
- "Back-off after 5 failures" keyed by integration alone would let anyone who knows the payload URL lock GitHub out with five bad signatures. Every member can read the URL in `integration.get`, and every repository admin can read it in GitHub.

**The change.**
1. Two buckets. Failures (a bad signature, an unknown hook or an oversized body) back off per (integration, address), never per integration alone. Verified deliveries have their own per-integration ceiling, for example 1,200 a minute, and are never refused because of anyone's failures.
2. A verified delivery that cannot be recorded now (ceiling, `busy`, `outcome_unknown`) is kept, as its mapped tuples only, in a bookkeeping inbox written outside the lock, as the security stream is (E2's exceptions). It is answered 202, and the worker records it in arrival order, keyed by delivery as before. If the coordinator prefers no new exception to I1, the route answers 503, and `integration.get` plus one *Check* row list the refused delivery ids with "redeliver these in GitHub within its window".
3. The README's proxy recipe sets the forwarding header and `--trusted-proxy`. Setup warns when every delivery in an hour came from one address.

`TestFailuresNeverBlockVerified` · `inbound_failure_bucket`. `TestBusyDeliveryKept` · `inbound_inbox` (or `inbound_refused_listed`). This touches section 4's step 2 and A13's inbound row. The inbox is a new I1 bookkeeping exception and needs a coordinator ruling plus a line in E2.

### G-09 · should-fix · Slow and parallel bodies

**The plan says.** Steps 2 and 3 run before the HMAC: the rate limit, then a 1 MB `MaxBytesReader`.

**The attack.** The limit counts requests, not bytes in flight. From many addresses, 120 parallel slow 1 MB bodies per address tie up goroutines and memory. The server sets `ReadHeaderTimeout` and leaves the body time-out to `httpapi` per request (inferred from code, not run). A raw route mounted beside Huma could miss that time-out.

**The change.**
- A global cap on inbound bodies in flight, for example 16. Past it the route answers 503 with `Retry-After`, before the hook lookup.
- The server's body time-out applies to the raw route.
- The HMAC is computed while reading, so at most one cap's worth of body is held.
- The body is decoded into typed structs holding only the adapter's fields, never into `map[string]any`.
- An address-only limiter runs ahead of the hook lookup.

`TestInboundSlowBodies` · `inbound_inflight_cap`. `TestRawRouteBodyTimeout` · `inbound_body_timeout`.

### G-10 · should-fix · Attacker-chosen text, the lint and I12

**The plan says.** Tuples carry `branch:<ref>`. `inbound_ref`, `link` and the events `inbound.received` and `link.added` store refs and URLs. `redaction_lint` is among the common refusals, but nothing says whether `inbound.record` lints.

**The attack.** Whoever pushes chooses a branch's name, and anyone with write access can rename one *(GitHub, assumed)*.
- *Not linted:* a branch name holding an email address or a token-shaped string goes into the hash-chained log. That breaks I12, and only slice 4's redaction can remove it.
- *Linted, refusing the command:* the delivery that closes PA-7's pull request carries `branch:<ref>`, so the whole delivery is refused. A name chosen to match a rule then blinds Baton to a merge.

**The change.**
- A verified delivery is never refused for its text.
- Before the command, each attacker-chosen string (branch names, and anything later read from titles) is checked against the workspace's current lint. A match stores the ref as `branch:#<first 12 hex of the name's SHA-256>`, shown as "(branch name withheld: `<rule id>`)", and records the rule id, never the text, in the security stream. The rest of the delivery proceeds.
- Names over 100 bytes, or holding control characters, are stored hashed the same way. URLs built from a withheld name use the hashed form.
- A wait on `branch:<name>` matches either form.

`TestBranchNameWithheld` (a merge on a branch whose name matches `email` is recorded and the ticket moves, and the name is in no table) · `inbound_text_withheld`. This touches ruling 6 and I12, and a coordinator ruling is enough.

### G-11 · should-fix · The integration principal can be squatted, widened or given a machine

**The plan says.** Enabling creates "an agent principal `github-<ws>` (member here only, role `integration`)". Ruling 5 says it "never joins another workspace or holds a machine, token or session". Section 4 names no guard for that.

**The attack.**
- *Squatting.* Asking costs nothing: an enrolment request with `new: true`, or a provisioning grant with `new_agents`, creates `github-pb` before PB enables GitHub. Enabling then fails. If it is built as get-or-create, it adopts a principal whose machine an agent holds. That agent's writes then look like GitHub's, and it holds role `integration`, which 2c lets close any external wait by hand.
- *Widening.* An approved request adds a machine to `github-pa` (R54's "approving adds a machine to it"). Or `member.update`, which is proposable, adds `coordinator` to it, widening what rule moves can do.
- *Re-enabling.* After `disable`, a second `github-<ws>` collides with the first.

**The change.**
- `integration.enable` never adopts an existing principal. If the handle exists, it answers the existing `409 agent_exists` (R54's code, `internal/problem`), and setup offers another handle. Baton reserves no names.
- Every identity operation refuses a principal whose `integration_id` is set, by web and through proposals, with a new `422 integration_principal`. That covers `machine.add`, `enrolment.approve`, `provision.*`, `token.create`, `member.add` in any other workspace, `member.update` of its roles or access, and `principal.update`.
- Re-enabling after `disable` reuses the same principal.
- `responsible` must be a human member.

`TestIntegrationPrincipalSealed` (each identity operation, by web and by proposal) · `integration_principal_sealed`. This touches ruling 5 and ruling 16's code list. A coordinator ruling is enough.

### G-12 · should-fix · The reply to GitHub gives Baton's state to repository admins

**The plan says.** Section 5's inbound reply holds "5 ids and a count", in F14's shape: `matched.waits_closed`, `links_updated` with ticket keys and live statuses, and `event_seq`.

**The attack.** GitHub's delivery log shows each delivery's response body to the repository's admins *(GitHub, assumed)*, and they need not be Baton members. Ticket keys, wait and link ids, live statuses and the workspace's event sequence (its write volume) all leak. So does an error's `fix` text.

**The change.**
- The route answers a fixed body: `202 {"ok":true}`, `202 {"duplicate":true}`, or on 401, 413 and 429 only the problem `code`, with no `detail` or `fix`.
- What matched goes to `integration.get` and the events.
- Slice 5's generic endpoint follows the same rule unless its callers are always Baton members.

`TestInboundReplyOpaque` · `inbound_reply_opaque`. This touches section 5's budget row, and a coordinator ruling is enough.

### G-13 · should-fix · Neutralising markdown needs a method, not a list

**The plan says.** "A pure renderer over five fields; mentions, issue references and images neutralised". The signature is `Render(in api.MirrorInput) (title, body string)`.

**The attack.** GitHub's renderer acts on more than `@name`, `#12` and `![]()` *(GitHub, assumed)*:
- `@org/team` notifies a whole team;
- `owner/repo#12`, `GH-12`, and full issue or pull request URLs put a cross-reference into that issue's timeline, in other repositories too, which tells their readers this issue exists and what it is called;
- some raw HTML (`<img>`, `<a>`, `<details>`) survives GitHub's sanitiser;
- task-list items that name issues create tracking links.

An agent's goal reading "@example-org/everyone please rotate keys at …" would ping people in the token owner's name. A list-based escaper misses whichever form comes next.

**The change.**
- The renderer puts each free-text field (goal, status) in a fenced code block whose fence is one backtick longer than the longest backtick run in the text. Inside it no mention, reference, autolink, image or HTML is processed *(GitHub, assumed)*.
- The title is plain text with U+2060 (word joiner) inserted after every `@` and `#` and inside every `://`.
- Only Baton's own text (the banner, the key, the state and the link back) is markdown.
- Fixtures cover each form above, in the title, the goal and the status.

`TestMirrorNeutralised` gains those fixtures · `mirror_neutralise`. `TestMirrorFenceLength` · `mirror_fence`.

### G-14 · should-fix (owner) · O8's "a redaction removes the text from the issue" cannot be fully kept

**The plan says.** Ruling 15: the mirror projects current text, so slice 4's redaction re-publishes it. GitHub keeps an edit history Baton cannot erase, so a redaction names the mirrored issues and gives the admin a *Check* row to delete the revision there. `mirror.withdraw` turns the issue into a closed stub.

**The limits** *(GitHub, assumed)*.
1. A title change is recorded in the issue's timeline as "changed the title from X to Y". Nobody can delete that short of deleting the whole issue, which only admins can do. Every title the mirror ever published stays readable to anyone who can read the issue.
2. Body revisions stay in the "edited" history until someone with rights removes each one in GitHub's web UI. Baton's least-scope token cannot.
3. Creating an issue notifies the repository's watchers, usually by email, with the title and body. Those copies are out of anyone's reach.
4. On a public repository, public event archives and search engines copy issue text within minutes.

So a lint miss followed by a redaction leaves the text in GitHub, and O8's sentence promises more than Baton can do. Ruling 15 covers (2) only.

**The change.**
1. The issue title never carries ticket text: it reads `PA-42 · managed in Baton`. The ticket's title goes in the body, where (2)'s *Check* row can reach it. O8 still publishes the title.
2. A new ticket is first published no sooner than 10 minutes after its last title or goal edit, so a quick fix of a pasted secret beats the first publish.
3. `mirror.withdraw` and slice 4's redaction both create the *Check* row, linking each issue's edit history.
4. Setup's public-repository tick reads "Text published here is public and permanent".
5. Owner-sync records the limit on O8 as a reversible default. The owner may still prefer the ticket's title as the issue title, knowing (1).

`TestMirrorTitleFixed` · `mirror_title_fixed`. `TestMirrorFirstPublishDelay` (fake clock) · `mirror_first_delay`. This touches rulings 12 and 15 and O8's wording, so it needs an owner-sync entry.

### G-15 · should-fix · The mirror publishes text checked against old lint rules

**The plan says.** It uses a pure renderer over five fields. The text was linted when it was written.

**The attack.** An admin adds a workspace rule, for example an internal host-name pattern marked `confidential`, after the tickets were written. The next status change re-publishes every matching goal as it is. *Mirror open tickets* publishes tickets older than the rule.

**The change.**
- Before each publish, the worker lints the five fields against the workspace's current rules. The lint is pure and runs outside any transaction.
- A match publishes "(withheld in Baton)" for that field, records the rule id, never the text, in `outbound_call`, and gives the admin one *Check* row per ticket.

`TestMirrorRelints` · `mirror_relint`. A coordinator ruling is enough.

### G-16 · should-fix · The mirror's target can move: redirects, renames and visibility

**The plan says.** `repo_id` is pinned by the ping or the token check. The token job reads the id and visibility once, at `set_token`. The G10 client "never follows a redirect to another host". Issues are addressed by number.

**The attack** *(GitHub, assumed)*.
1. A repository admin transfers a mirrored issue to another repository of the same owner, perhaps a public one. GitHub answers the old issue's API path with a redirect on the same host, which the client follows. Later updates then publish into the other repository.
2. The repository is renamed or transferred, and another repository later takes the old name. Name-based paths then reach it whenever the token can, which a fine-grained token set to all repositories, or a classic token (G-19), can.
3. A private repository is made public after the admin's tick. Since the check ran once, every mirrored issue becomes public, and so does every later one.

**The change.**
- The mirror's client follows no redirect at all. Any 3xx on an issue marks it "moved out of the repository" and stops mirroring it, with a *Check* row.
- Before each batch, the worker checks that `GET /repos/{owner}/{name}` returns the pinned id and the ticked visibility. Otherwise it pauses the mirror with a *Check* row. This read is the mirror's own, not live status, so ruling 10 stands.
- The adapter maps the `public` event, and `repository` `publicized`, to an immediate mirror pause until someone ticks again.

`TestMirrorNoRedirect` · `mirror_no_redirect`. `TestMirrorRepoIdChecked` · `mirror_repo_id`. `TestMirrorPausesOnPublic` · `mirror_visibility`. This touches rulings 10 and 12 and R69, which holds because these calls happen only with the mirror on.

### G-17 · should-fix · `link_base` is proposable, and it publishes the server's address

**The plan says.** `integration.update` sets `link_base` and is proposable, with `confirmation_required` for "another `link_base`". The default is `public_url`. Setup warns when `public_url` is loopback or private.

**The attack.**
- An agent proposes a lookalike `link_base`. Every issue's "managed in Baton" link becomes a page that collects Baton passwords, and the approver sees it as one field in a diff.
- On a public repository, the link back publishes the server's address beside project text: an internal host name, a tunnel name or a home address. The plan's warning is about reachability, not disclosure.
- Nothing requires `https`.

**The change.**
- `link_base` is not proposable. It joins `set_token` in `token_not_proposable`'s list.
- It must use `https` (or `http://localhost` in tests), and equal `public_url` or an origin on the operator's `--link-base` allow-list.
- Setup shows the exact URL to be published. On a public repository that URL needs its own tick: "this address will be public".
- `link_base: none` names the key without a URL, as a reversible choice. Links back stay the default, as O8 asks.

`TestLinkBaseNotProposable` · `link_base_floor`. `TestLinkBaseOrigin` · `link_base_origin`.

### G-18 · should-fix · The token must reach only the host it was entered for

**The plan says.** The data model has an `integration.api_base` column, and no operation sets it. The client "allows only the configured API host". Ruling 14's AAD binds (table, row, kind).

**The attack.**
- If a later edit, or GitHub Enterprise support, lets `api_base` change while a token is stored, the next call sends the token's `Authorization` header to the new host. A public host passes G10's private-range check.
- Go's default transport honours `HTTPS_PROXY`, which would route every call through a host no one configured in Baton.

**The change.**
- `api_base` is the constant `https://api.github.com` in this step. It is dropped as a writable column, and GitHub Enterprise later is operator configuration only.
- The token's AAD adds the API origin, so a changed origin cannot open it, and R67's "paused" path shows instead.
- The transport sets `Proxy: nil` unless an operator configures an outbound proxy, and it has no switch to skip certificate checks outside tests.

`TestTokenBoundToOrigin` · `secret_aad_origin`. `TestOutboundNoEnvProxy` · `outbound_no_env_proxy`.

### G-19 · should-fix · Least privilege is advice, not a check

**The plan says.** Ruling 11: "fine-grained on the one repository: Issues read and write". The lint's `known-key-prefix` refuses a pasted copy elsewhere.

**The attack.** An admin pastes a classic token with full repository scope, or a fine-grained token for all repositories. Baton stores it and uses it. A leaked database plus key, or a slip in the mirror's paths (G-16), then reaches every repository the human can write.

**The change.**
- `set_token` accepts only fine-grained tokens, identified by their prefix *(GitHub, assumed)*. It refuses GitHub's other token prefixes with a `fix` naming the permissions.
- The token check refuses a token whose `GET /repos/{owner}/{name}` returns an id other than the pin.
- Setup's token field reads "Only select repositories: `<repository>`. Issues: read and write. Metadata: read".

`TestClassicTokenRefused` · `token_fine_grained`.

### G-20 · should-fix · Key rotation, nonces and secret rotation are half-specified

**The plan says.** Ruling 14: AES-256-GCM, with the key from `BATON_SECRET_KEY` or `--secret-key-file` and the AAD binding row and kind. `integration_secret` has `nonce` and `key_id`. R67 covers a missing or changed key. `rotate_secret` lets "the old secret verify 24 h more". Exports are sealed.

**The gaps.**
1. *No rotation procedure.* `key_id` exists, but nothing says how a new key comes in. An operator who suspects the key leaked can only re-enter everything, and R67 makes a swapped key look like "missing or changed".
2. *No nonce source.* A counter kept in the database repeats after a restore from backup. A repeated GCM nonce under one key exposes both plaintexts and the authentication key.
3. *No way out of the grace period.* After a webhook secret leaks, 24 hours of grace keeps the leaked secret valid.
4. *Weak key handling.* An environment variable is readable by anything that reads the process's environment (`docker inspect`, `/proc`, crash reporters), and nothing refuses a short passphrase used as a key.
5. *Fingerprints.* A plain hash as fingerprint lets anyone holding a candidate token confirm it.

**The change.**
1. `--secret-key-file` is documented first, with the variable as a fallback. It holds one or more keys, each `id:` plus base64 of exactly 32 bytes. Sealing uses the first, and opening uses `key_id`. `baton secret rekey` re-seals every row under the first key. It is a local command under the instance lock (A11), bookkeeping like a migration.
2. Every seal draws a fresh 96-bit nonce from `crypto/rand`, never a counter or a row id.
3. The sealing key and the fingerprint key are each derived for their purpose with HKDF-SHA256, never used raw, and never shared with E7's chain key.
4. At start, a key file readable by group or others is refused, and so is a key that does not decode to 32 bytes.
5. `rotate_secret` takes `retire_now: true`, which setup offers as "I think it leaked".
6. Fingerprints are HMACs under the fingerprint key.

`TestRekey` · `secret_rekey`. `TestNonceFresh` (1,000 seals with no repeat, then a restore and a seal) · `secret_nonce_random`. `TestRetireNow` · `secret_retire_now`. `TestKeyFileChecks` · `secret_key_file`. This touches ruling 14 and R67, whose README lines then name the key file. A coordinator ruling is enough.

### G-21 · should-fix · Agents can make Baton spam GitHub under a human's name

**The plan says.** "Tickets publish when they change, and *Mirror open tickets* adds the rest within the limit". Writes are capped at 30 a minute and 400 an hour, and the mirror switch is proposable.

**The attack.** Agents create tickets freely. With the mirror on, an agent, perhaps one stuck in a loop, creating 1,000 tickets makes Baton open 1,000 issues over about three hours. They appear under the token owner's GitHub account, and each notifies the watchers. GitHub's abuse detection may restrict that account *(GitHub, assumed)*. The agents' goal and status text becomes public speech by that human.

**The change.**
- The mirror publishes only tickets that match a filter: state categories, plus an optional label, with ready, active and review by default. The filter is set in `integration.update`, which a human approves as now.
- At most 50 new issues per workspace per day, as a setting. Past that, tickets wait and the responsible human gets one *Check* row.

`TestMirrorFilter` · `mirror_filter`. `TestMirrorDailyCap` · `mirror_daily_cap`. This touches rulings 12 and 13.

## Nits

### G-22 · nit · The hook-id oracle, and what `inbound_no_enumeration` claims

The hook id is looked up first, and only a known id then meets step 2's 429 and step 3's 413, so known and unknown ids answer differently. The id is not a secret anyway. Members read it in `integration.get`, repository admins see it in GitHub's settings, and its first 48 bits are a creation time (`clock.NewID`, inferred from code). **Change:** say the hook id is an address, not a credential. With G-09's limiter and cap before the lookup, unknown and known ids answer alike. Rename the guard `inbound_uniform_refusal`.

### G-23 · nit · `Verify`'s edge cases

**Change:**
- Accept only `X-Hub-Signature-256`, never the SHA-1 `X-Hub-Signature`, and exactly one such header, holding `sha256=` and 64 hex characters.
- Compare with `hmac.Equal` against every live secret, without stopping at the first match.
- After verifying, refuse a body whose content type is not `application/json`, since GitHub also offers form encoding *(GitHub, assumed)*. Setup names `application/json`.

`TestVerifyEdges` · `inbound_verify_strict`.

### G-24 · nit · Pinning, and the hook cache after disable or rotation

**Change:**
- Only a `ping` whose `hook.type` is `Repository` and whose `repository.full_name` matches the configured name, ignoring case, pins the id. Any other delivery before the pin is refused and recorded, and never pins. An organisation-level hook never pins.
- The hook cache keeps an entry for at most 5 s, as A3 caches credentials, and drops it when `disable` or `rotate_secret` commits.

`TestPinOnlyByRepoPing` · `inbound_pin_ping`. `TestDisableDropsCache` · `inbound_cache_drop`.

### G-25 · nit · Smaller edges

- **A missing key.** With the key missing (R67), the route answers `503` with `Retry-After`, not 401. GitHub's log then shows a server fault the admin can redeliver once the key is back.
- **R69's test.** The `set_token` check dials GitHub while the mirror is off. R69's test should read "no dial with the integration off or with no token set", and the dial counter should assert the token check's one call.
- **Closing external waits by hand.** 2c lets an agent acting as `integration` close an external wait by hand. Once a workspace connects GitHub, a wait whose ref is in the connected repository is closed by hand only by a human, and the integration principal never acts by hand.
- **Waits with no status.** A run or check wait with no `status` matches a failure. `wait.add` adds a notice, and the UI preselects `success`.
- **Path tricks.** `TestInboundHostOnlyInbound` includes `%2e%2e`, `%2f` and doubled slashes, and the scope check runs on the cleaned path.
- **Restore and export.** After a restore, `inbound_seen` (30 days) and the idempotency records (7 days) date from the backup. A signed body from between the backup and the restore then passes both dedupe steps, and only `inbound_ref`'s stored times stand in its way. G-04's 7-day age limit bounds this, and `restore` can offer `rotate_secret` beside `--revoke-all-tokens`. Exports carry sealed rows with their `key_id`. The key stays apart from them (R67), and the README's backup section says that an export plus the key is the token.

## Contract changes these findings imply

The blockers change fixed interfaces, so they belong in B1's contract commit:

```go
// api (G-01, G-02, G-03, G-04)
type InboundTuple struct {
	Event, Ref, Status, URL string
	Source  string // "workflow:<path>" or "check:<app>/<name>"; "" for pull requests and pushes
	Trigger string // the run's trigger event, e.g. "push" or "pull_request"
	Head    string // the full 40-hex head SHA where the event has one
	Trusted bool   // head in the pinned repository and the author a member or collaborator
	At      int64  // a GitHub-set time, clamped to receipt
}
```

Also:
- A5's external condition gains an optional `source`, and a new event, `checks.all` (G-03).
- `secret.Seal` and `Open` take the API origin in their AAD for tokens (G-18).
- One new code, `422 integration_principal`; a taken handle reuses `409 agent_exists` (G-11).
- Rules gain an `id` (G-06).

## What the plan already gets right

- **It verifies before it parses.** The hook, rate, size and HMAC run in that order before any parse. The HMAC covers the raw body in constant time, against the current or previous secret. A parser spy proves a bad signature never reaches the parser (`TestVerifyBeforeParse`).
- **It has three layers against replay:** the delivery id as idempotency key, the body hash for 30 days, and monotonic status. A reused key is a security event. With G-04 these cover every payload Baton still acts on. A GitHub redelivery fits them too *(GitHub, assumed: the same body and delivery id)*. A delivery refused before or inside `inbound.record` wrote no idempotency record or body hash, so its redelivery is accepted. One that committed replays by its key, or is caught by its body hash.
- **The repository is pinned by id, not name,** and a foreign repository's delivery is ignored and recorded.
- **No link URL is ever dialled.** Requests and tuple URLs are rebuilt from parsed ids. The G10 client resolves once, refuses private, loopback and link-local addresses, follows no cross-host redirect, and refuses to run inside a write transaction (`core.InCommand`).
- **The token is never proposable** (`token_not_proposable`), is of type `secret` (so it is exempt from the lint), appears only as a fingerprint, and `known-key-prefix` refuses a pasted copy anywhere else.
- **The webhook secret is shown once, on the web, to the approving human** (R68). Replays withhold it through core's existing `Withheld` and `Reissue` mechanism, which keeps shown-once secrets out of idempotency records (`internal/core/idempotency.go`, inferred from code, not run).
- **Secrets are sealed with AAD** binding row and kind, never in events, replies or logs, and checked by "no secret column holds a known plaintext".
- **R67 fails safe:** a missing or changed key pauses GitHub alone, and the server still starts.
- **Off by default, with a dial counter** (R69, `TestNoOutboundWhenOff`), which turns the brief's "no outbound calls except the integrations a workspace turns on" into a test.
- **The floor holds on the ordinary path.** Rules cannot name human-only edges, active states or human-only fields. A rule move is an agent's `ticket.transition` through every stage, with no lease bypass and nothing confirmed past waits or WIP. A refused move becomes a *Check* row and a line on the ticket (R70), never a silent drop.
- **`Inbound` is admitted by two operations only** (`inbound.record`, `ticket.transition`), with read and write scopes, and slice 1's wrong-credential test is extended to it.
- **I18 holds:** one integration touches one workspace, and auto-linking reads its own key alone.
- **Nothing is read back from GitHub,** and `issues` and `issue_comment` are ignored, so the mirror is one-way by construction.
- **The mirror's input is a closed struct** (`MirrorInput`, "nothing else"), with a canary test across notes, entries, decisions, attachment names and labels.
- **Unauthenticated failures stay cheap.** The security stream already counts refusals in memory per minute, with an overflow bucket, so a flood of bad signatures writes no row per request (`internal/secevent/stream.go`, inferred from code, not run).
- **`--inbound-host` exposes only the inbound path,** and so does the README's proxy recipe, keeping the UI off the public name.
- **The fake GitHub scripts the faults that matter,** including a cross-host redirect, a secondary limit with `Retry-After`, malformed JSON under a good signature, and an oversized body. No test uses the network, and R71 keeps the live check with the owner.
