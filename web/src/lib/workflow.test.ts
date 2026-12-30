import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { fieldLabel } from './format'
import { basic } from './fixtures.test-util'
import { allowedTargets, checkInput, checkInputs, configTargets, dialogParts, eitherStateLabel, emptyInput, fieldSpec, holdsWords, inputValue, missingFields, movedText, moveExtra, moveName, needsFromNext, noWayBack, pathTo, startNeeds, startStates, stateLabel, tableColumns } from './workflow'

describe('eitherStateLabel', () => {
  it('names a state by the tickets’ workflow, else by the projects’, else by its key', () => {
    const arcs = { initial: 'idea', states: [{ name: 'plan-review', category: 'review', label: 'Plan review' }, { name: 'done', category: 'done', label: 'Shipped' }], transitions: [] } as unknown as Config['workflow']
    const cfg = { config: basic, arc_workflow_effective: arcs }
    expect(eitherStateLabel(cfg, 'plan-review')).toBe('Plan review')
    expect(eitherStateLabel(cfg, 'done')).toBe(stateLabel(basic, 'done'))
    expect(eitherStateLabel(cfg, 'gone')).toBe('gone')
    expect(eitherStateLabel(undefined, 'done')).toBe('done')
  })
})

describe('movedText (R209: questions closed with the ticket)', () => {
  it('counts the open questions a close closed with the ticket', () => {
    expect(movedText(basic, 'PA-31', 'done', { count: 2 })).toBe(`PA-31 moved to ${stateLabel(basic, 'done')}. 2 open questions closed with it.`)
    expect(movedText(basic, 'PA-31', 'wont-fix', { count: 1 })).toBe(`PA-31 moved to ${stateLabel(basic, 'wont-fix')}. 1 open question closed with it.`)
  })
  it('counts the questions a reopen opened again', () => {
    expect(movedText(basic, 'PA-31', 'ready', { count: 2 })).toBe(`PA-31 moved to ${stateLabel(basic, 'ready')}. 2 questions opened again with it.`)
  })
  it('says only the move when no question moved', () => {
    expect(movedText(basic, 'PA-31', 'done', undefined)).toBe(`PA-31 moved to ${stateLabel(basic, 'done')}.`)
  })
  it('reads a project’s state, and whether it closes one, from the projects’ own workflow', () => {
    const projects = { workflow: { states: [{ name: 'checking', category: 'review', label: 'Checking' }, { name: 'shipped', category: 'done', label: 'Shipped' }] } } as unknown as Config
    expect(movedText(projects, 'PA-1', 'checking')).toBe('PA-1 moved to Checking.')
    expect(movedText(projects, 'PA-1', 'shipped', { count: 1 })).toBe('PA-1 moved to Shipped. 1 open question closed with it.')
  })
})

// Done takes a merge or a result (R208): its field sets, and a refusal
// that names both, each violation carrying the sets.
const oneOfCfg: Config = { ...basic, fields: { ...basic.fields, result_ref: { type: 'reference' } } }
const doneSets = [['fields.merged_revision'], ['fields.result_ref']]
const doneRefusal = [
  { code: 'required_fields_missing', field: 'fields.merged_revision', type: 'revision', one_of: doneSets },
  { code: 'required_fields_missing', field: 'fields.result_ref', type: 'reference', one_of: doneSets },
]

describe('missingFields (ui_one_of_sets; R208)', () => {
  it('asks for one set: either field is enough, a filled one is checked, and a bad one fills no set', () => {
    const specs = missingFields(oneOfCfg, doneRefusal)
    expect(specs.map((sp) => [sp.name, sp.kind])).toEqual([
      ['merged_revision', 'revision'],
      ['result_ref', 'reference'],
    ])
    expect(checkInputs(specs, {}, fieldLabel)['fields.merged_revision']).toBe('One set is enough: Merged revision, or Result ref.')
    expect(checkInputs(specs, { 'fields.result_ref': 'v1.4.0' }, fieldLabel)).toEqual({ 'fields.merged_revision': '', 'fields.result_ref': '' })
    expect(checkInputs(specs, { 'fields.result_ref': 'v1.4.0', 'fields.merged_revision': 'xyz' }, fieldLabel)['fields.merged_revision']).toBe('7 to 40 hexadecimal characters.')
    expect(checkInputs(specs, { 'fields.result_ref': 'two words' }, fieldLabel)['fields.merged_revision']).toMatch(/^One set is enough/)
  })
  it('draws the fields a move needs outright first, then the sets, each its own', () => {
    const { plain, groups } = dialogParts(missingFields(oneOfCfg, [{ code: 'required_fields_missing', field: 'reason' }, ...doneRefusal]))
    expect(plain.map((sp) => sp.path)).toEqual(['reason'])
    expect(groups.map((g) => g.sets.map((set) => set.map((sp) => sp.path)))).toEqual([doneSets])
  })
})

describe('needsFromNext (ui_needs_one_of_when_cut; R208)', () => {
  it("asks for one of a cut refusal's sets, from next_transitions' needs_one_of", () => {
    const specs = needsFromNext(oneOfCfg, [{ to: 'done', needs: [], needs_one_of: doneSets }], 'done', []) ?? []
    expect(specs.map((sp) => [sp.path, sp.oneOf])).toEqual([
      ['fields.merged_revision', doneSets],
      ['fields.result_ref', doneSets],
    ])
  })
})

describe('moveExtra (ui_move_sends_filled; R208)', () => {
  it('sends only the filled fields: of two sets, the one filled', () => {
    expect(moveExtra(missingFields(oneOfCfg, doneRefusal), { 'fields.result_ref': ' v1.4.0 ' }).fields).toEqual({ result_ref: 'v1.4.0' })
  })
  it('a set of two fields: one filled leaves it short; the other set sent alone, an empty table not at all', () => {
    const sets = [['fields.head_revision', 'fields.verification'], ['fields.result_ref']]
    const specs = missingFields(oneOfCfg, sets.flat().map((field) => ({ code: 'required_fields_missing', field, one_of: sets })))
    expect(checkInputs(specs, { 'fields.head_revision': 'abc1234' }, fieldLabel)['fields.verification']).toBe('One set is enough: Head revision and Verification, or Result ref.')
    expect(moveExtra(specs, { 'fields.result_ref': 'v1.4.0' }).fields).toEqual({ result_ref: 'v1.4.0' })
  })
})

describe('checkInput (ui_reference_form; R208)', () => {
  it('takes a reference as the server does: a revision, an address, an entry or attachment id, a tag', () => {
    const sp = fieldSpec(oneOfCfg, 'result_ref')
    expect(sp.kind).toBe('reference')
    for (const ok of ['9f03784', 'https://ci.example.org/runs/7', 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', 'at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', 'v1.4.0', 'release/2026-11', 'abcdef']) expect(checkInput(sp, ok), ok).toBe('')
    for (const bad of ['file:notes.txt', 'two words', 'x'.repeat(101), 'ftp://ci.example.org/x', 'https://', 'done!']) expect(checkInput(sp, bad), bad).not.toBe('')
  })
})

// BAT-D121: as the server judges a lapse's way back (OwnMoveInto).
describe('noWayBack (ui_no_way_back)', () => {
  const st = (name: string, category: string) => ({ name, category })
  const wf = (transitions: unknown[]) => ({ workflow: { states: [st('ready', 'ready'), st('in-progress', 'active'), st('testing', 'active'), st('review', 'review')], transitions } }) as unknown as Config

  it('names the active states with no move to ready that an agent may make by itself', () => {
    const back = { from: ['in-progress'], to: 'ready' }
    expect(noWayBack(wf([{ from: ['in-progress', 'testing', 'review'], to: 'ready' }]))).toEqual([])
    expect(noWayBack(wf([back, { from: ['testing'], to: 'review' }]))).toEqual([{ from: ['testing'], roles: [] }])
    expect(noWayBack(wf([]))).toEqual([{ from: ['in-progress', 'testing'], roles: [] }])
    for (const guards of [{ human_only: true }, { requires_reason: true }]) expect(noWayBack(wf([{ ...back, guards }]))[0]).toEqual({ from: ['in-progress', 'testing'], roles: [] })
    // A second move back, with no guard, is a way.
    expect(noWayBack(wf([{ ...back, guards: { requires_reason: true } }, back]))).toEqual([{ from: ['testing'], roles: [] }])
    expect(noWayBack(wf([{ ...back, guards: { allowed_roles: ['qa', 'lead'] } }]))).toEqual([
      { from: ['in-progress'], roles: ['qa', 'lead'] },
      { from: ['testing'], roles: [] },
    ])
    expect(noWayBack(undefined)).toEqual([])
  })
})

describe('allowedTargets (ui_allowed_targets)', () => {
  it('lists only the states the config edges allow from the card state', () => {
    expect(allowedTargets(basic, 'backlog')).toEqual(['ready', 'wont-fix'])
    expect(allowedTargets(basic, 'in-progress')).toEqual(['in-review', 'wont-fix'])
    expect(allowedTargets(basic, 'done')).toEqual(['ready'])
  })
  it('lists nothing for a state with no edges out', () => {
    expect(allowedTargets({ ...basic, workflow: { ...basic.workflow, transitions: [] } }, 'backlog')).toEqual([])
  })
  it('reads a wildcard from as any state', () => {
    const cfg = { ...basic, workflow: { ...basic.workflow, transitions: [{ from: ['*'], to: 'wont-fix' }] } }
    expect(allowedTargets(cfg, 'ready')).toEqual(['wont-fix'])
    expect(allowedTargets(cfg, 'wont-fix')).toEqual([])
  })
  it('names a labelled move', () => {
    expect(moveName(basic, 'done', 'ready')).toBe('Reopen (to ready)')
    expect(moveName(basic, 'backlog', 'ready')).toBe('Move to ready')
  })
  it('names a move by its target’s label, its key only when it has none (stateLabel)', () => {
    const states = basic.workflow!.states!.map((x) => (x.name === 'ready' ? { ...x, label: 'Up next' } : x))
    const cfg = { ...basic, workflow: { ...basic.workflow!, states } }
    expect(moveName(cfg, 'done', 'ready')).toBe('Reopen (to Up next)')
    expect(moveName(cfg, 'backlog', 'ready')).toBe('Move to Up next')
    expect(moveName(cfg, 'ready', 'in-progress')).toBe('Move to in-progress')
  })
})

describe('missingFields (ui_missing_fields_exact)', () => {
  it('asks for exactly the fields the refusal names, typed from the config', () => {
    const specs = missingFields(basic, [
      { code: 'required_fields_missing', field: 'fields.head_revision', type: 'revision: 7 to 40 hex characters' },
      { code: 'required_fields_missing', field: 'fields.verification', type: 'table: check | result | evidence' },
    ])
    expect(specs.map((s) => [s.name, s.kind])).toEqual([
      ['head_revision', 'revision'],
      ['verification', 'table'],
    ])
    expect(specs[1].columns).toEqual(['check', 'result', 'evidence'])
    expect(specs[0].hint).toBe('revision: 7 to 40 hex characters')
  })
  it('asks for a reason as a text box, and a human-only text field with its limit', () => {
    const specs = missingFields(basic, [
      { code: 'required_fields_missing', field: 'reason' },
      { code: 'required_fields_missing', field: 'fields.wont_fix_reason' },
    ])
    expect(specs.map((s) => s.kind)).toEqual(['reason', 'text'])
    expect(specs[1]).toMatchObject({ max: 200, humanOnly: true })
  })
  it('skips other violations and repeats', () => {
    const specs = missingFields(basic, [
      { code: 'blocked', field: 'waits' },
      { code: 'required_fields_missing', field: 'fields.merged_revision' },
      { code: 'required_fields_missing', field: 'fields.merged_revision' },
    ])
    expect(specs.map((s) => s.name)).toEqual(['merged_revision'])
  })
})

describe('missingFields (ui_move_summary_fields)', () => {
  it("asks for a required summary field, and the move sends it as the summary's edit", () => {
    const specs = missingFields(basic, [
      { code: 'required_fields_missing', field: 'summary.goal' },
      { code: 'required_fields_missing', field: 'fields.merged_revision' },
      { code: 'required_fields_missing', field: 'summary.goal' },
    ])
    expect(specs.map((s) => [s.path, s.kind, s.max])).toEqual([
      ['summary.goal', 'summary', 300],
      ['fields.merged_revision', 'revision', undefined],
    ])
    expect(moveExtra(specs, { 'summary.goal': ' Totals follow the rule. ', 'fields.merged_revision': 'abc1234' })).toEqual({
      fields: { merged_revision: 'abc1234' },
      reason: undefined,
      summary: { goal: 'Totals follow the rule.' },
    })
    expect(needsFromNext(basic, [{ to: 'ready', needs: ['summary.goal'] }], 'ready', [])?.map((sp) => sp.path)).toEqual(['summary.goal'])
  })
})

describe('field inputs', () => {
  it('checks a revision before sending it', () => {
    const s = fieldSpec(basic, 'head_revision')
    expect(checkInput(s, '')).toBe('Required.')
    expect(checkInput(s, 'xyz1234')).toBe('7 to 40 hexadecimal characters.')
    expect(checkInput(s, 'abc1234')).toBe('')
  })
  it('sends a table as its non-empty rows', () => {
    const s = fieldSpec(basic, 'verification')
    const rows = emptyInput(s) as Record<string, string>[]
    expect(checkInput(s, rows)).toBe('Fill in at least one row.')
    rows[0].check = 'unit tests'
    rows.push({ check: '', result: '', evidence: '' })
    expect(inputValue(s, rows)).toEqual([{ check: 'unit tests', result: '', evidence: '' }])
  })
  it('counts a text limit in characters', () => {
    const s = fieldSpec(basic, 'wont_fix_reason')
    expect(checkInput(s, 'é'.repeat(200))).toBe('')
    expect(checkInput(s, 'é'.repeat(201))).toBe('At most 200 characters.')
  })
  it('checks enums and URLs', () => {
    expect(checkInput(fieldSpec(basic, 'environment'), 'staging')).toBe('')
    expect(checkInput(fieldSpec(basic, 'environment'), 'qa')).toBe('One of staging, production.')
    expect(checkInput(fieldSpec(basic, 'pull_request'), 'ftp://x')).toBe('An http or https URL.')
  })
})

describe('configTargets (ui_board_needs_server)', () => {
  it("lists no required field from the config, since a card does not show which the ticket has; a reason still shows", () => {
    // In the order of the config's edges, as next_transitions lists them: Approve before Reject.
    expect(configTargets(basic, 'awaiting-approval').map((t) => [t.to, t.needs])).toEqual([
      ['approved', []],
      ['in-review', []],
      ['wont-fix', []],
    ])
    expect(configTargets(basic, 'done').map((t) => [t.to, t.needs, t.human_only])).toEqual([['ready', ['reason'], true]])
  })
})

describe('tableColumns (ui_table_column_order)', () => {
  it("shows a table's columns in the config's order, then any other key the rows hold", () => {
    const stored = [{ check: 'unit tests', evidence: 'ci run 42', result: 'pass', note: 'flaky once' }]
    expect(tableColumns(['check', 'result', 'evidence'], stored)).toEqual(['check', 'result', 'evidence', 'note'])
    expect(tableColumns(undefined, stored)).toEqual(['check', 'evidence', 'result', 'note'])
  })
})

describe('needsFromNext (ui_needs_when_cut)', () => {
  it("asks for every field a cut refusal's move needs, from next_transitions, not only those it listed", () => {
    const names = Array.from({ length: 30 }, (_, i) => `f${String(i).padStart(2, '0')}`)
    const cfg = { ...basic, fields: { ...basic.fields, ...Object.fromEntries(names.map((n) => [n, { type: 'text' as const }])) } }
    const listed = names.slice(0, 8).map((n) => ({ code: 'required_fields_missing', field: `fields.${n}`, type: 'text' }))
    const next = [{ to: 'review', needs: [...names.map((n) => `fields.${n}`), 'reason'] }]
    const specs = needsFromNext(cfg, next, 'review', listed) ?? []
    expect(specs.map((sp) => sp.path)).toEqual([...names.map((n) => `fields.${n}`), 'reason'])
    expect(specs[0].hint).toBe('text')
    expect(needsFromNext(cfg, next, 'done', listed)).toBeUndefined()
  })
})

describe('startNeeds (ui_new_ticket_path_needs; R121b)', () => {
  it('words typed are a draft, a value picked from a list or an empty table is none', () => {
    const spec = (kind: 'text' | 'enum' | 'table') => ({ path: 'fields.x', name: 'x', kind, columns: ['a', 'b'] })
    expect(holdsWords(spec('text'), ' as said ')).toBe(true)
    expect(holdsWords(spec('text'), '  ')).toBe(false)
    expect(holdsWords(spec('text'), undefined)).toBe(false)
    expect(holdsWords(spec('enum'), 'high')).toBe(false)
    expect(holdsWords(spec('table'), emptyInput(spec('table')))).toBe(false)
    expect(holdsWords(spec('table'), [{ a: '', b: 'ten' }])).toBe(true)
  })

  it('a new ticket starts in any open state the first state reaches through open states', () => {
    expect(startStates(basic)).toEqual(['backlog', 'ready', 'in-progress', 'in-review', 'awaiting-approval', 'approved'])
    expect(pathTo(basic, 'backlog')).toEqual([])
    expect(pathTo(basic, 'in-review')).toEqual(['ready', 'in-progress', 'in-review'])
    expect(pathTo(basic, 'done')).toBeUndefined()
    expect(pathTo(basic, 'wont-fix')).toBeUndefined()
  })
  it("asks for every field and summary field the states on the way need, the first state's included", () => {
    expect(startNeeds(basic, 'in-review')).toEqual({ fields: ['head_revision', 'verification'], summary: ['goal'], reason: false })
    expect(startNeeds(basic, 'in-progress')).toEqual({ fields: [], summary: ['goal'], reason: false })
    expect(startNeeds(basic, 'backlog')).toEqual({ fields: [], summary: [], reason: false })
  })
  it('asks for a reason when an edge on the way needs one', () => {
    const cfg = { ...basic, workflow: { ...basic.workflow, transitions: (basic.workflow?.transitions ?? []).map((t) => (t.to === 'ready' ? { ...t, guards: { ...t.guards, requires_reason: true } } : t)) } }
    expect(startNeeds(cfg, 'in-progress').reason).toBe(true)
    expect(startNeeds(cfg, 'backlog').reason).toBe(false)
  })
})
