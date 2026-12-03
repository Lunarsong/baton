// @vitest-environment jsdom
// The list a Config card edits (R391): add, remove with Undo, reorder, and
// a name listed twice said on its own row, as is a problem the server names
// by the row's place.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { NameList, addRow, duplicateIds, listChanges, moveRow, namesOf, removeRow, rowAt, rowsOf, undoRow, type NameRow } from './NameList'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

describe('the rows', () => {
  it('adds, removes with Undo, moves, and counts the changes', () => {
    let rows = rowsOf(['bug', 'chore', 'docs', 'ux'])
    rows = removeRow(addRow(rows, ' security '), 1)
    expect(namesOf(rows)).toEqual(['bug', 'docs', 'ux', 'security'])
    expect(rows[1]).toMatchObject({ name: 'chore', removed: true })
    expect(listChanges(['bug', 'chore', 'docs', 'ux'], namesOf(rows))).toBe(2)
    expect(namesOf(undoRow(rows, 1))).toEqual(['bug', 'chore', 'docs', 'ux', 'security'])
    // An added row removed goes at once.
    expect(namesOf(removeRow(rows, 4))).toEqual(['bug', 'docs', 'ux'])
    expect(namesOf(moveRow(rowsOf(['a', 'b', 'c']), 2, 0))).toEqual(['c', 'a', 'b'])
    expect(listChanges(['a', 'b', 'c'], ['c', 'a', 'b'])).toBe(1)
    expect(addRow(rowsOf(['a']), '  ')).toHaveLength(1)
  })
  it('finds a name listed twice and the row a server index names', () => {
    const rows = addRow(rowsOf(['bug', 'chore']), 'bug')
    expect([...duplicateIds(rows)]).toEqual([2])
    expect(rowAt(removeRow(rows, 1), 1)?.name).toBe('bug')
    expect(listChanges(['bug', 'chore'], namesOf(rows))).toBe(1)
  })
})

function Harness({ start, problems }: { start: string[]; problems?: Map<number, string[]> }) {
  const [rows, setRows] = useState<NameRow[]>(() => rowsOf(start))
  return <NameList what="label" rows={rows} onRows={setRows} problems={problems} placeholder="A new label" addText="Add label" testid="labels" />
}

function mount(start: string[], problems?: Map<number, string[]>) {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() => root.render(<Harness start={start} problems={problems} />))
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  const rows = () => Array.from(el.querySelectorAll<HTMLElement>('[data-testid="labels-row"]'))
  const button = (name: string) => Array.from(el.querySelectorAll('button')).find((b) => b.getAttribute('aria-label') === name || b.textContent === name)!
  const type = (text: string) => {
    const input = el.querySelector<HTMLInputElement>('[data-testid="labels-new"]')!
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
  }
  return { el, rows, button, type }
}

describe('NameList', () => {
  it('says a duplicate on its own row and drops it when removed', () => {
    const m = mount(['bug', 'chore'])
    m.type('bug')
    act(() => m.button('Add label').click())
    const last = m.rows()[2]
    expect(last.dataset.bad).toBe('true')
    expect(last.textContent).toContain('The label “bug” is listed twice. Remove one.')
    expect(last.textContent).toContain('new')
    expect(m.rows()[0].dataset.bad).toBeUndefined()
    // Removing the first bug strikes it through; the added one is then alone.
    act(() => m.button('Remove bug').click())
    expect(m.rows().map((r) => r.dataset.name)).toEqual(['bug', 'chore', 'bug'])
    expect(m.rows()[0].textContent).toContain('removed when you save')
    expect(m.rows()[2].dataset.bad).toBeUndefined()
    act(() => m.button('Undo removing bug').click())
    expect(m.rows()[0].textContent).not.toContain('removed')
    expect(m.rows()[2].dataset.bad).toBe('true')
  })
  it('puts a server problem on the row its index names, past a removed row', () => {
    const m = mount(['bug', 'chore', 'docs'], new Map([[1, ['The label "docs" is too long.']]]))
    expect(m.rows()[1].dataset.bad).toBe('true')
    act(() => m.button('Remove bug').click())
    // labels[1] now names docs, the second row sent.
    expect(m.rows()[2].textContent).toContain('too long')
    act(() => m.button('Move docs up').click())
    expect(m.rows().map((r) => r.dataset.name)).toEqual(['bug', 'docs', 'chore'])
  })
})
