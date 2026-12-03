# Hotfix batch 49a: people read Projects; agents keep arc (BAT-206)

## What it does

- **R457:** everything a person reads says project where it said arc: the bar, the Projects page and New project, the lanes' words and empty states, Every project, the crumbs, Team's column, the project page's labels, Config's words, and the refusals a person can cause in the web. A smaller arc reads effort: Efforts, Add an effort. Agents keep arc: the API's operations, paths, fields, scopes and events, and the CLI and its help.
- **The agents are told once:** the agents' guide (/agents), the API's description and the session-start guide each say that people see an arc as a Project and a smaller one as an effort, so an agent says project or effort when it writes to people.
- **R459:** server text a person reads in the web (Config's validation and floor words, the focus check, Team's refusals, the Gallery's "used in") goes through the same wording map; stored values and API names are left as they are.
- **The bar keeps the workspace's name,** cut short with an ellipsis where the bar is tight, its whole name on hover and to screen readers; it never hides it.

## Commits

| Commit | What |
|---|---|
| de78eebe, f8e6d792 | The web's words, the Projects page's title, the specs |
| 70577625, 2f44da82, 47868ccd | The sentence for agents in /agents, the API's description and the session-start guide, pinned by TestPeopleSeeProjects; the guide fits 1 KB as sent |
| 839bc9fa, 96d5dd0d | Server text people read in the web, mapped, with a test at each site |
| c7efb176 | The bar keeps the workspace's name |
| 1744cb3d, a1e91fa4 | Applied in review: Change focus's Now line, the screens pass's legend |

## Checks

Web: tsc, Vitest whole, Playwright on every spec with the old words, desktop and phone. Go on both engines: workflow, httpapi, identity, cli, store, apitest, app and tools/namescan; vet; no API drift. Red first: the unit tests with the new words, the refusal mapping, TestPeopleSeeProjects (the guide said it 0 times), and the bar at 1,104 px. Review mutants: the mapping dropped from one site, the sentence dropped from the guide, the tight bar hiding the name. The built Projects page matches the design's picture pixel for pixel at both widths.

## Install

Installed as candidate-49 (8aea2176) at 2026-11-18 21:56, with no migration. The full check passed at 2e8334db in candidate-49 runs 1 and 2: race tests on both engines, the API suite, fuzz, the guard check, Playwright on SQLite (1,382) and the screens (228) in run 1; run 1 stopped for another session's quiet window during Playwright on PostgreSQL, where one test had failed under load and passed alone (5 of 5) in run 2, which then ran Playwright on PostgreSQL (1,382) and every step after it: every demo on both engines, the soaks and the names check. It was rehearsed on a copy of live data (events unchanged, audit ok, ready) and installed with a stopped backup.
