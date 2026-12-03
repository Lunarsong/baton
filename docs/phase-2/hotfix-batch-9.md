# Hotfix batch 9: adding an agent that already exists (BAT-60)

The Add agent flow (R214's "Adding an agent that already exists", R215, and the coordinator's "who may"), for every operator's server (R147). The design is `docs/design/blend/add-agent.md`, with its exploration and pages; this record holds the premise, each part's cause, fix and tests, the checks, the captures, the R90 triage and the commits.

## Premise note

Checked against the code at 3161736c. The design's premise note (at 550d446a) holds; the lines this batch changes are:

| What | Today | Where |
|---|---|---|
| `member.add` | Lives in `workspace`, on the workspace's stream, proposable. It makes a membership only. | `internal/workspace/member.go:177-246`; `internal/api/register.go:206-210` |
| `connection.add` | Always a new connection with a code shown once; the caller administers every workspace named. | `internal/identity/connection.go:251-391` |
| The extension | `extendConnection` adds workspaces to a connection and its live token, recording `connection.updated` with the request; only an approved enrolment request reaches it. `grantMembership` makes or widens an agent membership in the shape `workspace` replays. | `internal/identity/enrolment.go:1831-1863`, `:1895-1958` |
| Who may | `callerScope.sees` (an admin of any of the workspaces, or an operator) and `covers` (an admin of every one). | `internal/identity/connection.go:117-143` |
| `agent.list` | An operator sees every agent, an admin those in a workspace they administer. Rows carry the handle and display name only; the one filter is `workspace`. | `internal/identity/agent.go:31-66`; `internal/identity/person.go:76-130`; `internal/api/identity.go:57-63`, `:328-339` |
| Team's header | *Enrol an agent* and *Invite a person*; the empty state says "Invite a person, or enrol an agent." | `web/src/pages/Team.tsx:427`, `:432`, `:564`, `:626` |
| The agent's row | Its connections, with *Add a connection*, and its workspaces. | `web/src/pages/team/Detail.tsx:50`, `:117` |
| Enrol an agent | The Agent select lists the workspace's agent members, then "Another agent, not in {ws} yet…" with a typed handle; it runs `member.add`, then `connection.add`. | `web/src/pages/team/Connections.tsx:412`, `:552` |
| A new workspace | Server admin's *Create workspace* asks the key, the name and the first admin, then closes. | `web/src/pages/ServerAdmin.tsx:395-410`, `:472` |
| README | "Enrolling an agent" step 1 names an *Add member* button Team does not have. | `README.md:182` |

**The plan.** The server first: one operation that gives a connection a workspace, with the membership; `agent.list`'s filter and its rows' hosts and workspaces; the API regenerated. Then the web: one picker, one Add agent flow, opened from Team's header, the agent's row and a new workspace's second step; then the README.

**The verification standard.** Each behaviour ships with a test that fails without it (the run named); the Go suites of each package touched and `internal/app` on SQLite and PostgreSQL; namescan; the web typecheck, Vitest, the build and guard-check; Playwright for the specs added and Team's, desktop and phone; captures in Slate light and Graphite dark at 1280 and 390, each read.

## Part 1: the server

**Cause.** The only way a connection gained a workspace was an approved enrolment request from its host. A person on the web could only make a second connection (`connection.add`), and `agent.list` carried no hosts or workspaces and had no search, so a picker read page by page.

**The choice: a new operation, `connection.add_workspace`, not `member.add` taking the connection.** It is the smaller and the fail-closed one:
- the connection row, its token, `holdWorkspaces` (the extension, shared with the approval), the caller's scope and the powers' confirmation all live in `identity`, which already writes agent memberships in the shape `workspace` replays (`grantMembership`); `member.add` lives in `workspace`, which reads none of them;
- it is `enrolment.approve`'s shape, the one command that already makes a membership and changes a connection: the instance stream, with the new workspace locked in Load;
- `member.add` is proposable and on the workspace's stream; the new operation is not proposable, needs a person's web session, and is versioned on the connection, so the permissions the person saw are the ones that apply (a changed connection is 409).

**Fix.**
- `POST /v1/agents/{handle}/connections/{id}/workspaces` (`connection.add_workspace`): `workspace`, `roles` (at least one), `confirm`, `expected_version`. The agent becomes an agent member with the roles (or gains them, if it is one), and the connection and its live token hold the workspace; scopes, binding, expiry and responsible human stay. Each power the connection holds (decide, propose, provision) is listed in `confirm`, or 422 `confirmation_required` names them. A revoked, expired or not yet enrolled connection, or one already holding the workspace, is 400.
- **Who may:** an operator; or an admin of the workspace who also administers one the connection holds (guard `add_workspace_scope`). Anyone else gets 403 `access_required` naming the operators, with the rule in its words and the fix (an operator, an admin of the workspace who answers for the agent elsewhere, or a separate connection). A missing connection gets the same 403, so the refusal tells nobody whether it exists; an operator gets 404. A separate connection keeps `connection.add`'s rule, since its host enrols with a code.
- **The event (R215):** `connection.updated` carries `added` (the workspace keys gained) and `roles` (`{KEY: [roles]}`) beside `workspaces` and `was.workspaces`; the actor and time are on the envelope. Slice 3's `notice.For` reads these.
- **`agent.list`:** `q` keeps the agents whose handle, or a live connection's host label, contains it, ignoring case (LIKE's wildcards are text). Each row carries `hosts` (live connections the caller sees: an operator every one, an admin those holding a workspace they administer) and `workspaces` (an operator every one, anyone else those they belong to, R109e), each cut to the row budget with a count. A host label the caller may not see matches nothing.
- The API regenerated (`scripts/gen-api.sh`; `scripts/check-api-drift.sh`: none). namescan's allowlist names `connection.updated`'s workspace and role fields.

**Tests** (all in `internal/identity/addworkspace_test.go`, graded keep):
| Test | What | Red run |
|---|---|---|
| `TestAddWorkspaceExtendsConnection` | 422 naming propose with only decide ticked, nothing changed; then the membership, the live token, the event's `added` and `roles`, a session started in AT on the same token; a second add 400; a stale version 409; rows against events | guard `connection_confirm` off: 200 where 422 was wanted, SQLite and PostgreSQL |
| `TestAddWorkspaceWhoMay` | dana (admin of AT and PA) may; erin (admin of AT, member of PA) 403 naming the rule, the same for a missing connection; the agent refused; an operator 404 for a missing one | guard `add_workspace_scope` off: 200 where 403 was wanted, SQLite and PostgreSQL |
| `TestAgentListFindsByHandleOrHost` | q by handle and host, any case; `%` and `_` match nothing; an operator's rows whole; dana's rows with PA only and no hidden host, which q does not match | `seesHost` mutated to see every connection: dana's rows show `hidden-h` and q finds it; `likeEscape` mutated away: `%` lists every agent |

`TestWorkspaceAdminTouchesNoOtherWorkspace` gains the case (an admin of PA alone adding PB is refused, PB unchanged); `internal/api`'s registry table and versioned list, `internal/auth`'s floor and namescan's allowlist name the operation. guardcases: four lines.

**Checks at this commit:** go build, vet, gofmt clean; on SQLite and PostgreSQL (`with-postgres.sh`, `BATON_REQUIRE_PG=1`, `-timeout 30m`): `internal/identity` ok (103.7s), `internal/api`, `internal/auth`, `internal/httpapi`, `tools/namescan`, `tools/openapi` ok, `internal/cli` ok, `internal/app` ok (54.3s).

## Part 2: the picker

**Cause.** *Enrol an agent* listed only the workspace's own agent members, so a new workspace's list was empty and an agent from elsewhere was a handle typed from memory.

**Fix.** `web/src/pages/team/AgentPicker.tsx` (add-agent-team.html's view 02, add-agent-enrol.html's rows): a search field and a list of the agents the person may see, read from `agent.list` with `q` (the server filters by handle or host label), each row its handle, the workspaces the person sees it in and the hosts it runs on (`agentLine`, counting what was cut). The input is a combobox over a listbox: the arrow keys, Home and End move, Space ticks (several may be), or Enter chooses when picking one; a tap does either on a phone, where the keys hint is hidden. An agent already in the workspace is listed with "already in ATLAS", not choosable. *A new agent…* is last, carrying the text typed. `web/src/lib/addAgent.ts` holds the line, `extendable` (enrolled, unrevoked connections not holding the workspace), `separateHost` and `joinWay`, behind guard `ui_add_agent_changed_separate`.

**Tests** (graded keep):
| Test | What | Red run |
|---|---|---|
| `AgentPicker.test.tsx` (4) | rows and lines, an agent in the workspace not choosable, A new agent… last; q sent; arrows and Space tick several; Enter chooses one | the `isIn` check removed: 2 of 4 fail |
| `addAgent.test.ts` (6) | joinWay extend and separate; extendable; the line; listText; separateHost | guard `ui_add_agent_changed_separate` off: joinWay fails (guard-check) |

## Part 3: Add agent on Team

**Cause.** Team offered only *Enrol an agent*, which always made a second connection with a code (R214's question 1 and 2).

**Fix.** `web/src/pages/team/AddAgent.tsx`. Team's header button reads *Add agent* and opens the picker (with a Workspace select under All workspaces); *Next* shows each agent chosen:
- its role in the workspace, starting as the one it holds in a workspace its connections name (`member.get`);
- *Joins through*: the connection that can gain the workspace (several give a select), "its one connection, which holds PA and PB";
- every permission as a tick, set as that connection holds it;
- the way, in words: "Left as they are, so mac-2's connection gains ATLAS, and its permissions apply there too", or "Changed, so coord-1 gets a separate connection for ATLAS with these permissions: a connection's permissions apply in every workspace it holds, and mac-2's stay as they are", with the separate connection's host label (`mac-2-atlas` to start) and that its code is shown once.

Add asks once for the powers that will apply in the workspace (`PermissionConfirm`, as the Approve card does), then for each agent: left as held, `connection.add_workspace` with `confirm` the connection's powers and its version; changed, `member.add`, then `connection.add` with the ticks, the code shown once (one after another for several). A retry skips the steps already taken. An agent with no connection the person may extend gets the separate way, the dialog saying why (none can hold it; or only an operator, or an admin of the workspace who also administers one the connection holds, may); the server's 403 names who can. *A new agent…* opens today's *Enrol an agent*, on "Another agent" with the handle typed, if any, and the workspace chosen. The empty state reads "Invite a person, or add an agent."

**Choices the pictures did not draw:** several connections that can gain the workspace give a select; several agents with separate connections show their codes one after another; the dialog does not say the agent is told at its next session start, since that notice comes with slice 3's notices (R215) and is not on this branch.

## Part 4: the agent's row

**Fix.** An agent's opened row offers *Add to a workspace…* by its Workspaces (`Detail.tsx`), when the person administers (or, as an operator, sees) a workspace it is not in. It opens the same dialog for that agent: the Workspace select offers those it is not in, as `agent.list` tells them, and the rest is Part 3's.

## Part 5: the new workspace's step

**Fix.** Server admin's *Create a workspace* goes on to "Step 2 of 2 · Who works in Bolt?": the same picker and flow for the new workspace, with *Skip*; *A new agent…* opens *Enrol an agent* there.

**Tests for Parts 3 to 5** (`web/e2e/115-add-agent.spec.ts`, graded keep; red run: all four fail on 3161736c's binary, no *Add agent*):
| Test | What |
|---|---|
| finds coord-1 by its host… (desktop, phone) | q by host in any case; Space ticks; role and ticks as held; propose unticked shows the separate way and `mac-2-atlas`; Add confirms decide and propose and sends them as `confirm` with the version; one connection holding ATLAS, PA, PB; the membership's role |
| changed permissions give a separate connection… | decide and propose unticked: the code shown once; mac-2 keeps PA and PB with its four permissions; mac-2-atlas holds ATLAS with read and write |
| an agent's row offers Add to a workspace… | the workspaces it is not in; its connection gains PB |
| creating a workspace asks Who works here? | Step 2 of 2, Skip; impl-2's connection gains BOLT |

`e2e/support/team.ts`'s `openEnrol` opens *Add agent* then *A new agent…*; specs 09, 10, 14, 20, 97, p18 and p19, which opened *Enrol an agent*, use it or look for *Add agent*.

## Part 6: the docs

README's "Enrolling an agent": step 1 starts from *Add agent* and *A new agent…*, with no *Add member* button; a paragraph says how to add an agent that already works elsewhere, the two ways and who may. The API reference's A2 gains the `connection.add_workspace` and `agent.list` rows.

## Checks at the head

At 65420741 (Go unchanged since 5d08ab1a, whose Go suites are under Part 1):
- go build, vet and gofmt clean; `tools/namescan` ok;
- `scripts/guard-check.sh ./internal/identity` on SQLite and PostgreSQL: 226 cases as expected, the new `add_workspace_scope` and `connection_confirm` lines among them. Two `request_single_use` cases fail first on a 500 in `connection.enroll`, as they do at 3161736c (a found item, not this batch's);
- the web typecheck clean; Vitest 94 files, 840 tests; the build; `npm run guard-check` 154 cases as expected;
- Playwright, desktop and phone, `--workers=2`: 115, 09, 10, 14, 20, 97, p18, p19 and p37, 40 passed.

## Captures

`hotfix-17-work/lane/shots/` with `INDEX.md`: before (3161736c) 5 views and after 10, each in Slate light and Graphite dark at 1280 and 390, all lead's view (the owner's, an operator), with coord-1 holding decide and propose. Read: the after desktop Slate light views all, the after phone views of both looks and the before desktop Slate light and phone Graphite dark views; `INDEX.md` lists which were read whole and which at sheet scale.

## R90 triage

- Found: the design's view 03 draws decide and propose as unticked confirmations; R214's D64 rules ticks set as held, which this builds.
- Found: R215's notice line ("told at its next session start") waits for slice 3's integration; the dialog and README leave it out until then.
- Nothing else seen in the areas touched.

## Commits

| Commit | What |
|---|---|
| 5d08ab1a | The premise note and Part 1, the server. |
| 971716f9 | Part 2, the picker. |
| c1b9ac5c | Parts 3 to 5: Add agent on Team, the agent's row, the new workspace's step; Playwright 115 and the specs re-pointed. |

## Review round 1

At b21ad626, the merge of phase-2-build (4a7c8f40, rulings to R217; only the rulings changed) into c267b697. `scripts/check-api-drift.sh`: none, with no conflict to resolve.

**Checks at the merged head:**
- Go, whole packages in three groups, `-count=1 -p 4 -timeout 30m` through `with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17), so each package on SQLite and PostgreSQL: 45 packages ok, 12 with no test files, none failing; `internal/app` ok (61.2s), `internal/identity` ok (175.7s).
- Web: the typecheck clean; Vitest `--maxWorkers=2` 94 files, 840 tests, none skipped; `npm run build` ok; `npm run guard-check` 154 cases as expected.
- Playwright `--workers=2`, desktop and phone, against a binary built with its UI: 115, 09, 10, 14, 20, 97, p18, p19 and p37, 40 declared (`--list`), 40 passed, none skipped.

**Mutants**, each restored and proved with `cmp`, on SQLite and PostgreSQL for the Go ones:
| Mutant | Killed by |
|---|---|
| who may's second clause (`cs.sees(...)` made true) | `TestAddWorkspaceWhoMay`: erin 200 where 403 was wanted |
| the confirm check (`len(needed) > 99`) | `TestAddWorkspaceExtendsConnection`: 200 where 422 was wanted |
| joinWay's same-or-changed (the size check dropped; ticked within held) | `addAgent.test.ts` joinWay "separate when unticked or another ticked" |
| agent.list's host visibility (rows' `seesHost` dropped) | `TestAgentListFindsByHandleOrHost`: dana's rows show `hidden-h` |
| agent.list's host visibility under q (`agentMatch`'s `seesHost` dropped) | `TestAgentListFindsByHandleOrHost`: dana's q "hidden" finds rev-4 |
| the live token's update reaching session tokens too | the session test below: 403 `role_not_held` where 404 was wanted |

**Applied:**
- 175a9c17: Add agent's titles name the workspace (*Add agents to Atlas*, *Add coord-1 to Atlas*), as the design does; Team passes the scoped workspace's name. Playwright 115 asserts both exactly (red before: the heading read *Add agents to ATLAS*); 115 desktop and phone 5 passed after.
- 9ded30fa: `TestAddWorkspaceExtendsConnection` starts a session in PA and PB before the add; after it, that session's `ticket.create` in AT is 404 while a fresh session starts in AT.

## Review round 1 fold

**Premise note** (at e1c8d4ab):
- Review 1: `connection.add_workspace`'s Rules already refuse a revoked, an expired and a not-yet-enrolled connection with 400 (`internal/identity/addworkspace.go:96-101`); `connectionAt` (`connection.go:84`) does not filter revoked ones, so each reaches Rules. No test covered them: the fold adds one, red by a mutant on the not-yet-enrolled case.
- Review 2: `isIn` (`web/src/lib/addAgent.ts:41`) and `inAlready` (`AddAgent.tsx:89`) read the row's `workspaces`, which `fitAgentRow` (`fit.go`) cuts to the first that fit in `core.RowBudget` (360 bytes). agent.list gains `in`, resolved as its `workspace` filter is (an operator, or an admin of it, else 404), and each row's `in_workspace`, set from the membership rows before any cut.
- Review 3: a non-operator who administers ATLAS and is a member of PA cannot find coord-1 in the picker: agent.list shows a non-operator the agents of the workspaces they administer (`person.go` actorPage), as the design's view 02 says. They reach coord-1 by its row on Team (*Add coord-1 to a workspace…*), and connection.list shows them none of its connections (`connection.go` `sees`, held workspaces they administer, or responsible), so the dialog's note is "No connection of coord-1's you can see can hold Atlas".
- Review 4: `fitAgentRow` keeps the first workspaces, then hosts, each with its count; no Go test reads `hosts_count` or `workspaces_count`.
- Nits: the dialog's body says `ws` (the key) in nine places; `connection.updated`'s `roles` is the request's (`addworkspace.go:118`), not the membership's after `grantMembership` merges; `agentMatch` (`agentplaces.go:51`) reads every live connection whose host label matches; view 03's caption still asks a tick for decide and propose.
- Verification: each item's test red first (the Go ones on SQLite, by the change or by a mutant where the code exists), then the brief's checks at the head.

**Items:**
1. Review 1: `TestAddWorkspaceRefusesClosedConnections`: a revoked (impl-2's, revoked), an expired (coord-1's, `expires_at` past) and a not-yet-enrolled connection (coord-1's box-n, added, never enrolled) are each refused 400 `validation_failed` saying why, with the connection's version and workspaces unchanged, no membership in AT and no `connection.updated`. Red: the mutant `case false && !m.EnrolledAt.Valid` (add_workspace answered 200 for box-n).
2. Review 2: agent.list takes `in` (a workspace the caller administers, any for an operator, else 404 as `workspace` is) and gives each row `in_workspace`, set from every membership before the row is cut. `TestAgentListRowCutAndInWorkspace`: coord-1 in 27 workspaces, ZZLAST last by key and cut from its row, `in_workspace` true; impl-2 false; absent without `in`; dana, an admin of PA, refused 404 for PB. The picker asks with `in` (its cache key holds the workspace) and `isIn` reads `in_workspace`; the agent row's dialog asks with `in` for the workspace chosen and drops one the agent is in already from the choices (Team's row passes choices from member.list, so this is the dialog's own check). Red: the Go test before the change (no `in_workspace`); `AgentPicker.test.tsx`, its rev-1 row cut to PA while in ATLAS, 2 of 4 failed before (`askedIn` empty; Space ticked rev-1).
3. Review 3: Playwright 115, "an admin of ATLAS who is only a member of PA adds coord-1 from its row": erin finds coord-1 by its row on Team (the picker lists, for a non-operator, the agents of the workspaces they administer, as the design's view 02 says); the dialog offers ATLAS only, takes the separate way, and says "No connection of coord-1's you can see can hold Atlas; it gets a separate connection here."; Add shows coord-1-atlas's code, and mac-2's connection keeps PA and PB.
4. Review 4: the same Go test reads the row cut: coord-1's workspaces the first that fit with `workspaces_count` 27 and its three hosts whole; impl-2's 13 hosts the first that fit with `hosts_count` 13 and its one workspace with no count; every row within `core.RowBudget`. Red: the mutant dropping the hosts' `keepList` (impl-2's row 539 bytes).
5. Nits: the dialog's body, its Add button and its confirmation name the workspace by name (*Role in Atlas*, *gains Atlas*, *Add to Project B*, *They apply in Atlas too.*), and Server admin's step 2 passes the new workspace's name; red: 115 on e1c8d4ab's binary, 3 of 5 failed on the key. `connection.updated`'s `roles` is the membership's after the merge (`TestAddWorkspaceEventRolesMerged`, red before: `["coordinator"]` where `["reviewer","coordinator"]` was wanted). agent.list's q reads at most 500 live connections' host labels and refuses more with 400 on `q`, "Type more of the handle or host label." (`TestAgentListMatchBounded`, 501 rows; red before: 200). add-agent-team.html's view 03 says D64's ticks as held (R219). The API reference's agent.list row says `in`, `in_workspace` and the bound.
6. The coordinator's ruling on the q bound: the refusal names no count, so a caller who is not an operator learns nothing of how many connections exist. Its detail is now *"bulk" is too broad to search by; type more of a handle or host label.*, with the fix *Type more of the handle or host label.* `TestAgentListMatchBounded` asserts the detail says to type more and that neither it nor the fix holds a digit. Red before, on SQLite: the detail was *More than 500 live connections' host labels contain "bulk".* (`fold/red-qcount.txt`). The ruling also accepts that an admin of a new, empty workspace finds an existing agent through its Team row (item 3), since who may needs a held workspace they administer anyway.
7. Captures: the after views 01 to 09 and a new view 10 (erin's: an admin of ATLAS and only a member of PA, on coord-1's row, *Add coord-1 to a workspace* taking the separate way with its note), desktop 1280 and phone 390, Slate light and Graphite dark, against a binary built at 9a5669d0 with its UI, in `hotfix-17-work/fold/shots/` (phone pairs in `fold/sheets/`). Read whole: desktop 02, 03, 04 and 10 in both looks and Slate light 03b; the phone pairs of 02, 03, 04 and 10. `lane/shots/INDEX.md` gains the fold's section, with three small things seen while reading, found items for a later lane: the row's *Add to a workspace…* shows a wide gap after "Add" on desktop (the screen-reader-only handle sits in the button's flex row); view 10's note writes "coord-1's" with a straight apostrophe where the dialog's other lines use ’; on the phone "baton enroll --code" breaks inside "--code".

**Checks at 9a5669d0**, each behind `tools/waitload.sh 16`:
- go build, vet and gofmt clean.
- The fold's Go tests through `with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17): `TestAddWorkspace*` and `TestAgentList*`, 7 tests, each passing on SQLite and PostgreSQL (14 runs).
- `internal/identity`, `internal/api` and `internal/app` whole on both engines the same way, `-count=1 -timeout 30m`: all ok (identity 322.0s, api 10.5s, app 50.5s); 161 top-level tests passed, with 144 engine runs on SQLite and 144 on PostgreSQL, none failing or skipped.
- `scripts/check-api-drift.sh`: none. `go test ./tools/namescan/`: ok.
- Web: the typecheck clean; Vitest `--maxWorkers=2` 94 files, 840 tests, none skipped; `npm run build` ok; `npm run guard-check` 154 cases as expected.
- Playwright `--workers=2` against the binary built at 9a5669d0 with its UI: 115, 09, 10, 14, 20, 97, p18, p19 and p37, 41 passed (desktop 26, phone 15), none skipped or flaky.

**Commits:**
| Commit | What |
|---|---|
| 2900fd85 | The server: items 1, 2, 4, the event's roles and the q bound of 5; the API reference row; gen-api. |
| 718fbb6c | The web: items 2 and 3, the dialog's names of 5, the design's view 03 note; the record's items. |
| 9a5669d0 | Item 6: the q refusal names no count. |
| (this record's commit) | Items 6 and 7, the checks and this table. |
