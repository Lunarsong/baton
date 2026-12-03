# Hotfix batch 34b: a proposal's changes read as text

BAT-176. Product-wide: a proposal's card reads the same on any operator's server.

## Premise (at 37b51179)

- `web/src/pages/approve/ProposalCard.tsx:217` handed the kit's Diff each changed value as `JSON.stringify(value)`: one line, a string in quotes, its line breaks as `\n` and its quotes as `\"`. Agent rules, a decision kind's words and any other text read as a quoted string full of escapes; a list or an object read as one line of JSON.
- The server's diff (`internal/proposal/what.go:383`, `diffValues`) sends only the changed leaves, each with its raw value: objects are compared key by key and lists entry by entry, and an added or removed key or entry is its whole value. `agent_rules` (`internal/workflow/config.go:79`, Markdown) arrives as one string with its line breaks.
- `diffLines` (`web/src/lib/approvals.ts:765`, compact JSON) was read only for its length (`ProposalCard.tsx:124`).
- Where else a proposal's diff is drawn: `/p/:key` (`Proposal.tsx`), the Approve tab on `/decide` (`decide/ApproveTab.tsx:430`) and `Flow.tsx` all draw `ProposalCard`, so the one change covers them. The workflow editor's review (`workflow/ProposalReview.tsx`, `dialogs.tsx` `ChangeList`) draws the words of `internal/workflow/diff.go`'s `Diff` (states and moves as raw strings), not the proposal's diff, and shows no JSON escapes. A document proposal's diff (`doc-proposal-diff`) is a diff of a document's sections.

## The change

- **Each value as written.** `changeText` gives a string as its text, a number or a boolean as is, and a list or an object as JSON indented two spaces. Two values that read alike (`1` and `"1"`) each show as their JSON, so the change stays a change.
- **A text with line breaks, line by line.** `proposalChanges` (`web/src/lib/approvals.ts`) turns the server's diff into the kit's Diff rows. A value on both sides whose text has line breaks is diffed line by line (`lib/diff.ts`, `lineChanges`): each removed or added line marked as the Diff marks it, a changed line as its old line then its new one, and each run of unchanged lines folded to "n unchanged lines". The path names the first line of each run of changes. Added or removed whole, a value is one row that keeps its line breaks. On a phone, one column, as the kit draws it.
- The card's Diff counts lines (`unit` `['line', 'lines']`): the server sends only changes, so what folds is a text's unchanged lines.
- **The title.** A lone change of a text with line breaks leaves the card's title to the server's sentence, where it had read "Change agent rule from <the whole text> to <the whole text>".
- **The body as JSON** is unchanged: JSON, escapes and all, for those who want it.

## Pictures

In the lane's shots folder (hotfix-63-work/lane/shots, outside the repository), with INDEX.md. Lead's view (an admin), Graphite dark, at 1280 and a 390 phone; spec 208's proposal: agent rules with two lines changed and one added, and roles for the merge kind.
- Before (at 37b51179): `before/changes-1280.png`, `before/changes-390.png`, and the Changes alone, `before/changes-diff-1280.png`, `before/changes-diff-390.png`. The rules read as one quoted string with `\n` and `\"`; the roles as `["owner","lead"]`.
- After: the same four names under `after/`.

## Commits

| Commit | What |
|---|---|
| 4b98672a | `changeText`, `proposalChanges` (replacing `diffLines`), the card's Diff in lines, the title's guard; Vitest cases |
| 06a1efe7 | Spec 208 (new, as 207); spec 44's added label as written, not as JSON |
| 43ea5f56 | Spec 208's number, after batch 34a's 207 |

## Checks

| Check | Result | Red run |
|---|---|---|
| Typecheck (`npm run typecheck`) | clean | |
| Vitest, `approvals.test.ts` and `ProposalCard.test.tsx` | 50 pass | red at 37b51179: 4 failed, 45 passed (`proposalChanges` absent; the card's Changes matched `\n` and `\"`); the title case red after the first change, "Change agent rule from One.\nTwo. to …" |
| Vitest, all (`--maxWorkers=2`) | 173 files, 1605 tests pass | |
| `npm run build`, and a binary with the UI | built; check-bundle passes | |
| Playwright `--workers=1`, desktop and phone: specs 208, 44, 184 and 185 | 34 pass | red at 37b51179 (specs 208 and 44, both projects): 4 failed, 5 passed. Spec 208 found `\n` and `\"` in the Changes; spec 44 found `"web-ui"` in quotes |

## Notes

- The Diff folds every run of unchanged lines, as the kit does for a template's versions (templates.md, The kit's two parts), in its words: "4 unchanged lines".
- Each changed line counts as one of the Diff's changes, so a text rewritten in more than 20 lines ends with "And n more changes" and Show all, as the kit draws a long diff.
- Two runs of unchanged lines that meet across two paths fold together; the path on the next change names where it is.

## Review

Round 1, at 9e6efd6e (`git diff 37b51179..9e6efd6e`).

**Direction fit: yes.** The card gives each value as written, a text with line breaks as a line diff with its unchanged lines folded, one column on a phone, and the body as JSON unchanged; `/p/:key`, the Approve tab and Flow all draw `ProposalCard`, so the one change covers them. The title guard leaves a lone change of a text with line breaks to the server's sentence; other titles keep their cases (the focused Vitest, 50 tests).

**Verdict: install.** One should for a fold (1), a nit (2) and a follow-up (3); nothing blocks.

### Findings

1. **Should (design, for a fold).** An object or a list added or removed whole is JSON indented two spaces, so a text inside it still reads with `\n` and `\"`. The review's probe added a state whose description has a line break and a quote; its row read `"description": "Line one.\nSay \"ready\".",` on `/p/:key`, desktop and phone. A state inserted mid-list does the same to the last state, which arrives whole. Fix: draw an object or a list added or removed whole as its leaves, each under its path and each as `changeText` gives it (a text with line breaks as one row keeping them). The lane's brief asked for indented JSON, so the choice is the coordinator's.
2. **Nit.** On a list card whose diff the server cut to 40 changes, two footers can stand together in different units: the Diff's "And n more changes" with Show all (lines), then the card's "And n more changes: the page with the whole proposal lists every one" (paths). No fix here.
3. **Follow-up (another surface).** The workflow editor's review (`dialogs.tsx` `ChangeList`, words from `workflowDraft.ts` `changeWords`) gives a state's description in quotes on one line; its list has no `white-space` rule, so the description's line breaks run together as spaces. It shows no escapes and draws `internal/workflow/diff.go`'s words, not the proposal's diff, so it is not fixed here: a card of its own.

### Lenses

- **Every value kind:** text with and without line breaks, numbers, booleans, null (none), lists, objects, a value added or removed whole, `1` against `"1"`: as the record says, except finding 1.
- **Size:** the largest text a config holds is `agent_rules`, 2,000 characters (`internal/workflow/validate.go`), and a proposal is checked as approving it would be: the probe's 225,000-character rules were refused at propose with 422 `config_invalid`. The worst line diff is then 2,001 lines by 2,001: 27 ms (a copy of `lineChanges` timed in Node). The server cuts a list card's diff to 40 changes and the Diff shows 20 before Show all.
- **Keyboard, screen reader, axe:** on `/p/:key` with six folds and "And 1 more change", desktop and phone: axe finds nothing on the card before and after Show all; Show all is a button in the tab order, and Enter opens the rest (20 rows to 25). Each sign is spoken ("added", "removed"); a fold is text.

### Applied

Nothing in the code; this section.

### Mutants (each restored, the file compared with `git show HEAD:` by `cmp`)

| Mutant | Killed by |
|---|---|
| `changeText` gives a string as `JSON.stringify` | `approvals.test.ts` "gives each changed value as written…" and "diffs a text with line breaks…"; `ProposalCard.test.tsx` "reads as the text, line by line…" (3 failed, 47 passed) |
| The line diff drops its unchanged rows (no folds) | `approvals.test.ts` "diffs a text with line breaks…"; `ProposalCard.test.tsx` "reads as the text…" ("3 unchanged lines") (2 failed, 48 passed) |
| `1` and `"1"` read alike and fold as unchanged | `approvals.test.ts` "keeps a change between values that read alike…" (1 failed, 49 passed) |

### Checks

- The lane's results reconciled: Playwright 34 declared and 34 run (spec 44: 4 desktop and 3 phone; 208: 2; 184: 4; 185: 12 desktop and 9 phone), none disabled; the renumbering commit changes only the spec's first comment. Vitest 1,605 of 1,605. The lane's binary carries this head's UI (no change under `web/src` after 4b98672a).
- The review's own runs: the focused Vitest under each mutant (50 tests each; each restore proven by `cmp`); a temporary probe spec (deleted) against the lane's binary, desktop and phone, `--workers=1`: 3 passed.

## Fold: the review's findings

Findings 1 and 3, at 230db92f.

### Premise

- `web/src/lib/approvals.ts:761` (`changeText`) gave a list or an object as JSON indented two spaces, and `proposalChanges` (`:777`) drew a value added or removed whole as one row of it, so a text inside a new state read with `\n` and `\"`. The server's `diffValues` (`internal/proposal/what.go:383`) sends a key or a list entry added or removed whole as its whole value, under paths `a.b` and `a[i]`.
- `web/src/lib/workflowDraft.ts:329` (`changeWords`) gave a state's setting as `“before” → “after”`, and `web/src/pages/workflow/Workflow.module.css:149` (`.diff > li`) had no `white-space` rule, so a description's line breaks ran together as spaces in the editor's review (`dialogs.tsx` `ChangeList`).

### The change

- **An object or a list added or removed whole is its leaves.** `proposalChanges` walks it to its scalars, each a row under its own path as the server names paths (`workflow.states[8].description`, `decision_kinds[2].roles[0]`), its keys in order, each as `changeText` gives it: a text as text, a text with line breaks as one row that keeps them, a number or a boolean as is, `null` as `null`. An empty object or list is one row, `{}` or `[]`. A value on both sides is as before.
- **The editor's review.** A state's setting reads as written, with no quotes: `Doing: display name none → Doing`. When either value has a line break, each side starts a line (`description`, then the old text, then `→` and the new one), and the review's rows keep line breaks (`white-space: pre-wrap`).

### Commits

| Commit | What |
|---|---|
| e00d42ad | `proposalChanges` draws a value added or removed whole as its leaves; `changeWords` without quotes and its line breaks kept; the review's rows `pre-wrap`; Vitest cases; spec 208's second test (a state added whole) and its roles as entries; spec 68's two-line description and unquoted rename |

### Checks

| Check | Result | Red run |
|---|---|---|
| Typecheck | clean | |
| Vitest: `approvals.test.ts`, `workflowDraft.test.ts`, `limits.test.ts`, `ProposalCard.test.tsx`, `MoveProposal.test.tsx`, `ChangeList.test.tsx` | 92 pass | red at 230db92f with the new tests: 4 failed, 68 passed (`approvals.test.ts` and `workflowDraft.test.ts`); `ProposalCard.test.tsx`'s roles case, written for indented JSON, now reads the entries |
| Vitest, all (`--maxWorkers=2`) | 173 files, 1,606 tests pass | |
| `npm run build`, and a binary with the UI (at e00d42ad) | built; check-bundle passes | |
| Playwright `--workers=1`, desktop and phone: specs 208, 44, 184, 185, 68, 144 and 69 | 61 pass (208: 2 and 2; 44: 4 and 3; 184: 2 and 2; 185: 12 and 9; 68: 12 and 11; 144: 1 and 1); spec 69: 4 failed, 8 skipped | red on the lane's binary (at 230db92f's UI), specs 208 and 68: 8 failed, 19 passed, 17 skipped. 208 found `\n` and `\"` in the state's row and `roles` as JSON; 68 found the description's lines run together and `“Started” → “Picked up”` |

- Spec 69 fails the same way on the lane's binary (4 failed, 8 skipped): its proposal is refused at `proposal.create` with 422 `not_proposable`, since it removes moves only a human makes (the human-only floor). It fails before any page is drawn, and the fold changes no Go file. A follow-up for the spec.
- The 17 skipped in spec 68 are skipped on both binaries.

### Pictures

In the fold's shots folder (hotfix-63-work/fold/shots, outside the repository). Lead's view, Graphite dark, at 1280 and a 390 phone; spec 208's second proposal, a state added with a two-line description that holds a quote.
- Before (the lane's binary): `before/state-added-diff-1280.png`, the state one row of JSON, `"description": "Checked by a person before review.\nSay \"ready\" when it passes."`; the page, `before/state-added-1280.png`, and both at 390.
- After (at e00d42ad): `after/state-added-diff-1280.png`, the state as four rows, `workflow.states[8].category`, `.description`, `.label` and `.name`, the description as its two lines with its quote as a quote; the same names at 390 and the page. `after/changes-*.png` show the first proposal with the roles as two entries.

Spec 84 in the full check: the fold took the quotes off text in the workflow editor's review, and spec 84 still read the field sets in quotes ("done: field sets none → “merged_revision, or result_ref”"). It now reads them as the review draws them. Red: check-all c33 run 2, Playwright on SQLite, desktop and phone; green: spec 84 alone, 6 passed.
