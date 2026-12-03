# Look step build plan

**Summary.** The look step builds the blend (R122, R125) across the whole app. That means warm's type, sizes, weights, radii, elevation and avatars, and the blend's page layouts. It also adds two palettes, Slate by default and Graphite by choice, each in light and dark. A person picks the palette on their account page, beside the theme. The choice is stored on their account, so it follows them to every browser, and `auth.session` returns it. The same page gains the switch that turns single-key shortcuts off (R121c). A decision's card shows its trade-offs whole, says where every link opens, and labels its evidence (R127).

The server change is small: two columns, two fields on the person's view and two on `me.update`. Most of the work is in the web:
- the tokens;
- two self-hosted fonts;
- the kit;
- every page, checked side by side against the blend's mock-ups in both palettes and both themes, by numbers and by a list of each page's parts.

Four builders: server; tokens, fonts and kit; pages; checks, fidelity and integration.

- **Status:** proposed on 2026-10-19 under the owner's authority (BAT-D6 as revised by R122 and R125; ticket BAT-15). **Revised on 2026-10-20** after two reviews: [consistency](look-step-review-consistency.md) (LC-01 to LC-17) and [the owner's eye and fidelity](look-step-review-owner.md) (LO-01 to LO-15). All 32 findings were checked against the code and accepted; each review's *Disposition* says where each landed. It is built after the rename lands on `phase-2-build` and before 2c. R122c puts it first because the owner chose a palette (R125).
- **Inputs:**
  - the [rulings of 2026-10-13](coordinator-rulings-2026-10-13.md): R110 and R121 to R127. R125 to R127 are on `phase-2-build` at 0441d9d, and reach this branch at the merge (section 10);
  - the blend, [`docs/design/blend/`](../design/blend/), read at 386db10 on `look-blend`: the README, the overview (`index.html`), `blend.css`, the palettes (`c.css` is Slate, `b.css` Graphite), every page and `critique.md`. Calm's pages, [`docs/design/calm/`](../design/calm/), show what the app follows today;
  - the design question beside the blend, [`decision-visuals.md`](../design/blend/decision-visuals.md) with `decision-visuals.html` and `decision-visuals-phone.html`, which R127 settles for this step;
  - the [polish results](ui-polish-results.md), for the side-by-side method, R108's contrast table and R121c's six items as they stand. The [2c plan](slice-2c-plan.md) and the [proposals step plan](proposals-step-plan.md), for their migration ranges and their form;
  - the code on `rename-step` at 337d571. The web was read at 5886651; since then, among the files this plan names, only the history-note scan and the UI guard cases' names changed:
    - the web: `web/src/theme.css`, `web/src/fonts/`, the kit (`web/src/ui`, `web/src/components`), the pages, the account page and `lib/shortcuts.ts`;
    - the server: `internal/api/identity.go`, `internal/identity`, `internal/store` with its migrations and release guard, `internal/httpapi/ui.go`, and the upgrade test;
    - the checks: `tools/namescan` (the tree, bundle and history-note scans), the CSP in `internal/httpapi/headers.go` and `web/scripts/check-bundle.mjs`;
    - goose v3.28.0, the version `go.mod` pins.
- **Nothing was run** but two scripts: section 11's contrast figures were computed from the palette files, and the weights in section 3 were counted from the CSS. Every other statement about code is read from source. Every statement about behaviour, bytes or time is **inferred, not run**.
- **The owner's feedback kept:** Decide's flow of going on to the next card after an answer ("I like the 'Next' part after answering a ticket, it really helps!"). R127 restates it. Every Next stays as built, in the blend's look, and gains the tests it lacks (section 4.1).

**What R127 settles for this step.** R127 records reversible defaults for the owner, so they are told, not asked:
- **In this step, the web only:** the context open with each option's explanation (#1, already drawn); a trade-off shown whole, never clamped (#4); every link saying where it opens (#6); evidence showing its kind, host and the end of its path, never the raw address (#9).
- **Not in this step:** the decision's `looks` and its Look first row (2c); pictures, the viewer and Compare (slice 4).
- **Unchanged:** nothing is answered from a picture or a link (R53, R64); no image from another server, so the CSP stays; Send stays the one primary action; Decide keeps its next-card flow.

## 1. Scope

| In this step | Left for later |
|---|---|
| The blend's type. Nunito Sans for everything but keys; JetBrains Mono for keys and ids. Both self-hosted with their licences (R122d, R124) | The Roboto comparison the owner asked for (R125). It is a mock-up switch, not the app |
| The blend's sizes, weights, radii, elevation, spacing and avatars, as `blend.css` sets them, with a type role for every text (section 3) | — |
| Slate and Graphite, light and dark, as generated token files with their shown names | The mixes D, F and G stay candidates. Section 2.1 says what adopting one costs |
| The palette on the account: data, API, the account page, first paint | Retiring a palette id |
| The single-key shortcuts switch on the account (R121c's R1-35): data, API, the account page, the shortcuts | R121c's F18 and R1-05(c), which the blend does not draw (section 4.1) |
| The layouts the blend draws: the app bar and its menus, the board and its states, the peek, the ticket, Decide (desktop and phone), a decision's page, Team and the account page (section 4.1) | — |
| R127's pieces for a decision's card and page: #4, #6 and #9, with #1 as drawn (ruling 9) | The Look first row (2c); pictures (slice 4) |
| Every other page and dialog, in the same kit, each to a written layout (section 4.3) | — |
| The product docs that the new sizes, the settings or R127 make untrue (section 8) | — |

## 2. Palettes and the setting

### 2.1 Tokens

| File | Holds |
|---|---|
| `web/src/theme.css` | Type, space, shape and size tokens. The derived tokens. The base styles. It imports the fonts and the palettes, and holds no colour of its own |
| `web/src/palettes/slate.css` | Slate's tokens: a dark block and a light block. As the default palette it also holds the fallback selectors. Generated |
| `web/src/palettes/graphite.css` | Graphite's tokens, in the same two blocks. Generated |
| `web/src/palettes/palettes.json` | The palettes the build ships: each id, the blend file it is made from, its shown name, its one line, and which is the default |
| `web/src/palettes/index.ts` | The ids, names, lines and default, generated from `palettes.json` for `look.ts` |
| `web/src/fonts/fonts.css` | The two families' `@font-face` rules |

R125 says "token sets in `web/src/theme.css`". One file per palette, imported by `theme.css`, keeps that intent and makes a swap touch one file (ruling 4).

**Selectors.**
- Each palette's blocks match `[data-palette='graphite'][data-theme='dark']` and `[data-palette='graphite'][data-theme='light']` (Slate's likewise). They match `<html>`, and also any element that carries both attributes. So a preview on the account page is a scoped palette (ruling 5).
- The default palette's blocks also match `:where(:root)` for dark and `:where(:root[data-theme='light'])` for light, at zero specificity. A page with no palette, or with one the build does not ship, draws Slate. Dark stays the theme's default (R125).
- The derived tokens are declared on `:root` and on every scope, as `blend.css` does, so a preview derives its own. They are the kit's `--accent-edge` and its three siblings, plus the blend's NEW `--on-accent-edge`, `--appbar-bg`, `--held-edge` and `--row-hover`.
- Both blocks of both files hold every token the overview lists under "Tokens a palette defines", except its "Theme previews" group. That includes the NEW ones: `--person-*`, `--agent-*`, `--ws-tile-*`, and `--elev-1` to `--elev-3`.
- **The four `--preview-*` tokens go** (ruling 5). The generator drops exactly these four by name. `theme.css`'s own four (`--preview-dark-bg` to `--preview-light-accent`) and the account page's two gradient swatches (`Me.module.css`'s `swatch_dark` and `swatch_light`) go with them, since scoped previews replace both.

**Generated, not copied by hand** (ruling 4). `web/scripts/palette-from-mock.mjs` reads `palettes.json`. For each palette it turns the named blend file into the app's: it keeps the unscoped light and dark blocks, rewrites their selectors, drops the scoped `.pal-*` copies and the four preview tokens, and writes `index.ts`. A Vitest test does four things:
- it regenerates each shipped palette from its blend file and compares;
- it checks that both blocks hold every token the overview lists, less the Theme previews;
- it checks that the default palette carries the fallback selectors;
- it checks that `palettes.json`'s ids equal the palette enum in `api/openapi.json`.

A change to a palette's values is made in the blend's file first, so the spec and the app never differ. The four previews are the one stated exception (ruling 5).

**Ids are opaque.** A stored id (`slate`, `graphite`) is never shown. The account page shows the name and line from `palettes.json`. So new values under a shipped id show their own name.

**A mix chosen later.** Every mix file defines the same tokens as Slate's (checked for this plan), so the script takes any of them.

| The change | What it takes |
|---|---|
| New values for a shipped id, such as a mix in Slate's place | Its `palettes.json` entry: the blend file, the name and the line. One run of the script. Nobody's stored choice moves |
| A palette under a new id, beside the shipped ones | Its `palettes.json` entry and one run; the id in the API's enum (one tag, OpenAPI regenerated), which the agreement test asks for; a row in the screens and contrast specs. No migration: the column takes any id (section 2.2) |
| Retiring an id, and moving the people who chose it | A rewrite of data, which needs its own ruling then |

### 2.2 The data

- **The columns,** on `actor`. People and agents share that table. Agents carry both columns unused, as they carry `theme`.
  - `palette TEXT NOT NULL DEFAULT 'slate'`;
  - `shortcuts BIGINT NOT NULL DEFAULT 1`: single-key shortcuts on (1) or off (0), stored as `operator` is.
- **No CHECK constraint,** as `theme` has none. The API validates, so a new palette needs no migration.
- **The migration:** `07500_actor_settings.sql`, two `ALTER TABLE … ADD COLUMN` statements on both engines. Each adds a column with a default, so it rewrites no data and writes no event (I1).
- **Why 07500** (ruling 1).
  - The look step is confirmed before 2c, and the owner's demo upgrades at each confirmation (O4, as the proposals step plan reads it). So this step's migration is released before 2c's.
  - `TestNoMigrationBelowReleased` refuses any unreleased number at or below the last released one.
  - goose refuses an older unapplied number on an upgraded database. `internal/store/migrate.go:40` builds the provider without `WithAllowOutofOrder`, and goose's default is to raise an error on a missing migration. `baton serve` opens the store with its migrations (`internal/app/app.go`), and `baton migrate` runs the same `Migrate`, so both would refuse the build, naming the missing numbers. After an 08200 release, the owner's server would not start on 2c's build.
  - So the number must sit above the rename's 07003 and below 2c's 08000. No plan claims a number in that range since R119 moved the proposals step to 08100. 07500 also stays clear of 07100, which the dated record uses for the rename's struck migration.
- **The release guard.** The rename's confirmation re-arms it, pinning 00001 to 07003 with `lastReleased` 7003. This step's contract finds those pinned and changes none. Its confirmation pins `07500_actor_settings.sql` and sets `lastReleased` to 7500. 2c's 08000 to 08007 sit above it. When B1 re-pins, it also corrects the guard's comment in `migrations/05_released_test.go`, which says goose "would skip" such a number: goose refuses it (R114a).
- **The code** (`internal/identity`):
  - `actorCols`, `actorRow` and `personView` gain `palette` and `shortcuts`;
  - `createActor` writes `'slate'` and `1` explicitly, as it writes `'dark'`;
  - `updateActor` writes them;
  - `person.updated`'s `changes` gains `palette` or `shortcuts` when either changes. No new event type.
- **`audit verify`.** No check it runs reads `theme`, so none will read `palette` or `shortcuts`. Identity's checks do read `actor` rows (`internal/identity/check.go`), for other columns.

### 2.3 The API

| Where | Change |
|---|---|
| `PersonView` | Gains `palette` (`slate` or `graphite`) and `shortcuts` (a boolean) beside `theme`. They reach `auth.session`, the sign-in replies (`SignedIn`), `person.get` and `person.list` rows. `AgentView` has no `theme` and gains neither |
| `MeUpdateBody` | Gains `palette`: optional, `lint:"identifier"`, with the same enum. Gains `shortcuts`: an optional boolean, as `operator` is on `person.update`. The Rules' message becomes "Name what changes: display_name, theme, palette or shortcuts." |
| Summaries | `auth.session`: "Read the signed-in person, their operator flag, memberships, theme, palette and shortcuts, and the CSRF token". `me.update`: "Change the caller's display name, theme, palette or shortcuts" |
| `api/openapi.json`, `web/src/api/schema.d.ts` | Regenerated |
| Access | Unchanged. `me.update` changes only the caller's own account, and `floor.json` does not change |

The budgets these fields touch are in section 6.

### 2.4 The account page

The design round draws the whole page as `docs/design/blend/account.html` before the spec is frozen (ruling 8, section 10). Its sections, in order:

- **Appearance,** first on the page. Its line uses the owner's own word, since R125 quotes them calling Slate and Graphite "themes": for example, "Theme and palette: the colours you see, in every browser." It holds two radio groups:
  - Theme: Dark (default), Light;
  - Palette: Slate (default), Graphite.
- **Keyboard.** One switch: "Single-key shortcuts", on by default, with one line: "Keys such as ? and c act at once. Turn them off if you use speech input or press keys by accident." Keys with ⌘ or Ctrl, and keys a focused control handles itself, always work (WCAG 2.1.4).
- **Display name, Password and Connections you answer for,** as built, in the blend's kit.

**The radio groups.**
- **Each option** is a labelled card with a small preview.
- **A preview** is a scoped miniature, drawn from that palette's own tokens in that theme: the page's ground, a card with a line of text, the accent fill and a workspace tile.
  - A theme option previews the palette shown, in that theme.
  - A palette option previews that palette, in the theme shown.
  - So choosing one updates the other group's previews.
- **Each palette** shows its name and line from `palettes.json`. Today those are the blend README's:
  - Slate: "cool blue-greys and a quiet indigo";
  - Graphite: "neutral greys and teal".

**Sending.** A choice applies at once. It sends `me.update` with only that field, then reads the session again. A refusal reads the account again, so the page shows, applies and remembers what is stored, and the next choice holds. Only when that read also fails does the page put back its last read and ask the person to reload.
- **One request at a time.** While one sends, the groups and the switch ignore a change and say so with `aria-disabled`. They stay focusable, so the keyboard's focus stays where it was. Today's radios are `disabled` while one sends, which drops the focus.
- **The toasts:** "Palette: Graphite. It follows you to every browser." and "Single-key shortcuts off. They stay off in every browser."

**Keys and targets.** Each group is a radio group, where the arrows move and choose. The switch is a check box drawn as a switch, with the role `switch`. Targets are 44 pixels on touch.

**The shortcuts.** `installShortcuts` reads the account's setting from the session. When it is off, no single-key shortcut acts. The shortcuts help says they are off, and names the account page as the place to turn them on.

### 2.5 Before first paint

Today `main.tsx` sets `data-theme` from this browser's last theme, before React renders. But a module script runs after parsing, and the stylesheet blocks rendering. When the bundle arrives after the CSS, the first frame can paint the default. The step closes that gap for a browser that remembers a look (ruling 3):

- **`web/public/boot.js`,** a classic same-origin script in `index.html`'s head.
  - It reads `baton.theme` and `baton.palette` from localStorage and sets `data-theme` and `data-palette` on `<html>` before anything paints.
  - It accepts a value only in the shape of an id, and does nothing when storage throws.
- **Why it is allowed:**
  - the CSP (`default-src 'self'`) allows a same-origin script;
  - `check-bundle.mjs` passes a script with `src` and no body;
  - the server serves a root file with `no-cache`, so each load revalidates it.

  Vite leaves a non-module script as it is. B2 confirms that its warning does not fail the build.
- **`index.html`** carries `data-theme="dark" data-palette="slate"`, for a browser with nothing stored.
- **`web/src/lib/look.ts`** replaces `lib/theme.ts`.
  - `applyLook` sets both attributes and remembers both, under the same keys `boot.js` reads. That is the one duplication, and both files name it.
  - `session.tsx` applies the account's look from `auth.session`, as it applies the theme today.
  - `main.tsx` no longer sets the theme.
- **What is left.** The account's look arrives with `auth.session`. Until it answers, the app shows its loading shell (`App` renders `ShellLoading`). So the loading shell paints in Slate dark in a browser with nothing stored, and in the last look this browser showed after the account changed elsewhere. Then the page renders in the account's look, which is remembered from then on. The owner's message says so (section 10, step 9). Stamping the look into `index.html` from the session cookie is the alternative (ruling 3).
- **Guards and proof.** The guard `ui_theme_cached` becomes `ui_look_cached`, and covers the remembering. `web/ui-guardcases.txt`'s case moves with it. p30 proves the head script on its own: it presets storage, aborts the module bundle's request, and finds both attributes set.

## 3. Type, fonts and shapes

**The values,** from `blend.css` (the overview's "Type, space and shape"):

| Token | The kit today | The blend |
|---|---|---|
| `--font` | Inter | Nunito Sans |
| `--mono` | the system's mono | JetBrains Mono |
| `--text-md`, `--line` (body) | 14 / 20 | 15 / 22 |
| `--text-lg` | 16 / 24 | 17 / 24 |
| `--text-xl` | 20 / 28 | 22 / 28 |
| `--text-2xl` | 22 | 28 / 34 |
| `--line-sm` (NEW) | — | 18, under 13-pixel meta |
| `--radius-xs`, `--radius-sm`, `--radius` | 4, 6, 8 | 6, 10, 12. The names stay, so every use grows |
| `--radius-lg`, `--radius-pill` (NEW) | — | 16, 999 |
| `--appbar-h` | 48 | 56 |
| `--control-h` | 32; 44 under 700 px | 36; 44 under 700 px or on touch |
| `--control-h-sm` (NEW) | — | 32; 44 under 700 px or on touch |
| `--column-w` | `clamp(220px, 17vw, 280px)` | `clamp(228px, 17vw, 288px)` |
| `--ticket-side` | 340 | 360 |
| `--peek-w` (NEW) | — | 480 |

**Type roles.** The weights move furthest: the app's CSS sets 500 or 600 for 111 of its 126 weights, and `blend.css` sets 650 to 850 for 92 of its 104. So every text in the app takes one of these roles, from `blend.css` (and `team.html` for the table head). A fixer never picks a weight of its own.

| Role | Size / line | Weight | In `blend.css` |
|---|---|---|---|
| Body, a table's cell, an entry's text | 15 / 22 | 400 | `html, body`; `.ebody` |
| A page's title | 22 / 28 | 800 | `h1` |
| A section's title; a card's question on Decide | 17 / 24 | 750 | `h2` |
| A panel's head | 15 / 22 | 800 | `.panel-head h2` |
| A sub-heading | 15 / 22 | 700 | `h3` |
| A ticket's title | 28 / 34; 22 / 28 on a phone | 850 | `.t-title` |
| A decision's question on its page | 19 / 26 | 850 | `.dq` |
| A dialog's or a sheet's title | 19 / 26 | 850 | `.dialog-head h2` |
| A board card's title | 15 / 21 | 700 | the card's title |
| A column's name | 14 / 20 | 850 | `.col-name` |
| An option's label | 15 / 22 | 800 | `.olabel` |
| An option's explanation; a quote | 14 / 20 | 400 | `.obody .owhy`; `.quote` |
| A button | 14 | 700 | `.btn` |
| A small button | 13 | 700 | `.btn.sm` |
| A link button (Show more) | as its text | 750 | `.link-btn` |
| A field's label | 13 | 700 | `.field > .lbl` |
| A field's hint; meta lines | 13 / 18 | 400 | `.field > .hint`; `.dec-meta` |
| A field's text | 15; 16 on a phone | 400 | `.input` |
| A tab | 14 | 700 | `.tab` |
| A chip | 14 | 650 | `.chip` |
| A nav item; the account button | 14 | 700 | `.nav a`; `.me` |
| A menu item | 14 | 650 | `.menu-item` |
| A table's head | 13 | 750 | `team.html`'s `.headrow` |
| An eyebrow | 13 / 18 | 750 | `.eyebrow` |
| An entry's kind | 13 | 800 | `.ehead .etype` |
| A time | 13 | 600, faint | `.ehead time` |
| A badge, a tag, a label | 12 | 700 | `.badge`, `.tag`, `.lab` |
| A count | 12 | 800 | `.count` |
| A key (mono) | 12 | 500 | `.key` |
| An option's key mark (mono) | 12 / 16 | 600 | `.mark` |
| A keyboard key | 11 | 400 | `kbd` |

**Rendered markdown** (descriptions, entries, a decision's context) maps to the same roles: a heading of level 1 or 2 is a section's title; a deeper one is a sub-heading; a paragraph and a list are body; a quote is a quote; inline code and a code block are mono at 0.88 em on `--surface-2`; a table's head and cells are a table's. The design round draws one rendered sample (section 10), and a description holding every element is captured (section 4.2). Calm's markdown weights in `Markdown.module.css` go.

Text is in sentence case throughout.

**Targets.** Every rule that sets a target's size uses the blend's query, `(max-width: 699px), (pointer: coarse)`, as R121c and the blend have it. Today the kit has three other forms: `(pointer: coarse)` on the board and the timeline, `(hover: none) and (pointer: coarse)` in the app bar, and `(max-width: 699px), (hover: none) and (pointer: coarse)` on the key hints. A rule about hover keeps `(hover: none)`, such as hiding the key hints and the shortcuts help. A rule about layout stays on width alone.

**The fonts** (ruling 7):
- **Nunito Sans:** the variable font, upright and italic, in the Latin and Latin Extended subset. It keeps the weight axis (the blend uses 400 to 850) and the optical-size axis (`font-optical-sizing: auto`), with its other axes pinned at their defaults.
- **JetBrains Mono:** the variable font, upright only, in the same subset, with the weight axis only.
- **Their source:** each project's official release files, subset with fonttools. The commands are recorded in `fonts.css`'s header, as `inter.css` records its source today. Nothing comes from the Google Fonts service: Baton fetches nothing from another origin.
- **Their files:**
  - `web/src/fonts/nunito-sans/`: two woff2 files and `OFL.txt`;
  - `web/src/fonts/jetbrains-mono/`: one woff2 file and `OFL.txt`.

  Each `OFL.txt` is the project's licence, word for word (R124). B2 reads both upstream licences at the contract. If either gives an email address, the contract stops and the coordinator rules: the licence stays word for word, and the committed-file rule forbids email addresses, so a builder edits neither.
- **The scans.**
  - `ThirdPartyTexts` in `tools/namescan/tree.go` names both licence files by exact path. `TestInScope` pins each as passed over, and pins a sibling of each as read (`web/src/fonts/fonts.css` and `web/src/fonts/nunito-sans/OFL.md`), so the pass-over stays by exact path, as Inter's pins show today (R124).
  - The tree scan reads the new woff2 files in `web/src/fonts`, and the bundle scan reads them in `web/dist` (`TestBundleSeeded` plants a word in a woff2 file). Both run over them at the contract. On a match, B2 re-subsets the files; nothing is passed over.
- **Serving.** Go's own MIME table has no `.woff2`, so today the type comes from the host's `mime.types`. B1 registers `.woff2` as `font/woff2` beside `serveUI`, with a row in `ui_test.go`.
- **Loading.** Both families use `font-display: swap`, and `index.html` preloads the upright files with `crossorigin`, which a font preload needs even from its own origin (a few lines in `vite.config.ts` add the hashed names at build). The italic downloads only when something is set in italics.
- **Inter goes** (ruling 6). That removes its two woff2 files, `inter.css`, its `OFL.txt`, its `ThirdPartyTexts` entry and its `TestInScope` pins, along with the `cv05` and `cv08` settings in the base styles.

**Elevation.**
- `--elev-1`: a card, or a button at rest.
- `--elev-2`: a card under the pointer, or a menu.
- `--elev-3`: a dialog, or the ticket panel.
- `--shadow-up`: the sticky Send bar.

The kit's `--shadow-sm` and `--shadow` keep their names, with the values the palettes give them.

**Avatars.** The kit's `Avatar` draws:
- a person as a circle in `--person-bg` and `--person-fg`;
- an agent as a squircle (a rounded square at the blend's radius for its size) in the `--agent-*` tokens, with the bot badge;
- someone asking to join as a dashed outline, through the `pending` prop it already has.

Its sizes become 20, 24, 28, 32 and 40 pixels, in place of `sm` and `lg`. The app bar's account button moves to the kit's `Avatar`, where today it draws its own. A word still says "Agent" wherever a handle stands alone (appendix C5).

## 4. Pages

### 4.1 The pages the blend draws

Each row lists what the blend sets beyond the tokens and the kit. The overview's "Warm or calm, page by page" and "Where the blend differs from the app" are the first source. The before inventory (section 5) adds each difference it finds to the page's work list.

| Page | Mock-up | What changes |
|---|---|---|
| App bar | every page | <ul><li>56 px tall, with the brand's square and the account's avatar.</li><li>Words-only nav: Decide, Board, Team, Config, a rule, then Grants and Server admin.</li><li>The unboxed switcher with the workspace tile.</li><li>Below 1,100 px the nav folds behind Menu, beside Decide, which is filled only on its own page.</li><li>A see-through ground (`--appbar-bg`) with a blur.</li><li>One filled count on the screen: Decide's. No theme toggle (R121b).</li></ul> |
| The app bar's menus | `account.html` and the overview's Components, drawn by the design round | The account menu open (Your account, Personal tokens, Sign out); Menu open below 1,100 px and on a phone; the switcher's list open |
| Board | `board.html` | <ul><li>Columns as rounded wells at the new width, in one row that scrolls sideways with fading edges.</li><li>A full column's badge, and the approvals waiting there, each on a line under the head, so the state's name stays whole.</li><li>Labels with a small square.</li><li>Each assignee's face beside their handle.</li><li>"+", "…" and "+ New ticket" as built.</li></ul> |
| The board's states | `board-states.html` | Filter open with two filters on; the narrowed toolbar; updates waiting; lanes by assignee; a column over its limit; hidden cards; a ten-character key; a 40-character handle |
| The peek | `board-peek.html` | 480 px wide, on `--elev-3`. Content and order as built (F2): Latest activity as rows, then the link to every entry, then the composer |
| Ticket | `ticket.html` | <ul><li>The title at 28 / 34, in at most two lines.</li><li>The facts in groups, with hairlines between groups.</li><li>The approval call under the title.</li><li>The summary in the caps `25-summary-first` checks, with Show more.</li><li>The timeline on a rail, with "…" on every entry.</li><li>Decisions, At a glance and Details in a 360-pixel side column.</li><li>A container query narrows the page inside the peek.</li></ul> |
| Decide, desktop | `decide.html` | Tabs on a soft track, each with its line; Live; the search and its filters; Answer in a batch; the queue as rows with what waiting costs |
| A decision's page | `decision.html` | <ul><li>Change kind and Withdraw.</li><li>The card with a choice made.</li><li>The context open and an explanation under each option (R99; R127's #1).</li><li>The Send bar with its progress rule.</li><li>The facts.</li><li>The sent card with its Next, drawn by the design round.</li></ul> |
| A decision's card, R127's pieces | `decision-visuals.html` view 4, "The edges the look step tests", and the edges screen of `decision-visuals-phone.html`. Only the pieces tagged "Look step" are this step's spec; those tagged 2c or slice 4 are not | <ul><li>A trade-off shown whole, at every width (#4): `.tradeOff`'s two-line clamp goes.</li><li>Every link in the context and the evidence shows the host parsed from its address, then where it opens (#6): "only on the computer that runs it" for loopback, "only on its local network" for a private range, the host alone otherwise. Its name says it opens in a new tab.</li><li>Evidence shows its kind, the host and the end of its path in mono (#9): "Branch · git.example.com › …/gift-card-layouts ↗".</li><li>Option keys of 1 to 8 characters, labels at one x.</li><li>No link sits inside an option's click area.</li></ul> |
| Decide on a phone | `decision-phone.html` | Its five screens: Answer with a choice sending; Ratify; Approve with its ticks; an empty tab naming where the work is; Decided. The sent card with its Next, drawn by the design round |
| Team | `team.html` | <ul><li>Waiting for you as one panel.</li><li>Review and approve as a default button, so Invite a person is the page's one primary.</li><li>The toolbar and the table.</li><li>Compact connection cards, with Details.</li></ul> |
| The account page | `account.html`, drawn by the design round | Section 2.4: Appearance, Keyboard, Display name, Password, Connections you answer for; the sending state; each preview in each palette |
| Components and empty states | `index.html` | <ul><li>Buttons, badges, chips, tabs and counts. A count inside a page is tinted, never filled.</li><li>Check boxes drawn in the palette.</li><li>Popovers, menus, and dialogs, which rise from the foot on a phone.</li><li>The Send bar's three states and the timeline's other items.</li><li>Each empty state's words.</li><li>Rendered markdown, drawn by the design round.</li></ul> |

**Kept as built, in the blend's look.**

**Decide's Next** (the owner's feedback; R127). There are two kinds, and the spec draws each:
- **After a send, the step on.** A filled primary, and the view's one primary once the card is sent:
  - Decide's card: `afterSent` (testid `next-decision`), "Next: PA-D7 · …" through `NextStep`, or a primary button naming another tab, or "Nothing else waits on you" (`queue-done`);
  - a decision's page: `NextStep`, or the way back to Decide (`back-to-decide`);
  - `/approve/:id` and `/p/:key`: `ApproveNext` (`approve-next`, `approve-next-link`, `approve-back`).

  The design round draws this state on `decision.html` and `decision-phone.html` before the spec is frozen.
- **Before a send, the quiet row.** Decide's `queueNext` (testid `queue-next`) names another tab's first card. It takes the blend's `.queue-next`, dashed and muted, as `decision-phone.html` draws it ("Next: 1 to answer, PA-D7").

The specs that check them today (`p05-send-now`, `p28-calm-decide`) keep checking them. Approve's Next gains its first check (section 7). The after-send states are captured in all four looks on a decision's page, phone Decide and `/approve/:id`.

**The rulings each page was built to:**
- R53 and R64: nothing is approved from a row, a picture or a link;
- R91: Send now;
- R92: one primary action per view;
- R99: the context open;
- R104: the Decided tab;
- R107: which tab opens;
- R121b, as built;
- R121c, item by item (the polish results' table): F29 is built where the fidelity round met it, and this step's target rule finishes it. The blend itself draws two mouse targets under 32 px: `.more` (Show more) at 22 and `.link-btn` at 24. There R121c wins on the target, as a ruling wins on an action (R121a): the fixer gives each a 32-pixel hit area and keeps the drawn text, and the coordinator corrects the two rules in the design round. R1-50 and S8 are built; R1-35 is built in this step (section 2.4). F18 (sticky column heads) and R1-05(c) (focus to the heading on load) stay not built: the blend's board does not draw sticky heads, and polish's reasons stand (`p26`'s restored place, `04-drag`, `16-big-board`).

### 4.2 States the mock-ups never show

A state the mock-ups never draw follows, in this order: the type roles (section 3), the overview's Components and Empty states, and the written layout of its page (section 4.3) or the drawn page it belongs to. Calm's README says the same of calm's pages: data the pages invent, and states they never show, are not part of the spec.

These states are captured in all four looks:
- a description holding every markdown element: two heading levels, a paragraph, a list, inline code, a code block, a quote, a table and a link with its host;
- the after-send states (section 4.1);
- each page's loading and error states.

### 4.3 Every other page

These have no mock-up. Each takes the frame the blend's pages draw, uses only kit components and tokens, and holds no literal colour.

**Written layouts.** At the contract, B4 writes one short paragraph for each page and dialog below. It names the blend page or component whose frame the page takes, and lists its regions in order. The coordinator accepts the paragraphs with the contract. Each page is captured in all four looks at both sizes, and a critic reads each capture against its paragraph. The defaults:

| Page | Route | Takes its frame from |
|---|---|---|
| Setup, sign in, an invitation, a password reset | `/setup`, `/login`, `/invite`, `/reset` | A dialog's panel, centred: the title, the overview's Fields, one primary |
| Home (the workspace list) | `/` | Team's panel and rows, with the workspace tile |
| New ticket | `/w/:ws/new` | A page title row, then the overview's Fields and the composer's form |
| Raise a decision | `/w/:ws/decide/new` | The same, with each option as a row of fields |
| Approve | `/approve` | Decide's Approve tab rows (`decide.html`) |
| A request's card | `/approve/:id` | `decision.html`'s card, facts and Send bar |
| A proposal | `/p/:key` | `decision.html`'s card, facts and Send bar, with the diff as a panel |
| Workspace config | `/w/:ws/admin/config` | Team's panels, with the overview's Fields |
| Grants, tokens, server admin | `/w/:ws/admin/grants`, `/me/tokens`, `/admin` | Team's toolbar and table |
| Not found | any other path | The overview's Empty states |

The same applies to the dialogs and overlays:
- the shortcuts help;
- Move and its missing-fields dialog;
- the permission confirmation;
- the member dialogs and Assign;
- the decision dialogs: Change, Other, Delegate and Override;
- the board's "…" menu and an entry's "…" menu;
- toasts, the summary editor and the markdown editor;
- the loading and error states.

The account menu, the folded nav and the switcher's list are drawn (section 4.1).

**Literal values.** The kit's and pages' CSS modules hold 22 literal font sizes, 40 literal line heights, 21 literal radii and 126 literal weights (counted on `rename-step`). Each is checked against the blend:
- a literal that encodes the type scale or a shape becomes a token;
- every weight maps to a type role (section 3);
- one the blend sets per component takes the blend's value.

**No literal colour.** A Vitest test reads every CSS module and `theme.css` and fails on a colour literal outside `web/src/palettes/`. It allows `transparent`, `currentColor`, and `black` inside a mask, as `blend.css` states. The one left today, the primary button's key hint edge (`rgb(255 255 255 / 0.4)` in `Button.module.css`), takes `--on-accent-edge`.

**Comments (R114).** 222 lines in 100 web files name calm.
- A comment that gives calm a look value is rewritten to the blend's value, with the rule it cites. It never says what it replaced.
- A comment that cites a structure cites the blend's page that draws it.
- `TestNoHistoryNotes` is the gate: it fails on a note of what a look or a name used to be, in every file the tree scan reads.
- Spec file names stay (ruling 11).

## 5. Fidelity

The method is the polish batch's fidelity round (R121d), now in two palettes, and checked by script as well as by eye (ruling 14).

**The spec** is the blend's pages as committed at the merge that starts the step (section 10). That includes the design round's drawings: `account.html`, the app bar's menus, the sent states and the rendered markdown. A later edit to them reaches the step only through the coordinator.

**The worlds.** Each page's data is built through the API to look like its mock-up:
- Project A with the Basic workflow's eight states;
- the tickets, labels, assignees and decisions the pages draw, with a decision whose context and evidence hold links of each host kind;
- held cards and an approval waiting on the viewer;
- Team's requests and connections.

The polish round's world builders are kept outside the repository, in the coordinator's fidelity directory. They are extended there.

**Fonts at capture.** Every blend page loads its fonts from Google Fonts. So the capture routes those requests to the step's own woff2 files, with the same axes, and both sides use the same files. Before any capture on either side, the script waits for `document.fonts.ready` and requires `document.fonts.check('15px "Nunito Sans"')` and `document.fonts.check('12px "JetBrains Mono"')`. Both results are recorded in the anchor table. A computed `font-family` cannot show this, since it gives the declared list whether the font rendered or not.

**The captures.**
- Each page, and each state it draws, at 1280 × 800 and 390 × 844, in Slate and Graphite, light and dark: eight captures per state.
- The pages section 4.1 lists, also at 1440 × 900 in Slate, light and dark, the size the blend's pages are drawn for first.
- Each mock-up is captured by the same Playwright at the same size, through its link: `?p=c` for Slate or `?p=b` for Graphite, with `&t=light` or `&t=dark`.
- **Phone mock-ups.** `decision-phone.html` and `decision-visuals-phone.html` draw each phone as a 390 × 844 frame (`.screen`) inside a desktop page. Each frame is captured as an element screenshot at a desktop viewport, and the anchor script reads inside it. The app is captured at a 390 viewport. The board, ticket and Team pages work at 390 in the blend, so they are captured at a 390 viewport on both sides.
- Captures stay outside the repository, by page.

**The structure inventory,** by script. For each page and state, Playwright's aria snapshot lists the visible landmarks, headings, buttons, links, tabs and fields in reading order, each with its role and name, from the mock-up and from the app. The two lists are diffed. Each difference is fixed, or listed as a departure with its reason. Data the mock-ups invent is masked by a per-page list of names to ignore, kept with the worlds. The mock-ups' own Mock-up control is always ignored.

**The anchors.** Each page has a named list of parts, found by selector in both the mock-up and the app: the app bar and its nav, the switcher, the title row, the toolbar, a column head, a card, a tab, a field, a button, a panel's head, the summary, a timeline entry, an option, the Send bar, the side column. For each part, a script prints:
- its width, height and padding, and its offset inside its parent anchor;
- its computed type: family, size, weight and line height;
- its radius, border and shadow;
- its computed colours, each matched to the token with that value in that palette and theme.

Offsets are read inside the parent anchor, not on the page, so one early difference does not move every later anchor. The list stays the same in every round, so a fix is checked against numbers, not only by eye.

**One primary, by script.** In every capture of every page, dialog and state, in all four looks, the script counts the visible `[data-variant='primary']` controls and the filled counts in the topmost view (an open dialog, else the page). More than one of either fails. The app bar's Decide count is the one filled count.

**The before inventory.** At the contract, B4 runs the structure inventory and the anchor script on the rename's confirmed build, against every page section 4.1 lists, in Slate, both themes, at 1280 and 390. Each difference becomes a line in that page's work list in the results. Each fixer closes its list. The confirmation checks that every line is closed or listed as a departure.

**Who compares:**
- each fixer, as its acceptance test (R121d);
- each review round, independently;
- the fresh confirmation, with its own captures.

**What counts as a divergence:**

| Kind | For example | Checked by |
|---|---|---|
| Content and controls (R121a) | A control missing, extra or elsewhere; another order or grouping; another primary action | The structure inventory; the primaries count |
| Type | Another family, size, weight or line height for a named part, or a text outside its role | The anchors |
| Shape and depth | Another radius, border or elevation level | The anchors |
| Colour role | A part painted from another token than the mock-up's, in either palette. A role error can show in only one palette, which is why both are captured | The anchors |
| Geometry | An anchor's size, padding or offset inside its parent more than 4 px from the mock-up's at the same data and size, or a line more or fewer for the same text | The anchors |
| Targets | Under 44 px on touch, or under 32 px with a mouse (R121c) | The polish specs; the anchors |

**What does not count:**
- data the mock-ups invent, and states they never show (section 4.2);
- a workflow's own number of states, and their names;
- how glyphs rasterise in a static page and in the app;
- the action, where a ruling guarding a decision or the human-only floor sets it (R121a). The ruling wins on the action, and the mock-up on the layout;
- a target the app makes larger than the mock-up draws it, to meet R121c's sizes (section 4.1);
- a departure that the results list with its reason and the coordinator accepts, as the polish round's "What differs, and why it stays" did. Every accepted departure is listed in the owner's message (section 10, step 9).

Each divergence found is fixed, or recorded as kept with its reason. The results hold one table per page.

## 6. Budgets

| What | Budget | Measured by |
|---|---|---|
| The top screen (appendix C4) | The caps `25-summary-first` checks stay: title 2 lines, goal 2, status 3, next step 2, the description 6, flags 1. C4's Summary row is corrected to say the description's 6 lines (section 8). At write limits at 1280 × 800, both columns end within 800 px, with and without the approval call. The blend's mock-up ends the summary at 690 px (780 with the approval call) and the side column at 528 | `25-summary-first` and `36-decision-ticket`, by B4 at the contract and in every full run |
| A `person.list` row | 360 bytes. The display name is cut by about 40 more bytes (`"palette":"graphite","shortcuts":false`) | `internal/identity/size_test.go` |
| `SignedIn` | 1 KB. Its memberships may list one fewer before it says `memberships_count` | `size_test.go` |
| Fonts | The upright files of both families together at most 250 KB, measured at the contract. For comparison, Inter's upright is 99.7 KB today | `check-bundle.mjs` prints each font file's size and fails over the budget |
| Speed (C5) | The ticket view usable within 1 s at 2,000 entries; a board of 500 cards within 1.5 s | `25-summary-first` and `16-big-board`, as today |
| A phone | No sideways scroll at 390 px; targets of 44 px | `06-phone`, `30-ticket-phone`, `20-review` and the polish specs |

## 7. Tests

Every database test runs on both engines and fails with its guard off.

**Go:**

| Area | Test · guard |
|---|---|
| The fields | `TestMeUpdateSettings` · `me_update_palette`, `me_update_shortcuts`. It covers: each field alone, and with theme; an unknown palette refused as a validation problem; the version rising; `person.updated` carrying `changes.palette` and `changes.shortcuts`; `auth.session` returning both; a new person reading `slate` and shortcuts on; a new agent's row in `actor` holding `'slate'` and `1` (an agent's view carries neither) |
| Sizes | `TestGoldenSizes` in `internal/identity`, extended: a `person.list` row and `SignedIn` at write limits with `palette: graphite` and `shortcuts: false` |
| Upgrade | `TestUpgradeFromFollowupWorld`, on the rename's converted fixture. `followupWorld` gains `next: []int64{7500}`, "the migration the look step plan names". The test checks that 07500 is pending and applies with no event, every actor reads `slate` with shortcuts on, the chains verify, and `me.update` then sets both. Its doc comment says so, in place of "Nothing is pending" |
| Pins | At the confirmation, `TestNoMigrationBelowReleased` and the file pins with 07500 (section 2.2); the guard's comment corrected |
| Serving | `ui_test.go`: a `.woff2` file served as `font/woff2`, under `assets/` as immutable |
| Tree scan | `TestInScope` with the two licence paths passed over and a sibling of each read; Inter's pins removed. The tree and bundle scans read the new woff2 files at the contract |
| History notes | `TestNoHistoryNotes`, unchanged, over every file the step writes |

**Vitest:**
- `look.ts` · `ui_look_cached`: it remembers and applies both attributes; an unknown value falls back; storage that throws.
- `boot.js`, evaluated against a stub document and storage: a valid value, none, a malformed one, and storage that throws.
- The palettes: each regenerated from its blend file matches; both blocks hold every token less the Theme previews; the default carries the fallback selectors; `palettes.json`'s ids equal the API's enum.
- No literal colour (section 4.3).
- The account page: both groups; each preview's attributes; the switch; one request at a time, with the focus kept; a refusal reads the account again.
- The shortcuts · `ui_shortcuts_off`: with the setting off, no single-key action runs, and a key with ⌘ or Ctrl still does.
- Where a link opens · `ui_link_where`: loopback (`127.x`, `::1`, `localhost`), each private range (`10.x`, `172.16–31.x`, `192.168.x`, `fc00::/7`), any other host; an address with user information shows the host after it; evidence's kind, host and path end.
- The kit units touched: `Avatar`'s sizes and its pending face, the count's tones, the drawn check box.
- Fixtures that build a `PersonView`, such as `team.test.ts`'s, gain `palette` and `shortcuts`.

**Playwright** (ruling 10):
- **`p30-palette`.** It covers:
  - choosing Graphite and back to Slate;
  - a reload, and another browser signed in as the same person;
  - a refused change: the page reads the account again and shows what is stored;
  - the keyboard: an arrow pressed twice in a row chooses twice, and the focus stays in the group;
  - the first-paint check: storage preset, the module bundle's request aborted, both attributes set.
- **`p31-look`.** It runs against `baton serve`'s own UI, not the test proxy. It checks that:
  - the fonts are served from the origin as `font/woff2`, cached as immutable;
  - body text computes to Nunito Sans at 15 / 22, and a key to JetBrains Mono, with `document.fonts.check` true for both;
  - the app bar is 56 px tall;
  - controls are 36 px with a mouse and 44 px on touch;
  - no request leaves the origin.
- **`p32` to `p39`,** numbered at the contract. They hold:
  - **R127's pieces:** a trade-off at its write limit shown whole at 390 and 1280; each host kind's phrase on a context link and on evidence; a link whose text names one host and whose address goes to another shows the address's host; evidence as kind, host and path end; each link's name says it opens in a new tab; clicking a link chooses no option;
  - **Approve's Next:** approve a request on `/approve/:id`, follow `approve-next-link` to the next item, and find `approve-back` when nothing is left;
  - **the shortcuts switch:** turned off, `c` and `?` do nothing; on again, they act; it follows the person to another browser;
  - **the page fixers' structure checks,** such as the line under a column's head, Team's one primary and the app bar's fold.

The short phone phrases ("local only", "local network") belong to 2c's Look first row, so no case here checks them.

**Changed specs.** A spec changes only where it reads a number the blend changes. No cap, target or timing is loosened, and the results list each change with its reason. A spec's comment states the blend's value and the rule it cites.
- `13-theme` keeps its reload checks, and gains the palette attribute's default.
- `15-contrast` runs in all four looks, and adds Team, the account page and a form page.
- `zz-screens` runs each screens test in all four looks, and adds the account page and the section 4.3 pages it lacks.
- `25-summary-first` and `36-decision-ticket` divide by the blend's line heights (the title's is 34, where it is 30 today). The caps do not change.
- The specs that read the pixel sizes of controls, rows or the app bar.
- The page specs the fixers change, such as `p27-calm-board` (the line under a head) and `p18-team` (one primary).
- The three theme helpers become one `setLook`, for theme and palette, in `e2e/support/ticket.ts`: its `setTheme`, the copies in `15-contrast` and `23-selects`, and `p29-board-sideways`'s `themeFirst`.

**The screens pass** grows from two looks to four, on three projects. It took 1.4 minutes with two themes, so expect about twice that.

## 8. Product docs (R114)

B1 writes these, as if they were always so:
- **The API reference, appendix C5,** "Themes": stored per account, dark (the default) or light, in Slate (the default) or Graphite. Its contrast check runs "in both palettes and both themes".
- **Appendix C5, "Decision cards":** the context and each option's explanation show open; a trade-off shows whole; every link says where it opens; evidence shows its kind, host and the end of its path. Today the line puts explanations and context behind "details".
- **Appendix C5, keyboard:** single-key shortcuts are on by default, and the account page turns them off.
- **Appendix C4,** "The arithmetic at 1280×800". It is rewritten from B4's measurement: the 56-pixel bar, 15-pixel text on 22-pixel lines, and the layout as built, with the summary at the left and Decisions, At a glance and Details in the side column, each named as the arithmetic counts it. The Summary row is corrected to "Goal 2 lines, status 3, next step 2, the description 6", with its total, as the app clamps it since the owner's report F3. No other cap changes.
- **Appendix E1,** the `actor` row: "for people, `theme`, `palette` and `shortcuts`".
- **Acceptance S8** stays "in both themes": a palette changes no size, so one palette measures the top screen.
- **The design's UI line** names the palettes beside the themes.
- **The README's Licence section** gains one line: the web UI bundles Nunito Sans and JetBrains Mono under the SIL Open Font License 1.1, and their licences sit beside the font files. Baton itself stays Apache-2.0.
- **The README's upgrading section** names the migrations `migrate --plan` lists by step, so it gains 07500, the account's palette and shortcuts. Its upgrade tests line names the fixture the upgrade test uses (section 7).

## 9. Work packages

| Builder | Owns | Delivers |
|---|---|---|
| **B1 Server** | <ul><li>`internal/api` (`identity.go`, `register.go`) and `internal/identity`</li><li>`internal/store/migrations`: 07500, the pins and the guard's comment</li><li>`internal/apitest/upgrade_test.go`</li><li>`internal/httpapi/ui.go` and `ui_test.go`: the woff2 type</li><li>`api/openapi.json` and `web/src/api/schema.d.ts`</li><li>`tools/namescan`'s `ThirdPartyTexts` and `TestInScope`</li><li>`docs/phase-1/api-reference.md`, `design.md` and `README.md`</li></ul> | **First, with B2, a compiling contract commit.** Then sections 2.2 and 2.3 with their Go tests, the upgrade test, the woff2 type, and section 8's docs |
| **B2 Tokens, fonts and kit** | <ul><li>`web/src/theme.css`, `web/src/palettes/` and `web/src/fonts/`</li><li>`web/public/boot.js`, `web/index.html` and `web/vite.config.ts`</li><li>`web/scripts/`: the palette script and the bundle check's font budget</li><li>`web/src/lib/look.ts`, `lib/shortcuts.ts`, `session.tsx` and `main.tsx`</li><li>`web/src/ui/` and `web/src/components/`, including the app bar and its menus, the page frame, the switcher and the shortcuts help</li><li>`web/src/pages/Me.*`</li><li>`web/ui-guardcases.txt`, and Vitest fixtures that build a `PersonView`</li><li>the no-literal-colour test</li></ul> | **At the contract:** the tokens, both palettes and `palettes.json`, the fonts and licences (read upstream), the scans over the woff2 files, `boot.js`, `look.ts`'s signatures and the kit's new props as signatures. **Then:** the kit, the app bar and page frame, the account page, the shortcuts switch and their Vitest |
| **B3 Pages,** one fixer at a time | <ul><li>`web/src/pages/` except `Me.*`, and the specs that read those pages</li><li>for the Decide fixer, `web/src/lib/markdown.ts` and a new `web/src/lib/where.ts` (where a link opens)</li></ul> | In order: <ol><li>the board, its states and the peek;</li><li>the ticket;</li><li>Decide and a decision's page, on a desktop and a phone, with R127's pieces;</li><li>Team;</li><li>section 4.3's pages.</li></ol> Each fixer closes its page's work list from the before inventory. Its acceptance test is its own side-by-side capture, structure inventory, anchor table and primaries count, in all four looks at both sizes |
| **B4 Checks, fidelity and integration** | <ul><li>`13`, `14`, `15`, `23`, `25`, `36`, `p29`, `zz-screens`, `p30` to `p39`</li><li>`web/e2e/support/`</li><li>the fidelity worlds, captures, font routing, structure inventory, anchor and primaries scripts, kept outside the repository</li><li>section 4.3's written layouts</li><li>`scripts/check-all.sh`, if a step changes</li><li>the results doc</li></ul> | **At the contract:** C4 measured with the new tokens on a ticket at write limits; the font files' sizes; the glyph check (ruling 6); the before inventory; the written layouts. **Then:** the four-look runs, the spec sweep with R90's triage, one `check-all`, the rehearsal of the owner's upgrade, and the results |

**Fixed interfaces** (in the contract; changed only through the coordinator):

```go
// api: the person's view and me.update's body gain the palette and the shortcuts switch.
type PersonView struct { /* … */ Theme string `json:"theme" enum:"dark,light"`; Palette string `json:"palette" enum:"slate,graphite"`; Shortcuts bool `json:"shortcuts"` /* … */ }
type MeUpdateBody struct { /* … */ Palette string `json:"palette,omitempty" lint:"identifier" enum:"slate,graphite"`; Shortcuts *bool `json:"shortcuts,omitempty"` }
```

```ts
// web/src/lib/look.ts. Storage keys shared with web/public/boot.js: 'baton.theme', 'baton.palette'.
// palettes, defaultPalette and Palette come from web/src/palettes/index.ts, generated from palettes.json.
export type Theme = 'dark' | 'light'
export { palettes, defaultPalette, type Palette } from '../palettes' // palettes: Record<Palette, { name: string; line: string }>
export function applyLook(look: { theme?: string; palette?: string }): void // sets both attributes, remembers both
export function rememberedLook(): { theme: Theme; palette: Palette }
```

**The kit's new props,** as signatures in the contract:
- `Avatar`: sizes 20, 24, 28, 32 and 40 in place of `sm` and `lg`; `pending` as it is;
- the count: a tone, filled only for the app bar's Decide;
- a drawn check box on the native input, and a switch drawn from it;
- `Button`: the small size at 32 px, and 36 px by default (44 px on touch).

Token names are fixed at the contract too. A page fixer never adds a colour, which the no-literal-colour test enforces.

## 10. The order of work

One heavy pipeline runs at a time on this Mac (R111b), and none runs during the other session's timing windows. Light work and blocking watchers may.

1. **This plan** is reviewed adversarially, revised, advisor checked and ruled. These are documents only, so this may run while the rename finishes.
2. **The design round** on `look-blend`, also documents only, before the merge (ruling 15). It draws:
   - `account.html`: the whole page (section 2.4), with the app bar's account menu open, the sending state, and each preview in each palette;
   - Menu open below 1,100 px and on a phone, and the switcher's list open, in the overview's Components;
   - the sent card with its Next, on `decision.html` and on `decision-phone.html`'s first screen;
   - one rendered markdown sample in the overview's Components: two heading levels, a paragraph, a list, inline code, a code block, a quote, a table and a link with its host (#6).

   One critic reads them through the owner's request, low stress, completeness against the app's real controls, and whether the owner's word "themes" finds the setting. The coordinator accepts them, corrects the overview's "Theme previews" row and its "beside Inter's" line (rulings 5 and 6) and the two mouse targets `blend.css` draws under 32 px (section 4.1), and links `account.html` on BAT-15, so the owner can look before the build. That is status, not a question.
3. **The rename lands:**
   - its web phase, `check-all`, review and fresh confirmation;
   - the release guard re-armed at 07003;
   - the fast-forward of `phase-2-build`;
   - the owner's cutover, recorded.

   Then `look-blend`'s documents (the blend's pages, the design round's drawings, the design question and this plan) merge into `phase-2-build`. The step's branch, `look-step`, starts from that merge. The blend's pages as committed there are the spec.
4. **The contract:**
   - B1's and B2's compiling contract commit (section 9), with both upstream licences read and the woff2 files scanned;
   - B4's measurements: C4 on the ticket at write limits, the font files' sizes, and the glyph check;
   - B4's before inventory, which writes each page's work list;
   - B4's written layouts for section 4.3, accepted by the coordinator.

   A C4 overflow, a font over budget or a licence with an email surfaces here, before any page work (rulings 7 and 12).
5. **The builds,** with light checks only:
   - typecheck, Vitest with two workers, and a build with the bundle check;
   - the touched specs, on desktop and phone Chromium;
   - `go test` of the touched packages on both engines, through `scripts/with-postgres.sh`.

   B1's server work and B2's kit run side by side, since they share no file. B3's fixers follow B2's kit commit, one page group at a time, in section 9's order. B4 extends the specs and the captures as each page lands.
6. **One `check-all`** on the finished tree, when no other heavy pipeline runs and outside the other session's windows. It covers every package on both engines, Playwright, the screens step in four looks (R90), the soak and the demos.
7. **Up to three adversarial review rounds,** each followed by fixes. Each round checks:
   - fidelity: the side-by-side captures, the structure inventory, the anchor table and the primaries count, in both palettes and both themes at both sizes, and at 1440 for section 4.1's pages;
   - every before-inventory line closed or listed as a departure;
   - low stress (R110, R122): no extra chrome around the app bar, colour kept for meaning, and one primary action per view (R92);
   - contrast, re-measured in the app;
   - targets, focus, forced colours and reduced motion;
   - the owner's flows: Decide's Next and Approve's Next, the board's filters, an approval, choosing a palette with the keyboard;
   - R127's pieces against `decision-visuals.html`'s view 4;
   - completeness against the app's real controls, so nothing that polish built (F1 to F4) is lost;
   - the fonts' bytes and the big board's timing;
   - R114 in comments and docs, with `TestNoHistoryNotes`;
   - the API change's version, idempotency, floor and sizes.

   Every failed check gets R90's triage record in the results: what failed, its kind, the evidence, the fix and the re-run.
   - A product defect gets a test and a guard case.
   - A tooling defect is fixed and its checks re-run.
   - An environment failure is waited out or retried, and investigated if it recurs.
   - A plan gap goes to the coordinator.

   The step stops for the owner only when the same root cause survives two fix attempts, a fix would change an owner decision, the owner's live data is at risk, or the call is the owner's.
8. **A fresh confirmation** by a new agent, with `check-all`, its own captures, structure inventory and anchor table in all four looks, and a read of the results. The release guard pins 07500, with `lastReleased` 7500.
9. **The owner's demo upgrade:**
   - a backup;
   - a rehearsal on a copy: `migrate --plan` lists only 07500; then `migrate`, `audit verify`, every actor reading `slate` with shortcuts on, and the owner's `auth.session` returning `palette: slate` and `shortcuts: true`;
   - then the live run, in one short stop. The coordinator runs `launchctl` and never leaves the server stopped.

   **The owner is then told** (ruling 17):
   - what changed, where to choose Graphite, and where to turn single-key shortcuts off;
   - that a browser opening Baton for the first time, or after the look was changed in another browser, shows the loading screen in the default or last look until it knows the account's;
   - every accepted departure from the mock-ups, one line each with its page and reason, linked to the side-by-side captures;
   - every change to a value of Slate or Graphite, contrast fixes included, with the old and new value and the pair it fixes.

   BAT-15's summary is updated at each stage change, with the number of departures accepted so far.
10. **2c re-anchors on the look step's confirmed commit** (R109b's rule; ruling 13).

## 11. Risks and cut lines

**What the kit cannot yet express:**

| The blend draws | Why it is hard | The plan |
|---|---|---|
| The app bar's blur (`backdrop-filter`) | WebKit needs the `-webkit-` prefix. It repaints under a scrolling board of 500 cards | Build it, and time `16-big-board` with it. If the board misses 1.5 s, the bar is opaque `--surface` (cut line 1) |
| Drawn check boxes and the switch | A drawn box must keep the native input's keyboard, forced colours and 44 px touch target | `appearance: none` on the native input, drawn from tokens. Under `forced-colors` the system box returns |
| Fades at the board's edges and on a cut description (masks) | WebKit needs `-webkit-mask-image` | Both properties |
| The ticket narrowing inside the peek (`@container`) | The ticket's column must declare `container-type` | B3's ticket fixer |
| Weights 750 and 850, and optical sizing | They need the variable file with both axes | Kept (section 3) |
| The mock-ups' `.phone` class | It draws a phone screen on a desktop page | Not built. The app uses its media queries; the captures read the mock-up's frame (section 5) |

**Contrast, in both palettes.** Measured from the palette files for this plan, WCAG 2:
- `--text-faint` on `--surface-3`: 4.42 in Slate light and 4.43 in Graphite light, under 4.5. Faint text never sits on `--surface-3`, as today.
- `--placeholder` on `--surface-2`: 4.22 and 4.27 in light, 4.39 and 4.44 in dark, under 4.5. A field's ground stays `--surface`.
- A field's edge, `--border-strong` (3:1 for a control's boundary): 3.19 on `--well` and `--surface-2` in Slate light, and 3.27 in Graphite light. Just over 3:1.
- `--cat-backlog` on `--surface-3` in Slate light: 3.08, just over 3:1 for a shape.
- White on `--accent-fill-hover` in Graphite dark: 4.98, below its fill at rest (5.73).

The mock-ups never draw some pairs the app has:
- the markdown editor, toasts and disabled controls;
- lint highlights, a proposal's diff tints and code chips;
- the select's arrow;
- text on the see-through bar over content.

So contrast is re-measured in the app: a token-pair table for both palettes, computed from the token files as R108's was, and axe in all four looks (`15-contrast`). Any pair under its threshold is fixed in the blend's palette file first (ruling 4), and the owner is told the change (ruling 17).

**The one-screen budget (C4).** The blend's type is larger: a 56-pixel bar and 22-pixel lines leave about 32 lines at 1280 × 800, where C4's arithmetic assumed 36. The mock-up fits at write limits, but with 20 pixels to spare when the approval call shows. Real data adds the flags line and a held move's notice. B4 measures at the contract. If the top screen does not fit, the fixer tightens gaps first, never the caps, and a remaining conflict goes to the owner (ruling 12).

**Phone targets.** Larger type at 390 px wraps more, and touch targets are 44 px. The places most at risk:
- Decide's row of three other ways (Change…, Other…, Delegate…);
- the Send bar's two lines and its progress rule;
- an option's key mark of up to 8 characters (F1);
- a whole trade-off, now unclamped;
- the board's tabs with their counts;
- Team's opened row and its connection cards;
- the switcher's tile and arrow.

The polish specs' 44-pixel and no-sideways-scroll checks, and the 390 captures, cover them.

**The fonts' performance:**
- **Bytes.** The 250 KB budget for the uprights is checked by the build.
- **The first visit.** `swap` draws fallback text until the font arrives, which can shift the layout. The uprights are preloaded, and cached as immutable afterwards.
- **Speed.** The speed targets (C5) are timed as today.

**Other risks:**

| Risk | Mitigation |
|---|---|
| The spec moves: the design question is still being drawn | The step reads the blend at the merge that starts it. Later edits come only through the coordinator |
| The design round's drawings delay the merge | They are documents only, and run while the rename finishes. The rename's confirmation, not the drawings, sets when the step starts |
| `impl-1` and `impl-l` read alike in Nunito Sans. Inter's `cv05` and `cv08` existed for this | Handles are lowercase, so the pair to tell apart is l and 1. The glyph check decides (ruling 6) |
| Spec changes quietly loosen a contract | Section 7's rule: only numbers the blend changes, each listed with its reason. Reviewers check that the caps, targets and timings are unchanged |
| The structure inventory reports invented data as differences | A per-page ignore list, kept with the worlds and read by each review round, so it cannot hide a missing control |
| Four looks double the screens and contrast runs | Counted in `check-all`'s time. Cut line 3 |
| R114's comment sweep: 222 lines in 100 files | Each fixer sweeps its own files. `TestNoHistoryNotes` gates it, and the reviewers grep for calm |
| The step delays 2c, which the owner wanted for Needs me (R119) | The server work is small, and the cut lines below keep the step short |

**Cut lines,** in order:
1. The app bar's blur: an opaque bar instead.
2. For section 4.3's pages only, the anchor script: their captures are read by eye against their written layouts. Their structure inventory and primaries count still run.
3. WebKit screens in Graphite: WebKit runs in Slate only.
4. The 1440 × 900 captures in dark: they run in Slate light only.

**Never cut:**
- the settings, end to end: palette and shortcuts;
- the fonts and their licences;
- both palettes on the pages the blend draws, at both sizes and in both themes;
- for those pages, the structure inventory, the anchor table, the primaries count and the palette parity test;
- R127's pieces, unless the coordinator rules on R127 again;
- contrast, targets and C4;
- Decide's Next and Approve's Next.

## 12. Rulings needed

Each comes with the default this plan builds. None reverses an owner decision:
- Go and Apache-2.0 stay. The fonts are third-party work under their own licence.
- The human-only web-session floor is unchanged.
- The name rule and BAT-D4's words are unchanged. The new names are `palette`, `slate`, `graphite` and `shortcuts`.
- BAT-D6 as revised by R122 and R125 is what this step builds.
- BAT-D7 and R114 bind every file the step writes.

1. **Migration `07500_actor_settings.sql`, not 08200.**
   - R125 asks for a number after 2c's and the proposals step's ranges, and the step's brief suggested 08200. But this step is released before 2c (O4), and goose refuses an older unapplied number (`migrate.go:40`, no `WithAllowOutofOrder`). After an 08200 release, `baton migrate` and `baton serve` would refuse 2c's build, so the owner's server would not start on it. The release guard refuses the same numbers in tests. 08200 is also the find step's (2c plan, ruling 16).
   - 07500 sits above the rename's 07003 and below 2c's range, and clear of 07100, which the dated record uses for the rename's struck migration.
   - It holds both columns, `palette` and `shortcuts`.
   - *If 2c is released first after all,* the contract takes a number above 2c's last released one and below the proposals step's 08100, such as 08050.
2. **The API shape.**
   - `palette` and `shortcuts` on `PersonView` beside `theme`, so they are on `person.list` rows too, as `theme` is, and on `MeUpdateBody`.
   - The palette is an enum of `slate` and `graphite`, defaulting to `slate`. Shortcuts is a boolean, defaulting to on.
   - No CHECK constraint in SQL.
   - *Alternative:* both only in the signed-in person's own view. That would split `PersonView` for about 40 bytes.
3. **First paint comes from a classic head script, `web/public/boot.js`.** It sets theme and palette from this browser's last look. `auth.session` then applies the account's. A browser with nothing stored, or with a look changed elsewhere, shows the loading shell in the default or last look until then, and the owner is told so.
   - *Alternative:* `serveUI` stamps the account's look into `index.html` from the session cookie, with `Vary: Cookie` and private caching. That removes the last case, but puts a session read on the path that serves static files and changes its caching, for the loading shell's first frames.
   - *Alternative:* the module-time path the theme uses today. It needs no new file, but can paint the default for a frame even when this browser remembers a look.
4. **The app's palette files are generated from the blend's** by `web/scripts/palette-from-mock.mjs`, from `palettes.json`, and a test keeps them equal.
   - One file per palette under `web/src/palettes/`, imported by `theme.css`. R125 says "token sets in `web/src/theme.css`"; separate files keep its intent, and a swap touches one file.
   - A palette's shown name and line live in `palettes.json`, beside its id, so new values under a shipped id carry their own name. Ids are opaque. A test checks the ids against the API's enum.
   - A change to a value, such as a contrast fix, is made in the blend's palette file first, with the coordinator's agreement, and the owner is told (ruling 17). The four preview tokens are the one exception (ruling 5).
   - So a mix later is one entry and one run of the script.
   - *Alternative:* hand-copied values, checked once at the confirmation.
5. **Previews are scoped palettes.** A palette's blocks also match any element carrying `data-palette` and `data-theme`, so the account page previews each palette from its own tokens.
   - The blend's four `--preview-*` tokens, which R125 lists, are not carried over: they would preview only the palette shown, and each new palette would need its own set. The generator and the token check drop exactly these four, by name, as the one stated exception to ruling 4. The owner's words were "each with a small preview", which scoped previews keep.
   - `theme.css`'s own four and the account page's gradient swatches go.
   - The coordinator corrects the overview's "Theme previews" row in the design round.
   - *Alternative:* remove the four from all seven blend palette files and the overview first, so the generator has no exception.
6. **Inter goes,** with its files, licence, `ThirdPartyTexts` entry, pins and feature settings. Nothing in the blend uses it. The blend's overview says the new fonts sit "beside Inter's"; the coordinator corrects that line in the design round.
   - **Handles keep Nunito Sans,** as the blend draws them, after B4's glyph check at the contract: `impl-1 impl-l` at 13, 15 and 17 px, in both families.
   - If l and 1 are confusable, handles take `--mono` through the coordinator, and the owner is told.
7. **The fonts:**
   - each project's official release files, subset to Latin and Latin Extended;
   - Nunito Sans upright and italic, with the weight and optical-size axes;
   - JetBrains Mono upright, with the weight axis;
   - the licences at `web/src/fonts/nunito-sans/OFL.txt` and `web/src/fonts/jetbrains-mono/OFL.txt`, word for word. If either upstream licence gives an email address, the contract stops and the coordinator rules;
   - a budget of 250 KB for both uprights together, checked by the build;
   - `.woff2` served as `font/woff2` by Baton itself, whatever the host's MIME table holds.

   If the uprights are over budget, the optical-size axis goes first, and the coordinator is told.
8. **The account page** has an "Appearance" section holding Theme and Palette, each option with a preview, then a "Keyboard" section with the single-key shortcuts switch (R121c's R1-35), then the sections it has. The design round draws the whole page as `docs/design/blend/account.html` before the spec is frozen, a critic reads it, and the coordinator accepts it. The owner sees it on BAT-15 before the build, as status.
   - **The switch is stored on the account,** beside the palette in 07500, read by `installShortcuts` and named in the shortcuts help: the shape the polish results recommended.
   - *Alternative:* the switch in this browser only, in localStorage, with no server change. It meets R121c's words, but the page would then mix settings that follow the person with one that does not.
   - *Alternative:* two sections, Theme and then Palette, built from the kit with no mock-up, and no switch in this step.
9. **R127's look-step pieces are built** (told, not asked): #4, the whole trade-off; #6, where every link opens; #9, evidence's kind, host and path end. #1, the context open with explanations, is drawn in `decision.html` and `decision-phone.html` and built with them.
   - They belong to B3's Decide fixer. Their spec is `decision-visuals.html`'s view 4 and the edges screen of `decision-visuals-phone.html`, the pieces tagged "Look step" only. `p32` to `p39` test them.
   - #6 covers a decision's card and page: the context's links and the evidence, as the design question lists them. Links in tickets' text are unchanged.
   - They are cut only if the coordinator rules on R127 again.
10. **Playwright `p30` to `p39`,** after polish's `p01` to `p29`. Nothing else uses them.
11. **Calm's pages become a reference,** as warm's are. The blend's pages are the spec.
    - Comments and spec titles that give calm a look value say the blend's (R114).
    - Spec file names stay (`p25-calm-ticket`, `p27-calm-board`, `p28-calm-decide`). They name the structure those specs test, which the blend keeps.
    - *Alternative:* rename them in this step.
12. **C4 stays, and a conflict goes to the owner.**
    - C4's caps do not change. Its arithmetic is rewritten to what the app measures, and its Summary row is corrected to the description's 6 lines, which the app clamps since the owner's report F3 (section 8).
    - If the top screen cannot fit at 1280 × 800 with the blend's type, after the gaps are tightened, the step does not choose between the owner's larger type and C4's one screen. The owner gets a decision card.
13. **2c follows the look step** (told, not asked). R122c's order supersedes R120b's third amendment, under which 2c started right after the fast-forward.
    - Its contract finds 00001 to 07003 and 07500 pinned, with `lastReleased` 7500.
    - It makes its upgrade fixture at the look step's confirmed commit, the world the owner's database will be in (R109b's rule). The name `rename-world.json` is kept, made there, or the contract names another.
    - Its new screens are drawn in the blend before its UI is built (R122c).

    At their next edit:
    - **the 2c plan:** section 3's release guard (07500 pinned, `lastReleased` 7500); section 6's screens drawn in the blend; section 7's fixture commit and name, and its `migrate --plan`, which lists 08000 to 08007 on that fixture; the `followupWorld` row drops "gains `next` (08000 to 08007)", since this step sets it to 07500; section 11's risk row, which gains 07500 among the pins; section 13's order; ruling 15's anchor, the look step's confirmed commit; ruling 16's find-step pins, which gain 07500;
    - **the proposals step plan:** its pinned files gain 07500 with 2c's.

    Their migration numbers do not change.
14. **The fidelity check works by script, and is not cut on the pages the blend draws.** The structure inventory, the anchor table (sizes and offsets inside the parent), the primaries count and the palette parity test run for every page section 4.1 lists. A before inventory at the contract writes each page's work list. Only section 4.3's pages may fall back to the eye for anchors.
15. **The spec gains four drawings before it is frozen** (section 10, step 2): the whole account page, the app bar's menus, the sent state with its Next, and rendered markdown. They are drawn in the design round, not by a builder, with one critic read and the coordinator's acceptance.
16. **Captures at 1440 × 900** for the pages section 4.1 lists, in Slate, light and dark, beside 1280 × 800 and 390 × 844. If the owner says which window size they use most, that size is captured too.
17. **What the owner is told** at the demo upgrade: the settings, the first frames in a new browser, every accepted departure with its captures, and every change to a Slate or Graphite value with the pair it fixes. BAT-15 counts the departures at each stage change.

**Playwright numbers (R84c, R103, R109 and this plan):**

| Step | Specs |
|---|---|
| Polish | p01 to p29 |
| The look step | p30 to p39 |
| The rename step | 97 to 99 |
| The proposals step | 92 to 96 |
| 2c | 47 to 54 |
| The find step | 55 to 59 |
| GitHub | 60 to 67 |
| 2d | 68 to 75 |
| Slice 3 | 100 to 109 |
| Slice 4 | 76 to 83 |
| Slice 5 | 84 to 91 |

**Migration numbers:**

| Step | Migrations |
|---|---|
| The rename | 00001 to 07003, released |
| The look step | 07500 |
| 2c | 08000 to 08007 |
| The proposals step | 08100 to 08199 |
| The find step | 08200 to 08299 |
| GitHub | 09000 onward |
