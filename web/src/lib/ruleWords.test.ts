// BAT-298: every rule reads in a review as its dialog says it, and two
// different changes never read the same, so the review a person approves
// from tells them which config they get.
import { describe, expect, it } from 'vitest'
import type { Change, Config } from '../api/types'
import { listChange, moveRules, RULE, sectionWords, WAIT_KINDS } from './ruleWords'
import { reviewLabel } from './workflow'
import { changeWords, coordinatorGains, dropsRule, everyChange, mayFold, needsConfirm, ofProjects, theirChanges, meanwhileWords } from './workflowDraft'

const cfg = {
  workflow: { initial: 'ready', states: [{ name: 'ready', label: 'Ready' }, { name: 'doing', label: 'Doing' }, { name: 'qa', label: 'Doing' }, { name: 'done', label: 'Done' }], transitions: [] },
  arc_workflow: { initial: 'idea', states: [{ name: 'idea', label: 'Idea' }, { name: 'ready', label: 'To shape' }, { name: 'done', label: 'Built' }], transitions: [] },
} as unknown as Config
const label = reviewLabel(cfg, cfg)
const said = (c: Partial<Change> & { path: string }) => {
  const w = changeWords({ before: '', after: '', ...c }, label)
  return w.sub ? `${w.text} | ${w.sub}` : w.text
}
const rule = (guard: string, before: unknown, after: unknown, path = 'moves.ready->done') => said({ path: `${path}.guards.${guard}`, before: before === undefined ? '' : JSON.stringify(before), after: after === undefined ? '' : JSON.stringify(after) })

describe('a rule in the words of its dialog', () => {
  it.each([
    ['human_only', undefined, true, `Ready → Done: adds “${RULE.human_only}”`],
    ['human_only', true, undefined, 'Ready → Done: drops “Human only”'],
    ['requires_reason', undefined, true, 'Ready → Done: adds “A reason, given with the move”'],
    ['requires_claim', true, undefined, 'Ready → Done: drops “A claim on the ticket, for an agent”'],
    ['requires_summary_edit', undefined, true, 'Ready → Done: adds “The summary edited since it entered Ready”'],
    ['requires_handoff', undefined, true, 'Ready → Done: adds “A hand-off written”'],
    ['settle_items', undefined, true, 'Ready → Done: adds “The mover’s own open items settled”'],
    ['review_by_other', 'session', true, 'Ready → Done: adds “A review by someone other than who did the work: by another person or agent”; drops “A review by someone other than who did the work: by another session”'],
    ['no_open', { findings: ['blocker', 'major'], questions: true }, { findings: ['blocker', 'major'], items: true }, 'Ready → Done: adds “Every item done or dropped”; drops “No open questions”'],
    ['no_open', { items: true }, { items: 'unverified' }, 'Ready → Done: adds “Every item done or dropped, each done one with its evidence”; drops “Every item done or dropped”'],
    ['no_open_waits', undefined, WAIT_KINDS, 'Ready → Done: adds “No open waits (a person may move anyway, on the record)”'],
    ['no_open_waits', undefined, ['ticket'], 'Ready → Done: adds “No open waits of these kinds: ticket (a person may move anyway, on the record)”'],
    ['allowed_roles', undefined, ['lead'], 'Ready → Done: roles that may make it: any → lead'],
    ['allowed_roles', ['lead', 'owner'], ['owner', 'triager'], 'Ready → Done: roles that may make it: adds triager; takes away lead'],
    ['allowed_roles', ['lead'], undefined, 'Ready → Done: roles that may make it: lead → any'],
  ])('%s %j → %j', (guard, before, after, words) => expect(rule(guard, before, after)).toBe(words))

  it('says a project’s rule by its steps, and the moves of a shared rule beneath', () => {
    expect(rule('requires_claim', undefined, true, 'arc_workflow.moves.idea->ready')).toBe('Idea → To shape: adds “A claim on the project, for an agent”')
    expect(said({ path: 'arc_workflow.moves.idea->done.guards.requires_summary_edit', after: 'true', moves: ['idea->done', 'ready->done'] })).toBe(
      '2 moves that share a rule: adds “The summary edited since it entered the step it leaves” | On Idea → Built and To shape → Built',
    )
  })

  it('says the rules of a move that is added, or who may make one with none', () => {
    const made = [
      { name: 'label', value: 'close' },
      { name: 'guards.allowed_roles', value: '["lead"]' },
      { name: 'guards.human_only', value: 'true' },
      { name: 'guards.no_open', value: '{"questions":true}' },
      { name: 'guards.requires_reason', value: 'true' },
    ]
    expect(said({ path: 'moves.ready->done', after: 'ready->done', with: made })).toBe('Allows Ready → Done | Label: close. Human only; Roles that may make it: lead. Before it moves: No open questions; A reason, given with the move.')
    expect(said({ path: 'moves.ready->done', after: 'ready->done' })).toBe('Allows Ready → Done | No rules: anyone who may move tickets can make it.')
    expect(said({ path: 'arc_workflow.moves.idea->done', after: 'idea->done' })).toBe('Allows Idea → Built | No rules of its own: the projects permission decides who makes it.')
    expect(moveRules([{ name: 'label', value: 'close' }], 'Ready')).toBe('Label: close. No rules: anyone who may move tickets can make it.')
  })
})

describe('a rule taken away (BAT-298)', () => {
  const c = (path: string, before: unknown, after: unknown, json = true): Change => ({ path, before: before === undefined ? '' : json ? JSON.stringify(before) : String(before), after: after === undefined ? '' : json ? JSON.stringify(after) : String(after) })
  it.each([
    [c('moves.ready->done.guards.human_only', true, undefined), true],
    [c('arc_workflow.moves.idea->ready.guards.requires_reason', true, undefined), true],
    [c('moves.ready->done.guards.allowed_roles', ['lead'], undefined), true],
    [c('moves.ready->done.guards.no_open', { items: 'mover', questions: true }, { items: 'mover' }), true],
    [c('states.doing.awaits_human', true, undefined), true],
    [c('states.doing.required_fields', 'goal, owner', 'goal', false), true],
    [c('states.doing.required_one_of', [['pr'], ['commit']], undefined), true],
    [c('states.doing.approvers', 'arcs', undefined, false), true],
    [{ path: 'states.qa', before: 'qa', after: '', with: [{ name: 'awaits_human', value: 'true' }] }, true],
    [{ path: 'arc_workflow.states.plan-review', before: 'plan-review', after: '', with: [{ name: 'approvers', value: 'arcs' }] }, true],
    [{ path: 'moves.ready->done.guards.no_open', before: '…{"items"…', after: '…{"que…', cut: true }, true],
    [c('moves.ready->done.guards.human_only', undefined, true), false],
    [c('moves.ready->done.guards.allowed_roles', ['lead'], ['lead', 'owner']), false],
    [c('moves.ready->done.label', 'Ship', undefined, false), false],
    [c('states.doing.required_fields', 'goal', 'goal, owner', false), false],
    [c('states.doing.label', 'Doing', 'At work', false), false],
    [{ path: 'states.qa', before: 'qa', after: '' }, false],
    [{ path: 'moves.ready->done', before: 'ready->done', after: '' }, false],
    [c('labels', ['a'], undefined), false],
  ])('%j: %s', (change, drops) => expect(dropsRule(change)).toBe(drops))
})

describe('what a folded list may leave to its count (BAT-298)', () => {
  const c = (path: string, before = '', after = '', made?: string): Change => ({ path, before, after, ...(made ? { with: [{ name: made, value: 'true' }] } : {}) })
  it.each([
    [c('states.doing.label', 'Doing', 'At work'), true],
    [c('states.order', 'ready, doing', 'doing, ready'), true],
    [c('states.qa', '', 'qa', 'after'), true],
    [c('states.doing.awaits_human', 'false', 'true'), true],
    [c('states.doing.required_fields', 'goal', 'goal, owner'), true],
    [c('states.doing.wip', '3', '2'), true],
    [c('moves.ready->done.guards.human_only', '', 'true'), true],
    [c('moves.ready->done.guards.allowed_roles', '["lead","qa"]', '["lead"]'), true],
    [c('moves.ready->done.guards.allowed_roles', '', '["lead"]'), true],
    [c('moves.ready->done', 'ready->done', ''), true],
    [c('moves.ready->done', '', 'ready->done', 'guards.human_only'), true],
    [c('arc_workflow.moves.idea->ready', '', 'idea->ready', 'guards.human_only'), true],
    [c('moves.ready->done', '', 'ready->done'), false],
    [c('moves.ready->done', '', 'ready->done', 'guards.requires_reason'), false],
    [c('arc_workflow.moves.idea->ready', '', 'idea->ready'), false],
    [c('states.doing.wip', '3', '6'), false],
    [c('states.doing.wip', '3', ''), false],
    [c('states.doing.category', 'review', 'active'), false],
    [c('states.doing.approve_to', 'qa', 'done'), false],
    [c('states.doing.approve_to', 'qa', ''), false],
    [c('states.doing.approve_to', '', 'done'), false],
    [c('moves.doing->ready.coordinator_power', '', 'other_moves'), false],
    [c('moves.doing->ready.coordinator_power', 'review_moves', ''), false],
    [c('moves.doing->v1.2.coordinator_power', '', 'other_moves'), false],
    [c('moves.v1.2->v1.3.guards.human_only', 'true', ''), false],
    [c('moves.doing->v1.2', '', 'doing->v1.2'), false],
    [c('states.doing.required_one_of', 'pr, or commit', 'pr, or commit, or note'), false],
    [c('moves.ready->done.guards.allowed_roles', '["lead"]', '["lead","qa"]'), false],
    [c('moves.ready->done.guards.human_only', 'true', ''), false],
    [c('moves.ready->done.label', 'Ship', 'approve'), false],
    [c('workflow.initial', 'ready', 'doing'), false],
    [c('limits', '{"workspace":4}', '{"workspace":40}'), false],
    [c('grants', '', '{"claim_takeover":["qa"]}'), false],
    [c('a_key_of_later', '', 'true'), false],
  ])('%j: %s', (change, may) => expect(mayFold(change)).toBe(may))
})

describe('a text someone wrote never reads as the page’s own words (BAT-298)', () => {
  const move = (text: string) => said({ path: 'moves.ready->done', after: 'ready->done', with: [{ name: 'guards.requires_reason', value: 'true' }, { name: 'label', value: text }] })
  it('stands in quotes when it has a mark that would end it', () => {
    expect(move('Ship')).toBe('Allows Ready → Done | Label: Ship. Anyone who may move tickets can make it. Before it moves: A reason, given with the move.')
    expect(move('Ship. Human only')).toBe('Allows Ready → Done | Label: "Ship. Human only". Anyone who may move tickets can make it. Before it moves: A reason, given with the move.')
    expect(move('Ship\nHuman only')).toContain('Label: "Ship\\nHuman only".')
    expect(said({ path: 'states.qa', after: 'qa', with: [{ name: 'after', value: '' }, { name: 'description', value: 'Checked. Awaits a human' }] })).toContain('Description: “Checked. Awaits a human”.')
    expect(said({ path: 'states.qa', after: 'qa', with: [{ name: 'after', value: '' }, { name: 'description', value: 'Say "ready"”.\nAwaits a human' }] })).toContain('Description: “Say "ready"".\nAwaits a human”.')
    expect(said({ path: 'states.ready.label', before: 'A → B', after: 'C' })).not.toBe(said({ path: 'states.ready.label', before: 'A', after: 'B → C' }))
    const forged = reviewLabel({ workflow: { ...cfg.workflow, states: [{ name: 'done', label: 'Done: adds “Human only”' }] } } as unknown as Config, cfg)
    expect(changeWords({ path: 'moves.ready->done.guards.human_only', before: 'true', after: '' }, forged).text).toBe('Ready → "Done: adds “Human only”": drops “Human only”')
  })

  it('shows the characters a reader does not see', () => {
    expect(said({ path: 'states.ready.label', before: 'Ready', after: 'R\u202eydae' })).toBe('Ready: display name Ready → R[U+202E]ydae')
    expect(said({ path: 'agent_rules', before: '"Claim"', after: '"Cl\u200baim"' })).toBe('Agent rules: Claim → Cl[U+200B]aim')
    expect(said({ path: 'states.ready.label', before: 'Ready', after: 'R\u2028Done' })).toBe('Ready: display name Ready → R[U+2028]Done')
    expect(changeWords({ path: 'agent_rules', before: '', after: JSON.stringify('Claim.\r\nHuman\u2066 only: none') }, label).lines!.rows).toEqual([{ after: 'Claim.' }, { after: 'Human[U+2066] only: none' }])
  })

  it('takes a state for what it is, whatever its key', () => {
    const order: Change = { path: 'states.order', before: '', after: 'order', with: [{ name: 'after', value: 'ready' }] }
    expect(changeWords(order, label)).toMatchObject({ mark: '+', text: 'State order added (key order)' })
    expect(needsConfirm([order], [], {}, [])).toBe(true)
    expect(changeWords({ path: 'states.qa.label', before: '', after: 'qa.label', with: [{ name: 'after', value: 'ready' }] }, label).text).toBe('State "qa.label" added (key qa.label)')
    expect(said({ path: 'states.order', before: 'ready, doing', after: 'doing, ready' })).toBe('Column order: Doing (doing), Ready')
  })
})

describe('the rest of a config', () => {
  it('says what holds once a value is taken away, and a length of time in words', () => {
    expect(sectionWords('others_may_answer', 'false', '')).toBe('Others may answer: false → true (the default)')
    expect(sectionWords('flow_checks', '"off"', '')).toBe('Flow checks: off → warn (the default)')
    expect(sectionWords('coordinators', '{"agents":["robin"],"powers":{"close":false}}', '{"agents":["robin"]}')).toBe('Coordinators: powers close false → true (the default)')
    expect(sectionWords('pickup', '{"take_max_s":3600}', '{"take_max_s":7200}')).toBe('Time an agent has to pick up: take max 1 hour → 2 hours')
    expect(said({ path: 'states.doing.approve_to', before: 'qa', after: 'done' })).toContain('Approve leads to Done, not ')
    expect(said({ path: 'states.ready.approve_to', before: 'done', after: '' })).toBe('Ready: no longer has an Approve, which led to Done')
    expect(said({ path: 'states.ready.approve_to', before: '', after: 'done' })).toBe('Ready: now has an Approve, which leads to Done')
    expect(needsConfirm([{ path: 'states.order', before: 'ready, done', after: 'done, ready' }, { path: 'states.ready.approve_to', before: 'done', after: '' }], [], {}, [])).toBe(true)
    expect(meanwhileWords({ saves: [], version: 4, changes: [{ path: 'states.ready.approve_to', before: '', after: 'done' }], label, clock: String }).what).toBe(' (version 4): Ready’s Approve changed.')
  })

  it('says which moves a coordinator can now make, and can no longer, by the power’s name on its card (BAT-301)', () => {
    const one = { path: 'moves.doing->ready.coordinator_power', before: '', after: 'other_moves' }
    const two = { ...one, before: 'review_moves', after: '', moves: ['doing->ready', 'qa->ready'] }
    expect(said(one)).toBe(`A coordinator can now make ${label('doing')} → Ready, by the power “Other people-only moves”`)
    expect(changeWords(two, label)).toEqual({ mark: '~', text: 'A coordinator can no longer make 2 moves, which the power “Approve and send back” allowed', sub: `The moves: ${label('doing')} → Ready and ${label('qa')} → Ready` })
    expect(needsConfirm([{ path: 'states.order', before: 'ready, doing', after: 'doing, ready' }, one], [], {}, [])).toBe(true)
    expect(coordinatorGains([two, one, { ...one, path: `arc_workflow.${one.path}` }], (k) => k)).toEqual([
      'A coordinator can now make doing → ready, by the power “Other people-only moves”.',
      'Project workflow: A coordinator can now make doing → ready, by the power “Other people-only moves”.',
    ])
    expect(theirChanges([two])).toEqual([{ ...two, before: '', after: 'review_moves' }])
  })

  it('says what a state is added with, and tells two states of one name apart', () => {
    const made = ['after=ready', 'label=Doing', 'category=review', 'awaits_human=true', 'required_fields=goal, size', 'wip=3'].map((x) => ({ name: x.split('=')[0], value: x.split('=')[1] }))
    expect(said({ path: 'states.qa', after: 'qa', with: made })).toBe('State Doing (qa) added (key qa) | After Ready. Display name: Doing. Category: review. Awaits a human. Required fields: goal and size. WIP limit: 3.')
    expect(said({ path: 'arc_workflow.states.done', after: 'done', with: [{ name: 'after', value: '' }, { name: 'label', value: 'Built' }, { name: 'approvers', value: 'arcs' }] })).toBe('Step Built added (key done) | First. Approved by the projects approvers.')
  })

  it('says lists by what is added and taken away, and in the new order when it changed', () => {
    expect(listChange(['a', 'b'], ['a', 'b', 'c'])).toBe('adds c')
    expect(listChange(['a', 'b', 'c'], ['a'])).toBe('takes away b and c')
    expect(listChange(['a', 'b'], ['b', 'a'])).toBe('in the order b, a')
    expect(listChange(['…', 'b', '…'], ['…', 'b', 'x', '…'])).toBe('adds x; in the order …, b, x, …')
    expect(said({ path: 'states.ready.required_fields', before: 'goal', after: 'goal, size' })).toBe('Ready: required fields adds size')
    expect(said({ path: 'labels', before: '["checkout"]', after: '["checkout","returns"]' })).toBe('Labels: adds returns')
  })

  it('says a section by the parts that differ', () => {
    expect(sectionWords('fields', '{"size":{"type":"text","max":40}}', '{"size":{"type":"text","max":80},"team":{"type":"text"}}')).toBe('Fields: size max 40 → 80; team not set → (type: text)')
    expect(sectionWords('decision_kinds', '[{"name":"merge","answerable_by":["human"]}]', '[{"name":"merge","answerable_by":["human","any"]}]')).toBe('Decision kinds: merge answerable by adds any')
    expect(sectionWords('agent_rules', '"…opens it."', '"…closes it."')).toBe('Agent rules: …opens it. → …closes it.')
    expect(said({ path: 'timings', before: '{}', after: '{"quiet_hours":0}' })).toBe('Timings: Quiet hours 4 (the default) → 0')
    expect(said({ path: 'arc_workflow', before: 'default', after: 'own' })).toBe('Kept as the workspace’s own: it no longer follows Baton’s default')
  })

  it('says that a change is cut short', () => {
    expect(said({ path: 'fields', before: '…{"a":1', after: '…{"b":2', cut: true })).toBe('Fields: …{"a":1 → …{"b":2 | Cut short: too long to show whole here, so more of it may differ.')
  })
})

describe('what someone else saved', () => {
  it('keeps the project workflow’s changes its own, and claims no rule it was not told', () => {
    const theirs = theirChanges([
      { path: 'arc_workflow.states.done', before: 'done', after: '', with: [{ name: 'after', value: 'ready' }], moves: ['idea->done'] },
      { path: 'arc_workflow.moves.idea->ready.guards.human_only', before: '', after: 'true', moves: ['idea->ready', 'done->ready'] },
      { path: 'moves.ready->done', before: 'ready->done', after: '', with: [{ name: 'guards.human_only', value: 'true' }] },
    ])
    expect(theirs.map((c) => [c.path, c.before, c.after, c.moves?.length, c.untold])).toEqual([
      ['arc_workflow.states.done', '', 'done', undefined, undefined],
      ['arc_workflow.moves.idea->done', '', 'idea->done', undefined, true],
      ['arc_workflow.moves.idea->ready.guards.human_only', 'true', '', 2, undefined],
      ['moves.ready->done', '', 'ready->done', undefined, undefined],
    ])
    const alert = (from: number) => meanwhileWords({ saves: [], version: 3, changes: theirs.slice(from), label, clock: () => '' }).what
    expect(alert(1)).toBe(' (version 3): in the project workflow: Allows Idea → Built; in the project workflow: 2 moves that share a rule: drops “Human only”, on Idea → To shape and Built → To shape; Allows Ready → Done, human only.')
  })

  it('asks for the whole list when the first answer leaves changes out, and keeps its warnings', async () => {
    const c = (n: number) => Array.from({ length: n }, (_, i) => ({ path: `labels${i}`, before: '', after: '1' }))
    const ask = async (full: boolean) => (full ? { config_version: 1, changes: c(50), changes_more: 1, warnings: [] } : { config_version: 1, changes: c(40), changes_more: 11, warnings: ['floor'] })
    expect(await everyChange(ask)).toMatchObject({ changes_more: 1, warnings: ['floor'], changes: c(50) })
  })
})

// The values a config may give each setting, those that are easily confused
// among them: "" and "none", a list and its entries joined, one order and
// another, a label that is the key.
const TEXTS = ['', 'none', '"none"', 'ready', 'Ready', 'Line one.\nLine two.', '…closes it', 'a and b']
const LISTS = [[], ['a'], ['b'], ['a', 'b'], ['b', 'a'], ['a and b'], ['a, b'], ['a', 'b', 'c'], ['none'], ['…', 'a', '…'], ['…', 'b', '…']]
const json = (xs: unknown[]) => xs.map((x) => (x === undefined || (Array.isArray(x) && !x.length) ? '' : JSON.stringify(x)))
const FLAG = ['', 'true']
const GUARDS: Record<string, string[]> = {
  human_only: FLAG,
  requires_reason: FLAG,
  requires_claim: FLAG,
  requires_summary_edit: FLAG,
  requires_handoff: FLAG,
  settle_items: FLAG,
  review_by_other: json([undefined, true, 'session']),
  allowed_roles: json(LISTS),
  no_open_waits: json([undefined, WAIT_KINDS, [...WAIT_KINDS].reverse(), ['ticket'], ['ticket', 'role'], ['role', 'ticket']]),
  no_open: json([undefined, ...[undefined, ['blocker'], ['blocker', 'major'], ['major', 'blocker']].flatMap((findings) => [undefined, true, 'unverified'].flatMap((items) => [undefined, true].map((questions) => ({ findings, items, questions })))).filter((x) => Object.values(x).some(Boolean))]),
}
const STATE: Record<string, string[]> = {
  label: TEXTS.slice(0, 5),
  description: TEXTS,
  category: ['active', 'review'],
  awaits_human: ['false', 'true'],
  approvers: ['', 'arcs'],
  required_fields: ['', 'a', 'b', 'a, b', 'b, a', 'a, b, c'],
  required_one_of: ['', 'a and b', 'a and b, or c'],
  wip: ['', '1', '2'],
}
const SECTIONS: Record<string, string[]> = {
  labels: json(LISTS).map((x) => x || '[]'),
  severities: json(LISTS.slice(1)),
  agent_rules: json(TEXTS),
  answers_need_web: ['', 'true', 'false'],
  arc_workflow: ['default', 'own'],
  fields: json([{}, { a: { type: 'text' } }, { a: { type: 'text', max: 2 } }, { a: { type: 'text', max: 20 } }, { b: { type: 'text' } }, { a: { type: 'enum', values: ['x', 'y'] } }, { a: { type: 'enum', values: ['y', 'x'] } }, { a: { type: 'text' }, b: { type: 'text' } }]),
  decision_kinds: json([[{ name: 'merge', roles: ['a'] }], [{ name: 'merge', roles: ['b'] }], [{ name: 'merge' }, { name: 'scope' }], [{ name: 'scope' }, { name: 'merge' }], [{ name: 'merge', delegable: true }]]),
  timings: json([{}, { lease_s: 900 }, { lease_s: 901 }, { quiet_hours: 0 }, { quiet_hours: 4 }, { idle_limit_s: 900 }]),
  limits: json([{}, { workspace: 2 }, { roles: { a: 2 } }, { roles: { a: 3 } }, { roles: { b: 2 } }]),
  grants: json([{}, { claim_takeover: [] }, { claim_takeover: ['a'] }, { finding_decline: ['a'] }]),
}

describe('two different changes', () => {
  it('never read the same', () => {
    // A small fixed generator, so a failure is found again.
    let seed = 298
    const next = (n: number) => (seed = (seed * 48271) % 2147483647) % n
    const of = <T,>(xs: readonly T[]) => xs[next(xs.length)]
    const settings = (from: Record<string, string[]>, prefix = '') =>
      Object.entries(from).flatMap(([name, values]) => {
        const value = next(3) ? '' : of(values)
        return value && value !== 'false' ? [{ name: prefix + name, value }] : []
      })
    const change = (): Change => {
      const at = next(2) ? 'arc_workflow.' : ''
      const key = of(['ready', 'done', at ? 'idea' : 'doing', 'new'])
      const move = `${of(['ready', 'idea'])}->${of(['done', 'new'])}`
      switch (next(5)) {
        case 0:
          return { path: `${at}states.${key}`, before: '', after: key, with: [{ name: 'after', value: of(['', 'ready', 'done']) }, ...settings(STATE)] }
        case 1:
          return { path: `${at}moves.${move}`, before: '', after: move, with: [...(next(2) ? [{ name: 'label', value: of(TEXTS.slice(1)) }] : []), ...settings(GUARDS, 'guards.')] }
        case 2: {
          const guard = of(Object.keys(GUARDS))
          return { path: `${at}moves.${move}.guards.${guard}`, before: of(GUARDS[guard]), after: of(GUARDS[guard]), ...(next(3) ? {} : { moves: [move, 'qa->done'] }) }
        }
        case 3: {
          const member = of(Object.keys(STATE))
          return { path: `${at}states.${key}.${member}`, before: of(STATE[member]), after: of(STATE[member]) }
        }
      }
      const path = of(Object.keys(SECTIONS))
      return { path, before: of(SECTIONS[path]), after: of(SECTIONS[path]) }
    }
    const read = (c: Change) => {
      // A state added is named as the proposal names it.
      const state = /states\.(\w+)$/.exec(c.path)?.[1]
      const made = { initial: '', transitions: [], states: state ? [{ name: state, category: '', label: c.with?.find((x) => x.name === 'label')?.value }] : [] }
      const w = changeWords(c, state ? reviewLabel({ workflow: made, arc_workflow: made }, cfg) : label)
      return `${ofProjects(c) ? 'Project workflow' : ''}|${w.mark}|${w.text}|${w.sub ?? ''}`
    }
    const seen = new Map<string, string>()
    const same: string[] = []
    let n = 0
    for (let i = 0; i < 60_000; i++) {
      const c = change()
      if (c.before === c.after) continue
      n++
      const [words, what] = [read(c), JSON.stringify(c)]
      // The reader knows the config that is stored, and so what was.
      const first = seen.get(c.before + words)
      if (first === undefined) seen.set(c.before + words, what)
      else if (first !== what) same.push(`${words}\n  ${first}\n  ${what}`)
    }
    expect(same.slice(0, 5)).toEqual([])
    expect(n).toBeGreaterThan(10_000)
    expect(seen.size).toBeGreaterThan(3_000)
  })
})
