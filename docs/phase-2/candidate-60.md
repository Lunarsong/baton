# Candidate-60

## What it does

- **Agent flow checks and claim moves (BAT-251):**
  - an agent's note, hand-off or summary edit on a backlog or ready ticket it does not hold warns working_unheld, except for replies and an agent's first lone write in a ticket's first hour;
  - a note that says the work is done on a ticket not yet in review warns done_unmoved and names the move;
  - a said-done Check row can be dismissed by its person;
  - the Basic workflow's claim_moves carries a claimed backlog or ready ticket into work, and release_moves_back sends a released active ticket back to ready. Both are on in the Basic seed and off when absent;
  - a release that moves a ticket back drops the agent its own claim assigned (R483), so the next agent sees the ticket as ready for it.
- **Holds in review poke the agent (R482):** an agent that keeps its claim after moving a ticket into review is told to release it. People no longer see that hold as "Not moved".
- **The Dashboard reads an unread section again on its own:** a section a busy server left unread shows "Reading…" and is read again after 2, 5 and 15 seconds. The warning with Retry shows only once those reads fail.
- **Smaller fixes:**
  - a review entry shows its Ready or Not ready verdict;
  - a plan row in Approve keeps the checkbox column, and Select all leaves plans out;
  - the workflow map makes room below its shared moves;
  - a credential's stored null workspace list reaches no workspace (BAT-250).
- **Migration:** 12008 records which said-done rows a person has dismissed.

## Checks

- **Building and review:** each card was built red first with mutants, reviewed in a separate session, and its review findings folded and checked.
- **The full check** passed over runs 1 to 9, each starting from the step not yet passed:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.
- **The candidate's own failures, fixed on the way:**
  - an item test now checks working_unmoved alone, since working_unheld also flags the case;
  - the real-operations test world turns the claim moves off, as the inserted world does;
  - the slice 3, arcs and find demos follow the claim moves;
  - a release that moved a ticket back kept its claim-assigned agent, which hid the ticket from the next agent (R483).
- **The other reruns:**
  - six race packages that timed out under load passed alone;
  - four Playwright specs under load passed alone;
  - pauses for another session's quiet windows.

## Install

Installed as d2fce6fc at 2026-12-04 21:46 (migration 12008).
