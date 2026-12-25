# A design question: what to look at, and pictures

The owner, after answering design questions whose context linked to mock-up pages: "Can we add images in cases like this or more clear links in the questions? Anything to improve here on the UI/UX/visuals?" And, on these pages: "sometimes cards might want to show multiple visuals. I wonder if the preview/images should be inside their cards instead of the right of the cards to allow inlining multiple easily?"

This is the answer, ranked, with when each piece can land and what it needs. Two pages draw it in the blend:

- `decision-visuals.html`: the decision's own page on a desktop, in five views: the card once slice 4 stores images, each option's pictures inside its card; one picture open; Compare, two options side by side; the same card before slice 4; and the edges the look step tests, with one option's card drawn three ways for the ruling on pictures' size.
- `decision-visuals-phone.html`: Decide's Answer tab on a phone, with the card inline, where the owner answers. Seven screens: from slice 4 the first screen, further down, the last of B's pictures open, and Compare; the card before slice 4; and the edges, on the card and open in the viewer.

Both carry a dashed tag on each piece saying when it can land: the look step, 2c, slice 4, or a ruling the owner makes first. Open them in Slate or Graphite, light or dark, with the Mock-up control at the end of each page.

## In short

- **Clearer links: yes, soon.** What to look at moves from the bottom of the card to a "Look first" row under the asker line, above the options. Each link shows its label, the host it opens on, and where that host opens, such as "only on the computer that runs it".
- **Pictures: from slice 4.** A picture is an attachment Baton serves, so it opens on a phone too, where a link to the owner's computer opens nothing. Each mock-up link gets a thumbnail. Each option can carry several pictures inside its own card, under its text: one shows as a thumbnail, several as a strip of up to five, and past five, four and "+N". Each caption names the view, the same in every option, so the strips line up as columns across the options. A viewer shows each picture full size at its own shape and steps through all of the decision's pictures in the card's order, and Compare sets two options side by side, matched by caption.
- **Nothing is answered from a picture.** An option's pictures sit under a line in its card, apart from the text that chooses; a picture only opens the viewer, which has no option, Choose or Send. Send stays the one primary (R53, R64, R92).
- **Three rulings for the owner,** below: how large pictures are inside the cards, what comes first on a phone, and whether 2c takes the new field. Pictures cost room: on a 1280 × 800 desktop, no size drawn keeps three options with pictures above the Send bar, and on a phone no order puts an option's picture on the first screen with the mock-ups above it.

## The proposals, ranked

Ranked by value to the owner. The order of work is the rename, the look step, 2c, and later 2d and slices 3 to 5, so a lower rank can land sooner.

| # | Proposal | When | Needs |
|---|---|---|---|
| 1 | The context open and an explanation under each option (R99), in the blend's decision pages | Before the look step | Done in the blend: `decision.html` and `decision-phone.html` draw it |
| 2 | Look first: labelled links with their hosts, above the options | 2c, a plan addition | A decision-only `looks` field, and the web |
| 3 | Clearer wording in the cards still to raise | Now | Nothing built |
| 4 | The whole trade-off, never cut to two lines | The look step | The web only |
| 5 | Pictures: a thumbnail on each look, several pictures inside each option's card, the viewer and Compare | Slice 4, a plan addition | Two small fields on top of attachments: `looks[].image` and `options[].images` |
| 6 | Every link says where it opens, the context's links included | The look step | The web only |
| 7 | "See A ↗" inside each option's card in a visual choice | 2c with #2, or 2d | One small field on options |
| 8 | Decide's rows say a card has something to look at | 2c, after #2 | The web only |
| 9 | Evidence shows its kind, its host and the end of its path | The look step | The web only |
| 10 | An answered decision keeps its Look first row | With #2 | The web only |

**1. The context open, with explanations.**
R99 rules that a decision's context is open by default and each option's explanation shows under it, and the look step builds the blend as its layout spec. So `decision.html` and `decision-phone.html` draw both, as `decision-visuals*.html` do: an explanation under each option's label, and "Why this is asked" open above the options, after Look first, which on a phone, past six lines, folds behind Show all with its first lines showing (R416). The recommendation and the evidence follow the facts under Details, open by default; the context is never behind it.

**2. Look first.**
- **On the card.** A row under the asker line, above the options, never folded: "Look first · 2 mock-ups". On a desktop each link is a tile, the label (up to two lines) with ↗, then the host and port in mono, then where it opens. On a phone each is a row with the same lines, at least 44 pixels tall.
- **Where it goes.** The host shown is parsed from the address, `new URL(href).hostname` and its port, never taken from the label or from the start of the text. It is never shortened, and an internationalised name shows as the browser parses it. So a label cannot pass off one place as another.
- **The data (2c, a plan addition).** `decision.raise` and amend accept `fields.looks`: up to 4, each a `url` (http or https, up to 1,000 characters, as evidence's) and a `label` of up to 80 characters. An address with user information in it (`http://127.0.0.1:8765@other.example/`) is refused, as the server's own public address already is.
- **Why a field of its own.** The alternative, a `label` and a `design` kind on `EvidenceRef`, touches everything that shares it: items, status evidence, answers, entries, and `link.add`'s kinds. `looks` changes decisions only.
- **In a card.** `decision.get?view=card` keeps the looks before the evidence. If its 8 KB budget cuts one, the card says "1 more to look at" and links the decision's page, so a look is never dropped silently.

**3. Clearer wording now.** For the cards still to raise, nothing built:
- start the context with a heading, such as `# Look at the mock-ups first`; the card shows a raiser's heading in place of "Why this is asked";
- name each link by what it shows, such as "Arcs page (mock-up) ↗";
- say in the context that the links open only on the owner's computer, and not on a phone.

**4. The whole trade-off.** The web clamps `.tradeOff` to two lines at every width, with no way to open it, and on a phone it cuts real text. For a design question the trade-off is the substance. Check calm's card (R121b) before changing it, in case the clamp is a fidelity choice.

**5. Pictures (slice 4, a plan addition).**
- **On a look,** a thumbnail: on a desktop it opens the viewer, and the label opens the live page. On a phone the row opens the picture, and ↗ beside it the live page.
- **On an option, inside its card.** Under the option's label, explanation and trade-off, past a hairline, on the page's background, sit its pictures at the label's x, in the raiser's order, each with its caption.
  - One picture is a single thumbnail; several are a strip of up to five, and past five, four and "+N", which opens the viewer at the fifth. "+N" never stands for one picture.
  - On a desktop the thumbnails are 128 × 80 (ruled below). On a phone they are 112 × 70, each a 91-pixel target with its caption, and the strip scrolls sideways inside the card. It runs to the card's edge, so the picture it cuts says there is more. A strip narrower than its pictures scrolls the same way in a narrow desktop window.
  - A caption names the view, such as "On a desktop", "On a phone" or "Code refused", in up to 24 characters. It wraps to a second line rather than being cut, which adds 17 pixels to that option's pictures; the viewer and Compare show it on one line.
  - A tall picture, such as a phone's screenshot, fills the thumbnail's width from its top; the viewer shows it whole.
  - An option with no pictures has no line and no strip.
- **Only the text chooses.** Above the line, the option's mark, label, explanation and trade-off are the label that chooses, as on every decision card. Under it, each picture is a button that opens the viewer at that picture and never chooses. Chosen, the card takes the accent's edge and its text the tint, and the pictures keep the page's background. Every thumbnail is the same size; Recommended stays the word badge.
- **The keyboard.** A strip is one stop for Tab, a roving tabindex: Tab enters at its first picture, or the one last focused; ← and → move along it; Enter or Space opens the viewer. Three options with pictures add three stops between the choice and Send, whatever their number of pictures.
- **The viewer** shows one picture at its own shape, fitted to the stage: a wide one to the width, a tall one to the height. Its caption shows whole, with the strip of its set under the picture; the strip's thumbnails keep their size, and the strip scrolls with the current one in view.
  - ← and →, Previous and Next on a phone, step through all of the decision's pictures in the card's order: the mock-ups, then each option's.
  - The eyebrow names the set and the place: "Mock-ups · 1 of 2", "Option B · 2 of 3".
  - At the end of a set, Next names the next, "C's pictures", and goes on to "Option C · 1 of 5". The steps stop only at the decision's first and last picture.
  - So on a phone, Look first's first row opens a viewer that reaches every picture without going back to the card.
  - It has one close (the X on a desktop, Back to the card on a phone), takes the focus on Close, closes on Esc, and returns the focus to the thumbnail of the picture showing, so on a phone the card is back at that option.
  - It says who attached the picture and when, links the option's look (#7) with its host when the option names one, and offers Actual size and a light, dark or checkered background.
  - A picture's alt text is the raiser's `alt`, else its caption with the option's label.
- **Compare** sets two options side by side on a desktop, as the slice 4 plan's Compare sets two images (AD-10). On a phone it stacks them, or sets them side by side when both pictures are tall.
  - It opens on the option that was open and the next. The second side opens at the picture with the same caption, else the same number, else its first.
  - Each side steps through its own option's pictures. **Step together**, on when the two sides share a caption, takes the other side to the same caption at each step, else the same number.
  - Each side's menu, "Show option", lists the options by key, in plain mono text, and label, never with the card's round mark or a check. The one showing says "Showing", and the other side's is not offered.
  - Side by side or a slider, on a light, dark or checkered background, and still no option, Choose or Send.
  - With three options, Compare shows two and the menu the third. Three panes on a desktop, about 430 pixels each at 1440, would go beyond AD-10's two images; that is a question for slice 4's contract, and not drawn.
- **The data.** `looks[].image`, an `attachment:at_…`, and `options[].images`, up to 8 in the order the card shows them, each an `attachment:at_…` with an optional `caption` of up to 24 characters and an optional `alt` of up to 300. A card (`decision.get?view=card`) carries each option's first five and the count of the rest, and the viewer loads the rest from the decision. The slice 4 plan has attachment chips on a decision card and Compare for two images (AD-10), not these fields.
- **Where a picture lives.** An attachment belongs to a ticket, so a picture must be an attachment of a ticket the decision blocks; a raise without one is refused. An amend that drops that ticket from `blocks` while a picture refers to it is refused too.
- **When a picture cannot show,** its place in the strip keeps its size, so nothing moves: "On its way" while the thumbnail is made, "Redacted" with who and when, and "No preview" past 50 megapixels or when it cannot be drawn, a link that opens the file.
- **The raiser makes the pictures:** it renders each mock-up and each state worth seeing, crops the part that differs, attaches each with slice 4's `attach`, and gives each a caption that names the view.
  - Every option gets the same views in the same order, with the same captions where they apply: "On a desktop", "On a phone", then the states every option has, such as success and error, then its own.
  - The card's strips then line up as columns across the options, and Compare's sides match.
  - A caption names the view in two to four words; what the picture shows in more words goes in `alt`.

**6. Every link says where it opens.** For the Look first row, the context's markdown links and the evidence:
- `127.x`, `::1` and `localhost`: "only on the computer that runs it";
- `10.x`, `172.16–31.x`, `192.168.x` and `fc00::/7`: "only on its local network";
- any other host: the host alone.

On a phone's Look first row the two phrases shorten to "local only" and "local network" to fit beside the host; the ↗ link's name and the viewer carry the whole phrase.

Links carry `rel="noopener noreferrer nofollow"` (the web's `LINK_REL`), the card draws the ↗ itself, hidden from screen readers, and each link's name says it opens in a new tab.

**7. "See A ↗" for each option.** For a visual choice, an option's `look` names a look by its number and adds an optional `#fragment` of up to 200 characters, never a free address. It fits the card's budget, and every See link goes to a page the Look first row already shows with its host. The link sits inside the option's card, under its text and a hairline, where the pictures go, outside the text that chooses. From slice 4 the option's pictures take its place.

**8. Decide's rows** show "2 mock-ups" with a page icon, on the desktop's queue and in the phone's folded rows.

**9. Evidence** shows its kind, then the host and the end of the path in mono, such as "Branch · git.example.com › …/gift-card-layouts ↗", never the raw address. Evidence keeps no label, since `looks` carries the labelled links.

**10. An answered decision** keeps its Look first row, so the answer can be read later against what was shown.

## The rulings the owner makes

**Pictures' size.** The slice 4 plan keeps an image on a decision card to a one-line chip. The pages draw thumbnails inside each option's card, 128 × 80 on a desktop and 112 × 70 on a phone, with a caption, and 96 × 60 thumbnails in Look first on a desktop. The desktop page's fifth view draws C's card three ways: 128 × 80, 96 × 60, and the plan's one-line chips.
- Measured on the desktop page as the app places it: the crumbs at y 80, the three options of the first view, and the Send bar docked.

  | Pictures | One option's pictures | Three options | At 1440 × 900, Send's top at y 838 | At 1280 × 800, Send's top at y 738 |
  |---|---|---|---|---|
  | 128 × 80, as drawn | 122 px | 658 px | A and B whole; C under the bar, its label at y 865 | A whole and B's text; B's pictures and all of C under the bar |
  | 96 × 60 | 102 px | 598 px | A and B whole; C's label at y 825 to 847, cut by the bar | As at 128 × 80 |
  | One-line chips | 53 px | 451 px | All three labels; C's chips cut by the bar | A and B whole; C's label at y 727 to 749, cut by the bar |
  | No pictures | none | 292 px | All three whole | All three whole |

  Six options take 1,324, 1,204 and 910 pixels with pictures, against 592 without. Each option's text is 90 pixels.
- The trade of putting the pictures inside the cards: they line up as columns across the options, the same view under the same view, rather than as one column beside them, and each option's pictures sit under its own text.
- A whole 1280 × 800 screenshot at 128 × 80 shows a form field as a pixel or two; the fifth view draws one beside the wireframe and a crop at 128 × 80 and at 96 × 60.
- **Recommended:** 128 × 80, as drawn. Neither smaller size keeps three options with pictures above the bar at 1280 × 800, and at 1440 × 900 the compact strip only moves C's label to the bar's edge, for 56% of each picture's area. The chips are the other answer: all three labels on a 1440 × 900 first screen, with pictures too small to tell layouts apart until one is opened.

**What comes first on a phone.** Measured on Decide's Answer tab at 390 × 844, with the Send bar's top at y 777:
- **Mock-ups first, as drawn:** Look first at y 423 to 579, "3 options" at y 593, and option A from y 617, its label and explanation above the bar.
  - No option's picture is on the first screen: A's start at y 823, under the bar, and B at y 933.
  - Look first's first row opens the viewer, and its Next goes on through every option's pictures, so the first screen still reaches each picture.
  - "3 options" above A says the others are there. The one option on the first screen is the recommended one, though answering still takes an option and Send.
- **Options first:** A shows whole, its pictures ending at y 755, just above Send; B starts at y 763, under it, and Look first at y 1375, a screen and a half down, where the review found the links.
- **Look first as one row of two chips** gains nothing. A host is never shortened (F1), so in a half-width chip it wraps to two or three lines, Look first is 111 pixels tall against 156, and A's pictures start at y 778, at the bar's edge. It is not drawn.
- Neither order keeps all the options on the first screen, with pictures or without: before slice 4, with no pictures, B starts at y 866.
- **Recommended:** mock-ups first for a decision with looks, since the choice is made from them, the owner asked for them to be clear, and they lead into every picture; options first when a decision has none.

**2c's scope.** `looks` (#2) and an option's `look` (#7) are additions to the 2c plan. Without them, the look step can still show where links open (#6), the whole trade-off (#4) and labelled evidence (#9), and raisers can use the wording in #3. A web-only Look first that lifts a context's first paragraph starting "Look first:" is possible in the look step, but it turns a habit of writing into a hidden interface and helps no other raiser.

## What the card never does

- Answers from a picture: an option's pictures and See link sit in its card under a line, outside the text that chooses, and the viewer and Compare have no option, Choose or Send.
- Favours the recommended picture: every thumbnail the same size, each option's in the raiser's order and the options in theirs, the word badge.
- Folds what to look at, or puts it behind Details.
- Lets a label say where a link goes, or shortens a host.
- Leaves out a look or a picture without saying so: a card counts a look it cuts, and a strip past five shows four and "+N".
- Loads another server's image, frames a mock-up page, or fetches previews of links.
- Adds noise: no coloured frames, shadows on pictures or animation, and one primary, Send (R110, R122).
- Recolours a picture: the pages' wireframes are drawn in the palette, and Baton shows a real screenshot as it was taken.

## For the coordinator: R127's words this proposal changes

Three phrases in R127 differ from this proposal:
- Slice 4's "a picture beside each option": each option's pictures sit inside its card, under its text, one or a strip.
- "125 px pictures": the drawn size is 128 × 80, and the ruling on pictures' size sets 96 × 60 and the plan's chips beside it.
- On a phone, "one compact row of chips above the options, so the options stay on the first screen": Look first is a row per look, since F1 and F2 (hosts never shortened, labels in two lines). No order keeps the options on the first screen, and B starts at y 866 even before slice 4. The ruling on what comes first on a phone replaces it.

## The critique and what became of each finding

| Finding | What it found | What became of it |
|---|---|---|
| F1, blocker | No tile, row or See link showed where it goes, so a label could pass off any address as a local mock-up | Fixed. Every tile, row and See link shows the parsed host and port in mono, then where it opens. A remote host (`previews.example.com`), a private one and an address with user information, shown as `other.example`, are drawn. The proposal parses with `new URL`, refuses user information in `looks`, and uses `LINK_REL` |
| F2 | Phone chips ran off the screen at an 80-character label | Fixed. The rows shrink (`min-width: 0`), the label wraps to two lines and then ends with …, and the host is on its own line. The edges screen draws an 80-character label |
| F3 | On a phone, only the recommended option shows above Send | A ruling, with both orders measured on Decide's Answer tab. Drawn: "3 options" above the first option and one row per look, with no note under them |
| F4 | The option grid dropped the blend's subgrid, so labels moved with long keys | Fixed on both pages: the option cards pass the mark column through, so each label, and each option's pictures or See link inside its card, start at one x. Drawn with the keys A, ONEPAGE and STEPS3 |
| F5 | The tags read as if the plans already had these pieces | Fixed. The tags say "plan addition" and name the fields. The proposal uses a decision-only `looks`, says what the `EvidenceRef` alternative costs, states where a picture lives and the amend case, and draws the being-made, redacted and too-large states |
| F6 | Decide's inline card, where the owner answers on a phone, was not drawn, and a card cuts evidence to 3 | Fixed. The phone page is Decide's Answer tab with the card inline. A card keeps looks before evidence and says "1 more to look at" when it cuts one, and an option's `look` is a look's number plus a fragment |
| F7 | `decision.html` and `decision-phone.html` drew Details collapsed, against R99 | Fixed in the blend: both draw the context open under "Why this is asked" and an explanation under each option, and the phone folds it past six lines behind Show all |
| F8, nit | "Only on the computer that serves it" was wrong for private addresses, and one note covered every chip | Fixed: the wording follows the host's kind, per row (shortened on a phone row, with the whole phrase in the ↗ link's name), and the phone's shared note is gone. From slice 4 each phone row has ↗ for the live page |
| F9, nit | Pictures on every option double the options' height, and wireframes show more than a real thumbnail | Material for the ruling: pictures inside the card add one 122-pixel row to an option whatever their number, crops with captions, and a real screenshot drawn at 128 × 80 beside a crop |
| F10, nit | An option tile showed no keyboard focus | Fixed in `blend.css`: `.opt:has(input:focus-visible)` draws the focus ring, and `.opt:has(input:checked)` the chosen state |
| F11, nit | The viewer's behaviour, alt text and provenance were unstated | Fixed: one close per view, `aria-describedby` on the note, the keys and focus stated, the set named, the raiser's alt text, who attached it and when, Actual size and the background |
| F12, nit | Two phone targets were under 44 pixels | Fixed in `blend.css`: links in a card's facts and evidence, its key and short crumbs are 44 pixels on a phone |
| F13, nit | Repeated meta lines, a hover on the whole tile, and the overview's wording | Fixed: one meta line per tile, the hover on the thumbnail and the label only (the whole tile before slice 4, where the whole tile is the link), and the overview describes the phone page as drawn |

## The second critique: pictures inside the cards

A critic read the cards with each option's pictures inside them, and found no blockers: nothing a person does on a picture chooses an option. These are its eleven findings, five should and six nits.

| Finding | What it found | What became of it |
|---|---|---|
| G1, should | On a desktop, three options with pictures do not fit above Send, and the size ruling did not say so | Fixed. The ruling on pictures' size gives the first screen at 1440 × 900 and 1280 × 800 for each size, with where C's label lands, and the trade: columns across the options rather than one beside them. The fifth view draws C's card at 128 × 80, at 96 × 60 and as the plan's chips. Measured, 96 × 60 does not bring C's label above Send at 1440 × 900: it lands at y 825 to 847, cut by the bar at 838 |
| G2, should | On a phone, the recommended order puts no option picture on the first screen, and R127's phone bullet no longer holds | Fixed. The phone ruling states it, and that Look first's first row opens a viewer that reaches every picture (G3). The one-row Look first is measured and not drawn: the hosts wrap to two and three lines and A's pictures still start at the bar's edge. "For the coordinator" lists all three R127 phrases, and that the phone bullet does not hold before slice 4 either |
| G3, should | The viewer's end of a set was unsaid, and a phone needed a round trip per option | Fixed. The viewer steps through all of the decision's pictures in the card's order, mock-ups first; at the end of a set Next names the next, "C's pictures". The phone's third screen draws the last of B's pictures with that Next. Closing returns the focus to the picture showing, so the card is back at that option |
| G4, should | Like beside like in Compare rested on the raiser's order | Fixed. The raiser gives every option the same views in the same order with the same captions; the drawn cards do ("On a desktop", "On a phone"). Compare opens the second side at the same caption, else the same number, else its first, and Step together, drawn on both pages, keeps the sides on the same caption. Three panes stay a question for slice 4's contract, against AD-10's two images |
| G5, should | Captions could be 40 characters, but about 16 fit | Fixed. A caption is up to 24 characters, names the view, and wraps to a second line rather than being cut; 128 pixels hold about 21 characters on a line and 112 about 18. The viewer and Compare show it whole. "Progress line on a phone", 24 characters, is drawn on the desktop's fifth view and the phone's edges |
| G6, nit | Every thumbnail was a Tab stop | Fixed. Each strip is one stop with a roving tabindex, on both pages; ← and → move along it, and Enter or Space opens the viewer |
| G7, nit | The phone viewer's strip shrank its thumbnails under 44 pixels | Fixed on both pages: the thumbnails keep their size and the strip scrolls, centred when it fits, with the current one in view. The phone's seventh screen draws a strip of eight |
| G8, nit | A phone's screenshot sat small in every 16:10 frame | Fixed. The phone pictures are tall, as a 390 × 844 screenshot is. A thumbnail shows the top of a tall picture across its width, and the viewer and Compare show it whole at its own shape; on a phone, Compare sets two tall pictures side by side |
| G9, nit | "+1" took the place of the fifth picture | Fixed. A strip shows five when there are five, and four and "+N" past five, so "+N" never stands for one picture. C shows all five; the edges draw eight as four and "+4" |
| G10, nit | Compare's menus used the radio's round mark, and the open menu was not drawn | Fixed. Each side's button and menu name an option by its key in plain mono text. The desktop's third view draws the menu open, "Show option", with "Showing" and "On the left" in words |
| G11, nit | A comment gave old sizes, and the alt text had no field | Fixed. The comment on the real screenshot gives 128 × 80 and 96 × 60, and the phone page's unused copy of it is gone. Each picture has an optional `alt`, else its caption with the option's label |
