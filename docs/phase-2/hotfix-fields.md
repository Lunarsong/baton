# Hotfix: a field's text, its rows and its addresses (BAT-33)

**Summary.** The review step's Filled on entry drew a table field as one block of text, its rows run together, with every address plain text. The ticket's side panel drew a table field's cells and a plain field's value as plain text too. This holds for every operator's Baton.

## Premise

The report: BAT-8's verification rows showed on the approval panel as one block of text, with plain-text addresses.

Confirmed at 22bd8f6:
- `web/src/components/ReviewStep.tsx:313-331`: `Filled` draws a plain value as `valueText(v)` in a span, the mono face for a revision; a table field goes to `TableValue`.
- `web/src/components/ReviewStep.tsx:334-346`: `TableValue` draws each row as one `span.line` (`display: block`, `ReviewStep.module.css:122`), its columns joined by ' · ' through `valueText`: no links, and no space between rows.
- `web/src/pages/ticket/SidePanels.tsx:203-232`: `FieldValue` draws each table cell as `valueText(...)` in a `td`, and a plain value as `valueText(v)` in `span.text` (`pre-wrap`, `overflow-wrap: anywhere`, `SidePanels.module.css:149`): plain text, no links.
- `web/src/pages/ticket/SidePanels.module.css:167-172`: `.valueTable td` sets neither `white-space` nor `overflow-wrap`; the table sits in `.tableScroll` (`overflow-x: auto`, `:154`).
- `web/src/lib/markdown.ts:52-55, 64, 76-79`: a link keeps only an http or https address (`HTTP`), and opens with `target="_blank"` and `rel` `LINK_REL`, under the guards `ui_md_link_schemes` and `ui_md_link_rel` (`:36-37`).
- `valueText`'s callers (`web/src/lib/workflow.ts:241`): `ReviewStep.tsx` (`Filled`, `TableValue`), `SidePanels.tsx` (`FieldValue`), `lib/events.ts` (event sentences and the summary's revisions) and `pages/Ticket.tsx:609-611` (the edit dialog's inputs).

**Plan.**
1. `web/src/ui/FieldText.tsx`: one component for a field's text. It keeps line breaks and wraps long words; each http or https address becomes a link, found by the markdown renderer's own linkify, allowed by markdown.ts's scheme rule and opened with its target and rel, both exported from markdown.ts rather than copied. Trailing `. , ; : ! ?` and an unbalanced `)` stay outside a link. A guard, `ui_field_links`, with its case.
2. The review step: a table field's rows as a list, the kit's spacing between them, columns joined by ' · ', each value through `FieldText`; a plain value through `FieldText`, a revision in the mono face.
3. The side panel: table cells and plain values through `FieldText`; cells keep line breaks and wrap, so the table fits the panel.
4. Every other place that shows a field's value read-only, listed below.

**Verification standard.** Vitest cases for `FieldText` (other schemes stay text, trailing punctuation, two addresses in one value, a value with newlines), red with its guard off. A Playwright spec, red before the change and green after: a ticket awaiting approval with a three-row verification table (addresses, a `javascript:` text, a newline), checked on the review step and the ticket page at 1280 and 390. The typecheck, Vitest, the build with its bundle check, the web guard cases, and the existing specs that open the review step or the ticket's fields. Captures before and after in Slate light and Graphite dark at 1280 and 390.

## The change

- **`web/src/ui/FieldText.tsx`** (and its module): a field's text in a span with `white-space: pre-wrap` and `overflow-wrap: anywhere`. Its runs come from `fieldParts`: the plain text between addresses, and each address as a link whose text is the address itself, drawn with the kit's link style (`theme.css`'s `a`). Guard `ui_field_links`: switched off, a field's addresses show as plain text.
- **`web/src/lib/markdown.ts`** shares its rules rather than FieldText copying them: `linkable` (http and https only, under `ui_md_link_schemes`), `newTab` (`target="_blank"` and `LINK_REL`, under `ui_md_link_rel`) and `addressesIn` (the renderer's own linkify, its matches kept to `linkable` addresses, each without its trailing `. , ; : ! ?` and a `)` it does not open). The renderer's `validateLink` and `link_open` use `linkable` and `newTab` too.
- **The review step** (`ReviewStep.tsx`, `Filled` and `TableValue`): a table field's rows are a `ul` with no marks, one `li` a row and `--space-1` between rows; a row's columns are joined by ' · ', each value a `FieldText`. A plain value is a `FieldText`, a revision in the mono face. The design's `rv-dl` layout is kept.
- **The side panel** (`SidePanels.tsx`, `FieldValue`): each table cell and each plain value is a `FieldText`, so a cell keeps its line breaks and wraps a long address. `SidePanels.module.css`'s `.text` goes, since `FieldText` carries it.

### Every place that shows a field's value

From `valueText`'s callers (`web/src/lib/workflow.ts:241`):

| Place | What it shows | FieldText |
|---|---|---|
| `components/ReviewStep.tsx`, `Filled` | a plain field's value on the review step | yes |
| `components/ReviewStep.tsx`, `TableValue` | each value in a table field's row on the review step | yes |
| `pages/ticket/SidePanels.tsx`, `FieldValue` | a table field's cells and a plain field's value in the side panel | yes |
| `pages/Ticket.tsx`, the activity's summary revision | `summaryChanges`' status confidence and status evidence (its addresses joined by ", "), shown as text; the summary's other fields go through `Markdown` | yes |
| `lib/events.ts`, `describeEvent` | an event's sentence ("set title to …", a state's name, an entry's number): words in a sentence, not a field's value | no |
| `pages/Ticket.tsx:609-611`, `toInput` | the edit dialog's inputs: a value to edit, not one shown read-only | no |

## Commits

| Commit | What |
|---|---|
| `879ee21` | `FieldText`, the shared rules in `markdown.ts`, the review step, the side panel, the activity's status fields, the Vitest cases and the guard cases |
| `9a1de7e` | Playwright test 113, `web/e2e/113-field-text.spec.ts` |
| This record | the premise note, the change, the checks |

## Checks

All on SQLite, in `web/`.

| Check | Result |
|---|---|
| `npm run typecheck` (the app, and every Playwright spec) | clean |
| `npx vitest run --maxWorkers=2` | 73 files, 656 tests passed |
| `npm run build`, with its bundle check | built; 8 files, nothing inline, nothing from another origin |
| `npm run guard-check` | 128 cases as expected, the four new ones among them |
| Playwright 113, and the specs that open the review step, the ticket's fields or the summary's revisions: 05, 27, 47, 48, 49, 56, p25, p26, p27 (`BATON_E2E_UI=direct`, a baton built with the changed UI, `--workers=2`) | 106 passed: 54 desktop, 42 phone, 10 webkit |

**Red runs:**
- Playwright 113 against the UI as it was at 22bd8f6 (`BATON_E2E_UI=proxy`): failed on the desktop and the phone at the review step, where the verification's rows held no list item (0, expected 3).
- Playwright 113 with only `SidePanels.tsx` and its module as they were: failed on the desktop and the phone at the side panel, where the first address was no link (0, expected 1); the review step passed.
- The guard cases, each switched off in turn: `ui_field_links` fails the address case (no links) and the punctuation case; `ui_md_link_rel` fails the address case (no target, no rel); `ui_md_link_schemes` fails the scheme case (`mailto:` became a link).
- A first run of the punctuation case failed at `:`: the renderer's linkify keeps a trailing `:` (and `?`, `!`, `.` before a `)`) inside a path's address. `addressesIn` now trims the trailing punctuation itself, and the case lists `:)` and `?).` too.

**What the tests cover, graded:**
- `FieldText.test.tsx`, keep: two addresses in one value, one in capitals, each a link in a new tab with `LINK_REL`, its text the address; trailing `. , ; : ! ?`, `)`, `),`, `...`, `:)` and `?).` outside the link, a balanced `(b)` inside; line breaks kept with an address on two lines; `javascript:`, `data:`, `file:`, `mailto:`, `ftp:`, `//` and a bare host left as text. The text reads as written in every case.
- Playwright 113, keep: on the review step and the ticket page, at 1280 and 390, three rows each its own element, each address a link with `target="_blank"` and the rel, the `javascript:` text plain, the line break kept (by `innerText`), and the side panel's table with `scrollWidth` within `clientWidth`.

**Captures:** the review step's Filled on entry and the side panel, in Slate light and Graphite dark at 1280 and 390, before and after, from a scratch spec that is not committed.

### R90 triage

| # | What | Kind | Evidence | Fix and re-run |
|---|---|---|---|---|
| RT1 | The punctuation case failed at `:` | Test caught a gap in the first cut of `addressesIn` | `expected [ 'https://example.org/x:' ] to deeply equal [ 'https://example.org/x' ]`; a probe of linkify showed it keeps a trailing `:`, and `?`, `!`, `.` or `;` before a `)` | `addressesIn` trims trailing punctuation and an unopened `)` after linkify; the focused files then passed, 83 of 83, and the whole suite 656 of 656 |

## Follow-ups

- **Short words in the side panel's table break inside.** At 390 a table's short cells break mid-word ("p / as / s", "chec / k"), before and after this change: `.detail dd` sets `overflow-wrap: anywhere` (`SidePanels.module.css:83`), so every cell's least width is one letter, and the column with the long address takes nearly all the width. Keeping short words whole needs a rule this fix does not set: `anywhere` on addresses and long words only, the rest `break-word`; the table then fits wherever its words do, and scrolls sideways only for a long word that is not an address.
- **The summary's links keep a trailing `:`.** The markdown renderer's linkify keeps a trailing `:` inside an address with a path; `FieldText` trims it, the summary's Markdown does not.

Both follow-ups are folded below.

## Fold (R177)

2026-11-01. Ruling R177 on the first follow-up and the second; a third finding from the coordinator during the fold.

### Premise note

- **F1, words stay whole (R177).** Confirmed: `FieldText.module.css:5` and `SidePanels.module.css:84` set `overflow-wrap: anywhere`. The side panel's table (`SidePanels.tsx:208-229`) sits in that `dd`: its head inherits the `dd`'s rule, and its cells are `FieldText`. `anywhere` makes a column's least width one letter, so the table fit 390 by breaking short words.
- **F2, markdown's trailing `:`.** Confirmed: `markdown.ts:91-98` turns on linkify with fuzzy links off. A probe of `see https://example.org/ci/runs/41: done` linked `https://example.org/ci/runs/41:`. Linkify already trims an address without a path, and a trailing `.`, `,`, `;`, `!` or `?`. The fix is small: linkify-it's default schemas normalize a match through the instance's `normalize`, called at match time. One override in `makeRenderer` cuts what `withoutTrailing` cuts, the same rule `addressesIn` uses, from the match's url, text and `lastIndex`. markdown-it's inline rule advances by the url's length, and its core rule by `lastIndex`.
- **F3, the review step's rows.** Confirmed: `ReviewStep.module.css:125` has `.rows { gap: var(--space-1) }`, which is 4 pixels; `--space-2` is 8 (`theme.css:59`).
- **Verification standard.**
  - Playwright 113 checks, at 1280 and 390, that no word outside a link in the side panel's table spans two lines: each word's range has one line top. It also checks that the review step's first two rows stand 8 pixels apart.
  - Both checks are red against the UI at 2b8023d.
  - A `markdown.test.ts` case is red without the override.
  - Then the typecheck, Vitest, the build with its bundle check, guard-check, and Playwright 113, p25 and 27.

### Dispositions

| # | Finding | Disposition | Commit |
|---|---|---|---|
| F1 | Short words in the side panel's table break inside | Fixed as ruled. `FieldText`'s text wraps with `break-word` and its links with `anywhere`, and `.detail dd` wraps with `break-word`. The table's head gets no rule of its own: under `break-word` a column is at least as wide as its longest word, so the head stays whole, and a long word that is not an address scrolls the table in its region. | `3407d10`; spec 113's whole-table check at `7fb8a43` |
| F2 | The summary's links keep a trailing `:` | Fixed: markdown's linkify trims what `FieldText` trims, through `withoutTrailing` | `7752436` |
| F3 | The review step's rows read as one block | Fixed: `.rows` gap `var(--space-2)` | `71da8e3` |
| | This record | The fold's premise, dispositions and checks | this commit |

### Checks

| Check | Result |
|---|---|
| `npm run typecheck` | clean |
| `npx vitest run --maxWorkers=2` | 73 files, 657 tests passed |
| `npm run build`, with its bundle check | built; 8 files, nothing inline, nothing from another origin |
| `npm run guard-check` | 128 cases as expected |
| Playwright 113, p25 and 27, desktop and phone (`BATON_E2E_UI=direct`, a baton built with the fold's UI, `--workers=2`) | 32 passed: 16 desktop, 16 phone |
| Captures of the side panel's details and the review step at 1280 and 390, in Slate light and Graphite dark | 16 captures, kept with the fold's evidence |

Red runs:
- Playwright 113 against the UI at 2b8023d (`BATON_E2E_UI=direct`) failed at 1280 and at 390. The rows' gap was 4 (expected 8). Nine words split in the side panel's table: check, result, tests, pass, script, check, pass, manual and pass.
- Mutant 1 put `FieldText`'s text back to `anywhere`, with a dist built with it and `BATON_E2E_UI=proxy`. It failed at 1280 and at 390 because "manual" split. That cell's word is longer than its column's head, so only `FieldText`'s own rule keeps it whole.
- Mutant 2 removed `anywhere` from `FieldText`'s links. It failed at 1280 and at 390: the table's `scrollWidth` was 883, against 326 and 324.
- `markdown.test.ts` without the override: 1 failed, 22 passed.

Tests:
- **Spec 113's gap check, keep.** It is soft, so the side panel's checks still run when it fails.
- **Spec 113's word check, keep.** It replaces 3407d10's one-line check of "check" and "pass", which mutant 1 left green.
- **The markdown case, keep.**

### Notes

- **A comma can start a line.** At 390 the comma after a link can start the next line (", its files at"), because a link that breaks anywhere can also break at its end. R177 does not cover this. It is a follow-up if it matters.
- **The review step's `.dl dd` is unchanged.** It keeps `overflow-wrap: anywhere`. Every value there is `FieldText`, whose own rule governs its text.
- **The load gate was missed twice.** Two mutant runs started with the one-minute load at 8.99 and 9.73, above the gate of 8. Every other run waited for the load to fall below 8.
