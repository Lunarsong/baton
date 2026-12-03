import { describe, expect, it } from 'vitest'
import type { ArcChild, PlanGroup } from './arcPage'
import { closedHead, closedLine, closedReason, foldMode, foldsAllButActive, foldsFinished, foldedExtras, liveCount, liveTotal, modeChosen, notSettled, openAll, replacedBy, stepCount, stepFolds, stepOpen, toggleStep, waitingRows } from './stepFold'

const child = (key: string, category: string, state = category): ArcChild => ({ key, title: key, state, category, fromItem: 's' })
const step = (state: 'open' | 'done', children: ArcChild[], made = children.length): PlanGroup => ({
  item: { id: 's', text: 'Step', done_when: '', state, position: 1, has_detail: false, made_count: made },
  children,
  done: children.filter((c) => c.category === 'done').length,
})
const wont = (key: string) => child(key, 'closed', 'wont-fix')
const label = (s: string) => s

describe('stepCount', () => {
  it('leaves closed tickets out: 5 done and 3 won’t fix is 5 of 5 done', () => {
    const g = step('done', [...['1', '2', '3', '4', '5'].map((k) => child(`PA-${k}`, 'done')), wont('PA-6'), wont('PA-7'), wont('PA-8')])
    expect(stepCount(g)).toEqual({ done: 5, of: 5, closed: 3 })
  })
  it('a step whose every ticket is closed counts none', () => {
    expect(stepCount(step('open', [wont('PA-1')]))).toEqual({ done: 0, of: 0, closed: 1 })
  })
})

describe('closedLine and closedHead', () => {
  it('names the one closed state in words, else says closed', () => {
    expect(closedLine([wont('PA-1'), wont('PA-2'), wont('PA-3')], label)).toBe('3 closed as wont fix')
    expect(closedLine([wont('PA-1')], () => 'Won’t fix')).toBe('1 closed as won’t fix')
    expect(closedLine([wont('PA-1'), child('PA-2', 'closed', 'duplicate')], label)).toBe('2 closed')
    expect(closedHead([wont('PA-1'), wont('PA-2')], () => 'Won’t fix')).toBe('2 won’t fix')
    expect(closedHead([wont('PA-1'), child('PA-2', 'closed', 'duplicate')], label)).toBe('2 closed')
    expect(closedHead([], label)).toBe('')
  })
})

describe('liveCount and liveTotal', () => {
  it('counts every ticket but the closed ones', () => {
    expect(liveCount([child('PA-1', 'done'), wont('PA-2'), child('PA-3', 'backlog')])).toBe(2)
  })
  it('How it is going sums the rollup’s categories without the closed one', () => {
    expect(liveTotal({ done: 12, closed: 5, active: 3 })).toBe(15)
  })
})

describe('foldsFinished (mode finished, C)', () => {
  it('folds a step settled done with no open ticket', () => {
    expect(foldsFinished(step('done', [child('PA-1', 'done'), wont('PA-2')]))).toBe(true)
    expect(foldsFinished(step('done', [], 0))).toBe(true)
  })
  it('folds a step whose every ticket is done or closed, not settled', () => {
    expect(foldsFinished(step('open', [child('PA-1', 'done'), wont('PA-2')]))).toBe(true)
  })
  it('keeps open a step with an open ticket, settled or not, and an open step with no ticket', () => {
    expect(foldsFinished(step('done', [child('PA-1', 'done'), child('PA-2', 'ready')]))).toBe(false)
    expect(foldsFinished(step('open', [child('PA-1', 'review')]))).toBe(false)
    expect(foldsFinished(step('open', [], 0))).toBe(false)
  })
  it('notSettled: a folded step not settled done, though nothing on it is left to do', () => {
    expect(notSettled(step('open', [child('PA-1', 'done'), wont('PA-2')]))).toBe(true)
    expect(notSettled(step('done', [child('PA-1', 'done')]))).toBe(false)
    expect(notSettled(step('open', [child('PA-1', 'done'), child('PA-2', 'review')]))).toBe(false)
    expect(notSettled(step('open', [], 0))).toBe(false)
  })
})

describe('foldsAllButActive (mode all_but_active, A)', () => {
  const none = { held: () => false, onMe: () => false }
  it('folds every step but one being worked', () => {
    expect(foldsAllButActive(step('open', [child('PA-1', 'done'), child('PA-2', 'review')]), none)).toBe(true)
    expect(foldsAllButActive(step('open', [], 0), none)).toBe(true)
    expect(foldsAllButActive(step('open', [child('PA-1', 'active')]), none)).toBe(false)
    expect(foldsAllButActive(step('open', [child('PA-1', 'ready')]), { ...none, held: (k) => k === 'PA-1' })).toBe(false)
  })
  it('keeps open a step with a ticket waiting on the viewer', () => {
    expect(foldsAllButActive(step('open', [child('PA-1', 'ready'), child('PA-2', 'backlog')]), { ...none, onMe: (c) => c.key === 'PA-2' })).toBe(false)
  })
  it('a closed ticket keeps nothing open', () => {
    expect(foldsAllButActive(step('open', [{ ...wont('PA-1'), category: 'closed' }]), { held: () => true, onMe: () => true })).toBe(true)
  })
})

describe('stepFolds', () => {
  it('reads the mode', () => {
    const g = step('open', [child('PA-1', 'review')])
    const f = { held: () => false, onMe: () => false }
    expect(stepFolds('finished', g, f)).toBe(false)
    expect(stepFolds('all_but_active', g, f)).toBe(true)
  })
})

describe('foldMode', () => {
  it('the person’s own choice comes first, then the workspace’s, then finished', () => {
    expect(foldMode('all_but_active', 'finished')).toBe('all_but_active')
    expect(foldMode('finished', 'all_but_active')).toBe('finished')
    expect(foldMode('workspace', 'all_but_active')).toBe('all_but_active')
    expect(foldMode(undefined, 'all_but_active')).toBe('all_but_active')
    expect(foldMode(undefined, undefined)).toBe('finished')
    expect(foldMode('workspace', 'bogus')).toBe('finished')
  })
})

describe('foldedExtras', () => {
  it('says what is in progress and in review on a folded line', () => {
    expect(foldedExtras(step('open', [child('PA-1', 'done'), child('PA-2', 'active'), child('PA-3', 'review'), wont('PA-4')]))).toBe(', 1 in progress, 1 in review')
    expect(foldedExtras(step('open', [child('PA-1', 'done')]))).toBe('')
  })
})

describe('waitingRows', () => {
  it('keeps a ticket waiting on a person or a decision, never one waiting on a ticket or a closed one', () => {
    const g = step('open', [child('PA-1', 'ready'), child('PA-2', 'ready'), child('PA-3', 'ready'), wont('PA-4')])
    const w = (c: ArcChild) => ({ 'PA-1': { decision: 'PA-D1', onMe: true }, 'PA-2': { party: 'ops', onMe: false }, 'PA-3': { onMe: false }, 'PA-4': { party: 'ops', onMe: false } })[c.key]
    expect(waitingRows(g, w).map((c) => c.key)).toEqual(['PA-1', 'PA-2'])
  })
})

describe('replacedBy', () => {
  it('reads a reverse supersedes link or a forward duplicates link', () => {
    expect(replacedBy([{ kind: 'supersedes', ticket: 'PA-8', reverse: true }])).toBe('PA-8')
    expect(replacedBy([{ kind: 'duplicates', ticket: 'PA-9' }])).toBe('PA-9')
  })
  it('never the other way round, nor another kind', () => {
    expect(replacedBy([{ kind: 'supersedes', ticket: 'PA-8' }, { kind: 'duplicates', ticket: 'PA-9', reverse: true }, { kind: 'relates-to', ticket: 'PA-7' }])).toBeUndefined()
  })
})

describe('closedReason', () => {
  it('reads the field its closed state requires', () => {
    expect(closedReason({ wont_fix_reason: 'Cheap to compute.', other: 'x' }, ['wont_fix_reason'])).toBe('Cheap to compute.')
    expect(closedReason({ wont_fix_reason: '' }, ['wont_fix_reason'])).toBeUndefined()
    expect(closedReason(undefined, [])).toBeUndefined()
  })
})

describe('the tab session’s fold choices: a step’s own toggle, then Open all or Close all, then the mode', () => {
  const none = { steps: {} }
  it('a step with no choice follows the mode', () => {
    expect(stepOpen(none, 's', true)).toBe(false)
    expect(stepOpen(none, 's', false)).toBe(true)
  })
  it('Close all folds every step, whatever the mode, and Open all opens every one', () => {
    expect(stepOpen(openAll(false), 's', false)).toBe(false)
    expect(stepOpen(openAll(true), 's', true)).toBe(true)
  })
  it('a step’s own toggle after Close all wins over it', () => {
    expect(stepOpen(toggleStep(openAll(false), 's', true), 's', true)).toBe(true)
    expect(stepOpen(toggleStep(openAll(false), 's', true), 't', false)).toBe(false)
  })
  it('Open all or Close all drops the steps’ own toggles', () => {
    expect(stepOpen(toggleStep(none, 's', true), 's', true)).toBe(true)
    expect(openAll(false)).toEqual({ steps: {}, all: false })
  })
  it('Close all, then a mode chosen: the mode’s folding shows, and a step’s own toggle stays', () => {
    const closed = toggleStep(openAll(false), 's', true)
    const chosen = modeChosen(closed)
    expect(chosen.all).toBeUndefined()
    expect(stepOpen(chosen, 't', false)).toBe(true)
    expect(stepOpen(chosen, 'u', true)).toBe(false)
    expect(stepOpen(chosen, 's', true)).toBe(true)
  })
})

describe('a folded step whose every ticket is closed or done, not settled', () => {
  it('is not settled with only closed tickets, and with closed and done ones', () => {
    expect(notSettled(step('open', [wont('a'), wont('b')]))).toBe(true)
    expect(notSettled(step('open', [wont('a'), child('b', 'done')]))).toBe(true)
    expect(notSettled(step('done', [wont('a')]))).toBe(false)
  })
})
