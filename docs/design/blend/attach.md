# Slice 4 in the blend: attachments, pictures, the lint and redaction

Four pages draw what slice 4 adds that a person sees, in the blend and with the kit as the look step built it, and [`templates.md`](templates.md) writes the templates pages as layouts. Together they are the layout spec for slice 4's UI builder, set beside each built page in the screenshot pass ([plan, section 6](../../phase-2/slice-4-plan.md#6-ui)).

- `attach.html`: a ticket with attachments, on a desktop and, below 700 pixels, on a phone.
- `decision-pictures.html`: a decision's own page with pictures, on a desktop.
- `decision-pictures-phone.html`: Decide's Answer tab on a phone, the card inline, where the owner answers.
- `lint.html`: the admin views, the Lint page and Redact…'s dialog, kept plain.

Open each in Slate or Graphite, light or dark, with the Mock-up control at the end of the page, or by link: `attach.html?p=b&t=dark`. Every page works at 1280 × 800 and at 390 × 844. The pictures are wireframes drawn in the palette, so a page holds in every palette and theme; Baton shows a real screenshot as it was taken, with no frame, shadow or animation on it (R110, R122).

What holds on every page:
- **One primary per view** (R92): Move on the ticket, Send on a decision, Next once sent, Ask on the raise form, Add a rule on the Lint page, a dialog's own word. Upload, Cancel, Compare, Scan and Redact… stay quiet.
- **Nothing is answered from a picture** (R53, R64): a picture opens the viewer, and the viewer and Compare hold no option, Choose, Send or Move ([section 4](../../phase-2/slice-4-plan.md#4-guards-and-authority), `ui_picture_never_answers`).
- **Images come from Baton's own address only** (R38): an `attachment:` reference renders its thumbnail, and any other image stays the link "image: alt (host)".
- **Targets** are 32 pixels with a mouse and 44 on a phone or touch (R129).

## attach.html: a ticket's attachments

PA-9, the gift card codes in the order email, in `ticket.html`'s frame. It draws [section 6](../../phase-2/slice-4-plan.md#6-ui)'s Paste, Inline, Gallery, the viewer and Compare, and [section 2](../../phase-2/slice-4-plan.md#2-operations)'s evidence references.

1. **The ticket.** The composer pasting a screenshot, its `UploadChip` under the text with its progress and Cancel; on a phone its toolbar keeps one row, the rarer buttons under More formatting. A note with a picture inline, at most 400 pixels wide, beside an image from another server that stays a link; a question with a picture; the description's one-line image chip, so C4's six lines hold; two entries citing attachments as evidence; and the gallery under the activity, so the summary and the activity keep the first screen (S8).
2. **The composer, upload by upload.** Uploading; checking, while the lint reads the file outside the lock ([section 4](../../phase-2/slice-4-plan.md#4-guards-and-authority)); stored, the reference inserted at the caret so undo takes it out, and a file the posted note no longer cites, or a discarded draft's, withdrawn (ruling 32); the preview; refused by the lint, with the rule and the fix; refused by type and by size (415, 413); the store not answering (`storage_unavailable`), with Try again; a file dragged over; and, before the ticket exists (New ticket), the picture kept in the browser under its chip, "Kept in this browser until you create the ticket", with Remove, its reference in the text at once and drawn in Preview from the browser's copy; Create makes the ticket, sends the picture and points the description at it (BAT-64).
3. **The description.** Pasting while the summary is edited, since the description is the same shared editor; its six lines with a one-line chip for each picture; and Show more, each picture at its thumbnail's size.
4. **The gallery.** Filtered to images; the tiles that cannot show keep their size: on its way, redacted with who and when and its name read as the marker, and no preview, for a picture past 50 megapixels or one that cannot be drawn, which opens the file; the viewer's own upload that nothing cites, with Withdraw for 24 hours (ruling 32); an archive's tile saying what was linted inside it (names, text and image metadata); text and archives by kind and size; metadata chips; "Used in note #12"; Show 16 more; none yet; and could not be read, with Try again. Two columns on a phone.
5. **The viewer.** One of PA-9's pictures at its own shape, the set's strip under it, ← and → through the set, one close, who attached it and when, where it is used, Actual size, and a light, dark or checkered ground. On a phone it fills the screen, with Back to PA-9 as its one close, then Previous, Compare and Next, as on the decision's phone page; Compare does the same.
6. **Compare.** Before and after side by side, each side's menu picking any of the ticket's pictures (AD-10); and the slider, a `role="slider"` divider that arrow keys move, on a checkered ground. Overlay is its third mode.
7. **An attachment as evidence.** Citing one from Cite an attachment…; Verified with nothing cited, refused before it is sent as the server would refuse it (`evidence_required`); and the posted status, its attachment shown by kind, a small picture, name and size, never an address.

## decision-pictures.html: pictures on a decision

PA-D8, where the gift card field goes at checkout, and PA-D12, whether the refused-code message is clear enough. It draws [section 2's pictures on decisions](../../phase-2/slice-4-plan.md#pictures-on-decisions-added-2026-10-26) and section 6's pictures on a decision card, as the owner chose them on `decision-visuals.html` (R132, R133).

1. **The card.** Look first's two mock-ups on 2c's tile (its kind, its label and its host), each with its 96 × 60 picture where 2c's tile has the kind's icon; the picture opens the viewer, and the label the live page with its host. Then the context, with a picture as a one-line chip (R416). Then "3 options", each option's pictures inside its card under a hairline, on the page's ground: A's three, B's four, and C's six as four and "+2". The same views in the same order ("On a desktop", "On a phone", "Code refused", then each option's own), so the strips line up as columns. Add picture under the comment; the recommendation under Details; Send docked.
2. **A picture open.** C's third, "Option C · 3 of 6", the set's strip under it, and "To answer, close this and choose on the card." The viewer steps through every picture of the decision in the card's order.
3. **A question with an image.** The question stays plain text; its pictures are chips in the context, which comes first, above the options, since PA-D12 has no looks. B chosen, a comment, and the answer's pictures under it: one stored, with Remove, which withdraws it since nothing cites it before Send (ruling 32), and one uploading; Send waits for the upload and says so (ruling 22).
4. **Answered.** The card once sent, the comment as written with its pictures under it, and Next; the answer as kept on the decision's page; and the decision entry on PA-21, its pictures copied with the answer (I13).
5. **Raising one with pictures.** 2c's form, with Blocks and About tickets side by side, and the picture parts slice 4 adds: each option's Add pictures, each picture with its caption field and a "…" menu for its order and alt text; a picture uploading; the look's picture; `invalid_reference` for a picture on a ticket the decision neither blocks nor is about (ruling 18), naming the field and the fix; a picture whose ticket leaves Blocks and About tickets before Ask, flagged in place; and removing a picture or Cancel withdrawing what the form uploaded (ruling 32).
6. **Decide's rows, and pictures that cannot show.** Rows saying "2 mock-ups · 14 pictures" and "2 pictures". On its way, Redacted with who and when, and No preview, each keeping its place and size; long keys keeping labels and strips at one x; a 24-character caption wrapping to a second line; and eight pictures as four and "+4".

Compare for two options is drawn on `decision-visuals.html` (its third view) and `decision-visuals-phone.html` (its fourth screen), and the build takes it from there.

## decision-pictures-phone.html: answering on a phone

Seven screens of Decide's Answer tab at 390 × 844, the same two decisions.

1. **The first screen.** PA-D8 inline: the question, Look first's rows above the options (R133), each 2c's row with the look's picture where its icon was and the kind in words, "3 options", and A's text above the Send bar.
2. **Further down.** B chosen, its card on the accent's edge while its pictures keep the page's ground; each strip, 112 × 70, scrolls sideways and runs to the card's edge, so the picture it cuts says there is more; Add picture; the context's chip.
3. **A picture open.** The last of B's, full screen, with Back to the card, its strip, Previous, Compare, and Next named "C's pictures".
4. **A question with an image.** PA-D12, whose context with its two chips comes above the options, first since it has no looks; each chip is a 44-pixel target and its line grows to hold it.
5. **Answered with pictures.** B chosen, the comment, one picture stored with Remove, which withdraws it (ruling 32), and one uploading, and Send waiting: "Waits for the upload to finish."
6. **The context's picture open.** A phone's screenshot filling the stage's height, "Why this is asked · 1 of 2".
7. **Sent.** The comment and its pictures, then Next, with the tab's search and Filters kept under it (R141).

## lint.html: the lint and redaction

The admin views, in Team's frame as `look-step-layouts.md` gives Grants and Server admin: a title row, then each list a panel of rows, its actions small and quiet at the row's end. Nothing shows the text a rule matched. It draws section 6's Lint and Redact…, [section 2](../../phase-2/slice-4-plan.md#2-operations)'s `lint.check`, `lint.scan`, `lint_rule.*`, `lint_allow.*` and `redaction.plan` and `.apply`, and [section 4](../../phase-2/slice-4-plan.md#4-guards-and-authority)'s redaction.

1. **The Lint page** (`/w/:ws/admin/lint`), with Lint in the app bar's Manage after Grants, for admins. This workspace's rules, literal or RE2, one Confidential, so agents see only its id; Allowed, with an agent's proposal waiting for approval and Review, and secrets that never pass; Try a text, which keeps nothing; Scan over text and attachments, each hit a place, a field (or a file's line), characters and a rule, with Redact…; and Baton's fourteen rules, always on and read only, among them a picture's location and a picture inside a picture's metadata. On a phone each row is a small card.
2. **Adding a rule.** The dialog: Kind, Pattern, Confidential, Why, and Add rule; and a pattern that does not compile (`lint_pattern_invalid`), refused at the top with the fix.
3. **Redact….** For a span: every place it is kept by count and name, the same words elsewhere to add, the reason that becomes the marker, what Baton cannot reach, and the word `redact` typed to confirm; its one button in the danger's words names what it does. For a file: its bytes and thumbnail go and its name and metadata read as the marker, as D6 gives it; every attachment with the same bytes, the decision picture and the note that show it, each keeping its text and showing "Redacted" in the picture's place, and the events that carry its name. Then applying, done, and refused when the text changed after the plan was read (`version_conflict`).
4. **What a redaction leaves.** The note with the marker in place of the words. A redacted file keeps its tile in `attach.html`'s gallery, and a redacted picture its place in `decision-pictures.html`'s strip.

## The kit's new parts

In `slice-4.css`, which only the four pages load, after `blend.css`, so no other page changes and `blend.css` stays as every page shares it (R143; [section 6](../../phase-2/slice-4-plan.md#6-ui), R52):

| Part | Classes | Drawn on |
|---|---|---|
| `Thumbnail` | `.pic-shot`, `.pic-fr`, `.pic-cap`; `.sm` at 96 × 60; `.off` for a picture that cannot show; `.more` for "+N" | Every page |
| `PictureStrip` | `.pic-opts`, `.pic-card`, `.pic-row`, `.pic-strip`: one Tab stop with a roving tabindex | `decision-pictures*.html` |
| `ImageViewer` | `.iview` on a desktop, `.iview.full` on a phone; `.iview-strip`, `.iview-steps` | `attach.html` 5, `decision-pictures.html` 2, the phone page 3 and 6 |
| `ImageCompare` | `.icmp-stage`, `.icmp-pick`, `.icmp-slide` and its handle | `attach.html` 6 |
| `UploadChip` | `.upchips`, `.upchip`, `.refused`; `.drop-over` | `attach.html` 1 to 3, `decision-pictures*.html` |

With them: the one-line image chip (`.img-chip`), a picture in rendered markdown (`.prose .md-img`), an attachment cited as evidence (`.att-ref`), the gallery (`.gallery`), an editable picture (`.pic-edit`, `.pic-remove`, `.pic-add`), the redaction plan (`.redact-places`) and the marker in place (`.redacted`).

## Where the drawing reads the plan

For the critic and the coordinator to accept or change:
- **The pictures' size** is 128 × 80 on a desktop and 112 × 70 on a phone, one kit value (R148; [ruling 20](../../phase-2/slice-4-plan.md#12-rulings-needed)).
- **Where the context goes.** Every decision's context shows above its options (R416): after Look first when it has looks, as PA-D8's (`decision-pictures.html` 1 and the phone page's 1 and 2), and first when it has none, as PA-D12's (`decision-pictures.html` 3 and the phone page 4). The recommendation and the evidence follow the facts under Details. The context stays open (R99).
- **One responsive page for a ticket's attachments.** `attach.html` is laid out for 1280 × 800 and for 390 × 844. The photo picker is the phone's own; the toolbar's Image button opens it. A photo picked or dropped is drawn again in the browser before it uploads, so its location, camera details and any picture inside its metadata stay behind, and the server's refusal of them is never met from the web ([ruling 33](../../phase-2/slice-4-plan.md#12-rulings-needed)).
- **The lint page holds redaction.** `lint.html` draws the dialog in each state.
- **Lint joins the app bar's Manage**, after Grants, for a workspace's admins, as Config and Grants do.
- **Overlay** is drawn as Compare's third mode, though it is the first cut line ([section 11](../../phase-2/slice-4-plan.md#11-risks-and-cut-lines)).
- **Templates are written, not drawn.** [`templates.md`](templates.md) writes their views as layouts, in the manner of `look-step-layouts.md`: the templates page, a template with its fields, checklist and sections, the editor with `Reorder`, versions with `Diff`, the template and allow-list proposals on the follow-up's card, and the picker in New ticket and the composer.
- **Look first is 2c's tile** with the look's picture where its icon is. Its styles stay page-local in `decision-pictures.html` and the phone page; the built card takes 2c's tile and adds the picture.
- **Storage on Server admin is written, not drawn** ([ruling 35](../../phase-2/slice-4-plan.md#12-rulings-needed)). On `/admin`, as `look-step-layouts.md` gives Server admin: a line under the title row in the meta role names the store and, for the disk store, its free space against the floor ("Disk store · 182 GB free · uploads stop under 5 GB"); the Workspaces table gains a Stored column, each workspace's stored bytes against its quota ("2.1 GB of 10 GB"), in the warning tone past 80 percent. A workspace's admins see their own line on its Config page, under the version line.
