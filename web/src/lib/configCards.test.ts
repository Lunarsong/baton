// The Config page's cards (R391): each card's line, the save that changes
// only the card's own keys, and where a problem's path lands.
import { describe, expect, it } from 'vitest'
import { storedText } from '../pages/ServerAdmin'
import type { Config } from '../api/types'
import { CARDS, decisionsLines, defaultRoleOf, fieldChanges, fieldProblems, floorByRow, floorNote, floorOf, kindChanges, kindProblems, openOfHash, parseQuota, placeOf, problemsByRow, quotaText, quotaWords, retype, sentence, splitProblems, summaryOf, withCard } from './configCards'

// The drawing's world: 6 states, a review rule, 4 labels, 2 types, two
// decision kinds held by roles, two agent rules.
const world = {
  workflow: {
    initial: 'backlog',
    states: ['backlog', 'ready', 'in-progress', 'in-review', 'awaiting-approval', 'done'].map((name) => ({ name, category: 'active' })),
    transitions: [{ from: 'a', to: 'b', guards: { review_by_other: true } }, { from: 'b', to: 'c' }],
  },
  labels: ['bug', 'chore', 'docs', 'ux'],
  types: ['task', 'bug'],
  priorities: ['urgent', 'high', 'normal', 'low'],
  fields: { approval_comment: {}, head_revision: {}, verification: {} },
  human_only_fields: ['approval_comment'],
  agent_rules: '- Read the plan first.\n- Run the tests.\n\nThanks.',
  decision_kinds: [
    { name: 'reversal', answerable_by: ['human'], roles: ['owner'] },
    { name: 'process', answerable_by: ['role:coordinator', 'any_human'] },
  ],
  severities: ['blocker', 'major', 'minor', 'nit'],
} as unknown as Config

describe('the server’s words in Config (R459)', () => {
  it('says project where config.validate says arc', () => {
    const v = { code: 'arc_state_in_use', field: 'arc_workflow', detail: '"building" is removed while 2 arcs are in it; the arc workflow has no state map, so keep it until they leave it' }
    expect(fieldProblems([v], {} as Config).card).toEqual(['"building" is removed while 2 projects are in it; the project workflow has no state map, so keep it until they leave it.'])
  })
})

describe('summaryOf', () => {
  it('says each card in one line, as drawn', () => {
    const line = (id: (typeof CARDS)[number]['id'], cfg = world) => summaryOf(id, cfg, { nowMax: 3 })
    expect(line('workflow')).toBe('6 states, 2 moves; a review needs someone else; project workflow: the default')
    expect(line('capacity')).toBe('3 projects in Now; agents at once: no limit')
    expect(summaryOf('capacity', { ...world, limits: { workspace: 4 } }, { nowMax: 1 })).toBe('1 project in Now; agents at once: 4')
    expect(summaryOf('capacity', { ...world, arc_finished: 'move_up' }, { nowMax: 2 })).toBe('2 projects in Now; agents at once: no limit; Next’s first moves up when a project finishes')
    expect(summaryOf('capacity', world)).toBe('Agents at once: no limit')
    expect(line('labels')).toBe('bug, chore, docs, +1')
    expect(line('labels', { ...world, labels: [] })).toBe('No labels')
    expect(line('types')).toBe('Types: task, bug · Priorities: urgent, high, normal, low')
    // Only people write a field whose writable_by is human; human_only_fields names the ticket attributes only people change.
    expect(line('fields')).toBe('3 fields: approval_comment, head_revision, +1')
    const seed = { ...world, fields: { approval_comment: { type: 'text', writable_by: 'human' }, head_revision: { type: 'revision' }, wont_fix_reason: { type: 'text', writable_by: 'human' } }, human_only_fields: ['priority'] } as unknown as Config
    expect(line('fields', seed)).toBe('3 fields: approval_comment, head_revision, +1; 2 only people write; only people change priority')
    expect(line('fields', { ...world, fields: {}, human_only_fields: [] })).toBe('No fields')
    expect(line('agents')).toBe('2 agent rules; checks warn; assign on claim: on')
    expect(line('agents', { ...world, agent_rules: '', agent_checks: 'refuse', assign_on_claim: false })).toBe('No agent rules; checks refuse; assign on claim: off')
    // agents_may_shape on is named; off, it adds nothing (BAT-D32).
    expect(line('agents', { ...world, agents_may_shape: true })).toBe('2 agent rules; checks warn; assign on claim: on; agents shape projects')
    // agents_may_save_docs the same (BAT-D118).
    expect(line('agents', { ...world, agents_may_save_docs: true })).toBe('2 agent rules; checks warn; assign on claim: on; agents save documents')
    expect(line('agents', { ...world, agents_may_save_docs: false })).toBe('2 agent rules; checks warn; assign on claim: on')
    expect(line('decisions')).toBe('2 kinds · owner: reversal · coordinator: process · others may answer')
    // A kind with Goes to or Weighs in says on its own who decides it and who weighs in, from its roles, Goes to and Weighs in.
    const audience = {
      ...world,
      decision_kinds: [
        ...(world.decision_kinds ?? []),
        { name: 'design', answerable_by: ['human'], roles: ['designer'], goes_to: ['lead', 'role:designer'], weighs_in: ['sam'] },
        { name: 'copy', answerable_by: ['human'], weighs_in: ['sam', 'role:writer', 'lead'], goes_to: ['lead'] },
      ],
    } as unknown as Config
    // A kind with its own audience leads the line, and the role groups collapse to how many kinds they hold ("3 more by role"), so the seeded line with one fits at 1280 (e2e 212).
    expect(line('decisions', audience)).toBe('4 kinds · design: lead and designer decide; sam weighs in · copy: lead decides; sam and writer weigh in · 2 more by role · others may answer')
    const seeded = {
      ...world,
      decision_kinds: [
        { name: 'reversal', answerable_by: ['human'], roles: ['owner'] },
        { name: 'product-direction', answerable_by: ['human'], roles: ['owner'] },
        { name: 'merge', answerable_by: ['human'] },
        { name: 'scope', answerable_by: ['human'], goes_to: ['lead', 'role:designer'], weighs_in: ['sam'] },
        { name: 'process', answerable_by: ['human', 'role:coordinator'] },
        { name: 'technical', answerable_by: ['any'] },
      ],
    } as unknown as Config
    expect(line('decisions', seeded)).toBe('6 kinds · scope: lead and designer decide; sam weighs in · 3 more by role · others may answer')
    // The card shows the longest of the Decisions lines its width holds whole (review 40a F1): then the first own kind and how many more, then counts only.
    expect(decisionsLines(audience)).toEqual([
      '4 kinds · design: lead and designer decide; sam weighs in · copy: lead decides; sam and writer weigh in · 2 more by role · others may answer',
      '4 kinds · design: lead and designer decide; sam weighs in · 1 more with its own audience · 2 more by role · others may answer',
      '4 kinds · 2 with their own audience · 2 more by role · others may answer',
    ])
    // One kind with its own audience is named before the counts (review 42b S1, e2e 212).
    expect(decisionsLines(seeded)).toEqual([
      line('decisions', seeded),
      '6 kinds · scope has its own audience · 3 more by role · others may answer',
      '6 kinds · 1 with its own audience · 3 more by role · others may answer',
    ])
    // With no kind on its own, the leading role groups and how many roles more, then counts only (review 42b S1, e2e 204's world).
    const byRole = {
      ...seeded,
      others_may_answer: false,
      decision_kinds: seeded.decision_kinds!.map((k) => (k.name === 'scope' ? { name: 'scope', answerable_by: ['human'] } : k.name === 'process' ? { ...k, answerable_by: ['human', 'role:coordinator', 'role:reviewer'] } : k)),
    } as unknown as Config
    expect(decisionsLines(byRole)).toEqual([
      '6 kinds · owner: reversal, product-direction · coordinator: process · reviewer: process · only the one asked answers',
      '6 kinds · owner: reversal, product-direction · coordinator: process · 1 more role · only the one asked answers',
      '6 kinds · owner: reversal, product-direction · 2 more roles · only the one asked answers',
      '6 kinds · 3 by role · only the one asked answers',
    ])
    expect(decisionsLines(world)).toEqual([line('decisions'), '2 kinds · owner: reversal · 1 more role · others may answer', '2 kinds · 2 by role · others may answer'])
    // Each line is shorter than the one before; a step as long or longer is left out ("qa: x" is shorter than "1 more role").
    const short = { ...world, decision_kinds: [{ name: 'reversal', answerable_by: ['human'], roles: ['owner'] }, { name: 'x', answerable_by: ['human', 'role:qa'] }] } as unknown as Config
    expect(decisionsLines(short)).toEqual(['2 kinds · owner: reversal · qa: x · others may answer', '2 kinds · 2 by role · others may answer'])
    const brief = { ...world, decision_kinds: [{ name: 'scope', answerable_by: ['human'], goes_to: ['lead'] }] } as unknown as Config
    expect(decisionsLines(brief)).toEqual(['1 kind · scope: lead decides · others may answer'])
    // Shorter than the one before, not only the first: "1 with its own audience" is one longer than "x has its own audience".
    const named = { ...world, decision_kinds: [{ name: 'x', answerable_by: ['human'], goes_to: ['priyanka-ramaswamy-venkatanarayanan-lead'] }] } as unknown as Config
    expect(decisionsLines(named)).toEqual(['1 kind · x: priyanka-ramaswamy-venkatanarayanan-lead decides · others may answer', '1 kind · x has its own audience · others may answer'])
    expect(decisionsLines({ ...world, decision_kinds: [] })).toEqual(['The default kinds · others may answer'])
    expect(line('findings')).toBe('Severities: blocker, major, minor, nit; who may decline: the default')
    expect(line('files')).toBe('Files up to 10 GiB; unlinted files refused; members edit templates')
    expect(line('files', { ...world, attachments: { quota_bytes: 512 << 20, unlinted_binaries: true }, templates: { editors: 'admins' } })).toBe('Files up to 512 MiB; unlinted files accepted; admins edit templates')
    expect(line('names')).toBe('Projects are “arc”, designs “design”')
    expect(line('names', { ...world, arc_type: 'epic' })).toBe('Projects are “epic”, designs “design”')
  })
})

describe('withCard', () => {
  it('sends the config as read with only the card’s keys from its draft; a key no card knows is kept', () => {
    const read = { ...world, future_setting: { on: true }, limits: { roles: { coder: 2 } } } as unknown as Config
    const draft = { ...read, labels: ['bug', 'security'], types: ['changed by mistake'], future_setting: 'lost?' } as unknown as Config
    const next = withCard(read, draft, 'labels') as unknown as Record<string, unknown>
    expect(next.labels).toEqual(['bug', 'security'])
    expect(next.types).toEqual(['task', 'bug'])
    expect(next.future_setting).toEqual({ on: true })
    expect(next.limits).toEqual({ roles: { coder: 2 } })
  })
  it('sets and clears a nested key, dropping an object left empty', () => {
    const read = { ...world, limits: { workspace: 4 } } as Config
    expect(withCard(read, { ...read, limits: {} }, 'capacity').limits).toBeUndefined()
    const both = { ...world, limits: { workspace: 4, roles: { coder: 1 } } } as Config
    expect(withCard(both, { ...both, limits: { roles: { coder: 9 } } }, 'capacity').limits).toEqual({ roles: { coder: 1 } })
    expect(withCard(world, { ...world, limits: { workspace: 6 } }, 'capacity').limits).toEqual({ workspace: 6 })
    const files = withCard(world, { ...world, attachments: { unlinted_binaries: true } }, 'files')
    expect(files.attachments).toEqual({ unlinted_binaries: true })
  })
})

describe('placeOf', () => {
  it('maps a problem’s path to its card, key and row', () => {
    expect(placeOf('labels[4]')).toEqual({ card: 'labels', key: 'labels', index: 4 })
    expect(placeOf('types')).toEqual({ card: 'types', key: 'types' })
    // Every key the Agents card writes places its problem on the card.
    expect(placeOf('default_role')).toEqual({ card: 'agents', key: 'default_role' })
    expect(placeOf('priorities[1]')).toEqual({ card: 'types', key: 'priorities', index: 1 })
    expect(placeOf('limits.workspace')).toEqual({ card: 'capacity', key: 'limits.workspace' })
    expect(placeOf('timings.quiet_hours')).toEqual({ card: 'agents', key: 'timings.quiet_hours' })
    expect(placeOf('limits.roles.coder').card).toBe('workflow')
    expect(placeOf('workflow.states[2].name').card).toBe('workflow')
    expect(placeOf('grants.finding_decline[0]')).toEqual({ card: 'findings', key: 'grants.finding_decline', index: 0 })
    expect(placeOf('grants.finding_decline')).toEqual({ card: 'findings', key: 'grants.finding_decline' })
    expect(placeOf('fields.head_revision.type')).toEqual({ card: 'fields', key: 'fields' })
    expect(placeOf('attachments.quota_bytes')).toEqual({ card: 'files', key: 'attachments.quota_bytes' })
    expect(placeOf('arc_type')).toEqual({ card: 'names', key: 'arc_type' })
    expect(placeOf('provisioning_grants').card).toBeUndefined()
    expect(placeOf(undefined).card).toBeUndefined()
  })
  it('splits a save’s problems into the card’s and those above the cards, and words them by row', () => {
    const list = [
      { code: 'invalid', field: 'labels[4]', detail: 'the label "bug" is listed twice' },
      { code: 'invalid', field: 'workflow.initial', detail: 'no such state' },
    ]
    const { mine, elsewhere } = splitProblems(list, 'labels')
    expect(mine.map((v) => v.field)).toEqual(['labels[4]'])
    expect(elsewhere.map((v) => v.field)).toEqual(['workflow.initial'])
    expect(problemsByRow(mine).get('labels')?.get(4)).toEqual(['The label "bug" is listed twice.'])
    expect(sentence('done.')).toBe('Done.')
  })
})

describe('the hash and the quota', () => {
  it('opens a card, the JSON, or Decisions for #authority', () => {
    expect(openOfHash('#capacity')).toBe('capacity')
    expect(openOfHash('#json')).toBe('json')
    expect(openOfHash('#authority')).toBe('decisions')
    expect(openOfHash('#workflow')).toBeUndefined()
    expect(openOfHash('')).toBeUndefined()
  })
  it('reads and writes the quota in GiB; empty is the default', () => {
    expect(quotaWords(10 * 2 ** 30)).toBe('10 GiB')
    expect(quotaWords(1000)).toBe('1000 bytes')
    expect(quotaText(undefined)).toBe('')
    expect(quotaText(2 ** 29)).toBe('0.5')
    expect(parseQuota('')).toBeUndefined()
    expect(parseQuota('2')).toBe(2 * 2 ** 30)
    expect(parseQuota('2 GB')).toBeNaN()
  })
})

describe('the Fields and Findings cards', () => {
  it('keeps an object a save found empty: grants {} stays when the card leaves finding_decline unset', () => {
    const read = { ...world, grants: {} } as Config
    expect(withCard(read, { ...read, severities: ['blocker', 'nit'] }, 'findings').grants).toEqual({})
    const held = { ...world, grants: { finding_decline: ['lead'], claim_takeover: ['coordinator'] } } as Config
    expect(withCard(held, { ...held, grants: {} }, 'findings').grants).toEqual({ claim_takeover: ['coordinator'] })
    const only = { ...world, grants: { finding_decline: ['lead'] } } as Config
    expect(withCard(only, { ...only, grants: {} }, 'findings').grants).toBeUndefined()
  })

  it('retypes a field: keys the new type does not take go, those the read definition had for it come back', () => {
    const read = { type: 'enum', values: ['a', 'b'], writable_by: 'human', later: 1 } as never
    const text = retype(read, 'text', read)
    expect(text).toEqual({ type: 'text', writable_by: 'human', later: 1 })
    expect(retype({ ...text, max: 80 }, 'table', read)).toEqual({ type: 'table', writable_by: 'human', later: 1 })
    expect(retype(text, 'enum', read)).toEqual({ type: 'enum', values: ['a', 'b'], writable_by: 'human', later: 1 })
  })

  it('counts a field added, removed or changed as one change each', () => {
    const a = { x: { type: 'text' }, y: { type: 'url' }, z: { type: 'enum', values: ['1'] } }
    expect(fieldChanges(a, a)).toBe(0)
    expect(fieldChanges(a, { x: { type: 'text', max: 9 }, z: a.z, w: { type: 'text' } })).toBe(3)
    expect(fieldChanges(undefined, {})).toBe(0)
  })

  it('places a problem on the field it names, and a refused removal on the removed field’s row, naming where it is required', () => {
    const read = {
      ...world,
      fields: { 'a.b': { type: 'text' }, risk: { type: 'enum', values: ['low'] }, head_revision: { type: 'revision' } },
      workflow: {
        ...world.workflow,
        states: [
          { name: 'backlog', category: 'backlog' },
          { name: 'in-review', label: 'In review', category: 'active', required_fields: ['summary.goal', 'risk'] },
          { name: 'done', category: 'done', required_one_of: [['head_revision', 'risk']] },
        ],
      },
      arc_workflow: { initial: 'open', states: [{ name: 'open', category: 'active', required_fields: ['risk'] }], transitions: [] },
    } as unknown as Config
    const draft = { ...read, fields: { 'a.b': { type: 'text', max: 0 }, head_revision: { type: 'revision' } } } as unknown as Config
    const list = [
      { code: 'invalid', field: 'fields.a.b.max', detail: 'max is 0; it is 1 to 16384, or left out for 4000' },
      { code: 'invalid', field: 'workflow.states[1].required_fields[1]', detail: 'the required field "risk" is not defined in fields' },
      { code: 'invalid', field: 'workflow.states[2].required_one_of[0][1]', detail: 'the field "risk" is not defined in fields' },
      { code: 'invalid', field: 'arc_workflow.states[0].required_fields[0]', detail: 'the required field "risk" is not defined in fields' },
      { code: 'invalid', field: 'workflow.states[1].required_fields[0]', detail: 'the summary has no field "goal"' },
      { code: 'invalid', field: 'human_only_fields[0]', detail: '"x" is neither a defined field nor one of title, type' },
    ]
    const { mine, elsewhere } = splitProblems(list, 'fields', { read, draft })
    expect(elsewhere.map((v) => v.field)).toEqual(['workflow.states[1].required_fields[0]'])
    expect(mine).toHaveLength(5)
    const p = fieldProblems(mine, read)
    expect(p.byField.get('a.b')).toEqual(['Max is 0; it is 1 to 16384, or left out for 4000.'])
    expect(p.byField.get('risk')).toEqual(['Required in the states “In review” and “done”, and in the project state “open”. Take it out of their required fields in the workflow editor first.'])
    expect(p.attrs).toEqual(['"x" is neither a defined field nor one of title, type.'])
    expect(p.card).toEqual([])
    expect(splitProblems(list, 'labels').mine).toEqual([])
    const one = fieldProblems([list[1]], read)
    expect(one.byField.get('risk')).toEqual(['Required in the state “In review”. Take it out of its required fields in the workflow editor first.'])
  })
})

describe('the Decisions card', () => {
  const read = {
    decision_kinds: [
      { name: 'reversal', answerable_by: ['human'], roles: ['owner'] },
      { name: 'merge', answerable_by: ['human'] },
      { name: 'technical', answerable_by: ['any'], delegable: true },
    ],
  } as unknown as Config

  it('counts a kind added, removed or changed as one change each, by name; a config naming none reads as the seed', () => {
    const k = read.decision_kinds!
    expect(kindChanges(k, [k[0], { ...k[1], delegable: true }, { name: 'hotfix', answerable_by: ['human'] }])).toBe(3)
    expect(kindChanges(k, [{ roles: ['owner'], answerable_by: ['human'], name: 'reversal' }, k[1], k[2]])).toBe(0)
    expect(kindChanges(undefined, undefined)).toBe(0)
  })

  it('places a problem on the kind it names: by the sent list’s index, or by the kind a whole-key problem quotes', () => {
    // The draft removes merge, so the sent list's [1] is technical.
    const draft = { decision_kinds: [read.decision_kinds![0], read.decision_kinds![2]] } as unknown as Config
    const p = kindProblems(
      [
        { code: 'invalid', field: 'decision_kinds[0].roles', detail: 'no human member can answer the human-only kind "reversal": none holds owner' },
        { code: 'invalid', field: 'decision_kinds[1]', detail: '"technical" is listed before "process", so it is stricter, but its ratification rule is weaker' },
        { code: 'invalid', field: 'decision_kinds', detail: 'the kind "merge" is removed while decisions have it; keep it' },
        { code: 'invalid', field: 'decision_kinds', detail: 'the config declares at most 20 decision kinds; this one declares 21' },
        { code: 'invalid', field: 'raise_rules.agent_kinds[0]', detail: 'the kind "merge" is not a decision kind' },
        { code: 'invalid', field: 'answers_need_web', detail: 'not a boolean' },
      ],
      read,
      draft,
    )
    expect(p.byKind.get('reversal')).toEqual(['No human member can answer the human-only kind "reversal": none holds owner.'])
    expect(p.byKind.get('technical')?.[0]).toMatch(/^"technical" is listed before "process"/)
    expect(p.byKind.get('merge')).toEqual(['The kind "merge" is removed while decisions have it; keep it.'])
    expect(p.card).toEqual(['The config declares at most 20 decision kinds; this one declares 21.'])
    expect(p.raise).toEqual(['The kind "merge" is not a decision kind.'])
    expect(p.keys.get('answers_need_web')).toEqual(['Not a boolean.'])
  })
})

describe('floorByRow (R398)', () => {
  it('places each floor_lowered warning on the longest row name its path names, the rest apart', () => {
    const w = (field: string, detail: string) => ({ code: 'floor_lowered', field, detail })
    const got = floorByRow(
      [w('fields.a.b.writable_by', 'ab'), w('fields.a', 'a'), w('fields.a.writable_by', 'a2'), w('human_only_fields', 'attr'), w('fields.zz', 'gone')],
      'fields.',
      ['a', 'a.b'],
    )
    expect(Object.fromEntries(got.byRow)).toEqual({ 'a.b': ['ab'], a: ['a', 'a2'] })
    expect(got.rest.map((v) => v.detail)).toEqual(['attr', 'gone'])
    expect(floorOf([w('x', 'y'), { code: 'dead_end', field: 'x', detail: 'z' }])).toHaveLength(1)
  })
  it('says an agent could not propose a person-only lowering, and could propose any other alone (R444)', () => {
    const w = (field: string) => ({ code: 'floor_lowered', field, detail: field })
    for (const f of ['agents_may_shape', 'similar.agents_may_merge', 'approve_by_review', 'coordinators', 'coordinators.powers.close']) {
      expect(floorNote([w('agents_may_save_docs'), w(f)])).toMatch(/could not propose/)
    }
    for (const f of ['agents_may_save_docs', 'answers_need_web', 'moves.review->done', 'coordinators_x']) {
      expect(floorNote([w(f)])).toMatch(/may propose it only on its own/)
    }
  })
})

describe('storedText (BAT-179)', () => {
  it('says the stored bytes and the quota in the Files card’s units', () => {
    expect(storedText({ stored_bytes: 0, quota_bytes: 10 * 2 ** 30 }).text).toBe('0 bytes of 10 GiB')
    expect(storedText({ stored_bytes: 9.3 * 2 ** 30, quota_bytes: 10 * 2 ** 30 })).toEqual({ text: '9.3 GiB of 10 GiB', high: true })
    expect(storedText({ stored_bytes: 1536, quota_bytes: 512 * 2 ** 20 }).text).toBe('1.5 KiB of 512 MiB')
  })
})

describe('defaultRoleOf (BAT-D37)', () => {
  it('reads the config default_role, implementer when it names none, and nothing before the config is read', () => {
    expect(defaultRoleOf({ default_role: 'builder' })).toBe('builder')
    expect(defaultRoleOf({})).toBe('implementer')
    expect(defaultRoleOf(undefined)).toBe('')
  })
  it('saves default_role with the Agents card', () => {
    const read = { default_role: 'implementer' } as unknown as Config
    expect((withCard(read, { default_role: 'builder' } as unknown as Config, 'agents') as unknown as { default_role: string }).default_role).toBe('builder')
  })
})
