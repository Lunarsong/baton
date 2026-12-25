import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { Fold } from '../../ui/Fold'
import { detailOver, itemChanges } from './AddDialogs'
import { fromStepOf, planHref, stepIn } from './FromPlan'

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
