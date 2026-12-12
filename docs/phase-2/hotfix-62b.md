# Hotfix 62b

## What it does

- **The approval card's blue button is always Approve.** The card picked the first move only a person may make as its primary. In a workflow where Approve is open to agents, that left Reject, and the blue button read "Review and reject". The primary is now the move forward that approves, to a later state that is not closed, whether or not it is kept for people. Each move back (Reject, a send back) is a quiet button beside it, "Reject…" or "Send back…", which opens the review step asking its reason. The review step's reject confirm is drawn as danger, not primary.
- **Approve selected approves.** It reads the same primary, so it no longer sends the move back.
- **The ticket page, the board's ticket panel and the Dashboard's in-place row** draw the same card. On a phone, Approve takes a row of its own, first.
- **An approval wait is owed by the forward move's roles too**, not by the human-only moves' roles alone, and the card's owed words match.
- **The workflow editor's remove-state map** never offers Approve's target when Approve is open to agents.
- **No migration.**

## Checks

- **Building:** red first: e2e 265 drew "Review and reject" as the blue button with Approve open to agents, on desktop and phone; four lib tests and the editor test failed on the old code; the Go guard approval_owed_forward was red with the guard off. Two mutants (Send back drawn blue; the move-back test flipped) were killed and restored.
- **The full check** passed over runs 1 and 2 (one arc-page test on PostgreSQL failed once under load and passed 3 of 3 alone; run 2 went on from the web build): race and the API suite on both engines, fuzz, the guard check and API drift, the web build and its name scan, Playwright on SQLite and PostgreSQL with its screens, every demo, both soaks, and find acceptance.

## Install

Installed as 49d7f534 at 2026-12-12 19:34 (no migration). The audit passes on the live data.
