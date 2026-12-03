# Hotfix batch 3: small fixes beside slice 3 (R197)

**Summary.** Six small fixes on phase-2-build, each for every operator's Baton, kept clear of slice 3's areas (claims, the feed and stream, notices, notifications, views, the digest's parts, the board's lanes and Team's grid): BAT-39 (`unrelated_to_all`), BAT-25 (a second workspace for an enrolled host), BAT-14 (the enrolment flood limit), BAT-22 (Add connection before the agent list loads), BAT-13 (the README's goal before *ready*) and BAT-35's guidance (pictures, in the product's agent docs).

## Premise

Confirmed at bd5cdd18.

**BAT-39.** A request blocking tickets that carry answered human-backed decisions must name each one in `supersedes` or `unrelated_to`, and `unrelated_to` takes at most 20:
- `internal/api/decision.go:309` (`DecisionRaiseFields.UnrelatedTo`) and `:370` (`DecisionAmendFields.UnrelatedTo`): `maxItems:"20"`.
- `internal/decision/raise.go:436-457`: the raise reads the decisions in force on its `blocks` (`inForceBackedOn`) and refuses `422 supersedes_or_unrelated_required` for each one named in neither field.
- `internal/decision/lifecycle.go:172-186`: an amendment does the same for the tickets it adds to `blocks`, against the `unrelated_to` it sends or the one stored.
- So a ticket carrying 21 or more such decisions can never be blocked by a new request. `decision.record` (`lifecycle.go:1098-1110`) has the same rule; R197 and the brief name raise and amend, so `record` is a follow-up.
- The stored list and the history: the raise stores `unrelated_to` on the row (`raise.go:506`) and in `decision.raised`'s payload (`raise.go:556`); the amendment in `decision.amended`'s (`lifecycle.go:383-386`). Neither the view (`api/decision.go:736`) nor the payloads cap the list.

**BAT-25.** A host enrolled as connection C1 of agent X runs `baton enroll --request --agent X --role B=ROLE` from the same configuration directory, so with the same install id (`internal/cli/enroll.go:123,138`):
- `internal/identity/enrolment.go:1500-1507`: the approval always adds a new connection C2 for X.
- `internal/identity/connection.go:691-698`: the pickup (`connection.enroll` with the request's code) refuses `403 connection_mismatch`, "This configuration directory is already enrolled as connection C1", because a live connection of X already holds that install id.
- Reproduced through the CLI against a test server at 6952da18 (see *BAT-25*), where `connection.enroll`'s Load (`loadPickup`) also refuses a request whose connection is already enrolled.

**BAT-14.** The card: a sixth request from one address in 10 minutes got `429 rate_limited` for 8½ minutes, though the earlier five were approved; every agent on one machine shares the loopback address.
- `internal/identity/enrolment.go:551`: `admitRequest` takes a place in the in-memory window (`auth.Window`, `internal/auth/request.go:101-145`: 5 per 10 minutes a key) for every request, and nothing gives it back when the request is approved or denied.
- `pendingCap` (`enrolment.go:500-536`) already counts only pending requests (`pendingFrom`, `:466`).
- There is no cancelled state (`internal/api/enrolment.go:112`: pending, approved, denied, expired). An expired request leaves the window as it expires, since both last 10 minutes.
- A held-back request writes no row (R57): only the security-event stream records the refusal (`internal/auth/identify.go:597-603`), and no read shows it on Approve.

**BAT-22.** `web/src/pages/team/Connections.tsx`: the dialog's agent is empty until the workspace's members load (`:465-467`). A submit before then returns at `:526` on `!handle` with nothing shown, because the handle's error is shown only for another agent (`handleError`).

**BAT-13.** The README's agent walkthrough (*Enrolling an agent*, step 4) gives the goal inside `ticket.create`. It never shows setting the goal on a ticket made without one, which is what an agent that moves its new ticket to *ready* needs.

**BAT-35.** The README's agent sections say how to attach files and how to give a decision's options pictures, but never ask an agent to: before and after screenshots on a UI change, a picture per option on a visual choice, design pages attached as pictures. There is no agent guide under `docs/`; the README is the product's agent documentation.

**Plan.**
1. BAT-39: `unrelated_to_all` on `decision.raise`'s and `decision.amend`'s fields. Load names every decision in force on the blocked tickets (for an amendment, all the tickets it will block), less the one `supersedes` names, and adds them to any list sent. The stored `unrelated_to` and the `decision.raised` or `decision.amended` payload name them, with `unrelated_to_all: true`. The list keeps its cap of 20. OpenAPI and `schema.d.ts` regenerated; the API reference's A6 rule, error row and `decision.amend` row.
2. BAT-13 and BAT-35: the README.
3. BAT-22: the dialog says it is loading the agents, and a press while it loads is carried out once they arrive.
4. BAT-14: the window gives back a request's place when it is approved or denied. Approve's row for a held-back request: a design is proposed in *Status*.
5. BAT-25: reproduce with the CLI, then fix at the pickup or the approval (see *Status*).

**Verification standard.** Each fix ships with a test that is red without it, named here with its red run. BAT-39: a decision test on both engines with 25 answered human-backed decisions on one ticket, refused with 20 named, and raised and amended with `unrelated_to_all`, the row and the history naming all 25.

## BAT-39: `unrelated_to_all`

**Cause.** `unrelated_to` lists at most 20 decisions, and a request must name each answered human-backed decision in force on the tickets it blocks, so a ticket carrying 21 or more could not be blocked (premise above).

**Fix.**
- `decision.raise`'s and `decision.amend`'s fields take `unrelated_to_all` (`internal/api/decision.go`). The list keeps its cap of 20.
- A raise's Load (`internal/decision/raise.go`) adds to the list sent every decision in force on its `blocks` but the one `supersedes` names, in number order (`withCovered`, `internal/decision/lifecycle.go`). The naming rule then reads that list, and the row stores it.
- An amendment's Load adds every one in force on the tickets it will block, those it adds and those it keeps, to the list it sends or, if it sends none, the one stored. The rule for the tickets it adds reads the same.
- `decision.raised` and `decision.amended` carry the list in `unrelated_to`, with `unrelated_to_all: true` (`internal/decision/payload.go`), so the history names each decision the field covered.
- The refusal's fix names the field (`internal/problem/codes.go`, and the amendment's own fix).
- OpenAPI and `web/src/api/schema.d.ts` regenerated. The API reference's A2 rows for `decision.raise` and `decision.amend`, the A6 raise rule and the error row.

**Test.** `TestUnrelatedToAll` (`internal/decision/unrelated_all_test.go`), on both engines, with 25 answered decisions on one ticket:
- 20 listed is refused, naming the other five, and 21 is `400`;
- `unrelated_to_all` raises it, and the row and `decision.raised` name all 25;
- with `supersedes`, the superseded one is left out;
- an amendment adding the ticket is refused without the field, and with it stores the key sent and then the 25, which `decision.amended` names.

Red run: with `internal/api/decision.go`, `internal/decision/raise.go`, `lifecycle.go` and `payload.go` as at bd5cdd18, it failed on SQLite at its first `unrelated_to_all` raise (`400 validation_failed`, "fields.unrelated_to_all: unexpected property"), after its two refusals passed. Grade: keep.

**The loose ends (R198).**
- `decision.record` takes `unrelated_to_all` in its fields as a raise does: its Load adds every decision in force on its `tickets` but the one `supersedes` names (`withCovered`), the naming rule reads that list, the row stores it, and `decision.recorded` carries it with `unrelated_to_all: true`. OpenAPI and `schema.d.ts` regenerated; the API reference's `decision.record` row names the field.
- The web Raise form (`RaiseDecision.tsx`): a `supersedes_or_unrelated_required` refusal's `in_force` is kept for the tickets it was refused for. When those and the keys typed in Leaves in force are more than 20, and Supersedes names none of them (`leavesAllInForce`, `web/src/lib/decisions.ts`), the form says so under Leaves in force (`raise-unrelated-all`: "The tickets it blocks carry 21 answered decisions, more than Leaves in force lists (20). Asking leaves every one of them in force, and the decision names each.") and the next Ask sends `unrelated_to_all: true`. The form cannot know the count before the first refusal: no read lists the decisions in force on a ticket.
- The amendment's kept-ticket branch is tested (below).

**Tests of the loose ends.**
- `TestUnrelatedToAll` grows two parts, both engines. An amendment keeping the ticket in `blocks`, with a 26th decision answered on it since, sends only `unrelated_to_all` and stores the 25 and the 26th. Red with the kept-ticket loop taken out of the amendment's Load (`snap39/red-kept.txt`): the 25 alone, on both engines. Then `decision.record` with 20 listed is refused `422`, and with `unrelated_to_all` its row and `decision.recorded` name all 26. Red before the change (`snap39/red-record.txt`): `400 validation_failed`, "fields.unrelated_to_all: unexpected property", on both engines. Grade: keep.
- `decisions.test.ts`, "leavesAllInForce": true past 20 decisions in force counted once across the refusal's and the typed keys, false at 20 or when Supersedes names one of them; the note's words with the count. Red before the change (`snap39/web-red.txt`): `leavesAllInForce is not a function`. Grade: keep.
- `e2e/35-decision-raise.spec.ts`, "a ticket carrying 21 answered decisions", desktop and phone: 21 decisions raised on one ticket through the API, each leaving those before it in force, and answered by a person; the form shows no note before Ask, then, after the refusal, `raise-unrelated-all` in its words with 21; the next Ask raises the decision, which leaves all 21 in force and names each in `unrelated_to`. Red against a baton built with `RaiseDecision.tsx` and `decisions.ts` as before a1f5b75 (`checks/pw-raise-red.txt`): no `raise-unrelated-all` after the refusal. Grade: keep.

## BAT-13 and BAT-35: the README

- **BAT-13.** *Enrolling an agent*, step 4, creates the ticket without a goal, sets it with `summary.update` at the summary's version 1, then moves the ticket to *ready* at its version 1. The note under it says why and gives the other way, the goal in `ticket.create`'s `summary`. The versions: the slice 2a demo's ticket made without a goal has its summary at version 1 (`demo/slice-2a.sh:313-325`), and `summary.update` changes the ticket row's `updated_seq` only, never its `version` (`internal/ticket/summary.go:321-323`).
- **BAT-35.** A *Show pictures* paragraph after *A decision with pictures*: before and after screenshots on a ticket for a UI change, a decision with a picture per option for a visual choice, design pages attached as pictures and given as looks, and the `attach` permission a connection needs. The operations' own descriptions in `internal/api` wait for slice 3 (R197).

Text only, so no build or test ran for them.

## BAT-22: Add connection before the agents load

**Cause.** `AddConnectionDialog` (`web/src/pages/team/Connections.tsx`) has no agent until the workspace's members arrive, and a submit before then returned on the empty handle with nothing shown (premise above). Under All workspaces the dialog reads its first workspace's members itself, so the wait is the length of that read.

**Fix.** Inside the dialog only:
- while the members load, the Agent field's note says "Loading the agents…" (`agents-loading`, a status);
- an Add pressed then is remembered: the note adds "the connection is added once they arrive", the button shows it is busy, and the add runs once the agent is chosen, through the same checks and confirmation as a press;
- a failed read says the agents could not be read, and the press is dropped;
- choosing another workspace drops a remembered press.

**Test.** `e2e/10-connections.spec.ts`, "Add connection pressed while the agents load adds the connection once they arrive": under All workspaces it holds BASIC's member list from the moment the dialog opens, fills the host label, presses Add, sees the loading note, releases the list, and sees the code dialog for `box-a`, with `connection.list` showing impl-1's one connection.

Red runs, at the binary and UI built before the fix: the case failed at the loading note (no `agents-loading`); a copy without that line failed at the code dialog, never shown after the list arrived, so the press did nothing. Green on desktop and phone after the fix. Grade: keep.

## BAT-14: the flood limit (R198)

R198 rules the limit only: Approve lists no held-back request (a held-back request writes no row, R57), and the card's "cancelled" is read as expired.

**Cause.** `admitRequest` takes a place in the in-memory window (`auth.Window`: 5 a key every 10 minutes) for each request it admits, and nothing gave it back when a human decided the request (premise above).

**Fix.**
- `auth.Window.Give` (`internal/auth/request.go`) gives back the place a key took nearest a time. The window does not know which place was which request's; the request's row is written moments after its place is taken.
- `enrolment.approve` and `enrolment.deny` give the request's place back once its row leaves *pending* (`giveBack`, `internal/identity/enrolment.go`), under the key the request was admitted on (its address, or the local peer that named it). An expired request has already left the window, which is no longer than a request's life (both 10 minutes).
- An attempt the window admitted and a later check refused (the pending caps, a broken rule) keeps its place: it is what stops a flood before the database (R57).
- The refusals say when to ask again in words, as their fix: "Ask again in 10 minutes, at 09:10:00 UTC." The window's refusal also says a request approved or denied no longer counts; the pending caps' add "or once one is approved or denied". `Retry-After` was already sent with every `rate_limited` (`internal/httpapi/layers.go`, `huma.go`), and the CLI already printed a refusal's detail and fix (`internal/cli/exit.go`, `refused`), so neither changed.

**Tests.**
- `TestRequestWindowGivesBack` (`internal/identity/request_window_test.go`), both engines: from one address, four requests approved and one denied, one after the other, then a sixth and a seventh are taken. Red without the fix: the sixth was `429 rate_limited`, "At most 5 enrolment requests…". Grade: keep.
- `TestRequestThrottle` and `TestRequestThrottleIPv6` filled the window with denied requests, which now give their places back. They fill it with three left pending and two the pending cap refuses after the window took them. `TestRequestThrottle` also checks `Retry-After` against `retry_after_ms` and the fix's words on each of its 20 refusals. Red without the fix: the words (fix "Wait for retry_after_ms, then ask again."). Grade: keep, changed.
- `TestEnrollRequestHeldBack` (`internal/cli/enroll_limit_test.go`), both engines: `baton enroll --request` against a test server, from an address whose window is full, exits 6 and prints "429 rate_limited" and "Ask again in 10 minutes, at … UTC." Red with the server's code as before the fix (snapshot `snap14/fix.patch` taken out): it printed "Fix: Wait for retry_after_ms, then ask again." Grade: keep.

## BAT-25: a second workspace for an enrolled host (R198, narrowed)

**The ruling, as the coordinator narrowed R198 for this batch.** An approval for a host whose agent already has a live connection with the request's install id adds only the requested workspaces and roles to that connection. The connection's permissions never change through an enrolment approval, only through Team's Edit permissions, so Approve's review compares no permissions: its card says the approval adds to the existing connection on that host. Pickup without `--replace` keeps the token and says the connection was extended; with `--replace` it issues a new token for the same connection and revokes the old one. R198's "unless the approver changed them, and then the review shows the change" is withdrawn.

**The coordinator's correction to the narrowing.**
- An extension grants no power without the approver's tick. A connection's permissions apply in every workspace it holds, so a request extending one that holds `decide`, `propose` or `provision` shows them on Approve's card, read-only ("This connection already holds: decide, which will apply in PB too."). The approver ticks each, as for a new connection, and an approval without the ticks is refused `422 confirmation_required`, naming them.
- A connection revoked meanwhile is refused: the extension updates the connection only while it is live at the version the approval read, in the same transaction, and refuses `409 version_conflict` otherwise.
- A directory holding a live session stays as it is: the host ends its session or passes `--replace`, and the README's enroll section says so.

**Reproduced** through the CLI against a test server (`TestEnrollRequestExtends`, below): `coord-1` enrolled for PA with `baton enroll --request`, and approved; the same configuration directory then asked for `PB=implementer`, and once approved, enroll exited 2 with "403 connection_mismatch: This configuration directory is already enrolled as connection c_…E2Z6 of coord-1", on SQLite and PostgreSQL.

**Cause.** Two gates, after the approval had added a second connection for the agent (`approve`, `internal/identity/enrolment.go`):
- `connection.enroll`'s Authorize refused the pickup, since a live connection of the agent already held the install id (premise above);
- had it not, its Load (`loadPickup`, `internal/identity/connection.go`) refuses a request whose connection is already enrolled.

**Fix.**
- The card (`factsOf`, `requestView`): a request from the install id a live connection of its agent holds, not one the request itself made, names it as `extends` (its id and host label). That connection is not counted as another one using the label, so it asks no `label_in_use` tick.
- The approval's rules, for such a request: a request under another host label is refused (`400 validation_failed`, field `host_label`, "Deny it and have the host ask again with --host-label …"), and so is any `scopes`, `address_binding`, `expires_in_days` or `responsible` in the body, whose fix points at Team's Edit permissions. No tick is asked for the binding, which stays the connection's. Each of decide, propose and provision the connection holds asks its tick, since its permissions apply in the workspaces added: without them the approval is refused `422 confirmation_required`, `needed` naming them, and its detail says "coord-1's connection … on box-k already holds decide, which will apply in PB too."
- The approval (`extendConnection`): the memberships as before; then the connection's workspaces and its live connection token's become the union, recorded as `connection.updated` (`workspaces`, `was`, `request`); no connection is added. The connection's update holds only while it is live at the version Load read (`AND version = ? AND revoked_at IS NULL`); otherwise the approval is refused `409 version_conflict`, whose fix says to read the request again (Approve reloads the card on it), and nothing is extended. Under the instance lock nothing else can change the connection between that read and the update, so a test reaches the refusal through a hook in the transaction (`SetBeforeExtend`, in `export_test.go`). The request's code names that connection, its `granted` is the connection's scopes, binding, expiry and responsible human with `extended: true`, and `enrolment.approved` and the answer say `extended`.
- The pickup (`pickExtension`): Load and Authorize accept the enrolled connection a request extended, when its install id is the request's. Without `replace` it sends no token and answers `extended: true`; with `replace: true` it revokes the connection's live token (`credential.revoked`, reason `replaced`) and issues a new one. `connection.enrolled` records the pickup with `extended` and `replaced`.
- The CLI sends `replace` with `--replace`. Extended without a token, it keeps the token the directory holds and stores the connection's new workspaces; it prints "Extended box-k's connection … The connection token is unchanged", or, with `--replace`, that a new token is stored and the old one revoked. The help says both.
- Approve's card (`RequestCard.tsx`, `approvals.ts`, `Flow.tsx`): in place of the permissions it says "Approving adds to the connection this host already holds", with the connection's host label, and that its permissions, binding, expiry and responsible human change on Team; the binding, expiry and responsible fields are not shown; the existing-agent warning names the connection; each power the connection holds is said read-only in the note (`extends-powers`: "This connection already holds: decide, which will apply in PB too.") and is a tick in the warning box ("It already holds decide", with what decide lets the agent do), which stops Approve until ticked and goes in `confirm`; the body sends no scopes, binding, expiry or responsible; the Send bar says "adds PB implementer to its connection".
- OpenAPI and `schema.d.ts` regenerated (`replace`, `extended`, `extends`, whose `ExtendedConnection` carries the connection's `scopes`); the API reference's A2 says the rule; `connection.updated` joins `enrolment.approve`'s events and `credential.revoked` `connection.enroll`'s.

**Tests.**
- `TestEnrollRequestExtends` (`internal/cli/enroll_extend_test.go`), both engines: the reproduction above, completed. For `coord-1` without `--replace`: exit 0, `extended`, one live connection, the stored connection the same with PA and PB, the token unchanged, and that token starts a session as PB's implementer. For `coord-2`, with a live session and `--replace`: the same, with a new token, and the old token's `session.start` is `401`. The server's clock runs 200 times as fast as the test's while enroll polls, so its polls are never early. Red with `snap25/fix.patch` (the identity and CLI changes) taken out: exit 2, `403 connection_mismatch`, on both engines. Grade: keep.
- `TestApproveExtendsConnection` (`internal/identity/enrolment_extend_test.go`), both engines: the card's `extends` and no label in use; the refusals for another label and for each of scopes, binding, expiry and responsible; the approval with no decide tick, since the connection holds none, `extended`, the connection's scopes unchanged and its workspaces PA and PB, one live connection; the pickup with no token; `granted.extended`. Red without the fix: the approval under another label was taken (200). Grade: keep.
- `RequestCard.test.tsx`, "a request from a host already enrolled for its agent": the card's note, none of the permission, binding, expiry or responsible fields, Approve not stopped, and a body with no scopes, binding, expiry or responsible and only the warnings' ticks. Red with `snap25/web.patch` taken out: no `extends-note`. Grade: keep.
- `TestApproveExtendsHeldPowers` (`internal/identity/enrolment_extend_test.go`), both engines: a connection approved with read, write and decide; the same directory's request for PB shows the three on the card; its approval without the decide tick is refused `422 confirmation_required`, `needed` `[decide]` and decide in the detail, the connection still in PA alone; with the tick, `extended`. Red before the fix (`snap25b/red.txt`): `200`, extended without the tick, on both engines. Grade: keep.
- `TestApproveExtendsChangedMeanwhile` (same file), both engines: the hook bumps the connection's version, then revokes it, inside the approval's transaction; each approval is refused `409 version_conflict`, the connection live in PA alone and the request still pending. Red before the fix (`snap25b/red.txt`): `200`, the revoked connection extended. Grade: keep.
- `RequestCard.test.tsx`, "shows each power the connection already holds": `extends-powers` reads "This connection already holds: decide, which will apply in PB too.", `tick-decide` is shown and no permission checkbox or propose and provision ticks; Approve stops naming decide until it is ticked, then the body's `confirm` is `new_address`, `existing_agent`, `decide`. Red before the web change (`snap25b/web-red.txt`): no `extends-powers`. Grade: keep.

**The coordinator's ruling on the card-to-Approve window.** The approval's body names the connection the card showed it would extend, and is refused `409 version_conflict` when that no longer matches.
- Premise, at 59389d40: the approval's Load recomputes `extends` (`factsOf`, `internal/identity/enrolment.go:357`), and Apply branches on it (`:1598`), while the Version stage checks only the request's version (`:676`), which a revoke leaves as it was. So a connection revoked after the card was read made the approval take the new-connection path, with the request's scopes, binding and expiry, which the card never showed.
- Fix: `EnrolmentApproveBody` takes `extends`, the connection's id, absent for a new connection. The Version stage, after the request's version, compares it with the connection the request extends now (`extendsAsShown`) and refuses `409 version_conflict` when they differ, its detail saying what changed (the one shown was revoked, another now holds the install id, or one appeared where the card showed none) and `current.extends` naming the connection now extended. The in-transaction check stays for a change between Load and the update. Approve's body sends `extends` from the card (`approveBody`, `approvals.ts`), and the page already reloads the card on `version_conflict` (`Flow.tsx`). OpenAPI and `schema.d.ts` regenerated; the API reference's A2 rule and its `version_conflict` row.
- `TestApproveExtendsAsShown` (`internal/identity/enrolment_extend_test.go`), both engines: the card shows the connection; it is revoked through `connection.revoke`; the approval naming it is refused `409` ("was revoked: approving now makes a new connection"), the request pending and no connection made from it. Then another request from the install id is approved and picked up: the approval naming none is refused ("now holds this host's install id"), and so is the one naming the revoked connection; neither extends the new connection, and the approval naming it passes. The test helpers send `extends` from the card. Red with `internal/identity/enrolment.go` as at 59389d40 (`snap25c/red.txt`): the approval after the revoke was taken (200), making a new connection, on both engines. Grade: keep.
- `RequestCard.test.tsx`, "names the connection the card shows extended in the body": `extends` is the card's connection, and absent for a new connection. Red with `approvals.ts` as at 59389d40 (`snap25c/web-red.txt`): `extends` undefined. Grade: keep.

**Left as it is.** A live session started with the old token is not ended by `--replace` at the pickup: the CLI ends the session its directory holds before it asks (`releaseHeld`), and a session elsewhere ends as any session does. Without `--replace`, a directory holding a live session is refused before it asks, as before, and the README's enroll section says to end the session with `baton session end` or pass `--replace`; it also says what approving does for a directory already enrolled.

## Review round 1 fold (R202)

**Premise, at 5302dd9f.**
- F1: `factsOf` (`internal/identity/enrolment.go:355-373`) named `extends` from the request's install id alone, which is the host's own claim; `enrolment.request` (`:745`) took no proof; `pickExtension` (`internal/identity/connection.go:778`) issued a new token on `replace` with the request code alone. The review's probe (another address, the enrolled host's install id and label, approved for PB, picked up with `replace`) got a token that started a session in PA, and the real host's token was refused.
- F2: `need(tickBindingOff, g.AddressBinding == auth.BindOff && m == nil)` (`enrolment.go:1472`), and the card's warning `binding === 'off' && !v.extends` (`web/src/lib/approvals.ts:222`): an extension of a connection with no address binding asked no tick, and the card could not know the binding (`ExtendedConnection` had none).
- F3: `leavesAllInForce` (`web/src/lib/decisions.ts:1170`) counted the refusal's `in_force` together with every key typed in Leaves in force, in force or not; the Raise form (`web/src/pages/RaiseDecision.tsx:270-272`) sent `unrelated_to` beside `unrelated_to_all`.
- F5: `giveBack` ran inside Apply, before the commit (`enrolment.go:703`, deny; `:1651`, approve), so an approval or denial that then failed had already given its place back. `core.Write.After` runs only after the commit (`internal/core/bind.go:37`, `execute.go:287`).
- F6: "Asks for" (`web/src/pages/approve/RequestCard.tsx:304-311`) listed the request's scopes on an extension, which grants none of them.

**F1: an extension needs proof of the connection.**
- `enrolment.request` takes `proof`, the connection token the asking directory holds (`lint:"secret"`, never in the row, an event or a log). Its Load (`requestProof`) finds the live connection of the named agent holding the install id (`installHolder`); a request claiming it without that connection's live token (`proves`: a connection token of that connection, not revoked or expired, looked up by its hash) is refused `409 install_id_in_use` (new code), recorded as a security event, and writes nothing. With the proof the row's `requested.proves` keeps the connection's id. A handle naming no agent, or an install id no live connection holds, is not checked further (R20).
- `factsOf` names `extends` only when the request proved that connection; one that took the install id after the request was made is `unproved`, and the approval is then refused `409 install_id_in_use` (it would make a second connection its host could never pick up). `extendsAsShown` leaves that case to the rules.
- `connection.enroll` with `replace` on an extension takes `proof` too: the connection's current token, or `409 install_id_in_use` and nothing revoked.
- The CLI sends the directory's token as `proof` with `--request` only when the directory was enrolled at the same `--server` with the same install id, and with the pickup only with `--replace`; the help says so.
- Approve's card leads the note with "This host proved it holds coord-1's connection on box-k." (`extends-proof`).
- Guard `extension_proof`, with its cases in `guardcases.txt`. OpenAPI and `schema.d.ts` regenerated; the API reference's A2 rule and an error row.

**F2.** The approval asks `binding_off` when the connection extended has a binding of off, as the held powers ask theirs; `ExtendedConnection` carries the connection's `address_binding`, and the card's warning box shows the tick, saying the binding applies in the workspaces added.

**F3.** The Raise form gathers the refusals' `in_force` for the same tickets across refusals (`gatherInForce`) and counts only those toward 20; a key typed in Leaves in force counts only once a refusal named it. It sends `unrelated_to_all` alone, or `unrelated_to` alone (`unrelatedFields`), never both.

**F5.** `giveBack` is the After of `enrolment.approve` and `enrolment.deny`: it reads the request once the decision has committed and gives its place back then. A decision that rolls back gives nothing back.

**F6.** On an extension, "Asks for" adds "(the connection's own permissions apply)".

**Beyond the findings, accepted by the coordinator.**
- Once a live connection holds a request's install id and the request never proved it holds that connection, every approval is refused `409 install_id_in_use`: an approval would make a second connection its host could never pick up. Test: `TestApproveExtendsAsShown`'s tail, which expects that refusal where it expected the approval before.
- Guard `extension_proof`, with its cases in `guardcases.txt`: with it off (`BATON_GUARD_OFF=extension_proof`, the `guardtest` tag), `TestExtensionNeedsProof` (the request without proof taken) and `TestApproveExtendsAsShown` (the card shows extended a connection the request never proved it holds) fail on both engines.
- The CLI's rule that the held token goes only to the server and install id it was issued for: `TestEnrollRequestProofGoesHome`.

**Tests, with their red runs.** Each red run on SQLite and PostgreSQL where the test runs on both.

| Test | For | Red run | Grade |
|---|---|---|---|
| `TestExtensionNeedsProof` (`internal/identity`) | F1: the review's probe | With `enrolment.go` and `connection.go` as at `5302dd9f`: the request from another address without proof is taken, 201. With `connection.go` alone as at `5302dd9f`: the pickup with `replace` and no token is taken, 201. Its case of the same agent's connection on another host (box-j), added in review round 2: with `proves` accepting any live connection token of the agent, box-j's token is taken as box-k's proof, 201 | keep |
| `TestEnrollRequestProofGoesHome` (`internal/cli`) | F1: the CLI sends the token only home | The condition without its server and install id clauses: another server receives the token as proof, and a directory with another install id sends it | keep |
| `TestApproveExtendsAsShown` (its tail) | The unproved approval refused | Mutant: the rule for an unproved request off: the approval answers 422 `confirmation_required`, not 409 | keep |
| `TestApproveExtendsBindingOff` | F2 | At `5302dd9f`: the card's `extends` carries no binding, and the approval without `binding_off` is taken, 200 | keep |
| `TestRequestWindowGivesBackOnCommit` | F5 | At `5302dd9f`: after the failed approval and denial, the next request is refused by the pending cap, not the window: their places were given back | keep |
| `decisions.test.ts`: "counts only the keys the refusals named in force…", "never sends unrelated_to beside unrelated_to_all" | F3 | At `5302dd9f` the helpers do not exist (TypeError). Mutants: `gatherInForce` keeping another ticket's keys, and `unrelatedFields` sending both: each its case red | keep |
| `RequestCard.test.tsx`: "says the host proved it holds the connection…", "asks the binding-off tick…" | F1's line, F6, F2 | At `5302dd9f`: no proof line, no suffix, no binding-off tick | keep |

The extension tests that existed before (`TestApproveExtendsConnection`, `TestApproveExtendsHeldPowers`, `TestApproveExtendsChangedMeanwhile`, `TestEnrollRequestExtends`) send the token as proof now, as the host does.

## Review round 2 (R205)

**The review's verdict.** F1 holds as R202 rules it: the round 1 hijack is closed, and the proof reaches no table, event, log line or answer. One gap, S1: the proof check ignored the connection's address binding. The enrolled host's token, copied to another address, proved the connection from there; once the approver ticked the new address, a replacing pickup gave a working token there and revoked the real host's (the review's probe P3). Two small fixes go with it, N1 and N2. The review's mutant M1, `proves` taking any live connection token of the agent, survived the suite; `5f08715d` closes that gap with `TestExtensionNeedsProof`'s case of the same agent's connection on box-j, which M1 turns red.

**Premise, at e6816a9b.**
- S1: `proves` (`internal/identity/enrolment.go:357`) checked the token alone, at the request (`:816`) and at the replacing pickup (`internal/identity/connection.go:708`).
- R205 reads P3's refused session start as the binding refusing the copied token. That refusal was the two-address rule (`internal/auth/identify.go:345`): the probe had used the token from the host seconds before. A connection token is bound to no address beyond that minute; the API reference (A3) says a copied connection token works from elsewhere until it is revoked, and the fold's probe had the copy start a session from another network two minutes later (201). So the proof check compares the caller's address with the address the token was picked up from (`credential.bound_address`, set at every pickup, `connection.go:742` and `:811`), under the connection's binding, as a session token's address is compared (`identify.go:265`). The proof is stricter than the token: a host that moved networks keeps a working token, proves nothing from the new network, and enrols a new connection, as R205 rules.
- N1: `ParseServer` (`internal/client/client.go:178`) kept the host's case and a default port, so the same server written two ways got no proof.
- N2: `baton enroll --request` read the held credentials under `err == nil && found` (`internal/cli/enroll.go:155`), so a failed read sent the request without proof.

**S1: a proof counts only from an address the connection's binding accepts.** `proves` takes the caller's address: the proof is the connection's live token, and the caller's address matches the token's bound address under the connection's binding (`auth.SameAddress`); a binding of `off` matches any address. This holds at the request and at the replacing pickup. The refusal is `409 install_id_in_use` in the same words whether no proof was sent, another token, or the token from an address the binding refuses, so the answer tells nothing of a token sent. Its fix asks from the host's own network, or, for a new connection, from a new configuration directory; the problem registry's fix and the API reference's A2 rule and error row say the same. The guard `extension_proof` covers it: with it off, `TestProofHonoursTheBinding` fails on both engines, as two new rows in `guardcases.txt` list.

**N1: the CLI compares servers in one form.** `ParseServer` returns the scheme and host in lower case, without the scheme's default port (443 for https, 80 for http); http and https stay apart, and so does a port that is not the default. Where a directory's held server meets `--server` (the proof at `baton enroll --request`, `baton session start`, `baton call`), `sameServer` compares them as one origin (`client.SameOrigin`, which the Access token store already uses: the host's case aside, a missing port the scheme's default), since a directory an earlier version wrote holds the server as it was given. `baton call` is beyond the two places the brief named: without it, a directory holding a server with capitals would refuse `--server` written the same way.

**N2: a failed read of the held credentials is reported.** `baton enroll --request` reads the held credentials before it ends a session or sends anything. A read that fails is reported, naming the file, and nothing is sent.

**Tests, with their red runs.** `TestProofHonoursTheBinding` runs on both engines, its red runs on SQLite; the others are not engine tests.

| Test | For | Red run | Grade |
|---|---|---|---|
| `TestProofHonoursTheBinding` (`internal/identity`) | S1: the review's probe P3 | At `e6816a9b`: the request from another network with the host's token is taken, 201. Mutant: the pickup's check with the binding taken as `off`: the replacing pickup from there is taken, 201. Mutant: `proves` with every binding taken as `subnet`: the request of a connection whose binding is `off`, from another network, is refused 409. With `extension_proof` off: fails on SQLite and PostgreSQL | keep |
| `TestParseServer` (`internal/client`), its new forms | N1 | At `e6816a9b`: five forms keep their capitals or their default port | keep |
| `TestEnrollRequestProofOneServer` (`internal/cli`) | N1 at the CLI | At `e6816a9b`: the request to the server written another way carries no proof. Mutant: `sameServer` comparing the held server as stored: the directory an earlier version wrote sends no proof, and `session start` refuses `--server` written as the directory holds it | keep |
| `TestEnrollRequestDamagedCredentials` (`internal/cli`) | N2 | At `e6816a9b`: the request goes out without proof, and the error does not name the file | keep |

## Status

Built, tested and captured: BAT-39 with its loose ends, BAT-13, BAT-35, BAT-22, BAT-14's limit, BAT-25 with the coordinator's correction and the card-to-Approve window closed, and review round 1's fold (F1, F2, F3, F5, F6). Built and tested: review round 2's fold (R205: S1, N1, N2). The Raise form acting after the first refusal (no pre-check read) and the power ticks in the warning box are as the coordinator accepted them.

Approve's card, for a request that extends a connection, leads with "coord-1 already exists; approving adds the workspaces to its connection on box-k." (seen in the fold's captures).

## Captures

Before and after for BAT-22's dialog; Approve's card for a request extending a connection that holds decide, with its ticks; the Raise form's note on a ticket carrying 21 answered decisions. Each in Slate light and Graphite dark at 1280 and 390, in the lane's `shots/` directory, with its `INDEX.md`; not committed.

Review round 1's fold: Approve's card for a request extending a connection, sent with the connection's token as proof, with the proof line and "Asks for"'s suffix, in Slate light and Graphite dark at 1280 and 390, and at 390 with the note scrolled into view (the Send bar sticks over it in a full-page shot); in the fold's `shots/` directory, with its `INDEX.md`; not committed.

## R90 triage

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `TestPatternsMatchTags` (`internal/api`), on the first run after the card-to-Approve change | Defect in this change: the new field's pattern | The new `extends` tag spelled its own `^c_…` pattern, which is not one of `api.Patterns` | The tag uses `PatternConnectionID`; OpenAPI and `schema.d.ts` regenerated, no drift | `api` whole, both engines: 18 ok |
| `TestRequestWindowGivesBackOnCommit`, its first run (review round 1's fold) | Defect in the new test | It left five requests from one address waiting; at most 3 may wait from one address, so the fourth was refused 429 by the pending cap | Three wait and two more, refused by the pending cap, still take their places, so the window of 5 is full; the test tells the window's refusal from the cap's by its detail | `identity` whole, both engines: ok |
| `TestVocabulary` (`tools/namescan`), on the fold's first run | Defect in this change: a forbidden word | Word 1 in the guard `extension_proof`'s meaning, and in the new test's comment | Both say "host" | `tools/namescan` ok |
| `RequestCard.test.tsx`, the F6 case, its first run | Defect in the new test | It expected the connection's permissions after "Asks for"; the card lists the request's (read, write, decide), then the suffix | The case expects the request's permissions | Vitest whole: 789 passed |
| `409 install_id_in_use` at request time tells a caller that an install id is live | Accepted by the coordinator (R202's fold) | A request naming a live connection's install id without its token is refused, and one naming no live connection's is not | None: install ids are random, 26 characters, and live only in the host's configuration directory, so only someone who already has that directory can learn anything | none |

## Checks so far

PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, so every decision and API test ran on SQLite and PostgreSQL.

| Check | Result |
|---|---|
| `go build ./...`; `go vet` of `decision`, `api`, `problem`; `gofmt -l internal/` | clean |
| `go test` of `internal/decision`, `internal/api` and `internal/problem`, both engines | ok: 63 top-level tests in `decision` (63 on each engine), 18 in `api`, 3 in `problem` |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh` | regenerated; no drift |
| `web`: `npm ci`, `npm run typecheck` (`schema.d.ts` changed) | clean |
| `go test ./tools/namescan/ ./tools/checknames/` | ok |
| BAT-22: `npm run typecheck`; `npm run build`; `e2e/10-connections.spec.ts`, desktop and phone, against a baton built with that UI | clean; built; 4 passed |
| BAT-14: `go build ./...`; `go vet` of `identity`, `auth`, `cli`; `gofmt -l internal/` | clean |
| BAT-14: `go test` of `internal/identity` whole, both engines | ok: 114 top-level tests, each on SQLite and PostgreSQL |
| BAT-14: `go test` of `internal/auth` and `internal/cli` whole, both engines | ok: 8 in `auth`, 70 in `cli` |
| BAT-25: `go build ./...`; `go vet` of `identity`, `cli`, `api`; `gofmt -l internal/ cmd/` | clean |
| BAT-25: `go test` of `internal/identity`, `internal/cli` and `internal/api` whole, both engines | ok: 115 top-level tests in `identity` (115 on PostgreSQL), 71 in `cli` (10 on both engines), 18 in `api` |
| BAT-25: `scripts/gen-api.sh`, then `scripts/check-api-drift.sh`; `npm run typecheck`; Vitest `RequestCard.test.tsx` | regenerated; no drift; clean; 8 passed |
| BAT-25's correction: `go build ./...`; `go vet` of `identity`, `api`; `gofmt -l internal/ cmd/` | clean |
| BAT-25's correction: `go test` of `internal/identity` and `internal/cli` whole, both engines | ok: 117 top-level tests in `identity`, 71 in `cli`; 127 engine subtests on each of SQLite and PostgreSQL |
| BAT-25's correction: `scripts/gen-api.sh`, `scripts/check-api-drift.sh`; `npm run typecheck`; Vitest `src/pages/approve/` and `src/lib/approvals` | regenerated; no drift; clean; 46 passed |
| BAT-39's loose ends: `go build ./...`; `go vet` of `decision`, `api`; `gofmt -l internal/` | clean |
| BAT-39's loose ends: `go test` of `internal/decision` and `internal/api` whole, both engines | ok: 63 top-level tests in `decision`, 18 in `api`; 65 engine subtests on each of SQLite and PostgreSQL |
| BAT-39's loose ends: `scripts/gen-api.sh`, `scripts/check-api-drift.sh`; `npm run typecheck`; Vitest `src/lib/decisions.test.ts` | regenerated; no drift; clean; 60 passed |
| The card-to-Approve window: `go build ./...`; `go vet` of `identity`, `api`, `cli`; `gofmt -l internal/ cmd/` | clean |
| The card-to-Approve window: `go test` of `internal/identity`, `internal/cli` and `internal/api` whole, both engines | ok: 118 top-level tests in `identity` (118 engine subtests on each of SQLite and PostgreSQL), 71 in `cli`, 18 in `api` (first run: `TestPatternsMatchTags` refused the new field's own pattern; it now uses `PatternConnectionID`, and `api` passed whole again) |
| The card-to-Approve window: `scripts/gen-api.sh`, `scripts/check-api-drift.sh`; `npm run typecheck`; Vitest `RequestCard.test.tsx` and `approvals.test.ts` | regenerated; no drift; clean; 47 passed |
| The web, at the batch's last code change: Vitest whole, `--maxWorkers=2` | 87 files, 785 tests passed |
| `npm run build`, then `npm run guard-check` | built, the bundle checks clean; 145 guard cases as expected |
| `go test ./tools/namescan/ ./tools/checknames/` | ok |
| Playwright for Approve (`42`, `43`, `56`, `p33`) and Raise (`35` with its new case, `p02`), desktop and phone, `--workers=2`, against a baton built from the last code change with its UI (`BATON_E2E_UI=direct`) | 30 passed |
| Review round 1's fold: `scripts/gen-api.sh`, `scripts/check-api-drift.sh`; `npm run typecheck` | regenerated; no drift; clean |
| Review round 1's fold: `go build ./...`; `go vet` of `identity`, `cli`; `gofmt -l internal/ cmd/` | clean |
| Review round 1's fold: `go test` of `internal/identity`, `internal/cli`, `internal/api` and `internal/decision` whole, both engines | ok: 121 top-level tests in `identity` (121 engine subtests on each of SQLite and PostgreSQL), 72 in `cli` (10 on both engines), 18 in `api` (2 on both), 63 in `decision` (63 on each) |
| Review round 1's fold: `go test ./tools/namescan/ ./tools/checknames/` | ok (the first run found a forbidden word; see R90 triage) |
| Review round 1's fold: `extension_proof` off (`-tags guardtest`, `BATON_GUARD_OFF`), `TestExtensionNeedsProof` and `TestApproveExtendsAsShown`, both engines | both fail on each engine, as `guardcases.txt` lists |
| Review round 1's fold: Vitest whole, `--maxWorkers=2` | 87 files, 789 tests passed |
| Review round 1's fold: `npm run build`, then `npm run guard-check` | built, the bundle checks clean; 145 guard cases as expected |
| Review round 1's fold: Playwright `42`, `43`, `56`, `p33`, `35` and `p02`, desktop and phone, `--workers=2`, against a baton built from `72706026` with its UI (`BATON_E2E_UI=direct`) | 30 passed |
| Review round 2's fold: `go build ./...`; `go vet ./...`; `gofmt -l .` | clean |
| Review round 2's fold: `go test` of `internal/identity`, `internal/cli`, `internal/auth` and `internal/client` whole, both engines | ok: 122 top-level tests in `identity`, 74 in `cli`, 9 in `auth`, 27 in `client` |
| Review round 2's fold: `extension_proof` off (`-tags guardtest`, `BATON_GUARD_OFF`), `TestProofHonoursTheBinding`, both engines | fails on each engine, as `guardcases.txt` lists |
| Review round 2's fold: `scripts/check-api-drift.sh` | no drift (no problem word is in OpenAPI) |
| Review round 2's fold: `go test ./tools/namescan/ ./tools/checknames/` | ok |

## The suite after the merge

The whole suite, run on `phase-2-build` after the batch merged, failed two tests on SQLite. Each failed in a package the batch's checks did not run after the change that broke it.

**`internal/problem`, `TestEveryCodeHasStatusFixAndRetryRule`.** The registry has 79 codes and the test counted 78. Review round 1's fold (`c9ba835`) added `install_id_in_use` with its status (409), its fix and no retry, and added its 409 to the test's status table, but not to the count. The checks ran `internal/problem` once, with BAT-39, before that fold; the fold's runs covered `identity`, `cli`, `api` and `decision`, and round 2's `identity`, `cli`, `auth` and `client`. The fix: the count is 79, and the test's comment names slice 2d's code (`items_unsettled`, which the comment had not counted) and R202's.

**`internal/httpapi`, `TestEverySchemaRefusalFits`.** enrolment.approve's refusal of every field broken at once listed 9 of its 11 violations and left 2 out (1,477 bytes), where slice 1 ruling R14 asks for all of them within 1,536. The batch's checks never ran `internal/httpapi`. The batch's one addition to the approval's body is `extends` (`ae5bec9`); `confirm`'s ticks, `binding_off` and the power ticks among them, were already in its enum before the batch. Measured with guard `schema_fit` off, so that nothing is left out: the full refusal is 1,593 bytes, and 1,470 with `extends` hidden from the schema. `extends` costs 123 bytes (its violation, 122, and "(and 10 more)" for "(and 9 more)"), 57 over the envelope. Huma words a described pattern as "expected string to be" and the description, 22 bytes before it, so rewording `extends` alone saves at most 41 of the 57.

The fix keeps every field, type and pattern: `user_code` and `extends` carry a `patternDescription`, so a refusal names their form in words. `user_code`'s 111-byte pattern message is "expected string to be a device code such as WDJB-MJHT", and `extends`' is "expected string to be a connection id". enrolment.list's `user_code` query reads the same as the approval's. The refusal is 1,509 bytes with all 11 violations and nothing left out. OpenAPI carries the two descriptions; `schema.d.ts` did not change, so no web typecheck was owed.

| Check | Result |
|---|---|
| `TestEveryCodeHasStatusFixAndRetryRule`, before the fix | fails: 79 codes |
| The same, after it (`88be280`); `internal/problem` whole | passes; ok |
| `TestEverySchemaRefusalFits`, before the fix | fails: enrolment.approve, 400, a 1,477-byte refusal with 9 violations and 2 omitted |
| The same, after it (`444aced`) | passes: enrolment.approve's refusal is 1,509 bytes, with 11 violations and none omitted |
| `scripts/gen-api.sh`, then `scripts/check-api-drift.sh`; `go vet ./internal/api/`; `gofmt -l internal/` | `api/openapi.json` regenerated (the three descriptions); no drift; clean |
| `go test -count=1 -p 4` of every package, through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1` (PostgreSQL 17), in four runs of about 4 to 9 minutes, each a group of whole packages | ok: 57 packages, 45 with tests, none failing; 887 top-level tests passed and 3 skipped (`namescan`'s `TestBundle` with no UI bundle built and `TestRecordedPages` with no recorded run, and `TestWriteOpenAPI`, which `gen-api.sh` runs); 581 engine subtests passed on SQLite and 581 on PostgreSQL, where `TestRuntimeRoleCannotEditEvents` runs on PostgreSQL only and `TestSQLiteSettingsThroughGoDriver` on SQLite only |

## Commits

| Commit | What |
|---|---|
| `30a3b4d` | BAT-39: `unrelated_to_all`, its test, OpenAPI, `schema.d.ts`, the API reference |
| `2632274` | BAT-13 and BAT-35: the README |
| `289bd85` | BAT-22: Add connection before the agents load, its Playwright case |
| `0759c7c` | BAT-14: the window gives a decided request's place back; the refusals' time in words; the tests |
| `1dc940e` | BAT-25: an approval extends the host's connection; the pickup with and without `--replace`; Approve's card; OpenAPI, `schema.d.ts`, the API reference; the tests |
| `2a6ae41` | BAT-25's correction: a tick for each power the extended connection holds, shown on the card; `409 version_conflict` for a connection revoked or changed meanwhile; the README's enroll line; the tests |
| `a1f5b75` | BAT-39's loose ends: `decision.record`'s `unrelated_to_all`; the Raise form's note and field; the kept-ticket test; OpenAPI, `schema.d.ts`, the API reference |
| `59389d4` | The record: the checks after BAT-25's correction and BAT-39's loose ends |
| `ae5bec9` | BAT-25: the approval names the connection its card showed extended, `409 version_conflict` when that changed; Approve sends it; OpenAPI, `schema.d.ts`, the API reference; the tests |
| `743d7b7` | The record: Vitest whole, the web build with guard-check, the name scans |
| `30c7b69` | BAT-39: the Playwright case for the Raise form's note; the record's Playwright row |
| `c9ba835` | Review round 1's fold, the server and the CLI: an extension needs proof of the connection (F1), the binding-off tick (F2), the window gives back after the commit (F5); the unproved approval refused; guard `extension_proof`; OpenAPI, `schema.d.ts`, the API reference; the tests |
| `7270602` | Review round 1's fold, the web: the proof line and the binding-off tick on Approve's card (F1, F2), the Raise form's chain fields (F3), "Asks for" on an extension (F6); the tests |
| `5adb014` | The record: review round 1's fold (R202), its tests with their red runs, the checks, the captures and the triage |
| `35e28b2` | Guard `extension_proof`'s cases name `TestApproveExtendsAsShown` too; the record's guard line and check row |
| `5f08715` | `TestExtensionNeedsProof`: the same agent's connection on another host proves nothing for box-k (review round 2, M1) |
| `e6816a9` | The record: that case, with its red run |
| `c202d61` | Review round 2's fold, S1: a proof counts only from an address the connection's binding accepts; the problem registry's fix, the API reference, the guard cases; the test |
| `7c111cf` | Review round 2's fold, N1: the CLI compares servers in one form; the tests |
| `4f2b3c4` | Review round 2's fold, N2: a failed read of the held credentials is reported; the test |
| `95378e4` | The record: review round 2 (R205) |
| `332a868` | Review round 2's fold, N1: `sameServer` is `client.SameOrigin` |
| `88be280` | The suite after the merge: the problem registry's test counts 79 codes |
| `444aced` | The suite after the merge: enrolment.approve's every-field refusal fits 1.5 KB, `user_code` and `extends` described in words; OpenAPI |
