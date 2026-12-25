# Adding an agent you already have to a workspace (BAT-60): the record

The design for BAT-60: a person makes a new workspace and wants agents that already work in other workspaces to work there too. The exploration, in plain words, is `docs/explorations/add-agent.md`. This file holds the premise, the pages, the open choices with their pictures, the captures and the commits.

The case drawn throughout: lead, an operator and an admin of every workspace, creates the workspace Atlas (key `ATLAS`). Two agents already work elsewhere: impl-2, an implementer in Project A (`PA`), with one connection on win-1 holding PA with read and write; and coord-1, a coordinator in PA and Project B (`PB`), with one connection on mac-2 holding PA and PB with read, write, decide and propose. dana is an admin of Atlas and PA, and a member of PB.

## Premise note

Checked against the code at 550d446a. Paths are from the repository root.

**What exists today.**

| What | What it does and needs | Where |
|---|---|---|
| `member.add` | An admin of the workspace adds an actor by its handle, with an access and role labels. An agent's access must be `agent`. It makes a membership only: no connection holds the workspace afterwards. Every write in the package needs a person's web session. | `internal/workspace/module.go:11-13`, `internal/workspace/member.go:177-230`, `:131-134` |
| `connection.add` | The caller administers every workspace named (`connection.go:272`), and the agent must already be a member with access `agent` in each (`:307`). It always makes a new connection, whose code and command are shown once; the host then runs `baton enroll --code`. | `internal/identity/connection.go:251-330` |
| `connection.update` | Changes a connection's scopes only, never its workspaces. The caller administers every workspace the connection holds. Removing a scope ends its live sessions; otherwise an added one holds in them at once. | `internal/identity/connection.go:560-640` |
| The extension | The only way a connection gains a workspace is an approved enrolment request from a directory already enrolled for the agent, which proves it holds the connection (R202, R205). The approver administers the request's workspaces only (`enrolment.go:1409`); an existing agent needs no operator (`:1412`). `extendConnection` adds the workspaces to the connection and its live token; its scopes, binding, expiry and responsible person stay as they are; `connection.updated` records it with the request. The card asks a tick for each of decide, propose and provision the connection already holds, since they apply in the workspaces added. | `internal/identity/enrolment.go:404-416`, `:1573-1598`, `:1700-1716`, `:1826-1868` |
| The Approve card | For an extension it says "{agent} already exists; approving adds the workspaces to its connection on {host}", that the host proved it holds the connection, that the connection's permissions, binding, expiry and responsible person stay, and which held powers will apply in the added workspaces. | `web/src/pages/approve/RequestCard.tsx:212-213`, `:355-366` |
| Team | The header offers *Enrol an agent* (secondary) and *Invite a person* (primary). An empty workspace says "Nobody here yet." and "Invite a person, or enrol an agent." An agent's row opens to its connections, with *Add a connection*, and its workspaces, each with Edit and Remove. | `web/src/pages/Team.tsx:423-435`, `:557-565`; `web/src/pages/team/Detail.tsx:113` |
| Enrol an agent | Its Agent select lists the workspace's agent members, then "Another agent, not in ATLAS yet…", which takes a handle and a role: the dialog runs `member.add`, then `connection.add`, so the agent gets a second connection with its own code, host label and token, never the workspace on the connection it has. | `web/src/pages/team/Connections.tsx:400-411`, `:505`, `:511`, `:552` |
| A new workspace | Server admin's *Create workspace* (secondary; operators only) asks the key, the name and the first admin, then closes with a toast. Nothing asks who works there. | `web/src/pages/ServerAdmin.tsx:395-410`, `:470-526` |
| Grants | A provisioning grant lets a named agent (the grantee) add agent members and connections, within a ceiling, in workspaces whose switch is on. `provision.connection_add` always makes a new connection. No grant lets a person pre-authorize an agent to join a workspace, and none extends a connection. | `internal/identity/grant.go:22-40`, `:700` |
| The agent's next session | `baton session start` needs a `--role WS=ROLE` for each workspace it acts in; the server checks each against the agent's memberships. The session-start digest reads the session's own workspaces only. So an agent whose connection gains Atlas is told nothing, and acts there only once its start command names `--role ATLAS=…`. | `internal/cli/session.go:89-104`; `internal/identity/session.go:80-113`; `internal/identity/digest.go:24` |
| Who sees which agents | `agent.list` answers within `adminScope`: every agent for an operator, else the agents in a workspace the caller administers; a caller who is neither is refused with `access_required`. Its rows carry the handle and display name only, a page at a time (20 by default, at most 200), with a `workspace` filter and no search. The hosts and workspaces a picker row shows come from `connection.list` and `member.list`, which Team already reads; Team shows an outside agent's workspaces only where the viewer shares them (R109e). | `internal/identity/agent.go:31-35`, `internal/identity/person.go:76-92`, `internal/api/identity.go:57-63`, `:328-332`; `web/src/pages/Team.tsx:29-35` |
| Choosing another agent | Team's *Enrol an agent* lists the workspace's agent members, then "Another agent, not in ATLAS yet…", which shows an *Agent's handle* text field: the person types the handle. For an operator, a handle no account has yet makes a new agent. | `web/src/pages/team/Connections.tsx:552`, `:611-617` |

**The risk of a web-side extension.** An extension today needs both sides: the agent's host asks, from the address its token was picked up from (R205), and a person approves. A copied token keeps what the connection already holds but cannot widen it. A person adding the workspace from the web acts alone, with no request from the host. Every copy of the connection's token then reaches the new workspace too, with the connection's own scopes, including decide or propose if it holds them. R205's binding still applies to each session the token starts. The open choices below ask who may do it, and what it asks them to confirm.

**Where the brief differs from the code.**
- The brief says *Add connection* needs an agent that is already a member. Team's *Enrol an agent* also takes another agent by its handle and makes it a member first (`Connections.tsx:552`, `:505`). It still makes a second connection, never an extension.
- `README.md` step 1 of "Enrolling an agent" names an *Add member* button that Team does not have (Team has *Enrol an agent* and *Invite a person*). Reported as a follow-up; this lane changes no product text.

**The plan.** The exploration names four ways and the API, and recommends. The pages draw each way (where the person starts, the dialog, the result on Team, the agent's side as a CLI transcript, the phone), then the open choices, one state per option in the same views with the same captions (R203). The owner is the one acting, on the web, so each choice leads with the owner's own view.

**The verification standard.** Every page and state captured in Slate light and Graphite dark at 1280 and 390, with 0 errors and a scrollWidth of 390 at 390; every shot read; each option's view cropped to the part that differs; `go test ./tools/namescan/` passes.

## The pages

The pages are generated from page bodies by the replies lane's builder, kept with the design lane's tools (each body wrapped with the blend's head, the app bar and the icons it uses). Their styles are in `add-agent.css`, which only these pages load, after `blend.css`; it carries Team's table and connection cards as `team.html` draws them inline.

| Page | What it draws |
|---|---|
| `add-agent-team.html` | Way A, every view lead's, on the web: Atlas's Team page just created, with *Add an agent you already have* in the header (secondary) and under the table; the dialog choosing impl-2 and coord-1 from a searchable picker (handle, roles and workspaces, hosts; type to filter by handle, host or workspace; arrow keys and Space); each agent's role and the connection that will hold Atlas, with coord-1's decide and propose ticks; Team after, coord-1 opened to its connection on mac-2 holding Atlas, PA and PB. The result is the same for every way. |
| `add-agent-detail.html` | Way B, lead's view: impl-2 opened on Team under All workspaces, with *Add to a workspace…* by its Workspaces; the dialog choosing Atlas, the role and the connection, in Way A's look. |
| `add-agent-create.html` | Way C, lead's view: Server admin's *Create workspace*, step 1 (key, name, first admin); step 2, "Who works in Atlas?", with the same picker of people and agents, coord-1's ticks, and *Skip*. |
| `add-agent-request.html` | Way D, lead's view: Atlas's empty Team page with the two commands and Copy; impl-2's request under Waiting for you and today's Approve card for an extension, with its words. |
| `add-agent-enrol.html` | Today's *Enrol an agent*, lead's view, with "Another agent, not in ATLAS yet…" choosing the agent from the same picker (one agent, Enter chooses; for an operator, a last row makes a new agent with the typed handle). It changes nothing else and can ship on its own. |
| `add-agent-cli.html` | impl-2's terminal on win-1: its next session start after Ways A to C (question 3, option A); Way D's `baton session end` and `baton enroll --request`, in today's words; an agent calling `member.add` and the refusal with its fix. |
| `add-agent-choices.html` | The open choices, one state per option in the same views with the same captions; lead's view first, then impl-2's terminal for question 3. |

Every view is captured at 390 as well, so each way's step has its phone picture; no separate phone page was drawn.

## Open for the owner

The exploration's section 5 asks these, with the recommendations and reasons. Pictures are in the lane's `shots/decision/` crops (each option alone, at 1280 in Slate light and at 390 in Graphite dark) and the full views in `shots/`; file names start with `add-agent-choices--NN-`.

| Choice | Option | Views (whose) | Pictures |
|---|---|---|---|
| 1. Where does a person start? | A: *Add an agent you already have* on Atlas's Team page (recommended) | Atlas's Team page, just created (lead's, on the web) | `01-A-q1` |
| | B: the agent's row, *Add to a workspace…* | the same | `02-B-q1` |
| | C: "Who works here?" when creating | the same | `03-C-q1` |
| | D: the agent's request, with the commands | the same | `04-D-q1` |
| 2. What does the agent's connection gain? | A: Atlas on the connection it has (recommended) | impl-2's part of the dialog; impl-2's connections on Team after (lead's) | `05-A-q2`, `08-A-q2` |
| | B: a new connection for Atlas | the same | `06-B-q2`, `09-B-q2` |
| | C: A, with *Use a separate connection* | the same | `07-C-q2`, `10-C-q2` |
| 3. What does the agent see next? | A: a notice at its next session start (recommended) | the note after Add (lead's); impl-2's next session start (impl-2's terminal on win-1) | `11-A-q3`, `14-A-q3` |
| | B: its next session acts in Atlas unasked | the same | `12-B-q3`, `15-B-q3` |
| | C: nothing, as today | the same | `13-C-q3`, `16-C-q3` |

**Who may** (an admin of the new workspace; one who also administers a workspace the connection holds; or one who administers all of them) is stated in words, not drawn: for the owner, an operator, every option looks the same. Recommended: the second. If the owner leaves it, the coordinator rules it.

## Plan gaps

- `agent.list` has no search and returns a page of 20 by default; a picker on a server with many agents needs a handle or host filter on the server, or reads every page (at most 200 each).
- A picker row's hosts and workspaces join `connection.list` and `member.list`; for a non-operator, an outside agent's workspaces show only where the viewer shares them (R109e).
- Today an agent is told nothing when its connection gains a workspace; choice 3's notice needs the session-start digest to read it.
- README's "Enrolling an agent" names an *Add member* button Team does not have.

## Captures

Each page in Slate light and Graphite dark, at 1280 and 390.

| Page | Views | Shots | Crops | Errors | scrollWidth at 390 |
|---|---|---|---|---|---|
| `add-agent-team` | 4 | 16 | 0 | 0 | 390 |
| `add-agent-detail` | 2 | 8 | 0 | 0 | 390 |
| `add-agent-create` | 2 | 8 | 0 | 0 | 390 |
| `add-agent-request` | 2 | 8 | 0 | 0 | 390 |
| `add-agent-enrol` | 1 | 4 | 0 | 0 | 390 |
| `add-agent-cli` | 3 | 12 | 0 | 0 | 390 |
| `add-agent-choices` | 16 | 64 | 64 | 0 | 390 |
| All | 30 | 120 | 64 | 0 | 390 |

## Commits

| Commit | What |
|---|---|
| a9dd6ab6 | The premise note. |
| c7ea386f | The exploration. |
| 780f3ad1 | `add-agent.css` and Way A's page, captured. |
| 3c112919 | Ways B to D, the picker in *Enrol an agent*, the agent's side and the open choices; the exploration's today's two ways and three choices. |
| 2749cab7 | The record's sections, `switcher.js` and the README entries. |
