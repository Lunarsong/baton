// @vitest-environment jsdom
// R305, R306: a move's review rule in the workflow editor. Ticking "A review
// by someone other than who did the work" offers who may review and chooses
// "By another session" first; "By another person or agent" is true; unticking
// turns the rule off.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import type { Transition } from '../../api/types'
import { basic } from '../../lib/fixtures.test-util'
import { ConfirmDialog, RulesDialog, violationWords } from './dialogs'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  document.body.innerHTML = ''
})

function mount(from: string, to: string) {
  const applied: Partial<Transition>[] = []
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() => root.render(<RulesDialog cfg={basic} from={from} to={to} label={(k) => k} readOnly={false} onApply={(p) => applied.push(p)} onClose={() => {}} />))
  cleanup.push(() => act(() => root.unmount()))
  const box = () => [...document.querySelectorAll<HTMLLabelElement>('label')].find((l) => l.textContent?.startsWith('A review by someone other'))!.querySelector('input')!
  const radio = (title: string) => [...document.querySelectorAll<HTMLLabelElement>('[data-testid="wf-review-by"] label')].find((l) => l.textContent?.startsWith(title))?.querySelector('input')
  const click = (i: HTMLInputElement) => act(() => i.click())
  const apply = () => {
    act(() => (document.querySelector('[data-testid="wf-rules-apply"]') as HTMLButtonElement).click())
    return applied.at(-1)!.guards!.review_by_other
  }
  return { box, radio, click, apply }
}

describe('the review rule', () => {
  it('ticking chooses another session first, and the other kind is true', () => {
    const d = mount('backlog', 'ready')
    expect(d.box().checked).toBe(false)
    expect(document.querySelector('[data-testid="wf-review-by"]')).toBeNull()
    d.click(d.box())
    expect(d.radio('By another session')!.checked).toBe(true)
    expect(d.radio('By another person or agent')!.checked).toBe(false)
    expect(d.apply()).toBe('session')
    d.click(d.radio('By another person or agent')!)
    expect(d.radio('By another session')!.checked).toBe(false)
    expect(d.apply()).toBe(true)
  })

  it('unticking turns the rule off', () => {
    const d = mount('in-review', 'awaiting-approval')
    expect(d.radio('By another person or agent')!.checked).toBe(true)
    d.click(d.box())
    expect(document.querySelector('[data-testid="wf-review-by"]')).toBeNull()
    expect(d.apply()).toBeUndefined()
  })
})

describe('the workflow’s confirm (R398)', () => {
  it('says project where the server’s floor words say arc (R459)', () => {
    const v = { code: 'floor_lowered', field: 'arc_workflow.transitions', detail: 'Agents may now move an arc from Idea to To shape. Only people could before.' }
    expect(violationWords(v)).toBe('Agents may now move a project from Idea to To shape. Only people could before.')
  })

  it('lists what the save lowers of the floor and offers Save anyway; with nothing lowered, Save', () => {
    const show = (floor: { code: string; field: string; detail: string }[], changes: { path: string; before: string; after: string }[] = []) => {
      const el = document.createElement('div')
      document.body.append(el)
      const root = createRoot(el)
      act(() => root.render(<ConfirmDialog changes={changes} effects={[]} label={(k) => k} busy={false} onSave={() => {}} onClose={() => {}} floor={floor} />))
      cleanup.push(() => act(() => root.unmount()))
      return el
    }
    const words = 'Agents may now move a ticket from awaiting-approval to approved. Only people could before.'
    const el = show([{ code: 'floor_lowered', field: 'moves.awaiting-approval->approved', detail: words }])
    expect(el.querySelector('[data-testid="wf-confirm-floor"]')?.textContent).toBe(words)
    expect(el.querySelector('[data-testid="wf-confirm-save"]')?.textContent).toBe('Save anyway')
    // A move an order of the columns gives a coordinator is named alike (BAT-301); one it takes away is not.
    const move = { path: 'moves.doing->ready.coordinator_power', before: '', after: 'other_moves' }
    const gained = show([], [move])
    expect(gained.querySelector('[data-testid="wf-confirm-floor"]')?.textContent).toBe('A coordinator can now make doing → ready, by the power “Other people-only moves”.')
    expect(gained.querySelector('[data-testid="wf-confirm-save"]')?.textContent).toBe('Save anyway')
    expect(show([], [{ ...move, before: 'review_moves', after: '' }]).querySelector('[data-testid="wf-confirm-floor"]')).toBeNull()
    const none = show([])
    expect(none.querySelector('[data-testid="wf-confirm-floor"]')).toBeNull()
    expect(none.querySelector('[data-testid="wf-confirm-save"]')?.textContent).toBe('Save')
  })
})
