// @vitest-environment jsdom
// Finished's Reopen: one toast says the ticket reopened.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Config } from '../../api/types'
import type { FinishedRow } from '../../lib/finished'
import { ToastProvider } from '../../ui/Toast'
import { FinishedReopen } from './Finished'

const ticket = { key: 'PA-9', title: 'Export button flickers', state: 'done', version: 4 }
let needs: string[] = []
const get = vi.fn(async (..._a: unknown[]) => ({ data: { ticket, next_transitions: [{ to: 'ready', label: 'reopen', human_only: true, needs }] } }))
const post = vi.fn(async (..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { event_seq: 7, ticket: { ...ticket, state: 'ready', version: 5 } } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: (...a: unknown[]) => get(...a) } }
})
vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as Record<string, unknown>), useDecisionQueue: () => ({ data: undefined }) }))
vi.mock('../../session', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useSession: () => ({ me: { person: { handle: 'lead', kind: 'human' }, memberships: [] } }),
}))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  needs = []
  post.mockClear()
})

const config = { workflow: { states: [{ name: 'done', label: 'Done', category: 'done' }, { name: 'ready', label: 'Ready', category: 'ready' }, { name: 'dropped', label: 'Dropped', category: 'closed' }], transitions: [] } } as unknown as Config
const row = { id: 'e1.9', at: 1, by: 'review', workspace: 'PA', ticket: 'PA-9', title: ticket.title, state: 'done', version: 4, send_back: false, reopen: true } as FinishedRow

async function mount() {
  const on = { onClose: vi.fn(), onDone: vi.fn() }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <FinishedReopen row={row} config={config} label={(st) => st} {...on} />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return on
}

async function type(el: HTMLInputElement, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const reason = () => document.querySelector<HTMLInputElement>('[data-testid="back-reason"]')
const go = () => document.querySelector<HTMLButtonElement>('[data-testid="back-confirm-go"]')!
const press = () => act(async () => go().click())
const toasts = () => [...document.querySelectorAll('[data-testid="toast"]')].map((t) => t.querySelector('div')?.textContent)

describe('Finished’s Reopen', () => {
  it('says once that the ticket reopened', async () => {
    const on = await mount()
    await type(reason()!, 'Still flickers.')
    await press()
    expect(post).toHaveBeenCalledTimes(1)
    expect(on.onDone).toHaveBeenCalledTimes(1)
    expect(toasts()).toEqual(['PA-9 moved to Ready.'])
  })
})
