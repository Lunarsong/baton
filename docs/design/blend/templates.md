# Templates in the blend: the written layouts

The templates pages are written here as layouts, in the manner of [`look-step-layouts.md`](../../phase-2/look-step-layouts.md), rather than drawn. They are the layout spec for slice 4's UI builder beside `attach.html`, `decision-pictures*.html` and `lint.html` ([plan, section 6](../../phase-2/slice-4-plan.md#6-ui)), and the screenshot pass sets each built view beside its paragraph here. Each paragraph names the blend page or kit part whose frame it takes and lists its regions in order. Every text takes a role from the look step's table, every colour is a token and every control is the kit's. What every page shares (the frame, the title row, Fields, long text, a refusal, forms, loading and error) is as `look-step-layouts.md` gives it.

What holds on every view:
- **One primary per view** (R92): Edit on a template, Save version on the editor, Approve on a proposal's card, Create ticket on New ticket. Activate, Retire, Diff, Reorder and Use a template stay quiet.
- **Nothing is approved from a row** (R64): a proposed version opens its card, and only the card approves.
- **Who may change a template** is `templates.editors`: human members, or admins when the workspace's config says so. Anyone else, and every agent, sees each page read-only; agents propose through the API (`template.propose`), never on these pages.
- **Targets** are 32 pixels with a mouse and 44 on a phone or touch (R129).

## Pages

**Templates** (`/w/:ws/templates`), linked from the app bar's Manage and from New ticket's picker ("Manage templates"). Team's toolbar and table (`team.html`):
- The title row: "Templates", the workspace under it in the meta role. No primary on the list; New template is a default button at the row's end, for editors only.
- A panel of rows (`.tbl` with `.trow`, the head row in the table head's role), one per template key, newest change first:
  - Name (the key in mono after it) and its target in the meta role ("a ticket of type bug", "an entry of type hand-off", "a decision");
  - Active version ("v2", or "v0 · built in" for a seed nobody has changed);
  - a badge when a version waits: "1 proposed" in the warning tone, which opens the proposal's card;
  - Last change (who and when);
  - the row opens the template.
- A retired template's row is muted, with "Retired" in words, under the live ones behind a "Retired (2)" disclosure.
- Empty is impossible, since the six seeds are always listed; a list that cannot be read shows the inline error state.
- On a phone each row is a small card: the name and key, then the target, the version and the badge on one meta line.

**A template** (`/w/:ws/templates/:key`). The ticket page's two columns (`ticket.html`), the main column first:
- Crumbs (Templates › the key), the template's name as the page title, and its facts line in the meta role: the target, "v2 active", who activated it and when. At the row's end: Edit, the one primary, for editors; then Retire… (danger words in its dialog) and Use this template, both default buttons.
- **Fields**, a panel holding a table: Name (mono), Type (text, string, number, enum with its values as chips, URL, revision, table with its columns, checklist), Required ("Required" in words, or nothing), and the marks "Human only" (`writable_by: human`) and "Can't change once set" (`immutable`) as `.perm` chips. A checklist field's row expands under it into its items, each a line in body text with its done-when under it in the meta role, prefixed "Done when", so a reader sees what each item asks before the ticket exists (F7).
- **Sections**, a panel listing each `##` heading the notes or body must have, in order, "Required" in words where it is, and its hint in the meta role.
- **Preview**, a panel showing the create form as New ticket will draw it with this version: the fields in order with their hints, the sections as the description's headings, and the checklist's items as 2c's items with their done-when. It is read-only and sends nothing. On a phone it folds behind "Show the preview".
- **Versions**, the side column's panel: one row per version, newest first, with its state as a badge (active in the success tone, proposed in the warning tone, retired muted), who made it and when, and for a proposed one the agent and its reason. Each row's Diff opens the version against the active one in the kit's `Diff`, in a dialog on a desktop and a full screen on a phone. Activate, on an older or proposed version, is a small default button for editors, and asks in a dialog naming what changes ("Tickets created from now on use v3. Tickets already created keep v2").
- On a phone one column: the title row, Fields, Sections, Versions, then the folded Preview.

**Editing a template** (`/w/:ws/templates/:key/edit`, and New template). One column of the overview's Fields, at most 720 pixels wide, as `look-step-layouts.md` gives a form:
- Name, and Target as two selects (a ticket, an entry or a decision; then its type).
- **Fields**, a group whose legend is a sub-heading. Each field is a row of fields on `--surface-2` with `--radius`, as the raise form draws an option: Name (mono), Type, its type's own fields (Max for text, Values as chips for an enum, Columns for a table), then Required, Human only and Can't change once set as drawn check boxes. Each row's Move up and Move down are the kit's `Reorder`, and Remove a small ghost button. Add a field is a default button with its "+" after the last.
- **A checklist field's items**, inside its row: each item's text, and its Done when under it with the hint "What must be true for this item to count as done; agents read it before they start", each item with `Reorder` and Remove, then Add an item.
- **Sections**, a group: each a row with its heading, Required and its hint, ordered with `Reorder`, then Add a section.
- **What changes**, a panel under the groups: the kit's `Diff` of this draft against the active version, live as the draft changes.
- The foot: Cancel, then Save version, the one primary, with "Activate it now" as a drawn check box before it, ticked by default. A version is never edited once saved; Save makes the next one.
- **Refused:** `template_invalid` as the kit's notice at the form's top, each problem linking to its row (a field name that clashes with the workspace's config field of another type, an enum with no values, a checklist item with no text). `version_conflict` (another version was saved meanwhile) shows the notice with "See what changed", which opens the `Diff` of the newer version against the draft.
- On a phone the rows stack their fields, and each row's `Reorder` and Remove share a line under it.

**A template proposal** (`/p/:key`). `look-step-layouts.md`'s proposal card, unchanged in frame:
- Crumbs (Decide › Approve › the key), "Bug report, version 3, proposed by coord-1" as the title, and its facts line: the workspace, when, and "against v2".
- The card, in order: the proposer's reason in body text; a stale proposal (the active version moved since) as the kit's warning notice, "v3 was proposed against v2; v4 is active now. Deny it, or ask for a new proposal"; the version as the template page's Fields and Sections panels, read-only; the kit's `Diff` against the active version, "And n more changes" under it when it is long; whether approving also activates it, in words; "The body as JSON", a disclosure; Approve and Deny.
- The Send bar docked at the card's foot, Approve the one primary; once sent, the outcome notice and the step on, as on any proposal.
- On Decide's Approve tab the row says "Template · Bug report v3" and opens the card; nothing is approved from the row.

**An allow-list proposal** (`/p/:key`). The same card:
- the title "Allow a container path, proposed by impl-1"; the reason; the rule it would let through, by its id and name ("r1 Home-directory paths"), never a matched text from a write;
- the entry as the Lint page's Allowed row draws it: the literal or the pattern in mono, its kind and its reason;
- a warning notice where the entry is wide ("This pattern allows any path under /srv; a narrower one is safer"), and, for a pattern that would allow a secret's shape, the refusal Baton gives instead (no allow entry covers `token-baton`);
- Approve and Deny, Approve the one primary in the Send bar.

**Choosing a template.**
- **New ticket** (`/w/:ws/new`): above Title, "Template" as a select listing the active templates for tickets, "None" first, with "Manage templates" as a link beside it. Choosing one fills the form: its fields join the form in the template's order with their hints, required ones marked "Required" in words; its sections go into Description as headings; a checklist field shows its items with their done-when under "Items this ticket starts with", each removable before Create. Changing the template asks first if anything was typed ("Replace what you typed with Hand-off's fields?"), and keeps Title. `required_fields_missing` shows the kit's notice at the top, naming each field and each section (`section: Steps to reproduce`), and marks each in place.
- **The entry composer:** "Use a template…" in the composer's Entry type menu, after the types, opens a menu of the active entry templates for that type; choosing one puts its sections into the text as headings and its fields under the text as the overview's Fields. Without templates for the type, the item is absent.
- On a phone the select is full width and the composer's menu rises from the foot.

## The kit's two parts

**`Reorder`** (to 2d's plan's spec, built here first, 2d's workflow editor uses it): each row it orders carries Move up and Move down, small ghost icon buttons with their words as labels ("Move Steps to reproduce up"), and the row's handle area takes Alt+↑ and Alt+↓. Each move is announced through `aria-live` ("Steps to reproduce, 2 of 4"). The first row's Move up and the last row's Move down are disabled, not hidden, so the row keeps its shape. There is no drag-only path. On a phone the two buttons are 44 pixels and sit at the row's end.

**`Diff`** (to 2d's plan's spec; a proposal's card draws a template's changes with it, and a list of a config's changes a text's lines): a panel whose lines are in mono, each marked + or − in words for a screen reader ("added", "removed") as well as by tone (`--success-bg`, `--danger-bg`). A changed field shows as its old line then its new one; unchanged parts fold to "3 unchanged fields". Two columns on a desktop, before and after; one on a phone, each change's old line over its new one. "And n more changes" ends a long diff with Show all.

## Loading, empty and error

As `look-step-layouts.md` gives them: the skeleton of each page's own frame while it loads; an error in the overview's empty-state frame with Try again; a list that cannot be read never says it is empty. A template with no fields and no sections is allowed, and its panels say "No fields" and "No sections" in the meta role.
