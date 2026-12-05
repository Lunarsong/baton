# Candidate-61

## What it does

- **Pick-up and holds in review (R482 follow-ups):**
  - pick-up never asks an agent to pick up the review of its own work: its claims and writes from before the ticket entered review, including after a send back from one review state to another;
  - an agent that moved its own ticket into review without a claim no longer has its earlier assigned record handed to its person;
  - an agent holding several tickets in review states gets one line per reply, naming how many more;
  - a lapsed claim is no longer told to release.
- **The workflow map on a phone:** its shared-move lines, locks and labels stay inside the card. Each line makes room only for the moves back it crosses, and long moves are drawn flatter on a phone. The key reads the same at every width.
- **Real-operations coverage:** the real-operations step also runs the claim and digest packages with the claim moves on. The real-operations world lets any person confirm an agent's connection. The API reference describes claim_moves, release_moves_back, moved_to and unassigned.
- **No migration.**

## Checks

- **Building and review:** each part was built red first with mutants, reviewed in a separate session, and its review findings folded and checked.
- **The full check** passed over runs 1 and 2:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.
- **The candidate's own failure, fixed on the way:** a pick-up test assumed the claim moves were on in its world.

## Install

Installed as 214ce78b at 2026-12-05 16:45 (no migration).
