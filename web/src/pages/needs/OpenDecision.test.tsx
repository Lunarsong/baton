// @vitest-environment jsdom
// A decision open in its the Dashboard row (R471), its card read whole: Send
// holds the answer for the undo window while the row leaves the list, and
// the Sent line's Undo stops it there, says nothing was sent and brings the
// row back open.
import { act, useRef } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { DecisionView, OwedRow } from '../../api/types'
import { api } from '../../api/client'
import { undoWindowMs } from '../../lib/decisions'
import { sessionOver } from '../../lib/heldSend'
import { owedId } from '../../lib/needs'
import { installShortcuts } from '../../lib/shortcuts'
import { ToastProvider } from '../../ui/Toast'
import { InPlaceContext, SentLineView, useInPlaceHost } from './inPlace'
import { OwedRowView } from './rows'

const { d } = vi.hoisted(() => ({
  d: {
    key: 'PA-D1',
    state: 'open',
    kind: 'product',
    version: 3,
    question: 'Where does the gift card field go?',
    options: [
      { key: 'A', label: 'In the payment step, under the card' },
      { key: 'B', label: 'In the order summary, beside the discount code' },
    ],
    recommendation: { option: 'A', reason: 'The help pages keep their links.' },
    raised: { by: { handle: 'impl-1', kind: 'agent' }, at: 1 },
    addressee: 'lead',
    answers: [],
    leanings: [],
  } as unknown as DecisionView,
}))

vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const read = { data: { decision: d }, reload: async () => {} }
  return { ...real, useDecision: () => read, useConfig: () => ({ data: undefined }), useTicket: () => ({}), useMembers: () => ({}) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ access: 'member', roles: [] }), isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.spyOn(api, 'GET').mockReturnValue(new Promise(() => {}) as never)
  cleanup.push(installShortcuts(window))
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  sessionOver()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

const dec = (n: number): OwedRow => ({ kind: 'decision', section: 'decide', workspace: 'PA', object: `PA-D${n}`, ticket: `PA-${n}`, what: `Question ${n}?`, since: 1, by: 'impl-1' }) as OwedRow
const rows = [dec(1), dec(2)]

function Host() {
  const list = useRef<HTMLDivElement>(null)
  const ip = useInPlaceHost(list)
  return (
    <>
      <SentLineView line={ip.line} said={ip.said} />
      <div ref={list}>
        <InPlaceContext.Provider value={ip.ctx}>
          <ul>
            {rows.map((r) => (
              <OwedRowView key={owedId(r)} r={r} now={0} kindOf={() => 'human'} onChanged={() => {}} />
            ))}
          </ul>
        </InPlaceContext.Provider>
      </div>
    </>
  )
}

function mount(): HTMLElement {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <Host />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}

const rowOf = (el: HTMLElement, n: number) => el.querySelector<HTMLElement>(`li[data-object="PA-D${n}"]`)!
const titleOf = (el: HTMLElement, n: number) => rowOf(el, n).querySelector<HTMLButtonElement>('[data-testid="needs-row-link"]')!
const key = (k: string) => act(() => void document.body.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })))

describe('a decision open in its row', () => {
  it('Send leaves the row in the window; Undo stops it, says nothing was sent and opens the row again', () => {
    vi.useFakeTimers()
    const post = vi.spyOn(api, 'POST')
    const el = mount()
    act(() => titleOf(el, 1).click())
    const card = rowOf(el, 1).querySelector<HTMLElement>('[data-testid="needs-open-decision"]')!
    act(() => card.querySelector<HTMLElement>('[data-testid="option"][data-option="B"]')!.click())
    act(() => card.querySelector<HTMLButtonElement>('[data-testid="send"]')!.click())
    expect(rowOf(el, 1).hidden).toBe(true)
    expect(rowOf(el, 2).hasAttribute('data-open')).toBe(true)
    act(() => el.querySelector<HTMLButtonElement>('[data-testid="needs-sent-undo"]')!.click())
    expect(el.querySelector('[data-testid="needs-sent-said"]')!.textContent).toBe('Not sent: PA-D1 is back in the list.')
    expect(rowOf(el, 1).hidden).toBe(false)
    expect(rowOf(el, 1).hasAttribute('data-open')).toBe(true)
    expect(rowOf(el, 2).hasAttribute('data-open')).toBe(false)
    act(() => void vi.advanceTimersByTime(undoWindowMs() + 1000))
    expect(post).not.toHaveBeenCalled()
  })

  it('a comment typed in an open row is there again when the row reopens after Close, another row’s title, K or J (R361)', () => {
    const el = mount()
    const shown = (n: number) => rowOf(el, n).querySelector<HTMLElement>('[data-testid="needs-open-item"]:not([hidden])')
    const comment = (n: number) => shown(n)?.querySelector<HTMLTextAreaElement>('[data-testid="comment"] textarea, textarea[data-testid="comment"]')?.value
    act(() => titleOf(el, 1).click())
    const box = shown(1)!.querySelector<HTMLTextAreaElement>('[data-testid="comment"] textarea, textarea[data-testid="comment"]')!
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(box, 'The help pages keep their links.')
      box.dispatchEvent(new Event('input', { bubbles: true }))
    })
    act(() => shown(1)!.querySelector<HTMLButtonElement>('[data-testid="needs-open-close"]')!.click())
    expect(shown(1)).toBeNull()
    act(() => titleOf(el, 1).click())
    expect(comment(1)).toBe('The help pages keep their links.')
    act(() => titleOf(el, 2).click())
    expect(shown(1)).toBeNull()
    key('k')
    expect(comment(1)).toBe('The help pages keep their links.')
    key('j')
    expect(shown(1)).toBeNull()
    expect(rowOf(el, 2).hasAttribute('data-open')).toBe(true)
    act(() => titleOf(el, 1).click())
    expect(comment(1)).toBe('The help pages keep their links.')
  })
})
