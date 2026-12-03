# Candidate-53

## What it does

- **Automatic assignment (BAT-225, R476, R479):** a ticket or question can go to Automatic. Baton's ranking (assignee.suggest) names the best fit from who worked on similar tickets, with a reason. A sure pick is assigned. Otherwise the ticket stays unassigned with a line saying why, open to any agent whose role may start it; a question with no fit stays unaddressed or, with block, goes to any person. New ticket's Automatic files the ticket in its ready state (D34 A) when ready's needs are met; with no goal it files in the first state with an auto_not_ready warning; Backlog chosen means no pick. The replay test reports the sure share and holds the precision floor.
- **One grouped picker (BAT-226, R476):** Assignees, Ask's To, Goes to, Weighs in, Share, Hand to and Raise use one picker with Automatic, Agents, People and, where Baton takes a role, Roles; chips wrap, and a phone gets a sheet.
- **Many projects' moves in one proposal (BAT-231 part 2, R477):** arcs.move carries many projects' moves, made directly where agents_may_shape allows, otherwise proposed; a person approves them at once and may untick any; the outcome of each move is kept and shown.
- **Migrations:** 12001 adds a proposal's outcome; 12002 adds ticket_auto_assign, keyed by workspace and ticket.

## Checks

Each lane was built red first and reviewed with mutants, then folded. Full check over runs 1 to 12, each rerun from the step that had not yet passed: gofmt, the self-test, race on both engines, the API suite and fuzz in run 1; the guard check in run 2, its unjudged cases passing alone; API drift and the web steps in run 3; Playwright on SQLite and its recorded-pages scan in run 7; the screens in run 10; Playwright on PostgreSQL in run 11, its one failure passing 32 times alone; every demo, both soaks and find acceptance in run 12. Failures that were the candidate's were fixed on the way: three guard rows that named an engine for tests that run on one, three Playwright specs that predated Automatic or the grouped picker, and one that could meet the similar section's link to the same ticket. The other reruns followed time-outs while frozen for a peer's quiet windows.

## Install

Installed as 755d0149 at 2026-11-21 04:39 (migrations 12001, 12002).
