# Candidate-58

## What it does

- **Coordinator powers, the server core (BAT-30, D39 C with D41 to D52).** A workspace may name agents as coordinators. A named coordinator may make moves and other acts that are kept for people, each under its own power, which an admin turns on or off. Nothing changes in a workspace that names none.
  - **L1a:** the 15 powers and their defaults, the people-only floor, and the guards.
  - **L1b:**
    - naming by role;
    - a revoked grant drops its coordinators;
    - only an agent is a coordinator;
    - Restore of a dropped project into the step it left (D45 A), with an opened move out of a closed state needing no claim.
- **Approve selected (BAT-248).** Waiting on you has a checkbox per approval row, Select all (folded rows too), and Approve selected (N). The server's `ticket.transition_many` makes each move on its own, with its own checks and record. The result names, in plain words, each ticket that was not approved.
- **Lapsed claims poke the agent (BAT-247, part 1):**
  - a lapsed claim is a release: an active ticket goes back to its workflow's ready state by an edge its agent may take, with a note, and the agent is told;
  - the person gets no Check row for a lapse, and a ticket that waits on a person is not stranded;
  - Claude Code's hooks renew a session's claims while it works;
  - the Basic seed gains in-progress to ready ("back to ready").
- **No migration.**

## Checks

- **Building and review:** each card was built red first with mutants, reviewed in a separate session, and its review findings folded and checked.
- **The full check** passed over runs 1 to 5, each starting from the step not yet passed:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.
- **The candidate's own failures, fixed on the way:**
  - a web guard case named a test by its old title;
  - Playwright 156 counted the project workflow's moves before Restore's four;
  - the slice 3 demo now expects its lapsed claim to send its ticket back to ready, and its agent to claim it back into in-progress.
- **The other reruns:** two Playwright specs under load, each passing alone.

## Install

Installed as 663c4a04 at 2026-12-02 20:14 (no migration).
