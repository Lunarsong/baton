# Hotfix batch 47a: Show all under the words it opens (BAT-195)

## What it does

An entry cut at eight lines draws Show all right under its words, which fade on their last line, and before whatever the card ends with: Waits on you and an answer's Accept, Reply and Reopen follow it. Every entry card in a ticket's stream does the same.

## Commits

| Commit | What |
|---|---|
| b09c46ce | Stream's EntryCard draws Show all after the body and before HostMarksNote, the hand-off's fields, the unread line, Waits on you and the card's foot; e2e 134 checks the order |

## Checks

- e2e 134-asked-link, desktop and phone: the cut card's Show all sits below the words and above Waits on you and the answer's actions, by its middle (a phone's taller target reaches past its words). Red on the earlier order on both projects, green after.
- e2e 134, 135, 207 and 26, desktop and phone, with a fresh build: 32 passed, 6 skipped (the screens-only captures).
- tsc clean.

## Review

Reviewed with batch 47b: READY. The reviewer's own capture of 47a's build shows Show all under the words, above Waits on you and the actions.

## Install

Installed with hotfix-batch 47b (candidate-45) as f62a0df0 at 2026-11-17 02:20, with no migration. The full check passed at 891ccaa6 in candidate-45 runs 1 and 2: race tests on both engines, the API suite, fuzz, the guard check (2,244 cases), Playwright on SQLite (1,374) and PostgreSQL (1,371, with three load failures passing 28 of 28 alone), the screens (228), every demo on both engines, the soaks and the names check. It was rehearsed on a copy of live data (events unchanged, audit ok, ready) and installed with a stopped backup.
