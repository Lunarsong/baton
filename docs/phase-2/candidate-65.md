# Candidate-65

## What it does

Follow-ups to the coordinator powers (BAT-30):

- **A move keeps what you typed:** when a ticket changed while its move dialog was open, the dialog stays with the text and says who changed the ticket.
  - In the same state, sending it again uses the ticket's new version. In another state, the dialog names it and sends nothing.
  - An approval goes back to the review step, which shows the ticket as it is now. Approve then asks again with the text filled in.
  - On the Dashboard, the list stands still while a row's dialog is open, so a read can't take the row away.
- **Send back goes back:** the server names the state an approval sends its ticket back to (`send_back_to`). The web no longer works it out, which could pick a forward move in a workflow that lists one first.
- **Finished:**
  - An approved proposal that moved no ticket says what it approved, and opens on its own page.
  - Restore, Send back and Reopen are offered only when the reader's own move would be made.
  - Reopen says so when the ticket has already moved, and shows one message, not two.
- **Your tickets** shows state names.
- **Coordinators:**
  - No agent is offered Approve on an instance-level proposal (a connection or a new agent), which only a person can approve. The permissions are unchanged.
  - The line that says which coordinator may act for you takes about a quarter fewer database statements with two coordinators.
- **Soak:** it now covers takeovers, edited proposals, document saves and restores, and role, Admin and scope changes.
- **No migration.**

**After an upgrade, reload open tabs:** a tab from before it still works out Send back by itself.

## Checks

- **Building and review:** three reviews. They found two faults in the first fix, both corrected before the full check: an approval could be sent again without showing the change, and a Dashboard read could close a dialog.
- **The full check** took two runs:
  - Run 1 passed race on both engines, then stopped in the API suite on the real operations: a new test assumed a connection's version. Only test files changed after it.
  - Run 2 passed everything else: the API suite, fuzz, the guard check, API drift, the web build and unit tests, Playwright on SQLite and PostgreSQL, the screens, every demo, both soaks, and find acceptance.

## Known

- The line that says which coordinator may act for you doesn't consider the coordinator's credential, so it can name one whose act is refused.

## Install

Installed as 40283123 at 2026-12-22 05:42 (no migration). The audit passes on the live data.
