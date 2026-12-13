# Candidate-63

## What it does

The coordinator powers reach the web (BAT-30, L3):

- **Config's Coordinators card (D51 A, D52 A):**
  - the coordinators a workspace names, by agent or by role, and the agents holding Admin;
  - fifteen powers in six groups, 11 on by default, each a switch with its one sentence;
  - a changed power shows its default, and turning on one that is off by default shows an amber line naming the agents and the power before saving;
  - the acts no switch opens, kept for a person, in a closed list;
  - a member sees the card without switches.

  The keys, groups and defaults come from the server's table, in a generated file a Go test pins. A config change that adds a people-only move while coordinators are named says, beside the change, which power it falls under and whether that power is on.
- **What coordinators did, in Finished (D54 C):**
  - Finished stays one list by day, with a filter: All, Approved by review, By coordinators;
  - a Done by column names the reviewer or the coordinator;
  - each row says what happened and why, such as "Dropped: no budget this quarter" or "Answered: the option's label";
  - each row has its own undo: Restore, Reopen, Override, or Open where none applies. An undo shows only to a reader who may make it.

  An act shows only to the people it was done for. A coordinator's acts appear in Finished and no longer also under FYI. Config's card links to Finished's By coordinators.
- **The coordinator mark (D55 A):**
  - a grey "coordinator" chip by the agent's name in the bell, on a decision's answer and on Team, and an amber "Admin" chip on Team for an agent holding Admin;
  - Decide and Approve rows a coordinator may take too say so in one quiet line, "lead-coord may answer this too". The server names who may, judged as the act itself would be: the power, its confirm powers, role gates, weigh-in-only shares and own work. A coordinator the act would refuse is never named;
  - an answer a coordinator gave in someone's place says so to the people it was owed to.
- **A dropped project's band (D56 B):** under the state strip, it says who dropped the project, when and why. Beside that are "Restore to" the state it was dropped from and, for people, "Restore elsewhere…". The dialog names the target, asks the reason and says what stays ended.
- **No migration.**

## Checks

- **Building and review:** each part was built red first, with mutants. A review in a separate session found no security gap. Two fold lanes then closed its findings: the may-take line, undo shown only to those who may make it, and Finished's columns at 1280. The card and the people's side were checked side by side against the chosen mock-ups at 1280 and 390.
- **The full check** passed in one run:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.

## Install

Installed as ecf91345 at 2026-12-13 19:08 (no migration). The audit passes on the live data.
