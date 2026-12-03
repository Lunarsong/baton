# Look step plan: the owner's eye and fidelity review

**Summary.** The plan builds what the owner chose: the blend's type and shapes, Slate by default and Graphite by choice, a setting on the account that follows the person, and side-by-side checks in both palettes and both themes. Its low-stress rules are right, and it keeps Decide's Next by name. The weak points are the ones that let the app drift from the chosen mock-ups before:
- the plan's scope contradicts R127, which put three of the design question's pieces in this step;
- the numeric fidelity check can be cut back to reading captures by eye, the method that missed the ticket page's drift;
- pages and overlays the owner uses every day, including the account menu that leads to the new setting, have no drawing and no written layout;
- the state the owner praised, the Next after an answer, has no mock-up, and Approve's Next has no test.

There are 3 blockers, 9 should findings and 3 nits.

- **Method.** Documents and code only. The plan at 524181c on `look-blend`; the blend at the same commit; the code on `rename-step` at a2da2c7, whose web files equal 5886651's, which the plan read. Nothing was built or run. **Every statement about behaviour is inferred, not run.**
- **Read against:** R110, R121, R122, R125, R126 and R127 in the [rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R125 to R127 are on `phase-2-build` at 0441d9d, not yet on this branch); the blend's README, overview, `blend.css`, palettes, pages and `critique.md`; the design question (`decision-visuals.md` and its two pages); the [polish results](ui-polish-results.md)' fidelity round; and the code named in each finding.
- **Ids.** LO-01 to LO-15. The sections below group the findings by topic, so the ids are not in order there. Plan references are by section and ruling. Code references are repository paths on `rename-step`; blend references are paths under `docs/design/blend/`.

| Id | Severity | Finding |
|---|---|---|
| LO-01 | blocker | R127 already puts the whole trade-off, where each link opens and labelled evidence in this step; the plan makes them conditional and cuts them first |
| LO-02 | blocker | The numeric fidelity check can be cut, its anchors are few, and nothing checks structure or the one primary by script |
| LO-03 | blocker | Pages and overlays the owner uses have no drawing or written layout, and section 4.2's "nearest page" rule is the old gap |
| LO-04 | should | No "before" inventory: the fixers' work lists come from the overview's prose, not from a capture of the app against the blend |
| LO-05 | should | The mock-ups fetch their fonts from Google Fonts at capture time, and a computed `font-family` cannot tell whether they rendered |
| LO-06 | should | Decide's Next: the blend draws only the before-send row, and Approve's Next has no test |
| LO-07 | should | `account.html` is drawn by the builder after the spec is frozen, covers one section of four, and is outside section 5's captures |
| LO-08 | should | Rendered markdown, where the owner reads descriptions and context, has no drawing and no line in the plan |
| LO-09 | should | Captures skip 1440 × 900, the size the blend's pages are drawn for first |
| LO-10 | should | A browser with nothing stored still paints Slate dark first; the plan does not say so |
| LO-11 | should | A palette's shown name and line live in code, so new values under an old id show the wrong name |
| LO-12 | should | Accepted departures and palette value changes reach the coordinator, not the owner |
| LO-13 | nit | The "no literal colour" rule has no test, and one literal is left |
| LO-14 | nit | Disabling the radios while one sends drops the keyboard's focus |
| LO-15 | nit | The kit has three touch queries today; the plan names one |

**Checked and holding.** These were checked against the code or the blend and hold:
- **Generation loses nothing the mock-ups draw.** Each palette's unscoped and scoped selectors share one block (`palettes/c.css:25` to `:27` and `:112` to `:114`; `palettes/b.css:19` to `:21` and `:100` to `:102`), so generating from the unscoped selectors yields the colours the switcher shows.
- **Faint text stays off `--surface-3` in the blend.** `blend.css` paints `--surface-3` only under a count (`:448`, in `--text-muted`), a hovered add or more row (`:868`, `:870`, in `--text`) and the progress track (`:1327`). The pages use it elsewhere only for the phone's frame (`decision-phone.html:31`) and the pictures' wireframes. So the two pairs under 4.5:1 in section 11 are not drawn, as the plan says.
- **The icons match.** The blend's sprite and calm's draw the same symbols at stroke 1.6 (`blend.css:166`; calm's `calm.css:231`), and the phone's Decide carries the fork in both (`board.html:88`; `web/src/components/AppBar.tsx:201`).
- **The account page has no primary today.** `Button` defaults to `secondary` (`web/src/ui/Button.tsx:67`), and section 2.4 adds none.
- **An approval asks first.** The ticket's approval call starts the move's own confirmation (`web/src/pages/ticket/ApprovalCall.tsx:5`, `:27`), as the blend's call says.
- **The nav already folds at 1,099 px** (`web/src/components/AppBar.module.css:230`), as the blend's does.

## 1. Scope against the rulings

### LO-01 · blocker · R127 already puts #4, #6 and #9 in this step; the plan makes them conditional and cuts them first

**Evidence.**
- R127 (2026-10-19), "The look step, web only": "the context stays open, with each option's explanation under it (R99); a trade-off shows whole, never clamped; every link says where it opens; evidence shows its kind, host and the end of its path, never the raw address." Those are the design question's #1, #4, #6 and #9 (`decision-visuals.md`, "The proposals, ranked"). R127 calls them reversible defaults, recorded for the owner. They are decided, not waiting.
- The plan's inputs stop at R126 (Status, "Inputs"). Its section 1 lists #4, #6 and #9 "if the owner accepts them by the contract". Ruling 9 repeats that, and otherwise moves them after the confirmation. Cut line 1 (section 11) cuts them first.
- The blend draws them as this step's spec: `decision-visuals.html:645`, "4 The edges the look step tests", with pieces tagged "Look step" at `:486`, `:501`, `:528`, `:530`, `:616`, `:675` and `:698`; and the edges screen of `decision-visuals-phone.html`. Section 4.1 lists neither page.

**Why it matters.** The owner asked for clearer links on the very cards they answer (R127's quote). The plan would ship the look step without them, or cut them first under pressure, against a ruling already made. The fidelity method would have no spec for them, since section 4.1 does not name the pages that draw them.

**Change.**
- Inputs: R110 and R121 to R127.
- Section 1: #4, #6 and #9 move to "In this step" unconditionally. Ruling 9 becomes "told, not asked", citing R127.
- Cut line 1 goes. These pieces are cut only if the coordinator re-rules R127.
- Section 4.1 gains a row: "A decision's card, the look step's pieces", mock-up `decision-visuals.html` view 4 and the edges screen of `decision-visuals-phone.html`, for the pieces tagged "Look step" only. The pieces tagged 2c or slice 4 are not this step's spec.
- `p32` to `p39` name a case for them: a long trade-off whole at 390; each host kind's phrase (loopback, a private range, any other), and the short phone phrases; evidence shown as kind, host and path end; a link outside an option's click area, so nothing is answered from it.

## 2. How strong the fidelity check is

### LO-02 · blocker · The numeric check can be cut, its anchors are few, and nothing checks structure or the one primary by script

**Evidence.**
- Section 5: "The list stays the same in every round, so a fix is checked against numbers, not only by eye." Section 11, cut line 3: "The anchor script: the captures are read by eye, as in the polish round." Cut line 4 drops the palette parity test. "Never cut" names neither.
- Reading by eye is what the ticket page's drift passed through on 2026-10-17. R121's confirmation then found the board, Team, Decide and ticket gaps only at the end (R121, opening paragraph).
- The anchors are "a short list": the app bar, the title row, a column head, a card, a control, the summary and the Send bar (section 5). They measure boxes, type, radius and colour. The kinds of divergence the owner actually found were structural: a control missing, another order, panels in other places (R121b, the polish results' "The confirmation found" paragraphs). Section 5's first divergence kind, "Content and controls (R121a)", has no script behind it.
- "An anchor more than 4 px from the mock-up's box" (section 5) does not say whether the box is a position on the page or a size. Positions add up down the page, so one early difference moves every later anchor.
- One primary per view (R92, R110, R122) is checked by script only on some pages: `p04-one-primary-action`, `p25-calm-ticket.spec.ts:34`, `p26-ticket-peek.spec.ts:83`, `42-approve-request` and `44-proposal-diff`. Section 4.3's fourteen pages and every dialog have none.

**Why it matters.** The owner's complaint was never a few pixels. It was a page whose parts were not the mock-up's parts. A check that can be cut back to the eye, and that never lists a page's parts, can pass a page that is drawn in the right colours with the wrong structure.

**Change.**
- **Never cut:** the anchor table and the parity test, for the pages section 4.1 lists. Only section 4.3's pages may fall back to the eye.
- **A structure inventory, by script.** For each page and state, list the visible landmarks, headings, buttons, links, tabs and fields in reading order, with each one's role and name, from the mock-up and from the app (Playwright's accessibility snapshot). Diff the two. Each difference is fixed, or listed as a departure with its reason (LO-12). Data the mock-ups invent is masked by a per-page list of names to ignore, kept with the worlds.
- **Primaries, by script.** In every capture of every page, dialog and state, in all four looks, count the visible `[data-variant='primary']` controls and the filled counts. More than one of either is a failure. The app bar's Decide count is the one filled count.
- **Geometry.** Compare each anchor's width, height and padding, and its offset inside its parent anchor, not its place on the page. Keep 4 px for those.

### LO-03 · blocker · Pages and overlays the owner uses have no drawing or written layout

**Evidence.**
- Section 4.2: a state the mock-ups never draw "follows the overview's Components and Empty states, and the frame of the nearest page that does". Section 4.3: fourteen routes and the dialogs "take the frame the blend's pages draw", and "a critic reads each capture". The critic has no spec to read against.
- The blend never draws the account menu open, the folded nav open, or the switcher's list open. A search of every blend page finds no "Your account", "Personal tokens" or "Sign out", and no open `listbox`. The app has all three: `web/src/components/AppBar.tsx:270` (the account menu), `:207` and `:212` (Menu and the folded nav), and `web/src/components/WorkspaceSwitcher.tsx:151` (the list). The account menu is the only way to the new Appearance section.
- Section 4.3's list of overlays leaves out all three.
- The owner's own flows run through undrawn pages: `/approve/:id` on a desktop (Team's "Review and approve" opens it), `/p/:key`, New ticket (the board's "+" opens it), Raise a decision, and Config.
- The weights move a long way. The app's CSS modules use 500 and 600 for 109 of 124 weights. The blend's use 650 to 850 for 92 of 104. Section 3 gives sizes and weights for six roles only (titles, body, meta, a card's title, badges). It does not give the button's 14 at 700 (`blend.css:343` to `:345`), a field's label at 13 and 700 (`:370`), a tab's or a table head's. So each fixer of a section 4.3 page picks its own weight, or leaves calm's.
- The design-fidelity rule the coordinator keeps: a surface gets a mock-up or a written layout before its build, and a fidelity check after.

**Why it matters.** "Frame of the nearest page" is the rule the first look stage used, through the kit, with no layout per page. The owner reaches the new setting through an undrawn menu, approves agents on an undrawn page, and makes tickets on another. If those pages keep calm's weights and layouts in the blend's colours, the owner sees two looks in one app.

**Change.**
- **Written layouts at the contract.** For each section 4.3 page and dialog, one short paragraph names the blend page or component whose frame it takes, and lists its regions in order. For example: `/approve/:id` takes `decision.html`'s card, facts and Send bar; New ticket and Raise a decision take the overview's Fields and the composer's form; Grants and Server admin take Team's toolbar and table. The coordinator accepts the paragraphs with the contract. The critic reads each capture against its paragraph.
- **Draw the three app-bar overlays**: the account menu open, Menu open below 1,100 px and on a phone, and the switcher's list open. They go in the overview's Components, or in `account.html` (LO-07), before the spec is frozen.
- **A type-role table** in section 3, from `blend.css`: button, small button, field label, hint, tab, chip, nav item, table head, table cell, meta, key and count, each with its size, line and weight. Every literal weight in section 4.3's sweep maps to a role.
- Section 4.3's overlay list gains the account menu, the folded nav, the switcher's list, the board's "…" menu and the entry's "…" menu.

### LO-04 · should · No "before" inventory of the gaps

**Evidence.**
- Section 4.1's "What changes" column comes from the overview's prose: "The overview's 'Warm or calm, page by page' and 'Where the blend differs from the app' are the source."
- At the contract, B4 measures C4, the font files and the glyph check (sections 9 and 10, step 3). Nobody captures the app as it is against the blend.
- R121's gaps were found by a confirmation at the end of the round, after the fixers had worked from a written list.

**Why it matters.** Prose lists what the designers thought differed. A capture lists what does differ. Without one at the start, the page fixers' scope is the prose, and the real gaps surface at the confirmation, the most expensive time, which R121d's stop rule then sends to the owner.

**Change.** At the contract, B4 runs LO-02's inventory and anchor script on the rename's confirmed build against every page section 4.1 lists, in Slate, both themes, at 1280 and 390. Each difference becomes a line in that page's work list in the results. Each fixer closes its list. The confirmation checks that every line is closed or listed as a departure.

### LO-05 · should · The mock-ups fetch their fonts from Google Fonts when captured

**Evidence.**
- Every blend page loads its fonts from `fonts.googleapis.com` (`board.html:10` and each other page's line 10). The README says so.
- Section 5 captures each mock-up "by the same Playwright at the same size, through its link". It does not say where the fonts come from at that moment.
- Section 5's anchor script prints each part's "computed type: family". `getComputedStyle` returns the declared list (`'Nunito Sans', system-ui, …`), whether or not Nunito Sans was used. The p31 check waits for `document.fonts`, but only in the app.
- Google Fonts serves its own build of each family, which can change without notice. The app ships the projects' release files (section 3).
- `decision-phone.html` and `decision-visuals-phone.html` draw each phone as a 390 × 844 frame (`.screen` at `decision-phone.html:32`) inside a desktop page, beside a column of notes. A capture of the page at a 390 viewport is not the screen.

**Why it matters.** With the network blocked, slow or changed, the spec renders in the system font, and every type and line count compared against it is wrong, while the family check still passes. The owner would then be compared against a page they never saw.

**Change.**
- The capture routes the mock-ups' Google Fonts requests to the step's own woff2 files, with the same `@font-face` axes, so both sides use the same files.
- Before any capture of either side, wait for `document.fonts.ready` and require `document.fonts.check('15px "Nunito Sans"')` and `document.fonts.check('12px "JetBrains Mono"')`. Record both in the anchor table.
- Phone mock-ups are captured as element screenshots of each `.screen` at a desktop viewport. The anchor script reads inside the frame.

### LO-08 · should · Rendered markdown has no drawing and no line in the plan

**Evidence.**
- Ticket descriptions, entries and a decision's "Why this is asked" render markdown. `web/src/components/Markdown.module.css:33` to `:46` sets its headings at `--text-md` and `--text-lg`, with calm's weights. `:188` to `:196` sets the compact form at 600.
- No blend page draws a rendered list, code block, table, quote or heading in a body. `decision.html` has no `<pre>` or `<code>`, and `ticket.html` has one.
- R127 #3 asks raisers to start a context with a heading ("# Look at the mock-ups first"), shown in place of "Why this is asked" (`decision-visuals.md`, #3). So a heading in a card is now expected.
- Section 4.3 lists "the summary editor and the markdown editor", not the rendered text.

**Why it matters.** Descriptions were among the owner's first requests (better ticket descriptions). Rendered text is where calm's 14-pixel scale and 600 weight would survive inside blend frames, on the pages the owner reads most.

**Change.** The overview's Components gains one rendered sample: two heading levels, a paragraph, a list, inline code, a code block, a quote, a table and a link with its host (#6). Section 3's role table (LO-03) maps them. A capture of a description holding every element joins section 4.2's states, in all four looks.

### LO-09 · should · Captures skip 1440 × 900

**Evidence.**
- The overview: "The board, ticket and Team pages are drawn for 1440 × 900 and 1280 × 800" (`index.html:207`). Decide, a decision's page and the design question are too.
- The README's "about five and a half fit at 1440 pixels" (`README.md:35`) is a claim about 1440.
- Section 5 captures at 1280 × 800 and 390 × 844 only.

**Why it matters.** The owner judged the mock-ups at their first drawn size, and a laptop window is often near it. The board's column count, the side column's width and the title's line breaks change between 1280 and 1440.

**Change.** Add 1440 × 900 for the pages section 4.1 lists, in Slate in both themes at least. Or ask the owner once for their usual window size, and capture there.

## 3. Decide's Next, as the owner praised it

### LO-06 · should · The blend draws only the before-send row, and Approve's Next has no test

**Evidence.**
- The app has two kinds of Next:
  - **After a send**, a filled primary: "Next: PA-D2 · question →" (`web/src/ui/NextStep.tsx`, `primary = true`; `web/src/pages/Decide.tsx:343`; `web/src/pages/Decision.tsx:167`). After an approval, `ApproveNext` (`web/src/pages/approve/Next.tsx`). This is the "Next part after answering" the owner praised.
  - **Before a send**, a quiet dashed row naming another tab: "Next: 1 to ratify, PA-D3" (`Decide.tsx:354` to `:356`, `queue-next`).
- The blend draws only the second: `.queue-next`, dashed and muted (`blend.css:1322`), under a card that is still sending (`decision-phone.html:222`, `:275`). `decision.html` and `decide.html` draw no Next at all. No blend page draws a sent card.
- Section 4.1 says "The blend's phone screens draw it ('Next: 1 to answer, PA-D7')". That is the before-send row, not the after-send step.
- Section 4.1 says "The specs that check it today keep checking it." `p05-send-now.spec.ts:83` to `:85` and `p28-calm-decide.spec.ts:73` to `:78` check `next-decision` and `queue-next`. No spec or unit test checks `approve-next`, `approve-next-link`, `approve-back` or `back-to-decide`.

**Why it matters.** A fixer told that the mock-up governs (R121a), who finds only the dashed row in the blend, could restyle the after-send step as that quiet row, or treat it as an extra primary. The owner would lose the flow they named. Approve's Next could break without any test failing.

**Change.**
- Section 4.1 names both kinds. The after-send step keeps its filled primary and its words, in the blend's primary button; after a send it is the view's one primary. The before-send row takes `.queue-next`.
- Draw the sent state once: a sent card with its Next on `decision.html` and on `decision-phone.html`'s first screen, before the spec is frozen. Or rule that the overview's primary button is that state's spec.
- A `p3x` case: approve a request on `/approve/:id`, then follow `approve-next-link` to the next item, and find `approve-back` when nothing is left. The after-send states join the four-look captures on the desktop decision page, phone Decide and `/approve/:id`.
- "Never cut" (section 11) names Approve's Next beside Decide's.

## 4. The setting

### LO-07 · should · `account.html` comes too late, covers one section of four, and is outside the captures

**Evidence.**
- Section 2.4 and ruling 8: B2, the builder of the account page, draws `account.html` at the contract, and the coordinator accepts it. "The owner sees it at the demo, as status, not as a decision."
- Section 5: "The spec is the blend's pages as committed at the merge that starts the step." `account.html` is drawn after that merge, so it is not in the frozen spec.
- Section 4.3 lists "Your account | `/me`, with section 2.4" among the pages with no mock-up. Section 4.1 does not list `account.html`. So section 5 never captures the account page against its drawing.
- Section 2.4 describes only Appearance. The page also has Display name, Password and "Connections you answer for" (`web/src/pages/Me.tsx:33` to `:36`). R121c adds a switch for single-key shortcuts on this page, which is not built yet (no shortcut switch in `Me.tsx`).
- R122a and R126 set mock-ups first for what the owner will use. The blend's critique read every other page through the owner's request and for completeness (`critique.md`, BO and BC). No critic reads `account.html`.
- The overview's token table lists four `--preview-*` tokens (`index.html:735`). Ruling 5 drops them, and `web/src/theme.css:152` to `:155` and `Me.module.css:31` to `:36` use today's. Nothing says who corrects the overview.

**Why it matters.** The setting is the one new thing the owner will look for. A drawing made by its own builder, after the spec is frozen, unread by a critic and never compared, is the weakest spec in the step.

**Change.**
- Draw `account.html` on `look-blend` before the merge, in the design round, with one critic read through the owner's request, low stress and completeness. The critic also checks that the owner's own word finds the setting: R125 quotes the owner calling Slate and Graphite "themes", while the page says "Palette". The section's heading or the group's one line says so, for example "Palette: the colours of either theme". It draws the whole page, the app bar's account menu open (LO-03), the sending state, and both theme previews in each palette.
- Section 4.1 lists it, and section 5 captures it in all four looks at both sizes.
- Put a link to it on BAT-15 before the build, so the owner can look first. That is status, as ruling 8 wants, but before the build rather than after.
- When ruling 5 is made, the overview's "Theme previews" row is corrected, as ruling 6 does for "beside Inter's".

### LO-10 · should · A browser with nothing stored still paints Slate dark first

**Evidence.**
- `boot.js` reads this browser's last look (section 2.5). `index.html` carries `data-theme="dark" data-palette="slate"` for a browser with nothing stored. The account's look arrives with `auth.session` (`web/src/session.tsx:78`, which applies the theme today).
- R125: "The choice is stored with the account, so it follows the person across browsers." The first load in a new browser, or after storage is cleared, is that case. So is a browser that last showed Slate when the account has since moved to Graphite elsewhere.
- `p30` checks "a reload, and another browser signed in as the same person" (section 7) by the end state. Nothing checks or names the first frames.

**Why it matters.** A Graphite or light account opening Baton in a new browser sees a Slate dark page, then the switch: the flash this step means to remove. The plan's wording ("before anything paints") reads as if no flash is left.

**Change.** Either:
- the server stamps `data-theme` and `data-palette` into `index.html` from the session cookie when it serves the page (`internal/httpapi/ui.go:112` to `:132` serves it per request), with `Vary: Cookie` and private caching; or
- section 2.5 says plainly that a browser with nothing stored, or with a stale look, shows the default until `auth.session` answers, and the owner's message says so too.

Ruling 3 names which.

### LO-11 · should · A palette's shown name and line live in code, so new values under an old id show the wrong name

**Evidence.**
- Section 2.1: "New values for a shipped palette, under its name: One run of the script. A token-file swap."
- Section 9: `palettes: Record<Palette, { name: string; line: string }>` in `web/src/lib/look.ts` holds "Slate" and "cool blue-greys and a quiet indigo" (section 2.4).
- The candidates are not Slate. G is "a steel blue halfway between Slate's indigo and Graphite's teal", D "looks like Graphite" (README, "The palettes").
- A palette under a new name needs the API's enum, the web's list and the specs (section 2.1's table).

**Why it matters.** If the owner picks G in Slate's place, the "token-file swap" leaves the account page offering "Slate: cool blue-greys and a quiet indigo" over steel blue. The other route is an API change. Neither is the token-file swap the brief asks for.

**Change.**
- The stored id is opaque and stays. The shown name and line travel with the token file. The script reads them from the blend palette file's header, or from a two-line manifest beside it, into a generated module that `look.ts` imports.
- The API's enum and the web's list are generated from `web/src/palettes/`, and a test checks that they agree.
- Section 2.1's table then reads: new values, a new name or line for a shipped id, and a new id are each a token file and one run of the script. Only moving people between ids needs a ruling.

## 5. What the owner is told

### LO-12 · should · Accepted departures and palette value changes reach the coordinator, not the owner

**Evidence.**
- Section 5, what does not count: "a departure that the results list with its reason and the coordinator accepts".
- Ruling 4: a contrast fix "is made in the blend's palette file first, with the coordinator's agreement". Graphite was settled as drawn (R125; `critique.md`, M3).
- Section 10, step 8: "The owner is then told what changed and where to choose Graphite."

**Why it matters.** The owner found the last drift themselves. Every departure the coordinator accepts is a place the app will differ from what the owner chose. If the owner first meets it on the screen, it is the same experience again, however good the reason.

**Change.**
- Step 8's message to the owner lists every accepted departure, one line each with its page and reason, and links the side-by-side captures.
- Any change to a value of Slate or Graphite, contrast fixes included, is listed in that message with the old and new value and the pair it fixes.
- BAT-15's summary says how many departures were accepted, at each stage change.

## 6. Nits

### LO-13 · nit · The "no literal colour" rule has no test, and one literal is left

**Evidence.** Section 4.3: each page "holds no literal colour"; section 9: "A page fixer never adds a colour." No test enforces either. `web/src/ui/Button.module.css:273` to `:274` sets a primary button's key hint edge to `rgb(255 255 255 / 0.4)`, which the blend names `--on-accent-edge` (`blend.css:35`). `blend.css:5` to `:11` states the rule as the blend keeps it.

**Why it matters.** That literal is calm's key hint surviving on every primary button, in every palette and theme, and without a test the next page fixer can add another.

**Change.** A Vitest test scans every CSS module and `theme.css` for colour literals outside the palette files, allowing only `transparent`, `currentColor` and `black` inside a mask, as `blend.css` does. The key hint takes `--on-accent-edge`.

### LO-14 · nit · Disabling the radios while one sends drops the keyboard's focus

**Evidence.** Today's theme radios are `disabled={submit.busy}` (`web/src/pages/Me.tsx:67`). In a radio group an arrow key chooses, so section 2.4's "both groups wait while one sends" disables the radio that has the focus. A browser moves the focus off a control that becomes disabled.

**Why it matters.** The owner choosing a palette with the arrows would be dropped out of the group after each choice, and a second arrow press would do nothing, on the one page this step adds.

**Change.** While one sends, the groups ignore a change and say so with `aria-disabled`, but stay focusable. `p30`'s keyboard case presses an arrow twice in a row and finds the focus still on the group.

### LO-15 · nit · Three touch queries today; the plan names one

**Evidence.** Section 3: "The touch query becomes `(max-width: 699px), (pointer: coarse)`." The kit has three forms: `(pointer: coarse)` (`web/src/pages/board/Board.module.css:217`, `web/src/pages/ticket/Stream.module.css:265`), `(hover: none) and (pointer: coarse)` (`web/src/components/AppBar.module.css:126`) and `(max-width: 699px), (hover: none) and (pointer: coarse)` (`web/src/ui/Button.module.css:277`).

**Why it matters.** On a touch laptop some rules would give 44-pixel targets and others 32, so one screen would mix two sizes, and section 5's target checks would pass or fail by which rule a control uses.

**Change.** Section 3 says that every target-size rule uses the blend's query, and that `(hover: none)` stays only where a rule is about hover, such as hiding the shortcuts help.

## Disposition (2026-10-20)

Every finding was checked against the code on `rename-step` at 337d571 and the blend at 386db10, and all 15 are accepted. Two are taken in a form that differs from the one proposed, and the table gives the evidence. The plan's revision is 6beee62.

| Id | Severity | Disposition | Where it landed |
|---|---|---|---|
| LO-01 | blocker | Accepted | This lands as LC-01 does: the inputs and R127's paragraph, section 1, cases in `p32` to `p39`, ruling 9 told, and no cut line. Section 4.1 gains a row that names `decision-visuals.html`'s view 4 and the edges screen of `decision-visuals-phone.html`, with only the pieces tagged "Look step". The short phone phrases are left out of the cases: `decision-visuals.md` #6 gives them to the phone's Look first row, which is 2c's |
| LO-02 | blocker | Accepted | Section 5 adds a structure inventory from Playwright's aria snapshot, with a per-page ignore list, and a longer list of anchors. Each anchor is measured by its size, padding and offset inside its parent. A primaries count covers every capture, in the topmost view. Section 11 never cuts these checks for section 4.1's pages. Ruling 14 says the same |
| LO-03 | blocker | Accepted | Section 4.3: B4 writes a layout for each page and dialog at the contract, with a default frame given for each, and the coordinator accepts them. The account menu, Menu open and the switcher's list are drawn in the design round, before the freeze (section 10, step 2; ruling 15). Section 3 gains a type-role table from `blend.css`. The overlay list gains the board's and an entry's "…" menus |
| LO-04 | should | Accepted | Section 5 ("The before inventory"), section 9 (B4) and section 10, step 4. Fixers close their pages' lists, and the confirmation checks them |
| LO-05 | should | Accepted | Section 5 ("Fonts at capture"): requests to Google Fonts go to the step's own files, and `document.fonts.check` is recorded for both families. Phone mock-ups are captured as element screenshots of each `.screen` |
| LO-06 | should | Accepted | Section 4.1 names both kinds of Next. The sent state is drawn in the design round. Section 7 adds Approve's Next to `p32` to `p39`. The after-send states are captured in four looks. Section 11 never cuts Approve's Next |
| LO-07 | should | Accepted | The design round draws the whole account page before the freeze, and one critic reads it. That includes the owner's word "themes" (section 10, step 2; ruling 8). Section 4.1 lists the page. The coordinator links it on BAT-15 before the build and corrects the overview's "Theme previews" row. R121c's switch is on the page (LC-06) |
| LO-08 | should | Accepted | The design round draws a rendered markdown sample. Section 3 maps each element to a role, and section 4.2 captures a description that holds every element |
| LO-09 | should | Accepted | Section 5 and ruling 16: section 4.1's pages are also captured at 1440 × 900, in Slate, light and dark. The owner's usual window size is captured too if they give it, but nothing waits on that answer |
| LO-10 | should | Accepted, second form | Section 2.5 ("What is left"), ruling 3 and section 10, step 9 say plainly what shows first, and the owner is told. Stamping the look from the session cookie is ruling 3's alternative. It would put a session read on the path that serves static files, and make that path's caching depend on the cookie. All it would change is the first frames of the loading shell, since `App` renders `ShellLoading` until `auth.session` answers |
| LO-11 | should | Accepted, with one difference | Section 2.1, section 9 and ruling 4: `palettes.json` holds each id's blend file, name and line. Ids are opaque. `index.ts` is generated from it for `look.ts`. New values or a new name under a shipped id need one entry and one run. A new id still needs the API enum's one tag and a regenerated OpenAPI, which a test checks against `palettes.json`. Generating a Go struct tag from a web file would put the web build in the server's path |
| LO-12 | should | Accepted | Section 10, step 9 and ruling 17: the owner's message lists every accepted departure, with its captures, and every change to a Slate or Graphite value. BAT-15 counts the departures at each stage change. Sections 5 and 11 point to it |
| LO-13 | nit | Accepted | Section 4.3 ("No literal colour") adds a Vitest test, which section 7 lists. The key hint takes `--on-accent-edge` |
| LO-14 | nit | Accepted | Section 2.4: while one sends, the controls use `aria-disabled` and stay focusable. Section 7's `p30` presses an arrow twice and checks that the focus stays in the group |
| LO-15 | nit | Accepted | Section 3 ("Targets"): every rule that sets a target's size uses the blend's query. Hover rules keep `(hover: none)`, and layout rules stay on width alone |
