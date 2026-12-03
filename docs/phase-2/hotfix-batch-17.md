# Hotfix batch 17: an entry's words on one line are plain text; the workspace a new ticket goes to is a field (BAT-91, BAT-92, R283)

Product-wide (R147): every operator's people see plain one-line words and the Workspace field.

## Premise

Confirmed at 136bb2a4, only what this batch changes.

**BAT-91.** `plainText` (`web/src/lib/markdown.ts:487-496`) is a chain of regexes: it drops every `*`, `_`, `` ` ``, `~`, `>`, `#` and `|` anywhere, so `may_approve` reads "mayapprove", and a picture reads "image: alt". `pictureWords` (`web/src/lib/needs.ts:255-258`) turns a cited picture, whole or cut, into "(picture)" and leaves every other mark as typed. The places that draw an entry's words on one line (a grep of `what`, `text`, `excerpt` and `latest` across `web/src`):

| Place | Words | Plain now |
|---|---|---|
| Needs me's row title, `rowTitle` for a question (`needs.ts:248-249`, drawn at `pages/needs/rows.tsx:234`, every section and You asked) | the question | no: `pictureWords` only |
| `AnswerLine`'s closed line (`rows.tsx:306-310`) | the answer | no: raw |
| `LatestLine` (`rows.tsx:341`) | the newest entry since the question | no: raw |
| A reply or mention row's line, and its title when the ticket's title is missing (`rows.tsx:673`, `:681`) | the entry | no: raw |
| The ticket's bar for a waiting answer, `firstWords` (`pages/needs/asked.tsx:177-184`, drawn at `pages/ticket/AskedBar.tsx:45`) | the question | no: `pictureWords` only |
| The composer's "asked you" line (`pages/ticket/Composer.tsx:585`) | the question | no: raw |
| Add wait's Question options (`pages/ticket/AddDialogs.tsx:132`) | the question | no: raw |
| The stream's collapsed line (`pages/ticket/Stream.tsx:924`), the entry menu's lines and options (`pages/ticket/EntryMenu.tsx:127`, `:130`, `:168`, `:283`, `:308`, `:330`), the composer's answering line (`Composer.tsx:379`) | the entry | yes, through `plainText` |
| Redact's earlier versions (`components/RedactDialog.tsx:307`) | an earlier version of a field | left as typed: what a redaction removes is the text whole, an address's words included |

Not an entry's words, so left: a decision's question (`rowTitle`'s default and `CheckRowView`), a wait's or approval's ticket title, a proposal's words. `ReviewStep`, `TicketPeek` and the stream's card draw an excerpt as Markdown, not on one line. On its ticket the entry draws its Markdown whole (`Stream.tsx:668`), unchanged.

**BAT-92.** Layout (`web/src/components/Layout.tsx:55-61`) takes the workspace shown as the page's, else the one used last, else the person's only one; `choice` (R248's choose-first select) exists only when none of those does. So at All workspaces with a workspace remembered, `create` (`:93`) goes straight to that workspace's New ticket page and Ask (`:141-142`) opens with `ws` set and no list: the Ask dialog shows its Workspace select only when given `workspaces` (`components/AskDialog.tsx:186-201`). New ticket (`pages/NewTicket.tsx:50-51`, `:275-292`) has no Workspace field; its workspace is the path's. The route keeps the page mounted across a change of `:ws` (`App.tsx:48`). `workspaceChoice` (`lib/ask.ts:83-88`) gives the workspaces where the person may file (access admin or member), the one used last chosen.

**Plan.**
1. One helper, `plainText`, rewritten on the renderer's own parse (markdown-it, as the ticket reads the text): a fence's and a code block's lines, a code span's words, a link's words, a host-marked path, "(picture)" for a picture; quote, heading and list marks and emphasis marks go; a word's own underscores and asterisks stay, as the parser keeps them. A picture or a link cut at the end by the server's budget reads "(picture)" or its words; a text cut inside a fenced block reads its lines. `pictureWords` goes; `rowTitle`, `firstWords` and every place above marked "no" use `plainText`.
2. New ticket: a Workspace select at the top of its form, among `workspaceChoice`'s workspaces, shown with two or more; it starts at the page's workspace. A change goes to that workspace's New ticket page (replacing the history entry); the title, goal, description and the pictures held for it stay; type, priority, labels, assignees, fields, the start state and the template start again.
3. Layout: at a page that names no workspace, Ask gets the list and the one used last (or R248's first), so its select shows; on a ticket it asks there, as now; New ticket goes to the remembered workspace's page, where the select shows; with nothing remembered R248's choose-first stays. With one workspace to file in, neither select shows.

**R284's premise** (the lane's questions, ruled; confirmed at f64699af). Layout computes `choice` only at a page that names no workspace (`Layout.tsx:62`), so on a workspace's own pages Ask gets `ws` and no list. The Ask dialog focuses its Workspace select whenever it is given the list (`AskDialog.tsx:166`). `workspaceChoice` (`lib/ask.ts:83-88`) gives `start` as the one used last, else the first, and cannot say which. `questionTitle` (`lib/ask.ts:33-40`) strips marks at a line's start with a regex: a question that opens with a fence is titled "```". Every caller of `AskContext.ask` on a ticket passes its key (`pages/Ticket.tsx:154`, `:569`), so "not opened on a ticket" is "no ticket passed".

**R284's plan.**
4. `workspaceChoice` takes the wanted workspaces in order (the page's, then the one used last) and says whether one was chosen. Layout computes it on every page and passes the list whenever Ask isn't opened on a ticket; the select starts at the page's workspace, else the one used last, else the first, and takes the first focus only when none was chosen (R248); else To does.
5. `questionTitle` takes the first line of the question's plain words (`plainText` with its `lines` option), a picture's reference left out (R249), cut to 200.

**Verification standard.** Each behavioural claim has a test red on the base (lane/baton-before, built at 136bb2a4 with its UI, or the base source) and green on the batch's; the checks the brief names, each gated on the machine's load.

## Parts

Red and green runs are in the lane's scratch directory (`lane/`).

**1. BAT-91: plain words on one line** (dc39b2ba). `plainText` (`web/src/lib/markdown.ts`) reads the text with the renderer's own parse: a fenced or indented block's lines, a code span's words, a link's words, a host-marked path, "(picture)" for a picture whole or cut; quote, heading and list marks and emphasis marks go; a word's own underscores and asterisks stay. `pictureWords` is gone. Every place marked "no" in the premise's table uses it: the question row's title (`rowTitle`), `LatestLine`, `AnswerLine`, a reply or mention row's line and fallback title, You asked, the ticket's bar (`firstWords`), the composer's asked line and Add wait's Question options.
- Vitest: `plainText.test.ts` (fenced, cut inside a fence, quote, heading, list, emphasis, in-word underscores and asterisks, code span, link, host path, picture whole and cut, escapes and entities); `needs.test.ts` (`rowTitle` on the owner's shape; its link and code-span case now reads R283's words); `AskedBar.test.tsx` (`firstWords` on a fenced question). Red: 9 failed on the base source (`red-vitest-plain.txt`).
- The escape and entity case was green before the change: markdown-it's text_join merges them into text. It stays as a guard.

**2. BAT-92: the workspace is a field** (72c6875a). New ticket has a Workspace select at the top of its form, among the workspaces where the person may file, shown with two or more; a change goes to that workspace's New ticket page with the title, goal, description and held pictures; type, priority, labels, assignees, fields, the start state and the template start again. Layout's New ticket goes to the page's workspace, the one used last, or the only one to file in; with none, R248's choose-first select.
- Vitest: `Layout.test.tsx`, `NewTicketWorkspace.test.tsx` (shown, hidden with one, the draft carried). Red: 5 of 8 failed with the base `Layout.tsx` and `NewTicket.tsx` (`red-vitest-workspace.txt`).

**3. R284** (dfbee664). `workspaceChoice(memberships, ...wanted)` gives `chosen`; Layout passes the list to Ask whenever it isn't opened on a ticket, workspace pages included, with `chooseFirst` when none was chosen; the Ask dialog's first focus is the Workspace select only then, else To. `questionTitle` is the first line of `plainText(text, { lines: true })`, a picture's reference left out.
- Vitest: `ask.test.ts` (`workspaceChoice` with wanted and chosen; `questionTitle` on a fenced, a quoted and a picture-led question), `Layout.test.tsx` (All workspaces with and without one used, a workspace's board and `?ws=`, a page the person only reads, a ticket), `AskDialog.test.tsx` (first focus with and without a workspace chosen). Red: 6 failed before the change (`red-vitest-r284.txt`); green 97 in 6 files (`green-vitest-r284.txt`).

**Spec 136** (`web/e2e/136-plain-words-workspace-field.spec.ts`), desktop and phone:
- a question that starts with a fenced block reads plain in You asked, in ana's Answer row and in the ticket's bar once answered; on its ticket it draws a code block, and neither Needs me nor the ticket scrolls sideways;
- New ticket from Needs me at All workspaces: the select at the one used last, a change keeps the title and description, the ticket made in Project B;
- Ask from Project B's board starts its select at Project B, and from All workspaces at the one used last, To focused both times; the question ticket is made in Project B, titled "Three levels: …" with no fence marks;
- a person with one workspace sees neither select.
Red: on lane/baton-before (136bb2a4), 6 failed (the fenced test, New ticket and Ask, each desktop and phone), the one-workspace test passed as a guard (`red-136.txt`). On lane/baton-p1 (72c6875a, before R284), the Ask test failed on desktop and phone: no Workspace select on the board (`red-136-r284-p1.txt`). Green on lane/baton-final: 15 passed, 1 skipped (`green-136-final.txt`).

**The fenced block on its ticket.** The entry draws its Markdown whole, unchanged: the block's long line scrolls sideways inside its own box (overflow-x auto, white-space pre; scrollWidth 1671 against 708 at 1280 and 278 at 390), the same before and after. The page itself does not scroll sideways at 390, on the ticket or on Needs me (spec 136). A probe that widened every `pre` to its content still left the page at 390 against 390 (`probe-sidescroll.txt`): an ancestor keeps the page from scrolling, so this check catches page-wide overflow only.

## Deviations

- Ruled by R284 (accepted as built): switching New ticket's workspace keeps the goal and the held pictures with the title and the description; with one workspace to file in, New ticket goes straight to it; Redact's earlier versions stay word for word; two in-word asterisks on one line pair as emphasis, as CommonMark reads them (one alone stays).
- `questionTitle` keeps "the first line" (R249): a question whose first paragraph wraps onto a second line is titled with its first line, as before. `plainText`'s `lines` option exists for it alone.
- Captures added to the brief's: 06b, Ask from a workspace's board (R284); 07-a and 07-b, the coordinator's decision pictures.

## Mutants

Each applied to the committed source, its killer run, then restored and compared with HEAD by `cmp` (`lane/mutants.txt`).

| Mutant | Killer | Result |
|---|---|---|
| the question row's title back to raw words (`rowTitle` returns `r.what`) | `needs.test.ts` | 2 failed |
| the helper strips in-word underscores | `plainText.test.ts` | 3 failed |
| Layout passes no list (`workspaces={undefined}`) | `Layout.test.tsx` | 3 failed |
| the switch drops the title (`setTitle('')` in New ticket's reset) | `NewTicketWorkspace.test.tsx` | 1 failed |
| `questionTitle` back to the raw first line | `ask.test.ts` | 2 failed |

Spec 136 would also kill the first, third, fourth and fifth (its fenced, Ask, New ticket and title steps); not run per mutant.

## Captures

`lane/shots/INDEX.md` lists each picture and whose view it is: lead's, in Project A and Project B. The after set, from lane/baton-final, includes the coordinator's decision pictures 07-a (fenced block first) and 07-b (question first), each in a fresh world where lead's only open question is unanswered.

## Checks

On dfbee664's source, each gated on the load wait (threshold 16). lane/baton-final was built from it after `npm run build`.

| Check | Result | Log |
|---|---|---|
| `npm run typecheck` | exit 0, no errors | `lane/tc-r284.txt` |
| Vitest, full, `--maxWorkers=2` | 116 files, 1033 passed | `lane/check-vitest.txt` |
| `npm run build` | exit 0, bundle check passed | `lane/build-final.txt` |
| `npm run guard-check` | 163 cases as expected | `lane/check-guard.txt` |
| `go build ./cmd/baton` to lane/baton-final | exit 0 | `lane/gobuild-final.txt` |
| Playwright on lane/baton-final, desktop and phone, `--workers=2`: 03, 47, 48, 54, 58, 117, 123, 124, 125, 126, 127, 128, 131, 132, 134, 135, 136, p01, p33 | 107 passed, 20 skipped, 0 failed | `lane/check-playwright.txt` |

The specs that open Ask (the q key, the + button) and say where the focus or a field is: 124 (To focused, at `/?ws=PA`), 126 (Workspace focused at All workspaces with none used), p01 (To focused on a ticket); 125, 127 and 131 open it at `/?ws=PA` or on a ticket. All pass.

## Commits

| Commit | What |
|---|---|
| 0e0637b8 | the premise |
| dc39b2ba | BAT-91: an entry's words on one line are plain text |
| 72c6875a | BAT-92: the workspace a new ticket goes to is a field |
| f64699af | phase-2-build merged (R284) |
| dfbee664 | R284: Ask's Workspace select whenever not on a ticket, To first when one is chosen; a question ticket's title in plain words |
| (this commit) | the record |

## Review round 1 and its fold

The review's findings and the coordinator's answers are R286. S1 was applied by the reviewer at 1d5c13e5; its S2 attempt (f2de6427) stripped marks from uncut words too and was reverted at 09421802. The fold's evidence is in `fold/`, beside the review's in `review/`.

### Findings, fixes and tests

| Finding | Fix | Test | Red run |
|---|---|---|---|
| S2: a row cut inside bold text or a code span kept the opening mark ("We must **decide by Friday …") | `plainText` takes `cut`. When the words were cut, the last run of words drops an opener left open: `*` or `_` once to three times, `~~`, or one to three backticks, at a word's start, with no close after it. The runs are bounded and the look ahead stops at the first close. | `plainText.test.ts`: the opener goes when cut, in the last run only; `needs.test.ts` (the row's `truncated`); `AskedBar.test.tsx` (`firstWords`' cut) | base: 5 failed, 19 passed (`fold/red-plaintext.txt`); with the feed removed from `needs.ts` and `asked.tsx`: 2 failed (`fold/red-callers.txt`) |
| N1: the cut picture mark misfired on uncut words ("Wow![ really" read "Wow(picture)") | the cut picture and cut link marks are read only when cut | `plainText.test.ts`: "Wow![ really", "![lo" and a cut-looking link stay as typed when not cut; "Pass *args and **kwargs" and four more keep every mark | base: in the 5 above |
| N2: a typed `/w/PV/new` for a workspace the person only reads showed the select at another workspace's name | the select shows with nothing chosen ("Choose a workspace…"), even with one workspace to file in, and under it: "You only read Project V. Choose a workspace to file in." With none to file in, the page says "You only read Project V." alone. Create is disabled, and the form refuses to send from the keyboard, until one is chosen. | `NewTicketWorkspace.test.tsx`: the select, the words, Create disabled, a keyboard send makes no call, choosing Project B enables Create and keeps the title; the one and none cases | base: 2 failed, 3 passed (`fold/red-n2.txt`) |
| N3: no test pinned the replace on a switch | none needed | `NewTicketWorkspace.test.tsx` mounts on the browser's history; its length is unchanged after each switch | with `replace: true` removed: 1 failed, "expected 2 to be 1" (`fold/red-n3.txt`) |
| N4: a question opening with a table got its first cell as the title | in lines mode, a table row's cells join with spaces | `plainText.test.ts` (lines); `ask.test.ts`: the title is the first row, "Level Rows" | base: in the 5 above |
| N5 (declined) | nothing changed | | |
| Before the batch: someone who only reads every workspace still got + and q | `canStart` needs a workspace to file in; the shortcuts help lists c (New ticket) and q (Ask) only then. The help names New ticket's key as c; + is the Quick actions button. | `Layout.test.tsx`: no + (the Quick actions stub), q and c do nothing, the help offers neither; with one to file in, + shows and the help lists both | base: 1 failed, 7 passed (`fold/red-canstart.txt`) |

`plainText` is fed `cut` from:
- `lib/needs.ts` (`rowTitle`, the row's `truncated`);
- the needs rows in `pages/needs/rows.tsx`: the answer's line, the newest entry's line, and a reply row's title and words, each from the row's `truncated`;
- `firstWords` in `pages/needs/asked.tsx` (its `cut`, the row's `truncated` from the ticket's bar);
- `EntryMenu.tsx`: the subject, the Moves picker, the two resolution selects and the answer candidates, each from its excerpt's `truncated`;
- `Stream.tsx`'s collapsed line;
- `Composer.tsx`'s target (its `Pick` gains `truncated`) and named question;
- Add wait's question option.

`questionTitle` reads words the person typed, never cut. A needs row has one `truncated` for its words, its answer's and its newest entry's, so each of the three is read as cut when any was.

Cost, on lines of 30 to 33 KB of openers (`fold/probe-timing.txt`, a probe since removed): the cut adds at most 0.9 ms to the parse.

### Mutants

Each applied to the committed source, its killer run, then restored and compared by `cmp`.

| Mutant | Killer | Result | Log |
|---|---|---|---|
| the cut gate removed (`if (end?.run)`), so uncut words lose marks | `plainText.test.ts`, `needs.test.ts`, `AskedBar.test.tsx` | 5 failed | `fold/mutant-cutgate.txt` |
| N2's Create neither disabled nor refused on a send | `NewTicketWorkspace.test.tsx` | 2 failed | `fold/mutant-n2-create.txt` |
| N2's Create's `disabled` alone removed | `NewTicketWorkspace.test.tsx` | 2 failed | `fold/mutant-n2-attr.txt` |
| N2's refusal on a send alone removed | `NewTicketWorkspace.test.tsx`: the keyboard send made one call | 1 failed | `fold/mutant-n2-guard.txt` |
| `canStart` back to `!!ws` | `Layout.test.tsx` | 1 failed | `fold/mutant-canstart.txt` |
| the help not told `canStart` | `Layout.test.tsx` | 1 failed | `fold/mutant-help.txt` |

### Captures

The reviewer's two rows, recaptured on fold/baton-fold with the review's probe (`review/probe-cut.spec.ts`, run as given and removed): lead's You asked on Needs me, Slate light, at 1280 (`fold/shots-cut/cut-you-asked-desktop.png`) and at 390 (`fold/shots-cut/cut-you-asked-phone.png`). The rows' words (`fold/shots-cut/cut-rows-*.txt`) now read "We must decide by Friday whether the summary row …" and "Should the export run baton export --level summary …", with no `**` or backtick.

### Checks

On 9edb5bb7's source, each gated on the load wait (threshold 16). fold/baton-fold was built from it after `npm run build`.

| Check | Result | Log |
|---|---|---|
| `npm run typecheck` | exit 0, no errors | `fold/check-typecheck.txt` |
| Vitest, full, `--maxWorkers=2` | 116 files, 1041 passed | `fold/check-vitest.txt` |
| `npm run build` | exit 0, bundle check passed | `fold/check-build.txt` |
| `npm run guard-check` | 163 cases as expected | `fold/check-guard.txt` |
| `go build ./cmd/baton` to fold/baton-fold | exit 0 | `fold/gobuild-fold.txt` |
| Playwright on fold/baton-fold, desktop and phone, `--workers=2`: 03, 47, 48, 54, 58, 117, 123, 124, 125 | 38 passed, 8 skipped, 0 failed | `fold/check-playwright-1.txt` |
| the same: 126, 127, 128, 131, 132, 134, 135, 136, p01, p33 | 69 passed, 12 skipped, 0 failed | `fold/check-playwright-2.txt` |

Together, 107 passed and 20 skipped, as on lane/baton-final.

### Commits

| Commit | What |
|---|---|
| 583ceb0f | phase-2-build merged (R286) |
| 3c072298 | N4: a table row's cells join with spaces in lines mode |
| 986d993a | S2 and N1: a cut row drops a dangling mark; uncut words keep theirs |
| 9a758c05 | N3: a test pins that a workspace switch replaces the history entry |
| 8b4e1a71 | N2: New ticket typed for a workspace the person only reads |
| 9edb5bb7 | + and q need a workspace to file in |
| (this commit) | the record of round 1 and its fold |

## Part B: a question's own words first (R288)

Product-wide (R147): every operator's people read a question's own words first on its one line.

### Premise

Confirmed at 8fa371c0 (phase-2-build's 31673da8 merged), only what Part B changes.

**The server.** A question's Needs me row is built in one place, `questionRow` (`internal/entry/needs.go:371-372`), its `what` the whole body (`SELECT e.body`, `:164`, `:268`). Answer (`:78`) and You asked (`:242`) build through it, and so do `owed.list` (`internal/needs/owed.go:51`) and the digest's owed rows (`internal/digest/digest.go:185`). `fitRow` (`internal/needs/needs.go:287`) cuts `what` to the row's room and `fitAsked` (`:370`, `:380`) to 120 bytes, from the body's start: a leading fence's words survive, the question does not. An entry row's `excerpt` (`internal/entry/fit.go:65-72`) is the body's first 400 characters (`model.go:155`, `:164`) on one line, every run of white space one space; `open_questions` (`source.go:131`) and `entry.list` carry it.

**The web.**

| Place | Reads | Has the whole text |
|---|---|---|
| `rowTitle` for a question (`web/src/lib/needs.ts:251`), every section and You asked | the row's `what` | no: the server's cut |
| The ticket's bar, `firstWords` (`pages/needs/asked.tsx:178`, drawn at `pages/ticket/AskedBar.tsx:45`) | the You asked row's `what` | no |
| `questionTitle` (`web/src/lib/ask.ts:38-41`) | the words typed in Ask | yes |
| The composer's asked line (`pages/ticket/Composer.tsx:585`, its questions from `pages/Ticket.tsx:490`) | an open question's `excerpt` | no: one line, its line breaks gone |
| Add wait's Question options (`pages/ticket/AddDialogs.tsx:26-29`, `:139`) | an open question's `excerpt` | no |
| The stream's collapsed line (`Stream.tsx:924`), the entry menu's lines (`EntryMenu.tsx:127`, `:130`, `:168`, `:283`, `:308`, `:330`) | an entry's `excerpt` | no |

**Deviation from the brief's step 3.** The composer's asked line and Add wait's options hold only the excerpt, whose lines are already joined, so no line rule can order it on the web. The server orders a question's body before it makes the excerpt, as it does for `what`, and the web draws both as they come. Known limit: the excerpt reads the body's first 400 characters, so a block longer than that before the question still hides the question there, as before.

**Plan.**
1. `mdref.OwnWordsFirst` (`internal/mdref/ownfirst.go`) and `ownWordsFirst` (`web/src/lib/markdown.ts`), one corpus (`internal/mdref/testdata/ownfirst.json`) read by both tests. A fence opens on a line of at most three spaces, then three or more backticks (with no backtick after them) or tildes, and closes on a line of at most three spaces and the same character, at least as many, or at the end. A quote line starts with at most three spaces and `>`. Every other line is the question's own. The own lines come first, each run of them a paragraph, then the blocks, each whole, in order. A line's closing CR goes. With no own words, or no block, the text comes back as given.
2. `questionRow`'s `what` is the ordered body; `excerptOf` orders a question's body before it joins its lines. The API reference's `needs.get`, `owed.list` and `entry.list`, and the `doc:` tags of `OwedRow.What` and `EntryRow.Excerpt`, say so.
3. `questionTitle` reads `ownWordsFirst`'s text.
4. Spec 136's first case asks the owner's shape: You asked, the addressee's Answer row and the ticket's bar once answered lead with the question's line.

**Verification standard.** Each claim with a test red on the base source (8fa371c0) or on lane/baton-final (batch 17 before Part B) and green after; each mutant killed; the checks the brief names, each gated on load.

### Fixes and tests

1. **One rule, two codes** (09710b8c). `mdref.OwnWordsFirst` and the web's `ownWordsFirst` read one corpus, `internal/mdref/testdata/ownfirst.json`, 20 cases: the brief's eleven (the owner's shape, a quote first, several blocks, an unclosed fence, a fence inside a quote, only a quote, only a fence, none, CRLF, indented fences, a picture in each part) and their neighbours. `TestOwnWordsFirst` (mdref; keep) and `ownWordsFirst.test.ts` (keep). Red: each case's result came back as given (`lead/red-go-ownfirst.txt`; Vitest 16 of 35 failed, `lead/red-vitest-ownfirst.txt`).
2. **A question ticket's title** (d720aacc). `questionTitle` reads `ownWordsFirst`'s text. `ask.test.ts`'s R288 case (keep) holds a fence then a question, a tilde fence and a quote then a question, and a question that is only a fence; the R284 case's fence-then-question line moved into it, with the question line as its title. Red with `ask.ts` at 09710b8c: 1 of 13 failed, the title `Three levels: the **summary** row.` (`lead/red-vitest-questiontitle.txt`).
3. **The server orders before it cuts** (15718443). `questionRow`'s `what` is `mdref.OwnWordsFirst` of the body, so Answer, You asked, `owed.list` and the digest's owed rows, which all build through it, keep the asker's own words through the cut. `excerptOf` orders a question's body before it joins its lines, so `ticket.get`'s `open_questions` and `entry.list` lead with them too; the composer's asked line and Add wait's Question options draw that excerpt, so they need no web change. `TestQuestionOwnWordsFirst` (needs; keep), both engines, the owner's shape: lead's You asked row, impl-1's Answer row and `owed.list` row, and the open question's excerpt lead with the question line; the entry's body stays as written. Red on SQLite at 8fa371c0's source: the You asked row read the fence (`lead/red-go-needs-ownfirst.txt`); with `questionRow` alone ordered, the excerpt still read it (`lead/red-go-needs-excerpt.txt`). The API reference's `entry.list`, `owed.list` and `needs.get` rows, and the doc tags of `OwedRow.What` and `EntryRow.Excerpt`, say what they hold; `api/openapi.json` and `web/src/api/schema.d.ts` are regenerated.
4. **Spec 136** (5581f253). Its first case, the owner's shape, reads the question line first in You asked, in ana's Answer row and in the ticket's bar once answered (`“Which level should the accounts file start from?” · `), and its ticket still draws the block before the question; the Ask case's ticket is titled with the question line. Red on lane/baton-final: 4 failed (both cases, desktop and phone), 4 passed, 8 skipped (`lead/red-136.txt`). Green on lead/baton-lead: 8 passed, 8 skipped (the captures) (`lead/green-136.txt`).

Known limit, as the premise says: an excerpt reads the body's first 400 characters, so a block longer than that before the question still hides it in the composer's asked line and Add wait's options.

Known limit, from review round 2: the rule reads lines, not list items. A fence opened on a list item's own line (the item's `-`, then the fence's backticks) is no fence to it, so the fence's closing line opens one that runs to the end and holds the question: the question keeps its place, as written, and with a block before the list the blocks come after the item's first lines. The corpus pins it ("known limit: a fence opened on a list item's line …"), with eleven more cases from the review: a heading and a list among the own lines, a fence on its own line inside a list item, `>` with no space, a nested quote, four backticks with an info string, text before a fence on its line, backticks with a backtick after them, a tilde fence's info holding backticks, and a close ending in white space or indented four spaces.

### Mutants

Each restored from its copy and proved with `cmp` (`lead/mutants/`).

| Mutant | Result |
|---|---|
| The server cuts before it orders: `questionRow` orders the body's first 120 bytes | Killed by `TestQuestionOwnWordsFirst` (SQLite): the You asked row reads the fence |
| The web helper ignores `~~~` fences: `FENCE_OPEN` and `FENCE_CLOSE` read backticks only | Killed by `ownWordsFirst.test.ts` (several blocks, a tilde fence first, only blocks and blank lines) and `ask.test.ts`'s R288 case |
| `questionTitle` without the helper | Killed by `ask.test.ts`'s R288 case |

### Captures

`lead/shots/INDEX.md`, lead's view in Project A, Slate light unless named, each read: You asked holding the owner's shape (a fence, then the question) at 1280 and 390, framed as the decision's 07-b and reading as it does; the ticket's bar once answered at 1280; Graphite dark You asked at 1280.

### Checks

On 5581f253's source, each gated on the load wait (threshold 16).

| Check | Result | Log (`lead/`) |
|---|---|---|
| `gofmt -l internal` | none | |
| `go build ./...`, `go vet ./...` | exit 0 | `check-vet.txt` |
| `check-api-drift.sh` | none | |
| `go test` internal/needs, internal/mdref and internal/entry, both engines | mdref and entry ok; needs failed once, `TestNeedsUnderLoad/postgres/section` answering 500 at load 14 | `check-go-both.txt` |
| `TestNeedsUnderLoad`, both engines, `-count=3` | 3 of 3 passed | `check-go-underload-rerun.txt` |
| `go test ./internal/needs`, both engines, again | ok, 112 PASS lines, 0 FAIL | `check-go-needs-rerun.txt` |
| `guard-check.sh ./internal/needs`, both engines | 51 cases as expected | `check-guard-needs.txt` |
| Web typecheck | exit 0 | `check-typecheck.txt` |
| Vitest `--maxWorkers=2` | 117 files, 1064 tests passed | `check-vitest.txt` |
| `npm run build`, then `go build ./cmd/baton` to lead/baton-lead | exit 0 | `check-npm-build.txt`, `gobuild-lead.txt` |
| Web guard-check | 163 cases as expected | `check-web-guard.txt` |
| Playwright on lead/baton-lead, desktop and phone, `--workers=2`: 03, 47, 48, 54, 58, 117, 123 to 128, 131, 132, 134, 135, 136, p01, p33 | 131 tests: 111 passed, 20 skipped, 0 failed (127 at lane/baton-final, before the phase-2-build merge) | `check-playwright.txt` |

Deviation: the brief names internal/needs and internal/mdref; internal/entry runs too, since `excerptOf` changed.

### Commits

| Commit | What |
|---|---|
| 09710b8c | One rule, two codes: `mdref.OwnWordsFirst`, `ownWordsFirst`, the shared corpus; the premise |
| d720aacc | `questionTitle` takes the question's own words first |
| 15718443 | The server orders a question's words before it cuts them: `questionRow`, `excerptOf`, the API reference and doc tags |
| 5581f253 | Spec 136 reads the owner's shape with its question line first |
| This commit | Part B's record |

## Review round 2 and its fold

R290. The fold merged phase-2-build at 1868d5f4 and worked on its source. Logs are in `fold2/`.

### Applied by the review, accepted

| Commit | What |
|---|---|
| 83d405d7 | Twelve more cases in the own-words-first corpus, one of them a known limit (a fence opened on a list item's own line) |
| 01f6cc38 | A test pins that entry.list orders a question's words and leaves a note's as written |
| 03987921 | q and + on a ticket of a workspace the person only reads open Ask with a workspace to choose (R286) |
| f94db253 | An FYI reply or mention row of a question leads with its own words (R288) |

### Fixes and tests

1. **A question's excerpt is ordered before it is cut** (4318b2ac). `loadDetails` (`internal/entry/model.go`) reads a question's body up to 4,000 characters (`questionChars`); other entries keep 400 (`excerptChars`). `excerptOf` (`internal/entry/fit.go`) orders a question's words, puts them on one line, keeps 400 characters and marks the cut; `more` also says the body runs past what was read. A note's excerpt takes the code path it took before. The four callers: entry.list's rows and `ticket.get`'s open rows take the new excerpt; entry.get reads the body whole; `entry.set_state` reads only the author and closer. A row's refs come from its excerpt, and `makeRow` fits each row to `RowBudget`, so the budgets hold.
   - `TestQuestionExcerptOrderedBeforeCut` (needs, both engines; keep): a 380-character fence, then the question. The open question's excerpt and its entry.list row lead with the whole question, then the block, and are marked cut. Red at 1868d5f4, both engines: both rows read `Which level should t ``` refund …` (`fold2/red-go.txt`).
   - `TestExcerptOrderedThenCut` (entry, internal; keep): a question with a block of 887 characters keeps its own words first, at most 400 characters with no trailing space, marked cut. A short question is whole and not marked. A note's excerpt is its first 400 characters on one line, marked cut. Red at 1868d5f4: the long question's excerpt ran past 400 characters and was not marked.
   - Part B's known limit moves from 400 to 4,000 characters. A block longer than 4,000 characters before a question still hides the question in an excerpt.
2. **A read past its limit answers 503, retryable** (d4fe27bf). Once the read's deadline passes, database/sql ends the transaction itself, so `ReadCmd.Read`'s rollback after a part ran out, and a late COMMIT, both answered `sql.ErrTxDone`, which `readErr` made 500 internal.
   - After a part has run out, the rollback's `sql.ErrTxDone` is no error, and the read keeps what it read (R225).
   - An error that a read meets after its own deadline is marked late (`lateError`, in `Read` and in stages 1 to 2a). `readErr` answers a late error 503 busy, as `classify` does for a write past its time-out. `classify` and its guard in write.go are unchanged.
   - No guard is added, and `read_detach` and `read_parts` keep their meaning: with `read_detach` off, the read runs on the caller's context, whose own deadline decides.
   - `TestReadPastItsLimit` (core, both engines; keep): a read whose part runs out, then a late rollback, stands with the part left out. A read whose COMMIT comes past its limit is 503 busy and retryable. Red at 1868d5f4, both engines: the first read failed with `sql: transaction has already been committed or rolled back`, and the second answered 500 internal (`fold2/red-go.txt`).
   - `TestNeedsUnderLoad` on PostgreSQL, `-count=10`, at load 3.66 falling to 2.91 (`fold2/check-underload-pg10.txt`): 9 passed and 1 failed. The failure was in `section`: "check slowed: the reader pool opened 1 connections". That read answered with Check unread, as it should; there was no 500 or 503.
   - The closed connection is inferred, not shown. A transaction that outlives its read's deadline is rolled back on its expired context, and pgx closes the connection when that rollback fails. It is left as a finding.

### Mutants

Each restored from its copy and proved with `cmp` (`fold2/mutants/`).

| Mutant | Result |
|---|---|
| The excerpt cut before ordering: `excerptOf` orders the body's first 400 characters | Killed by `TestExcerptOrderedThenCut` (the excerpt led with the block) and `TestQuestionExcerptOrderedBeforeCut` on both engines (`Which level should t …`) |
| `readErr` back to `context.DeadlineExceeded` only | Killed by `TestReadPastItsLimit` on both engines: the late COMMIT answered 500 internal |

### Checks

On d4fe27bf's source, each check gated on the load wait (threshold 16).

| Check | Result | Log (`fold2/`) |
|---|---|---|
| `gofmt -l internal cmd`, `go build ./...`, `go vet ./...`, `check-api-drift.sh` | none; exit 0; exit 0; no drift | `check-static.txt` |
| `go test` internal/entry, internal/needs, internal/mdref and internal/core, both engines | ok: 489 PASS lines, 0 FAIL, 1 SKIP | `check-go-both.txt` |
| internal/ticket's budget tests, both engines: `TestGoldenSizes`, `2a`, `2c`, `2d`, `TestSnapshotBudget` | ok, 33 PASS lines, 0 FAIL | `check-go-ticket-sizes.txt` |
| `guard-check.sh ./internal/core ./internal/entry`, both engines | 177 cases as expected; 2 marked ok* (`read_detach` on SQLite, whose 500 is the behaviour itself, and `text_validation` on PostgreSQL) | `check-guard.txt` |
| `TestNeedsUnderLoad` on PostgreSQL, `-count=10` | 9 passed, 1 failed (a closed connection, above) | `check-underload-pg10.txt` |
| Vitest `--maxWorkers=2` | 117 files, 1077 tests passed | `check-vitest.txt` |
| `npm run build` | exit 0 | `check-npm-build.txt` |
| Web guard-check | 163 cases as expected | `check-web-guard.txt` |
| `go build ./cmd/baton` to `fold2/baton-fold2`, with the UI | exit 0 | `gobuild-fold2.txt` |
| Playwright on `fold2/baton-fold2`, desktop and phone, `--workers=2`: 03, 47, 48, 54, 58, 117, 123 to 128, 131, 132, 134, 135, 136, p01, p33 | 127 tests: 107 passed, 20 skipped, 0 failed. Part B's 131 included 4 tests on webkit | `check-playwright.txt` |

### Commits

| Commit | What |
|---|---|
| 1868d5f4 | phase-2-build merged (R290) |
| 4318b2ac | A question's excerpt is ordered before it is cut |
| d4fe27bf | A read past its limit answers 503, retryable |
| This commit | The record of review round 2 and its fold |

### Fold check

At 44626593 (the fold's head), then the commits below; each run gated on the machine's load (`waitload.sh 16`). Probes and logs are in `foldcheck/`.

**Verdict: fold confirmed.** Both fixes do what R290 says, within it; the check adds the stage 1 to 2a test, which also kills the check's mutant.

- **Reconciled.** The four packages' run: 131 tests and 1 fuzz target declared, 131 passed and 1 skipped (`TestNeedsPartTimes`, on demand); the ticket budget tests 33 passed; guard-check 177 cases; Vitest 117 files, 1077 tests; web guard-check 163 cases; Playwright 127, 107 passed and 20 skipped. Both mutants restored, `cmp` equal.
- **A note's excerpt is as before.** `excerptOf` as of 1868d5f4 and as now give the same bytes and the same cut for every type but a question, on 48,128 cases (a long note, a fenced note, multibyte, whitespace runs, 400 and 401 characters, 3,000 random bodies). On both engines, a long note's and a fenced note's read is byte-for-byte `substr(body, 1, 400)`, and their entry.list rows are a prefix of the old excerpt, cut.
- **The 4,000-character read's cost.** entry.list at `limit=200` on 200 entries of about 16,000 bytes each, the median of 9 reads:

| Page | SQLite | PostgreSQL |
|---|---|---|
| 200 notes (a read of 400 characters) | 9.9 ms | 10.7 ms |
| 200 questions, ASCII (4,000 characters) | 14.1 ms | 16.0 ms |
| 200 questions, 4-byte characters (16,000 bytes read each) | 17.2 ms | 27.4 ms |

  `OwnWordsFirst` on 200 reads of 4,000 characters takes 1 to 1.5 ms. The worst page costs about 17 ms more than a page of notes, under 1% of the 5-second read limit.
- **The read.** A refusal met past the limit is marked late and still answers as the refusal (`problem.As` unwraps it). An error met in time is 500 internal. An error that lands just before the limit but returns after it, past the deferred rollback, is marked late, as `classify` marks a write's.

### Mutant

| Mutant | Killed by |
|---|---|
| `pastLimit` marks an error met in time as late (`internal/core/read.go`, the deadline test dropped) | `TestStagesPastTheReadLimit` on both engines (`busy` where `internal` is due); the core suite's other 59 tests let it through |
| Stage 1 to 2a's marking removed (`err = pastLimit(rctx, err)` in `Engine.read`) | `TestStagesPastTheReadLimit` on both engines (500 internal where 503 is due), its red run |

Restored; `cmp` against the copies equal, and `git diff` on `read.go` empty. internal/core on both engines at cc4924d7: 60 tests declared, 60 passed.

### Findings left

- A read past its limit leaves no trace: `readErr`'s busy branch counts nothing and drops the driver's error, where a write's busy is counted (`countBusy`). Before R290 a late ErrTxDone or a closed connection was counted as internal, with its message.
- `TestNeedsUnderLoad`'s 1 failure in 10 on PostgreSQL (a part's connection closed) is not from d4fe27bf, which leaves `Part` and `pgPart` as they were. With the same timing before the fold, the late rollback answered 500.

### Fold check commits

| Commit | What |
|---|---|
| cc4924d7 | `TestStagesPastTheReadLimit`: stages 1 to 2a, past the read limit (503) and in time (500) |
| This commit | The record of the fold check |
