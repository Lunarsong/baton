# Candidate-62

## What it does

- **Approvals say what changes and why they wait (BAT-253):**
  - every kind of approval opens with a short heading saying the change, then one line: who asked, why it waits, and what approving does;
  - a change to a document opens the document's review from every link, `/p/KEY` included, with its title naming the document;
  - the change is drawn formatted, side by side or in the text, with tables, lists, code and links shown as a reader sees them and the changed words, rows and columns marked;
  - an item's change shows what it is now beside what it becomes;
  - the Dashboard's rows say each change in words.
- **A workspace may let its agents save documents (BAT-254, R484):** a Config switch, off by default. With it on, an agent that may write saves a document's change at once, and History names the agent. Turning it on lowers the human-only floor: it is approved alone, never in a batch, and never by an agent without Admin.
- **The needs package runs on the real operations,** in the full check's real-operations step.
- **No migration.**

## Checks

- **Building and review:** each part was built red first with mutants and reviewed in a separate session. The agents' save had a security review of its own.
- **The full check** passed in one run:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.

## Install

Installed as f0f94528 at 2026-12-11 17:47 (no migration). The data's audit already failed one check before the install: two documents' name index lacks a name their text cites. The previous build fails it the same way on the backup taken before the install.
