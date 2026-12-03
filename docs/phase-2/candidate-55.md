# Candidate-55

## What it does

- **The Basic workflow counts work in progress by claims (BAT-27, R480):** a new workspace's Basic workflow has no In progress column limit. Agents hold at most 6 claims across the workspace (limits.workspace), and a person's claim is never counted. A ticket can also go from Ready straight to In review, with In review's own gates, and its mover counts as having held it, so the mover cannot pass their own review. limits.workspace is also the focus's capacity. Existing workspaces change only through a config change.
- **An agent's Shape this reaches someone who may make it (BAT-141):** a proposal of an arc's move that needs the arcs permission at edit is owed, counted and approvable only by people at edit, and its who_can names only them. The ticket's own move uses the same rule. The agents' guide tells an agent to propose Shape this for an idea worth shaping.
- **A review nobody able holds is flagged (BAT-167):** an admin sees, on the ticket, when no member who could do its review holds the role.
- **Short entries keep their paragraphs (BAT-80):** a short entry with several paragraphs shows them apart; a failed read of the whole entry says so, with Retry.
- **Times carry their day (BAT-90):** a time on a ticket that is not today gives its day, and never breaks across lines.
- **A session holding a claim is not ended for being unseen (BAT-28):** auth and the unseen sweep agree; the 24-hour expiry and every other refusal still apply. baton wait and baton call say once when they send the connection token to event.read or event.list while a named live session is held.
- **Everyone sees when the coordinator is away (BAT-235):** assign_request carries holders_away; last used stays an admin's.
- **New ticket's preview says where the create files it:** assignee.suggest takes the draft and answers with files_in, by the create's own check.
- **Dropping and sending back ask their reason:** M on a project opens Drop…, Send back… and Reopen…'s own dialogs, and returns focus where it was.
- **Handles stay whole on a phone:** a handle or key on the assignment lines keeps to one line, and wraps inside it when wider.
- **Needs me:** an item that loads after the person moved the focus leaves the focus where it is.

## Checks

Each card was built red first with mutants and reviewed in a separate session, its findings folded; BAT-28's change to when a session is refused had a second, security review, and BAT-27's its own review. The full check passed over runs 2 to 8, each from the step not yet passed: race and the API suite on both engines, fuzz, the guard check, API drift, the web build and unit tests, Playwright on SQLite and PostgreSQL, the screens, every demo, both soaks and find acceptance. The candidate's own failures were fixed on the way: a test the real operations' world cannot build now skips there, three Playwright specs and a soak model followed the new Basic workflow and words, and the size test lifts its claim limit. The other reruns followed a timing test under load, flakes that passed alone, and time-outs while paused for another session's quiet windows.

## Install

Installed as 80677094 at 2026-11-23 10:28 (no migration).
