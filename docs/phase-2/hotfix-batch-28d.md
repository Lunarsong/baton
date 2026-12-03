# Hotfix batch 28, integrity lane: redaction, archived proposals and the follow-ups

R367's integrity parts: redacting an answer given again (BAT-130), archived workspaces' proposals (BAT-134), and three follow-ups held by earlier batches. Every part is product-wide (R147). Built on 8c95fc86.

## Premise

Checked on the base, 8c95fc86:

- **BAT-130.** `decision.Replay` (internal/decision/check.go:88-93) skips a redacted event whole, its `version_after` included, so the next event of the same decision fails the version chain at check.go:102-104. The redacted object's row is left to the redaction's record only at the end (check.go:249-256, `check.RedactedObjects`), not in the loop. An answer given again is an override (decision/answer.go:852-883: `decision.answered` at the next version, then `decision.overridden` at the same one). redaction.apply rewrites only the event's payload and sets `redacted` (redact/apply.go:248), so `version_after` stays. Reproduced with `TestRedactAnswerGivenAgain`, both engines: redacting the agent's answer, "decision.answered at seq 3 has version_after 3 after version 1"; redacting both, "decision.overridden at seq 4 has version_after 3 after version 1"; World.Check and `app.AuditVerify` (World.Audit) both report it. Redacting the person's answer alone passes. The redaction is right (the event's payload carries the text); the check is wrong.
- **BAT-134.** `listProposals` (internal/proposal/read.go:359-490) has no workspace-archived condition; `ProposalListIn` (internal/api/proposal.go:97-102) has no `archived`. Needs me and feed.list carry `core.LiveWorkspace` (needs/needs.go:92, feed/list.go:111); workspace.list takes `archived=true` for an operator in a web session (workspace/read.go:35-43, `Actor.ReadsArchived`).
- **Follow-ups.** No test pins needs.get's Review count over two workspaces (internal/needs/review_test.go:96 and :255 are one workspace each; hotfix-batch-25.md:208). `NeedsGetOut.Unread`'s enum is `decide,ratify,approve,answer,unblock,check,fyi,asked`, without `review` (internal/api/needs.go:338). A10 (docs/phase-1/api-reference.md:355-365) lacks the proposal, agent, grant, lint, view and focus events (design-docs-results.md:3144).

**Plan.** (1) The decision replay checks a redacted event's version and takes it, without reading its payload. (2) proposal.list keeps to live workspaces through `core.LiveWorkspace`; `archived=true` lists the archived workspaces' proposals instead, an operator's in a web session (anyone else's list is then empty), as workspace.list does. (3) A two-workspace Review pin; `review` in the enum, gen-api and drift; A10 completed from the event types the code writes, with a test that A10 names each.

**Verification standard.** Each behavioural change has a test red without it on both engines, and the red run is named; the focused packages pass whole on both engines; guard-check on redact and proposal; gofmt, go vet, TestImportGraph; gen-api and drift for the API change.

## Commits

| Commit | What |
|---|---|
| `500dabb7` | BAT-130: the decision replay takes a redacted event's version |
| `302e38c4` | BAT-134: proposal.list leaves out an archived workspace's proposals; `archived=true` for an operator |
| `db7c60b8` | Follow-ups: `review` in needs.get's unread enum, the two-workspace Review pin, A10 names every event an operation records; gen-api for these and BAT-134 |
| this record | The record |

`302e38c4` changes the API without its generated files; `db7c60b8` regenerates `api/openapi.json` and `web/src/api/schema.d.ts` for both, and carries the reference row of proposal.list. The branch checks clean as a whole.

## BAT-130: redacting an answer given again

**The cause.** The check, not the redaction. A redacted event's payload is redaction's marker, but its `version_after` is the event's own. `decision.Replay` skipped a redacted event before it took that version, so the decision's next event (the person's `decision.answered`, or `decision.overridden` when both answers were redacted) read as a gap in the versions. The row comparison already leaves a decision with a redacted event to the redaction's record (`check.RedactedObjects`); only the version chain in the loop tripped.

**The change.** `internal/decision/check.go`: a redacted event of a decision the replay holds is checked against the version chain and its version taken, its payload unread. A redacted `decision.raised` or `decision.recorded` is handled as before.

**Tests.**

| Test | Grade | Red run |
|---|---|---|
| `TestRedactAnswerGivenAgain` (internal/redact): an agent answers, lead overrides; redact the first answer's text, the second's, or both; World.Check and `w.Audit` (`app.AuditVerify`, the function `baton audit verify` runs, on a read-only open); with both, neither word in any table | keep | Base 8c95fc86, both engines: first, "decision.answered at seq 3 has version_after 3 after version 1"; both, "decision.overridden at seq 4 has version_after 3 after version 1", from World.Check and from the audit alike. "second" was green on the base: redacting the last answer leaves no event after it |
| `TestDocNeedsUpdatingRedacted` (internal/doc) now ends with `w.Check` | keep | Base check.go, both engines: "decision.overridden at seq 7 has version_after 3 after version 1" (the probe design-docs-results.md:2259 recorded) |

## BAT-134: archived workspaces' proposals

**The change.** `internal/proposal/read.go`'s `listProposals` carries `core.LiveWorkspace("w")`, so an archived workspace's proposals leave proposal.list as they leave Needs me. `archived=true` (`ProposalListIn.Archived`) lists the archived workspaces' proposals instead, for an operator in a web session (`Actor.ReadsArchived`); anyone else's list is then empty, as workspace.list's is. The cursor's print names `archived` when it is set, so a live page's cursor does not page an archived list. proposal.list's summary and its reference row say so. proposal.get is unchanged.

**Tests.**

| Test | Grade | Red run |
|---|---|---|
| `TestArchivedWorkspaceProposals` (internal/proposal): a proposal in PA and one in PB; PA archived: lead's and ada's (an admin of both, not an operator) lists hold PB's alone, lead's archived list PA's, ada's and coord-b's archived lists none; restored: both back, the archived list empty; World.Check | keep | Base, both engines: 400 validation_failed, "archived: unknown query parameter". With the guard `workspace_archived_hidden` off, guard-check's rows (below) |

**Guard rows.** `internal/proposal/guardcases.txt`: `workspace_archived_hidden` fails `TestArchivedWorkspaceProposals` on sqlite and postgres.

## The follow-ups

- **needs.get's Review over two workspaces.** `TestNeedsReviewTwoWorkspaces` (internal/needs): pat, assigned to a ticket in review in PA and in PB, counts 2 and reads both rows; narrowed to PA, one row and the count still 2. A pin of the present behaviour: green on the base. Mutant, `ticket.Review` keeping the last workspace's rows alone (`out = rows`): "count 1, rows [PB PB-1]; want 2, [PA PA-1 PB PB-1]" and "narrowed to PA: count 1, rows []", restored and compared. Keep.
- **`review` in the unread enum.** `NeedsGetOut.Unread`'s enum names `review` (internal/api/needs.go); gen-api, drift clean. `TestUnreadEnumNamesEverySection` (internal/needs, internal test): every section of every part a busy server can leave unread (`partSections`) is in the enum. Red on the base: "unread's enum [decide ratify approve answer unblock check fyi asked] lacks review, which part owed holds". Keep.
- **A10 lists every event type.** The list is derived from the code: every operation's declared `Events` in the registry (system operations included), and the `Event*` constants and event-type literals of every package. A10 lacked 39: the people, agent and access events (`setup.completed`, `person.*`, `agent.*`, `member.updated`, `connection.added`, `.confirmed`, `.updated`, `.revoked`, `enrolment.*`, `grant.*`, `workspace.created`, `.archived`, `.restored`), the five `proposal.*`, the six `lint_rule.*` and `lint_allow.*`, `view.saved` and `view.deleted`, and `decision.reopened`, `attachment.withdrawn`, `template.retired`, `ticket.sent_back` and `ticket.state_remapped`. A new paragraph names them. `focus.changed` was already named. `TestA10NamesEveryEvent` (internal/api) reads A10 and fails for any event an operation declares that A10 does not name: red before the paragraph with those 39. It covers the registry's events; the events no operation declares (`server.stopped`, `server.restarted`, `clock.jumped`, `restore.completed`, `blob.swept`, `workspace.purged`, `wait.reopened`, `ticket.archived`) were compared by hand and are all in A10's system events. Keep.

## Checks

At `db7c60b8`, both engines (`BATON_REQUIRE_PG=1`, `go test -count=1 -json`; tests and engine subtests counted together):

- BAT-130's packages: decision 242, redact 149 and doc 254 pass.
- BAT-134's and the follow-ups': proposal 201, needs 181 and 1 skip (by design), api 26 and store 20 pass.
- guard-check, each alone: `./internal/proposal` 92 cases, every case as expected (the two `ok*` rows are `code_reissued`'s, not this lane's); `./internal/redact` 42 cases, every case as expected.
- gofmt none; `go vet ./...` clean; TestImportGraph ok; `scripts/gen-api.sh` then `scripts/check-api-drift.sh`: none, 180 operations. The web's only change is the generated `schema.d.ts`; `npm --prefix web run typecheck` passes.
- **`baton audit verify`, the binary, on a copy.** A real world (`apitest.NewReal`, SQLite) where rev-1 answers, lead answers again, and both answers' text is redacted, copied with `VACUUM INTO` to a data directory of its own: the base's binary (8c95fc86's check.go) exits 1, "a decision row that its events do not rebuild: … decision.overridden at seq 9 has version_after 3 after version 1"; this branch's exits 0, 4 streams and 94 checks verified. The test that made the copy was a throwaway, not committed.

**R90 triage.** No failure outside the red runs above.

## Found

- The same skip is in the other replays that check a version chain (item, entry, wait, link, proposal, ticket's summary: each `continue`s past a redacted event before taking its version). An object whose redacted event has a later event of its own (an item updated twice with the first update's text redacted, say) would likely trip each one as BAT-130 did. Not probed; a card of its own.

## BAT-146: every replay after a redacted event

### Premise

Checked on 4e7fff83. A redaction makes a carrying event's payload the marker (`{"at", "reason", "redacted_by"}`) and sets `redacted`; its `version_after` and `ticket_ids` stay (redact/apply.go:236-258). It takes every event of the target's objects whose payload holds the text (redact/locate.go:421-449), so the events it reaches are those that carry a registered column (redact/register.go:16-58):

- **item** (item/check.go:133-138). A redacted event `continue`s before the version check (:164-166). A redacted `item.added` is remembered (`redactedAdd`) and its later events are skipped; a redacted `item.updated` is not, so the item's next `item.updated` reads a gap. Text, done_when and evidence ride `item.added` and `item.updated`'s set; drop_reason rides `item.updated`. An item is updated again after any of these.
- **wait** (wait/check.go:330-332). Every redacted event is skipped and none is remembered, so a redacted `wait.added` leaves the wait unknown and its next event reads "before wait.added" (:361, :375). Condition and reason ride `wait.added`; cancel_reason rides `wait.cancelled`, after which a wait has no event. So the failure is the creation's, not the version's.
- **entry** (entry/check.go:90-95). A redacted `entry.appended`, `handoff.written` or `review.submitted` is remembered (`redactedAppend`) and its entry's later events are skipped (:187-193). Every text-bearing `entry.state_set` (declined or withdrawn with a reason, resolved with a resolution, a question closed with its ticket) leaves the entry where nothing moves it again, except a question closed with its ticket, whose reopen reads `closed_seq` from that event's payload (entry/closewith.go:86-101) and so passes a redacted one by. Another entry's `entry.appended` moves an entry too (an answer, a successor: :160-181), and that event's own redaction hides the move.
- **link** (link/check.go:150-155). A redacted `link.added` is remembered and `link.removed` is skipped after it (:169-174); `link.removed` ends a link. Pinned by `TestRedactedCreationThenChanged` (a link redacted, then removed).
- **proposal** (proposal/check.go:226-236). A redacted `proposal.created` is remembered; a redacted later event's version is taken against the chain, as 500dabb7 does for decisions. Reason and body ride `proposal.created`; decide_reason rides `proposal.denied` and `proposal.withdrawn`, which end a proposal. Pinned by `TestRedactedProposal` (created redacted, then denied; the denial redacted).
- **summary** (ticket/check.go:460-516). The replay reads no `redacted` column: a redacted `summary.updated` parses as an empty set and its version is taken. The ticket replay (:104-195) reads its events the same way, so a redacted `ticket.created` leaves the ticket's state empty for its next `ticket.transitioned` (:161).

**Plan.** One probe, `TestRedactThenChangedAgain` (internal/redact): per kind, redact a text-bearing event and then write another event of the same object; World.Check and `w.Audit` on both engines. Kinds: item (text updated, redacted, then done), wait (reason redacted, then cancelled), summary (notes redacted, then updated), entry (an answer redacted, then its question taken back), ticket (title redacted, then moved). Fix each red one in its replay: a redacted event of a held object has its version checked and taken, its payload unread; a redacted creation is remembered, as item and link do. No shared helper: the two shapes and the replays' types differ.

**Verification standard.** Each fix's subtest is red on both engines without it, the red run named; the changed packages and redact, decision, doc pass whole on both engines; guard-check on redact and each changed package alone; gofmt, go vet, TestImportGraph; `baton audit verify` on a SQLite copy with each kind redacted, the base binary and this branch's.

### Each replay

| Replay | Probe | Result |
|---|---|---|
| item | `TestRedactThenChangedAgain/item`: an item's text set by `item.update`, redacted, then the item done | Red on 4e7fff83, both engines, from World.Check and the audit alike: "item.updated at seq 5 has version_after 3 after version 1". Fixed in `56a5e418`: a redacted event of an item the replay holds has its version checked and taken, its payload unread |
| wait | `TestRedactThenChangedAgain/wait`: a wait's reason redacted, then `wait.close` | Red on 4e7fff83, both engines, World.Check and the audit: "wait.closed at seq 4 before wait.added". Fixed in `56a5e418`: a redacted `wait.added` is remembered and the wait's later events are left to the redaction's record, as the item and link replays do. Not 500dabb7's shape: `wait.cancelled`, the only later wait event that carries text, ends a wait, so no version gap follows a redacted one |
| summary | `TestRedactThenChangedAgain/summary`: a summary's notes redacted, then its next step updated | Green on 4e7fff83: a pin. The marker parses as an empty set, and its version is taken |
| link | `TestRedactedCreationThenChanged` (a link's url redacted, then the link removed) | Green: a pin. `link.removed` ends a link |
| proposal | `TestRedactedProposal` (a reason redacted, then denied; the denial's reason redacted) | Green: a pin. The replay takes a redacted later event's version already; denied and withdrawn end a proposal |
| entry | `TestRedactedEntryClosedLater` (a status and a question redacted, then superseded and answered) | Green: a pin for the entry's own events. Another entry's redacted event that moved it is under Found |

### Commits

| Commit | What |
|---|---|
| `53eafebf` | The premise note |
| `56a5e418` | The item and wait replays after a redacted event; `TestRedactThenChangedAgain` |
| this record | The record |

### Tests

| Test | Grade | Red run |
|---|---|---|
| `TestRedactThenChangedAgain` (internal/redact): item, wait and summary, each redacted and then changed; World.Check, `w.Audit`, and the word in no table | keep | 4e7fff83's check.go, both engines: item and wait as above; summary green there (a pin) |

### Checks

At `56a5e418`, both engines (`BATON_REQUIRE_PG=1`, `go test -count=1 -json`; tests and engine subtests counted together): redact 159, decision 242, doc 254, item 77 and wait 78 pass.

- guard-check, each alone: `./internal/redact` 42 cases, every case as expected; `./internal/item` 46 cases, every case as expected; `./internal/wait` 54 cases, every case as expected, with 2 rows marked `ok*` (failed first on a 500 or a panic) that the kept tail of the log does not name. No guard is added or changed.
- gofmt none; `go vet ./...` clean; TestImportGraph ok.
- **`baton audit verify`, the binary, on a copy.** A real world (`apitest.NewReal`, SQLite) with an item's text, a wait's reason and a summary's notes redacted in one apply, then the item done, the wait closed and the summary updated, copied with `VACUUM INTO` to a data directory of its own: the binary built at 4e7fff83 exits 1, "item.updated at seq 11 has version_after 3 after version 1" and "wait.closed at seq 12 before wait.added"; the binary built at `56a5e418` exits 0, 4 streams and 94 checks verified. The test that made the copy was a throwaway, not committed.

**R90 triage.** No failure outside the red runs above.

### Found

Each reproduced on 4e7fff83 and on `56a5e418`, both engines, by a subtest of the probe above, then left out of the committed test (a committed test is green). Not fixed here: each needs a rule of its own, not a redacted event's version.

- **A ticket whose title is redacted, then moved.** `ticket.create` with the title holding the word; redact `ticket.title`; `ticket.transition` to wont-fix. World.Check and the audit: "ticket.transitioned at seq 4 moves from backlog, but the ticket was in " (an empty state). The ticket replay (ticket/check.go:104-195) reads no `redacted` column: a redacted `ticket.created` parses as a ticket with no state, so the next move's `from` check (:161) fails. A ticket field a move set and a redaction took leaves a `ticket.transitioned` with no `from` (read, not probed), which fails the same check at once. A fix needs the replay to hold a ticket's state as unknown after a redacted event and take it again from the next move. This is the most common redaction there is.
- **An answer redacted, then its question taken back.** A question to any_human; lead's `entry.append` answer holding the word closes it; redact the answer's `entry.body`; the asker's `entry.set_state` to open. World.Check and the audit: "entry.state_set at seq 5 moves from answered, but the entry was open" and "has version_after 3 after version 1". The answer's own `entry.appended` closed the question (entry/check.go:160-181), and its redaction hides that move; no event of the question's records it. A successor redacted, then its superseded entry moved, would read the same way (not probed).
- **A question closed with its ticket, whose reason is redacted.** The reopen reads `closed_seq` from the closing `entry.state_set`'s payload (entry/closewith.go:86-101), so after a redaction of that reason the ticket's reopen leaves the question closed (read, not probed; the reason is the state's name, so a redaction reaches it only when someone names that column).

## Review (round 1)

**Direction fit.** The branch does what R367 asks of BAT-130 and BAT-134 and the three follow-ups, and what BAT-146 asks of every replay after a redacted event. Nothing it changes goes against a ruling.

**Verdict.** Merge, with the pin below.

**Findings.**

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | should | No test pinned the replays' version-gap check. With the decision replay's gap check gone (`internal/decision/check.go`, the non-redacted path), the whole decision and redact packages passed on both engines. | Applied in `16ab60b9`: `TestReplayTakesNoGap` (internal/redact) moves a `decision.answered`'s and an `item.updated`'s `version_after` by hand, with the event table's update trigger off. Each replay reports it, and passes once it is moved back. With the item's update redacted, the item replay still reports it. Keep. |
| 2 | for a card | This lane's Found covers three cases: a ticket whose title is redacted and is then moved; an answer redacted and then its question taken back; and a closed question's reopen. Each fails on the base too. | Left to the coordinator, as the record says. |

**Integrity after redaction (lens 6).** A tampered event cannot pass as a redacted one. The event table refuses an `UPDATE` except one that writes the redaction marker: the pin had to drop the `event_no_update` trigger on both engines to tamper. The chain hash covers `version_after`, `type`, `object_id` and `payload_hash` (store/event.go `HashFields`). The verifier accepts a redacted event only if three things hold: its payload is exactly the three-key marker, a later `redaction.applied` names its seq, and that event carries the original payload hash (check/verify.go `redactionMarker`, `nameRedactions`). `core/chain_test.go` pins each column and the unnamed marker. The replays now take a redacted event's version, but still check it against the chain: mutant M2b shows that check matters.

**Archived proposals (lens 7).** An operator's `archived=true` and a non-operator's empty list are pinned by `TestArchivedWorkspaceProposals`, and so is restore (mutant M4). The cursor's hash names `archived` (read.go `listProposals`). That was read, not probed.

**Mutants** (each restored and compared with `git show HEAD:<file> | cmp`):

| Mutant | Result |
|---|---|
| M2a: the decision replay takes any event's version without the gap check | Survived the lane's tests: decision and redact whole, both engines, ok. Killed by `TestReplayTakesNoGap` on both engines. |
| M2b: the item replay takes a redacted event's version without the gap check | Killed by `TestReplayTakesNoGap` on both engines. |
| M4: proposal.list's archive filter dropped for `archived=false` | Killed by `TestArchivedWorkspaceProposals` on both engines ("lead's list: [PA-P1 PB-P1], want [PB-P1]"). |

**Checks.** The lane's results are reconciled. Lane 1's JSON logs: 645 passes (decision 242, redact 149, doc 254) and 428 passes with 1 skip (proposal 201, needs 181, api 26, store 20). Lane 2's: 810 passes (redact 159, decision 242, doc 254, item 77, wait 78). No failures. No test skip is added on the branch. This review's runs: `TestReplayTakesNoGap` on both engines, green unmutated and red under M2a and M2b; M2a against decision and redact whole; M4 against `TestArchivedWorkspaceProposals`; internal/redact whole, both engines, ok with `TestReplayTakesNoGap` in it at `16ab60b9`. The test's trigger drop leaves the other tests' worlds as they were.
