# Hotfix batch 28, the responsible human beside an agent

BAT-140 (R367; the owner's BAT-D80, option A). Product-wide (R147): it reads the same on any operator's server. Assign on claim (BAT-135) is built in its own lane, beside this one, and is not here.

## Premise

Checked on the base, 8c95fc86:

- No ticket, claim or board read carried the responsible human of the agent on it. The board card's holder, `CardHolder`, was a handle, host label, human flag and lease (internal/api/ticket.go:386-393), built by `cardHolder` from `liveClaims` (internal/ticket/holders.go:58-91), whose query already joined the claim's connection for its host label. The claim line's holder, snapshot.get's `ClaimBrief`, was a handle, host label, session and role (internal/api/resume.go:108-124), built by `snapshotClaims` (internal/ticket/snapshotclaims.go:55-75), which joined the connection the same way. ticket.get's `TicketView.Assignees` named handles only (internal/api/ticket.go:101).
- `Actor.Responsible` (internal/api/common.go:224) is filled at write time, from the session's connection (internal/identity/session.go:343): who was responsible when an entry was written, not now.
- connection.list, which names each connection's responsible human (internal/api/connection.go:92), is for admins, operators and the responsible human itself (internal/api/register.go:287-291), so a member or viewer cannot read it, and the web cannot build this alone.
- A connection's responsible human is `connection.responsible_human`, NOT NULL (internal/store/migrations/00001_instance.sql:50); its workspaces are a JSON list of workspace ids (`connection.workspaces`, read so in internal/wait/owing.go:133-155). Connections are agents' only (`connection.agent_id`).
- The web: the ticket's head and the peek share `TicketFacts` (web/src/pages/ticket/TicketHeader.tsx:227; the peek at web/src/pages/board/TicketPeek.tsx:210), whose assignees draw `Who`, which adds the "Agent" tag (`AgentTag`, web/src/ui/Who.tsx:52, :70). The claim line, `HoldLine` (web/src/pages/ticket/HoldLine.tsx:76-78), reads "Held by impl-1 · box-b" from snapshot.get's claim block and draws no tag. The board card's holder line (web/src/pages/board/CardView.tsx:232-241) has the hover text "Held by impl-1 on box-b" and a screen-reader "Held by ".

The premise holds.

### Plan

1. Server: `CardHolder` and `ClaimBrief` gain `responsible`, the live claim's connection's responsible human, by handle, read with the claim (the queries' existing connection join gains the human's actor). The last claim in the snapshot leaves it out: the claim line shows the live claim. ticket.get gains `assignee_responsible`, each agent assignee's responsible humans in this workspace: the humans its live connections (not revoked, not expired) to this workspace name, sorted; an assignee with none is left out. With view=current it counts against the view's budget and is cut with the assignees. One guard, `responsible_beside_agent`, turns all three off for guard-check.
2. The budgets stay as they are, and the human is cut first, whole, from a card or a claims block over its budget (see "The byte budget" below for why this replaced the first plan, which raised CardBudget to 1,185).
3. Web: one function words the tag: "Agent", "pat's agent", "pat's and sam's agent", "pat's, sam's and lee's agent". `Who` takes the humans; `TicketFacts` passes ticket.get's `assignee_responsible`, so the head and the peek both read it. The claim line draws the tag beside the holder's name for an agent holder ("Agent" when none is known). The card's holder line says it in its hover text ("Held by plan-1 on box-a, pat's agent") and its screen-reader text; its face is unchanged.

### Verification standard

A Go test on both engines, red without the change, for the card's holder, the snapshot's live claim and ticket.get's map: one human, two humans on two connections, a revoked connection's and another workspace's humans left out, a person's claim and a person assignee with none. The size tests pin the new budget. Vitest for the words; e2e for the head, the claim line, the peek and the card on desktop and phone.

## BAT-140, server

### What landed

- `CardHolder.responsible` (board.get) and `ClaimBrief.responsible` (snapshot.get's `claim.active`): the live claim's connection's responsible human by handle, read with the claim through one more join on the queries that already joined the connection (`liveClaims`, internal/ticket/holders.go; `snapshotClaims`, internal/ticket/snapshotclaims.go). A person's claim has no connection, so none. The last claim (`claim.last`) carries none: the claim line shows the live claim.
- `TicketGetOut.assignee_responsible` (ticket.get, plain and view=current): by agent assignee, the responsible humans its live connections to this workspace name, sorted (`assigneeResponsible`, internal/ticket/holders.go). Live means not revoked and not expired at the read's time; a connection's workspaces are a JSON list of ids, matched in Go, as the arcs approvers' read matches them (internal/wait/owing.go). An assignee with none, a person among them, is left out, and a ticket with none sends no key. With view=current it counts against ViewBudget and is cut with the assignees, counted under `ticket.labels_assignees` (internal/ticket/view.go). It is on ticket.get's reply, not on TicketView, which every write's reply carries.
- One guard, `responsible_beside_agent`, turns the three off; its cases are in internal/claim/guardcases.txt.
- apitest's `RunBy(handle)` names an agent connection's responsible human (lead when not given); the real operations' world refuses it, since it confirms every connection as lead.

### The byte budget

The field at its longest is 57 bytes (`,"responsible":"`, a 40-character handle and its quote); "pat" is 20. Two budgets meet it:

- The board card (CardBudget 1,128, R200). Raising it to 1,185 keeps 61 title characters with the human beside every other member at its longest, but then the card at the write limits without its claim members (1,174 bytes) fits whole, which TestCardTitleAtWriteLimits pins as cut. So the budget stays, and fitCard drops the human first, whole, from a card over it, marking the card truncated: at the write limits the card keeps its 61 title characters and every other member. The board's cost is the field's bytes on each held card (20 for "pat"), and nothing at the limits.
- The snapshot's claims block (ClaimsReserve 2,350). At the write limits the block, cut to its Latin size, measured 2,315 before and 2,372 with the human, which passed C1's row and cut the progress notes from 3 to 2 (TestGoldenSizes3 red in all four texts). Raising the reserve would take 57 of the 90 bytes the never-cut floor has to spare (TestGoldenSizes2d). So fitClaims drops the human first, whole, while the block passes the reserve, before the notes. At ordinary values it is always there.

The API reference's board card row says so (docs/phase-1/api-reference.md).

## BAT-140, web

### What landed

- `agentTag` (web/src/lib/claims.ts) words the tag: "pat’s agent", "pat’s and sam’s agent", "pat’s, sam’s and lee’s agent", and "Agent" when none is known. `holderTitle` words the card's hover text: "Held by plan-1 on box-a, pat’s agent".
- `Who` takes `runBy`; `TicketFacts` passes ticket.get's `assignee_responsible`, so the ticket's head and the peek, which share it, read "impl-1 [lead’s agent]". Elsewhere `Who` keeps "Agent" (an entry's author, the assign dialog).
- The claim line draws the tag beside the holder's name, before where: "Held by impl-1 [lead’s agent] · box-b". An agent holder with none known reads "Agent"; a person's claim has no tag.
- The board card's holder line: its title is `holderTitle`, and a screen-reader ", lead’s agent" follows the host. Its face and layout are unchanged.
- The apostrophe is the typographic one, as the newer UI's possessives are ("Option A’s pictures", "pat’s grant").

### Deviations and interpretations

- "Its connections' in the workspace" is read as live connections only: not revoked, not expired, the workspace among their workspaces.
- The claim line drew no tag before; R367 puts the tag there, so an agent holder now has one, "Agent" when none is known (which cannot happen today: every connection names a human).
- The budgets: see above. The brief's "within the board's byte budget" is kept literally.
- Five existing e2e assertions changed with the words: 100-claims (the card's title), 105-claim-line, 106-break-claim and 108-claims-phone (the claim line's text, now "impl-1 lead’s agent · box-b") and p25-calm-ticket (the head's tag, now "lead’s agent"). Every e2e agent's connection names lead.

## Tests and their red runs

| Test | What it pins | Red run | Grade |
|---|---|---|---|
| `TestResponsibleBesideAgent` (internal/claim/responsible_test.go), both engines | The card's holder and snapshot.get's live claim say sam (the holding connection's human); ticket.get, plain and view=current, says `{"plan-1": ["pat", "sam"]}` from four connections: the revoked one (lee) and the one to PB alone (kim) left out; a person's claim and the person assignee have none | Before the server change, with the fields declared and unfilled: four failures on each engine (the card, the snapshot, both views of ticket.get). With its guard off, guard-check: fail on both | keep |
| `TestCardTitleAtWriteLimits` (internal/ticket/size2c_internal_test.go), changed | The holder at its longest carries the human (373 bytes of claim members, 316 and 57); fitCard drops it first and keeps 61 title characters and every other member | Mutant (fitCard's cut off, the budget at 1,128): red, "1128 bytes with 4 title characters". With the budget raised to 1,185 instead, red too: the plain card fit whole, which the test refuses | keep |
| `TestGoldenSizes3` (internal/ticket/size3_internal_test.go), changed | The claims block at the write limits with the live claim's human still keeps its 3 progress notes | Before fitClaims's cut: red in all four texts, "a never-cut part was cut" (the notes cut from 3 to 2) | keep |
| `agentTag and holderTitle` (web/src/lib/claims.test.ts), 2 cases | The words: one, two and three people, a repeat, none; the card's hover text with and without a human, and a person's | Mutant (no "’s"): both red, "expected 'pat agent' to be 'pat’s agent'" | keep |
| e2e `197-agent-run-by.spec.ts`, desktop and phone | The head's tag "lead’s agent" and a person's none; the claim line "Held by impl-1 lead’s agent · box-b"; the card's title and its screen-reader words; the peek's tag | Not run on the base (INFERRED red: the base draws "Agent" and has no `hold-agent-tag`) | keep |
| e2e 100, 105, 106, 108, p25, changed | Their assertions now read the new words | Each failed its old text against the new build by construction (INFERRED; not run against the old text) | keep |

## Checks

| Check | Result |
|---|---|
| gofmt | clean |
| go vet ./... | clean |
| TestImportGraph (internal/app) | ok |
| guard-check ./internal/claim, alone | the package's whole suite on both engines with every guard on, then 80 cases, every case as expected (`responsible_beside_agent`: fail on both) |
| guard-check ./internal/ticket, alone | the package's whole suite on both engines, then 204 cases, every case as expected |
| go test ./internal/api ./internal/apitest ./internal/wait ./internal/identity, both engines | ok (api 17 s, apitest 238 s, wait 120 s, identity 360 s) |
| scripts/gen-api.sh, scripts/check-api-drift.sh | regenerated; no drift, 180 operations |
| typecheck | clean |
| Vitest, the touched files (claims, TicketPeek, TicketHeader, NotMoved, Kit), --maxWorkers=2 | 5 files, 33 tests passed |
| Playwright, against a binary rebuilt with the UI, --workers=1: 197, 100, 105, 106, 108, p25 on desktop and phone | 34 passed |
| Playwright, the board, ticket, peek and claim specs (05, 49, 55, 57, 100, 105, 106, 116, 121, 161, 162, 163, 197, p25, p26, p29, p34, p36) on desktop, phone and webkit (its @webkit tests) | 153 passed, 12 skipped (the specs' own skips) |

internal/workspace is not run: this lane does not touch it (its setting is BAT-135's lane's).

## Failures (R90)

- The first green run failed TestCardTitleAtWriteLimits and TestGoldenSizes3: the plan's raised CardBudget let the plain card at the write limits fit whole, and the human pushed the claims block past its reserve. The cause was the plan, not the code: the budgets now stay and the human is cut first (see "The byte budget"). Rerun green.
- A lane-only picture spec failed on the phone at a hover, which touch has not; the spec was the lane's own and is deleted. The pictures are in the lane's scratch.

## Commits

| Commit | What |
|---|---|
| 0b8a7789 | BAT-140, server: the card's holder, snapshot.get's live claim and ticket.get's agent assignees name the responsible human; the budgets cut it first; the API reference's card row; apitest's RunBy |
| 9a4ba30b | BAT-140, web: the tag's words in the head, on the claim line and in the peek; the card's hover text and screen-reader words; the e2e |
| this record | the record |

## Found, for a card

- The API reference's board card row (docs/phase-1/api-reference.md) still says 1,076 bytes; the code's CardBudget is 1,128 since the arcs' members (CMA-G3).

## Review (round 1)

**Direction fit.** The build does what R367's BAT-140 and R369 ask, as the owner chose it (BAT-D80, option A, worded "pat’s agent"). Side by side with the design lane's option A pictures, the human is named in the same places: the ticket's head, the claim line and the peek, with the card's face unchanged and the human in its hover text and screen-reader words. Option A drew inline words ("plan-1 · run by pat"); R367 puts the words in the tag in place of "Agent", which is what the build draws, and the claim line, which had no tag, gains one. R369's cut-first is in fitCard and fitClaims, and the budgets stay at 1,128 and 2,350. Verdict: **merge**.

### Findings

| # | Severity | Finding | Evidence | Done |
|---|---|---|---|---|
| 1 | should | R369 says the claim line shows the human "from ticket.get, where it is never cut". The claim line reads snapshot.get's claim block (HoldLine.tsx `useClaim`), and fitClaims cuts the human from that block first, so at the write limits the claim line reads "Agent". | HoldLine.tsx:35-37; snapshotclaims.go `fitClaims` | For the coordinator: correct R369's sentence (the claim line reads the claim block, cut only at the write limits), or have the claim line fall back to ticket.get's `assignee_responsible` for a holder that is also an assignee. That is a design choice, because an assignee's humans come from all its connections and a holder's from its claim's connection. |
| 2 | nit | The claim line now shows a chip where option A's picture drew words. R367 says "tag", and the build draws a tag. | 1280-a-ticket against the lane's desktop-ticket | Recorded for the coordinator to see. No change. |
| 3 | nit | e2e 197 has no @webkit tag, so the webkit project never runs it. The lane's webkit run covered the board and ticket specs' @webkit tests. | web/playwright.config.ts:46 (`grep: /@webkit/`) | Tag the test @webkit in a fold. |
| 4 | nit | The card's and the claim line's human comes from the claim's connection without checking that connection's expiry. liveClaimCond checks the session's expiry, not the connection's. A session that outlives its connection's expiry would still name its human. | holders.go `liveClaims`; snapshotclaims.go | INFERRED: not probed whether a session can outlive its connection. A card. |
| 5 | Found | The API reference's board card row said 1,076 bytes; CardBudget is 1,128. | fit.go:31 | Applied at cc438ef8: the row says 1,128 in both places and counts the arc members' 52 bytes (699 + 316 + 52 + 61 title characters). |

**Who sees the human.** board.get, snapshot.get and ticket.get show it to every reader of the workspace, viewers and agents included. An event's actor already shows it at write time. A person outside the workspace reads none of it. ticket.get's map leaves out three kinds of connection: one that reaches only another workspace, a revoked one and an expired one. Revoking a connection also ends its sessions, and so its live claim (identity/connection.go `revokeConnection`). No operation changes a connection's responsible human: a grep for `SET responsible_human` finds none. "Changed later" can therefore only mean a handle, which the join reads when the ticket is read.

### Mutant (both engines; restored, `cmp` clean)

- assigneeResponsible's query without `n.revoked_at IS NULL`. Killed by TestResponsibleBesideAgent at responsible_test.go:71 on SQLite and PostgreSQL, in both ticket.get views: "map[plan-1:[lee pat sam]]; want map[plan-1:[pat sam]]".

### Checks reconciled

- Every exit file is 0 except green1 and red1, as the record says. red1 is the red run. green1 is the plan's raised budget failing TestCardTitleAtWriteLimits and TestGoldenSizes3, and green2 (claim and ticket ok) supersedes it.
- pkgs passed api, apitest, wait and identity. guard-claim (80 cases) and guard-ticket (204) each ran the whole package on both engines.
- Playwright: e2e1 had 34 passed. e2e2 had 153 passed and 12 skipped, which are the specs' own skips: declared equals ran plus skipped.
- 41f887e3 changed only a test comment and the reference row after the last runs, so it owes no rerun. cc438ef8 is text and owes none either.
