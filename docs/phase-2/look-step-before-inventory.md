# Look step: the before inventory

The before inventory of the look step plan, section 5: each page section 4.1 lists, as the app builds it at the contract, against the blend's mock-up that draws it. Each difference is a line in that page's work list. Each fixer closes its list; the confirmation checks that every line is closed or listed as a departure with its reason, which the coordinator accepts. B4 ran it at the contract, as the [results](look-step-results.md) record under "B4 at the contract".

## How it was run

- **The build:** the contract's tree at 0e45428, served by `baton serve` with its own UI. Its pages' structure is the rename's confirmed build's: between a0b382c and 0e45428 the pages and kit changed only in the account page's preview swatches (two became one scoped swatch), avatar sizes, and the kit's new `Count`, `Checkbox` and `Switch`, which no page uses yet. So the structure lines below hold for both builds. The anchors are measured with the contract's tokens: the blend's fonts, sizes and radii are already in `theme.css`, so a type or shape line below is one the tokens alone do not close.
- **The looks and sizes:** Slate, dark and light, at 1280 × 800 (desktop Chromium) and 390 × 844 (phone Chromium, touch). The phone mock-ups (`decision-phone.html`, `decision-visuals-phone.html`) were read frame by frame (`.screen`) at a desktop viewport, as section 5 says.
- **Fonts:** the mock-ups' Google Fonts requests were routed to the step's own woff2 files. Before every capture, on both sides, the script waited for `document.fonts.ready` and checked `document.fonts.check('15px "Nunito Sans"')` and `document.fonts.check('12px "JetBrains Mono"')`. Both were true in all 106 app captures and all 66 mock-up captures.
- **The world:** Project A on the Basic workflow, built through the API to look like the mock-ups:
  - `board.html`'s 17 cards in their states, with their types, priorities, labels and assignees;
  - in-progress full at its limit of 3, in-review at 2 of 4;
  - a card held by an open decision, and a card whose summary is behind;
  - `ticket.html`'s ticket (summary, note, question and answer, evidence, hand-off, finding, two answered decisions) waiting for the viewer's approval;
  - `decision.html`'s decision with its three options (keys A, ONEORDER, CAP50);
  - an agent's answer to ratify, a withdrawn decision, and a decision whose context links to a loopback, a private and a public host, with evidence;
  - `team.html`'s people and agents, two connection requests and an invitation not yet accepted.

  The demo's six tickets took the mock-up's titles. Keys, times and counts differ from the mock-ups' invented data and are masked in the diffs (any key, any number).
- **The scripts** (structure inventory, anchors, primaries count, and the diff of them), the world builder and every capture are kept outside the repository, in the step's work directory for B4's contract, as section 5 says.
- **Invented data** is masked by one rule on both sides (any key, any number, any weekday) in place of section 5's per-page lists of names; every line the mask left was then read by hand against both captures, and the lines below are what survived that reading. Each fixer's acceptance run can add its page's list.

**The structure inventory** is Playwright's aria snapshot of each page, flattened to its landmarks, headings, buttons, links, tabs and fields in reading order, diffed against the mock-up's. **The anchors** are each page's named parts, read in both: size, padding, offset inside the parent part, computed type, radius, border, shadow, and each colour matched to the Slate token with that value. **The primaries count** is the visible primary controls and filled counts in the topmost view.

**What each line says.** A line names the part, what the mock-up sets, and what the app has now, in that order. Its kind is one of section 5's:
- S, content and controls;
- T, type;
- D, shape and depth;
- C, colour role;
- G, geometry over 4 pixels;
- P, the primaries count or a target.

Lines are numbered per page, so a fixer closes "BOARD-7", and the confirmation reads the same number. "Mock-up → app" gives the mock-up's value first.

**What is not a line:** the mock-ups' invented data (titles, keys, times, counts, how many entries or decisions); a state the mock-up does not draw; the app's own extra rows of real data, such as Details' workflow fields on a ticket. Section 5's "What does not count" applies.

## The summary

| App capture | Mock-up | Size | Structure lines, mock-up only / app only | Anchors that differ, of those found in both | Primaries and filled counts, mock-up / app |
|---|---|---|---|---|---|
| board | `board.html` | 1280 | 30 / 31 | 29 / 29 | 1 + 1 / 1 + 0 |
| board | `board.html` | 390 | 9 / 11 | 16 / 16 | 1 + 1 / 1 + 0 |
| Filter open, two filters on | `board-states.html` | 1280 | 47 / 32 | 25 / 25 | 1 + 1 / 1 + 0 |
| lanes by assignee | `board-states.html` | 1280 | 62 / 43 | 25 / 25 | 1 + 1 / 1 + 0 |
| the peek | `board-peek.html` | 1280 | 42 / 41 | 19 / 19 | 1 + 1 / 1 + 0 |
| ticket | `ticket.html` | 1280 | 43 / 34 | 34 / 34 | 1 + 1 / 1 + 0 |
| ticket | `ticket.html` | 390 | 47 / 37 | 28 / 28 | 1 + 1 / 1 + 0 |
| Decide | `decide.html` | 1280 | 5 / 12 | 22 / 22 | 0 + 1 / 0 + 0 |
| Decide, a choice sending | `decision-phone.html`, screen 1 | 390 | 11 / 14 | 19 / 19 | 1 + 1 / 1 + 0 |
| Decide, the card sent | `decision-phone.html`, screen 2 | 390 | 6 / 11 | 12 / 12 | 1 + 1 / 1 + 0 |
| a decision, a choice made | `decision.html` | 1280 | 31 / 9 | 26 / 26 | 2 + 2 (both states drawn) / 1 + 0 |
| a decision's links and evidence | `decision-visuals.html` (the whole page, most of it slice 4's) | 1280 | 101 / 15 | 24 / 24 | — |
| Team, a row open | `team.html` | 1280 | 36 / 37 | 25 / 25 | 1 + 1 / **3** + 0 |
| the account page | `account.html` | 1280 | 55 / 8 | 15 / 15 | 0 + 1 / 0 + 0 |

Every anchor found on both sides differs in at least one attribute, most often the weight. Two counts fail section 5's rule today: Team shows three primaries (TEAM-1), and no page shows the app bar's one filled count (BAR-9).

## The kit, on every page (B2)

These lines hold on every page; each page's list below leaves them out.

- **KIT-1 (T)** A button's text: 14, 700 → 13, 500 (at 390: 14, 700 → 15, 500). Its side padding: 14 → 12. This covers Filter, New ticket, Move, Approve, Send, Answer in a batch, Invite a person, Deny, Change kind… and the rest.
- **KIT-2 (T)** A field's text (input, select, search): 15 → 13 at 1280. Search's left padding 34 → 30, with a right padding of 34 the mock-up does not set. A select's padding: `0 36 0 12` → `4 32 4 10`.
- **KIT-3 (T)** A page's title: 800 → 600 at 22 / 28. Team's title is 28 / 34 at 800 in `team.html`'s `.phead` (24 / 30 at 390), and a decision's question on its page is 24 / 30 at 850 (`.d-head h1`; 22 / 28 at 390). The app sets 22 / 28 at 600 on all of them, and on Decide's phone title, which the mock-up sets at 24 / 30, 800 (PHONE-2).
- **KIT-4 (T)** The other type roles section 3 lists are not yet the app's. For example, a field's label 13 at 700, an eyebrow 13 / 18 at 750, a chip 14 at 650, a tab 14 at 700, a count 12 at 800, a key in mono 12 at 500, and a badge 12 at 700. The app sets 500 or 600 for most of them, and 11 to 13 pixels.
- **KIT-5 (D)** A panel is flat in the app; the mock-up gives every panel `--elev-1` (the summary, Decisions, At a glance, Details, the queue's rows, Team's panels and table, a decision's card, the account page's sections).
- **KIT-6 (D)** A chip is a pill (`--radius-pill`, 999) on `--accent-bg` with `--accent-strong` text when chosen; the app's is radius 10 with `--text`.
- **KIT-7 (C, D)** A count inside a page is tinted (`--accent-bg` and `--accent-strong` when it waits on the viewer, `--surface-3` and `--text-muted` otherwise), a pill at 12 / 12, 800. The app fills Decide's tab counts and Team's Waiting for you count in `--accent-fill`, and draws a column's count as plain text in `--text-faint`.
- **KIT-8 (G)** The page frame: `.page.narrow` is at most 1,240 pixels with padding `24 32 96 32` (Decide and a decision's page at 1,000, Team at 1,180, the account page at 960). The board's `.page` has padding `20 24 48 24`. The app's `main` has no padding, and each page centres its own column. At 1280 the content starts at 192 and is 896 wide on Decide and a decision's page, against 172 and 936 in the mock-up. On Team it starts at 92 and is 1,096 wide, against 82 and 1,116. The ticket's and the account page's start where the mock-up's do, but the account page's form column is 896 wide, not 624. At 390 the board's and Team's gutters are 12 in the app and 16 in the mock-up.
- **KIT-9 (S)** The app has a "Skip to content" link before the bar, which no mock-up draws. **Proposed departure:** it stays (WCAG 2.4.1), for the coordinator to accept.
- **KIT-10 (T, D)** A dialog's title: 19 / 26 at 850 in `.dialog-head h2`; the app's is 17 / 24 (`--text-lg`). A dialog is 460 wide on `--radius-lg` (16) and `--elev-3`, and rises from the foot on a phone (the overview's "The Approve confirmation"); the app's is 480 wide on `--radius` (12).
- **KIT-11 (S, D)** Check boxes are native in the app: the board's Filter, New ticket's labels and assignees, the request card's permissions, Assign. The blend draws each box (`.check`: `--border-strong` edge, checked in `--accent-fill` with the accent's ring). Filter's rows are 32 high in the mock-up and about 40 in the app.
- **KIT-12 (S)** People are circles in `--person-bg` and `--person-fg`, and agents squircles in the `--agent-*` tokens with the bot badge. The app draws every face in `--surface-2` grey. Faces are 20 on cards, 28 on Team's rows and 32 in its Waiting for you.

## The app bar and its menus (B2)

From `board.html`, `ticket.html` and every page's bar; the menus from `account.html` and the overview's Components.

- **BAR-1 (C)** The bar's ground: `--appbar-bg` (see-through, with the blur) → `--surface`. Its side padding: 20 → 16.
- **BAR-2 (T, G)** The brand: "Baton" at 16, 850, with the brand's square in a 44-pixel box at 20,6 → 15, 600 at 16,17.
- **BAR-3 (T, D, G)** The switcher: 14, 750, 36 high, padding `0 8 0 6`, no border → 13, 600, 32 high, padding `0 10 0 5`, a transparent border.
- **BAR-4 (T, G)** The nav items: 14, 700, 34 high, padding 12, radius 9 → 13, 500, 30 high, padding 10, radius 10. The nav is 488 wide at 268 in the mock-up; the app's runs 1,006 wide.
- **BAR-5 (C, D)** The page you are on: `--surface-2` with `--elev-1` → `--surface-3`, flat.
- **BAR-6 (T, G)** Decide's count: 12 / 12 at 800 → 11 / 11 at 600, and 20 wide → 26 wide.
- **BAR-7 (S, T, C)** The account button: the account's face (a person's circle in `--person-bg`) and the handle at 14, 700 in `--text`, 36 high, padding `0 8 0 4` → a small grey face, the handle at 13, 500 in `--text-muted`, 30 high.
- **BAR-8 (G)** Help: a 36-pixel square → 30.
- **BAR-9 (P)** The app bar's Decide count is the screen's one filled count, as `.count.on`. The app's count carries no filled tone the primaries script can find, so every capture counts 0 filled where the mock-up counts 1. It is the kit's `Count` with `tone="filled"` (section 9), not yet used.
- **BAR-10 (S)** Decide's link is named "Decide 2" in the mock-up and "Decide, 2" in the app (a hidden comma, so a screen reader pauses). **Proposed departure:** the comma stays.
- **BAR-11 (S)** The account menu holds Your account, Personal tokens and Sign out, as the mock-up does. Your account also carries a second line in the overview, "Settings: themes, shortcuts, name and password", which the app lacks.
- **BAR-12 (S)** Menu on a phone holds Board, Team, Config, a rule, Grants and Server admin, a rule, then Your account, Personal tokens and Sign out, as the overview's "Menu, open on a phone" does, and the app's does too. Only Your account's second line is missing (BAR-11).
- **BAR-13 (S)** The overview draws Menu open below 1,100 pixels on a desktop, with Keyboard shortcuts and its `?`. This inventory captured 1280 and 390 only, so the fixer captures it at 1024.
- **BAR-14 (S)** The switcher is a button that opens a list in the mock-up (`aria-haspopup="listbox"`), and a select-only combobox in the app, both named "Switch workspace: PA · Project A". **Proposed departure:** the app's combobox stays, the ARIA pattern R121b's accessible listbox is built to. Its list: "All workspaces", then each workspace's tile and name, in a column of tiles as wide as the widest key; the mock-up's options read "PA Project A (PA)", the app's "Project A (PA)". Each row is 36 pixels with a mouse and 44 on touch.

## The board (B3, fixer 1)

From `board.html`, at 1280 and 390.

- **BOARD-1 (S)** Each column is one region holding its head, its "+" or "…", its cards and its foot, named in words: "backlog, 4 tickets", "in-progress, 3 tickets, full at its limit of 3", "awaiting-approval, 1 ticket, 1 waits for your approval", "wont-fix, no tickets". The app draws every column's head first, in one row, then a region per column named "backlog 5" or "in-progress 3/3 · full".
- **BOARD-2 (S)** A column's heading is the state's name alone, "backlog". The app's heading reads "category backlog backlog 5": the shape's label, the name and the count.
- **BOARD-3 (S)** New ticket is a link to the new-ticket page, its name "New ticket C" with the key hint → a button named "New ticket". The same at 390.
- **BOARD-4 (D, G)** A column is a rounded well: radius 16 on every corner, `--elev-1`, its head inside it (padding `0 2 0 8`, 42 high), and the well ends with its content. The app's head is a separate box (radius `12 12 0 0`, 38 high, at -38 above the body), the body has radius `0 0 12 12`, it is flat, and every column runs the board's full height.
- **BOARD-5 (S, T)** The column's name is its own element at 14 / 20, 850 → 13 / 22, 600.
- **BOARD-6 (C, D, T)** The column's count is a tinted pill (KIT-7) → plain 13 / 22 text in `--text-faint`.
- **BOARD-7 (S)** A full column's badge ("3/3 · full") and the approvals waiting there ("1 to approve") each sit on a line under the head (`.col-note`), so the state's name stays whole. The app puts both in the head, where "awaiting-approval" is cut to "awaitin…".
- **BOARD-8 (T, C)** "+" on a column's head: 700 in `--text-muted` → 500 in `--text-faint`, padding 10 → 0. "+ New ticket" under the first column: 14, 700 in `--text-muted`, 36 high → 13, 500 in `--text-faint`, 32 high.
- **BOARD-9 (G, T)** A card: padding `12 12 11 14` → `10 12 10 12`. Its title is 15 / 21 at 700 (`.card-title`) → 15 / 22 at 500, so a two-line title is 42 high, not 44.
- **BOARD-10 (S, T)** A card's top line: the key in mono at 12, 500, then the type in words at 700 with no dot between (`PA-21 chore`) → the key at 11.04 / 16, 400, then " · feature" in `--text-muted`.
- **BOARD-11 (D, C, T)** A card's label: a small square, then its name (`.lab`), at 12, 700 on `--surface-2`, no border → an outlined chip with no square, at 12 / 18, 500.
- **BOARD-12 (T)** A card's assignee: the face, then the handle at 13 / 20, 650 → 12 / 22, 500.
- **BOARD-13 (C, D)** A held card's edge is `--held-edge` all round → `--border`, with an accent stroke on its left. Its "Waiting on a decision" is a pill at 12, 700 in `--accent-strong` on `--accent-bg`, radius 999; the app draws it at 500.
- **BOARD-14 (S)** The order of the cards in a column is the mock-up's data, not a line.
- **BOARD-15 (S, D), at 390** The state tabs: the mock-up's are pills on a soft track (the chosen one lifted, `--surface`, radius 10), and "3/3 · full" is a badge. The app's are underlined tabs, and the tab's name reads "in-progress 3/3 full".
- **BOARD-16 (S), at 390** Each card's Move button comes before its title link in the mock-up (`.card-move` in the top row); the app's comes after the link.
- **BOARD-17 (P), at 390** "+ New ticket" under the first column is 32 high on a phone; R121c wants 44 on touch, and the mock-up draws 44.
- **BOARD-18 (G), at 390** The toolbar: the search 130 wide and Lanes 164 wide in the mock-up, against 210 and 96 in the app; the page's gutter is 16, not 12 (KIT-8).

## The board's states (B3, fixer 1)

From `board-states.html`. The inventory captured Filter open with two filters on, the narrowed toolbar, lanes by assignee, and done's cards hidden, at 1280, and the first three at 390.

- **STATES-1 (S, D)** Filter's popover: legends at 13, 800 in `--text-muted`; drawn check boxes (KIT-11) in rows 32 high; and a foot under a hairline saying "2 filters on" with "Clear the filter". The app's popover has native boxes in 40-pixel rows, no foot, and scrolls inside its own box at 800 pixels.
- **STATES-2 (S)** The narrowed toolbar: "2 updates" as a quiet button beside Live, then "4 of 16 cards match" and Clear as an underlined link. The app has the count and Clear in `--accent`, not underlined. "2 updates" was not captured: no updates arrived while the page was open.
- **STATES-3 (S, D)** In lanes, the column heads are a row of separate boxes (radius 12, `--border`, no well). Each lane's name names its kind, "impl-1 (agent)", with "3 cards", and its cells are small wells, 62 high when empty. The app keeps the board's tall wells in every lane and draws a hairline under the lane's name, which says only "impl-1".
- **STATES-4 (S)** In lanes or a narrowed board, an empty cell has no words. The app draws "+ New ticket" in the first column of every lane, and on a narrowed board.
- **STATES-5 (C, D)** A column over its limit: a danger badge "5/4 · over" under the head (`.col-note`, BOARD-7). The app draws "2/1 · over" in the head.
- **STATES-6 (S)** Hidden cards: the overview draws "3 cards hidden" and Show in the column. The app's line matches in words; its Show is a link button, 32 high with a mouse (R129).
- **STATES-7 (S)** Not captured: a ten-character key and a 40-character handle, which `board-states.html` draws in its CHECKOUTV2 workspace. The fixer's own capture adds them.

## The peek (B3, fixer 1)

From `board-peek.html`, at 1280 and 390.

- **PEEK-1 (D, C, G)** The panel: 480 wide (`--peek-w`), radius `16 0 0 16` on the left, on `--bg`, at `--elev-3` → 500 wide, square, on `--surface`.
- **PEEK-2 (S, D)** Inside it, the summary, Decisions, Open findings, Latest activity and the composer are each a panel (KIT-5, radius 12, `--border`, `--surface`). The app's are flat sections on the panel's ground.
- **PEEK-3 (T)** The title: 19 / 25 at 850 → 17 / 24 at 600. The key above it is mono at 12, 500 → Nunito Sans at 13.
- **PEEK-4 (S)** The ticket narrows inside the peek. The summary's rows put each label above its text (the container query section 4.1 names), and the facts take two lines. The app keeps the page's two columns, label at the left, at the panel's width.
- **PEEK-5 (S)** The structure inside the dialog: the mock-up names it by the title alone ("Gift card codes in the order email"), and its key is a link. The app's dialog and heading are named "PA-6 Gift card codes in the order email".
- **PEEK-6 (T)** "All 6 entries on the ticket's page" at 14 → 13. **(P)** At 390 the link is 18 high; R121c wants 44 on touch and 32 with a mouse.

## The ticket (B3, fixer 2)

From `ticket.html`, at 1280 and 390.

- **TICKET-1 (S)** The heading is the title alone; the app's reads "PA-6 Gift card codes in the order email". The key stays in the crumbs.
- **TICKET-2 (T)** The title: 28 / 34 at 850 → 28 / 30 at 600 (22 / 28 at 850 on a phone → 600).
- **TICKET-3 (T)** The crumbs: 13 at 700 → 400.
- **TICKET-4 (S)** The header's buttons: "Edit E" and "Move M", their key hints in their names → "Edit summary" and "Move".
- **TICKET-5 (S, D, C)** The facts: the state as a pill (radius 999, `--surface-2`, `--elev-1`, 13 at 750) → radius 10, `--border`, `--surface`, 13 at 500. The facts' line is 14 → 13. The mock-up draws no hairline under the facts; the app does.
- **TICKET-6 (G)** The approval call: padding 14 → 12.
- **TICKET-7 (D, G)** The summary panel: `--elev-1`; each row padded 14 above and below its text, with a hairline between rows; the label (`.eyebrow`) at 13 / 18, 750. The app's rows are padded 12 to 13, and their labels are 12, 500. The foot ("Summary by …") is 13 / 22 in `--text-muted` with no rule → 12 / 16 in `--text-faint` under a hairline.
- **TICKET-8 (D, T)** The side column: Decisions, At a glance and Details at `--elev-1` (KIT-5). The panel's head is 48 high with its title at 15, 800 → the title at 13, 600. At a glance's rows: 44 high at 14, 650 → 36 at 13, 400.
- **TICKET-9 (S)** At a glance's rows are links in the mock-up ("Findings 1 open") and buttons in the app. Each takes the reader to the entries; the fixer keeps the app's behaviour and gives it the mock-up's role, or lists the departure.
- **TICKET-10 (S)** Decisions' "Ask" is a button in the mock-up, a link named "Ask for a decision" in the app. Details' "Edit" is "Edit details" in the app.
- **TICKET-11 (S)** The activity's chips are buttons, "All 6", "Notes 1" and so on → a radio group named "Show" of radios named "All: 8". A chip is a pill at 14, 650, 32 high (44 on a phone), with `--accent-strong` text when chosen (KIT-6).
- **TICKET-12 (T)** A timeline entry's kind ("Question", "Finding F1") is 13 at 800 → 500. The entry's card is `.entry .ecard` in the mock-up; this inventory read the whole row (`.entry`), so the fixer's anchor list reads the card on both sides.
- **TICKET-13 (S)** Each entry's "…" is named for the entry and its time ("More for the question of 10:12") → for its kind ("More for question to lead").
- **TICKET-14 (S, D)** The composer at rest is a panel (radius 12, `--border`, `--elev-1`); the app's has no box of its own. In use, the mock-up draws Write and Preview with the editor's toolbar, the entry type, the addressee ("to") and Ask, then "Confidence and evidence (optional)". The app's composer at rest has Text, Type and Post, and the inventory did not capture it in use.
- **TICKET-15 (S)** History is a button, "History · 5 changes", under the activity. The app's is a group with the same words, which the snapshot does not list as a button.
- **TICKET-16 (S), at 390** The order on a phone: the summary, then Activity, then Decisions, At a glance and Details. The app puts Decisions and At a glance before the activity.
- **TICKET-17 (S, G), at 390** The header's actions: in the mock-up they are one row under the facts, 358 wide, across the screen. The app's Move is a 114-wide button at the right.
- **TICKET-18 (S)** Details: the mock-up draws Labels, Workspace, Created and Last change. The app's Details also shows the workflow's fields (Head revision, Verification as a table) and a line naming the fields not yet set. **Kept as built** (the owner's report F3): they are the ticket's real fields, which the mock-up's invented ticket does not have; the fixer gives them the panel's type roles.

## Decide, on a desktop (B3, fixer 3)

From `decide.html`, at 1280.

- **DECIDE-1 (S)** The tabs' list is named "Decide" → "Queues".
- **DECIDE-2 (D, C)** The tabs sit on a soft track: `--surface-2`, radius 12, padding 3. The chosen tab is lifted (`--surface`, radius 9, `--elev-1`) at 14, 700. The app's tabs are underlined at 13, 500.
- **DECIDE-3 (C)** A tab's count is tinted (KIT-7) → filled in `--accent-fill`.
- **DECIDE-4 (S)** The explanation under the tabs starts with the info icon, at 14 / 20 → 13 / 22 with no icon.
- **DECIDE-5 (S)** The search is named "Search what was decided, and why" and stands alone in the toolbar. The app's is "Search decisions", inside a search landmark.
- **DECIDE-6 (D, S)** The queue: each row is its own card (radius 12, `--border`, `--elev-1`, padding `14 16`). The app's queue is one panel of rows split by hairlines.
- **DECIDE-7 (T)** A row's question: 16 / 22 at 800 → 15 / 22 at 400. What waiting costs ("blocks PA-12 · escalates Fri 17:00") is 14 / 20 at 750 → 13 at 400. The rest of the meta line ("PA · scope · asked by impl-1, 12 min ago") is its own element at 14 / 20 in the mock-up (`.qrow-meta`); the anchor found no such element in the app's row.
- **DECIDE-8 (G)** The frame: the mock-up's column starts at 172 and is 936 wide; the app's at 192 and 896 (KIT-8).

## A decision's page (B3, fixer 3)

From `decision.html`, at 1280 and 390, with a choice made, and the page once sent.

- **DECISION-1 (T)** The question: 24 / 30 at 850 → 22 / 28 at 600 (KIT-3).
- **DECISION-2 (D)** The card: radius 16 at the top only, at `--elev-1`, with the Send bar docked to its foot (`.sendbar.docked`: radius `0 0 16 16`, `--border`, sticky at the foot). The app's card is radius 12 all round, and its bar has no edge.
- **DECISION-3 (T, D)** An option's key mark: mono at 12 / 16, 600, a pill padded 7, at `--elev-1` → Nunito Sans at 11, a 22-pixel circle with a `--border-strong` edge. A key of up to 8 characters sits on one line (F1).
- **DECISION-4 (T, D)** An option: its label at 15 / 22, 800 → 600. Its explanation and trade-off at 14 / 20 → 13 / 18. The option's edge is `--border-strong`, radius 12 → `--border`, radius 10. Its padding is `12 14 12 12` → 12.
- **DECISION-5 (S)** The chosen option shows the app's key hint ("2") at its right; the mock-up draws none.
- **DECISION-6 (S, G)** The three other ways (Change…, Other…, Delegate…) share the card's width in equal thirds. The app sizes them to their words, at the left.
- **DECISION-7 (S, T)** The comment's field is named "Comment (optional)" with its hint, "Optional; kept exactly as you write it.", as its description. Its text is 15, its box 88 high. The app's is 13 and 62 high, with no hint.
- **DECISION-8 (S, T)** "Why this is asked" is a region named so, whose heading is level 3, at 15 / 22, 800, under a hairline. The app's region is named "Why this is asked: PA-D3" and its heading is level 2, with no rule. Its evidence line ("Evidence · Pull request · git.example.com › …/pulls/48 ↗") is R127's #9 (R127-3).
- **DECISION-8a (S)** An option's radio is named by its label first ("One per order: the customer picks …"); the app's names begin with the key ("ONEORDER One per order …").
- **DECISION-9 (S, T)** The facts: "Facts" is a heading, and its rows are at 14 / 20. The app's rows are at 13 / 22, inside a region named "Facts" with a hairline above.
- **DECISION-10 (T)** The Change kind… and Withdraw… buttons: KIT-1. Withdraw… takes the danger tone, as built.
- **DECISION-11 (S)** Once sent, the card gives way to one line saying what was done ("Sent · ONEORDER: …" and "PA-12 no longer waits on this →"), then Next as the view's one primary. Under the card come "Answers", with the answer as given, and "Facts", each a level-3 heading. "Ask again (replaces this)…" is a link at the page's head. The fixer compares the app's sent state with this half of the mock-up, which the 1280 capture reads only as a whole page.
- **DECISION-12 (S), at 390** On a phone, the mock-up's card keeps its context open under the options, headed "Why this is asked", with Show all. The app's phone card heads that part "Details" (R99, R127's #1).

## R127's pieces on a decision's card (B3, fixer 3)

From `decision-visuals.html`'s view "The edges the look step tests" (section 4.1 calls it view 4; the page numbers it 5), and the edges screen of `decision-visuals-phone.html` (its sixth frame). Only the pieces tagged "Look step" are this step's.

- **R127-1 (S)** A link in the context shows the host parsed from its address, then where it opens: "127.0.0.1:8765 only on the computer that runs it", "192.168.1.20:5173 only on its local network", or the host alone. Its accessible name says so and that it opens in a new tab: "… (on 127.0.0.1:8765, only on the computer that runs it; opens in a new tab)". The app's links are named by their words alone ("the mock-up", "staging", "the checkout spec"), with no host and nothing about where they open.
- **R127-2 (S)** An address with a name before its host (`127.0.0.1:8765@other.example`) shows the parsed host. The app shows no host.
- **R127-3 (S)** Evidence shows its kind, its host and the end of its path in mono: "Branch · git.example.com › …/gift-card-layouts ↗", named "(opens in a new tab)". The app shows the raw address, "branch: https://git.example.com/shop/web/tree/gift-card-layouts".
- **R127-4 (S)** A trade-off shows whole at every width. The app clamps `.tradeOff` to two lines (`-webkit-line-clamp: 2` in `Decide.module.css`). At 1280 the world's long trade-off fits in two lines, so the cut shows at 390.
- **R127-5 (S)** A label wraps to two lines, then "…"; the host is never cut.
- **R127-6 (S)** No link sits inside an option's click area. The app has none there today, and the fixer's test keeps it so.

## Decide on a phone (B3, fixer 3)

From `decision-phone.html`'s six frames, against the app at 390.

- **PHONE-1 (S, T, C)** The bar: Decide is a lifted pill (`--surface-2`, `--elev-1`) at 15, 800 with its count → plain at 15, 400. Menu's word is 700 → 500. The bar's padding: `8 8 0 10` → `0 12`.
- **PHONE-2 (T)** The title "Decide": 24 / 30 at 800 → 22 / 28 at 600.
- **PHONE-3 (D)** The tabs: the soft track and lifted tab of DECIDE-2, 50 high with 44-pixel tabs. The app's are underlined, 44 high.
- **PHONE-4 (T)** The explanation: 14 / 20 → 12 / 18, and the mock-up's runs to three lines at 390.
- **PHONE-5 (D, G)** The open card: radius 16 at `--elev-1`, padding `16 16 8 16` → radius 12, flat, padding 12. An option: padding `12 14 12 12` → 8.
- **PHONE-6 (S)** A choice sending: the Send bar docks to the screen's foot, 390 wide, with its progress rule and the choice on a second line, and Send now is the one primary. The app's bar follows the card, above the tab's other rows.
- **PHONE-7 (S)** The card sent: Next as the one primary names the next tab's work ("Next: 1 to ratify, PA-D3 →"). The app's Next names the next decision in the same tab ("Next: PA-D3 · Should discount codes…"), as built (`afterSent`). The words follow the world's data, so the fixer checks both cases.
- **PHONE-8 (S)** The Approve tab: the first request is open as its card under the tabs, as the Answer tab's first decision is. The card holds the code, where it comes from, what it asks for, the warnings box (`.warnbox`) with a drawn tick each, the permissions, what a powerful one gives, and the Send bar docked at the foot. The app's Approve tab lists the requests as rows, adds "Type a code from a device" and "Approve in a batch", and opens `/approve/:id` on a tap.
- **PHONE-9 (S)** Under the open card, the mock-up has the search and one "Filters" button, folded. The app lists the tab's other decisions as rows, then the search and "Answer in a batch", which the mock-up does not draw on a phone.
- **PHONE-10 (S)** The tabs' list is named "Decide" → "Queues" (DECIDE-1). The comment's hint is its description (DECISION-7).
- **PHONE-11 (S)** Ratify: its card's answer to ratify is a region in the app ("The answer to ratify"), and the mock-up's is not. Its "Details" is a button in the mock-up and a heading in the app.
- **PHONE-12 (S)** An empty tab (the fifth frame) names where the work is ("1 decision waits for your answer →"). The inventory did not capture an empty tab at 390, since every tab held something; the fixer's capture adds it.
- **PHONE-13 (S)** Decided: each row a link, as built, with its state.

## Team (B3, fixer 4)

From `team.html`, at 1280 and 390, with impl-1's row open.

- **TEAM-1 (P)** "Review and approve" is a default button, so Invite a person is the page's one primary (section 4.1). The app fills both Review and approve buttons: three primaries at both sizes.
- **TEAM-2 (S)** Deny and "Review and approve" are named by their words in the mock-up. The app's names add their subject ("Review and approve: impl-4 (a new agent) asks to connect from box-c"). **Proposed departure:** the app's names stay, because each says which request it acts on (WCAG 2.4.6). Both draw Review and approve as a link.
- **TEAM-3 (S, C)** Waiting for you is a region whose heading names it alone, with its count tinted (KIT-7). The app's heading reads "Waiting for you, 3", and its count is filled.
- **TEAM-4 (S)** The invitation not yet accepted sits among the rows of Waiting for you in the app, with Reissue link. `team.html` draws two requests and no invitation, so this is the world's data, not a line, unless the fixer finds the mock-up's row form differs.
- **TEAM-5 (S, D)** The chips (Everyone, People, Agents, Pending) are buttons, pills at 14, 650, 32 high → a radio group named "Show" of radios named "Everyone: 11", radius 10, 13 at 500, 28 high.
- **TEAM-6 (S)** The search is named "Search by handle or host" → "Search people and agents".
- **TEAM-7 (T, D)** The table: a panel at `--elev-1` (KIT-5); its head row on `--surface-2` at 13, 750 in `--text-muted`, 42 high; its rows 56 high, their cells padded `8 12 8 16`. The app's is the kit's `Table`: its head at 12, 500 in `--text-muted` on `--surface-2`, its cells padded `8 12`.
- **TEAM-8 (S)** Each row's chevron is a button named "Open design" or, when open, "Close impl-1". The app's is named "design: details" and "impl-1: details and connections", with its open state in `aria-expanded`.
- **TEAM-9 (T)** A row's name: 15 / 21 at 800 → 15 / 22 at 600.
- **TEAM-10 (D, T, C)** A workspace chip: 26 high, radius 8, at 13, 700 on `--surface-2` with an inset ring and `--elev-1` → 22 high, radius 10, 12 at 500, with a `--border` edge and no ground.
- **TEAM-11 (S)** The open row's sub-heads ("Connections · each place it runs…", "Workspaces · its role in each…") are bold words with a note in the mock-up. The app makes them level-2 headings. A connection's live sessions head ("1 live session") is a level-3 heading in the mock-up.
- **TEAM-12 (S)** The open row's buttons are named by their words: "Add a connection", "Edit permissions", "Disconnect", "Edit", "Remove". The app's names add their subject ("Add a connection for impl-1", "Edit permissions of box-a"). **Proposed departure:** the app's names stay, because they say which row or connection each acts on (WCAG 2.4.6).
- **TEAM-13 (D)** A connection card at `--elev-1` (KIT-5); its Details open adds "Works from", "Token expires" and its live sessions, each with Revoke session.
- **TEAM-14 (T)** The title "Team" at 28 / 34, 800 (KIT-3).
- **TEAM-15 (G), at 390** The search and Sort each take the full width on their own rows (358 wide); the app puts them side by side at 207 and 147. The chips wrap to two rows of pills in the mock-up.

## The account page (B2)

From `account.html`, at 1280 and 390. B2 builds the page's new sections at the contract's next stage, so most of these lines are that work.

- **ME-1 (S)** Appearance, first: one region holding the Theme group (Dark, Light) and the Palette group (Slate, Graphite), each a radio group of cards with a scoped preview. The app has one "Theme" section with two radios and one swatch.
- **ME-2 (S)** Keyboard: one switch, "Single-key shortcuts". The app has none.
- **ME-3 (S)** Each section is a region named by its heading (Appearance, Keyboard, Display name, Password, Connections you answer for). The app's are headings in plain sections.
- **ME-4 (S)** Connections you answer for, in three groups, each a region with its count: "Waiting for you to confirm", "Not enrolled yet" and "Confirmed". The app shows the groups the world fills ("Confirmed 2"), and R129's BAT-18 defect (a revoked connection under Confirmed) is this page's to fix, with its spec.
- **ME-5 (D)** A section is a panel (radius 12, `--border`, `--elev-1`); its head is 17 / 24 at 750 → flat sections and heads at 600.
- **ME-6 (T)** A field's text: 15 → 13 (KIT-2).
- **ME-7 (S)** The page's other states, as `account.html` draws them: a change sending, its toasts in their three tones, and the shortcuts help with single-key shortcuts off.

## Components and empty states (B2 and each page's fixer)

From `index.html`'s Components and Empty states, read against the captures above.

- **COMP-1 (S, T)** An empty board: the overview's empty state, left-aligned on its dashed ground, its first line strong at 15 / 22, 800. The app centres both lines.
- **COMP-2 (S)** A column with no tickets: "No tickets", as the app draws it. In lanes or a narrowed board an empty cell has no words (STATES-4).
- **COMP-3 (T, D)** The Approve confirmation: KIT-10. Its one primary repeats the call's word, as the app's does.
- **COMP-4 (C)** Counts: KIT-7. Buttons: KIT-1. Chips: KIT-6. Check boxes: KIT-11.
- **COMP-5 (S)** The shortcuts help, the toasts and the switch are drawn in `account.html`. The rendered markdown sample is drawn in the overview's Components, both in a decision's context and in a ticket's text. The inventory captured none of them, so each fixer captures its own: the ticket fixer the description, the Decide fixer the context, B2 the help and toasts.

## What the inventory did not capture

Each fixer's own capture adds these, against the same mock-ups:
- the desktop Menu below 1,100 pixels (BAR-13);
- updates waiting, a ten-character key and a 40-character handle (STATES-2, STATES-7);
- the composer in use, and the activity's Filter open (TICKET-14);
- an empty Decide tab on a phone (PHONE-12);
- the rendered markdown samples, the toasts and the shortcuts help (COMP-5);
- the 1440 × 900 captures for section 4.1's pages, which section 5 asks of each fixer and of the confirmation.
