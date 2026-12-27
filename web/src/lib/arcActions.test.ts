import { describe, expect, it } from 'vitest'
import builtMoves from '../../../internal/ticket/testdata/built_moves.json'
import { approveFootLine, arcActions, arcPickTargets, builtMove, builtWords, dropMove, dropTarget, firstPlace, focusFullNotice, noteFocusFull, placeChoice, placeLine, shapeMove, moveOnLine, type BuiltRead } from './arcActions'

describe('focusFullNotice and noteFocusFull (a reopen into a full focus)', () => {
  const words = 'The focus is full, so PA-51 is not placed; place it by hand.'
  it('is the focus_full warning’s words, as the server wrote them', () => {
    expect(focusFullNotice([{ code: 'unknown_mention', field: 'summary.goal', detail: '@ghost names no member of PA' }, { code: 'focus_full', field: 'focus', detail: words }])).toBe(words)
  })
  it('is none without one', () => {
    expect(focusFullNotice(undefined)).toBeUndefined()
    // Several projects' moves at once: the first's, and how many more.
    expect(focusFullNotice(['0', '1', '2'].map((i) => ({ code: 'focus_full', field: `moves[${i}].focus`, detail: words })))).toBe(`${words} There are 2 more like this.`)
    expect(focusFullNotice([{ code: 'plan_long', field: 'items', detail: 'The plan has 9 live steps.' }])).toBeUndefined()
  })
  it('shows it quietly, beside the move’s news, from any reply', () => {
    const shown: [string, string][] = []
    const show = (text: string, tone: 'info') => void shown.push([text, tone])
    noteFocusFull(show, { ticket: { key: 'PA-51' }, warnings: [{ code: 'focus_full', field: 'focus', detail: words }] })
    noteFocusFull(show, { ticket: { key: 'PA-52' } })
    noteFocusFull(show, undefined)
    expect(shown).toEqual([[words, 'info']])
  })
})

describe('approveFootLine (the phone\'s pinned approval, plan-review-phone.html)', () => {
  it('names the tickets and the place Then put it in chose', () => {
    expect(approveFootLine('7 tickets', 'leave', 'Later', 'PA-7')).toBe('7 tickets, then Later · asks you to confirm')
    expect(approveFootLine('1 ticket', 'next', 'Later', 'PA-7')).toBe('1 ticket, then Next · asks you to confirm')
  })
  it('names Now in the chip\'s words: after the arc last in Now, or Now alone while it is empty (R372)', () => {
    expect(approveFootLine('7 tickets', 'now', 'Later', 'PA-7')).toBe('7 tickets, then Now after PA-7 · asks you to confirm')
    expect(approveFootLine('7 tickets', 'now', 'Later', undefined)).toBe('7 tickets, then Now · asks you to confirm')
  })
})

// The default arc workflow's shape (internal/workflow/arcs.go's seed), with labels.
const wf = {
  states: [
    { name: 'idea', category: 'backlog', label: 'Idea' },
    { name: 'to-shape', category: 'ready', label: 'To shape' },
    { name: 'shaping', category: 'active', label: 'Shaping' },
    { name: 'plan-review', category: 'review', label: 'Plan review', approvers: 'arcs' as const },
    { name: 'building', category: 'active', label: 'Building' },
    { name: 'checking', category: 'review', label: 'Checking', approvers: 'arcs' as const },
    { name: 'done', category: 'done', label: 'Done' },
    { name: 'dropped', category: 'closed', label: 'Dropped' },
  ],
  transitions: [
    { from: ['idea'], to: 'to-shape', guards: { human_only: true } },
    { from: ['to-shape'], to: 'shaping' },
    { from: ['shaping'], to: 'plan-review' },
    { from: ['plan-review'], to: 'building' },
    { from: ['plan-review'], to: 'shaping', guards: { human_only: true, requires_reason: true } },
    { from: ['building'], to: 'checking' },
    { from: ['building'], to: 'shaping', guards: { human_only: true, requires_reason: true } },
    { from: ['checking'], to: 'done' },
    { from: ['checking'], to: 'building', guards: { human_only: true, requires_reason: true } },
    { from: ['done'], to: 'building', guards: { human_only: true, requires_reason: true } },
    { from: ['idea', 'to-shape', 'shaping', 'plan-review', 'building', 'checking'], to: 'dropped', guards: { human_only: true, requires_reason: true } },
  ],
}

describe('arcActions (the arc page\'s moves, from the arc workflow\'s shape)', () => {
  it('puts one small move on the arc\'s line past the first approval and once done, never where a call holds the moves', () => {
    expect(['idea', 'shaping', 'plan-review', 'building', 'checking', 'done', 'dropped'].filter((x) => moveOnLine(wf, x))).toEqual(['building', 'done'])
    expect(moveOnLine(undefined, 'building')).toBe(false)
  })

  it('in the first approvers state: Approve plan onward and Send back… to the step before, never Drop', () => {
    expect(arcActions(wf, 'plan-review')).toEqual({ approval: 'plan', approve: { to: 'building', label: 'Building' }, sendBack: { to: 'shaping', label: 'Shaping' } })
  })
  it('in the second: Accept outcome into Done and Send back… to Building', () => {
    expect(arcActions(wf, 'checking')).toEqual({ approval: 'outcome', approve: { to: 'done', label: 'Done' }, sendBack: { to: 'building', label: 'Building' } })
  })
  it('in Building: Send back to shaping…; once accepted: Reopen…', () => {
    expect(arcActions(wf, 'building')).toEqual({ back: { to: 'shaping', label: 'Shaping' } })
    expect(arcActions(wf, 'done')).toEqual({ reopen: { to: 'building', label: 'Building' } })
  })
  it('before the plan is approved, dropped, or an unknown state: nothing', () => {
    for (const st of ['idea', 'to-shape', 'shaping', 'dropped', 'gone']) expect(arcActions(wf, st)).toEqual({})
    expect(arcActions(undefined, 'building')).toEqual({})
  })
  it('follows renamed states: the words come from the workflow, not the seed\'s names', () => {
    const renamed = {
      states: wf.states.map((x) => ({ ...x, name: `x-${x.name}`, label: x.label.toUpperCase() })),
      transitions: wf.transitions.map((e) => ({ ...e, from: e.from.map((f) => `x-${f}`), to: `x-${e.to}` })),
    }
    expect(arcActions(renamed, 'x-checking').approve).toEqual({ to: 'x-done', label: 'DONE' })
  })
})

describe('builtMove (a project whose every ticket is closed, BAT-283; ui_arc_built_call)', () => {
  const read = { states: { done: 2, closed: 1 }, none: 0 }
  const edges = (...t: { to: string; guards?: object }[]) => ({ ...wf, transitions: t.map((x) => ({ from: ['building'], ...x })) })

  it('offers the move into Checking once every ticket is closed', () => {
    expect(builtMove(wf, 'building', read)).toEqual({ to: 'checking', label: 'Checking', done: false, edit: false, roles: [] })
    expect(builtMove(wf, 'building', { ...read, states: { closed: 1, active: 0 } })?.to).toBe('checking')
  })

  it('offers none with no ticket, one open or in a state no workflow has, or a step with no ticket, nor while any is unread', () => {
    const not: Partial<BuiltRead>[] = [{ states: {} }, { states: { done: 2, active: 1 } }, { states: { done: 2, unknown: 1 } }, { states: undefined }, { none: 1 }, { none: undefined }]
    for (const x of not) expect(builtMove(wf, 'building', { ...read, ...x }), JSON.stringify(x)).toBeUndefined()
  })

  it('offers none outside Building: before the approval, in Checking and once finished', () => {
    for (const st of ['idea', 'to-shape', 'shaping', 'plan-review', 'checking', 'done', 'dropped']) expect(builtMove(wf, st, read), st).toBeUndefined()
  })

  it('goes into a review state before a done one, by an edge anyone takes before a person’s, and says who may', () => {
    expect(builtMove(edges({ to: 'done' }, { to: 'checking', guards: { human_only: true } }), 'building', read)).toMatchObject({ to: 'checking', edit: true })
    expect(builtMove(edges({ to: 'done', guards: { allowed_roles: ['release'] } }, { to: 'shaping' }), 'building', read)).toEqual({ to: 'done', label: 'Done', done: true, edit: false, roles: ['release'] })
    expect(builtMove(edges({ to: 'shaping' }), 'building', read)).toBeUndefined()
  })

  it('makes the move the Dashboard’s line names, for each case the server’s own test reads', () => {
    for (const c of builtMoves.cases) expect(builtMove(c.workflow as unknown as typeof wf, c.state, read)?.to ?? '', c.name).toBe(c.to)
  })

  it('says what the move does, whose claim it ends, and who makes it for one who may not', () => {
    const m = builtMove(wf, 'building', read)!
    const label = 'Proving'
    expect(builtWords({ ...m, label }, true)).toBe('Move it to Proving, where its outcome is accepted or sent back.')
    expect(builtWords(m, true, 'plan-1')).toBe('Move it to Checking, where its outcome is accepted or sent back. This ends plan-1’s claim.')
    expect(builtWords(m, false, 'plan-1')).toBe('Anyone who can write here moves it to Checking, where its outcome is accepted or sent back.')
    expect(builtWords({ ...m, done: true, label: 'Done' }, true)).toBe('Move it to Done; nobody is asked to accept the outcome first.')
    expect(builtWords({ ...m, edit: true, roles: ['lead', 'release'] }, false)).toBe('A person at the projects permission’s edit level with the role lead or release moves it to Checking, where its outcome is accepted or sent back.')
  })
})

describe('shapeMove and dropMove (an idea\'s Shape this and Drop…, R347)', () => {
  it('Shape this: the person\'s move with no reason to a state still open; Drop…: the one asking why, to a closed state', () => {
    expect(shapeMove(wf, 'idea')).toEqual({ to: 'to-shape', label: 'To shape' })
    expect(dropMove(wf, 'idea')).toEqual({ to: 'dropped', label: 'Dropped' })
  })
  it('is found by the move\'s shape, not by its order: a Drop listed first out of Idea is not Shape this', () => {
    const first = { ...wf, transitions: [{ from: ['idea'], to: 'dropped', guards: { human_only: true, requires_reason: true } }, { from: ['idea'], to: 'shaping' }, ...wf.transitions] }
    expect(shapeMove(first, 'idea')).toEqual({ to: 'to-shape', label: 'To shape' })
    expect(dropMove(first, 'idea')).toEqual({ to: 'dropped', label: 'Dropped' })
  })
  it('none where the workflow has no such move, or for an unknown workflow', () => {
    expect(shapeMove(wf, 'to-shape')).toBeUndefined()
    expect(shapeMove({ ...wf, transitions: wf.transitions.filter((e) => e.to !== 'to-shape') }, 'idea')).toBeUndefined()
    expect(dropMove({ ...wf, transitions: wf.transitions.filter((e) => e.to !== 'dropped') }, 'idea')).toBeUndefined()
    expect(shapeMove(undefined, 'idea')).toBeUndefined()
    expect(dropMove(undefined, 'idea')).toBeUndefined()
  })
})

describe('placeLine (the approve dialog\'s place, plan-review.html)', () => {
  it('names the arc a smaller arc goes with when it stays with it (R412)', () => {
    expect(placeLine('leave', 'Now · with PA-26', 'PA-7', 12, 'PA-26')).toBe('It stays with PA-26.')
    expect(placeLine('leave', 'Paused · with PA-14', 'PA-7', 12, 'PA-14')).toBe('It stays with PA-14.')
    expect(placeLine('next', 'Next · with PA-28', 'PA-7', 12, 'PA-28')).toBe('It goes into Next, as focus version 13. Its tickets wait for a place in Now.')
    expect(approveFootLine('7 tickets', 'leave', 'with PA-26', 'PA-7')).toBe('7 tickets, then with PA-26 · asks you to confirm')
  })
  it('names the place and the focus version it saves', () => {
    expect(placeLine('leave', 'Later', 'PA-7', 12)).toBe('It stays in Later. Its tickets wait until you rank it in Now.')
    expect(placeLine('next', 'Later', 'PA-7', 12)).toBe('It goes into Next, as focus version 13. Its tickets wait for a place in Now.')
    expect(placeLine('leave', 'Next', 'PA-7', 12)).toBe('It stays in Next.')
  })
  it('names Now in the chip\'s words: after the arc last in Now, or Now alone while it is empty (R372)', () => {
    expect(placeLine('now', 'Later', 'PA-7', 12)).toBe('It goes into Now after PA-7, as focus version 13. Agents are offered its tickets once they exist.')
    expect(placeLine('now', 'Later', undefined, 12)).toBe('It goes into Now, as focus version 13. Agents are offered its tickets once they exist.')
  })
  it('before any focus is saved (version 0), says nothing waits: every ticket is offered until one is (review 44, S3)', () => {
    expect(placeLine('leave', 'Later', undefined, 0)).toBe('It stays in Later. Until a focus is saved, agents are offered its tickets as any others.')
    expect(placeLine('next', 'Later', undefined, 0)).toBe('It goes into Next, as focus version 1. Its tickets wait for a place in Now.')
    expect(placeLine('now', 'Later', undefined, 0)).toBe('It goes into Now, as focus version 1. Agents are offered its tickets once they exist.')
    expect(placeLine('leave', 'Later', 'PA-7', 1)).toBe('It stays in Later. Its tickets wait until you rank it in Now.')
  })
})

describe('placeChoice (Then put it in, as the panel and the approve call read it)', () => {
  it('is the pick, else the first place', () => {
    expect(placeChoice(undefined, 'now', false)).toBe('now')
    expect(placeChoice('leave', 'now', false)).toBe('leave')
    expect(placeChoice('now', 'now', false)).toBe('now')
  })
  it('a Now picked before Now filled falls back to the first place, Next for an arc in no lane (review 44, N5)', () => {
    expect(placeChoice('now', 'next', true)).toBe('next')
    expect(placeChoice('now', 'leave', true)).toBe('leave')
    expect(placeChoice('leave', 'next', true)).toBe('leave')
  })
  it('a pick of the lane somebody has put it in since leaves it there; a pick of another lane stands', () => {
    expect(placeChoice('next', 'leave', false, 'next')).toBe('leave')
    expect(placeChoice('now', 'leave', false, 'now')).toBe('leave')
    expect(placeChoice('now', 'leave', false, 'next')).toBe('now')
  })
})

describe('firstPlace (Then put it in before a person picks, R411)', () => {
  it('puts an arc whose tickets no lane offers into Now while Now has room, else into Next', () => {
    expect(firstPlace(true, 1, 3)).toBe('now')
    expect(firstPlace(true, 2, 3)).toBe('now')
    expect(firstPlace(true, 3, 3)).toBe('next')
    expect(firstPlace(true, 0, 1)).toBe('now')
    expect(firstPlace(true, 1, 1)).toBe('next')
  })
  it('reads Arcs in Now as 3 when the focus leaves it at 0', () => {
    expect(firstPlace(true, 2, 0)).toBe('now')
    expect(firstPlace(true, 3, 0)).toBe('next')
  })
  it('keeps an arc that is placed, or offered with an arc above it, where it is', () => {
    expect(firstPlace(false, 0, 3)).toBe('leave')
    expect(firstPlace(false, 3, 3)).toBe('leave')
  })
})

describe('dropTarget (Drop… in a project\'s ⋯ menu, read from next_transitions, BAT-232)', () => {
  const drop = { to: 'dropped', label: 'drop', human_only: true, needs: ['reason'] }
  const back = { to: 'shaping', label: 'send back', human_only: true, needs: ['reason'] }
  const on = { to: 'building', label: 'approve plan', needs: [] }
  const edit = { edit: true, roles: [] as string[] }
  it('the person\'s move to a closed state that needs only a reason, named by the state\'s label', () => {
    expect(dropTarget(wf, [on, back, drop], edit)).toEqual({ to: 'dropped', label: 'Dropped' })
  })
  it('none below the projects permission\'s edit level, or where the server lists no such move', () => {
    expect(dropTarget(wf, [on, back, drop], { edit: false, roles: [] })).toBeUndefined()
    expect(dropTarget(wf, [on, back], edit)).toBeUndefined()
    expect(dropTarget(wf, null, edit)).toBeUndefined()
    expect(dropTarget(undefined, [drop], edit)).toBeUndefined()
  })
  it('none for a move an agent may take, one that needs more than a reason, or one to a state still open', () => {
    expect(dropTarget(wf, [{ ...drop, human_only: false }], edit)).toBeUndefined()
    expect(dropTarget(wf, [{ ...drop, needs: ['reason', 'fields.why'] }], edit)).toBeUndefined()
    expect(dropTarget(wf, [{ ...drop, needs: [] }], edit)).toBeUndefined()
    expect(dropTarget(wf, [{ ...drop, needs_one_of: [['fields.a']] }], edit)).toBeUndefined()
    expect(dropTarget(wf, [{ ...drop, to: 'done' }], edit)).toBeUndefined()
  })
  it('a move kept to roles shows only to someone holding one', () => {
    expect(dropTarget(wf, [{ ...drop, roles: ['lead'] }], edit)).toBeUndefined()
    expect(dropTarget(wf, [{ ...drop, roles: ['lead'] }], { edit: true, roles: ['lead'] })).toEqual({ to: 'dropped', label: 'Dropped' })
  })
})

describe('arcPickTargets (M on a project lists a drop only as Drop… offers it)', () => {
  const drop = { to: 'dropped', label: 'drop', human_only: true, needs: ['reason'] }
  const back = { to: 'shaping', label: 'send back', human_only: true, needs: ['reason'] }
  const on = { to: 'building', label: 'approve plan', needs: [] }
  it('keeps the drop where the ⋯ menu offers Drop…, for its dialog to ask why', () => {
    expect(arcPickTargets(wf, [on, back, drop], { to: 'dropped', label: 'Dropped' }).map((x) => x.to)).toEqual(['building', 'shaping', 'dropped'])
  })
  it('leaves the drop out where the menu offers none, and keeps every open move', () => {
    expect(arcPickTargets(wf, [on, back, drop], undefined).map((x) => x.to)).toEqual(['building', 'shaping'])
  })
})
