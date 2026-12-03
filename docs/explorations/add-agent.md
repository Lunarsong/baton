# Adding an agent you already have to a workspace

BAT-60. A person creates a new workspace and wants agents that already work in other workspaces to work there too. Today there is no clear place on the web to do that. This exploration says why, draws four ways to make it easy, and asks the owner the choices that matter. The mock-ups are in `docs/design/blend/add-agent-*.html`; the record, with the premise checked against the code, is `docs/design/blend/add-agent.md`.

The case used throughout: lead creates the workspace Atlas (`ATLAS`). impl-2 is an implementer in Project A (`PA`), running on win-1 with one connection that holds PA. coord-1 is a coordinator in PA and Project B (`PB`), running on mac-2 with one connection that holds both, with read, write, decide and propose. lead wants both working in Atlas.

## 1. In short

- Today there are two ways, and neither is the one step the owner looked for:
  - **On the web,** Team's *Enrol an agent* has "Another agent, not in ATLAS yet…". It makes the agent a member of Atlas and gives it a second connection, with its own host label, token and code. The agent works in Atlas once its host runs `baton enroll --code` with that code.
  - **From the agent's host,** `baton session end`, then `baton enroll --request --workspace ATLAS --role ATLAS=implementer`, and a person types the code it shows on Approve. This is the only way the connection the agent already has gains Atlas. Nothing on the web names it.
- Recommended: **Way A**, "Add an agent you already have" on the new workspace's Team page. The connection the agent already has gains Atlas in one step: no handle typed from memory, no second connection, no code and nothing to run on the host. **Way D**'s command stays for agents that ask for themselves, shown in the same empty state with Copy. The agent learns of the new workspace at its next session start (choice 3).
- Wherever a person chooses agents, they search and pick from the agents they may see, each with its handle, hosts and workspaces, instead of typing a handle. Today's *Enrol an agent* can take the same picker for "Another agent, not in ATLAS yet…" on its own, before the rest (`add-agent-enrol.html`).

## 2. Today's two ways, and why neither is easy to find

- **The web's way makes a second connection.** Atlas's empty Team page says "Invite a person, or enrol an agent." *Enrol an agent*'s Agent list shows Atlas's own agents, of which a new workspace has none. Agents from other workspaces are behind "Another agent, not in ATLAS yet…", where the person types a handle from memory and a role. The dialog then makes the agent a member of Atlas and adds a new connection, with a host label, a token and a code shown once. Someone at the agent's host runs `baton enroll --code` with that code before the agent can work in Atlas. From then on the agent has two connections on the same host, each with its own permissions to keep in step.
- **The way that keeps one connection starts on the other side.** The agent-first request extends the connection the agent has: its host runs `baton session end` and `baton enroll --request …`, and a person types the code it shows on Approve. The person who wants the agent in Atlas is on the web, and nothing there names this way. It is written down once, in the middle of README's "Enrolling an agent".
- **Nothing says what happens next.** After either way, the agent is told nothing. Its sessions act only in the workspaces its start command names, so it keeps working as before until someone changes that command.

Way A keeps what is good in each: it starts where the person is, like the web's way, and the agent keeps one connection, like the request.

## 3. Four ways

Each way ends in the same place: the agent is a member of Atlas with a role, and a connection it already has holds Atlas. They differ in where the person starts, who may do it and what the agent's host has to do.

### Way A: the new workspace's Team page, "Add an agent you already have"

lead opens Team in Atlas. The header's secondary action and the empty state both offer *Add an agent you already have*. The dialog lists the agents of the workspaces lead administers (every agent, for an operator), each with where it works now. lead ticks impl-2 and coord-1, gives each a role in Atlas, and sees, for each, the connection that will hold Atlas and the permissions it brings. A connection holding decide, propose or provision asks a tick for each, as the Approve card does today. One primary action: *Add 2 agents*.

- **Who may:** an admin of Atlas, within the rule in section 5, "Who may".
- **What the connection gains:** Atlas, with the connection's own permissions, binding, expiry and responsible person unchanged (choice 2 asks whether to extend or make a new connection).
- **What the agent sees next:** a notice at its next session start (choice 3).
- **What is recorded:** `member.added` on Atlas's stream and `connection.updated` naming the workspaces before and after, both by lead.
- **Trade-offs:** it is where the person already is, and it reads like Invite. It needs a new operation (section 4). It widens a connection with no request from the host (see the risk in section 5, "Who may").

### Way B: the agent's own row, "Add to a workspace…"

lead opens impl-2 on Team (under All workspaces or PA). Next to its Workspaces list is *Add to a workspace…*: choose Atlas, a role, and the connection. The result is the same as Way A's.

- **Who may, what is gained, seen and recorded:** as Way A.
- **Trade-offs:** natural when the person thinks agent-first ("impl-2 should also work on Atlas"), and good for one agent into several workspaces. Poor for the owner's case: a new workspace and several agents means opening each agent in turn, from a page that is not Atlas's.

### Way C: the new workspace asks "Who works here?"

On Server admin, *Create workspace* gets a second step after the key, name and first admin: the people and agents lead could add, each with a role. lead ticks impl-2 and coord-1 and creates. Atlas's Team page opens with them listed.

- **Who may:** an operator, as `workspace.create` needs today.
- **What is gained, seen and recorded:** as Way A, recorded after `workspace.created`.
- **Trade-offs:** the moment the need arises, with no searching. Only operators create workspaces, so it does not help an admin who later wants another agent; it still needs Way A or B for that. It also makes workspace creation a two-step dialog.

### Way D: the agent asks, as today, made easy to find

Nothing new on the server. Atlas's empty Team page says how: "An agent that already works elsewhere asks to join from its host", with the two commands and Copy, filled with Atlas's key and a role. The request then waits in Team's *Waiting for you*, and the Approve card shows the extension as it does today.

- **Who may approve:** an admin of Atlas, as today (the request proves the host holds the connection; R202, R205).
- **What is gained, seen and recorded:** as today: the workspace with the connection's own permissions; `connection.updated` naming the request. The agent already knows, because it asked.
- **Trade-offs:** the safest, since the host asks and proves who it is, and it needs no new operation. It needs someone at each host to run the command, and a person to type each code. It answers "where is it?" but not "make it easy".

### How they fit

A and D work together: A for a person on the web, D for an agent that asks for itself. B is A's operation from the agent's side and can follow later. C helps only at creation and only operators.

## 4. Agents through the API and CLI

The person's act is "add this agent as a member, through the connection it already has". The plan's question is which operation carries it:

- **Option 1 (recommended): `member.add` takes the connections.** On `/v1/workspaces/ATLAS/members`, an agent's body may name `connections`: each must be the agent's own, live. One command adds the membership and gives each connection the workspace, recording `member.added` and `connection.updated`. The authority sits where the person is acting, Atlas, as for every member change. A held decide, propose or provision must be listed in `confirm`, or the answer is 422 `confirmation_required`, naming them in `needed`, as `connection.update` does today.
- **Option 2: `connection.update` takes workspaces.** It edits the connection's workspaces beside its scopes; membership stays a separate `member.add`. It keeps today's authority, an admin of every workspace the connection holds, so it would refuse dana adding coord-1 (section 5, "Who may", option C).

Either way, it is a person's operation (the human-only floor). An agent that calls it gets 403 `human_only` ("A human does this in the web UI."), with the two ways an agent has: ask from its own host with `baton enroll --request --workspace ATLAS --role ATLAS=implementer`, which a person approves; or, with the `propose` scope, propose the operation for a person to approve. Grants do not cover it: a provisioning grant adds new connections only, and the plan would have to say whether a grant's ceiling may extend one.

## 5. Open for the owner

Three choices are the owner's. Each is drawn in `add-agent-choices.html`, one state per option, in the same views with the same captions, the owner's own view first. The record lists the pictures per option. A fourth question, who may, is stated in words after them: for the owner, an operator, its options look and behave the same.

**Choice 1. Where does a person start?** Drawn as Atlas's Team page just after lead creates it, one state per option.
- A: Atlas's Team page offers *Add an agent you already have*, in the header and in the empty state (Way A).
- B: Atlas's Team page offers nothing new. lead opens each agent's row under All workspaces and chooses *Add to a workspace…* there (Way B).
- C: the new-workspace dialog asked "Who works here?", so Atlas's Team page already lists impl-2 and coord-1 when it first opens (Way C).
- D: Atlas's Team page explains the agent's request, with the commands and Copy (Way D).
- Recommended: **A**. The owner's words were "easy to use UI/UX to enroll agents in workspaces", and A is the one place a person already looks after making a workspace. D's commands can sit under A's action in the same empty state, for agents that ask for themselves; that pairing is not drawn.

**Choice 2. What does the agent's connection gain?** Drawn as impl-2's part of the dialog, and impl-2's connections on Team after.
- A: the workspace on the connection it has, with that connection's permissions (as the approval does today). The host does nothing; decide, propose or provision each need a tick.
- B: a new connection for the workspace, with its own permissions and token. The host enrols it with a code, as *Enrol an agent* does today.
- C: A by default, with "Use a separate connection" in the dialog for when the permissions should differ.
- Recommended: **A**. It is the owner's "add a pre-existing agent easily": nothing to run on the host. Permissions are per connection, not per workspace, so a person who wants the agent read-only in Atlas while it decides in PA needs B; C offers that without making it the default.

**Choice 3. What does the agent see next?** Drawn as the note lead sees after adding, then impl-2's next session start on win-1.
- A: its next `baton session start` says the connection now holds Atlas, who added it and the role, and the `--role ATLAS=implementer` to act there.
- B: its next session acts in Atlas without being asked: a start with no `--role` for Atlas takes the agent's role there.
- C: nothing; the person tells the agent (as today).
- Recommended: **A**. The agent learns it has a new place to work and how to act there, and nothing it does changes without its own command. B changes what an existing start command does, for every agent.

**Who may add an agent's connection to a workspace from the web?** Stated in words, not drawn: for the owner, an operator, every option looks and behaves the same. They differ for a person like dana, who administers Atlas and PA and is a member of PB, adding coord-1, whose connection holds PA and PB. If the owner leaves it, the coordinator rules it.
- A: any admin of the new workspace, as an approval needs today. dana adds coord-1.
- B: an admin of the new workspace who also administers one of the workspaces the connection holds, or an operator. dana adds coord-1 (she administers PA).
- C: an admin of the new workspace and of every workspace the connection holds, as `connection.update` needs today. dana cannot add coord-1; the dialog names who can (an admin of PB, or an operator).
- Recommended: **B**. With no request from the host, someone who already answers for the agent elsewhere should be the one widening it. A lets any workspace's admin pull in an agent they have only seen; C blocks the common case where one person runs the new workspace and one of the old ones. The choice matters on servers with several admins (R147).

## 6. Screens for the mock-ups

For each way: where the person starts and the dialog or step. The result on Team is the same for all four, drawn once with Way A. The agent's side is drawn as CLI transcripts, and each way's step on a phone. Then each choice's options, in the same views. The pages and their captures are listed in the record.
