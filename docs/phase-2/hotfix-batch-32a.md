# Hotfix batch 32a: Config as summary cards, part 1

BAT-166, ruling R391 (the owner's BAT-D87 choice B). Product-wide: it works for anyone running their own server.

## Premise (verified against the tree at 5c007d6f)

- The Config page was today's JSON editor with four panels under it: web/src/pages/AdminConfig.tsx:163 (the JSON form), :223-284 (Agent rules, Capacity, Claims, Decision authority), each sending the whole config with expected_version.
- BAT-165's Capacity panel set Agents at once with a select: web/src/pages/CapacitySettings.tsx:47. Change focus has its own select: web/src/pages/arcs/FocusChange.tsx:520 (it stays).
- The workflow editor's Limits and timings tab edited limits.workspace as "This workspace": web/src/pages/workflow/LimitsTab.tsx:199-215.
- The server names a problem by its path: internal/workflow/validate.go:426-437 gives labels[i], types[i] and priorities[i]; :259 and :270 name types and priorities whole.
- No pending config proposal shows on Config: a config.change proposal is reviewed in the workflow editor (web/src/pages/WorkflowEditor.tsx:130, ?proposal=) and on Decide's Approve tab. Nothing moves.

## The change

- **The page is one column of cards** in the order drawn: Workflow, Capacity, Labels, Types and priorities, Fields, Agents and claims, Decisions, Findings, Files and templates, Names. Each shows its group's name, its value in one line (web/src/lib/configCards.ts, summaryOf) and Edit; Workflow's card links to the workflow editor ("Open the editor ↗"). One card is open at a time; while it holds changes, another card's Edit waits. The hash names what is open: #capacity and each card's id, #authority (the editor's Authority tab) opens Decisions, #json opens the JSON.
- **Edit as JSON** at the foot swaps in today's JSON editor, unchanged, with Discard and reload, Check and Save config; "← Back to the forms" returns. While the JSON holds unsaved edits no card saves, and the page says so above the cards. The files line shows above the cards only past 80 percent of the quota; the JSON view and the Files and templates card show it always.
- **The shared save** (ConfigCards.tsx, FormCard): a card's form edits a copy of the config as read; Save sends the config as read with only the card's own keys taken from its draft (configCards.ts, withCard and CARD_KEYS) and expected_version, so a key no card shows is kept. A version conflict reads the config again into the card and says so in the card; a validation problem lands on the field or row its path names (placeOf, problemsByRow), a refusal cut to its envelope is listed whole by config.validate, and a problem in a key the card does not edit shows above the cards.
- **Cards with their forms:** Capacity (Agents at once, limits.workspace, a plain field, empty is no limit, "was:" while edited, with the claims held now; Arcs in Now shown with a link to Change focus; the per-role and per-agent limits and timings named with a link to the editor's Limits and timings tab), Labels, Types and priorities (one list component, web/src/components/NameList.tsx: add, remove with Undo, reorder with the kit's Reorder, a name listed twice said on its own row), Files and templates (attachments.quota_bytes in GiB, empty for 10 GiB; attachments.unlinted_binaries; templates.editors), Names (arc_type, design_type).
- **R391's moves:** the Limits and timings tab's "This workspace" row reads the number and links to Config's Capacity card; BAT-165's Capacity panel is gone, its place taken by the Capacity card (one control on Config). Change focus keeps its select.
- **Who sees what:** a member who is not an admin reads every card's line with no Edit; Agents and claims and Decisions offer Show, opening today's panels read-only (as the page showed them before); #capacity opens no form for them; the foot's button reads "Show as JSON" and the JSON is read-only.

## What part 2 owes

The Fields, Decisions, Agents and claims, and Findings cards' forms. Until then Agents and claims opens today's Agent rules and Claims panels in place, Decisions opens today's Decision authority table, and Fields and Findings' Edit opens Edit as JSON.

## Pictures

In the lane's folder on the coordinator's side (hotfix-58-work/lane/shots/, not committed): pair-page.png, pair-capacity.png, pair-labels.png, pair-bad.png, pair-json.png, pair-slate-light.png and pair-phone.png, each the built page beside option B's drawing, lead's view, Graphite dark at 1280 (and Slate light, and the phone at 390); its INDEX.md says where the build differs from the drawing and why: the kit's Reorder chevrons for the drawn arrows; a duplicate said on its row as typed as well as after Save; a member's Show on the two cards that open today's panels.

## Commits

| Commit | What |
|---|---|
| 82903d83 | The cards page; the Capacity, Labels, Types and priorities, Files and templates and Names forms; NameList; the Limits tab's link; BAT-165's Capacity panel removed; 13 e2e specs moved to the cards and spec 204 new |
| (this one) | The Decisions line counts a kind's roles as well as role:x in answerable_by (as drawn); this record's commits and checks. Its typecheck and Vitest are owed: the load gate timed out four times (load 21 to 43) before the lane's budget ran out |

## Checks

| Check | Result |
|---|---|
| npm run typecheck | clean |
| Vitest, the new files (lib/configCards.test.ts, components/NameList.test.tsx, pages/ConfigCards.test.tsx) with lib/capacity.test.ts | 4 files, 23 tests passed. Red run: NameList's duplicate test was red once on the test's own wrong expectation (a removed row stays struck through), corrected |
| Vitest, the whole suite, --maxWorkers=2 | 172 files, 1557 tests passed |
| npm run build, then a binary with the UI | built |
| Playwright --workers=1, desktop and phone: 101, 12, 14, 143, 174, 19, 203, 24, 41, 68, 46, 84, p13, 77, 98 and the new 204 | 86 passed, 21 skipped (tagged for the other project or screens only), 0 failed, first run |
| zz-screens (screens projects, run on demand) | updated (#authority, #decisions, the Limits line), not run |
| Go | no server change; not run |

## Part 2a: Fields and Findings

BAT-166 part 2a, R391: the Fields and Findings cards' forms. Product-wide: it works for anyone running their own server.

### Part 1's owed checks (at 0208a444)

- npm run typecheck: clean. Vitest, lib/configCards.test.ts, components/NameList.test.tsx and pages/ConfigCards.test.tsx: 3 files, 16 tests passed.
- The mutant that makes withCard send the whole draft: lib/configCards.test.ts went red, 2 failed (the two withCard tests, "a key no card knows is kept" among them); pages/ConfigCards.test.tsx stayed green under it, since its draft differs from the read only in labels. Restored, cmp with the copy taken before the mutant: the same; clean against HEAD.

### Premise (verified against the tree at 0208a444)

- web/src/pages/ConfigCards.tsx:53 left fields and findings out of the forms, and their Edit opened the JSON (:101).
- The server names a field's problem fields.<name>.<key> (internal/workflow/validate.go:213-256), and a removed field a state still requires at workflow.states[i].required_fields[j] (:106, :117), required_one_of[i][j] (:397-400), or the same under arc_workflow. placeOf sent the latter to the Workflow card, above the cards.
- A field is people-only by its writable_by "human" (internal/ticket/fields.go:296-299, update.go:55-58). human_only_fields names the ticket attributes (title, type, priority, labels, assignees) that only people change once a ticket is made (internal/workflow/config.go:21, update.go:50-53). The brief's "people only via human_only_fields" is read this way: the form sets writable_by per field and human_only_fields for the attributes.
- A finding is declined by its author, by people, and by holders of the roles grants.finding_decline names (internal/entry/setstate.go:68-72). A config that names no severities has blocker, major, minor, nit (internal/workflow/config.go:349).
- The shared save dropped an empty parent object even when it removed nothing: a Findings save would have dropped the seed's "grants": {}.

### The change

- **Fields:** each definition is a row: its name; its type (text, revision, table, enum, url, reference); the limit its type takes (a text's max length, empty for 4000; an enum's allowed values; a table's columns, both typed with commas; a note for the others); who writes it, Anyone or Only people (writable_by); Remove, which leaves the row struck through with Undo until Save. Add field adds a text field; a name already listed is said beside the box. A new type drops the limits it does not take and brings back the one the field had as read. Keys the form does not show (in a definition, or a name in human_only_fields it does not list) are kept. Below, "Only people change" ticks the ticket attributes in human_only_fields. A link names the workflow editor's Required fields tab.
- **A refused removal on its row:** when a state requires a field the card removes, the server's problem lands on that field's row, naming the states ("Required in the state “in-review”. Take it out of its required fields in the workflow editor first."), not above the cards (configCards.ts, splitProblems with the read and the draft, and fieldProblems). A problem in fields.<name> lands on its row; a name with a dot is matched whole.
- **Findings:** the severities as an ordered list (NameList, the default four when the config names none); who may decline a finding, as a list of roles with no order (NameList's ordered={false}, no Reorder), its words saying the author and people always may.
- **Both cards open in place** with their own Save, as part 1's do; their Edit no longer opens Edit as JSON. The change count counts each field added, removed or changed, and severities against the default.
- **The Fields line** counts the fields only people write (writable_by) and names the attributes only people change: "6 fields: approval_comment, head_revision, +4; 2 only people write; only people change priority".
- **The shared save** removes a key only when the draft removed it, so an object the card did not empty stays as read.

### Commits

| Commit | What |
|---|---|
| a8ab7ffb | The Fields and Findings forms, fieldProblems, retype, fieldChanges, the save's empty-object fix, NameList's ordered, the tests and spec 204's new test |
| 92b1f43e | Who writes reads Anyone or Only people; on a phone the type keeps its width |
| (this one) | This record |

### Checks

| Check | Result |
|---|---|
| npm run typecheck | clean (a8ab7ffb, 92b1f43e) |
| Vitest, lib/configCards.test.ts and pages/ConfigCards.test.tsx before the change | red: 10 failed, 10 passed (the new tests and the changed summary and placeOf expectations) |
| Vitest, those two with components/NameList.test.tsx and lib/capacity.test.ts | 4 files, 31 tests passed (a8ab7ffb); 3 files, 24 tests at 92b1f43e |
| Vitest, the whole suite, --maxWorkers=2 | 172 files, 1565 tests passed (a8ab7ffb) |
| npm run build, then a binary with the UI | built (a8ab7ffb and 92b1f43e) |
| Playwright --workers=1, desktop and phone: 101, 12, 14, 143, 174, 19, 203, 24, 41, 68, 46, 84, p13, 77, 98 and 204 | 88 passed, 21 skipped, 0 failed, first run (a8ab7ffb); 204 again at 92b1f43e: 6 passed |
| Go | no server change; not run |

### Pictures

In the lane's folder on the coordinator's side (hotfix-58-work/part2a/shots/, not committed): pair-page.png, pair-fields.png, pair-fields-bad.png, pair-findings.png, pair-phone-fields.png and pair-phone-findings.png, lead's view, Graphite dark at 1280 and the phone at 390. Option B drew these two cards only as their line, so an opened card stands beside the drawn Labels card, and the refused removal beside the drawn problem on its row; INDEX.md says where the build differs and why.

### What part 2 still owes

The Decisions and Agents and claims cards' forms.

## Part 2b: Decisions, Agents and claims

BAT-166 part 2b, R391: the Decisions and Agents and claims cards' forms. Product-wide: it works for anyone running their own server.

### Premise (verified against the tree at 3a36b502)

- web/src/pages/ConfigCards.tsx:73 left agents and decisions out of the forms; their Edit opened today's panels (web/src/pages/AdminConfig.tsx:294-303: Agent rules, Claims, and the Decision authority table with the others_may_answer switch), each saving on its own.
- changeCount counted any list as a list of names; decision_kinds is a list of objects.
- On a save, the server names an authority problem by its path: decision_kinds[i] and its keys (internal/workflow/authority.go:42-127: names, answerable_by, roles, ratification, min_deadline, and an earlier kind agents may answer that is looser than a later one), decision_kinds whole for a missing or non-human-only reversal kind and for more than 20 kinds, raise_rules.agent_default_kind and raise_rules.agent_kinds[j]; and (:228-259) decision_kinds[i].roles when no human member can answer a kind only people answer, and decision_kinds whole for a kind removed while decisions have it.
- The brief read "a change that lowers the human-only floor shows on its row as the server refuses or flags it". The server checks the floor (internal/workflow/floor.go, FloorChanges) only on an agent's config.change proposal (internal/proposal/floor.go), refused not_proposable; an admin's save on the web may lower it (R82b), and the server neither refuses nor flags that. Read this way: every problem the server sends lands on the row of the kind it names. The form computes no floor of its own.
- A config that names no decision_kinds or raise_rules reads as the seed (internal/workflow/config.go:250-272, web/src/lib/decisions.ts:867-876, the same kinds and rules).

### The change

- **Decisions:** each kind is a row: who answers it (People only, People and agents with a role, People and any agent: answerable_by human, human with role:x, or any), the agents' roles when they need one, the role a person needs (roles; empty for any person), the earliest deadline in hours (min_deadline), its ratification (none, on request, required), and Delegable; Remove leaves the row struck through with Undo until Save; Add kind adds a kind only people answer. A kind's keys the row does not show (auto_default, ratified_by, ratification_blocks, ratification_stands_after) are kept. Below: the kinds agents may raise (the kinds agents may answer, ticked), the kind their other requests are stored as, Others may answer and Answers need the web. A config naming no kinds shows the seed and writes it out only on an edit.
- **A refused change on its row:** a problem in decision_kinds[i] lands on the kind the sent list holds at i; one in decision_kinds whole on the kind its words quote, else on the card; the raise rules' and the switches' on theirs (configCards.ts, kindProblems).
- **Agents and claims:** the agent rules in the Markdown editor with its count and the 2,000-character limit (Save waits past it), the agent checks (Warn, Refuse) and Assign on claim, saved together with the card's Save.
- **Both cards open in place** with their own Save; a member who is not an admin opens them with Show, read-only, with Close. Today's Agent rules and Claims panels are gone, and the authority table's switch with them; the table stays on the workflow editor's Authority tab, whose words name the Decisions card.
- **The change count** counts each kind added, removed or changed against the seed when the config names none, and the raise rules and each switch against their defaults.

### Commits

| Commit | What |
|---|---|
| 2245090e | The Decisions and Agents and claims forms, kindChanges and kindProblems, the read-only Show, the panels removed, the tests; specs 41, 46, 143, 174, p13 and zz-screens moved to the cards, spec 204's new test |
| 02ca927d | Spec 204's Decisions test reads the demo's kinds as written |
| (this one) | This record |

### Checks

| Check | Result |
|---|---|
| npm run typecheck | clean (2245090e, 02ca927d) |
| Vitest, lib/configCards.test.ts and pages/ConfigCards.test.tsx before the change | red: 8 failed, 19 passed (the new tests; the member test, with the panels prop gone) |
| Vitest, those two with lib/markdownFields.test.ts, pages/workflow/FieldsTab.test.tsx and components/NameList.test.tsx | 5 files, 39 tests passed |
| Vitest, the whole suite, --maxWorkers=2 | 171 files, 1569 tests passed (AgentRules.test.tsx went with its panel; its cases are in ConfigCards.test.tsx) |
| npm run build, then a binary with the UI | built (2245090e) |
| Playwright --workers=1, desktop and phone: 204, 143, 174, 46, 41, p13, 101, 12, 14, 19, 203, 24, 68, 84, 77 and 98 | 88 passed, 21 skipped, 2 failed: 204's new test on both, which took PA's decision_kinds for absent (the demo writes them out). Corrected; 204 again: 8 passed |
| zz-screens (screens projects, run on demand) | updated (#authority's card), not run |
| Go | no server change; not run |

### Pictures

In the lane's folder on the coordinator's side (hotfix-58-work/part2b/shots/, not committed): pair-page.png, pair-decisions.png, pair-decisions-bad.png, pair-agents.png, pair-phone-decisions.png and pair-phone-agents.png, lead's view, Graphite dark at 1280 and the phone at 390; 1280-member-decisions.png and 390-member-decisions.png, a member's Show. Option B drew these two cards only as their line, so an opened card stands beside the drawn Labels card, and the refused change beside the drawn problem on its row; INDEX.md says where the build differs and why.

## Review (round 1, at 40ce4121)

### Direction fit

The work does what R391 and option B ask: one column of cards in the drawn order, each with its one-line value and Edit opening its form in place with Cancel and its own Save, Edit as JSON at the foot; a save sends the config as read with only its card's keys and expected_version; a conflict reads the card again; Agents at once lives on Capacity, the Limits and timings tab reads it and links there, Change focus keeps its select, Arcs in Now is shown and linked. The removed panels leave nothing unreachable: Agent rules and Assign on claim are on Agents and claims, the others_may_answer switch is on Decisions, and the authority table stays on the workflow editor's Authority tab, read only. The lanes' deviations from the drawing (the kit's Reorder chevrons, a duplicate said as typed, the files line only past 80 percent, Fields and Decisions as rows of controls, a member's Show) are each justified in their INDEX.md.

The switches that now save with their card's Save (part 2b) fit the house pattern: inside a form with Cancel and Save a switch is part of the draft, as the Files and templates card's unlinted switch is; SettingSwitch stays the pattern for a setting standing alone (the Grants page). The cost is a flip now needs Save, so a card with changes is now an open draft (R361, applied below).

The floor: an admin's save may lower the human-only floor (R82b) and the form computes none. It should say so before Save, from the server's own FloorChanges (internal/workflow/floor.go), not a copy in the web: "This save lowers the human-only floor: agents may answer “merge”; “scope” becomes delegable. An agent could not propose this." It spans Decisions, Fields (human_only_fields) and Findings (finding_decline). A design item, with BAT-172 in batch 33.

### Findings

| # | Severity | Finding | Done |
|---|---|---|---|
| 1 | blocker | Decisions: choosing People only on a kind agents with a role answer kept its role:x (ConfigCards.tsx, the Who answers select built ['human', ...roles] for People only). The select read People only; alone it was 0 changes with Save disabled, and beside another change Save sent the kind still answerable by agents. Roles typed for agents also stayed in the box after another choice | applied at 88edbd4e |
| 2 | should | Removing every decision kind brings every row back unmarked (ConfigCards.tsx:920 reads an empty list as the one read); with a list of its own, Save then sends [] and the server stores the seed (config.go:281) while the form shows the kinds read. Fix: offer no Remove on reversal, which the server requires whenever kinds are named (authority.go:96-101), or say "no kinds named: the seed applies" | folded at 12e3cf9d |
| 3 | should | Removing a kind agents may raise leaves it in a written-out raise_rules.agent_kinds with no box left to untick (:1181 lists only the kinds there are); the server refuses raise_rules.agent_kinds[j] ("not a decision kind") on the "Other kinds are stored as" row, and only Undo or the JSON gets out. Fix: remove (:940) drops it from agent_kinds in the same draft and Undo puts it back, or a stale name stays listed to untick | folded at 12e3cf9d |
| 4 | should | A card with changes was no open draft (R361): a switch flipped, then a link away, was lost without asking | applied at 4420d7cf |
| 5 | should | Still open from 4: Edit as JSON (a button) while a card holds changes drops them without asking; the JSON editor registers no draft either | folded at bd07f477 |
| 6 | should | Option B's keyboard spec (options.md, Keyboard and screen reader): each card a region named by its h2 | applied at 4408b47c |
| 7 | should | Rest of that spec: opening moves focus to the first field (today Edit leaves the page and focus drops to the body); Cancel, Save or Escape returns focus to Edit; Escape is Cancel | folded at 1b83ee18 |
| 8 | nit | The page test for a problem on its row passed on NameList's own duplicate words, so a mutant placing every problem on the card survived it | applied at 1f33f8f9 |
| 9 | nit | Fields: unticking and ticking an attribute moves it to the end of human_only_fields, counted "1 change" and sent reordered (:471). Fix: a ticked name read before goes back to its place | folded at 12e3cf9d |
| 10 | nit | The Decisions line is cut at 1280 ("others with authority may an…") where the drawing shows it whole (part2b/shots/pair-page.png) | folded at 12e3cf9d |
| 11 | follow-up | The workflow editor's Authority tab reads others_may_answer absent as Off (EditorTabs.tsx:533, `!!`); the server reads it on unless false (config.go:52). Before this batch; one line | another batch |

### Mutants (each restored, cmp the same, git diff clean)

| Mutant | Killed by |
|---|---|
| withCard sends the whole draft | lib/configCards.test.ts: "sends the config as read with only the card's keys…", "sets and clears a nested key…", "keeps an object a save found empty…" (3 failed). The page tests stay green: a draft is a copy of the read and each form writes only its keys, so at the page the mutant is equivalent |
| A problem on the card, not its row (problemsByRow) | lib/configCards.test.ts "splits a save's problems…"; pages/ConfigCards.test.tsx "shows the server's problem on the row it names…" once 1f33f8f9 gave it a problem the list does not find itself |
| A problem on the card, not its row (kindProblems) | lib/configCards.test.ts "places a problem on the kind it names…"; pages/ConfigCards.test.tsx "Decisions: a change the server refuses shows on the kind's row…" |
| A member offered Edit | pages/ConfigCards.test.tsx "shows no Edit to a member…" and "a member opens Decisions and Agents and claims with Show…" |

### Checks

| Check | Result |
|---|---|
| The lanes' logs against this record | the same: part 1 Vitest 172 files, 1557 tests, Playwright 86 passed, 21 skipped (107 declared); part 2a 172 files, 1565 tests, 88 passed, 21 skipped; part 2b red 8 failed, 19 passed, then 171 files, 1569 tests, 88 passed, 21 skipped, 2 failed, then 204 alone 8 passed |
| Red runs | 88edbd4e: expected 'coordinator, lead' to be 'coordinator' (and a probe: People only on process sent nothing, Save disabled); 4408b47c: expected undefined to be 'Capacity'; 4420d7cf: expected false to be true |
| npm run typecheck | clean (4420d7cf) |
| Vitest: lib/configCards.test.ts, pages/ConfigCards.test.tsx, components/NameList.test.tsx, lib/drafts.test.ts | 4 files, 40 tests passed (4420d7cf) |
| axe with a card open | spec 204 runs axe with Decisions and with Agents and claims open; passed in part 2b's 204 run (8 passed). Not rerun |
| Build, Playwright, the whole Vitest | not run: the review's commits change ConfigCards.tsx and its test only; no spec clicks a link away from a card with changes (a scan of the specs that touch cards). The batch's check-all owes them |

Verdict: install once the check-all is green; 2, 3, 5, 7, 9 and 10 go to a fold lane, and the floor warning is a design item with BAT-172.

## Fold: the review's findings

### Premise (verified against the tree at 1a897241)

- 2: the Decisions form read an empty draft list as the list read (ConfigCards.tsx:920), and every row, reversal too, offered Remove. The server requires reversal whenever kinds are named (authority.go:94-100) and reads an empty list as the seed (config.go, DecisionKindList).
- 3: Remove left raise_rules alone, and the boxes list only the kinds there are; once raise_rules is written out the server refuses an agent_kinds name that is no kind (authority.go:107-111). A second way in: with the seed raise rules, a box ticked after a removal wrote the seed's agent_kinds out, the removed name with them.
- 5: Edit as JSON opened the JSON at once (AdminConfig.tsx), dropping an open card's changes, and the JSON editor held no draft.
- 7: an opened card moved no focus and had no Escape.
- 9: the Fields form's attribute toggle appended a name ticked again.
- 10: in spec 204's world the Decisions line ran 20 px past its card at 1280.

### The change

- 2: reversal has no Remove and says "required" beside its name. A list emptied (only a config read without reversal gets there) keeps its rows marked removed and says "No kinds named: the default kinds apply."
- 3: removing a kind takes it out of raise rules written out in the same draft, and Undo puts it back where it stood; a box ticked after a removal writes out no removed kind. Two changes are counted: the kind and the raise rules.
- 5: with a card holding changes, Edit as JSON asks in place under the page's foot, "Discard your changes to Labels?": Keep editing (or Escape) stays, the focus back on Edit as JSON; Discard and open the JSON drops them. The ask goes with the card's changes: a card closed or undone while it asks takes it away, so another card's change asks nothing until Edit as JSON. The JSON's unsaved edits hold an open draft in either view, so a link away, Back, a reload or a closed tab asks first.
- 7: opening a card moves the focus to its first field (a member's read-only card, to its first control); Cancel, Save and Escape give it back to the card's Edit (a member's Close, to Show). Escape on a card with changes asks in the card's foot, the docs editor's band: "Discard your changes?" with Keep editing, which (as Escape again does) puts the focus back where it was, and Discard. A deep link to a card (#capacity, from Change focus) and a conflict's reload also put the focus in its first field.
- 9: an attribute read before and ticked again goes back to its place, so it is no change.
- 10: shorter words: the line says "others may answer", the switch's own label, where the drawing says "others with authority may answer"; "only the one asked answers" stays. No second line.

### Commits

| Commit | What |
|---|---|
| 12e3cf9d | 2, 3, 9 and 10, with their page and line tests |
| 1b83ee18 | 7, with its page test |
| bd07f477 | 5 |
| 0f584dcf | spec 204 for 3, 5, 7 and 10 |
| the commit after a0ee111f | 5: the ask no longer comes back on its own (found before hand-back: a card cancelled while the ask showed left it armed, and the next card's change showed it and took the focus), with spec 204's step for it |

### Checks

| Check | Result |
|---|---|
| npm run typecheck | clean (0f584dcf) |
| Vitest red before 12e3cf9d: lib/configCards.test.ts, pages/ConfigCards.test.tsx | 5 failed, 29 passed: the line's words (10); an attribute ticked again, '2 changes' for '1 change' (9); reversal's Remove (2); raise rules written out, '1 change' for '2 changes' (3); the seed raise rules, agent_kinds ['technical'] for [] (3) |
| Mutant: the emptied list read as the list read again | killed by the emptied-list test ("removed when you save" missing); restored, cmp the same |
| Vitest red for 7: the keyboard test against 12e3cf9d's ConfigCards.tsx | 1 failed: the focus stayed on the body |
| Vitest: lib/configCards.test.ts, pages/ConfigCards.test.tsx, components/NameList.test.tsx, lib/drafts.test.ts | 4 files, 45 tests passed |
| Vitest, the whole suite, --maxWorkers=2 | 171 files, 1577 tests passed |
| npm run build, then a binary with the UI | built (0f584dcf) |
| Playwright red: the extended 204 against part 2b's binary (2245090e) | 7 failed, 5 passed: the first field's focus, raise rules '1 change' for '2 changes' and Edit as JSON's ask missing, each on desktop and phone; the Decisions line 20 px over at 1280 |
| Playwright --workers=1, desktop and phone: 204 alone | 12 passed, first run |
| Playwright --workers=1, desktop and phone: 204, 143, 174, 46, 41, p13, 101, 12, 14, 19, 203, 24, 68, 84, 77 and 98 | 94 passed, 21 skipped (tagged for the other project), 0 failed (115 declared), first run |
| The ask's fix: 204's Edit as JSON test, red against the binary at 0f584dcf | 2 failed (desktop, phone): the ask came back on Capacity's change |
| The ask's fix: typecheck, build, a binary with the UI, then 204 | clean, built, 12 passed. Only AdminConfig's one effect changed after the Config specs' run |
| Go | no server change; not run |

Tests, each kept: the line's words (lib/configCards.test.ts); in pages/ConfigCards.test.tsx reversal and the emptied list, raise rules written out, the seed raise rules, an attribute's place and the keyboard; in spec 204 the keyboard on Capacity and Labels, the Decisions line's width, and two new tests (raise rules with reversal's missing Remove; Edit as JSON's ask and the JSON's open draft).

### Follow-ups

- The Who answers select still offers agents on reversal, which the server requires human-only (authority.go:97-99); such a save is refused on its row.
- Removing the kind raise_rules.agent_default_kind names is still refused on the "Other kinds are stored as" row; the select keeps the name listed so another can be chosen.
