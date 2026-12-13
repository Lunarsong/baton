// @vitest-environment jsdom
// R195 (2d.md, "How changes are counted"; workflow-editor-phone.html, the
// review): a removed state is one row, its moves listed beneath it and not
// counted again, and a phone's review shows four rows, then "N more
// changes", which shows the rest.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { Change, Violation } from '../../api/types'
import { ChangeList, splitNotes } from './dialogs'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  document.body.innerHTML = ''
})

const names: Record<string, string> = { 'in-progress': 'Doing', 'in-review': 'In review', 'awaiting-approval': 'Awaiting approval', 'wont-fix': 'Won’t fix', 'needs-design': 'Needs design' }
const label = (k: string) => names[k] ?? k

// The drawn draft: 8 changes, In review's removal one of them with its 5 moves beneath.
const changes: Change[] = [
  { path: 'states.needs-design', before: '', after: 'needs-design' },
  { path: 'states.in-progress.label', before: 'In progress', after: 'Doing' },
  { path: 'states.in-review', before: 'in-review', after: '', moves: ['awaiting-approval->in-review', 'in-progress->in-review', 'in-review->awaiting-approval', 'in-review->in-progress', 'in-review->wont-fix'] },
  { path: 'moves.in-progress->awaiting-approval', before: '', after: 'in-progress->awaiting-approval' },
  { path: 'moves.awaiting-approval->in-progress', before: '', after: 'awaiting-approval->in-progress' },
  { path: 'moves.backlog->needs-design', before: '', after: 'backlog->needs-design' },
  { path: 'moves.needs-design->ready', before: '', after: 'needs-design->ready' },
  { path: 'moves.approved->done.guards.human_only', before: '', after: 'true' },
]

function render(fold: boolean, notes: Violation[] = []): HTMLUListElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<ChangeList changes={changes} more={0} label={label} effects={[{ state: 'in-review', remapped: 2, remap_to: 'in-progress' }]} fold={fold} notes={notes} />))
  cleanup.push(() => act(() => root.unmount()))
  return host.querySelector<HTMLUListElement>('[data-testid="wf-changes"]')!
}

const rows = (list: HTMLUListElement) => [...list.querySelectorAll(':scope > li')].filter((li) => !li.querySelector('[data-testid="wf-changes-more"]'))

describe('ChangeList (R195)', () => {
  it('lists a removed state as one row, its moves beneath it', () => {
    const list = render(false)
    expect(rows(list)).toHaveLength(8)
    const removal = rows(list)[2]
    expect(removal.textContent).toBe('−Removed: State In review, its 2 tickets to DoingWith its 5 moves: Awaiting approval ⇄ In review, Doing ⇄ In review and In review → Won’t fix')
    expect(list.querySelector('[data-testid="wf-changes-more"]')).toBeNull()
  })

  it('folds a phone’s review past four rows into “4 more changes”, which shows the rest', () => {
    const list = render(true)
    expect(rows(list)).toHaveLength(4)
    const more = list.querySelector<HTMLButtonElement>('[data-testid="wf-changes-more"]')!
    expect(more.textContent).toBe('4 more changes')
    act(() => more.click())
    expect(rows(list)).toHaveLength(8)
    expect(list.querySelector('[data-testid="wf-changes-more"]')).toBeNull()
  })

  it('shows a coordinator_move_added warning beside the move it names, while that row is drawn', () => {
    const warn = (field: string, power: string): Violation => ({ code: 'coordinator_move_added', field, detail: `the new people-only move from "x" to "y" falls under the coordinator power ${power}, on in this config: coordinators make it while that power is on` })
    const doing = warn('moves.in-progress->awaiting-approval', 'review_moves')
    const late = warn('moves.backlog->needs-design', 'other_moves')
    const arc = warn('arc_workflow.moves.building->dropped', 'close')
    const dead = { code: 'dead_end', field: 'states.needs-design', detail: 'Needs design has no move out' }
    const all = [doing, late, arc, dead]
    expect(splitNotes(changes, all)).toEqual({ placed: [doing, late], rest: [arc, dead] })
    // Folded on a phone, a move past the first four rows keeps its warning with the others.
    expect(splitNotes(changes, all, true)).toEqual({ placed: [doing], rest: [late, arc, dead] })
    const list = render(false, [doing, late])
    expect(rows(list)[3].querySelector('[data-testid="wf-change-coord"]')?.textContent).toBe('Coordinators may make this move while Approve and send back is on; it is on.')
    expect(rows(list)[5].querySelector('[data-testid="wf-change-coord"]')?.textContent).toBe('Coordinators may make this move while Other people-only moves is on; it is on.')
    expect(list.querySelectorAll('[data-testid="wf-change-coord"]')).toHaveLength(2)
  })
})
