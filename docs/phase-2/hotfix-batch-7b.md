# Hotfix batch 7b: Ask from anywhere, You asked, FYI replies, the quick-action button and @mentions

BAT-61, BAT-62 and BAT-67, as R214 and R216's D71 settle them, for every operator's Baton (R147). The design is `docs/design/blend/ask.md` with `ask-1.html` (Ask from anywhere, D68 B) and `ask-choices.html`.

## Premise note

How the code on `hotfix-batch-7b` at 3404f1a7 holds what each part changes.

### Part 1 stops here: an answered question has no Accept and no Withdraw

D66 B: an answer to your question shows in You asked, counted until you accept it, reply or withdraw. The brief: Accept uses `entry.set_state` as today.

- An answer from whom the question asks closes the question in the same command: `internal/entry/append.go:463` sets it `answered`, and `:524-536` moves it.
- `entry.set_state`'s moves for a question (answered, withdrawn, superseded) start from `open` only (`internal/entry/setstate.go:20-29`, `movesOf`). An answered question's one move is back to `open` (`:341-353`: "answered already; an answered question moves only back to open").
- So on the row D66 B describes, where the one asked answered and the asker has not acted, `entry.set_state` has no Accept and no Withdraw. Reply, an entry by the asker after the answer, is the one act the server can see.
- Today's Accept is `set_state` to `answered` naming an entry, on a question still `open` whose reply came as a note or from someone not asked (`replies-needs.html`, view 2; `web/src/lib/entries.ts:311-313`). That is You asked's open row, not its answered one.
- The design does not settle it: `ask-1.html` draws Accept closing PA-62 and moving it to done, which `ask.md` records as a plan gap (no move takes a question ticket from backlog to done).

Candidates for the coordinator, none chosen:
- **(a) An acknowledgment beside the entry's state.** A read marker scope per question (`internal/needs/marker.go` holds the scopes) stops the count; the entry stays `answered`. Withdraw is then not offered on an answered row.
- **(b) An answer no longer closes its question.** `set_state` to `answered` is then Accept. This rewrites `append.go:524-536`, D60 B's mark answered, and every reader that takes an answer as closing.
- **(c) A new terminal state,** `accepted`, from `answered`, the asker's alone. Every reader of `question_state` learns it: the API's enum, the web, the digest.

Also open: whether Withdraw belongs on an answered row at all, or that row offers Accept and Reply.

### What the other parts change

**Part 1, You asked.**
- needs.get's You asked is `decision.AskedOf` alone (`internal/needs/get.go:138-141`), shown under Decide (`:223-229`). It is never counted: `Total` leaves `Asked` out (`:186-191`; guard `needs_sections`, `:24-25`), and `NeedsCounts.Asked` and `NeedsSection.Asked` say so (`internal/api/needs.go:255-257`, `:271-273`).
- An actor's own open questions are read by `entry.Owed` with `OwedDirTo` (`internal/entry/needs.go:67-71`), from `openQuestions`, which reads `state = open` only (`:159-166`). Answered ones need a second read.
- Reply stops the count: the asker's entry on the ticket after the answer, the mirror of `latestSince` (`:220-241`).
- A counted part of You asked joins `Total`, so `NeedsCounts` gains a field and its doc strings change (gen-api, the API reference).

**Part 2, FYI replies.**
- FYI's rows are Check rows from decision, wait and item sources (`internal/needs/get.go:45-47`, `fyiSources`), read by `checkRows` (`:392`) from decision events (`internal/decision/needs.go:273`). None reads entries.
- A ticket records who created it (`internal/api/ticket.go:96`, `created_by`). Nothing in Needs me reads it.
- `CheckRow.Source`'s enum (`internal/api/needs.go:168`) gains a value. D71's 7 days are not `checkDays`' 30 (`get.go:49-50`).
- FYI shows ten rows (`api.NeedsFYIRows`, `internal/api/needs.go:37`; `get.go:239-245`), and its marker scope `fyi` exists (`marker.go:19-25`), so the design's Mark read has a home.

**Part 3, Ask from anywhere.**
- Ask… is on the ticket page alone (`web/src/pages/ticket/TicketHeader.tsx:87-88`). It opens the composer's dialog (`web/src/pages/ticket/Composer.tsx:319-321`), which can block the ticket with a question wait.
- No key asks: `web/src/lib/keys.ts:68` has `r` for Reply to the question, and nothing for `q`.

**Part 4, the quick-action button.** The app bar (`web/src/components/AppBar.tsx`) has no Ask today, so the button adds to every page and replaces nothing in the bar.

**Part 6, @mentions.** No code reads a mention: no server or web file names one. `baton wait --addressed-to-me` (`internal/cli/wait.go:184-187`, `:254`) reads the feed's `addressed_to=me`, which keeps tickets assigned to the caller and questions and decisions addressed to it or its role (`internal/api/feed.go:21-26`, `:81-86`). An entry's event is addressed to no one else.

### Plan

As the brief orders, server first, part by part, each committed with its tests, red first. Part 1 and part 5's You asked rows wait on the coordinator's ruling above.

### Verification standard

The brief's checks at each part: go build, vet and gofmt; the touched packages and `internal/app` on SQLite and PostgreSQL; gen-api and check-api-drift; namescan; the web's typecheck, Vitest, build and guard-check; the Playwright specs added or touched, desktop and phone. Captures in Slate light and Graphite dark at 1280 and 390, read beside the design's frames.

## The ruling

R241 settles the stop: Accept acknowledges and changes no state (option a). An answered question stays counted in You asked until the asker accepts (a read marker per question, its own scope), replies (an entry by the asker on the ticket after the answer) or reopens (`set_state` back to open). Withdraw leaves the answered row; Reopen takes its place. A question ticket Ask makes carries the label `question`, and Accept closes it when it may. Replies go to FYI drawn as ask-choices question 2 C's row; the question ticket is assigned only to a member; FYI's reply rows have Open and Mark read with their own 7 days; the quick-action button replaces Ask at Needs me's head on a phone too.

## Part 1: You asked holds your questions

**Cause.** You asked was `decision.AskedOf` alone (`internal/needs/get.go:138-141`): an actor's own questions were never in it, and an answer to one was nowhere on its Needs me.

**Fix.**
- `entry.Asked` (`internal/entry/needs.go`) reads the actor's questions in each workspace: the open ones, and those someone else answered within the last 30 days (`closed_by` is not the asker), with the answer: who closed it, when (`closed_at`), and the words of the entry its resolution names. An answered one the asker wrote on after the answer is left out (the reply). A row's `state` is `open` or `answered`, and `question_ticket` says its ticket carries the label `question`.
- needs.get's You asked part (`askedRows`, `internal/needs/get.go`) adds them after the decisions: answered first, then open. An answered row whose question marker stands at or past `answer.at` is accepted and left out; the rest are `counts.answers`, which joins `total`. `counts.asked` is the uncounted rest: decisions and open questions. Decide's `asked` keeps the decisions, Answer's `asked` holds the questions (ask-choices question 1 B draws You asked under Answer); `section=asked` pages both.
- `read_marker.set` gains the scope `question`: `workspace`, `entry` (the caller's own question, else 404) and `at`, the row's `answer.at`. It moves by time, as Check's does, so an answer after a reopen, which is newer, counts again.
- A row's fit (`fitRow`) cuts an answer's words with the newest entry's, and keeps a question row's `state`, which says which acts the row offers.
- gen-api: `OwedRow.answer`, `state` and `question_ticket`, `NeedsCounts.answers`, the marker's `entry` and scope; `api/openapi.json` and `web/src/api/schema.d.ts`.

**Choices to know.** The 30 days bound answered questions as Check's do, so a server's past answers do not all count at once on upgrade. An accepted or replied answer leaves the list; You asked keeps what still waits on someone.

**Tests.** `TestYouAskedAnswers` (internal/needs, both engines): open, listed and not counted; answered, counted with impl-1's answer; accepted, gone; reopened, open and not counted; answered again, counted; lead's note after it, gone; pat's marker on lead's question, 404. Red with `BATON_GUARD_OFF=asked_accept` (after Accept: `Answers:1`, the row still there) and with `asked_reply` (after lead's reply: `Answers:1`); guard cases added. `TestCheckSources` and `TestFyiWaitsSatisfied` pin the counts' new field. Graded keep.

**Checks.** go build, vet (needs, entry, api), gofmt clean. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/needs ok (37.4 s), internal/entry ok (80.6 s), internal/api ok, internal/app ok (63.7 s). gen-api, then `scripts/check-api-drift.sh`: none. tools/namescan ok. Web typecheck clean after the counts fixture in `src/lib/needs.test.ts` gained `answers`. The web's Vitest, build and guard-check run with part 5, where the web changes.

## Part 2: FYI shows replies on tickets you filed

**Cause.** FYI's rows came from decision, wait and item sources (`fyiSources`, `internal/needs/get.go:45-47`); none read entries, and nothing in Needs me read who created a ticket.

**Fix.**
- `entry.Replies` (`internal/entry/replies.go`) reads, in each of the person's workspaces, the entries on tickets it created (`ticket.created_by`) written in the last 7 days (`api.ReplyDays`, D71), newest first: one row per ticket, its newest entry by someone else. A ticket whose newest entry is the person's own shows none; an answer to one of the person's own questions is left out, since You asked shows it; withdrawn entries are skipped. At most 50 tickets (`RepliesMax`): the newest go in, the oldest are left out.
- The row is a Check row of source `reply`, in FYI (never counted), its id the entry's event (`e<workspace>.<seq>`), so the `fyi` marker (Mark read) dismisses it. It carries the ticket, the entry (`object`), who wrote it (`actor`), the entry's type (`entry_type`), the ticket's title (`title`) and the words (`what`), as ask-choices question 2 C draws ("coord-1's note: …"). `fitCheck` cuts the title with a wait's target.
- The web's `checkHref` opens a reply at its entry, `/t/<key>#entry-<id>`.

**Tests.** `TestFyiReplies` (internal/needs, both engines): two replies on PA-1 show one row, impl-1's newer status, not counted; lead's own note hides it; impl-1's answer to lead's question on PA-2 shows none; coord-1's note there shows, and Mark read dismisses it; a note 8 days old shows none. Red with `BATON_GUARD_OFF=fyi_reply_own` (lead's own note listed) and `fyi_reply_days` (the 8-day-old note listed); guard cases added. Web: `src/lib/needs.test.ts`'s every-source table gains `reply` and its href. Graded keep.

**Checks.** go build, vet, gofmt clean. Both engines, `-timeout 30m`: internal/needs ok (67.3 s), internal/entry ok (76.2 s), internal/api ok, internal/app ok (58.9 s). gen-api, then check-api-drift: none. tools/namescan ok. Web typecheck clean; `src/lib/needs.test.ts` 47 passed.

## R243 on the server

**Cause.**
- `checkLabels` (`internal/ticket/create.go`) refused every label the workspace config does not declare, and Basic declares none, so Ask's question ticket, labelled `question`, would be refused.
- `askedRows` counted every answered question in `counts.answers`, an agent's too, though an agent cannot set a read marker.
- The guard cases for `asked_reply` and `fyi_reply_own`, declared in `internal/entry`, were listed in `internal/needs/guardcases.txt`.

**Fix.**
- `question` (`api.LabelQuestion`) is a built-in label: `checkLabels` accepts it in every workspace, declared or not. A config label is a name alone, so a workspace that declares `question` declares the same label; nothing in a config can give it a different meaning, and `config.validate` has nothing to refuse (a plan gap, for the coordinator).
- An agent's answered questions are listed in its You asked, `state` `answered` with the answer, and never counted: `counts.answers` is 0 for an agent. The API reference says so.
- The two cases moved to `internal/entry/guardcases.txt`, still running their tests in `./internal/needs`, as other cross-package cases do.

**Tests.**
- `TestUndeclaredLabelRefused` (internal/ticket, both engines) gains: `question` accepted on create in PB, which declares no labels, and on update in PA beside its own. Red with `BATON_GUARD_OFF=label_question` (`422 … Label "question" is not declared in PB's config`). Guard case added. Keep.
- `TestAgentAnswersListed` (internal/needs, both engines): lead answers impl-1's question; impl-1's You asked lists it answered by lead, `answers` 0, `total` 0. Red with `BATON_GUARD_OFF=asked_agent` (`Answers:1`, `Total:1`). Guard case added. Keep.

**Checks.** go build, vet (ticket, needs, api), gofmt clean. Both engines, `-timeout 30m`: internal/ticket ok (287.9 s), internal/needs ok (92.7 s), internal/api ok, internal/app ok (83.5 s), tools/namescan ok. gen-api, then check-api-drift: none.

**The coordinator's ruling on the config clause.** A label is only a name, so `config.validate` has nothing to refuse; no refusal is built.

**Guard check.** `scripts/guard-check.sh ./internal/needs ./internal/ticket ./internal/entry`, both engines: every test with every guard on (entry 112, needs 55, ticket 195 passed, no PostgreSQL subtest skipped), then 240 cases in 3 packages, every case as expected, among them `label_question`, `asked_agent` and the moved `asked_reply` and `fyi_reply_own`.

## Part 3: Ask from anywhere

**Cause.** A question could be asked only in a ticket's composer (`Composer.tsx`, the Ask… button), so a person away from a ticket had no way to ask, and no key opened it.

**Fix.**
- `lib/ask.ts` holds the calls one Ask makes (`askPlan`): on the ticket the asker is on, on another ticket, or on a new question ticket made first with ticket.create, labelled `question` (R243), titled with the question's first line (`questionTitle`, cut to 200), assigned to whom it asks only when that is a member, a person or an agent (R241); a role or any human leaves it unassigned. The question is its first entry. On a ticket the question may block it: a question wait follows the entry. A new question ticket is never blocked by its own question.
- `AskDialog` draws ask-1.html's and ask-choices.html question 3 B's dialog: To (never the asker), Question, About (this ticket, a new question ticket, Another ticket…), and the wait's checkbox. Away from a ticket About starts at a new question ticket; on a ticket, at that ticket.
- Another ticket… (the coordinator's ruling): a ticket key of the workspace, typed in any case, reads that ticket exactly through ticket.get, and it is chosen (`keyTyped`); other words filter the workspace's first 100 tickets by key and title, the tickets of whom it asks first, then the newest changed (`findTickets`). The hint says a search of every ticket's text comes later.
- The toast is the design's: "Asked impl-2. Its answer shows on Needs me, under You asked." A new question ticket opens after asking.
- The `q` key opens the dialog on every page that has a workspace (`keys.ts`, Layout); the help lists it.
- Plan gap, for the coordinator: on Needs me at All workspaces, for a person in several workspaces who has used none on this account, there is no workspace to ask in, so `q` does nothing, as `c` does. No design page draws a workspace choice in the dialog.

**Tests.**
- `src/lib/ask.test.ts` (8): the plan for each place and addressee, the title, the toast's words, `keyTyped`, and the q key. Red: with `case 'q'` removed from keys.ts, "the q key › asks, anywhere" fails (1 failed, 7 passed); without lib/ask.ts the file fails to load. Keep.
- `e2e/124-ask-anywhere.spec.ts` (3, desktop and phone): q on Needs me (scoped to PA) makes a question ticket labelled question and assigned to impl-2, and one to role implementer unassigned, with the toast; q on a ticket asks there and Wait for the answer adds a question wait on the question; Another ticket finds both Zorvex tickets by words, impl-2's first, and by a lower-case key that ticket alone, chosen. Red: the dialog does not exist without the part (not run separately; the unit red runs cover the key and the plan). Keep.

**Checks.** Web typecheck clean; full Vitest `--maxWorkers=2` 103 files, 921 tests passed; build ok (check-bundle ok); web guard-check 160 cases as expected; Playwright 124 desktop and phone, 6 passed, `--workers=2`.

## Part 4: the quick-action button

**Cause.** No page had a way in to New ticket or Ask but the keys `c` and `q`, the board's own New ticket, and a ticket's Ask…; a phone has no keys.

**Fix.**
- `QuickActions` (Layout, on every page with a workspace): a round 56-pixel button in the accent's fill at the window's foot on the right, named "Quick actions", opening the app's popover menu (the blend's `.popover` and `.menu-item`, as the account menu draws them) upward: New ticket (`c`) and Ask a question (`q`). No design page draws the button; it follows R214's words and the app's own buttons.
- It never covers the last row: the page leaves the button's room under it (`Layout.module.css`, while the button is shown). It never covers a page's own pinned bar: `liftOver` reads the bars touching the window's foot (the Send bar, a long form's actions, Team's bar, the workflow editor's bar, now marked `data-foot-bar`) and lifts the button over them (`--quick-lift`). On a phone it sits above the home indicator. Toasts sit above the button.
- The design's app-bar Ask and Needs me's phone Ask are not built: the button replaces both (R214, R241). A ticket's own Ask… in its header stays, as the composer's question dialog on that ticket.

**Tests.**
- `QuickActions.test.tsx` (3): the menu's two items and Ask's call; New ticket's page; `liftOver` over a pinned bar, not over one in the page's flow or a hidden one. Red: with `liftOver`'s foot test removed, the `liftOver` case fails (1 failed, 2 passed). Keep.
- `e2e/125-quick-actions.spec.ts` (desktop 2, phone 3): the 56-pixel button on Needs me, the board and a ticket; its menu, Ask starting on the ticket, New ticket's page; the last row clear at the page's foot and the button above the window's edge; on a phone, the button over New ticket's pinned actions. Keep.

**Checks.** Web typecheck clean; full Vitest `--maxWorkers=2` 104 files, 924 tests passed; build ok; web guard-check 160 cases as expected; Playwright 124 and 125, desktop and phone, 11 passed, `--workers=2`. The specs that measure layout, primary buttons, pinned bars or toasts (59 files: every spec naming primary, boundingBox, elementFromPoint, sendbar or sticky, with notices, the app bar, the keys and the composer's Ask), desktop and phone, `--workers=2`: 364 passed, 49 skipped (their other project), none failed.

## R248: Ask with no workspace chosen, and one Ask dialog

**Cause.**
- Layout drew the button and answered `q` and `c` only with a workspace: at All workspaces, for a person in several workspaces who had used none on this account, there was no button, and the keys did nothing (part 3's plan gap).
- The ticket header's Ask… and the `?ask` link (the raise form's) opened the composer's question dialog (`Composer.tsx`, `start.type === 'question'`), a second way to ask beside the Ask dialog.

**Fix.**
- `workspaceChoice` (`lib/ask.ts`): the workspaces the person may write in (admin or member), the one used last chosen, else the first. Layout computes it only when no workspace is shown or remembered; then the button shows whenever there is one to offer, and `q`, `c` and the button's two items work.
- Ask: the Ask dialog draws a Workspace select first, focused; choosing another workspace starts To and Another ticket again. New ticket (`c`, the button's item): `ChooseWorkspace`, a dialog with the same select and Continue, which opens New ticket in the one chosen.
- One Ask dialog: Layout provides `AskContext` (`ask(ticket)`, `create()`). The ticket header's Ask… and `?ask` call `ask(key)`: the Ask dialog with this ticket chosen. The composer's dialog keeps Reply, Correct and the hand-off; its question title, Ask button and Block checkbox are gone.
- What the composer's Ask had, carried into the Ask dialog: To starts at whom a question on this ticket starts addressed to (the one assignee, or the agent that last edited the summary; the owner's report 2), and a role the asker holds, or any human, says it comes back to them (`ask-back`, R94).
- Plan gap, for the coordinator: the Ask dialog's Question is the design's plain text box (ask-1.html), so a picture pasted into a question is no longer uploaded there; the composer's Markdown editor uploads to a ticket that exists, and a new question ticket does not exist until Ask. The composer's note on who answers and whether they are told is not carried: the design draws none, and the toast says where the answer shows.
- Reading recorded: "the one used last chosen" applies when the workspace remembered is still one the person may write in; with none remembered, the first is chosen.

**Tests.**
- `src/lib/ask.test.ts` workspaceChoice (1): the options (writers only, named), the one used last chosen, a viewer's or a left workspace not chosen, the first otherwise. Red: with the used-last preference removed, it fails (1 failed, 8 passed). Keep.
- `QuickActions.test.tsx`: New ticket calls Layout's `onNew` (the page or the choice), in place of navigating itself. Keep.
- `e2e/126-ask-any-workspace.spec.ts` (2, desktop and phone): at `/` with none used, the button's Ask opens with the Workspace select focused and the first chosen; Project B's question ticket is made in PB; `q` opens the same; `c` and the button's New ticket open the choice, and Continue opens `/w/PB/new`. Red: run before the change, all 4 failed (no button; the keys did nothing). Keep.
- `e2e/p01-ask-question.spec.ts` (2), ported: the header's Ask… opens the Ask dialog with this ticket chosen; a role the asker holds says it comes back; the raise form's link opens the Ask dialog on its ticket. Red: run before the change, all 4 failed (the old dialog). Keep.
- Ported to the Ask dialog, same assertions: p25 (To starts at the assignee), 15-contrast, 30-ticket-phone, 40-markdown-editor (Esc, × and Cancel keep typed text), zz-screens. 76-attach-paste's discarded-draft case now opens the composer's dialog through Correct….

**Checks.** Web typecheck clean; full Vitest `--maxWorkers=2` 104 files, 925 tests passed; build ok; web guard-check 160 cases as expected. Playwright, desktop and phone, `--workers=2`: 126, p01, p25, 15, 30, 40, 76, 124, 125 and 28, 99 passed after 126's first-chosen assertion was fixed (the fixture's lead is in BASIC too; 4 passed on the rerun).

## R249: pictures in a question

**Premise, confirmed.**
- `AskDialog.tsx:174`: the Question is a plain `TextArea`, with no uploader: a pasted picture inserts nothing.
- `NewTicket.tsx:63`: New ticket's description holds pictures with `useUploads(undefined, { hold: true })`; Create sends the held ones (`sendHeld`) and points the text at them (`pointHeld`).
- `uploads.ts:304` and `MarkdownEditor.tsx:459`: the held chip and the Image button say "create the ticket", the only holding form's words.
- `internal/entry/append.go:551`: an entry's body resolves the attachments it cites on its own ticket, so the pictures must be stored on the ticket before the question is appended.
- `markdownFields.ts:38` and `markdownFields.test.ts:82`: `entry.append body` is bound at one site only, the composer.

**Plan.** The Question is the one Markdown editor with a holding uploader. Ask resolves the ticket the question lands on (made, for a new question ticket), sends the held files to it, then appends the question once, its text pointed at the stored pictures. The new question ticket's title leaves picture references out. The registry lists the Ask dialog beside the composer.

**Cause.** R248 moved Ask out of the composer into a dialog whose Question was the design's plain text box, so a pasted picture was lost (R248's plan gap); a new question ticket does not exist until Ask, so nothing could be uploaded at paste.

**Fix.**
- `AskDialog.tsx`: the Question is the Markdown editor (`apiField="entry.append body"`) with `useUploads(undefined, { hold: true, until: 'you ask' })`. Ask makes the question ticket if asked for, sends the held files the text still cites to the ticket the question lands on (`sendHeld`), then appends the question once, its body pointed at the stored pictures (`pointHeld`); a held picture whose reference was deleted is let go, a refused one is named in a toast and its reference taken out. Pictures stored before a refused append are kept for Ask again, on the same ticket, which the dialog names. The dialog asks before discarding held pictures.
- `uploads.ts`, `MarkdownEditor.tsx`: a holding form names what sends its files (`until`): the chip reads "Kept in this browser until you ask", the Image button "sent when you ask"; New ticket keeps "you create the ticket".
- `ask.ts` `questionTitle`: a picture's reference is no title's words.
- `markdownFields.ts`: a field bound by a second form names it under `also`; `entry.append body` lists the Ask dialog.
- The comments: Composer.tsx's header and addressees.ts no longer name the composer's Ask.

**Tests.**
- `src/components/AskDialog.test.tsx` (3): on this ticket, the held picture goes to it and the question cites the stored id; on a new question ticket, made first, titled without the reference, the picture goes to it; a picture whose reference was deleted by hand is not sent. Red: before the change, 3 failed (the paste inserted nothing). Keep.
- `e2e/127-ask-pictures.spec.ts` (2, desktop and phone): from Needs me and on a ticket, the chip is held with "until you ask", the box holds the local reference; after Ask the question's body cites a stored id on that ticket, its only attachment, drawn in the entry. Red: on the build before the change, all 4 failed at the held chip. Keep.
- `markdownFields.test.ts`: checks each site under `also`. Keep.

**Checks.** Web typecheck clean; full Vitest `--maxWorkers=2` 105 files, 928 tests passed; build ok (check-bundle ok); web guard-check 160 cases as expected. Playwright, desktop and phone, `--workers=2`: 124, 126, p01, p25, 40, 41, 117, 15, 30: 76 passed, 4 skipped (webkit-tagged); 127 failed in that run on two faults of its own (an unescaped `?` in its pattern, and reading the body from entry.list, which gives an excerpt), and after they were fixed 127 passed on its own, 4 passed.
- Plan gap, for the coordinator: the Question now carries the Markdown editor's toolbar and Write and Preview tabs, where ask-1.html draws a plain box. R249 settles the pictures, not the editor's chrome. `MarkdownEditor`'s `actions` and `preview` props can narrow it.

## The coordinator's rulings on R249's points: the plain box, and a retry's ticket

**The rulings.** The Question keeps the design's plain box (ask-1.html): the editor narrowed through its `actions` and `preview` props to the Image button alone, with no formatting toolbar and no Write and Preview tabs; paste and drop still upload, held. A retry keeps the ticket the pictures went to: once held pictures were sent to a ticket, About is locked to it for the retry, and the dialog says why.

**Premise, confirmed.**
- `AskDialog.tsx:202`: the Question's `MarkdownEditor` passes neither `actions` nor `preview`, so it draws the block toolbar's tools and the Write and Preview tabs.
- `MarkdownEditor.tsx:177`: `actions` filters the variant's tools; the Image button is added apart from them whenever there is an uploader (`:427`), so `actions={[]}` leaves it alone. `preview={false}` drops the tabs (`:412`).
- `AskDialog.tsx:96`: a retry asks on `sentTo` when pictures were sent, but About stays free: choosing A new question ticket after a refused append made a new ticket, and the question cited pictures stored on the first one.
- `MarkdownEditor.tsx:240`: when a held picture is stored, `onStored` inserts its stored reference as well, so after a refused append the box held the picture twice, and Ask again cited it twice. New ticket never showed it, since it navigates away.

**Fix.**
- `AskDialog.tsx`: the Question's editor takes `actions={[]}` and `preview={false}`. Once pictures went to a ticket, About's choices, the find field, the found tickets and the Workspace select are disabled, and About says "The pictures are stored on PA-3, so Ask again asks there."; Ask makes no question ticket then. The error-only line that said the same is gone.
- `MarkdownEditor.tsx`: `onStored` inserts nothing for a held picture, whose reference is in already under its local id.

**Tests** (`src/components/AskDialog.test.tsx`, 2 added, 5 in all).
- The plain box: the toolbar holds the Image button alone, and there are no tabs. Red: before the change, the toolbar held the block's eleven tools. Keep.
- A retry: the append refused once, the three About choices are disabled and the note names PA-3; Ask again uploads nothing more, makes no ticket, appends on PA-3, and the body cites the stored picture once. Red: before the change, About was not disabled; with the lock alone, the retry's body cited the picture twice (the `onStored` fault). Keep.

**Checks.** Web typecheck clean; full Vitest `--maxWorkers=2` 105 files, 930 tests passed; build ok (check-bundle ok); web guard-check 160 cases as expected. Playwright, desktop and phone, `--workers=2`, every spec that opens the Ask dialog (124, 125, 126, 127, 15, 30, 40, p01, p25): 78 passed.

## The coordinator's ruling: a made question ticket locks About too

**The ruling.** A new question ticket, once made, locks About for the retry, as stored pictures do. No ticket is left orphaned.

**Premise, confirmed.** `AskDialog.tsx:96-103`: with A new question ticket chosen and no pictures, the ticket was made and the append refused; About stayed free, so choosing this ticket or another for Ask again asked there, and the ticket made held no question.

**Fix.** `AskDialog.tsx`: a retry asks on the ticket the pictures went to, else the question ticket made, else the plan's; About, the find field, the found tickets and the Workspace select are locked to either, and About says "PA-9 is made, so Ask again asks there." The error-only line that said it is gone.

**Test** (`src/components/AskDialog.test.tsx`, 1 added, 6 in all). From PA-3, A new question ticket asked of impl-1 with no picture, the append refused once: one ticket made, the About choices disabled, the note "PA-9 is made, so Ask again asks there."; Ask again makes no ticket and appends on PA-9 both times. Red on the previous `AskDialog.tsx`: About was not disabled (`lane/vt-c7-red.log`). Keep.

## Part 5: Needs me's rows for You asked and FYI's replies

**Cause.** The server lists the asker's questions under Answer's `asked` and FYI's reply rows (parts 1 and 2), but the web drew You asked under Decide alone (`Needs.tsx:360`), every You asked row as a link with no act (`rows.tsx:239-242`), and a reply row as any FYI row, `what` as its title with no act (`rows.tsx:514`).

**Fix.**
- `Needs.tsx`: Answer draws its You asked too; Retry of `section=asked` keeps each section's kind. Answer with only You asked is the "No questions for you." line, then the fold (ask-choices question 1 B). The fold says "counted until you act", its count in the waiting tone, and starts open while a row is answered; else "not counted", closed. Answer's list is "Questions you asked of someone else". FYI rows get `onChanged`.
- `rows.tsx`: a You asked question's meta is "to impl-2 · asked 13:40 · answered 14:05"; an answered one shows "impl-2’s answer: …" and Accept, Reply and Reopen (R241: no Withdraw); an open one keeps the chevron. A row cut to its 360 bytes loses the answer's words first (`needs.go` fitRow: an answered row's fixed fields alone are about 300 bytes), so the row reads them whole, as its `read` names: the question's newest answer. A reply row (`ReplyRowView`) is the ticket's title, "you filed it · a reply at 15:10", "coord-1’s note: …", Open (the entry) and Mark read.
- `asked.tsx`: Accept sets the question marker (`scope: question`, `entry`, `at: answer.at`). On a question ticket it then reads the ticket (`view=current`): other open waits, items, questions or findings keep it open; else `closeChoice` picks a move to a finished state, done before closed, of a role the asker holds, needing nothing, else needing only a reference field, which the newest answer fills (R243). The move is a second call; a refusal or no such move keeps the ticket open, and the toast says why and links it. The marker is never undone. Reopen sets the question back to open at its version.
- Mark read moves the workspace's `fyi` marker to the row, as Dismiss does: it clears that row and the workspace's older FYI rows (the coordinator's ruling).

**Choices to know.**
- "A closed state" (R241, R243) is read as a finished one, done or closed: R243's result reference is Basic's `done`. On Basic a question ticket is made in backlog, whose one finished move, wont-fix, needs `wont_fix_reason`, so Accept there always leaves it open with the toast; the close is tested with Vitest.
- The design's "held by coord-1" on a reply row has no field on a Check row; it is left out.

**Tests.**
- `src/pages/needs/AskedRows.test.tsx` (9): the answered row's meta, answer and acts; a truncated row reading the answer whole; Accept's marker alone; Accept closing by the move needing nothing, after the marker; by the reference move, the newest answer filling `result_ref`; other open work keeping it open, the toast linking it; Reopen at the version; `closeChoice` (roles, reasons); the reply row's words, Open and Mark read. Red with the previous `rows.tsx` and `Needs.tsx`: 7 of 8 failed (`closeChoice`, new, passed; `lane/vt-p5-red.log`). Keep.
- `e2e/128-needs-asked-rows.spec.ts` (3, desktop and phone): Answer's line and the open fold, the row, Accept leaving the Basic question ticket in backlog with the toast and its link, `counts.answers` 1 then 0; Reopen, listed and not counted; the reply row, Open's href and Mark read. Red on the previous build: 3 of 3 failed (`lane/pw-p5-red.log`); on the first new build the answer's words were empty, which found the row's cut (`lane/pw-p5-red2.log`). Keep.

**Checks.** Web typecheck clean; full Vitest `--maxWorkers=2` 106 files, 940 tests passed; build ok (check-bundle ok); web guard-check 160 cases as expected. Playwright, desktop and phone, `--workers=2`: 128 6 passed; 47, 53, 58, 120, 123 and 124: 21 passed, 8 skipped, 1 failed (120's second case on desktop, the URL's `?answered=` not seen within 5 s at load 10), then 120 again `--repeat-each=2`: 8 passed. A timing flake in a spec this part does not touch; a follow-up.

## R250: You asked's row, and the last details of Needs me's rows

**Premise, confirmed.** A You asked question row was fitted by `fitRow` to an owed row's 360 bytes (`internal/needs/needs.go:266`), whose `latest(40)` cut the answer's words with a newest entry's, and `answerOf` cut them first to 80 bytes (`internal/entry/needs.go`, `latestLen`); the row kept `by`, the asker, the viewer (`questionRow`, `internal/entry/needs.go:369`). The web read the question and its answer again, two `entry.get`s, whenever the row was truncated (`AnswerLine`, `rows.tsx:279`). Both Decide and Answer drew You asked's unread line and its Retry (`Needs.tsx:282`), each Retry keeping its own rows. Answer's empty line read "No questions for you." (`lib/needs.ts:42`). The Ask dialog's To was never disabled (`AskDialog.tsx:198`). Spec 120 waited for `?answered=` with `toHaveURL`, expect's 5 s (`120-mark-answered.spec.ts:57`, `playwright.config.ts:31`).

**Fix.**
- Server: `fitAsked` (`internal/needs/needs.go`) fits a You asked question row to its own 600 bytes (`api.AskedRowMax`). It leaves out the fields that say nothing to the asker: `by` (the caller), the waits and the cost line (no act of the asker's takes them; the web drew neither). The question's words keep up to 120 bytes and the answer's up to 160 (`AskedQuestionMax`, `AskedAnswerMax`; `answerOf` cuts at 160), cut and marked `truncated`. When the fixed fields at their write limits pass the budget even so, whom it was asked of and who answered are cut to 20 bytes, then the question's words take the room left, then the answer's. `fittedAsked` fits You asked in needs.get's first read and in `section=asked` and Decide's and Answer's pages; a section's page now shows at most 5 of You asked too. A decision row keeps `fitRow`'s 360. The OwedRow and OwedAnswer docs, gen-api's output and the API reference's needs.get row say so.
- Web: `AnswerLine` reads nothing more. It draws the answer's words the row holds and, when the row was cut, Read all, opening the question (`/t/<key>#entry-<id>`), where the answer shows whole.
- One Retry: You asked's unread line and Retry show under Answer only; Retry reads `section=asked` (10 rows: 5 under each) into the page's state, and Decide and Answer each show their own part.
- Answer's empty line reads "Nothing to answer." (the design's words).
- To is disabled with About once a question ticket was made, so the ticket's assignee and the question name the same person. Pictures stored on an existing ticket lock About alone.
- Spec 120 waits with `page.waitForURL`, within the test's 60 s, not expect's 5 s.

**Measured.** At the write limits in each script a You asked row is 589 to 595 bytes, keeping 75 to 80 bytes of the question and 159 to 160 of the answer; a row of everyday sizes (`PA-62`, `impl-2`) keeps both at their caps. needs.get at the limits, every section full, Decide's You asked 5 decisions and Answer's 5 questions at the limits: 20,115 to 20,220 bytes before the fit, 15,940 to 16,021 after, 40 rows and 1 of You asked's 10 kept, since `fitNeeds` cuts You asked first, as before. Five questions at 600 bytes are 3 KB of the 16 KB; they are cut only when every other section is full at its limits.

**Tests.**
- `TestAskedRowFit` (internal/needs, no database): each script at the limits within 600 bytes, without `by`, the waits or the cost line, the state, question ticket, ticket, entry, whom it asked and who answered when kept, the answer at least 152 bytes and the question at least 40; an everyday row keeping both at their caps and its names whole. Red with `BATON_GUARD_OFF=asked_fit` (`-tags guardtest`): "keeps 3 bytes of the question and 0 of the answer" in every script (`lane/r250-fit-red.log`). Guard case `asked_fit` added. Keep.
- `TestNeedsGoldenSizes` gains Answer's You asked, 5 questions at the limits, and logs what the fit keeps. Keep.
- `AskedRows.test.tsx`: the truncated row makes no read (`api.GET` and `getEntry` uncalled), shows its words and Read all with the question's href; a whole row has none. Replaces the case that read the answer whole (merged). Red on the previous `rows.tsx` (`lane/vt-r250-red.log`).
- `AskDialog.test.tsx`: the made-ticket retry case asserts To disabled on `impl-1`; the pictures case asserts To still enabled (merged). Red on the previous `AskDialog.tsx`: 2 failed of 15 with the row case (`lane/vt-r250-red.log`).
- `e2e/123-needs-busy.spec.ts`: You asked's line under Answer, exactly one on the page, and after its Retry Decide's decision shows. `e2e/128-needs-asked-rows.spec.ts`: "Nothing to answer.". Red on the previous build, desktop and phone, 4 failed (`lane/pw-r250-red.log`). Keep.
- Spec 120's wait is a timing fix; there is no red run for a flake.

**Checks.** go build, vet (needs, entry, api), gofmt clean. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/needs ok (112.1 s), internal/entry ok (141.2 s), internal/api ok, internal/app ok (107.6 s), tools/namescan ok. gen-api, then check-api-drift: none. Web typecheck clean; full Vitest `--maxWorkers=2` 106 files, 940 tests passed; build ok (check-bundle ok); web guard-check 160 cases as expected. Playwright, desktop and phone, `--workers=2`, on the new build: 120, 123, 124, 126, 127 and 128: 26 passed, 8 skipped (the captures).

## The coordinator's rulings on R250's points: what the fit cuts first, and section=asked's order

**Premise, confirmed.** `fitNeeds` (`internal/needs/get.go:402`) cut You asked first, Decide's decisions and then Answer's questions, answered ones too, down to none, and only then FYI, Check and the action sections; at the limits it kept 1 of You asked's 10 rows while FYI kept 10. `askedRows` (`get.go:337`) returned the decisions first, then the answered questions, then the open ones, so `section=asked` with the web's Retry limit of 10 could fill with decisions.

**Fix.**
- `fitNeeds` cuts rows that count last: FYI's first, down to one; then You asked's uncounted rows, Decide's decisions and then Answer's open questions, down to none; then Check's, Unblock's, Answer's, Approve's, Ratify's and Decide's rows, each down to one. An answered question counts until the asker acts, so it is cut with Answer's rows, the longer of the two first, and Answer keeps one of each. Guard `fit_counted` restores the earlier order.
- `askedRows` returns the answered questions, then the open ones, then the decisions; Decide's and Answer's You asked keep their own order. Guard `asked_order`.
- The `section` parameter's doc, gen-api's output and the API reference's needs.get row say so.

**Measured.** needs.get at the limits, every section full, Decide's You asked 5 decisions and Answer's 5 answered questions: before, 20,115 to 20,220 bytes before the fit, 15,940 to 16,021 after, 40 rows and 1 of You asked's 10 kept; now 16,189 to 16,249 after, 31 rows (FYI's one) and 8 of You asked's 10 kept: the five answered questions and three decisions. At today's limits no row that counts is cut: FYI and one or two decisions make the room. With ten rows in each action section, more than needs.get shows, rows that count go too, and one answered question stays.

**Tests.**
- `TestNeedsFitOrder` (internal/needs, no database): in each script, with You asked's five questions answered, two or none, at the limits, with fewer rows (FYI alone goes) and with ten rows in each action section (rows that count go): within 16 KB; You asked's uncounted rows cut only once FYI is down to one; a row that counts cut only once FYI is down to one and no uncounted row is left; one answered question kept. Red with `BATON_GUARD_OFF=fit_counted` (`-tags guardtest`): 32 of 36 subtests failed, "the fit cut You asked's uncounted rows with FYI's 10 rows still shown" (`lane/fit-red.log`); the 4 with no answered question and ten rows each end the same either way. Keep.
- `TestNeedsGoldenSizes` builds its sections with `atLimits`, shared with `TestNeedsFitOrder` (merged).
- `TestYouAskedOrder` (both engines): lead's two decisions, an open question and an answered one; `section=asked&limit=2` gives the answered question, then the open one; `limit=10` the two questions, then the two decisions. Red with `BATON_GUARD_OFF=asked_order`: the page of two held the two decisions (`lane/order-red.log`). Keep.

**Checks.** go build, vet (needs, api), gofmt clean. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/needs ok (83.5 s), internal/api ok, internal/app ok (63.0 s). gen-api, then check-api-drift: none. guard-check ./internal/needs: 43 cases, every case as expected, `asked_fit`, `fit_counted` and `asked_order` among them.

## Part 6: @mentions, on the server

**Premise, confirmed.** No code read `@handle`: `entry.append` (`internal/entry/append.go:433`, `appendApply`) addressed its event only by `appendAudience` (`internal/entry/wait.go:126`): a question to its addressee, an answer to the question's asker, and the ticket's assignees through the registered audience functions. `baton wait --addressed-to-me` long-polls `event.list?addressed_to=me` (`internal/cli/wait.go:141`), which reads `event_audience`, so an event addressed to a member wakes that member's wait with no change to the CLI. Handles are `api.PatternHandle` (`[a-z0-9][a-z0-9._-]{0,39}`). `mdref`'s `bareWalk` (`internal/mdref/mdref.go:220`) already reads markdown's text outside code, images, links and addresses, through goldmark set as the web's markdown-it.

**Fix.**
- `mdref.Mentions` (`internal/mdref/mention.go`): the handles markdown mentions, each once in order, at most 20: an `@` with no letter, digit, `_`, `.`, `-`, `/` or `@` before it, then a handle ending in a letter or digit, not running on into a capital or past 40 characters; read through `bareWalk`, so never in code, a link or an address. `testdata/mentions.json` holds the cases for the web's renderer too. Guard `mention_prose`.
- `entry.append` reads the body's mentions against the workspace's members (`internal/entry/mention.go`). The members mentioned, the author left out, are recorded in `entry_mention` (migration 08203: workspace, entry, actor, time; append-only, so unversioned) and named in the event's `mentions`, and the event is addressed to them (`actor:<id>`), so their `baton wait --addressed-to-me` wakes. A handle that names no member of the workspace, an actor of another workspace included, stays text, and the reply's `warnings` holds `unknown_mention` on `body`, naming the handles. A mention moves and blocks nothing. Guards `mention_audience` and `mention_warning`.
- `baton wait --help`, `event.list`'s and `event.read`'s `addressed_to` docs, the warnings' doc, gen-api's output and the API reference's entry.append row say so. The redaction registry exempts `entry_mention` (ids only).
- **Owed with slice 3:** an agent's session notice for a mention comes with slice 3's notices (`notice.For`), R215's way; the line joins slice 3's integration when both are on phase-2-build. The event already names the mentions and is addressed to the agent.

**Plan gaps, decided here.** The migration takes 08203, after batch 12's 08202, in the hotfix batches' 082xx run. A handle that ends in `.`, `_` or `-`, which the pattern allows, cannot be mentioned: the mention's end must be a letter or a digit so "@impl-2." names impl-2.

**Tests.**
- `TestMentionParity` (internal/mdref, no database): 16 cases from `testdata/mentions.json`: in a sentence, before a full stop, in brackets and before a possessive, each once in order, after a line break, in emphasis; none in an email address, a code span, a fenced block, a link's text, with a capital, in a path, between two ats, past 40 characters, or a lone `@`; 40 characters is one. Red with `BATON_GUARD_OFF=mention_prose` (`-tags guardtest`): the code span, the fenced block and the link's text (`lane/mention-prose-red.log`). Keep.
- `TestMentions` (internal/entry, both engines): lead's note names impl-1 and dev-2 (members), @nobody (no actor), @rev-9 (an agent of PB alone), `@impl-1` in code and @lead. Kept, 201, with one `unknown_mention` on `body` naming @nobody and @rev-9; `entry_mention` holds dev-2 and impl-1 and the event is addressed to both; impl-1's `event.list?addressed_to=me` finds the note, its data naming `mentions: [impl-1 dev-2]`; rev-9's does not; the ticket's state and assignees are unchanged. Red with `BATON_GUARD_OFF=mention_audience`: "addressed to []" (`lane/mention-mention_audience-red.log`); with `mention_warning`: "warnings: []" (`lane/mention-mention_warning-red.log`). Keep.
- `TestEveryMutableTableHasVersion` lists `entry_mention` with the unversioned tables (merged).

**Checks.** go build, vet (entry, mdref, cli, api, redact), gofmt clean. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/entry ok (223.8 s), internal/mdref, internal/cli (139.0 s), internal/redact (254.7 s), internal/store (55.7 s), internal/store/migrations, internal/feed (207.1 s), internal/api and internal/app (113.6 s) ok. gen-api, then check-api-drift: none. guard-check ./internal/entry ./internal/mdref: 89 cases in 2 packages, every case as expected, `mention_prose`, `mention_audience` and `mention_warning` among them. The web is not yet built for mentions: Part 6's FYI rows and the web follow.

## R254: section=asked pages through its runs

**Premise, confirmed.** `askedRows` (`internal/needs/get.go:345`) lists You asked in three runs, answered questions, then open ones, then decisions, each in owed.list's key order. `pageSection` (`get.go:268`) paged that list by `keyOf` alone (`internal/needs/needs.go:177`: due, since, workspace, tie), whose order is not the runs'. A cursor after the newest answered question passed over the open question and the decisions with older keys, and `more` counted them wrong.

**Fix.** `askedKey` (`needs.go:192`) puts the row's run ahead of its key, and the cursor holds both (`r`, left out at 0, so other sections' cursors are unchanged). `pageSection` and `pageRows` page section=asked by `askedKey` and every other list by `keyOf`. Guard `asked_cursor` leaves the run out.

**Test.** `TestYouAskedOrder` (both engines) now also pages section=asked one row at a time, from the answered question, asked last, through the open one to the two decisions, raised first: each row once, in order, with `more` right after every page. Red with `BATON_GUARD_OFF=asked_cursor` (`-tags guardtest`) on both engines: "section=asked page 2: more 1 after 2 rows; want 2" (`lane/cursor-red.log`, and guard-check). Keep, as one test with the order's.

**Checks.** gofmt and vet (needs) clean. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/needs ok (168.6 s), internal/app ok (192.4 s). guard-check ./internal/needs: 45 cases, every case as expected, `asked_cursor` among them. No API shape changed; the cursor stays opaque.

## Part 6b: mentions under FYI

**Premise, confirmed.** `entry_mention` (migration 08203, `actor_id, created_at` indexed) recorded whom an entry mentions, but no FYI source read it: `checkRows` (`internal/needs/get.go`) read FYI from decisions, waits, items, replies (`entry.Replies`, `internal/entry/replies.go:34`), tickets and grants only, and `fyiSources` held no mention source.

**Fix.**
- `entry.MentionRows` (`internal/entry/replies.go`): for the person, the entries by someone else that mention it, in its workspaces, within the 7 days replies use (D71, R254), the newest first and at most 50 a workspace: FYI rows of source `mention` (`api.CheckMention`), the entry's event as id, so the `fyi` marker dismisses them; with the ticket's title, the entry's type, its author and its words, cut as a reply's. A withdrawn entry shows none. A question to the person by handle (Answer shows it) and an answer to the person's own question (You asked shows it) show none. Guards `fyi_mentions` and `fyi_mention_skip`.
- `checkRows` reads mentions before replies, and a reply row whose entry is a mention row's is left out, so a mention on a ticket the person filed shows once, as a mention. Guard `fyi_mention_once`. `fyiSources` holds `mention`: shown, never counted.
- The `source` enum, the row's field docs, gen-api's output and the API reference's needs.get row say so.

**Plan gaps, decided here.** A mention in a question to a role the person holds, or to any human, still shows under FYI: Answer shows it too, but only a question to the person by handle is certainly the person's. The mention cap is a workspace's, as the reply cap is.

**Test.** `TestFyiMentions` (internal/needs, both engines): impl-1's note mentioning pat on lead's ticket shows under pat's FYI as `mention PA-1 impl-1 note`, FYI 1, total 0; coord-1's note mentioning lead on PA-1, which lead filed, shows under lead's FYI once, as a mention; a question to pat and an answer to pat's own question, each mentioning pat, show none; Mark read (`fyi` marker) dismisses the mention; a new one is gone 8 days later. Red with `-tags guardtest`: `fyi_mentions`, "pat's FYI after impl-1's note mentions pat: \"\"" (`lane/c11-fyi_mentions-red.log`); `fyi_mention_skip`, PA-2's question and answer shown (`lane/c11-fyi_mention_skip-red.log`); `fyi_mention_once`, the mention and a reply of the same note (`lane/c11-fyi_mention_once-red.log`). Keep.

**Checks.** go build ./..., vet (needs, entry, api) and gofmt clean. gen-api, then check-api-drift: none. Both engines through `scripts/with-postgres.sh`, `-timeout 30m`: internal/api ok, internal/app ok (77.8 s). guard-check ./internal/needs ./internal/entry: 134 cases in 2 packages, every case as expected; every test in each package passed on both engines (entry 115, needs 103, no PostgreSQL skipped); `fyi_mentions`, `fyi_mention_skip` and `fyi_mention_once` among the cases.

## Part 6c on the web, first half: a mention drawn, and FYI's mention rows

**Premise, confirmed.** The web drew `@handle` as typed: `Markdown` (`web/src/components/Markdown.tsx`) ran only the decision-key pass (`lib/decisionKeys.ts`) and the bare-id and host-path slots over rendered text. `CheckRowView` (`pages/needs/rows.tsx`) drew a `reply` row with Open and Mark read and any other source as news; `checkHref` (`lib/needs.ts`) opened a reply's entry only.

**Fix.**
- `lib/mentions.ts` reads mentions in rendered text by mdref's rule, outside links, code and buttons, and turns each mention of a member into a slot; `Markdown`'s `mentions` prop names the workspace, whose members it reads (`useMembers`, only when the text holds an `@`), and draws each slot as the member's name, `@Pat Lee`, linking to the member's row on Team (`/team?ws=PA&open=pat`). A handle naming no member stays text. The ticket's stream passes its workspace. Guard `ui_mentions`.
- FYI's `mention` rows are drawn as reply rows, "mentioned you at 15:10", with Open (the entry) and Mark read (the `fyi` marker).

**Plan gaps, decided here.** The design draws no mention: it shows as `@` and the member's name, in the accent colour on the accent's background, as a link. Only the ticket's stream draws names for now; other places that show an entry's words (the board's peek, a review's excerpt) show the handle as typed.

**Tests.**
- `lib/mentions.test.ts`: the parity corpus `internal/mdref/testdata/mentions.json` (16 cases) through `renderMarkdown` and `mentionHandles`; a slot per member's mention, none for @nobody or in code, none added on a second pass; none with no members; Team's link. Red with `BATON_GUARD_OFF=ui_mentions`: 1 of 20 failed, "expected [] to deeply equal" (`lane/c11-ui_mentions-red.log`). Keep.
- `lib/needs.test.ts`'s `checkHref` table gains a mention row opening its entry (merged).

**Checks.** typecheck clean; Vitest --maxWorkers=2: 107 files, 961 tests passed; build and check-bundle ok; guard-check: 161 cases as expected, `ui_mentions` among them.

## Part 6c on the web, second half: the composer offers the members

**Premise, confirmed.** The composer's text (`Body` in `web/src/pages/ticket/Composer.tsx`, the one `MarkdownEditor` bound to `entry.append body`, in the dialog and inline) offered nothing on `@`: `MarkdownEditor`'s keys (`ui/MarkdownEditor.tsx`, `onKeyDown`) are the formatting shortcuts and Ctrl+Enter alone. Both composers already hold the workspace's members (`ComposerProps.members`), read for the addressee.

**Fix.**
- `lib/mentions.ts`: `mentionQuery` reads the mention being typed at the caret, an `@` where mdref's rule lets one start, then what is typed of a handle or a name (capitals allowed, to find a name); `offerMembers` lists those whose handle starts with it, the handle typed whole first, then those with a word of their name that does, ignoring case, at most 8; `offerEdit` writes `@handle ` over the typed word, the caret after its space. Guard `ui_mention_offer`.
- `MarkdownEditor` takes `members`: with the text focused and a mention being typed, a listbox under the text lists them, name then `@handle`, in the rows the app's menus draw (44 pixels on a phone). ArrowUp and ArrowDown move, Enter, Tab or a click writes the member through the browser's insertText (so it joins the undo history), and Escape closes the list until the next `@`; these keys go no further, so the form's keys and the dialog's Escape do not act. Ctrl+Enter still posts. The text is `aria-autocomplete="list"`, with `aria-controls` and `aria-activedescendant` while the list shows.
- The composer passes the members, the writer left out.

**Plan gap, decided here.** The design draws no offer: it is the app's menu rows in the editor's frame, under the text, so neither the dialog nor the page's bottom edge cuts it. The Ask dialog's Question offers none: the brief names the composer.

**Tests.**
- `lib/mentions.test.ts`, `mentionOffer (ui_mention_offer)`: the query where mdref reads a mention, none after an address's, a path's or a second `@`, or past a space; the members by handle, then by name, ignoring case, at most 8; the edit, with and without a space after. Keep.
- `ui/MarkdownEditor.test.tsx`, `MarkdownEditor's member offer`: `Ask @pat` lists Pat Lee and Patch bot, the text naming the list and its active option; the arrows wrap; Enter writes `Ask @pat `, the caret at 9, the list gone; a name's word finds lead and a click writes `@lead `; Escape closes it and typing on keeps it closed, a new `@` offers again; blur closes it; Ctrl+Enter submits with it open; a field given no members offers none. Keep.
- Red with `BATON_GUARD_OFF=ui_mention_offer`: 4 of 39 failed, the query's, the edit's and the editor's two (`lane/c12-ui_mention_offer-red.log`).

**Checks.** typecheck clean; Vitest --maxWorkers=2: 107 files, 967 tests passed; build and check-bundle ok; guard-check: 163 cases as expected, `ui_mention_offer`'s two among them.

## Part 6c's specs: 129

`e2e/129-mentions.spec.ts`, desktop and phone:
- lead's note naming @pat (Pat Lee), @nobody and `` `@pat` `` shows one link, "@Pat Lee", to `/team?ws=PA&open=pat`, which opens there; @nobody and the code stay as typed;
- coord-1's note mentioning @lead on a ticket coord-1 filed shows under lead's FYI, "mentioned you at HH:MM", with the note's words, Open to the entry and Mark read, which clears it;
- typing `Over to @` in the composer lists impl-2 and Pat Lee, lead left out; `pa` narrows it to Pat Lee, the text naming it active; Enter writes `Over to @pat `; Escape closes the list for `@imp`, the text and its focus kept; the posted entry shows "@Pat Lee" and "@impl-2" as links;
- on a phone (`@phone`), `@Lee` finds Pat Lee by name, the option at least 44 pixels tall, and a tap writes `@pat `.

Keep. Red on a build with 303e539f's editor (no offer): the composer's two cases failed, on desktop and phone, and the tap's (`lane/c12-pw129-red.log`); the name and FYI cases passed there, their red being Vitest's `ui_mentions` and the server's guards. Green: 7 passed, `--workers=2`.

## Part 7: the README

Present state only (R114):
- Needs me's paragraph: You asked under Decide holds the decisions asked, never counted; under Answer the questions asked, an open one listed and not counted, an answered one counted until Accept (which closes a question ticket when its workflow allows), Reply or Reopen; FYI gains, for 7 days, what others write on tickets you filed and the entries that mention you; Mark read on a reply's or a mention's row clears that row and the workspace's older FYI rows (the coordinator's ruling).
- One count: Answer's answered questions under You asked count; FYI and You asked's other rows never do.
- The agent walkthrough: **Asking a question** (an `entry.append` question with its addressee, a question wait to hold the ticket, the answer addressed to the asker, and the web's Ask from any page), and **Mentions** (`@handle` outside code, at most 20 an entry, the event addressed to whom it mentions, FYI for 7 days, the name and the composer's offer on the web, `unknown_mention`, never a move).
- What `baton wait --addressed-to-me` wakes on gains answers to the agent's questions (`appendAudience`, `internal/entry/wait.go:130`) and the entries that mention it, as `baton wait --help` says.

A text-only change: nothing built or run.

## The captures

Lead's view, the owner's, in Slate light and Graphite dark at 1280 and 390, with the design's frames (`ask-1.html`, `ask-choices.html`) rendered at each width beside them, in the lane's `shots/` with its index: the Ask dialog's plain box from Needs me, its Workspace select (at All workspaces only), To, the Question with its Image button and About, a sheet on a phone, as ask-1's dialog; You asked under Answer with impl-2's answer, Accept, Reply and Reopen, and the open question not counted, as ask-choices question 1 B; FYI with a reply on a ticket lead filed and a mention, each with Open and Mark read; the quick-action button closed and open (New ticket `c`, Ask a question `q`) on the board, clear of the last card; a question with a stored picture whose words name "@Pat Lee"; the composer's offer after `Over to @` (coord-1, impl-2, Pat Lee, lead left out) and narrowed by `pa`. zz-screens: 84 passed (screens, screens-phone, screens-webkit).

**Found, not changed here.** You asked's open question row shows the question's words as written, so a question citing a picture shows its `![…](attachment:…)` reference as text; the row's words are the server's excerpt, as Answer's rows are. A follow-up for whoever owns the rows' words (the reply and mention rows' `@lead` is the decided plain handle).

## The final checks

- The whole Playwright suite (desktop, phone and webkit), `BATON_E2E_BUILD=1` on the first of six shards, `--workers=2`: 759 passed, 121 skipped (their other project), 1 failed: `p33-approve-next` counted every visible primary on the page, so the quick-action button (part 4, shown on Approve since R248) made two. It now counts inside `main`, as 27 and p18 do (a4e662e4); then p33, desktop and phone, 3 passed. Red: the shard (`lane/c12-pw-all-3.log`) and three repeats on each project before the change.
- Go: build, vet (needs, entry, mdref, api, app) and gofmt clean. Both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), `-timeout 30m`: internal/needs ok (41.3 s), internal/mdref ok, internal/api ok, internal/entry ok (61.7 s), internal/app ok (45.7 s).
- guard-check: ./internal/needs ./internal/entry ./internal/mdref on both engines, 140 cases in 3 packages, every case as expected; the web's, 163 cases as expected.
- gen-api, then check-api-drift: none, and no file changed. namescan (`go test ./tools/namescan`) ok.
- The web: typecheck clean (app and e2e), Vitest --maxWorkers=2 107 files, 967 tests passed, build and check-bundle ok.

## Commits

| Commit | What |
|---|---|
| da96d5b4 | The premise note. |
| 95d11c4d | Part 1: You asked holds the asker's questions; the question marker; `counts.answers`. |
| 851f5328 | Part 2: FYI's reply rows on tickets the person filed, 7 days. |
| 5eb54c7a | R243 on the server: `question` a built-in label; an agent's answers listed, not counted; the guard cases with the declaring package. |
| f0c022d5 | Part 3: Ask from anywhere, the Ask dialog and the `q` key. |
| facc57e4 | Part 4: the quick-action button. |
| cf3d7109 | R248: a workspace chosen first at All workspaces with none used; the header's Ask… opens the one Ask dialog. |
| 63bd59e8 | R249: the Ask dialog's question takes pictures, held until Ask, stored on the ticket the question lands on and cited by it. |
| 739b01f8 | The coordinator's rulings on R249: the Question's plain box, the Image button alone; a retry locked to the ticket the pictures went to; a held picture stored inserts no second reference. |
| 5395972b | The coordinator's ruling: a made question ticket locks About for the retry; no ticket is left without its question. |
| 85703c16 | Part 5: Needs me's rows: You asked under Answer with Accept, Reply and Reopen, Accept closing a question ticket when it may; FYI's reply rows with Open and Mark read. |
| 4f657b88 | R250 on the server: You asked's question rows at 600 bytes of their own, the question's words to 120 and the answer's to 160, without `by`, the waits or the cost line; at most 5 under each section. |
| 84f22768 | R250 on the web: You asked's row with no second read, Read all opening the question; one Retry under Answer; "Nothing to answer."; To locked with a made question ticket; spec 120's wait. |
| de592538 | The coordinator's rulings on R250's points: needs.get's fit cuts FYI first, then You asked's decisions and open questions, and rows that count last; `section=asked` lists answered questions first. |
| d8250221 | Part 6 on the server: `@handle` outside code mentions a member; `entry_mention` (08203), the event's `mentions` and its audience, so `baton wait --addressed-to-me` wakes; `unknown_mention` a warning. |
| 9e8431e0 | R254: `section=asked`'s cursor names its run, answered, open or decisions, and the key within it. |
| fa05c3a6 | Part 6b: an entry that mentions a person shows under its FYI for 7 days, never counted, once per entry, except where Answer or You asked shows it. |
| 303e539f | Part 6c, first half: an `@handle` naming a member shows as the member's name, linking to them on Team; FYI's mention rows open the entry and Mark read. |
| 194bc4b7 | Part 6c, second half: typing `@` in the composer offers the workspace's members; the keys or a click write `@handle `. |
| ad16d9cb | Part 6c's specs: 129, a mention's name and link, FYI's mention row and the composer's offer, desktop and phone. |
| 366857b3 | Part 7: the README's Needs me paragraph and count, asking a question and mentions from the CLI, and what wakes `baton wait`. |
| a4e662e4 | p33 counts the view's primary inside `main`; the quick-action button floats outside the view. |
| af6f0b75, 08dbf6f0, 73293416, 4c870117, a898ec5a, 4be44a28, f8049075, bc4d109a | The record alone: each part's commit added to this table. |
| fc57bb82 | The record alone: R249's Playwright runs as they ran, and the editor's chrome as a plan gap. |
| b48aabff | The record alone: R250, its measures, tests with red runs and checks. |
| f182ccf6 | The record alone: the fit's order and `section=asked`'s, measured before and after, with red runs. |
| 7c310812 | The record: the captures, the final checks and this table. |
| d3b20507 | The README: Mark read on a reply's or a mention's FYI row. |
| 67d0885f | Merge of phase-2-build (batch 12, 08202, rulings to R255). |
| c44d9252 | Review round 1: Accept's close pinned for an open item, another open question and an open finding. |
| 1d69b5f5 | Review round 1: a question row reads a cited picture as "(picture)". |
| 792e794f | Review round 1: the merge, the checks with counts, the mutants and the items applied. |
| bd3eda6e | Review round 1: this table names 7c310812, d3b20507 and the review's commits. |
| 258e94a2 | Review round 1 fold: Accept's stays-open toast in plain words; spec 128's close on a workflow whose move to done needs nothing. |
| 34979248 | Review round 1 fold: the @ offer opens in view at the window's foot; the offer's live region. |
| 2107d3bd | Review round 1 fold: `baton wait --addressed-to-me` says why it woke; `why` on `event.list` and `event.read` with `addressed_to=me`. |
| aa77a1dc | Review round 1 fold: the offer's text stays a text box, with no combobox role or `aria-expanded`. |
| a8a74b72 | Review round 1 fold: the README's `why` sentence applies with `--addressed-to-me`, as the help says. |
| 562a55e1 | The record: "Review round 1 fold", its red runs and checks; this table. |

## Review round 1

phase-2-build at b94604ff (batch 12 with 08202, rulings to R255) merged at 67d0885f: no file conflicted; gen-api changed nothing, then check-api-drift: none; `TestImportGraph` ok. Migrations 08202 and 08203 are distinct and in order; specs 124 to 129 and batch 12's 140 are distinct.

**The checks at 67d0885f.**
- Go, both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17), `-timeout 30m`, `-count=1`, every package in five groups: 3,590 passed, 0 failed, 4 skipped, none a PostgreSQL skip (`TestNeedsPartTimes` and `TestRecordedPages` run on demand, `TestWriteOpenAPI` is gen-api's, `TestRuntimeRoleCannotEditEvents/sqlite` is PostgreSQL's alone). Three packages run longer than ten minutes on their own (internal/identity 891 s, internal/decision 784 s, internal/ticket 605 s). `TestUpgradeFromSlice4World` takes slice 4's world through 08202 and 08203 and passes audit verify on both engines.
- The web: typecheck clean; Vitest `--maxWorkers=2` 109 files, 975 tests passed; build and check-bundle ok; guard-check 163 cases as expected.
- The whole Playwright suite (desktop, phone and webkit), six shards, `--workers=2`, `BATON_E2E_BUILD=1` on the first: 766 passed, 145 skipped (their other project or an on-demand capture), 0 failed.

**Mutants, each restored and proved with cmp.**
- A mention addressing a non-member (`internal/entry/mention.go`'s workspace test made always true): `TestMentions` fails on both engines, @rev-9 of PB addressed and not warned.
- The fit cutting counted rows first (Answer's rows cut before FYI's): `TestNeedsFitOrder` fails, "the fit cut a row that counts before FYI's and You asked's uncounted rows".
- The asked cursor without its run (`rowKey.Run` left out of the cursor): `TestYouAskedOrder` fails on both engines, "section=asked page 2: more 3 after 2 rows; want 2".
- Accept's close moving a ticket that holds other open work (`asked.tsx`'s check skipped): `AskedRows.test.tsx` fails, 1 of 9. Dropping an item, another open question or a finding alone from the check failed nothing; the three cases added at c44d9252 each fail then.

**Applied.**
- c44d9252: Accept's close is pinned for an open item, another open question and an open finding, as for a wait. Red: each with its term dropped, 1 failed of 12.
- 1d69b5f5: a question row reads a cited picture, `![…](attachment:…)`, whole or cut by the row's budget, as "(picture)" (`rowTitle`, `pictureWords`). Red without it: 1 failed of 49.

## Review round 1 fold

The coordinator accepted c44d9252 and 1d69b5f5. Each item below has a test that fails without it.

**1. The @ offer stays in view** (34979248). When the list of members first shows, or its length changes, `MarkdownEditor` scrolls it into view with block "nearest", before the active option's own scroll. Spec 129's "at the window's foot the offer opens in view, every member in it" sets three members and six notes, puts the composer at the window's foot, types "Over to @" and wants the listbox wholly in the viewport, its foot within the window, the text still focused. Red before the change: that case failed on desktop and phone (`toBeInViewport`); green: 17 passed (128 and 129, desktop and phone). Keep.

**2. Accept's close has an e2e** (258e94a2). Spec 128's "on a workflow whose move to done needs nothing, Accept closes the question ticket, and the toast says so" drops done's required fields from PA's workflow and adds backlog to done: Accept reads "You accepted impl-2's answer, and PA-n is closed: done." and the ticket is done. Spec 128's Basic case stays open. The case passed before any change, as Accept already closed; red with `accept()` never calling the close: 2 failed (desktop and phone); restored, proved with cmp. Keep.

**3. The stays-open toast names the field in plain words** (258e94a2). `closeChoice` names the state by its config label, else its name in plain words, and what its move needs in plain words with an article; a field named for its state says the rest, so `wont_fix_reason` on wont-fix reads "a reason", and several join as "x, y and z". Spec 128's Basic case wants "its move to won't fix needs a reason." Red: the `closeChoice` Vitest case, and 128's Basic case on desktop and phone. Keep.

**4. The offer's a11y** (34979248, aa77a1dc). While the list shows, the text names it (`aria-controls`) and the member the keys are on (`aria-activedescendant`), with `aria-autocomplete="list"`; a polite live region (`mention-offer-status`) says "2 members to mention: Pat Lee, @pat" and follows the keys. The fold first made the textarea a combobox with `aria-expanded`; ARIA in HTML allows a textarea no combobox role, so the coordinator ruled them out and aa77a1dc drops both: the text stays a text box, and spec 129 reads it by its textbox role alone. Vitest: the live region's case, red before 34979248 (with item 3's, 4 failed of 31); the text box's case, which wants no role and no `aria-expanded` while the list shows and the two references gone once it closes, red on 2107d3bd's source (1 failed of 18), green at aa77a1dc (18 of 18). Keep both.

**5. `baton wait` says why it woke** (2107d3bd, a8a74b72). Compact events carry no payload, so the CLI cannot tell a question from a mention: `event.list` and `event.read` give each event `why` with `addressed_to=me` (`internal/feed/why.go`): a question to you or your role, an answer to your question, a mention, an assignment; else your ticket, a decision, a wait, an item or a proposal. The line ends ": why", and `--json` carries it; the help and the README say it applies with `--addressed-to-me`. gen-api then check-api-drift: none. `TestWaitSaysWhy`: a question, an answer, a mention and an assignment, each waking one wait; red with `why` switched off in `read.go` ("woke on [entry.appended: ]"). `TestWaitWhyREADME`: the README's sentence and the help agree; red before a8a74b72. Keep both.

**6. Red runs for specs 124 and 125**, the head's specs against a build without their part: a `git archive` of the base, its web built and embedded in its own `baton`, run with `BATON_BIN` and `BATON_E2E_UI=direct`, desktop and phone, `--workers=2`.
- 124 at f0c022d5^ (no part 3): 6 failed of 6, each on `getByTestId('ask-dialog')` not found: `q` opens nothing.
- 125 at f0c022d5 (no part 4): 5 failed of 5, each on `getByTestId('quick-actions')` not found.

**The checks at a8a74b72.**
- Go: build, vet (cli, entry, feed, api) and gofmt clean; namescan ok; gen-api, then check-api-drift: none, and no file changed.
- internal/cli (91 tests), internal/entry (39), internal/feed (27) and internal/api (18), both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17), `-count=1`, `-timeout 30m`: all ok (108.2 s, 173.0 s, 156.4 s, 12.1 s).
- guard-check for the same four packages, both engines: 196 cases in 4 packages, every case as expected.
- The web: typecheck clean (app and e2e); Vitest `--maxWorkers=2` 109 files, 981 tests passed; build and check-bundle ok; guard-check 163 cases as expected.
- Playwright, 65 spec files: 124 to 129, p33, and 125's neighbours (every spec naming primary, boundingBox, elementFromPoint, sendbar or sticky, with the notices, the app bar, the keys and Ask), desktop and phone, six shards, `--workers=2`, `BATON_E2E_BUILD=1` on the first: 405 passed, 49 skipped, 0 failed.
