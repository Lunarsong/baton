# Hotfix batch 47b: a decision's context above its options, and mentions that ignore case (BAT-198, BAT-197)

## What it does

- **R416, R423:** every decision card with a context shows it after Look first and before the options, under the raiser's heading or "Why this is asked"; the recommendation, evidence and option notes stay in Details below. On a phone a context past six lines folds behind Show all. A context the card view cuts says "This card was cut to fit. Show it whole" where it ends. The decision page's The request section draws the context in the same order. A context that is only a heading titles the Details.
- **R417, R423:** @Name names the member whose handle it spells, ignoring case, on the server (notices, Needs rows, asks) and in the rendered text; the link shows the member's name, or the words as typed when the name is the handle. Code, links and addresses still name no one.

## Commits

| Commit | What |
|---|---|
| cc485a3b | The mention pattern takes capitals and keeps the handle in lower case, in mdref and the web; parity cases |
| b749b06b | DecisionCard draws the context above the options; decisionPictures' order follows |
| 94ba3bf3 | mentionName: a member whose name is their handle shows as typed |
| 3567efe4 | Specs follow the new order |
| 114111fe, d8b4c84e | Design pages decision-phone and decision-visuals in R416's order (applied in review) |
| 0413ec0b | The other decision design pages and notes in R416's order |
| 731b8b64 | The cut note above the options, The request's order, a heading-only context titling Details; e2e 52 and p20 |

## Checks

- Go on both engines: mdref, entry and needs; in review also item, ticket and doc. Vitest whole (1,863). Playwright on decision and mention specs, desktop and phone (115), and the fold's (40).
- Red first: the parity, asks and mention-line tests, the decisionPictures order, p20 and e2e 129 fail on the earlier code; the fold's three tests fail before it.
- Mutants in review: lowering a handle's inner characters fails the parity test; moving the context below Facts fails p20 and the review's probes.

## Review

READY, with four items folded (R423) and two design pages applied in review. Every DecisionCard surface was checked: Decide, the decision page, the ticket's decisions block and a ratify card.

## Install

Installed with hotfix-batch 47a (candidate-45) as f62a0df0 at 2026-11-17 02:20, with no migration. The full check passed at 891ccaa6 in candidate-45 runs 1 and 2: race tests on both engines, the API suite, fuzz, the guard check (2,244 cases), Playwright on SQLite (1,374) and PostgreSQL (1,371, with three load failures passing 28 of 28 alone), the screens (228), every demo on both engines, the soaks and the names check. It was rehearsed on a copy of live data (events unchanged, audit ok, ready) and installed with a stopped backup.
