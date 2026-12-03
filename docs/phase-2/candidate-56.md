# Candidate-56

## What it does

- **A project's steps fold (BAT-241, D113 C):**
  - Won't-fix and duplicate tickets fold into one line at their step's foot, with their reasons and "Replaced by". They leave the step's count, the plan's head ("15 tickets · 5 won't fix") and How it is going.
  - Finished steps fold by default. An admin sets the workspace's default on Config (`fold_steps`: finished or all_but_active), and each person may choose their own with "Fold: Finished | All but active" at the plan's head.
  - Open all and Close all hold for the tab's session, and choosing a mode clears them. A step's own toggle wins over both. A folded step still shows its tickets that wait on a person or a decision.
  - The Basic seed's wont-fix state is labelled "Won't fix".
- **Agents stay reachable (BAT-243, D106 A, D108 A, D109 C, D110 A, D112 A):**
  - `baton listen` holds its own session and keeps every event addressed to the agent in a local inbox, while the agent's harness is down too. `baton listen install` runs it as a per-user service: a LaunchAgent, a systemd user unit or a logon task.
  - `baton inbox read|wait|follow|ack` read the inbox with no call to the server, each reader keeping its own place.
  - `baton hooks install claude-code` adds hooks that bring unread lines into the session at its start, before each prompt and after each tool call. Unread lines keep the session from stopping, once. Other harnesses call `baton inbox read --hook`.
- **Pick-up (BAT-243):**
  - When an agent does not pick up a question, an assigned ticket or a review in time, its person is told. With pick-up on, which is an admin's choice per workspace and off by default, the question is also sent to the person, and an unclaimed assigned ticket is reassigned to them.
  - A decision with no deadline is only ever told, never moved. Pick-up covers only items that arrived after it began in a workspace.
  - `pickup.take` gives an agent more time, and `inbox.list` lists what waits on it.
- **A reissued invitation keeps its row (BAT-246):** Waiting for you keeps the order its invitations were first shown in, so a reissue never moves a row under the pointer.
- **Migrations:** 12004 adds the pick-up records; 12005 adds a person's own fold choice.

## Checks

- **Building and review:** each card was built red first with mutants, then reviewed in a separate session, and the review's findings were folded and checked. The listener's server and CLI parts each had their own review.
- **The full check** passed over runs 1 to 8, each run starting from the step not yet passed. It covers:
  - race and the API suite on both engines;
  - fuzz, the guard check and API drift;
  - the web build and unit tests;
  - Playwright on SQLite and PostgreSQL, and the screens;
  - every demo, both soaks, and find acceptance.
- **The candidate's own failures, fixed on the way:**
  - the bell lacked icons for the two pick-up rows;
  - one Playwright spec still expected the old wont-fix wording.
- **The other reruns:**
  - timing tests and one package time-out under load, each passing alone;
  - four one-project Playwright failures on PostgreSQL, which passed 36 of 36 alone;
  - pauses for another session's quiet windows.

## Install

Installed as 979cf191 at 2026-12-01 02:56 (migrations 12004, 12005).
