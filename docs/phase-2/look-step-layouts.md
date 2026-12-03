# Look step: the written layouts

The pages and dialogs the blend does not draw, each written to the blend's kit (look step plan, section 4.3). Each paragraph names the blend page or component whose frame it takes and lists its regions in order. Every text takes a role from section 3's table; every colour is a token; every control is the kit's. A state the paragraph does not name follows section 4.2's order: the type roles, the overview's Components and Empty states, then this paragraph. B4 writes them at the contract; the coordinator accepts them with it. Each page is captured in all four looks at 1280 × 800 and 390 × 844, and a critic reads each capture against its paragraph.

**What every page here shares.**
- **The frame:** the app bar the blend draws on every page, then `.page.narrow` (at most 1,240 pixels wide, 24 pixels above and 32 at the sides; 16 on a phone).
- **The title row:** `.titlebar`. The page's name in the page title's role (22 / 28, 800); the workspace or the page's one line under it, in the meta role (13 / 18, `--text-muted`); its controls at the end, the view's one primary last.
- **Fields:** the overview's Fields. The label in the field's label role (13, 700), the control 36 pixels high (44 on a phone or touch) on `--surface` with its `--border-strong` edge and `--radius-sm`, and the hint under it in the meta role. On a phone, field text is 16 pixels.
- **Long text:** the composer's form as `blend.css` draws it in use (Write and Preview on the soft track, then the editor's toolbar, then the text).
- **A refusal:** the kit's notice (`.notice.danger`) at the top of the form or section it refused.
- **Forms:** one column of fields, at most 720 pixels wide. The foot is right-aligned, its secondary first and its one primary last; on a phone the foot's buttons share the width.
- **Loading and error:** the skeleton of the page's own frame, and the error state named under "Loading and error states" below.

## Pages

**Setup, sign in, an invitation, a password reset** (`/setup`, `/login`, `/invite`, `/reset`). A dialog's panel, centred on `--bg`, with no app bar and no scrim: the overview's `.dialog` (460 pixels wide, `--radius-lg`, `--elev-3`, `--surface`).
- Its head: the brand's square and "Baton" as the app bar draws them, then the page's name in the dialog title's role (19 / 26, 850).
- Its body, in order:
  - a notice where the page has one (a session that ended, "Wrong handle or password.", "This link is no longer valid.") as the kit's notice;
  - the fields the page asks for (Handle, Display name, Password and its repeat), each in the overview's Fields;
  - the one primary (Sign in, Create operator, Set password and sign in), the width of the panel;
  - sign in's line "Forgot your password? Ask an operator for a reset link." in the meta role.
- Under the panel: a link where the page offers one ("Sign in instead") and Setup's footer line ("There is no default password…"), both in the meta role.
- On a phone the panel spans the screen less the 16-pixel gutters and stays at the top, since it is a page, not a dialog rising from the foot.

**Home, the workspace list** (`/`). Team's panel and rows (`team.html`'s Waiting for you, `.panel` with `.wait-row`), with the workspace tile.
- The title row: "Workspaces", with "Signed in as …" under it.
- What waits on the viewer, when anything does: one quiet line under the title ("2 wait on you: 1 decision, 1 approval · Decide"), in body text with Decide as a link. It is never a count or a button.
- One panel holding a row per workspace, each a link to its board, 68 pixels high at least:
  - the workspace's tile (`.ws-tile`), then its name in the card title's role (15 / 21, 700) with its key in mono after it;
  - under them, the meta line: open tickets, access and roles, in words.
- No primary action on the page.
- Empty: the overview's empty state, "No workspaces yet.", with where to go (Server admin for an operator, the handle to give an admin otherwise). A list that cannot be read shows the inline error state, never "No workspaces".

**New ticket** (`/w/:ws/new`). The title row ("New ticket", the workspace under it), then one column of the overview's Fields, in order:
- Title, an input with its characters left in the hint;
- Goal and Description, each the composer's form, Description the taller;
- one row of three selects (State, Type, Priority), one per row on a phone, Priority's hint under it;
- Labels, each a drawn check box (`.check`) whose text is the label with its small square (`.lab`);
- Assignees, each a drawn check box with the person's or agent's face and handle, "Agent" in words where the handle stands alone;
- the foot: Cancel, then Create ticket, the one primary.

**Raise a decision** (`/w/:ws/decide/new`). The same frame: the title row ("Ask for a decision", with its line on what it blocks), then:
- Question;
- Options, 2 to 6. A group whose legend is a sub-heading (15 / 22, 700). Each option is a row of fields on `--surface-2` with `--radius`:
  - its key as the option's key mark (`.mark`, mono, 12 / 16, 600) with "Change key" and Remove as small ghost buttons;
  - Label, Trade-off and Explanation;
  - Add an option, a default button with its "+", after the last.
- Recommendation and Why.
- Three sections, each headed in the section title's role (17 / 24, 750):
  - "Who answers": Addressed to; Kind, with "What each kind allows" as a link; Urgency;
  - "If nobody answers": the default, the deadline and what happens then;
  - "Context and links": Blocks, Context (the composer's form), Evidence.
- Needs ratification, a drawn check box with its line.
- The foot: Cancel, then Ask, the one primary.

**Approve** (`/approve`). Section 4.3's default names Decide's Approve tab rows, but the route is where a person types a connection's code; the Approve tab's rows are on Decide, drawn in `decide.html`. So:
- the title row ("Approve a connection");
- the lead paragraph in body text, muted;
- one form, at most 480 pixels wide: the code field in the overview's Fields (its placeholder "XXXX-XXXX", its hint "Letters only…"), and Continue, the one primary, beside it on a desktop and under it on a phone;
- a code that matches nothing, or too many tries: the kit's notice under the form, neutral or warning, never danger.

Once a code is read, the page takes the request card's layout below.

**A request's card** (`/approve/:id`, and `/approve` once a code is read). `decision.html`'s frame, with the request card `decision-phone.html` draws on its Approve screen.
- Crumbs (Decide › Approve › the host), then the request as the page's title in `.d-head`.
- The card (`.dcard`), in order:
  - the request's facts (`.rq-facts`): agent, host, workspaces and roles, permissions, how it came in, when it expires;
  - the warnings in one box (`.warnbox`): its count on `--warning-bg`, then each warning a drawn tick with its words;
  - the permissions to grant (`.perm-set`), each a drawn check box;
  - what a powerful permission gives, in words (`.conseq`);
  - Approve and Deny as a pair of pressed buttons, and Deny's reason when chosen.
- The Send bar docked at the card's foot (`.sendbar.docked`) with its progress rule. Approve is the one primary; Deny takes the danger tone when chosen.
- Once sent: the outcome as the kit's notice (waiting for the device, collected, denied, expired). Then the step on (`ApproveNext`, a filled primary naming the next item, or the way back to Decide), then "Approve another connection" as a ghost button.
- On a phone: `decision-phone.html`'s Approve screen.

**A proposal** (`/p/:key`). The same frame as a request's card.
- Crumbs (Decide › Approve › the key), the proposal as the page's title, and its facts line in the meta role.
- The card, in order:
  - the proposer and why, in body text;
  - a stale or gone proposer, as the kit's warning notice;
  - the diff as a panel (`.panel`), its lines in mono marked + and − on `--success-bg` and `--danger-bg` as built; two columns on a desktop, one on a phone, and "And n more changes" under it when the page holds only some;
  - the permissions it lists, as `.perm` chips;
  - its fields (`.facts-dl`);
  - "The body as JSON", a disclosure;
  - Approve and Deny.
- The Send bar docked at the card's foot. Once sent: the outcome notice, then the step on, as on a request's card.

**Workspace config** (`/w/:ws/admin/config`). Team's panels, with the overview's Fields.
- The title row ("Config", the workspace under it), then the version line in the meta role.
- A panel holding "Config (JSON)": a text box in mono at the key role's size, as tall as the screen allows; its hint; the problems a Check or a Save lists, as the kit's notice at the panel's top; and the panel's foot: Discard and reload, Check, then Save config, the one primary.
- A second panel, "Decision authority", its head in the panel head's role, holding:
  - its line in the meta role;
  - "Others may answer" as the kit's switch, drawn as account.html draws the single-key shortcuts switch;
  - the authority table in Team's table style (`team.html`'s `.trow`, the head row on `--surface-2` in the table head's role, rows of 56 pixels);
  - the closing paragraph in body text.
- A viewer who may not change it sees both panels without the foot's buttons.

**Grants, tokens, server admin.** Team's toolbar and table (`team.html`): the title row, then each list as a panel of rows (`.tbl` with `.trow`, the head row in the table head's role), its actions small and quiet at the row's end.
- **Grants** (`/w/:ws/admin/grants`):
  - the title row, with Grant an agent as the one primary;
  - "Provisioning grants" as the kit's switch with its line;
  - "Live grants" with its tinted count;
  - each grant as a compact card in Team's connection card (`.panel.conn`): the agent's face and handle, its limits, its expiry, and Revoke, a small ghost button in the danger tone;
  - empty: the overview's empty state.
- **Personal tokens** (`/me/tokens`):
  - the title row, with Create token as the one primary;
  - a table: Label, Id (short, in mono), Workspaces and permissions (as `.perm` chips), Last used, State, and Revoke;
  - under it, the command that starts a session with a token, in mono (`.idv`), with Copy;
  - empty: "No tokens yet.", with where to go.
- **Server admin** (`/admin`):
  - the title row with its line;
  - two sections, "Accounts" and "Workspaces", each headed in the section title's role with its button at the end: Create account the one primary, Create workspace a default button;
  - each section a table. Accounts: Account (the face, handle and name), Kind, State, and small actions. Workspaces: Key (with its tile), Name, Open tickets, Your access, and "Team of …" as a link;
  - a person who is not an operator sees the overview's empty state, "Only operators manage the server."

**Not found** (any other path). The title row ("Not found"), then the overview's empty state (`.empty`): "There is no page here, or you can't see it." in its strong line, and "Your workspaces" as a link, under it.

## Dialogs and overlays

Every dialog takes the overview's dialog (`.dialog`): the head with its title in the dialog title's role and Close; the body; the foot with its secondary first and its one primary last, which repeats the action's word. It sits on the scrim (`--backdrop`), on `--elev-3`, and on a phone it rises from the foot with its buttons sharing the width. A dialog's fields are the overview's Fields.

- **The shortcuts help.** Drawn in `account.html` (with single-key shortcuts off): `.help-note`, then `.help-group` with its heading in the eyebrow role and its `.help-list` rows, each key a `kbd` and its action in body text. With shortcuts on, the note is absent and every key is listed.
- **Move.** A dialog titled "Move PA-12" holding the target states as a menu (`.menu`, each `.menu-item` with the state's shape, its name, and what the move needs). After a pick:
  - a confirmation for a move a human confirms, drawn in the overview as "The Approve confirmation";
  - the missing-fields dialog ("Move PA-12 to in-review"), with each needed field and Move as its one primary;
  - a refused move: the kit's notice, then "Allowed moves from …" as a sub-heading over the same menu;
  - a move held by a decision: the overview's "A decision that holds the ticket", with Keep;
  - a column at its limit: Cancel, then "Move anyway" in the danger tone.
- **The permission confirmation.** The words that say what each power gives, as the request card's `.conseq` box, inside the dialog or card that asks for it.
- **The member dialogs and Assign.** Edit (Access, Roles), Remove (its one primary in the danger tone), and Invite (under All workspaces the workspace first, then Handle, Access and Roles; the link it makes shown once, in mono, with Copy). Assign lists the members as drawn check boxes, each with its face and handle and "Agent" in words, then Save.
- **The decision dialogs.**
  - Change kind, Withdraw (its one primary in the danger tone), Amend and Reopen are dialogs, each with its fields.
  - Change…, Other…, Delegate… and Override… open in the card, not in a dialog. The row of three other ways (`.modes`) stays, and under it the card shows the words box, a select or the reasoning in the overview's Fields. The Send bar names the answer, as `decision.html` and `decision-phone.html` draw a card.
- **The board's "…" menu.** Drawn in the overview's Components ("A finished column's '…'"): a popover (`.popover`, `--elev-2`) under its button, holding one menu item.
- **An entry's "…" menu.** A dialog titled with the entry and its author and time. Its head row holds Correct and Copy id as small buttons; the entry's moves (resolve, decline, withdraw…) follow as a menu. A chosen move shows its fields and Back, with the move's word as the one primary, in the danger tone for decline and withdraw.
- **Toasts.** Drawn in `account.html` and `blend.css` (`.toasts`): at the foot of the screen on `--elev-2`, the tone in the icon, Dismiss a 32-pixel target (44 on a phone). On a phone only the newest shows, with the count of the others.
- **The summary editor.** In place of the summary panel's rows: each field (Goal, Status, Next step, Description) in the overview's Fields, Status's confidence as a select and its evidence as a text box, each with its characters left. The foot: Cancel, then Save summary, the one primary. A conflict is the kit's notice at the top.
- **The markdown editor.** The composer's form in use, as `blend.css` draws it: Write and Preview on the soft track, the editor's toolbar of small ghost icon buttons, the text, and the preview in rendered markdown's roles (section 3; the overview's rendered sample).
- **Loading and error states.**
  - Loading is the skeleton of the page's own frame: the title row's bars, then the panel or rows the page draws, on `--surface-2` with `--radius`, with no spinner over the page.
  - An error is the overview's empty state frame (`.empty`): what could not be read in its strong line, the server's words and the fix under it, and Try again as a small default button when the read can be tried again. A list that could not be read never says it is empty.
