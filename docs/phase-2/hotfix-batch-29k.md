# Hotfix batch 29, capacity where the focus is set

BAT-165. Product-wide (R147): it reads the same on any operator's server. Agents at once, the workspace's capacity, is set in Change focus and on Config, not only in the config's JSON. Web only: the save is config.change, which the web already sends.

## Premise

Confirmed in the tree at 3ebe0006:

- `web/src/pages/arcs/FocusChange.tsx:457-462` drew Agents at once as a fixed value with a "Set in Config" link to `/w/:ws/admin/config`, the JSON editor; beside it, `:463-469`, Arcs in Now, at most was a select.
- `:471`, the explanation line, said "Capacity stops new work past its limit" when the capacity was 0, which is no limit: untrue.
- The capacity is the config's `limits.workspace` (`internal/api/focus.go:52`, "Changed in config, never here"); focus.get returns it and `internal/focus/claimcheck.go:174` counts against it.
- config.change's floor is a web session at admin access (`internal/auth/testdata/floor.json:12`); the web asks `useSession().isAdmin(ws)`. `arcsLevel` (`web/src/lib/arcs.ts:21`) gives an admin edit, so an editable Agents at once never meets Propose.
- focus.validate checks Now's minimums against the stored capacity (`internal/focus/validate.go:108`, `handlers.go:586`); focus.change, sent after the config, checks them against the new one.
- The Config page's panels under the JSON (`web/src/pages/AdminConfig.tsx:222-268`) each send config.change with the config as read and wait while the JSON holds edits.

### Plan

1. `web/src/lib/capacity.ts`: the select's options, its line, the config with the capacity set, the change as The changes list it, and the minimums against the drafted capacity.
2. Change focus: the select, the draft, Save (config first, then the focus), the refusals.
3. Config: a Capacity panel.

### Verification standard

Typecheck; Vitest for the touched files and the whole suite; npm run build and a binary; Playwright with one worker, desktop and phone, on 151, 152 and a new spec, red against the base UI.

## The change

### Change focus

- Agents at once is a select beside Arcs in Now, at most, built the same way: No limit, then 1 to 30, and a stored capacity over 30 (the workflow editor's Limits tab allows up to 10,000) is offered too.
- For an admin it is part of the draft: kept in this browser with it, listed in The changes as one change ("Capacity, 6 agents at once" to "Capacity, no limit"), and discarded with it. Before you save's effects line says "Capacity goes from 6 to no limit".
- Save sends config.change first, with the config as read and only `limits.workspace` changed (taken out for No limit), then the focus when the focus changed too. One confirmation names both: "Saved version 4, and Agents at once is 4, config version 9. Agents hear it on their next call." Agents at once alone saves only the config: "Agents at once is no limit, config version 8. New work follows it from the next claim.", and the foot says beforehand that the focus stays at its version.
- A refusal keeps the draft and says which: "Agents at once was not saved, so the focus was not either. Your draft is kept." when the config is refused (the config is read again, so Save again works); "Agents at once was saved as config version N; the focus was not. Your draft is kept." when only the focus is; "The focus was not saved. Your draft is kept." with no capacity in the save.
- focus.validate reads the stored capacity, so while Agents at once is drafted the page reads Now's minimums against the drafted one, as focus.change will (a problem past it; a warning when the stored focus was over it already and the draft adds none, as `Carried` does), and leaves out the dry run's capacity words read against the stored one.
- Anyone else reads the value with "an admin sets it", and no link.
- The line under the two selects is true for every value: "How many agents work on arcs at once; planners count too while they shape. New work stops past 4 agents, but no agent's session is ended." and, for No limit, "… With no limit, any number may work at once."

### Config

A Capacity panel among the panels under the JSON, before Claims: the same select and line, and Save, which sends config.change with the config as read and the one limit changed; it waits while the JSON holds edits, and a version conflict offers to read the config again. Anyone else reads "Agents at once: 6", the line, and "Only an admin of PA may change it."

## Pictures

In the coordinator's hotfix-54-work/lane/shots/, the lead's view (an admin) in the made-up Project A, Graphite dark, at 1280 and on a phone (the phone project's screen):

- `before-focus-limits-{1280,phone}.png`: Limits, Agents at once a fixed 6 and "Set in Config".
- `after-focus-limits-{1280,phone}.png`: Limits with the select at 6 and the new line.
- `after-focus-nolimit-{1280,phone}.png`: No limit picked, the line for no limit.
- `after-focus-review-{1280,phone}.png`: Before you save with the one change and the foot.
- `before-config-{1280,phone}.png`: the JSON, where Change focus's link led.
- `after-config-{1280,phone}.png`: the Capacity panel.

## Tests and their red runs

| Test | What it pins | Red run | Grade |
|---|---|---|---|
| e2e `203-focus-capacity.spec.ts`, desktop and phone, 5 tests | Change focus: an admin sets No limit alone (the line, one change, the foot, the draft kept over a reload, the config only, the focus's version unchanged), then 4 with Arcs in Now at most 4 in one Save and one confirmation; a refusal of the config (another session's change meanwhile) keeps the draft and says which, and Save again saves both, the other change kept; a refusal of the focus after the config is saved (another session's focus meanwhile) says the config was saved and the focus not, and Save again sends only the focus; Config's panel sets No limit, then 4; a member reads it in both places with no select and no link | Against the base UI (the base tree's web built and served in front of the same binary), desktop: 5 of 5 red, at the first new assertion of each (no select, no Capacity panel, no "an admin sets it"); the fifth was run alone against the base UI after the first four | keep |
| `capacity.test.ts` (web/src/lib), 6 cases | The options (No limit, 1 to 30, a stored 50), the line for no limit and for a number, the config with `limits.workspace` set and taken out with the rest kept, the change's words, the minimums against the drafted capacity with Carried's warning, the dry run's stale capacity words replaced | A mutant that keeps `limits.workspace: 0` for No limit: red (see Checks) | keep |
| `CapacitySettings.test.tsx` (web/src/pages), 4 cases | The panel saves the whole config as read with the limit taken out for No limit, and set where none was; a stored 50 is offered; it waits while the JSON holds edits; a member reads it with no select | The same mutant: red | keep |
| e2e 151, changed | The "Set in Config" link's 44-pixel pin is gone with the link | INFERRED: the old line fails against the new build by construction | keep |

## Checks

| Check | Result |
|---|---|
| typecheck | clean |
| Vitest, the touched files (capacity, CapacitySettings, AgentRules) | 3 files, 13 tests passed |
| Vitest, the whole suite, --maxWorkers=2 | 162 files, 1,446 tests passed. A first run under a load near 30 counted 161 files and 1,431 tests passed and exited 1 with no failing test printed; the rerun passed whole. |
| npm run build, and a binary built after it | built; check-bundle clean |
| Playwright, against that binary, --workers=1: 151, 152, 203 on desktop and phone | 30 passed |
| Playwright, 203 again with its fifth test, desktop and phone | 10 passed |
| Mutant: `withCapacity` sends `limits.workspace: 0` for No limit instead of taking it out | capacity.test.ts and CapacitySettings.test.tsx: 2 of 10 tests red, one in each; reverted |

No Go is touched, so no Go suite or guard-check is owed.

## Known limits

- focus.validate's `capacity_below_held` warning reads the stored capacity; while Agents at once is drafted the page leaves it out rather than show it against the wrong number, and does not count the claims held against the drafted one.
- The Arcs page's side column still says "Capacity stops new work past its limit" when no capacity is set (`web/src/pages/Arcs.tsx:522`), the same untrue words this change takes out of Change focus.
