// @vitest-environment jsdom
// R398: the Moves tab lists every floor_lowered warning above the moves, a
// state's lost wait and a new starting state as well as a move's, so none
// shows only in the confirm; each move a warning names carries a mark on
// its box, and its box's name says what agents gain.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { Violation } from '../../api/types'
import { basic } from '../../lib/fixtures.test-util'
import { draftOf } from '../../lib/workflowDraft'
import { MovesTab } from './EditorTabs'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  document.body.innerHTML = ''
})

function mount(floor?: Violation[]) {
  const draft = draftOf(basic)
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <MovesTab stored={draft.cfg} draft={draft} counts={undefined} effects={[]} sel="" label={(k) => k} readOnly={false} onSelect={() => {}} onAllow={() => {}} onRules={() => {}} floor={floor} />,
    ),
  )
  cleanup.push(() => act(() => root.unmount()))
  return el
}

const warn = (field: string, detail: string): Violation => ({ code: 'floor_lowered', field, detail })
const opened = 'Agents may now move a ticket from in-review to approved. Only people moved a ticket into approved before.'
const approve = 'Agents may now move a ticket from awaiting-approval to approved. Only people could before.'
const wait = "Tickets in awaiting-approval would no longer wait for a person's approval: agents may move them on."
const initial = 'Agents may now make a ticket that starts in approved. Only people moved a ticket into approved before.'
// config.validate's order: moves first, then the starting state, then waits.
const floor = [warn('moves.awaiting-approval->approved', approve), warn('moves.in-review->approved', opened), warn('workflow.initial', initial), warn('states.awaiting-approval', wait)]

describe('MovesTab: what a save lowers of the floor (R398)', () => {
  it('lists every warning above the moves, in the server’s order: a move’s, the starting state’s and a state’s wait', () => {
    const el = mount(floor)
    const lines = [...el.querySelectorAll('[data-testid="wf-floor-moves"] li')].map((li) => li.textContent)
    expect(lines).toEqual([approve, opened, initial, wait])
  })

  it('lists a warning that names no move even when none names one', () => {
    const el = mount([warn('workflow.initial', initial)])
    expect([...el.querySelectorAll('[data-testid="wf-floor-moves"] li')].map((li) => li.textContent)).toEqual([initial])
    expect(el.querySelector('[data-testid^="wf-floor-"][title]')).toBeNull()
  })

  it('marks each move a warning names, with its words on the mark and in its box’s name, and no other', () => {
    const el = mount(floor)
    const marks = [...el.querySelectorAll<HTMLElement>('[data-testid^="wf-floor-"][title]')]
    expect(marks.map((m) => m.dataset.testid).sort()).toEqual(['wf-floor-awaiting-approval->approved', 'wf-floor-in-review->approved'])
    expect(el.querySelector('[data-testid="wf-floor-in-review->approved"]')?.getAttribute('title')).toBe(opened)
    expect(el.querySelector('input[aria-label="Allow in-review → approved. ' + opened + '"]')).not.toBeNull()
    expect(el.querySelector('input[aria-label="Allow backlog → ready"]')).not.toBeNull()
  })

  it('shows no line and no mark when the floor holds', () => {
    const el = mount([])
    expect(el.querySelector('[data-testid="wf-floor-moves"]')).toBeNull()
    expect(el.querySelector('[data-testid^="wf-floor-"]')).toBeNull()
  })

  // R457: the server's arc reads as a project on the list, on a move's mark and in its box's name alike.
  it('says project where the server says arc, on the list, the mark and the box’s name', () => {
    const arcWords = 'Agents may now move a ticket from in-review to approved, and an arc with it. Only people could before.'
    const said = 'Agents may now move a ticket from in-review to approved, and a project with it. Only people could before.'
    const el = mount([warn('moves.in-review->approved', arcWords)])
    expect([...el.querySelectorAll('[data-testid="wf-floor-moves"] li')].map((li) => li.textContent)).toEqual([said])
    expect(el.querySelector('[data-testid="wf-floor-in-review->approved"]')?.getAttribute('title')).toBe(said)
    expect(el.querySelector('input[aria-label="Allow in-review → approved. ' + said + '"]')).not.toBeNull()
  })
})
