# Candidate-59

## What it does

- **Coordinator powers, L2 (BAT-30):**
  - a named coordinator acts under its powers on the web and through the API: approving and denying proposals, answering decisions and questions, and moves kept for people;
  - deny needs what approve needs: the move's own power and own work bind both;
  - Done for you lists each act a coordinator made for whoever was owed it, and the bell shows it with its own icon.
- **Admin agents (BAT-30, D48 B):**
  - a person gives an agent Admin on the web;
  - an Admin agent reaches only the workspaces its credential lists and where it holds Admin.
- **Approve by review (BAT-249):**
  - an admin may let a ticket whose review is READY move past its approval without a person. It is off by default, and Config's Approve by review card sets ticket types, priorities, labels that keep a person, and reviewer roles;
  - independence and scope are judged over the ticket's whole history;
  - the Dashboard's Finished tab lists those tickets by day for the people the approval was owed to, with Select all, Dismiss selected and Send back;
  - a ticket approved this way shows a banner naming its review and the setting's scope.
- **Migrations:** 12006 records which review satisfied a wait; 12007 records which Finished rows a person has read.

## Checks

- **Building and review:** each card was built red first with mutants, reviewed in a separate session, and its review findings folded and checked.
- **The full check** passed over runs 1 to 8, each starting from the step not yet passed. It covers:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.
- **The candidate's own failures, fixed on the way:**
  - the problem code count;
  - the real-operations tests now change config through config.change;
  - Playwright 69 and 204 follow Approve by review;
  - the guard check's ticket package run has its own timeout.
- **The other reruns:** one Playwright spec on PostgreSQL under load, which passed 36 of 36 alone.

## Install

Installed as 63a14501 at 2026-12-03 18:49 (migrations 12006, 12007).
