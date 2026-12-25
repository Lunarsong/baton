import { describe, expect, it } from 'vitest'
import { addedWords, arcPhase, arcSteps, beforeWords, callWordParts, childWait, decisionAsks, decisionCall, decisionKeys, dropWords, evidenceWords, firstStateNeeds, decisionsFact, hillReason, makeWords, noneWords, planTitle, waitsFact, owedWords, owesViewer, rowWho, planApproval, planCounts, planGroups, planSteps, plannedWords, planTally, planWordParts, pausedSince, positionWords, readyHeldWords, settledWords, shapePressed, smallerPausedWords, stateWords, stepMark, stepNames, stepsWithNone, touchesArc, waitsForAnyone, waitsOnMe, type ArcChild } from './arcPage'

describe('arcPhase', () => {
  const wf = [
    { name: 'idea', category: 'backlog' },
    { name: 'to-shape', category: 'ready' },
    { name: 'shaping', category: 'active' },
    { name: 'plan-review', category: 'review', approvers: 'arcs' },
    { name: 'building', category: 'active' },
    { name: 'checking', category: 'review', approvers: 'arcs' },
    { name: 'done', category: 'done' },
    { name: 'dropped', category: 'closed' },
  ]
  it('reads the phase from the shape: before, at and after each approval', () => {
    expect(['idea', 'to-shape', 'shaping', 'plan-review', 'building', 'checking', 'done', 'dropped'].map((s) => arcPhase(wf, s))).toEqual(['shaping', 'shaping', 'shaping', 'plan-review', 'building', 'checking', 'done', 'closed'])
  })
  it('never from the state names: renamed states give the same phases', () => {
    const renamed = wf.map((s, i) => ({ ...s, name: `s${i}` }))
    expect(renamed.map((s) => arcPhase(renamed, s.name))).toEqual(['shaping', 'shaping', 'shaping', 'plan-review', 'building', 'checking', 'done', 'closed'])
  })
  it('a workflow with no approval, or a state it does not have, reads as building', () => {
    expect(arcPhase(wf.map(({ approvers: _a, ...s }) => s), 'shaping')).toBe('building')
    expect(arcPhase(wf, 'gone')).toBe('building')
  })
})

const item = (id: string, position: number, state: 'open' | 'done' | 'dropped' = 'open') => ({ id, text: `Item ${id}`, position, state })
const child = (key: string, category: string, fromItem?: string): ArcChild => ({ key, title: key, state: category, category, fromItem })

describe('planGroups', () => {
  it('puts each ticket under the item it was made from, in the items’ order, and the rest after the plan', () => {
    const { groups, added, dropped } = planGroups(
      [item('b', 2), item('a', 1), item('x', 3, 'dropped')],
      [child('PA-21', 'done', 'a'), child('PA-27', 'ready', 'a'), child('PA-25', 'in_progress', 'b'), child('PA-60', 'backlog'), child('PA-61', 'ready', 'x')],
    )
    expect(groups.map((g) => [g.item.id, g.children.map((c) => c.key), g.done])).toEqual([
      ['a', ['PA-21', 'PA-27'], 1],
      ['b', ['PA-25'], 0],
    ])
    // A ticket of no item is added after the plan; one of a dropped item is on a dropped step (R405).
    expect(added.map((c) => c.key)).toEqual(['PA-60'])
    expect(dropped.map((c) => c.key)).toEqual(['PA-61'])
    // The head counts steps by their own state, then every ticket: neither a nor b is settled done.
    expect(planCounts(groups, [...added, ...dropped])).toBe('0 of 2 steps done · 5 tickets')
    expect(planCounts(groups, [])).toBe('0 of 2 steps done · 3 tickets')
  })
  it('a dropped step is no step of the plan: listed apart, in order, with the tickets still made from it, and counted nowhere', () => {
    const { groups, added, dropped, gone } = planGroups(
      [item('b', 2, 'done'), item('y', 4, 'dropped'), item('a', 1), item('x', 3, 'dropped')],
      [child('PA-21', 'done', 'a'), child('PA-61', 'ready', 'x'), child('PA-63', 'backlog', 'x'), child('PA-60', 'backlog'), child('PA-62', 'ready', 'gone')],
    )
    // The plan numbers its live steps only, open and done.
    expect(groups.map((g) => [g.item.id, g.children.map((c) => c.key), g.done])).toEqual([
      ['a', ['PA-21'], 1],
      ['b', [], 0],
    ])
    // Dropped steps, apart and in the plan's order, each with the tickets still on it.
    expect(gone.map((g) => [g.item.id, g.children.map((c) => c.key)])).toEqual([
      ['x', ['PA-61', 'PA-63']],
      ['y', []],
    ])
    // A ticket of a dropped step is on its own list, apart from those added after the plan, until it moves onto an open step (R405).
    expect(added.map((c) => c.key)).toEqual(['PA-60', 'PA-62'])
    expect(dropped.map((c) => c.key)).toEqual(['PA-61', 'PA-63'])
    // A step is done when it is settled done, not when its tickets are: a's one ticket is done, a is open. No dropped step is counted.
    expect(planCounts(groups, [...added, ...dropped])).toBe('1 of 2 steps done · 5 tickets')
    expect(planCounts(groups.slice(1, 2), [])).toBe('1 of 1 step done · 0 tickets')
    // The same numbers for R465's line under the title (StepsLine): no dropped step, done by the step's own state.
    expect(planSteps(groups)).toEqual({ done: 1, total: 2 })
    expect(planSteps([])).toEqual({ done: 0, total: 0 })
    expect(stepMark(groups[1]!)).toEqual({ count: false, state: 'done' })
  })
  it('before the approval: every ticket under the arc, wherever it is made from, the live steps, and how many have none (R114)', () => {
    const p = planGroups([{ ...item('a', 1), made_count: 2 }, item('b', 2), item('c', 3), item('x', 4, 'dropped')], [child('PA-5', 'backlog', 'a'), child('PA-6', 'backlog', 'a'), child('PA-7', 'backlog', 'x'), child('PA-8', 'backlog')])
    expect(planTally(p)).toEqual({ tickets: 4, steps: 3, none: 2 })
    // A step has a ticket by item.list's made_count, as the Later lane and the Dashboard count it: one made from it
    // that is no child of the arc (a smaller arc's, or a task's) counts too.
    const deep = planGroups([{ ...item('a', 1), made_count: 1 }, item('b', 2)], [])
    expect(planTally(deep)).toEqual({ tickets: 0, steps: 2, none: 1 })
    expect(planTally({ groups: [], added: [], dropped: [] })).toEqual({ tickets: 0, steps: 0, none: 0 })
    // Only off-step tickets and one on a dropped step: they count, and no live step has one.
    const off = planGroups([item('a', 1), item('x', 2, 'dropped')], [child('PA-7', 'backlog', 'x'), child('PA-8', 'backlog')])
    expect(planTally(off)).toEqual({ tickets: 2, steps: 1, none: 1 })
    expect([noneWords({ steps: 3, none: 0 }), noneWords({ steps: 3, none: 1 }), noneWords({ steps: 3, none: 2 }), noneWords({ steps: 1, none: 1 }), noneWords({ steps: 3, none: 3 })]).toEqual(['', '1 of 3 steps has none', '2 of 3 steps have none', 'its step has none', 'none of its 3 steps has one'])
  })
  it('says a plan by the tickets that exist and the steps with none, never the steps as tickets (R114)', () => {
    expect(planWordParts({ tickets: 3, steps: 2, none: 1 }, 'PA-3')).toEqual(['3 tickets', ' under PA-3, 1 of 2 steps has none'])
    expect(planWordParts({ tickets: 2, steps: 2, none: 0 }, 'PA-3')).toEqual(['2 tickets', ' under PA-3'])
    expect(planWordParts({ tickets: 0, steps: 3, none: 3 }, 'PA-3')).toEqual(['3 steps', ', no ticket yet'])
    expect(plannedWords('plan-1', { tickets: 0, steps: 3, none: 3 })).toBe('Planned by plan-1: 3 steps, no ticket yet')
    expect(plannedWords('plan-1', { tickets: 2, steps: 1, none: 1 })).toBe('Planned by plan-1: 2 tickets, its step has none')
    expect(plannedWords(undefined, { tickets: 1, steps: 1, none: 0 })).toBe('The plan: 1 ticket')
    expect(plannedWords('plan-1', { tickets: 0, steps: 0, none: 0 })).toBeUndefined()
    expect(plannedWords('plan-1', undefined)).toBeUndefined()
  })
  it('names the live steps with none by number, and the call says the tickets under the steps when every one is on a step (R408)', () => {
    const made = (id: string, position: number, n: number, state: 'open' | 'dropped' = 'open') => ({ ...item(id, position, state), made_count: n })
    const p = planGroups([made('a', 1, 2), made('x', 2, 0, 'dropped'), made('b', 3, 0), made('c', 4, 1), made('d', 5, 0)], [])
    expect(stepsWithNone(p.groups)).toEqual([2, 4])
    expect([stepNames([6]), stepNames([2, 6]), stepNames([2, 4, 6])]).toEqual(['step 6', 'steps 2 and 6', 'steps 2, 4 and 6'])
    expect(callWordParts({ tickets: 10, steps: 6, none: 1 }, [6], 10, 'PA-3')).toEqual(['10 tickets', ' under 6 steps, step 6 has none'])
    expect(callWordParts({ tickets: 3, steps: 2, none: 1 }, [2], 2, 'PA-3')).toEqual(['3 tickets', ' under PA-3, step 2 has none'])
    expect(callWordParts({ tickets: 4, steps: 5, none: 2 }, [2, 5], 4, 'PA-3')).toEqual(['4 tickets', ' under 5 steps, steps 2 and 5 have none'])
    expect(callWordParts({ tickets: 2, steps: 6, none: 4 }, [1, 2, 3, 4], 2, 'PA-3')).toEqual(['2 tickets', ' under 6 steps, 4 of 6 steps have none'])
    expect(callWordParts({ tickets: 2, steps: 2, none: 2 }, [1, 2], 0, 'PA-3')).toEqual(['2 tickets', ' under PA-3, none of its 2 steps has one'])
    expect(callWordParts({ tickets: 6, steps: 6, none: 0 }, [], 6, 'PA-3')).toEqual(['6 tickets', ' under 6 steps'])
    expect(callWordParts({ tickets: 0, steps: 3, none: 3 }, [1, 2, 3], 0, 'PA-3')).toEqual(['3 steps', ', no ticket yet'])
  })
  it('counts only open steps as having none: a step settled done keeps its number and never has none (R408, R114)', () => {
    const p = planGroups([{ ...item('a', 1), made_count: 1 }, item('b', 2, 'done'), item('c', 3), item('x', 4, 'dropped')], [child('PA-5', 'backlog', 'a')])
    expect(stepsWithNone(p.groups)).toEqual([3])
    expect(planTally(p)).toEqual({ tickets: 1, steps: 3, none: 1 })
    expect(callWordParts(planTally(p), stepsWithNone(p.groups), 1, 'PA-3')).toEqual(['1 ticket', ' under 3 steps, step 3 has none'])
    expect(plannedWords('plan-1', planTally(p))).toBe('Planned by plan-1: 1 ticket, 1 of 3 steps has none')
    // Every open step has one: the done step with none leaves nothing to make.
    const settled = planGroups([{ ...item('a', 1), made_count: 1 }, item('b', 2, 'done')], [child('PA-5', 'backlog', 'a')])
    expect(stepsWithNone(settled.groups)).toEqual([])
    expect(planTally(settled)).toEqual({ tickets: 1, steps: 2, none: 0 })
  })
  it('leaves the tick off when a ticket made from a step is refused: the first state needs a field other than the goal, which the step fills (R408)', () => {
    const cfg = (st: { required_fields?: string[]; required_one_of?: string[][] }) => ({ workflow: { initial: 'backlog', states: [{ name: 'backlog', category: 'backlog', ...st }, { name: 'ready', category: 'ready', required_fields: ['summary.goal'] }], transitions: [] } })
    expect(firstStateNeeds(cfg({}))).toBe(false)
    expect(firstStateNeeds(cfg({ required_fields: ['severity'] }))).toBe(true)
    expect(firstStateNeeds(cfg({ required_fields: ['summary.goal'] }))).toBe(false)
    expect(firstStateNeeds(cfg({ required_fields: ['summary.goal', 'severity'] }))).toBe(true)
    expect(firstStateNeeds(cfg({ required_fields: ['summary.status'] }))).toBe(true)
    expect(firstStateNeeds(cfg({ required_one_of: [['merged_revision'], ['result_ref']] }))).toBe(true)
    expect(firstStateNeeds(undefined)).toBe(false)
  })
  it('says what approving with the tick makes (R408)', () => {
    expect(makeWords([6], 6)).toBe('a ticket is made from step 6, titled from the step')
    expect(makeWords([2, 6], 6)).toBe('a ticket is made from each of steps 2 and 6, titled from its step')
    expect(makeWords([1, 2, 3, 4], 12)).toBe('a ticket is made from each of the 4 steps with none, titled from its step')
    expect(makeWords([1, 2, 3, 4], 4)).toBe('a ticket is made from each of the 4 steps, titled from its step')
  })
})

describe('stepMark', () => {
  const g = (state: 'open' | 'done', kids: ArcChild[] = []) => ({ item: item('a', 1, state), children: kids })
  it('a step with no ticket shows its own state in place of the count', () => {
    expect(stepMark(g('open'))).toEqual({ count: false, state: 'open' })
    expect(stepMark(g('done'))).toEqual({ count: false, state: 'done' })
  })
  it('a step with tickets keeps its count', () => {
    expect(stepMark(g('open', [child('PA-2', 'done', 'a')]))).toEqual({ count: true })
    expect(stepMark(g('done', [child('PA-2', 'done', 'a')]))).toEqual({ count: true })
  })
})

describe('dropWords', () => {
  it('a dropped step says its reason once its whole read is in, and only "Dropped." until then', () => {
    expect(dropWords({ drop_reason: 'Out of scope.' }, true)).toBe('Dropped: Out of scope.')
    expect(dropWords({}, true)).toBe('Dropped, with no reason given.')
    expect(dropWords({}, false)).toBe('Dropped.')
  })
})

describe('evidenceWords', () => {
  it('names a pull request by its number, other kinds by their kind, an entry and an attachment', () => {
    expect(evidenceWords({ url: 'https://git.example.com/project-a/shop/pull/412', url_kind: 'pull_request' })).toBe('pull request #412')
    expect(evidenceWords({ url: 'https://git.example.com/a/b/-/merge_requests/9/', url_kind: 'pull_request' })).toBe('pull request #9')
    expect(evidenceWords({ url: 'https://git.example.com/a/b/pulls', url_kind: 'pull_request' })).toBe('pull request')
    expect(evidenceWords({ url: 'https://git.example.com/a/b/commit/0123456789abcdef', url_kind: 'commit' })).toBe('commit 0123456')
    expect(evidenceWords({ url: 'https://ci.example.org/runs/8812', url_kind: 'ci_run' })).toBe('CI run #8812')
    expect(evidenceWords({ url: 'https://ci.example.org/b/main', url_kind: 'branch' })).toBe('branch')
    expect(evidenceWords({ url: 'https://docs.example.org/notes/split' })).toBe('docs.example.org/notes/split')
    expect(evidenceWords({ entry: 'e_1' })).toBe('an entry on the project')
    expect(evidenceWords({ attachment: 'at_1' })).toBe('an attachment')
  })
})

describe('settledWords', () => {
  const now = new Date(2026, 10, 11, 9).getTime()
  const at = new Date(2026, 10, 10, 15).getTime()
  it('says who settled a step and when, and that no ticket was made from it', () => {
    // The handle alone, without the host an agent reported.
    const plan1 = { handle: 'plan-1', host_label: 'box-a' }
    expect(settledWords({ state: 'done', closed: { at, by: plan1 } }, 0, now)).toBe('plan-1 settled this step on Tue 10 Nov. No ticket was made from it.')
    expect(settledWords({ state: 'dropped', closed: { at, by: { handle: 'lead' } } }, 2, now)).toBe('lead dropped this step on Tue 10 Nov.')
  })
  it('says only when it was settled when the read names nobody, and nothing more before the read', () => {
    expect(settledWords({ state: 'done', closed: { at, by: {} } }, 1, now)).toBe('Settled on Tue 10 Nov.')
    expect(settledWords({ state: 'done' }, 0, now)).toBe('No ticket was made from it.')
  })
})

describe('arcSteps', () => {
  const states = [
    { name: 'idea', label: 'Idea', category: 'backlog' },
    { name: 'shaping', label: 'Shaping', category: 'in_progress' },
    { name: 'building', label: 'Building', category: 'in_progress' },
    { name: 'done', label: 'Done', category: 'done' },
    { name: 'dropped', label: 'Dropped', category: 'closed' },
  ]
  it('marks the steps before the current one past and sets a closed state aside', () => {
    expect(arcSteps(states, 'building').map((s) => [s.label, s.mark])).toEqual([
      ['Idea', 'past'],
      ['Shaping', 'past'],
      ['Building', 'current'],
      ['Done', 'next'],
      ['Dropped', 'aside'],
    ])
  })
  it('on a dropped arc marks no step past', () => {
    const s = arcSteps(states, 'dropped')
    expect(s.filter((x) => x.mark === 'past')).toEqual([])
    expect(s.find((x) => x.current)?.label).toBe('Dropped')
  })
})

describe('the lines’ words', () => {
  it('marks a child, ticket or smaller arc, by its wait', () => {
    const blocked = [{ key: 'PA-22', owed_by: '', decision: 'PA-D3' }, { key: 'PA-38', owed_by: 'lead' }, { key: 'PA-24', owed_by: 'PA-21' }]
    expect(childWait('PA-23', blocked, 'lead')).toBeUndefined()
    expect(childWait('PA-22', null, 'lead')).toBeUndefined()
    // A decision that asks me holds it: blocked by its key, and mine.
    expect(childWait('PA-22', blocked, 'lead', (d) => (d === 'PA-D3' ? 'you' : undefined))).toEqual({ decision: 'PA-D3', onMe: true })
    expect(childWait('PA-22', blocked, 'ria', () => undefined)).toEqual({ decision: 'PA-D3', onMe: false })
    // A wait I owe is mine with no decision; a wait on a ticket is no one's.
    expect(childWait('PA-38', blocked, 'lead')).toEqual({ decision: undefined, party: 'lead', onMe: true })
    expect(childWait('PA-24', blocked, 'lead')).toEqual({ decision: undefined, onMe: false })
    expect(childWait('PA-38', blocked, undefined)).toEqual({ decision: undefined, party: 'lead', onMe: false })
  })

  it('counts what waits on me', () => {
    expect(waitsOnMe([{ key: 'PA-22', owed_by: 'lead' }, { key: 'PA-24', owed_by: 'ria' }], 'lead')).toBe(1)
    expect(waitsOnMe(null, 'lead')).toBe(0)
    expect(waitsOnMe([{ key: 'PA-22', owed_by: 'lead' }], undefined)).toBe(0)
    // A decision wait has no owed_by (B2-G22): it waits on me when the decision asks me.
    const blocked = [{ key: 'PA-22', owed_by: '', decision: 'PA-D3' }, { key: 'PA-23', owed_by: '', decision: 'PA-D4' }, { key: 'PA-24', owed_by: 'lead' }]
    expect(waitsOnMe(blocked, 'lead', (d) => (d === 'PA-D3' ? 'you' : undefined))).toBe(2)
    expect(waitsOnMe(blocked, 'lead')).toBe(1)
  })
  it('finds the decision that holds the arc and asks me, with every ticket that waits on it', () => {
    const blocked = [{ key: 'PA-21', owed_by: 'rae' }, { key: 'PA-22', owed_by: '', decision: 'PA-D2' }, { key: 'PA-23', owed_by: '', decision: 'PA-D3' }, { key: 'PA-25', owed_by: '', decision: 'PA-D3' }]
    expect(decisionKeys(blocked)).toEqual(['PA-D2', 'PA-D3'])
    const read = new Map([
      ['PA-D2', { key: 'PA-D2', state: 'open', addressee: 'rae' }],
      ['PA-D3', { key: 'PA-D3', state: 'open', addressee: 'role:owner' }],
    ])
    const mine = (d: { key: string }) => (d.key === 'PA-D3' ? ('you' as const) : undefined)
    expect(decisionCall(blocked, read, mine)).toEqual({ d: read.get('PA-D3'), asks: 'you', waiting: ['PA-23', 'PA-25'] })
    expect(decisionCall(blocked, new Map([['PA-D3', { key: 'PA-D3', state: 'answered', addressee: 'lead' }]]), mine)).toBeUndefined()
    expect(decisionCall(blocked, undefined, mine)).toBeUndefined()
  })
  it('calls the overdue decision that asks the viewer, then the most urgent, then the rollup’s order (R469, BAT-212)', () => {
    const me = (d: Dv) => (d.addressee === 'lead' ? ('you' as const) : d.addressee === 'any_human' ? ('anyone' as const) : undefined)
    const blocked = [{ key: 'PA-5', owed_by: '', decision: 'PA-D2' }, { key: 'PA-6', owed_by: '', decision: 'PA-D1' }, { key: 'PA-7', owed_by: '', decision: 'PA-D3' }, { key: 'PA-9', owed_by: '', decision: 'PA-D4' }]
    type Dv = { key: string; state: string; addressee: string; urgency?: string; overdue?: boolean }
    const d = (key: string, urgency: string, overdue?: boolean, over: Partial<Dv> = {}): [string, Dv] => [key, { key, state: 'open', addressee: 'lead', urgency, overdue, ...over }]
    // PA-D2 comes first in the rollup, but PA-D1 is high.
    expect(decisionCall(blocked, new Map([d('PA-D2', 'normal'), d('PA-D1', 'high'), d('PA-D3', 'low')]), me)).toMatchObject({ d: { key: 'PA-D1' }, waiting: ['PA-6'] })
    // Overdue first, as Start here orders (R469): an overdue high before an urgent one, an overdue normal before a high one.
    expect(decisionCall(blocked, new Map([d('PA-D1', 'high', true), d('PA-D4', 'urgent')]), me)?.d.key).toBe('PA-D1')
    expect(decisionCall(blocked, new Map([d('PA-D1', 'high'), d('PA-D3', 'normal', true)]), me)?.d.key).toBe('PA-D3')
    // Both overdue, the more urgent; neither, the more urgent (BAT-212).
    expect(decisionCall(blocked, new Map([d('PA-D2', 'normal', true), d('PA-D4', 'urgent', true)]), me)?.d.key).toBe('PA-D4')
    // At one urgency, the overdue one; then the rollup's order.
    expect(decisionCall(blocked, new Map([d('PA-D2', 'normal'), d('PA-D3', 'normal', true)]), me)?.d.key).toBe('PA-D3')
    expect(decisionCall(blocked, new Map([d('PA-D3', 'normal'), d('PA-D2', 'normal')]), me)?.d.key).toBe('PA-D2')
    // A more urgent one that asks someone else, or is answered, is passed over.
    const other = new Map([d('PA-D2', 'low'), d('PA-D1', 'urgent', false, { addressee: 'rae' }), d('PA-D4', 'urgent', false, { state: 'answered' })])
    expect(decisionCall(blocked, other, me)?.d.key).toBe('PA-D2')
    // One asked of the viewer comes before one any person may answer, overdue and urgent though that is (BAT-259); of those for anyone, the same order.
    const any = { addressee: 'any_human' }
    expect(decisionCall(blocked, new Map([d('PA-D2', 'urgent', true, any), d('PA-D1', 'low')]), me)).toMatchObject({ d: { key: 'PA-D1' }, asks: 'you', waiting: ['PA-6'] })
    expect(decisionCall(blocked, new Map([d('PA-D1', 'low'), d('PA-D3', 'urgent', true, any)]), me)?.d.key).toBe('PA-D1')
    expect(decisionCall(blocked, new Map([d('PA-D2', 'urgent', false, any), d('PA-D3', 'low', true, any), d('PA-D4', 'high', false, any)]), me)).toMatchObject({ d: { key: 'PA-D3' }, asks: 'anyone', waiting: ['PA-7'] })
  })
  it('reads how a decision is the viewer’s as its own page offers its actions: asked of them, of anyone who may answer, or not theirs (ui_arc_any_decision; BAT-259)', () => {
    type V = Parameters<typeof decisionAsks>[1]
    const cfg = { decision_kinds: [{ name: 'technical', roles: [] }, { name: 'design', roles: ['designer'] }] } as never
    const how = (over: object, v: Partial<V> = {}, c = cfg) =>
      decisionAsks({ key: 'PA-D3', kind: 'technical', state: 'open', addressee: 'rae', raised: { by: { handle: 'impl-1' } }, who_can: {}, ...over } as never, { handle: 'lead', human: true, access: 'member', roles: ['owner'], ...v }, c)
    // Asked of them by handle, by a role they hold, among several (R406), or handed to them.
    expect(how({ addressee: 'lead' })).toBe('you')
    expect(how({ addressee: 'role:owner' })).toBe('you')
    expect(how({ addressees: ['rae', 'role:owner'] })).toBe('you')
    expect(how({ state: 'delegated', delegated_to: 'lead' })).toBe('you')
    expect(how({ addressees: ['any_human', 'lead'] })).toBe('you')
    // Asked of any person: of everyone who may answer it, never of a viewer-access member nor of one its kind keeps out.
    expect(how({ addressee: 'any_human' })).toBe('anyone')
    expect(how({ addressee: 'any_human' }, { access: 'viewer' })).toBeUndefined()
    expect(how({ addressee: 'any_human', kind: 'design' })).toBeUndefined()
    expect(how({ addressee: 'any_human', kind: 'design' }, { roles: ['designer'] })).toBe('anyone')
    expect(how({ state: 'delegated', delegated_to: 'lead' }, { access: 'viewer' })).toBeUndefined()
    // Not theirs: asked of someone else, of a role a viewer holds, or handed on by them.
    expect(how({})).toBeUndefined()
    expect(how({ addressee: 'role:reviewer' })).toBeUndefined()
    expect(how({ addressee: 'role:owner' }, { access: 'viewer' })).toBeUndefined()
    expect(how({ addressee: 'lead', state: 'delegated', delegated_to: 'rae' })).toBeUndefined()
    // Escalated past its deadline, it is anyone's who may take it: an admin's alone where only the one asked answers.
    expect(how({ escalated_at: 5 })).toBe('anyone')
    const alone = { decision_kinds: [{ name: 'technical', roles: [] }], others_may_answer: false } as never
    expect(how({ escalated_at: 5 }, {}, alone)).toBeUndefined()
    expect(how({ escalated_at: 5 }, { access: 'admin' }, alone)).toBe('anyone')
    // Answered, it is theirs only while they ratify it.
    expect(how({ addressee: 'lead', state: 'answered' })).toBeUndefined()
    expect(how({ addressee: 'role:reviewer', state: 'answered', ratification: 'pending', ratified_by: 'role:owner' })).toBe('you')
    expect(how({ addressee: 'role:reviewer', state: 'answered', ratification: 'pending', ratified_by: 'rae' })).toBeUndefined()
  })
  it('marks a decision any person may answer for anyone here, never as waiting on the viewer (BAT-259)', () => {
    const blocked = [{ key: 'PA-22', owed_by: '', decision: 'PA-D3' }, { key: 'PA-23', owed_by: '', decision: 'PA-D4' }]
    const asks = (k: string) => (k === 'PA-D3' ? ('anyone' as const) : ('you' as const))
    expect(childWait('PA-22', blocked, 'lead', asks)).toEqual({ decision: 'PA-D3', onMe: true, anyone: true })
    expect(childWait('PA-23', blocked, 'lead', asks)).toEqual({ decision: 'PA-D4', onMe: true })
    expect(waitsOnMe(blocked, 'lead', asks)).toBe(2)
    expect(waitsForAnyone(blocked, 'lead', asks)).toBe(1)
  })
  it('heads the plan by its phase: a draft while shaping, a review of its steps in Plan review (d15c)', () => {
    expect(planTitle('shaping', 3)).toBe('The plan so far')
    expect(planTitle('plan-review', 8)).toBe('Review the plan: 8 steps')
    expect(planTitle('plan-review', 1)).toBe('Review the plan: 1 step')
  })
  it('says each folded panel\'s fact: the open waits, the approval named; the project\'s decisions, else those on its tickets (d15c)', () => {
    expect(waitsFact(undefined)).toBe('none')
    expect(waitsFact({ count: 0, waits: [] })).toBe('none')
    expect(waitsFact({ count: 1, waits: [{ kind: 'approval' }] })).toBe('1, approval')
    expect(waitsFact({ count: 3, waits: [{ kind: 'ticket' }] })).toBe('3')
    expect(decisionsFact(2, 3)).toBe('2')
    expect(decisionsFact(0, 3)).toBe('3 on its tickets')
    expect(decisionsFact(0, 0)).toBe('none')
  })
  it('says how the added tickets stand', () => {
    expect(addedWords([child('a', 'ready'), child('b', 'backlog')])).toBe('2 tickets, both still open')
    expect(addedWords([child('a', 'ready'), child('b', 'done'), child('c', 'done')])).toBe('3 tickets, 1 still open')
    expect(addedWords([child('a', 'done')])).toBe('1 ticket, done')
    expect(addedWords([child('a', 'done'), child('b', 'closed')])).toBe('2 tickets, both done')
  })
  it('names the position in Now', () => {
    const focus = { now: [{ arc: 'PA-7', at_least: 1 }, { arc: 'PA-20', at_least: 1 }] } as Parameters<typeof positionWords>[0]
    expect(positionWords(focus, 'PA-20', 'Later')).toBe('Now 2 of 2 projects in Now')
    expect(positionWords(focus, 'PA-40', 'Later')).toBe('Later')
  })
})

describe('the arc page’s words from its reads', () => {
  it('writes a bare state name in words and leaves a label as written', () => {
    expect(stateWords('in-progress')).toBe('In progress')
    expect(stateWords('in_review')).toBe('In review')
    expect(stateWords('ready')).toBe('Ready')
    expect(stateWords('Waiting on QA')).toBe('Waiting on QA')
  })

  const wf = {
    states: [{ name: 'shaping', category: 'active' }, { name: 'plan-review', category: 'review', approvers: 'arcs' as const }, { name: 'building', category: 'active' }, { name: 'checking', category: 'review', approvers: 'arcs' as const }],
    transitions: [
      { from: ['plan-review'], to: 'building' },
      { from: ['plan-review'], to: 'shaping', guards: { requires_reason: true } },
      { from: ['checking'], to: 'done' },
    ],
  } as Parameters<typeof planApproval>[1]
  const ev = (from: string, to: string, handle: string, at: number) => ({ type: 'ticket.transitioned', actor: { handle, kind: 'human' }, at, data: { from, to } }) as Parameters<typeof planApproval>[0][number]

  it('finds who approved the plan: the first move out of the first approvers state along an edge with no reason', () => {
    expect(planApproval([ev('shaping', 'plan-review', 'plan-1', 1), ev('plan-review', 'shaping', 'rae', 2), ev('plan-review', 'building', 'lead', 3), ev('checking', 'done', 'lead', 4)], wf)).toEqual({ by: 'lead', at: 3 })
    expect(planApproval([ev('shaping', 'plan-review', 'plan-1', 1)], wf)).toBeUndefined()
    expect(planApproval([ev('checking', 'done', 'lead', 4)], wf)).toBeUndefined()
  })

  it('finds who pressed Shape this: the newest human-only move out of the first state with no reason, to an open state (B2-G24)', () => {
    const flow = {
      initial: 'idea',
      states: [{ name: 'idea', category: 'todo' }, { name: 'shaping', category: 'in_progress' }, { name: 'closed', category: 'closed' }],
      transitions: [
        { from: ['idea'], to: 'shaping', guards: { human_only: true } },
        { from: ['idea'], to: 'closed', guards: { human_only: true } },
        { from: ['shaping'], to: 'idea', guards: { requires_reason: true } },
      ],
    } as Parameters<typeof shapePressed>[1]
    expect(shapePressed([ev('idea', 'shaping', 'lead', 1), ev('shaping', 'idea', 'rae', 2), ev('idea', 'shaping', 'pat', 3)], flow)).toEqual({ by: 'pat', at: 3 })
    expect(shapePressed([ev('idea', 'closed', 'lead', 1)], flow)).toBeUndefined()
    expect(shapePressed([ev('shaping', 'idea', 'rae', 2)], flow)).toBeUndefined()
    expect(shapePressed([ev('idea', 'shaping', 'lead', 1)], { ...flow, transitions: [{ from: ['idea'], to: 'shaping' }] })).toBeUndefined()
  })

  it('says why the arc is uphill from the first ticket that waits on a person, else from the rule', () => {
    const item = (k: string) => (k === 'PA-22' ? 1 : undefined)
    expect(hillReason({ hill: 'uphill', blocked: [{ key: 'PA-30', owed_by: 'PA-29' }, { key: 'PA-22', owed_by: 'lead' }] }, 'lead', item)).toBe('PA-22 waits on you, so part of item 1 is still being worked out.')
    expect(hillReason({ hill: 'uphill', blocked: [{ key: 'PA-61', owed_by: 'rae' }] }, 'lead', item)).toBe('PA-61 waits on rae, so part of the plan is still being worked out.')
    // A ticket that waits on a decision names the decision (B2-G22), never an empty owed_by.
    expect(hillReason({ hill: 'uphill', blocked: [{ key: 'PA-30', owed_by: 'PA-29' }, { key: 'PA-22', owed_by: '', decision: 'PA-D3' }] }, 'lead', item)).toBe('PA-D3 is not settled yet, so part of item 1 is still being worked out.')
    // An open decision is named before a wait on a person, as arc-building.html names PA-D3.
    expect(hillReason({ hill: 'uphill', blocked: [{ key: 'PA-21', owed_by: 'lead' }, { key: 'PA-22', owed_by: '', decision: 'PA-D3' }] }, 'lead', item)).toBe('PA-D3 is not settled yet, so part of item 1 is still being worked out.')
    expect(hillReason({ hill: 'uphill', blocked: [] }, 'lead', item)).toMatch(/open question or a decision pending/)
    expect(hillReason({ hill: 'downhill' }, 'lead', item)).toBe('Nothing waits on a person: only building is left.')
    expect(hillReason({}, 'lead', item)).toBeUndefined()
  })

  it('moves the page for an event on the arc or its tickets, a ticket filed or the focus changed, in its workspace only', () => {
    const keys = new Set(['PA-20', 'PA-21'])
    expect(touchesArc({ type: 'claim.taken', tickets: ['PA-21'], workspace: 'PA' }, 'PA', keys)).toBe(true)
    expect(touchesArc({ type: 'ticket.created', tickets: ['PA-62'], workspace: 'PA' }, 'PA', keys)).toBe(true)
    expect(touchesArc({ type: 'focus.changed', workspace: 'PA' }, 'PA', keys)).toBe(true)
    expect(touchesArc({ type: 'ticket.transitioned', tickets: ['PA-9'], workspace: 'PA' }, 'PA', keys)).toBe(false)
    expect(touchesArc({ type: 'ticket.created', tickets: ['PB-2'], workspace: 'PB' }, 'PA', keys)).toBe(false)
  })
})

describe('a paused arc’s words', () => {
  it('counts its ready tickets out of agents’ lists, one or many, and says nothing for none', () => {
    expect(readyHeldWords(4)).toBe('Its 4 ready tickets are out of agents’ lists.')
    expect(readyHeldWords(1)).toBe('Its 1 ready ticket is out of agents’ lists.')
    expect(readyHeldWords(0)).toBeUndefined()
  })

  it('says a smaller arc is held with it, or keeps running as the pause’s exception', () => {
    expect(smallerPausedWords('PA-30', 'PA-38', false).line).toBe('Its effort, PA-38, is held with it: nothing new starts on it until PA-30 is back.')
    expect(smallerPausedWords('PA-30', 'PA-38', false).note).toContain('ticked in the pause')
    expect(smallerPausedWords('PA-30', 'PA-38', true).line).toBe('Its effort, PA-38, keeps running: the pause lists it as an exception.')
  })

  it('says since when, in which focus version and by whom it was paused, from focus.get’s paused row (B2-G23)', () => {
    const now = new Date(2026, 9, 16, 15, 0).getTime()
    const today = new Date(2026, 9, 16, 10, 30).getTime()
    const before = new Date(2026, 9, 14, 9, 5).getTime()
    expect(pausedSince({ paused_at: today, paused_version: 12, paused_by: 'lead' }, now)).toEqual({ words: 'since today 10:30 · focus version 12', by: 'lead' })
    expect(pausedSince({ paused_at: before, paused_version: 9, paused_by: 'ann' }, now)).toEqual({ words: 'since Wed 14 Oct, 09:05 · focus version 9', by: 'ann' })
    // A redacted version, or one more than 1,000 back: the server leaves the three out, and the line is not drawn.
    expect(pausedSince({}, now)).toBeUndefined()
  })

  it('says where the paused arc sat before, until the focus version that paused it, as arc-parent.html’s Focus panel does', () => {
    expect(beforeWords({ at: 1, paused_version: 12 })).toBe('Now 1, until version 12')
    // A redacted version, or one more than 1,000 back: its place alone.
    expect(beforeWords({ at: 2 })).toBe('Now 2')
  })
})

describe('whom an arc’s waits are owed by (ui_arc_any_person; BAT-158)', () => {
  const writer = owesViewer({ handle: 'lead', roles: ['owner'], writes: true })
  const reader = owesViewer({ handle: 'vic', roles: [], writes: false })
  it('says any_human as "any person" and a role as "role reviewer", never raw', () => {
    expect(owedWords('any_human', 'lead')).toBe('any person')
    expect(owedWords('role:reviewer', 'lead')).toBe('role reviewer')
    expect(owedWords('lead', 'lead')).toBe('you')
    expect(owedWords('pat', 'lead')).toBe('pat')
    expect(hillReason({ hill: 'uphill', blocked: [{ key: 'PA-5', owed_by: 'any_human' }] }, 'lead', () => 3)).toBe('PA-5 waits on any person, so part of item 3 is still being worked out.')
  })
  it('waits on a person who may give it: any person for one who may write here, and a role they hold', () => {
    const blocked = [{ key: 'PA-5', owed_by: 'any_human' }, { key: 'PA-6', owed_by: 'role:owner' }, { key: 'PA-7', owed_by: 'PA-2' }]
    // Any person's wait is for anyone here, never for you (R233, R387); the strip still counts it.
    expect(childWait('PA-5', blocked, 'lead', () => undefined, writer)).toEqual({ decision: undefined, party: 'any_human', onMe: true, anyone: true })
    expect(childWait('PA-6', blocked, 'lead', () => undefined, writer)).toEqual({ decision: undefined, party: 'role:owner', onMe: true })
    expect(waitsOnMe(blocked, 'lead', () => undefined, writer)).toBe(2)
    // The strip splits them: 1 waits on you (the role), 1 for anyone here (R387).
    expect(waitsForAnyone(blocked, 'lead', () => undefined, writer)).toBe(1)
    expect(waitsForAnyone([{ key: 'PA-5', owed_by: 'any_human', decision: 'PA-D3' }], 'lead', (d) => (d === 'PA-D3' ? 'you' : undefined), writer)).toBe(0)
    // A viewer may give none; a wait on a ticket is no one's.
    expect(childWait('PA-5', blocked, 'vic', () => undefined, reader)?.onMe).toBe(false)
    expect(waitsOnMe(blocked, 'vic', () => undefined, reader)).toBe(0)
    expect(waitsForAnyone(blocked, 'vic', () => undefined, reader)).toBe(0)
  })
  it('never waits on a viewer-access member, not even for a role they hold (R387)', () => {
    const blocked = [{ key: 'PA-6', owed_by: 'role:owner' }]
    const roleReader = owesViewer({ handle: 'rhea', roles: ['owner'], writes: false })
    expect(childWait('PA-6', blocked, 'rhea', () => undefined, roleReader)).toEqual({ decision: undefined, party: 'role:owner', onMe: false })
    expect(waitsOnMe(blocked, 'rhea', () => undefined, roleReader)).toBe(0)
  })
})

describe('who works on a plan’s ticket row (ui_arc_row_who; BAT-156)', () => {
  const now = Date.UTC(2026, 10, 10, 12)
  const min = 60_000
  const label = (s: string) => (s === 'awaiting-approval' ? 'Awaiting approval' : s)
  it('names the holder, where and whose agent, with the lease in words', () => {
    const w = rowWho({ state: 'in-progress' }, { actor: 'plan-1', human: false, host: 'box-a', responsible: 'pat', expiresAt: now + 12 * min, leaseS: 900 }, undefined, 'lead', now)
    expect(w).toMatchObject({ kind: 'held', text: 'held · 12 min', low: false, label: 'Held by plan-1 on box-a, pat’s agent; lease 12 min left' })
  })
  it('takes the warning tone when renewals stopped, in words too', () => {
    const w = rowWho({ state: 'in-progress' }, { actor: 'impl-2', human: false, host: 'box-b', responsible: 'lead', expiresAt: now + 2 * min, leaseS: 150, notRenewing: true }, undefined, 'lead', now)
    expect(w).toMatchObject({ kind: 'held', text: 'held · 2 min · not renewing', low: true, label: 'Held by impl-2 on box-b, lead’s agent; lease 2 min left; renewals have stopped' })
  })
  it('names the assignee when nobody holds it', () => {
    expect(rowWho({ state: 'ready', assignees: ['impl-2'], assigneeHumans: { 'impl-2': ['lead'] } }, undefined, undefined, 'lead', now)).toEqual({ kind: 'assigned', faces: [{ handle: 'impl-2', agent: true }], label: 'Assigned to impl-2, lead’s agent; nobody holds it' })
    expect(rowWho({ state: 'ready', assignees: ['pat', 'impl-3'] }, undefined, undefined, 'lead', now, label, (h) => h === 'impl-3')).toMatchObject({ faces: [{ handle: 'pat', agent: false }, { handle: 'impl-3', agent: true }], label: 'Assigned to pat and impl-3, an agent; nobody holds it' })
  })
  it('says whom an approval waits on, and that the viewer is among a role’s holders, never among any person (R387)', () => {
    expect(rowWho({ state: 'awaiting-approval' }, undefined, { party: 'any_human', onMe: true, anyone: true }, 'lead', now, label)).toEqual({ kind: 'waits', text: 'waits on any person', label: 'Awaiting approval: waits on any person' })
    expect(rowWho({ state: 'awaiting-approval' }, undefined, { party: 'role:owner', onMe: true }, 'lead', now, label)).toEqual({ kind: 'waits', text: 'waits on role owner', label: 'Awaiting approval: waits on role owner, you included' })
    expect(rowWho({ state: 'awaiting-approval' }, undefined, { party: 'any_human', onMe: false }, 'vic', now, label)).toEqual({ kind: 'waits', text: 'waits on any person', label: 'Awaiting approval: waits on any person' })
    // A wait on the viewer's own handle draws no chip: the state's Waits on you says it.
    expect(rowWho({ state: 'awaiting-approval' }, undefined, { party: 'lead', onMe: true }, 'lead', now, label)).toBeUndefined()
    expect(rowWho({ state: 'ready' }, undefined, undefined, 'lead', now)).toBeUndefined()
  })
})

describe('closed tickets leave the counts (BAT-241)', () => {
  const wont = (key: string, from?: string): ArcChild => ({ key, title: key, state: 'wont-fix', category: 'closed', fromItem: from })
  it('the head counts the live tickets, then the closed ones in their state’s words', () => {
    const { groups, added, dropped } = planGroups([item('a', 1, 'done'), item('b', 2)], [child('PA-1', 'done', 'a'), wont('PA-2', 'a'), wont('PA-3', 'b'), child('PA-4', 'ready', 'b'), wont('PA-5')])
    expect(planCounts(groups, [...added, ...dropped], () => 'Won’t fix')).toBe('1 of 2 steps done · 2 tickets · 3 won’t fix')
    expect(planCounts(groups.slice(1), [])).toBe('0 of 1 step done · 1 ticket · 1 wont fix')
  })
  it('a step whose every ticket is closed shows its own state, with no count', () => {
    expect(stepMark({ item: item('a', 1), children: [wont('PA-2', 'a')] })).toEqual({ count: false, state: 'open' })
    expect(stepMark({ item: item('a', 1, 'done'), children: [wont('PA-2', 'a')] })).toEqual({ count: false, state: 'done' })
    expect(stepMark({ item: item('a', 1), children: [wont('PA-2', 'a'), child('PA-3', 'done', 'a')] })).toEqual({ count: true })
  })
})
