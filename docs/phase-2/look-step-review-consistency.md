# Look step plan: consistency review

**Lens.** Consistency with the code and the rulings:
- the theme's storage, operation and session reply as built;
- the migration number against every range and the release guard;
- the scans (R113, R123, R124);
- the kit and pages the plan names;
- the CSP for fonts;
- the order after the rename and before 2c (R122c, R126);
- nothing that reverses an owner decision.

**What was read.**
- `docs/phase-2/look-step-plan.md` on `look-blend` at 524181c.
- The rulings R110, R113, R114, R119 to R124 on `rename-step`, and R125 to R127 on `phase-2-build` (R127 is at 0441d9d, nine minutes before the plan's first commit).
- The blend: `docs/design/blend/` (README, `index.html`, `blend.css`, `palettes/`, `decision-visuals.md`, `switcher.js`).
- The 2c plan, the proposals step plan and the polish results on `rename-step`.
- The code on `rename-step` at a2da2c7: `internal/api/identity.go`, `internal/identity/`, `internal/store/` and its migrations, `internal/apitest/upgrade_test.go`, `internal/httpapi/`, `internal/app/local.go`, `tools/namescan/`, `web/` (theme, fonts, kit, pages, specs, scripts), `docs/phase-1/api-reference.md` and the README.
- goose v3.28.0, the version `go.mod` pins, from the module cache.

Nothing was run but one check: the contrast pairs in section 11 were recomputed from `c.css` and `b.css`, and they match the plan.

**Result.** 17 findings: 1 blocker, 7 should-fix, 9 nits.

What holds:
- The server side matches the code. `theme` is a column on `actor` with no CHECK (`00001_instance.sql:29`). `createActor` writes `'dark'` as a literal (`account.go:531-533`). `updateActor` writes every field (`account.go:585`). `me.update`'s Rules message is the one the plan quotes (`account.go:289`). `PersonView` reaches `SignedIn`, `AuthSessionOut`, `person.get` and `person.list` (`identity.go:13-60`, `125-134`).
- The floor is unchanged (`internal/auth/testdata/floor.json:27`).
- The CSP allows same-origin fonts and a same-origin classic script (`headers.go:17`). `check-bundle.mjs` passes a `src` script with no body (`check-bundle.mjs:18-22`). A root file is served `no-cache` and `assets/` as immutable (`ui.go:120-127`).
- 07500 clashes with nothing. No plan on `rename-step` or `phase-2-build` claims 07004 to 07999 now that the proposals step uses 08100. The release-guard reasoning is right, and the code makes it stronger (LC-02).
- The spec numbers are free: `p01` to `p29` exist, and `p30` onward do not.
- The palettes: all seven palette files define the same 50 tokens, and each `--select-arrow` is drawn in its block's `--text-muted`, as `23-selects` checks.
- Nothing reverses an owner decision. Decide's Next is kept.

The gaps:
- R127 is missing from the plan, and it moves three pieces into this step;
- two upgrade-test and plan-to-plan follow-ons of 07500;
- the preview tokens;
- R121c's account switch;
- C4's description row;
- the font licence clause.

## Findings

| # | Severity | Title |
|---|---|---|
| LC-01 | blocker | R127 rules #4, #6 and #9 into the look step; the plan makes them conditional and cuts them first |
| LC-02 | should | goose refuses an out-of-order migration; it does not skip it |
| LC-03 | should | `followupWorld` gains `next: {7500}`, and its test's "Nothing is pending" stops being true |
| LC-04 | should | Ruling 13 names too few of the 2c plan's places that 07500 changes |
| LC-05 | should | The `--preview-*` tokens: the plan says both "every token" and "not carried over", and the app already has them |
| LC-06 | should | R121c's shortcuts switch belongs on the account page the step redraws; the plan says R121c is "as built" |
| LC-07 | should | C4 caps the description at 1 line, the app at 6; section 8 rewrites only the arithmetic |
| LC-08 | should | Line 168 edits a licence that R124 says stays word for word |
| LC-09 | nit | The bundle scan reads the new woff2 files |
| LC-10 | nit | p31's `font/woff2` check depends on the host's MIME table |
| LC-11 | nit | `audit verify` does read actor rows, through the identity module's checks |
| LC-12 | nit | R125 puts the palettes in `theme.css`; the plan uses `web/src/palettes/` |
| LC-13 | nit | Files the renames touch that no builder owns |
| LC-14 | nit | "A new agent reading `slate`": `AgentView` has no palette |
| LC-15 | nit | `TestNoHistoryNotes` is the R114 gate for the comment sweep |
| LC-16 | nit | Decide's own Next is not named; two of the kit's "new props" exist |
| LC-17 | nit | Section 8 misses three product-doc lines the palette makes untrue |

### LC-01 · blocker · R127 rules #4, #6 and #9 into the look step; the plan makes them conditional and cuts them first

**Evidence.**
- R127 (`coordinator-rulings-2026-10-13.md:641-665` on `phase-2-build`, 0441d9d, committed before the plan's 7fde77e): "The rulings below are reversible defaults, recorded for the owner." Under "**The look step, web only:**":
  - the context stays open (R99);
  - "a trade-off shows whole, never clamped" (#4);
  - "every link says where it opens" (#6);
  - "evidence shows its kind, host and the end of its path" (#9).
- The plan never cites R127. Its inputs (line 15) are "R110 and R121 to R126".
- The scope table (line 36): the pieces are in scope only "if the owner accepts them by the contract (ruling 9)".
- Ruling 9 (lines 575-577): "They are in scope only if the owner accepts them by the contract. Otherwise they follow the confirmation as a small web change."
- Cut line 1 (line 524) cuts them before anything else.
- `decision-visuals.md:28-33` tags all three "The look step · The web only".

**Why it matters.** The owner asked for clearer cards ("Anything to improve here on the UI/UX/visuals?"). The coordinator ruled the answer into this step, and the owner will not be asked to accept it. As written, the step waits for an acceptance that is not coming, then drops the pieces as its first cut. The owner then sees no change to the cards they asked about.

**Fix.**
- Add R127 to the inputs, and say what it settles: #1, #4, #6 and #9 in the look step; the API's `looks` in 2c; pictures in slice 4; nothing answered from a picture or a link; the CSP unchanged.
- Rewrite ruling 9 as told, not asked: the pieces are built by R127's reversible defaults.
- Move them out of the scope table's conditional row and into B3's Decide fixer (section 9). They join the fidelity captures against `decision-visuals.html` and `decision-visuals-phone.html`.
- Give them a structure spec in `p32` to `p39`: a trade-off of the write limit shown whole; a link's host shown; evidence's kind, host and end of path.
- Drop cut line 1, or make it a cut only through the coordinator.
- Remove "#4, #6 and #9 wait on the owner" from the unsettled list. R127 also restates Decide's next-card flow, so the Next paragraph (line 208) can cite it.

### LC-02 · should · goose refuses an out-of-order migration; it does not skip it

**Evidence.**
- Plan line 76: "goose skips such numbers on an upgraded database". Ruling 1 (line 547): "goose would skip them on the owner's database".
- `internal/store/migrate.go:40-42` builds the provider with `WithGoMigrations` and `WithDisableGlobalRegistry`, and without `WithAllowOutofOrder`.
- goose v3.28.0, `provider_options.go:177-179`: "By default, goose will raise an error if it encounters a missing migration." `provider.go:379-381`: "we want to surface an error if there are older unapplied migrations."
- The plan inherits the word from the guard's own comment (`migrations/05_released_test.go:16`: "goose would skip a number below one already applied").
- "Released before 2c" rests on O4, the owner's demo upgrading at each confirmation (proposals step plan, line 266). R122c gives the order of the builds, not the releases.

**Why it matters.** The ruling the plan asks for rests on this sentence. The real effect is worse than a skip. After an 08200 release, the owner's `baton migrate` and `baton serve` would refuse 2c's build outright ("found 8 missing (out-of-order) migrations"), so the owner's server would not start on the upgrade. That strengthens the case for 07500, and the coordinator should rule on the true effect.

**Fix.**
- Lines 76 and 547 say that goose refuses to migrate, and `serve` with it, naming the missing numbers.
- Cite `migrate.go:40` and goose's default.
- Cite O4 for "released to the owner's demo before 2c".
- The comment in `05_released_test.go` is product code and says something untrue (R114a). B1 corrects it when it re-pins at the confirmation, since it owns that file.

### LC-03 · should · `followupWorld` gains `next: {7500}`, and its test's "Nothing is pending" stops being true

**Evidence.**
- `internal/apitest/upgrade_test.go:83-85`: `next` "lists the first migrations the upgrade must apply, in order, those the next slice's plan names".
- `upgrade_test.go:111`: `followupWorld` has no `next`.
- `upgrade_test.go:390-392`: the pending list must equal every known migration above the fixture's, starting with `next`.
- `upgrade_test.go:1243-1244`, `TestUpgradeFromFollowupWorld`'s doc: "at 07003, on each engine. Nothing is pending, so baton migrate applies nothing".
- Plan section 7, the Upgrade row (line 335): "`TestUpgradeFromFollowupWorld`, extended … checks that 07500 applies with no event". It names neither the field nor the comment.

**Why it matters.** Without `next`, the test still passes with 07500 pending, so nothing pins 07500 as the next migration. A later number slipped in below it would go unseen. The doc comment would then state something false (R114a), and `TestNoHistoryNotes` does not catch that kind.

**Fix.** Section 7's Upgrade row:
- `followupWorld` gains `next: []int64{7500}`, "the migration the look step plan names";
- the test's doc comment says what is true then: 07500 is pending; it applies with no event; every actor reads `slate`; then the world works end to end, as now.

### LC-04 · should · Ruling 13 names too few of the 2c plan's places that 07500 changes

**Evidence.**
- Plan ruling 13 (lines 586-591): "The 2c plan's sections 3, 6 and 13 say so at its next edit. The proposals, find and GitHub steps' numbers do not change."
- The 2c plan on `rename-step` also says:
  - section 7, line 316: `TestUpgradeFromRenameWorld` with a fixture "made at the rename step's confirmed commit" (`--commit <rename-confirmed>`, `rename-world.json`);
  - line 324: "`migrate --plan` lists 08000 to 08007". On a 07003 fixture it would list 07500 first;
  - line 340: "`followupWorld` gains `next` (08000 to 08007)". After LC-03 it is `{7500}`, and 2c changes nothing there;
  - ruling 15 (line 481): the anchor and the fixture "under R119" are the rename's confirmed commit;
  - ruling 16 (line 482): the find step "pins 08000 to 08103 with `lastReleased` 8103".
- The proposals step plan, line 85: "It pins all 18 files, 00001 to 07003 … 2c pins 08000 to 08007 … So this step's contract finds them all pinned." 07500 is missing from that list.
- R120b, amendment 3: 2c's contract "start[s] right after the fast-forward of `phase-2-build`". R122c's order now puts the look step there.

**Why it matters.** 2c's builders read their own plan. If they follow section 7 and ruling 15, they make the fixture at the rename's commit and assert a pending list without 07500, and the upgrade test fails on its first run. The proposals step's contract would then look for 18 pinned files and find 19.

**Fix.** Ruling 13 lists every place:
- the 2c plan's sections 3, 6, 7 and 13 and rulings 15 and 16, with the fixture's commit and name (from the look step's confirmed commit; a name such as `look-world.json`, or `rename-world.json` kept but made there);
- its `migrate --plan` list;
- line 340 dropped;
- the proposals plan's line 85, which gains 07500;
- R120b-3, superseded by R122c's order.

### LC-05 · should · The `--preview-*` tokens: the plan says both "every token" and "not carried over", and the app already has them

**Evidence.**
- Plan line 54: both blocks hold "every token the overview lists under 'Tokens a palette defines'". That list includes "Theme previews --preview-dark-bg --preview-dark-accent --preview-light-bg --preview-light-accent" (`docs/design/blend/index.html:735`). The same line says "The four `--preview-*` tokens are not carried over".
- Plan line 56: the generator "keeps the unscoped light and dark blocks, rewrites their selectors and drops the scoped `.pal-*` copies". Those blocks hold the four tokens (`palettes/c.css:100-106` and `183-189`; `b.css:88-94`, `162-168`).
- Ruling 4 (line 557): "A departure … is made in the blend's palette file first". Ruling 5 (line 560) departs from the blend's file without changing it.
- The app already defines all four (`web/src/theme.css:150-155`), and the account page draws its theme swatches from them (`web/src/pages/Me.module.css:32`, `36`). The plan never says so.

**Why it matters.**
- As written, the generator carries the tokens over and the parity test passes. The "every token" check either needs them or fails without them.
- Ruling 4's rule that spec and app never differ is broken by ruling 5 on day one.
- A builder reading ruling 5 as "the blend's tokens" may leave theme.css's four and Me's swatches in place. theme.css then holds colour of its own, against section 2.1's table.

**Fix.** Pick one, and say it in rulings 4 and 5:
- **(a)** Remove the four from the blend's palette files and the overview's table first (ruling 4's rule). The generator then needs no special case. Or:
- **(b)** Keep them in the blend, and have the generator and the token check drop exactly these four, by name, as a stated exception to ruling 4.

Either way:
- section 2.1 says theme.css's four `--preview-*` (lines 150-155) and Me's two gradient swatches go;
- the token check's list is "Tokens a palette defines" minus Theme previews.

R125 lists "the preview tokens". The owner's words were "each with a small preview", which scoped palettes keep, so this needs only the coordinator.

### LC-06 · should · R121c's shortcuts switch belongs on the account page the step redraws; the plan says R121c is "as built"

**Evidence.**
- R121c (`coordinator-rulings-2026-10-13.md:901` on `rename-step`): "R1-35: single-key shortcuts are on by default, and the account page has a switch to turn them off (WCAG 2.1.4)."
- `docs/phase-2/ui-polish-results.md:1501`: "**Not built.** The account page has no such switch, and `installShortcuts` reads none." Lines 1498 and 1500 record F18 and R1-05(c) as not built too.
- `web/src/pages/Me.tsx:33-36`: Theme, Display name, Password, Connections. There is no switch.
- Plan line 216, under "The rulings each page was built to": "R121b and R121c, as built."
- Plan section 2.4 and ruling 8 redraw the account page and draw `docs/design/blend/account.html` first. Neither mentions the switch.

**Why it matters.**
- "As built" is untrue for three of R121c's six items. A reviewer checking "nothing that polish built is lost" will not look for them.
- The account page is drawn and built once in this step. Adding the switch later means a second mock-up and a second side-by-side round.
- If the switch is stored per account, as polish's recommended shape says ("a per-account switch on /me"), it is a column like `palette`. A separate migration later costs another number and another release.

**Fix.**
- Line 216 says which of R121c's items are built (F29 in part, R1-50, S8) and which are not (F18, R1-05(c), R1-35).
- Ruling 8 decides R1-35 one way or the other:
  - **build it:** draw the switch in `account.html`, say where it is stored (and if on the account, in 07500 beside `palette`), and have `installShortcuts` read it; or
  - **leave it:** say so with R121c cited, so the mock-up leaves room for it.
- F18 (sticky column heads) meets the board fixer's work. Say whether the blend's board draws it.

### LC-07 · should · C4 caps the description at 1 line, the app at 6; section 8 rewrites only the arithmetic

**Evidence.**
- Plan line 318: "The caps stay: title 2 lines, goal 2, status 3, next step 2, the description 6, flags 1." Ruling 12 (line 584): "C4's caps do not change, and its arithmetic is rewritten".
- `docs/phase-1/api-reference.md:435`, C4's Summary row: "Goal 2 lines, status 3, next step 2, notes 1 | 8".
- The app clamps the description (`summary.notes`) at 6 lines: `web/src/pages/ticket/SummaryPanel.module.css:79`, `25-summary-first.spec.ts:5` and `:102`, `p09-description.spec.ts:16`.
- Plan section 8 (line 376) rewrites "The arithmetic at 1280×800" and says "The caps do not change".

**Why it matters.**
- The plan calls a 6-line cap C4's, and C4 says 1 line.
- B4's measurement will count 6 lines of description. The rewritten arithmetic then adds up to more than C4's own table allows (8 lines for the summary), and the reference stays untrue under R114a.
- Ruling 12's owner question ("larger type or one screen") would be asked against the wrong cap.

**Fix.**
- Section 8's C4 rewrite also corrects the Summary row: "the description 6 lines", with its total.
- The rows the app moved to the side column (Decisions, At a glance, Details) are named as the arithmetic names them.
- Line 318 says "the caps `25-summary-first` checks" or cites the corrected row.

### LC-08 · should · Line 168 edits a licence that R124 says stays word for word

**Evidence.**
- Plan line 168: "Each `OFL.txt` is the project's licence, word for word. If a copy's copyright line gives an email address, the project's URL takes its place, as was done for Inter."
- R124, G73 (`coordinator-rulings-2026-10-13.md:969` on `rename-step`): "a licence must stay word for word."
- `web/src/fonts/OFL.txt:1` gives a URL. The file has one commit (c357f1f), which added it with that line, so the repository shows no edit. Inter's upstream licence gives that URL.

**Why it matters.** The two sentences contradict each other, and the second contradicts R124. "As was done for Inter" has no record behind it. If an upstream licence did give an email, the committed-file rule (no email addresses) and R124 would conflict. That conflict is the coordinator's to rule, not a builder's to settle by editing third-party text.

**Fix.**
- B2 checks both upstream licences at the contract.
- If neither gives an email, delete the clause.
- If one does, the contract stops and asks the coordinator to rule. The licence's file is passed over by exact path (R124), but the email rule is about what Baton commits.

### LC-09 · nit · The bundle scan reads the new woff2 files

**Evidence.**
- `tools/namescan/files_test.go:45` and `:65` (`TestBundleSeeded`) plant a word in `assets/fonts/plain.woff2` and expect a finding. The bundle scan reads font files byte by byte, and nothing in `web/dist` is passed over.
- Plan section 7's Tree scan row (line 337) covers only `TestInScope` and the licence paths.

**Why it matters.** WOFF2 table data is Brotli-compressed, so a match is very unlikely. Still, the plan's checks list omits a scan that reads the new files, and has no answer if it does match.

**Fix.** The Tree scan row adds: the bundle scan reads both new woff2 files at the contract. On a hit, B2 re-subsets the files rather than adding a pass-over.

### LC-10 · nit · p31's `font/woff2` check depends on the host's MIME table

**Evidence.**
- Plan line 354: p31 checks "the fonts are served from the origin as `font/woff2`".
- `internal/httpapi/ui.go:127` serves through `http.ServeContent`, which types a file by extension. Go's built-in table (`mime/type.go`) has no `.woff2`. It comes from the host's `mime.types` (on this Mac, `/etc/apache2/mime.types`), and CI runs on `ubuntu-24.04` (`.github/workflows/check-all.yml:33`).
- The test proxy maps it itself (`web/e2e/support/uiproxy.ts:24`).

**Why it matters.** p31 checks the host, not Baton. On a host without the entry, the font is served as `application/octet-stream`. Browsers still load it, but p31 fails.

**Fix.** Either B1 registers the type (`mime.AddExtensionType(".woff2", "font/woff2")` beside `serveUI`, with a row in `ui_test.go`), or p31 drops the type check and keeps the origin and caching checks.

### LC-11 · nit · `audit verify` does read actor rows, through the identity module's checks

**Evidence.**
- Plan line 83: "`audit verify` reads no actor row (read in `internal/check`)".
- `baton audit verify` runs `app.AuditChecks` (`internal/app/local.go:49-54`), which appends each module's checks. Identity's include `FROM actor` queries (`internal/identity/check.go:22`, `24`, `38`, `83`; `module.go:68`).

**Why it matters.** The conclusion holds: no check reads `theme`, so none will read `palette`. The reason given is wrong, and a reviewer checking it finds the opposite.

**Fix.** "No check `audit verify` runs reads `theme`, so none reads `palette` (`internal/check`; `internal/identity/check.go`)."

### LC-12 · nit · R125 puts the palettes in `theme.css`; the plan uses `web/src/palettes/`

**Evidence.** R125: "both palettes as token sets in `web/src/theme.css`". Plan section 2.1 (lines 43-47): `web/src/palettes/slate.css` and `graphite.css`, imported by theme.css. The summary names only two departures from R125: the migration number and the preview tokens.

**Why it matters.** It departs from R125's letter, though not its intent. The coordinator should rule on every departure, not two of three.

**Fix.** Name it in ruling 4: one file per palette, generated, imported by `theme.css`, so a palette swap touches one file.

### LC-13 · nit · Files the renames touch that no builder owns

**Evidence.**
- `web/ui-guardcases.txt:65` names `ui_theme_cached` and `src/lib/theme.test.ts`. Plan line 134 renames the guard, but section 9 gives the file to no builder. `guard-check.mjs` fails on a case naming an undeclared guard.
- `tools/namescan/names_test.go:176-178` pins `web/src/fonts/OFL.txt` as passed over, and `inter.css` and `OFL.md` beside it as read. Those last two prove the pass-over is by exact path. Plan line 337 only removes Inter's entry.
- `setTheme` also lives in `15-contrast.spec.ts:21`, `23-selects.spec.ts:11` and, as `themeFirst`, in `p29-board-sideways.spec.ts:112`. Plan line 368 renames only the one in `e2e/support/ticket.ts`.
- `web/src/lib/team.test.ts:24` builds a `PersonView` with `theme`. The regenerated `schema.d.ts` makes `palette` required, so the typecheck fails.

**Fix.**
- B2 owns `web/ui-guardcases.txt` and `team.test.ts`'s fixture.
- `TestInScope` keeps a sibling pair for each new licence (`web/src/fonts/fonts.css` and `web/src/fonts/nunito-sans/OFL.md` read).
- B4 owns all three theme helpers, and folds them into `setLook`.

### LC-14 · nit · "A new agent reading `slate`": `AgentView` has no palette

**Evidence.** Plan line 333, `TestMeUpdatePalette`: "a new person and a new agent reading `slate`". `AgentView` (`internal/api/identity.go:55-61`) has neither `theme` nor `palette`, and `agent.get` returns it.

**Fix.** "A new agent's row holds `slate`," read from the table, or drop the agent half.

### LC-15 · nit · `TestNoHistoryNotes` is the R114 gate for the comment sweep

**Evidence.**
- `rename-step` moved from the plan's 5886651 to a2da2c7, which settles `tools/namescan/history_test.go`. Its regex (lines 17-19) matches "old look", "the old look", "the old name" and the like, in every file in the tree scan's scope, `docs/design/` included (R123).
- Plan section 7 (line 361) and section 11 (line 518) speak of "the old look's numbers". Spec comments that copy the phrase fail the test.

**Fix.**
- Section 4.3's comment sweep and section 7's spec rule name `TestNoHistoryNotes` as the gate.
- They say each spec's comment states the blend's value and the rule it cites, never what it replaced.
- Update the anchor to the commit the step starts from.

### LC-16 · nit · Decide's own Next is not named; two of the kit's "new props" exist

**Evidence.**
- Plan line 208 names the decision page's `NextStep` and `/approve`'s `ApproveNext`. Decide's own card has its own Next after a send (`web/src/pages/Decide.tsx:342-361`: `afterSent`, "Next: {n} to answer, {key}", and `queueNext`). That is the phone flow the blend's `decision-phone.html` draws.
- Plan line 408: "`Avatar`: sizes 20 to 40, and a pending face". `Avatar` already takes `pending` (`web/src/ui/Who.tsx:24`, used in `team/Waiting.tsx:102`). Its sizes are `'sm' | 'lg'`. The app bar draws its own avatar span, not `Avatar` (`AppBar.tsx:266`).

**Fix.**
- Line 208 adds Decide's `afterSent` and `queueNext` (testids `next-decision` and `queue-next`) to what B3's Decide fixer keeps.
- Line 408 says "sizes 20 to 40 in place of `sm` and `lg`", keeps `pending` as it is, and says whether the app bar moves to the kit's `Avatar`.

### LC-17 · nit · Section 8 misses three product-doc lines the palette makes untrue

**Evidence.**
- `docs/phase-1/api-reference.md:541`, E1's `actor` row, lists `display_name`, `operator`, `password_hash` and the rest, but neither `theme` nor `palette`.
- `api-reference.md:465`, C5's Themes line, ends: "an automated WCAG AA contrast check runs … in both themes". After the step it runs in both palettes too (`15-contrast`).
- `api-reference.md:1090`, S8: "unscrolled at 1280×800 in both themes".

**Fix.** Section 8 adds:
- E1's `actor` row: "for people, `theme` and `palette`";
- C5's contrast line: "in both palettes and both themes";
- S8: "in each palette and theme", or leave S8 to the themes and say why.

## Disposition (2026-10-20)

Every finding was checked against the code on `rename-step` at 337d571 and the blend at 386db10, and all 17 are accepted. The plan's revision is 6beee62. The table says where each one landed.

| # | Severity | Disposition | Where it landed |
|---|---|---|---|
| LC-01 | blocker | Accepted | The inputs cite R127, and a new paragraph says what it settles. Section 1 and section 4.1 (a row for R127's pieces) put #4, #6 and #9 in scope. Section 9 gives them to B3's Decide fixer, and section 7 names their `p32` to `p39` cases. Section 11 drops the cut line and lists them under "Never cut". Ruling 9 is told, not asked. The plan holds no unsettled list, and neither does the blend. If the coordinator's own notes carry one, the line is removed there |
| LC-02 | should | Accepted | Section 2.2 and ruling 1 now say that goose refuses the build, and that `baton serve` (`internal/app/app.go` opens the store with its migrations) and `baton migrate` refuse with it. They cite `migrate.go:40` and O4. B1 corrects the guard's comment in `05_released_test.go` when it re-pins (section 2.2). Checked in goose v3.28.0's `provider_options.go` and `provider.go` |
| LC-03 | should | Accepted | Section 7's Upgrade row: `followupWorld` gains `next: []int64{7500}`, and the test's doc comment says 07500 is pending and applies with no event. B1 owns `upgrade_test.go` (section 9) |
| LC-04 | should | Accepted | Ruling 13 lists the edits. In the 2c plan: sections 3, 6, 7, 11 and 13, rulings 15 and 16, the `followupWorld` row, and the fixture's commit and name. In the proposals step plan: its pinned files. It also says that R122c's order supersedes R120b's third amendment. Section 11 was added because the 2c plan's risk row names the pins |
| LC-05 | should | Accepted, option (b) | Section 2.1 and ruling 5: the generator and the token check drop exactly the four `--preview-*` tokens, by name, as ruling 4's one stated exception. `theme.css`'s four tokens and the account page's gradient swatches go. The coordinator corrects the overview's row in the design round. Option (a) is ruling 5's alternative, since it edits seven blend files |
| LC-06 | should | Accepted: the switch is built | Section 4.1 lists R121c item by item. Sections 2.2 to 2.4 store the switch on the account, beside the palette in 07500. `installShortcuts` reads it, and the shortcuts help names it. Ruling 8 gives a browser-only switch as the alternative. The blend's board does not draw F18: `blend.css` makes only the app bar, lane heads and Send bar sticky. So F18 stays not built, for polish's recorded reasons |
| LC-07 | should | Accepted | Section 6 cites the caps that `25-summary-first` checks. Section 8 corrects C4's Summary row to the description's 6 lines, with its total, and names the side column's blocks. Ruling 12 says the same |
| LC-08 | should | Accepted | Section 3 and ruling 7: the "as was done for Inter" clause is gone. B2 reads both upstream licences at the contract. If either gives an email address, the contract stops for the coordinator |
| LC-09 | nit | Accepted, widened | Section 3 ("The scans") and section 7: the tree scan reads the woff2 files in `web/src/fonts` too, since they are in its scope, and both scans run over them at the contract. On a match, B2 re-subsets the files |
| LC-10 | nit | Accepted, first option | Section 3 ("Serving"), ruling 7 and section 7's Serving row: B1 registers `.woff2` as `font/woff2`, with a row in `ui_test.go`. p31 also runs against `baton serve`'s own UI, since the test proxy maps `.woff2` itself (`uiproxy.ts`) |
| LC-11 | nit | Accepted | Section 2.2: no check reads `theme`, and identity's checks read `actor` rows for other columns |
| LC-12 | nit | Accepted | Section 2.1 and ruling 4 name the departure from R125's wording, and give the reason for it |
| LC-13 | nit | Accepted | B2 owns `web/ui-guardcases.txt` and the Vitest fixtures that build a `PersonView`, such as `team.test.ts`'s (sections 2.5, 7 and 9). `TestInScope` pins a sibling of each new licence as read (sections 3 and 7). B4 folds all three theme helpers into `setLook` (sections 7 and 9) |
| LC-14 | nit | Accepted | Section 7 reads the new agent's row from `actor`. Section 2.3 says `AgentView` gains neither field |
| LC-15 | nit | Accepted | Sections 4.3 and 7 name `TestNoHistoryNotes` as the gate. Spec comments state the blend's value and the rule they cite. The plan's own "the old look's numbers" is gone, and the anchor is 337d571 |
| LC-16 | nit | Accepted | Section 4.1 names Decide's `afterSent` and `queueNext`, with every testid. Sections 3 and 9 give `Avatar` its new sizes in place of `sm` and `lg`, keep `pending`, and move the app bar to the kit's `Avatar` |
| LC-17 | nit | Accepted | Section 8 corrects E1's `actor` row and C5's contrast line. S8 stays "in both themes", because a palette changes no size. Section 8 also corrects C5's "Decision cards" line, which R127 makes untrue, and adds a line on the keyboard switch |
