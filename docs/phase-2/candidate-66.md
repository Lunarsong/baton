# Candidate-66

## What it does

- **`baton audit verify` takes seconds, not minutes.** One statement without a useful index took nearly all of the time. On a copy of live data (61,000 events), the audit went from 224 s to about 5 s, with the same report.
- **The audit checks the stored files.** The check was listed but never ran from the command line. It now compares the attachments' files with their rows, on disk or in an S3-compatible store:
  - each file an attachment needs is there, with its size, and so are its thumbnails;
  - none is left that a withdrawal or a redaction deleted, once it is 10 minutes old;
  - files it can't check are reported as NOT CHECKED, with why, and the command exits 1. With files in S3, give it the server's `--storage` flags.
- **The audit refuses more damage:** an event that no chain holds (past its stream's head, before the first, or of no workspace), and bytes stored in a text column.
- **Coordinators are named, and offered an approval, only where the server would let them act.** This covers the coordinator's own connections, scopes and arcs permission, a step's owner, roles, the claim rule, people-only fields, weigh-ins, and confirmations its powers don't allow. Nothing changes in what anyone may do.
- **More coordinators cost less:** with 200 rows waiting, each further one adds 7 database statements, down from 129.
- **An open panel stays on the screen.** On a phone, a step's Done panel could hang half off the left edge when something arrived late beside its button. Every small panel of this kind now moves back inside.
- **No migration.**

## Checks

- **Building and review:** each part was built red first, with mutants, and reviewed at least once by someone else. The reviews found, and fixed before this check:
  - two kinds of damage the faster audit would have missed;
  - a file sweep that could have reached another server's files through a linked folder;
  - an approval that a coordinator could make but was no longer offered.
- **The full check** took two runs:
  - Run 1 passed race and the API suite on both engines, fuzz, the guard check, API drift, and the web build and unit tests. In Playwright on SQLite it failed one test, on the panel above, which was in the web app before this candidate. Only web files changed after it.
  - Run 2 passed the rest, from the web build on: Playwright on SQLite and PostgreSQL, the screens, every demo, both soaks, and find acceptance.

## Known

- A coordinator can be offered an approval that is refused because things changed since: most of those refuse a person too.
- A coordinator assigned to an in-progress ticket that no one holds isn't offered its proposal until it claims the ticket.

## Install

Installed as 41c13cee at 2026-12-23 05:54 (no migration). The server was down for 14 seconds: with no migration to run, it starts first and the audit runs beside it. The audit passes on the live data, stored files included.
