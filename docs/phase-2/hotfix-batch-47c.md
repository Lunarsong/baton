# Hotfix batch 47c: weighing in with your own words, and weigh-ins in plain view (BAT-200, BAT-201)

## What it does

- **R422:** someone asked to weigh in can lean toward Other, in their own words (at most 4,096 bytes), instead of an option. The weigh-in card offers Other after the options, in the design's row of ways; the decider sees "ines suggests something else" and the words under the options, folded past a few lines. decision.lean takes an option with its line, or `other` with the words, never both. Migration 11703 adds the words to the leaning table.
- **R427:** Needs me lists every weigh-in waiting on the viewer after a section's first rows, never behind Show more. A weigh-in on a decision asked of any human counts for the person it was shared with. An answered decision's Other words fold past four lines; the API's hints name Other; on a weigh-in card the keys never open Change.

## Commits

| Commit | What |
|---|---|
| 9e482ab5 | R422: decision.lean's Other, migration 11703, the weigh-in and decider cards |
| 35aea4c2, 68d947e2, 7feb8fc0 | Applied in review: the residue scan's allowlist for the words, the API reference's refusal words, a comment |
| d52548da | BAT-201's reproduction tests (merged into the share tests) |
| bd59c830 | R427 on the server: needs.get lists weigh-ins after a section's first rows; any_human weigh-ins count |
| e9fc49a6 | R427 and the review's items on the web |
| 825bc62a | e2e 213 and 222 |

## Checks

Go on both engines: decision, needs, wait, api, httpapi, redact, store, store/migrations and tools/namescan. Vitest for decide/, needs/ and lib/share; Playwright 213, 222 and the Needs specs on desktop and phone. Red first: the migration test (no such column), the any_human case, the six-row Needs test, cardKey, and e2e 213 and 222. Review mutants: dropping the SQLite rebuild's UNIQUE and the "never both" check each fail their tests.

## Install

Installed as candidate-46 (fc4944bc) at 2026-11-17 08:35, applying migration 11703. The full check passed at b67beea9 in candidate-46 runs 1 and 2: race tests on both engines, the API suite, fuzz, the guard check, Playwright on SQLite (1,380) and PostgreSQL (1,379, with one load failure passing alone on desktop and phone), the screens (228), every demo on both engines, the soaks and the names check. It was rehearsed on a copy of live data (migration 11703 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
