# Hotfix batch 29, diagrams from text

BAT-148 part 2 (the owner's BAT-D85: round 2, option A): a fenced `mermaid` block in the house Markdown is drawn as a diagram wherever the house Markdown renders: a step's detail, the brief, a document, an entry, and the arc's pictures panel, which shows a step's diagrams through the house Markdown. Web only. Product-wide (R147): every operator's text gets it.

## Premise note

Confirmed against the code at c8caa2c3 before any change:

1. web/src/lib/markdown.ts: markdown-it (web/package.json) renders a fence as `<pre><code class="language-…">`, and the sanitizer's allow-list (`sanitize`) forbids `svg`, `div` and `figure` and strips `class` and `id`, so a mermaid block was a plain code block and nothing in the HTML marked it.
2. internal/httpapi/headers.go:17: the page's CSP is `default-src 'self'` with no style-src, so a style element or a style attribute is refused. Mermaid's own renderer writes both.
3. web/src/components/Markdown.tsx draws what the HTML marks (`data-host`, `data-bare`) in slots it fills through portals; a diagram takes the same path.
4. The house Markdown cap is 16,384 bytes (internal/workflow/fields.go:20 `MaxTextField`; web/src/lib/entries.ts:19); a step's detail is at most 4,096.
5. The server reads a fence's info string only to leave it out of a text's runs (internal/mdref/mdref.go:451); to every server check a mermaid block is a fenced code block, as before. Nothing on the server needs to know it: the change is web only.
6. web/vite.config.ts sets no manualChunks, so a dynamic import is its own chunk.

The plan: mark the block in the first layer, draw it in a slot from a lazy chunk, and leave it the code block it is wherever it isn't drawn. The verification standard: Vitest red then green for the mark, the parser and the drawing; the build's check-bundle; a binary; a Playwright spec under the binary's real CSP on desktop, phone and WebKit, with axe and a check that the page logs no CSP refusal; pictures beside the design's.

## The renderer's choice

The house renderer, as the design lane recommends. It reads a part of mermaid's text (flowchart or graph, stateDiagram and stateDiagram-v2, sequenceDiagram), lays a flowchart or state diagram out with dagre and a sequence diagram by hand, and draws SVG with the house classes and presentation attributes only. It passes the CSP as it is, takes the theme's tokens in light and dark, uses the page's font, and its labels are text nodes, so there is nothing to inject and the words can be selected and found. Mermaid itself, drawn to a blob: image, would draw in its own document (not the page's font, a second render for dark, text that can't be found), is a much larger chunk, and has had cross-site scripting advisories. The subset is met, so the alternative is not needed.

The new dependency: **@dagrejs/dagre 3.1.3** (MIT), which brings **@dagrejs/graphlib 4.0.7** (MIT); dagre's ES build carries its own copy of graphlib, 48.9 KB minified. Both published 24 Oct 2026, pinned exactly.

## The changes

- **The mark (b83213ff).** lib/markdown.ts: a fence whose info string's first word is `mermaid` renders as `<pre data-diagram=""><code>…</code></pre>`, its text escaped; `data-diagram` joins the sanitizer's allow-list. Any other fence is as it was.
- **The slot and the lazy chunk (b83213ff).** components/Markdown.tsx: each `pre[data-diagram]` becomes a slot (it keeps the mark, so a slot made earlier is found again) before the code blocks are named; components/Diagram.tsx fills it with `lazy(() => import('./DiagramView'))`: the code block until the chunk has loaded, and if it can't load or draw, the text with "Shown as text: the diagram could not be drawn", never an error page.
- **The parser (b83213ff).** lib/diagram/parse.ts, pure, each text read once (kept by text, 64 at most):
  - front matter `title:`, `accTitle:`, `%%` comments;
  - a flowchart's direction, the shapes `[]`, `()`, `([])`, `(())`, `{}`, `{{}}` (and `[[ ]]`, `[( )]`, `[/ /]`, `>]` as a box), edges `-->`, `---`, `-.->`, `==>`, `~~~`, `--x`, `--o`, `<-->` and longer, labels as `|text|` or `-- text -->`, chains and `&`, `;` between statements; `classDef`, `class`, `style` and `linkStyle` are left out (the house colours draw it);
  - a state diagram's `direction`, `[*]` start and end, `A --> B: label`, `A: description`, `state "…" as A`, `<<choice>>`, `<<fork>>` and `<<join>>`, and notes, one line or to `end note`, each a node linked dotted;
  - a sequence diagram's `participant` and `actor` with `as`, the messages `->>`, `-->>`, `->`, `-->`, `-x`, `--x`, `-)`, `--)` and `<<->>` with `+` and `-`, `autonumber`, `title`, notes left of, right of and over, and the frames `loop`, `alt`/`else`, `opt`, `par`/`and`, `critical`/`option`, `break` and `rect`;
  - shown as text, with the reason: any other kind ("pie diagrams are not drawn here; flowcharts, state diagrams and sequence diagrams are."), a line it can't read ("line 3 could not be read"), a subgraph, a composite state, a click, a box; a text over 16 KB; more than 60 nodes or participants, or more than 120 edges or messages and notes.
- **The layout (b83213ff).** lib/diagram/layout.ts: label widths measured in the page's font on an OffscreenCanvas (estimated where there is none); dagre for a graph, once per parsed text and direction; a round or pointed shape's edge ends on its outline. The author's direction is kept where it fits at three quarters of its size or more; otherwise a left-to-right flow is laid out top to bottom, so its words keep their size on a phone. A drawing is never scaled below three quarters: past that its box scrolls sideways, as a focusable region.
- **The drawing (b83213ff).** components/DiagramView.tsx and its CSS module: the diagram in a box on --surface with the hairline; states and boxes on --surface-2 with --border-strong, words in --text at 13 px 650, edges and their labels in --text-muted; notes on --warning-bg; lifelines and frames in --border-strong. No colour is written into the SVG. Under it, the title at the left and "Diagram from text · Show the text" at the right; Show the text (aria-expanded, aria-controls) shows the whole block, fences and front matter included. The SVG is `role="img"`, named by its title or kind and its counts ("The refund's states, a state diagram: 6 states, 9 transitions"), and its nodes and edges follow in a list for a screen reader.
- **The spec, its scrolling code blocks (46e33c0f).** e2e/198-diagrams.spec.ts; a shown text that scrolls sideways takes focus, named.
- **The words in a diagram stay its own (9a624e26).** lib/docNames.ts, lib/mentions.ts and lib/decisionKeys.ts walk the rendered text for names, @handles and decision keys, and can run again after a diagram is drawn (when the members load, or the names change); each now skips a diagram's slot, as it skips code, so a node labelled PA-7 or @sam is left as drawn.

The lazy chunk: DiagramView-*.js 70,808 bytes (24,642 gzipped) and DiagramView-*.css 2.17 kB (0.75 kB gzipped). It is requested only once a page has a diagram on it (the spec counts the requests).

## Side by side

The pictures were taken from this tree's binary by e2e/198-diagrams.spec.ts with DIAGRAM_SHOTS set (kept in the lane's scratch, not committed), in the design's world: PA's arc "Customers can split a refund across cards" in Plan review, step 2's detail holding the design's mermaid text. Lead's view (an admin, the owner's view), Slate light at 1280x800 unless named 390 (a phone) or dark (Graphite dark).

- **1280-diagram-text.png against the design's.** The diagram in its box on --surface with the hairline; under it "The refund's states" at the left and "Diagram from text · Hide the text" at the right in the drawn sizes and colours; under that the whole block, fences and front matter included, as the house code block. Matches.
- **390-a-diagram.png against the design's.** Top to bottom, the states in the drawn order (Requested, Split across cards, Each part sent, Part declined, Needs support, Refunded), the start dot and the end, each label beside its edge, words at full size. Matches in structure; dagre draws the edges between Each part sent and Part declined on the diagonal where the design draws them square.
- **1280-a-diagram.png and 1280-a-detail.png against the design's.** The design draws the refund's states left to right at 1280, with Part declined and Needs support placed by hand under the first row. A layered layout of this text puts each of its eight states in a rank of its own, so left to right it is about twice the detail's width; it is drawn top to bottom at 1280 too, at full size, rather than at half size left to right. A flow that fits draws left to right at 1280 and on a phone (the spec's three steps).
- **Needs support.** The design draws it dashed on the warning colour; the text marks it no way, so it is drawn as every state is.
- **Dark.** 1280-detail-diagram-dark.png: the same drawing in Graphite dark, every colour from the theme's tokens.

## Checks

- Red, web units: the new tests in markdown.test.ts, lib/diagram/parse.test.ts and components/DiagramView.test.tsx before the change: the mark's test failed (no `pre[data-diagram]`), and the parser's and the drawing's files failed to load (no lib/diagram/parse, no DiagramView).
- Vitest, the three files after the change: 44 of 44 passed. The full suite, `--maxWorkers=2`: 163 files, 1,460 tests passed.
- The layout of the largest diagram drawn (60 nodes, 120 labelled edges): 17.2 ms in Vitest, once per text, so it stays on the main thread.
- Typecheck (both projects): passed. `npm run build` with check-bundle: passed, 10 files, no inline script or style, nothing from another origin. The binary: `go build ./cmd/baton` from this tree.
- Playwright, e2e/198-diagrams.spec.ts on the binary, `--workers=1`: desktop 2 of 2, phone 2 of 2, WebKit 2 of 2 passed, axe with no violations on the arc page (with and without the shown text) and the document, no sideways scroll on the phone, and no CSP refusal logged once a diagram is on the page. The drawing's chunk is requested once, only when the detail opens. Red, browser: not run against the base; at c8caa2c3 a mermaid block is a code block, so the spec's first diagram assertion fails there (inferred).
- The walkers' test, red with docNames.ts as it was (a chip inside the drawing), green with the change; components and lib suites after it: 83 files, 1,046 tests passed.
- Graded: the mark's test, keep; the parser's tests (11), keep; the drawing's tests (10), keep; the spec's two tests, keep.

## Review

Round 1, an adversarial review of `c8caa2c3..1d77b201`, beside batch 29f's Pictures panel.

**Direction fit.** On direction. The house renderer draws the design's look: the box on --surface with the hairline, the states and edges in the theme's tokens, the page's font, "Diagram from text · Show the text", light and dark, and a phone top to bottom. The refund's states drawn top to bottom at 1280 is what R377 rules (left to right would be about twice the detail's width). Under the CSP it writes no style element or attribute, its labels are text nodes, and it loads nothing but its own chunk.

### Findings

| # | Severity | Finding | Evidence | Fix |
|---|---|---|---|---|
| 1 | blocker, applied at a860868c | The author's direction was kept down to four fifths of its size, not R377's three quarters (this record said three quarters): between the two a left-to-right flow was redrawn top to bottom | lib/diagram/layout.ts `chooseLayout`; red: the new boundary assertions in DiagramView.test.tsx (at 0.76 of its width it drew top to bottom), 1 of 11 failed | 0.75, the comment, and the boundary in the test; green 11 of 11 |
| 2 | should, applied at c3a37f7e | No test drew a label holding markup: a label written into the drawing as HTML passed all 10 of DiagramView's tests | the review's mutant below | a test drawing `<img onerror>`, `<script>` and `<b>` labels as their words, with no such element in the SVG and no style |
| 3 | should | The walkers skip a diagram's slot by one line each, but only the names walker is tested; mentions.ts and decisionKeys.ts are not | DiagramView.test.tsx, "leaves the words in a diagram alone" | add an @handle and a decision key in a node's label to that test |
| 4 | nit | Past the switch to top to bottom, a drawing still shrinks toward three quarters before its box scrolls; R377 says "top to bottom at full size", then scrolls | DiagramView.tsx, the `scale` | the coordinator says which reading holds; "never squeezed below three quarters" allows it |
| 5 | nit | An info string of any case (`Mermaid`) is drawn; batch 29f's server counts and shows only `mermaid` | lib/markdown.ts `isDiagramInfo` | one rule for both at the merge |

### Mutants (restored, cmp clean)

| Mutant | Killer |
|---|---|
| a diagram's label inserted unescaped (`dangerouslySetInnerHTML` in `Lines`) | none before the review; the test applied at c3a37f7e ("draws a label holding markup or a script as its words"), 1 of 11 red |

### Checks

- Reconciled from the lane's logs, declared = ran, none disabled: full Vitest 163 files, 1,460 tests; npm run build with check-bundle (10 files, no inline script or style, nothing from another origin); e2e 198 desktop and phone 2 and 2. WebKit failed once in that run on a style element Playwright's own trace adds, which the page's CSP refused and the spec counts; with the trace off it passed 2 of 2.
- Run by the review: DiagramView.test.tsx, red 1 of 11 before a860868c, green 11 of 11 after; the label mutant, 1 of 11 red.

**Verdict:** merge, with a860868c and c3a37f7e.
