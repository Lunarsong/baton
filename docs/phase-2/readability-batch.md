# The readability batch (BAT-214)

## What it does

- **Needs me (R464, R469, R471, R472):** a Start here card when one item stands out (overdue, then high urgency, then what blocks a ticket or what an agent with a live claim waits on), drawn once; Group by kind or project, remembered for each person (needs_group); the quiet tail; each row's type, state and project line; rows that open their decision, question or ticket in place, with Send, Undo, Escape and K/J.
- **Decisions (R466, R467):** Decide's rows lead with the question and say what it is about; the decision page leads with the question and "You choose", its context in parts with thumbnails, the recommended option outlined with its reason, and Links below the options; context_long warns a long context; the writing rule is in the agents' guide and the seed rules.
- **Projects (R465, R468):** the brief first, folded; the plan full width; the side panels folded into one row; "Project · 2 of 8 steps done" under the title and on board cards.
- **Pictures (R473):** a picture opens in place; a full-window viewer with fit, width, zoom, drag, a map and next and previous; previews for PNG screenshots over 25 megapixels.
- **Bugs:** BAT-208 to BAT-213: an identical weigh-in records nothing; a project's no-gos one per line and a cut brief read whole; refusal words; a question on your own ticket listed once; a description's fold ends at a whole line.
- **Migration:** 11900 adds needs_group to the person.

## Checks

Candidate-51 (8d6516b4): run 1 passed every Go step (race on both engines, the API suite, fuzz, the guard check) and the web build; runs 2 to 4 ran from the web step on after two web fixes. Run 4 passed every step: Playwright on SQLite and PostgreSQL, the screens, every demo, both soaks, find acceptance. Each lane was reviewed, with mutants, and folded.

## Install

Installed as e930b8aa at 2026-11-19 23:20 (migration 11900).
