# Candidate-64

## What it does

The coordinator powers' docs, their soak, and the critics' fixes (BAT-30, L4 and C2):

- **The agents guide and the README:**
  - /agents carries a paragraph on coordinators: how a session learns it is one, the powers, and what stays a person's. A test pins it.
  - README's walkthrough gains "A coordinator works without the web". Its example commands were run against a server as written.
  - The API docs say where a coordinator, or an agent holding Admin, may act.
- **`baton session start` shows coordinating:** the --json output keeps the server's `coordinating`, and the text prints one line per workspace, such as "Coordinator in PA: 11 of 15 powers on: …".
- **Finished, from the critics' pass:**
  - **An approved proposal's row:** a proposal a coordinator approved names the move it made ("Approved PA-P1, moving PA-1 to won't fix"), with the ticket's state now and that move's own undo.
  - **Reopen's dialog:** Reopen asks, by name, for the fields its move needs.
  - **Guard passes:** a guard pass says which guard it passed ("past the full column").
  - **State names:** the Now column shows state names. A name is lowered mid-sentence only where it is sentence case, so an acronym such as QA stays.
- **A soak of the coordinator powers:** two coordinators, one named by handle and one by role, do a day of work on both engines. An admin turns a power off mid-run. Every act is marked and listed once for each person it was done for, and for no one else. The power turned off refuses the next act, and the acts kept for a person are refused throughout.
- **NeedsRow's unused `undo` is removed** from the API.
- **No migration.**

## Checks

- **Building and review:** each part was built red first, with mutants. A critic used the installed build as an admin would, and its findings were folded in.
- **The full check** passed in one run:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.

## Install

Installed as 5b06802a at 2026-12-14 01:56 (no migration). The audit passes on the live data.
