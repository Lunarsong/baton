# Candidate-52

## What it does

- **Choices go up as decisions (BAT-227):** an agent's question that offers a person choices is kept with a choices_as_question warning naming the decision to raise instead; the seed rules say information goes in a question and a choice that holds work up in a decision.
- **The digest lists owed questions (BAT-228):** an agent's session digest lists the open questions it owes, to its handle and to roles it holds, first across its workspaces; mentions Answer lists are not repeated.
- **Drop… on every project state (BAT-232):** a project's ⋯ menu offers Drop… wherever the workflow lets the viewer drop it.
- **Agents may shape (R477, part 1):** an admin switch, off by default, lets agents with the projects permission at edit move a project from Idea to To shape; turning it on is never a proposal; Config warns when the arc workflow has no such move.
- **Agents stay reachable (R478):** the agents' guide teaches keeping baton wait running; Baton notes when each session last listened; Team says listening, starting or not listening; the person responsible is told once per lapse after 20 minutes.
- **A default role (R478):** each workspace names a default role for new agents (implementer in the seed), used when a request names none, shown and changeable at approval and on Team's Add agent.
- **Migration:** 12000 adds listening to session_seen.

## Checks

Each branch was built red first and reviewed with mutants, then folded; the candidate had its own review and fold. Full check: run 1 the Go steps (race on both engines; internal/ticket's one failure was a write time-out while frozen for a peer window, passed alone in run 3), run 3 the API suite, fuzz and guard check, run 5 the web build, Playwright on SQLite and PostgreSQL, the screens, every demo, both soaks and find acceptance.

## Install

Installed as ae0bd8b4 at 2026-11-20 12:30 (migration 12000).
