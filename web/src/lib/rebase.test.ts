import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { droppedWords, pathWords, rebaseDraft, rebaseWords } from './rebase'
import { addState, draftOf, moveState, removeState, setAllowed, setInitial, setRule, setState } from './workflowDraft'

const old = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'doing', category: 'active', label: 'Doing' },
      { name: 'qa', category: 'review' },
      { name: 'done', category: 'done' },
    ],
    transitions: [
      { from: ['backlog'], to: 'doing' },
      { from: ['doing'], to: 'qa' },
      { from: ['qa'], to: 'done', guards: { human_only: true } },
      { from: ['doing', 'qa'], to: 'backlog', label: 'reopen' },
    ],
  },
  fields: {},
  types: ['task'],
  priorities: ['p1'],
  labels: [],
  columns: { doing: { wip: 3 } },
} as unknown as Config

/** old with f applied, as another session saves it. */
function saved(f: (c: Config) => void): Config {
  const c = structuredClone(old)
  f(c)
  return c
}
const state = (c: Config, k: string) => c.workflow.states!.find((s) => s.name === k)

describe('rebaseDraft', () => {
  it('keeps both sides when they changed different things, and takes theirs where the draft holds the old value', () => {
    const theirs = saved((c) => (state(c, 'done')!.description = 'Shipped and checked'))
    const mine = setState(draftOf(old), 'doing', { label: 'Picked up' })
    const { draft, both } = rebaseDraft(old, theirs, mine)
    expect(both).toEqual([])
    expect(state(draft.cfg, 'doing')!.label).toBe('Picked up')
    expect(state(draft.cfg, 'done')!.description).toBe('Shipped and checked')
    expect(draft.cfg.workflow.transitions).toEqual(old.workflow.transitions)
  })

  it('is theirs exactly when the draft changed nothing, and the draft exactly when they changed nothing', () => {
    const theirs = saved((c) => (c.types = ['task', 'bug']))
    expect(JSON.stringify(rebaseDraft(old, theirs, draftOf(old)).draft.cfg)).toBe(JSON.stringify(theirs))
    const mine = setAllowed(draftOf(old), 'backlog', 'qa', true)
    expect(rebaseDraft(old, structuredClone(old), mine).draft.cfg).toEqual(mine.cfg)
  })

  it('keeps the draft’s value where both changed the same thing, and names it', () => {
    const theirs = saved((c) => (state(c, 'doing')!.label = 'Started'))
    const { draft, both } = rebaseDraft(old, theirs, setState(draftOf(old), 'doing', { label: 'Picked up' }))
    expect(state(draft.cfg, 'doing')!.label).toBe('Picked up')
    expect(both).toEqual(['states.doing.label'])
    // The same value on both sides is no conflict.
    expect(rebaseDraft(old, theirs, setState(draftOf(old), 'doing', { label: 'Started' })).both).toEqual([])
  })

  it('takes their change to a section the editor does not show, beside the draft’s new state', () => {
    const theirs = saved((c) => (c.types = ['task', 'bug']))
    const { draft: mine } = addState(draftOf(old), 'Design', 'active', 1)
    const { draft, both } = rebaseDraft(old, theirs, mine)
    expect(both).toEqual([])
    expect(draft.cfg.types).toEqual(['task', 'bug'])
    expect(draft.cfg.workflow.states!.map((s) => s.name)).toEqual(['backlog', 'doing', 'design', 'qa', 'done'])
  })

  it('merges moves by from and to, and keeps a shared rule shared', () => {
    // pat makes reopening need a reason, on the rule two moves share; the draft allows Backlog → QA.
    const theirs = saved((c) => (c.workflow.transitions![3].guards = { requires_reason: true }))
    const { draft, both } = rebaseDraft(old, theirs, setAllowed(draftOf(old), 'backlog', 'qa', true))
    expect(both).toEqual([])
    const t = draft.cfg.workflow.transitions!
    expect(t.filter((e) => e.to === 'backlog')).toEqual([{ from: ['doing', 'qa'], to: 'backlog', label: 'reopen', guards: { requires_reason: true } }])
    expect(t.some((e) => e.to === 'qa' && e.from!.includes('backlog'))).toBe(true)
    // Each guard is its own change: the draft's human_only off, their reason on.
    const mine = setRule(draftOf(old), 'qa', 'done', { guards: { human_only: false } })
    const other = saved((c) => (c.workflow.transitions![2].guards = { human_only: true, requires_reason: true }))
    expect(rebaseDraft(old, other, mine).draft.cfg.workflow.transitions!.find((e) => e.to === 'done')!.guards).toEqual({ requires_reason: true })
  })

  it('removes a state the draft removes, keeping its map while theirs still has the state', () => {
    const mine = removeState(draftOf(old), 'qa', 'doing')
    const theirs = saved((c) => (state(c, 'done')!.description = 'Shipped'))
    const r = rebaseDraft(old, theirs, mine)
    expect(r.draft.cfg.workflow.states!.map((s) => s.name)).toEqual(['backlog', 'doing', 'done'])
    expect(r.draft.map).toEqual({ qa: 'doing' })
    expect(r.both).toEqual([])
    // Removed on both sides: nothing left to map.
    const gone = rebaseDraft(old, saved((c) => Object.assign(c, removeState(draftOf(c), 'qa').cfg)), mine)
    expect(gone.draft.map).toEqual({})
  })

  it('keeps a state they removed removed when the draft changed it, and lists the draft’s changes dropped with it (R191)', () => {
    const theirs = saved((c) => Object.assign(c, removeState(draftOf(c), 'qa').cfg))
    // The draft describes QA, allows Backlog → QA, makes QA → Done need a reason, and describes Done.
    let mine = setState(draftOf(old), 'qa', { description: 'Checked by hand' })
    mine = setAllowed(mine, 'backlog', 'qa', true)
    mine = setRule(mine, 'qa', 'done', { guards: { human_only: true, requires_reason: true } })
    mine = setState(mine, 'done', { description: 'Shipped' })
    const { draft, both, dropped, lost } = rebaseDraft(old, theirs, mine)
    expect(draft.cfg.workflow.states!.map((s) => s.name)).toEqual(['backlog', 'doing', 'done'])
    expect(draft.cfg.workflow.transitions!.some((e) => e.to === 'qa' || e.from!.includes('qa'))).toBe(false)
    expect(state(draft.cfg, 'done')!.description).toBe('Shipped')
    expect(both).toEqual([])
    expect(lost).toEqual(['qa'])
    expect([...dropped].sort()).toEqual(['moves.backlog->qa', 'moves.qa->done', 'states.qa.description'])
    // Untouched by the draft, their removal stands, moves and all, and nothing is dropped.
    const plain = rebaseDraft(old, theirs, setState(draftOf(old), 'done', { description: 'x' }))
    expect(plain.draft.cfg.workflow.states!.map((s) => s.name)).toEqual(['backlog', 'doing', 'done'])
    expect(plain.draft.cfg.workflow.transitions!.some((e) => e.to === 'qa' || e.from!.includes('qa'))).toBe(false)
    expect(plain.dropped).toEqual([])
    expect(plain.lost).toEqual([])
  })

  it('drops the draft’s initial state and map target when they removed that state', () => {
    const theirs = saved((c) => Object.assign(c, removeState(draftOf(c), 'qa').cfg))
    const mine = removeState(setInitial(draftOf(old), 'qa'), 'doing', 'qa')
    const { draft, dropped, lost } = rebaseDraft(old, theirs, mine)
    expect(draft.cfg.workflow.initial).toBe('backlog')
    expect(draft.cfg.workflow.states!.map((s) => s.name)).toEqual(['backlog', 'done'])
    expect(draft.map).toEqual({})
    expect(lost).toEqual(['qa'])
    expect([...dropped].sort()).toEqual(['map.doing', 'workflow.initial'])
  })

  it('follows their column order, with the draft’s new state after the one before it', () => {
    const theirs = saved((c) => c.workflow.states!.reverse())
    const { draft: mine } = addState(draftOf(old), 'Design', 'active', 1)
    const r = rebaseDraft(old, theirs, mine)
    expect(r.draft.cfg.workflow.states!.map((s) => s.name)).toEqual(['done', 'qa', 'doing', 'design', 'backlog'])
    expect(r.both).toEqual([])
    // Both reordered differently: the draft's order is kept, and named.
    const both = rebaseDraft(old, theirs, moveState(draftOf(old), 2, 0))
    expect(both.draft.cfg.workflow.states!.map((s) => s.name)).toEqual(['qa', 'backlog', 'doing', 'done'])
    expect(both.both).toEqual(['workflow.order'])
  })

  it('takes their WIP limit and keeps the draft’s', () => {
    const theirs = saved((c) => (c.columns = { doing: { wip: 5 } }))
    expect(rebaseDraft(old, theirs, setState(draftOf(old), 'qa', { label: 'QA' })).draft.cfg.columns).toEqual({ doing: { wip: 5 } })
  })
})

describe('rebaseWords', () => {
  const label = (k: string) => ({ done: 'Done' })[k] ?? k
  it('says that none of the changes touches theirs, as drawn', () => {
    expect(rebaseWords({ changes: 8, version: 13, who: 'pat', both: [] })).toBe(
      'Your 8 changes are compared with version 13 again; none of them touches what pat changed. Check the review, then save.',
    )
    expect(rebaseWords({ changes: 8, version: 13, who: 'pat', both: [], phone: true })).toBe('Your 8 changes are compared with version 13 again; none of them touches what pat changed.')
    expect(rebaseWords({ changes: 1, version: 4, who: 'pat', both: [], phone: true })).toBe('Your change is compared with version 4 again; it does not touch what pat changed.')
  })
  it('names what both changed, and that yours is kept', () => {
    expect(rebaseWords({ changes: 2, version: 13, who: 'pat', both: [pathWords('states.done.description', label)], phone: true })).toBe(
      'Your 2 changes are compared with version 13 again; you both changed Done’s description, and yours is kept.',
    )
    // A state may be keyed "order"; the columns' order is the workflow's.
    expect(pathWords('states.order', label)).toBe('the state order')
    const both = ['workflow.order', 'moves.qa->done.guards.human_only'].map((p) => pathWords(p, label))
    expect(rebaseWords({ changes: 2, version: 13, who: 'pat', both, phone: true })).toContain('you both changed the columns’ order and qa → Done’s human only, and yours are kept.')
  })
  it('lists the changes dropped with a state they removed, and says it can come back (R191)', () => {
    const dropped = ['states.qa.description', 'moves.backlog->qa', 'map.doing'].map((p) => pathWords(p, label))
    expect(droppedWords({ who: 'pat', lost: ['QA'], dropped })).toBe(
      'pat removed QA, so your changes to it were dropped: qa’s description, the move backlog → qa and where doing’s tickets go. You can add the state back.',
    )
    expect(droppedWords({ who: 'pat', lost: ['QA', 'Done'], dropped: [pathWords('workflow.initial', label)] })).toBe(
      'pat removed QA and Done, so your change to them was dropped: the state new tickets start in. You can add the states back.',
    )
    expect(droppedWords({ who: 'pat', lost: [], dropped: [] })).toBe('')
  })
})
