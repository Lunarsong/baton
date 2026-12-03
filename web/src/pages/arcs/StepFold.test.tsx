// @vitest-environment jsdom
// The plan's fold row and a folded step's line (BAT-241): Open all and Close
// all both stay on the row, so the one pressed keeps the focus; the
// workspace's default mode is marked in words and described; a refused save
// says so; a folded step with only closed tickets says it is not settled.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it } from 'vitest'
import type { ArcChild, PlanGroup } from '../../lib/arcPage'
import type { FoldMode } from '../../lib/stepFold'
import { StepState } from './ArcPage'
import { FoldRow } from './StepFold'
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
  document.body.innerHTML = ''
})

function mount(node: React.ReactNode): HTMLElement {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const root = createRoot(el)
  act(() => root.render(<MemoryRouter>{node}</MemoryRouter>))
  unmount = () => act(() => root.unmount())
  return el
}

const noop = () => {}
const row = (p: Partial<Parameters<typeof FoldRow>[0]> = {}) => <FoldRow folded={2} steps={6} mode="finished" workspace="finished" onAll={noop} onMode={noop} {...p} />
const byTest = (el: HTMLElement, id: string) => el.querySelector<HTMLElement>(`[data-testid="${id}"]`)

it('Open all and Close all are both on the row whether no step or every step is folded', () => {
  for (const folded of [0, 6]) {
    const el = mount(row({ folded }))
    expect(byTest(el, 'arc-open-all')).not.toBeNull()
    expect(byTest(el, 'arc-close-all')).not.toBeNull()
    unmount?.()
    unmount = undefined
  }
})

it('the button pressed keeps the focus once every step has folded or opened', () => {
  function Row() {
    const [folded, setFolded] = useState(2)
    return row({ folded, onAll: (open) => setFolded(open ? 0 : 6) })
  }
  const el = mount(<Row />)
  for (const id of ['arc-close-all', 'arc-open-all']) {
    const b = byTest(el, id)!
    b.focus()
    act(() => b.click())
    expect(document.activeElement).toBe(byTest(el, id))
  }
})

it('the workspace’s default mode says so in words and in its description', () => {
  const el = mount(row({ mode: 'all_but_active' as FoldMode, workspace: 'finished' }))
  const fin = byTest(el, 'arc-fold-finished')!
  expect(fin.textContent).toBe('Finished (default)')
  expect(byTest(el, 'arc-fold-all_but_active')!.textContent).toBe('All but active')
  const desc = fin.getAttribute('aria-describedby')
  expect(desc && document.getElementById(desc)?.textContent).toBe('The workspace’s default fold')
  expect(byTest(el, 'arc-fold-all_but_active')!.hasAttribute('aria-describedby')).toBe(false)
})

it('a refused save is said on the row', () => {
  const el = mount(row({ error: 'All but active could not be saved, so the saved fold shows. Read the page again.' }))
  const err = byTest(el, 'arc-fold-error')!
  expect(err.getAttribute('role')).toBe('alert')
  expect(err.textContent).toBe('All but active could not be saved, so the saved fold shows. Read the page again.')
  expect(byTest(mount(row()), 'arc-fold-error')).toBeNull()
})

const wont = (key: string): ArcChild => ({ key, title: key, state: 'wont-fix', category: 'closed', fromItem: 's' })
const done = (key: string): ArcChild => ({ key, title: key, state: 'done', category: 'done', fromItem: 's' })
const group = (children: ArcChild[]): PlanGroup => ({
  item: { id: 's', text: 'Step', done_when: '', state: 'open', position: 1, has_detail: false, made_count: children.length },
  children,
  done: children.filter((c) => c.category === 'done').length,
})

it('a folded step whose every ticket is closed, not settled, says so after its Open', () => {
  const folded = mount(<StepState g={group([wont('a'), wont('b')])} n={1} now={0} folded />)
  expect(byTest(folded, 'arc-step-open')).not.toBeNull()
  expect(byTest(folded, 'arc-step-state')!.textContent).toBe('Open· not settled')
  unmount?.()
  unmount = undefined
  const open = mount(<StepState g={group([wont('a'), wont('b')])} n={1} now={0} />)
  expect(byTest(open, 'arc-step-state')!.textContent).toBe('Open')
})

it('a folded step with done and closed tickets, not settled, says so after its count', () => {
  const el = mount(<StepState g={group([done('a'), wont('b')])} n={1} now={0} folded />)
  expect(byTest(el, 'arc-step-state')!.textContent).toBe('1 of 1 done · not settled')
})
