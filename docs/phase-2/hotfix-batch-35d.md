# Hotfix batch 35d: a role picker; popovers on screen

BAT-180 and BAT-179. Product-wide: they work the same on any operator's server.

## Premise (at b0ffe8f2)

- **BAT-180, the refusal.** An agent starting a session in a role its member does not hold met `internal/identity/session.go:124-131`: "scribe-1 does not hold the role keeper in PA; it holds the labels implementer." ("no role labels" for a member holding none; the format at `:130`), built with `problem.RoleNotHeld` (`internal/problem/constructors.go:65-69`). Its fix, "Act in a role you hold, or ask an admin to add the label", is shared with the move and stage refusals and the code's default (`internal/problem/codes.go:195`), and said nothing of where an admin gives a role.
- **BAT-180, the fields.** Every place an admin sets a member's roles was free text with no list: Team's Edit dialog (`web/src/pages/team/MemberDialogs.tsx:146`), its invite (`:261`), Add agent (`web/src/pages/team/AddAgent.tsx:408`) and a connection's enrol (`web/src/pages/team/Connections.tsx:629`).
- **BAT-179, the panel.** The house Popover pinned its panel to its button's right edge (`web/src/ui/Popover.module.css:8-12`, `right: 0`) with no check against the window. On a 390 px phone an arc step's Done panel, 358 px wide, opened at x = -112.9.
- **BAT-179, the units.** Config's Files line showed `storedText` (`web/src/pages/AdminConfig.tsx:351`, from `web/src/pages/ServerAdmin.tsx:427`, decimal bytes): "10.7 GB", where the Files card says "10 GiB".
- **BAT-179, the +.** `liftOver` (`web/src/components/QuickActions.tsx:24`) lifted the floating + only over bars touching the window's foot; a proposal's sticky Approve bar resting in the page's flow at its end was ignored, and the + covered part of it.

## The change

- **The refusal names what the member holds and where to give a role.** A session start refused a role now says "scribe-1 does not hold the role keeper in PA; scribe-1 holds the role implementer there." ("no roles", "the role a", or "the roles a, b and c"), with the fix "Start the session in a role scribe-1 holds, or have an admin of PA give scribe-1 the role keeper on Team (its row's Edit, Roles)", then who may. Its own constructor, `problem.RoleNotHeldFix`; the code stays `role_not_held`, and the other refusals keep their fix.
- **A role picker.** The Roles field of Team's Edit and invite dialogs, Add agent and a connection's enrol is a combobox (`web/src/pages/team/RolePicker.tsx`). Its list, "Labels in use in" the workspace, names the roles the workspace already uses (`web/src/lib/roles.ts`, `rolesInUse`): the labels its members hold, and the roles its config names (moves' allowed roles, decision kinds' roles, agent roles, grants, owner), each with what the config lets it do ("answers reversal decisions", "may move to merged", "may decline a finding", "may take over a stalled claim") and who holds it ("held by lead", "no member holds it yet"). The field keeps its text, a comma list or one role, so a new role is typed as before and offered as "A new role …". The arrow keys move, Enter chooses, Esc closes the list and not the dialog; the field carries `aria-activedescendant`, so a screen reader hears the active option. The list sits in the dialog's flow, so a press that takes focus from the field (a click on Save) closes it only once the press ends, after its click; closing it on the press would shrink the dialog under the pointer and the click would miss Save. Any other blur closes it after the current task: a tap's blur comes after its press ends, in the task that clicks, so a tap on Save lands too.
- **Popovers stay on screen.** The Popover measures its open panel and moves it sideways to stand at least 8 px inside the window (`panelShift`, `PANEL_EDGE`); when the panel is wider than the window its left edge wins.
- **One unit.** Config's Files line and the Files card's "stored now" hint say the stored bytes and the quota in the card's binary units (`binaryWords`, `web/src/lib/configCards.ts`): "10 GiB".
- **The + stays clear.** A sticky bar reaching into the 72 px band above the window's foot lifts the + over it, as a proposal's Approve bar does at the page's end.

### Known limit

`member.list` sends only the role labels that fit a row's 360 bytes, with `roles_count` saying how many there are (`fitRoles`, `internal/workspace/member.go`), so the picker's "held by" misses the further labels of a member holding many roles, and a role held only past that cut reads "no member holds it yet". The roles themselves are listed from the config and the labels sent.

## Pictures

In the lane's evidence folder (`shots/`, with `INDEX.md`), not committed; the lead's view, Graphite dark:

- `role-picker-desktop.png` (1280x800) and `role-picker-phone.png` (390x844): Edit scribe-1, the Roles field open on "implementer, " with coordinator, keeper and owner, each with what it allows and who holds it.
- `done-panel-phone-before.png`: the Done panel past the phone's left edge, its text cut (the binary of b0ffe8f2's web). `done-panel-phone.png`: after, inside both edges, its text whole.
- `fail09/test-failed-1.png` (1280x800, the lead's view, e2e 09 at 8d5e4c4c): Edit rev-1 still open after a click on Save with the role list open; the list had closed on the press and Save had risen 33 px under the pointer.

## Commits

| Commit | What |
|---|---|
| e054dd1d | The session start's refusal names the roles its member holds and where an admin gives one; `RoleNotHeldFix`; `session_test.go` |
| 17b8460f | The role picker on Team's Edit and invite, Add agent and enrol; `roles.ts` and its test |
| 03e44f99 | Popovers keep their panel on screen; the + rises over a bar resting at the page's end; stored files in the Files card's units; their unit tests |
| 8d5e4c4c | e2e 209: the role picker, and the Done panel on a phone |
| 591c3cd4 | e2e 209: the step "…" menu checked on a shaped plan's step, where it shows |
| d1189364 | The role list closes after a press that blurs its field ends, so a click on Save lands; `RolePicker.test.tsx` |
| e9462f21 | Review: `RolePicker.test.tsx` pins the chosen roles left out of the list, the arrow keys and Enter, and the list still open as the press ends |
| 51f6128d | Review: `Popover.test.tsx` pins a panel 3 px from the left edge |
| 3666b6d4 | Review: a blur with no press held closes the list after the current task, so a tap on Save lands at the desktop width; its unit test and e2e 209's tap test |

## Checks

| Check | Result | Red run |
|---|---|---|
| Go `internal/identity` and `internal/problem`, whole, SQLite and PostgreSQL (`scripts/with-postgres.sh`) | pass | `TestSessionStartRoleNotHeld` on b0ffe8f2's session start: failed, the detail and the fix |
| Vitest, the touched files | pass | on b0ffe8f2's sources: 5 failed in 3 files (3 Popover, 1 `liftOver`, 1 stored-files units) |
| Vitest, `src/pages/team/` whole and `roles.test.ts`, at d1189364 | 7 files pass (`team/`: 6 files, 19 tests) | `RolePicker.test.tsx` on 591c3cd4's picker: 1 failed, the press test |
| Vitest, all (`--maxWorkers=2`), before d1189364 | 176 files, 1,621 tests pass | |
| `npm run typecheck`, at d1189364 | passes | |
| `npm run build`, and a binary with the UI, at d1189364 | built; check-bundle passes; the e2e runs report the browser talking to baton serve directly | |
| e2e 209, desktop and phone (`--workers=1`), at d1189364 | 3 pass: the picker on desktop and phone; on a phone the Done panel and a shaped plan's step menu | on a binary of b0ffe8f2's web: 3 failed (the picker on desktop and phone, no combobox; the Done panel on a phone at x = -112.9) |
| e2e 09, 21, 115 (add agent), p18, 154, 125, 130, desktop and phone (`--workers=1`), at d1189364 | 60 pass | at 8d5e4c4c: 59 pass, 09 on desktop failed 3 of 3 runs (Edit rev-1 stayed open after Save); on b0ffe8f2's web 09 on desktop passed 3 of 3 |
| Review, at 3666b6d4: Vitest `RolePicker`, `roles`, `Popover`; typecheck; build; e2e 209 and 09, then 97, 115, 21 and p18, desktop and phone (`--workers=1`) | pass; e2e 6 and 27 pass | the tap test on d1189364's binary: failed, the Edit dialog still open; the blur test on d1189364's picker: failed |

`scripts/check-api-drift.sh` was not run: the API registry did not change.

## Tests

- `internal/identity/session_test.go` (`TestSessionStartRoleNotHeld`): keep. It pins the refusal's words and fix.
- `web/src/lib/roles.test.ts`: keep. New code, no red run; it pins what each role is said to allow.
- `web/src/ui/Popover.test.tsx`: keep. The change's red run for the panel.
- `web/src/components/QuickActions.test.tsx` (`liftOver`) and `web/src/lib/configCards.test.ts` (the units): keep; each one test is its item's red run.
- `web/e2e/209-role-picker.spec.ts`: keep. The picker test and the Done panel are red on b0ffe8f2's web; it makes the pictures. The step menu check has no red run of its own: the red run stopped at the Done panel.
- `web/src/pages/team/RolePicker.test.tsx`: keep. The press test is the red run of d1189364's picker change (failed on 591c3cd4); the blur-with-no-press and the refocus tests guard the close, and the list test pins the chosen roles left out and the keys.
- `web/e2e/209-role-picker.spec.ts`, the tap on Save at the desktop width (`hasTouch`): keep. Red on d1189364's binary: the dialog stayed open, as the list closed on the tap's blur and Save rose from under it (105 px with three rows listed). The end-to-end pin of the one-task close.
- `web/e2e/09-members.spec.ts` (unchanged): its desktop run is the end-to-end red run of the same change (3 of 3 failed at 8d5e4c4c, pass at d1189364).

## Fold

Review 35d's direction items 1 to 3, folded on Wed 11 Nov 2026 (23:14 GMT), from f9364069. F3 (the Done panel's vertical clamp on a phone) is left: it is not a one-line fix.

- **The approval card's role is the role picker.** Whoever approves an agent's `baton enroll --request` sets its role in each workspace with Team's `RolePicker` (`RoleField`, `web/src/pages/approve/RequestCard.tsx`): the workspace's roles from config.get and member.list, each with what it allows and who holds it, starting at the role the agent asked for. The card's rules stay as they were: a workspace the approver does not administer is not read (`read`), the field is disabled with its workspace unticked or a cut card, and "Asked for …" and the unheld-role line stay its hint. The picker gains `hideLabel`, `className` (on its box, so the card's 280 px bounds the list too), `disabled`, `testid` and `read`; where it may not read, it lists nothing, not even a new role.
- **The grant form offers every role the config names.** The premise was narrower than the review said: the check boxes already listed the roles `configRoles` finds (round 3, R3-61). Roles named only as decliners of findings (`grants.finding_decline`), takers-over of stalled claims (`grants.claim_takeover`, or the default coordinator) or with a claim limit (`limits.roles`) were missing, and typed in Another role they read "check the spelling". `namedRoles` and `grantRoleChoices` (`web/src/lib/approvals.ts`) add the roles the picker lists from the config, so they are check boxes, and the grant form and the card call a role the config names "the first", never a typo. Another role's hint reads "A role not listed above; comma-separated."
- **The list opens whole.** The field filters only once the person types: Edit on a member holding "implementer" lists every other role. A part left half typed (no role in use, such as "kee") still filters, so a refocus never counts it as chosen. One role's field (Add agent, enrol, the card) opens on every role with the one it holds active, so Enter keeps it; a field of several roles starts on the first row, as an empty one does.
- **Rows hold their words.** Found by p16's phone picture: in the card's narrower column a role's line wraps to three lines, and the rows' 44 px floor let the grid share only the list's 232 px between them, so coordinator's and owner's words ran over the next row. `grid-auto-rows: max-content` (`RolePicker.module.css`) keeps each row as tall as its words, and the list scrolls. Team's Edit does the same with a longer list (Invite and Add agent share the list's style): with twelve roles whose lines wrap, every row was held to 44 px with its words running over the next on the review's binary, and each row holds its words (52 or 70 px) and the list scrolls on the fold's, at the desktop and phone widths (the fold check's probe, not committed).
- **Enter on a field of several roles as opened saves the dialog** (eca058b8, Thu 12 Nov 2026 (01:43 GMT), the fold check's choice (a)). Team's Edit and invite open their list with no row active until an arrow or typing makes one, so Enter on the list as opened adds no role and the dialog saves, as the field did before it had a list; before, it added the first other role, often coordinator, which may take over a stalled claim. An arrow from no active row goes to the first, also as it opens the list; after a pick none is active again, so a second Enter saves. One role's field (Add agent, enrol, the card) still opens on the role it holds. This replaces "a field of several roles starts on the first row" above. Checks: `RolePicker.test.tsx`'s new case (keep), red on 955aab5d with a row active on opening, and its keyboard case now presses two arrows to reach owner; e2e 209's first test gains the step Edit, Enter, the dialog closed and the roles unchanged (merge), red on the fold's binary with 955aab5d's web, where the field became "implementer, keeper, scribe, coordinator,"; team Vitest 6 files, 26 pass; typecheck passes; Vitest, all, 178 files, 1,634 pass; the build with check-bundle; e2e 209, 09, 97, 45 and p16 on a binary at eca058b8, desktop and phone, 18 pass.

Pictures, the approver's view (lead, the default look), in the fold's evidence folder (`shots/`), not committed: `request-role-picker-desktop.png` and `request-role-picker-phone.png`, the card's role list open on coordinator, as asked, with keeper and owner.

### Commits

| Commit | What |
|---|---|
| 3e3d4f30 | The grant form offers every role the config names and calls none a typo; `namedRoles`, `grantRoleChoices`; their test in `approvals.test.ts` |
| bc3570ce | The approval card's role is the role picker; the picker's card props; `RequestCard.roles.test.tsx` and a `RolePicker.test.tsx` case |
| dddf3d6f | The list opens whole and filters once a new part is typed; one role's list starts on the role held; `RolePicker.test.tsx` cases; e2e 209's opening check; e2e p16 rewritten for the picker, desktop and phone |
| 2c54538b | The rows are as tall as their words and the list scrolls; p16 types the device's code, shortens the undo window and checks each row fits |

### Checks

| Check | Result | Red run |
|---|---|---|
| Vitest `approvals.test.ts`, the grant form's roles | pass | on the extraction with the old formula: 2 failed (`['reviewer']`; no keeper, scribe or steward) |
| Vitest `RolePicker.test.tsx`, `RequestCard.roles.test.tsx`, the card | pass | at 3e3d4f30: 2 failed (no combobox on the card; `read` ignored, the list shown) |
| Vitest `RolePicker.test.tsx`, the list opening whole | pass | at bc3570ce: 2 failed (Edit listed `['implementer']`; one role's field `['keeper']`) |
| Mutant: a half-typed part opens the whole list (the `known` check dropped) | killed by the half-typed test | |
| Vitest `src/pages/team/`, `src/pages/approve/`, `roles`, `approvals` | 12 files, 97 pass | |
| Vitest, all, at dddf3d6f | 178 files, 1,632 pass | |
| `npm run typecheck` | passes at dddf3d6f and 2c54538b | |
| `npm run build`, and a binary with the UI | check-bundle passes, at dddf3d6f and 2c54538b | |
| e2e p16 and 209's Edit test on the review's binary (3666b6d4's web), desktop and phone | | 4 failed: 209 at the whole list on opening; p16 with no role list on the card |
| e2e p16's row check on dddf3d6f's binary | | phone failed: coordinator and owner squeezed; desktop passed |
| e2e 209, 09, 97, 42 and p16, desktop and phone (`--workers=1`), at 2c54538b | 23 pass, 4 skipped (42's screen captures, which need `BATON_SCREENS`) | |

At dddf3d6f the same e2e run had 21 pass and p16 fail on desktop and phone, the test's own fault: it sent without the device's code, then waited past the default undo window.

### Tests

- `web/src/lib/approvals.test.ts`, the grant form's roles: keep. Red on the old formula.
- `web/src/pages/approve/RequestCard.roles.test.tsx`: keep. Red with the datalist field; pins the list, its lines, the pick and "would be the first".
- `web/src/pages/team/RolePicker.test.tsx`, the card's props and `read`: keep. Red at 3e3d4f30.
- `web/src/pages/team/RolePicker.test.tsx`, Edit opening whole and one role's field on the role held: keep. Red at bc3570ce.
- `web/src/pages/team/RolePicker.test.tsx`, the half-typed part: keep. A guard with no red run of the change (it passed before); the mutant above is its red run.
- `web/e2e/p16-request-roles.spec.ts`: keep. The card's picker end to end, desktop and phone: red on the review's binary; its row check red on dddf3d6f's phone; makes the pictures.
- `web/e2e/209-role-picker.spec.ts`, Edit opening on every other role: merge (into the existing picker test). Red on the review's binary.
- The fold check's pins, keep: `RequestCard.roles.test.tsx`, the role field disabled once its workspace is unticked (red with `disabled` not passed on); `RolePicker.test.tsx`, the list whole again on a refocus (red with the focus not clearing what was typed); e2e 45, a role named only by `grants.finding_decline` is a grant-form check box (red on the review's binary, green on the fold's on desktop, where that test runs; the rest of 45 passes on desktop and phone).

## Install

Installed with hotfix-batches 35a with 35f (35af), 35d and 35e as 1b1a6839 at 2026-11-12 18:55: the full check passed at 94c7f73c (candidate-36 runs 1 to 6: race tests on both engines, the API suite, fuzz, the guard check with 2,096 cases, 1,269 browser tests on SQLite and 1,265 on PostgreSQL whose five failures each passed alone, the screens, 21 demos, the soak on each engine and the names check); rehearsed on a copy of live data and installed with no migration, events unchanged.
