// @vitest-environment jsdom
// R195 (2d.md, "How changes are counted"; workflow-editor-phone.html, the
// review): a removed state is one row, its moves listed beneath it and not
// counted again, and a phone's review shows four rows, then "N more
// changes", which shows the rest.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { Change } from '../../api/types'
import { ChangeList } from './dialogs'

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

function render(fold: boolean): HTMLUListElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<ChangeList changes={changes} more={0} label={label} effects={[{ state: 'in-review', remapped: 2, remap_to: 'in-progress' }]} fold={fold} />))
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
})
