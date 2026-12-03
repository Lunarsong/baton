# Hotfix batch 37a: Check shows one line per agent and situation

BAT-181, ruling R403 (the owner's answer to BAT-D95: B, built on A). Product-wide: a person's Check on every operator's server. The design lane's pictures (check-noise, options A and B) are the layout spec.

## Premise (at b2465cec)

- A ticket an agent handed off and nobody picked up, and that is also stale, made two Check rows: the hand-off's (`internal/ticket/behind.go`, Check) and the stale one (`internal/claim/needs.go`), each with its own id, so acknowledging the first left the second.
- Check's rows had no group: five hand-offs by one agent were five rows (ten with their stale rows), each counted.
- Check's marker was one cursor, the last acknowledged row's time and id (`internal/needs/marker.go`, setMarker): it could acknowledge everything up to a row, never one row alone. Questions already kept a marker per object (scope question).
- The words said "nobody holds it"; R403 asks for "nobody is working on it" wherever Check says it.
- An agent's own Check (`ticket.BehindRows`) and its digest are separate reads from a person's Check, so the agents' side stays as it is.

## The change

Stage A, one row per ticket:

- A Not moved or stale row carries what Check folds and groups it by on the server (`CheckRow.Of`: ticket, agent and situation, never sent).
- needs.get folds a ticket's stale row into its Not moved row before the marker (`foldStale`), as `stale_at`, so an acknowledged hand-off can't bring the stale row back. A stale ticket that wasn't handed off keeps its own row.
- The words: a stale or stranded row says "nobody is working on it"; a Not moved row that is stale too says both reasons, "Not moved, and nothing has changed since: nobody is working on it", and "you can pick it up, move it or reassign it, on PA-1".

Stage B, one line per agent and situation:

- In a person's Check, the Not moved and stale rows of one agent and situation (the Not moved reason, or stale) in one workspace, two or more, are one line (`internal/needs/group.go`): `group` (its id, `g<workspace>.<situation>.<agent>`, which holds no name anyone chose), `count`, `tickets` (their keys, as many as fit), and the words, "impl-1 handed off 5 tickets that nobody picked up". The line takes its newest row's id and time, so Acknowledge these n passes all of them. A situation with one ticket reads as its row. The counts count lines.
- `needs.get?section=check&group=<g>` lists a line's tickets, in Check's order, each with its title and state; the counts stay the lines'.
- `read_marker.set` takes `group` with scope check: the group's own marker, by its line's time and id (`read_marker`'s object), which leaves Check's cursor and the other lines. A ticket of the group that falls due after it comes back, as its own row or a new line.
- The web (`web/src/pages/needs/rows.tsx`, CheckGroupView): the line's title, why and where said of them all ("Not moved for a day; nobody is working on them · you can pick them up, move them or reassign them"); Show opens its tickets under it, as the board's Not moved list has them (key, title, state, why; each opens its ticket); its own Acknowledge. Show is the design's plain muted words with their caret, not an underlined link. A screen reader hears "Show the 5 tickets" and "Acknowledge the 5 tickets", each described by the line's words, so two lines of as many tickets say whose they are. On a phone Show and Acknowledge sit under the words.
- An agent's own needs.get Check and its digest are unchanged: a row per ticket, with the move it needs.

Words for the situations the design did not draw (stale, worked on, held, items): "3 tickets have not changed in 1 day · assigned to docs-1, and nobody is working on them · you can ask docs-1 or pick them up"; "impl-1 worked on 2 tickets but hasn't moved them · Not moved for a day · you can move them on".

## Commits

- 817e0701 R403 A: one row per ticket; "nobody is working on it".
- 014f0257 R403 A: the API's stale and stranded state says nobody is working on it.
- 1b8d0ba1 R403 B: one line per agent and situation, with Show and its own Acknowledge.
- 4ea79dc7 The group pattern in api.Patterns; a group ticket's state in words ("In progress"); this record.
- Review 37a: Show drawn as the design's muted words; Show and Acknowledge described by the line's words; TestCheckGroup leaves docs-1's ticket before the hand-offs, so acknowledging the line alone is told apart from moving Check's cursor; this record's follow-ups.

## Checks

Stage A: see the lane's record (vet, gen-api and drift; needs, claim, api and ticket on both engines; guard-check of needs and claim; typecheck, full Vitest, build, web guard-check; Playwright 210, 100, 53, 58, 123, 105 and 162: 23 passed, 4 skipped). Red: TestCheckOneRowPerTicket on b2465cec, two rows and no stale_at.

Stage B:

- go vet of needs, claim, api, app and namescan: clean. gen-api and the drift check: no drift, a row for each of 181 operations.
- On both engines (scripts/with-postgres.sh): internal/needs, internal/claim, internal/app and tools/namescan whole, pass; internal/api whole, pass once its pattern list holds the group's (TestPatternsMatchTags).
- Guard-check of needs and claim, both engines: 201 cases as expected; check_group and check_group_mark fail TestCheckGroup as expected.
- Typecheck: clean. Vitest, full: 176 files, 1,624 tests pass. Build (with check-bundle): built. Web guard-check: 205 cases as expected, ui_check_group_line among them; a first run stopped on markdown.test.ts's linear-time check at a load near 26, which nothing here touches.
- Playwright, desktop and phone: 210 (Show, a ticket opened, Acknowledge one line), pass on both; 100, 53, 58, 123, 105, 162, 47, 48 and 172: 32 passed, 4 skipped.
- Red runs: TestCheckGroup on b2465cec with B's tests and API fields: 6 lines, counted 6, where 2 are owed. TestNeedsGoldenSizes' 40-ticket line: 1,646 bytes against 360. Test 210's "2 lines" on stage A's build: A's own run of 210 counted 6.

Tests added: TestCheckGroup (the line, its count and keys, Show's tickets with titles and states, its place at its newest ticket, acknowledging it alone, a later hand-off coming back as its own row, the agent's own Check, an unknown or misplaced group), TestGroupLineFit (40 tickets at a workspace's sizes keep their words and five keys), the golden sizes' 40-ticket line at the write limits, CheckGroup.test.tsx (the line's words, Show, Acknowledge, the other situations' words) and test 210.

## Pictures

Lead's view (an admin of Project A; impl-1 and docs-1 are lead's agents), Graphite dark, at 1280 and on a 390 phone, in the coordinator's hotfix-75-work/shots (INDEX.md): today beside built, and the design's B beside built, closed and after Show.

## Fold

Review 37a's P-15 gap, its surviving key_agent mutant, and the line's Acknowledge and Show for a screen reader:

- Check's cursor passes a person's Check line by its newest ticket, all of the line at once (`lineEnds`, in checkRows), so Acknowledge these n on a first page leaves a line not shown whole, its older tickets too. read_marker.set with scope check and no group, for a person, marks each line its cursor passes: each group whose newest ticket is at or before the cursor gets its own marker at that ticket, forward only, in the same write. So a ticket joining an acknowledged line later comes back alone, as after the line's own Acknowledge. Guards check_group_cursor and check_cursor_marks_lines.
- TestCheckGroupCursor, from the review's probe: impl-1 and impl-2 hand off two tickets each in PA, and impl-1 two in PB, interleaved an hour apart: three lines, one per agent, situation and workspace. Acknowledging a first page of one line leaves the other two whole; impl-1's third hand-off in PA comes back alone.
- A line's Acknowledge moves the focus to the next line (its first link or button), else the line before, else the page's heading, and the page's status region says "Acknowledged: impl-1 handed off 5 tickets that nobody picked up."
- Check's rows are keyed by their group (`checkLineKey`), so a ticket joining an open line keeps it open, and the line reads its tickets again when its newest ticket or its count changes.

### Commits

- d59a8aae Check's cursor passes a line by its newest ticket and marks each line it passes; the test pins the line's key.
- eeb6d648 A line's Acknowledge moves the focus and says what it acknowledged; a line keyed by its group stays open, its tickets read again.
- This section.
- The fold's check: the status region clears, then says (useSaid), so two lines of the same words are each said (a5b93f95); a test that Acknowledge on an open middle line moves the focus to the next line, past the line's own tickets (7622d026); TestCheckGroupCursor pins the situation in a line's key, with impl-1's stale ticket in PB a row of its own (1cc0f507).

### Checks

- Red: TestCheckGroupCursor on 4a8889e5 (sqlite): after Acknowledge these 1, impl-2's line was PA-4 alone and impl-1's PB line PB-2 alone. With the cursor change and no marking: impl-1's third hand-off came back as a line of three, PA-1, PA-3 and PA-5. The review's key_agent mutant, and one that drops the workspace from the key, each make one line of four. CheckGroup.test.tsx's two new cases on the old rows.tsx: the focus stayed on the page's body, and an open line showed 5 tickets where 6 are owed.
- go vet of needs and api: clean. The drift check: no drift, a row for each of 181 operations.
- On both engines (scripts/with-postgres.sh): internal/needs whole, pass in 402 s with -timeout 45m (a first run stopped at go test's default 10 minutes, under another lane's suites); internal/api whole, pass.
- Guard-check of needs, both engines: 113 cases as expected, check_group_cursor and check_cursor_marks_lines failing TestCheckGroupCursor.
- Typecheck: clean. Vitest, full, two workers: 176 files, 1,626 tests pass. Build: built. Web guard-check: 205 cases as expected.
- Playwright, desktop and phone, two workers: 210 (now also the focus and the status line after a line's Acknowledge), 47, 48, 53, 58, 100, 105, 123, 162 and 172: 33 passed, 4 skipped. 210's two new checks were not run on the old build.

### Pictures

Nothing drawn changes: the focus moves and a hidden status region speaks. No picture is redrawn.

## Follow-ups

- A line sorts at its newest ticket's time, and Check's cursor hid each ticket by its own time, so Acknowledge these n could pass an older ticket of a line not yet shown, against P-15. Review 37a showed it; the fold closes it (see Fold).
- An open line's tickets sit in a list item of their own beside the line's, so a screen reader counts 3 items for 2 lines. Putting them in the line's item needs a wrapper item and CSS for the row's grid and borders, and an item with role none breaks axe's list rule: left for a fix lane.
- A group's marker is one row of read_marker for each person, workspace, situation and agent acknowledged, moved in place each time, so they stay as few as those; like a question's, none is pruned.
- Lines group within a workspace: one agent's hand-offs in two workspaces are two lines.
- A stale row's title says "in 1 day", the board badge's words, as R233 and guard ui_stale_span have it; the design drew "in a day". Saying "a day" in both places is the owner's call.

## Install

Installed with hotfix-batches 36b, 37a and 37b (candidate-37) as ee2c221a at 2026-11-13 08:01: the full check passed at 919d8780 and 64576057 (candidate-37 runs 2 to 2e: race tests on both engines, the API suite, fuzz, the guard check with 2,177 lines, 1,279 browser tests on SQLite and 1,274 on PostgreSQL, the screens, 21 demos, the soak on each engine and the names check). Run 1 found the pages' imports outside the fixed graph and page_link not pinned on the floor, both folded at 82b5de19 and 22a15c85. Three kinds of load failure each passed alone: a validation time bound, the upgrade test's instance lock, and three browser timeouts. e2e 210 aged its world with SQLite's client alone and was fixed at 64576057 to run on PostgreSQL too. Rehearsed on a copy of live data (migration 11600 applied, events unchanged, audit ok, ready) and installed with a stopped backup.
