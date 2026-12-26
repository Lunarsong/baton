import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { Fold } from '../../ui/Fold'
import { detailOver, itemChanges } from './AddDialogs'
import { fromStepOf, planHref, planPlaceOf, stepIn, stepMoves } from './FromPlan'

describe('a plan step’s detail (BAT-143, BAT-145)', () => {
  it('names a ticket’s plan step from its nearest arc, else its parent, and fields.from_item, and none for any other ticket', () => {
    expect(fromStepOf({ parent: 'PA-9', fields: { from_item: 'i_01' } }, 'PA-7')).toEqual({ arc: 'PA-7', item: 'i_01' })
    expect(fromStepOf({ parent: 'PA-7', fields: { from_item: 'i_01' } }, undefined)).toEqual({ arc: 'PA-7', item: 'i_01' })
    expect(fromStepOf({ fields: { from_item: 'i_01' } }, undefined)).toBeUndefined()
    expect(fromStepOf({ parent: 'PA-7', fields: {} }, 'PA-7')).toBeUndefined()
    expect(planHref('PA-7')).toBe('/t/PA-7#plan')
  })

  it('numbers a step among those not dropped, and finds a step since dropped with no number, so its ticket still names it in words', () => {
    const items = [{ id: 'a', state: 'done', position: 1 }, { id: 'b', state: 'dropped', position: 2 }, { id: 'c', state: 'open', position: 3 }]
    expect(stepIn(items, 'c')).toEqual({ row: items[2], n: 2, of: 2 })
    expect(stepIn(items, 'b')).toEqual({ row: items[1], n: 0, of: 2 })
    expect(stepIn(items, 'x')).toBeUndefined()
  })

  it('sends a step’s detail only when it changes: trailing space dropped, space alone clears it', () => {
    const was = { text: 'Step', done_when: '', detail: 'Old' }
    expect(itemChanges(was, { text: 'Step', doneWhen: '', owner: '', detail: 'Old\n\n' })).toEqual({})
    expect(itemChanges(was, { text: 'Step', doneWhen: '', owner: '', detail: '  ' })).toEqual({ detail: '' })
    expect(itemChanges(was, { text: 'Step', doneWhen: '', owner: '', detail: '    code\nNew\n' })).toEqual({ detail: '    code\nNew' })
    // The ticket's own item edit sends no detail.
    expect(itemChanges(was, { text: 'Step', doneWhen: '', owner: '' })).toEqual({})
  })

  it('measures a step’s detail as it will be saved: 4,096 bytes and a trailing newline fit (R379)', () => {
    expect(detailOver('x'.repeat(4096) + '\n  \n')).toBe(false)
    expect(detailOver('é'.repeat(2048))).toBe(false)
    expect(detailOver('x'.repeat(4097))).toBe(true)
  })

  it('folds after the lines it is given, six when none', () => {
    expect(renderToStaticMarkup(<Fold what="x" lines={12}>a</Fold>)).toContain('--fold-lines:12')
    expect(renderToStaticMarkup(<Fold what="x">a</Fold>)).not.toContain('--fold-lines')
  })
})

describe('moving a ticket between its project’s steps (ui_step_move; BAT-182)', () => {
  const items = [
    { id: 'd', state: 'open', position: 40, text: 'Look a card up' },
    { id: 'a', state: 'done', position: 10, text: 'Enter a card' },
    { id: 'b', state: 'dropped', position: 20, text: 'Cards by post' },
    { id: 'c', state: 'open', position: 30, text: 'See a balance' },
  ]
  const open = { items, category: 'active', mayEdit: true }

  it('offers the plan’s open steps in order by their numbers in the plan, never the one it is on, a done one or a dropped one', () => {
    expect(stepMoves(open)).toEqual({ words: 'Put it on a step…', steps: [{ id: 'c', n: 2, text: 'See a balance' }, { id: 'd', n: 3, text: 'Look a card up' }] })
    expect(stepMoves({ ...open, on: 'c' })).toEqual({ words: 'Move…', steps: [{ id: 'd', n: 3, text: 'Look a card up' }] })
  })

  it('moves a ticket off a done or a dropped step', () => {
    for (const on of ['a', 'b']) expect(stepMoves({ ...open, on })).toMatchObject({ words: 'Move…', steps: [{ id: 'c' }, { id: 'd' }] })
  })

  it.each([
    ['a reader who may not edit the plan', { mayEdit: false }],
    ['a done project', { category: 'done' }],
    ['a dropped project', { category: 'closed' }],
    ['a project not read yet', { category: undefined }],
    ['a plan with no open step', { items: items.filter((i) => i.state !== 'open') }],
  ])('offers nothing for %s', (_, o) => expect(stepMoves({ ...open, ...o })).toBeUndefined())

  it('has nothing to move to when the only open step is its own', () => {
    expect(stepMoves({ ...open, items: items.slice(1), on: 'c' })).toBeUndefined()
  })

  it('reads the plan of the nearest project above, for a ticket that is no project', () => {
    const t = { key: 'PA-6', version: 3, type: 'task', parent: 'PA-5' }
    expect(planPlaceOf(t, 'PA-1', 'arc')).toEqual({ ticket: 'PA-6', version: 3, arc: 'PA-1', item: undefined })
    expect(planPlaceOf({ ...t, fields: { from_item: 'i_01' } }, 'PA-1', 'arc')).toEqual({ ticket: 'PA-6', version: 3, arc: 'PA-1', item: 'i_01' })
    expect(planPlaceOf(t, undefined, 'arc')).toBeUndefined()
    expect(planPlaceOf({ ...t, type: 'arc' }, 'PA-1', 'arc')).toBeUndefined()
  })
})
