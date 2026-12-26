// @vitest-environment jsdom
// Finished's Reopen: one toast says the ticket reopened. Refused because
// the ticket changed, it keeps the reason typed and says who changed it;
// pressed again it sends the new version, or, the ticket in another state,
// nothing.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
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

async function mount(projects?: typeof config.workflow) {
  const on = { onClose: vi.fn(), onDone: vi.fn(), onChanged: vi.fn() }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <FinishedReopen row={row} config={config} projects={projects} label={(st) => st} {...on} />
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

  it('names a project’s state as its own workflow does', async () => {
    const own = { initial: 'building', states: [{ name: 'done', label: 'Done', category: 'done' }, { name: 'building', label: 'Being built', category: 'active' }], transitions: [] }
    get.mockResolvedValueOnce({ data: { ticket: { ...ticket, type: 'arc' }, next_transitions: [{ to: 'building', label: 'reopen', human_only: true, needs }] } } as never)
    post.mockResolvedValueOnce({ data: { event_seq: 7, ticket: { ...ticket, type: 'arc', state: 'building', version: 5 } } })
    const on = await mount(own)
    await type(reason()!, 'One more shop to add.')
    await press()
    expect(on.onDone).toHaveBeenCalledTimes(1)
    expect(toasts()).toEqual(['PA-9 moved to Being built.'])
  })

  // A project's own workflow: its closed state, its reopening's and its done one have names of their own.
  const projects = {
    initial: 'building',
    states: [{ name: 'done', label: 'Shipped', category: 'done' }, { name: 'ready', label: 'Being built', category: 'active' }, { name: 'shelved', label: 'On the shelf', category: 'closed' }],
    transitions: [],
  }
  const read = (type: string, state = 'done') =>
    get.mockResolvedValueOnce({ data: { ticket: { ...ticket, type, state }, next_transitions: [{ to: 'shelved', human_only: true, needs }, { to: 'ready', human_only: true, needs }] } } as never)

  it('takes a project’s reopening move by its own workflow, and names its state in the dialog and in a conflict', async () => {
    needs = ['reason']
    read('arc')
    const violations = [{ code: 'required_fields_missing', field: 'reason', detail: 'Give a reason.' }]
    post.mockImplementationOnce(async () => Promise.reject(new ApiError({ type: 'about:blank', title: 'Unprocessable', status: 422, code: 'required_fields_missing', detail: '', fix: '', retryable: false, violations } as unknown as ProblemDoc)))
    await mount(projects)
    expect(document.querySelector('dialog')?.textContent).toContain('Move PA-9 to Being built')
    needs = []
    for (const c of cleanup.splice(0)) c()
    read('arc')
    await mount(projects)
    await type(reason()!, 'One more shop to add.')
    post.mockImplementationOnce(async () => Promise.reject(changed('shelved')))
    await press()
    expect(notice()).toContain('It is in On the shelf now')
    for (const c of cleanup.splice(0)) c()
    read('arc', 'ready')
    await mount(projects)
    expect(toasts()).toEqual(['PA-9 changed since this list was read: it is in being built now.'])
  })

  it('leaves a ticket that is no project to the tickets’ workflow', async () => {
    get.mockResolvedValueOnce({ data: { ticket: { ...ticket, type: 'task' }, next_transitions: [{ to: 'ready', label: 'reopen', human_only: true, needs }] } } as never)
    await mount(projects)
    await type(reason()!, 'Still flickers.')
    await press()
    expect(toasts()).toEqual(['PA-9 moved to Ready.'])
  })

  const changed = (state: string) =>
    new ApiError({
      type: 'about:blank', title: 'Conflict', status: 409, code: 'version_conflict', detail: 'PA-9 is at version 5; you sent 4.', fix: '', retryable: false,
      current: { key: 'PA-9', state, version: 5 },
      events_since: [{ seq: 8, type: state === 'done' ? 'ticket.updated' : 'ticket.transitioned', at: 1, actor: { handle: 'impl-1', kind: 'agent', host_label: 'box-b' } }],
    } as unknown as ProblemDoc)
  const sent = (n: number) => (post.mock.calls[n] as unknown as [string, { body: unknown }])[1].body
  const notice = () => document.querySelector('[data-testid="move-conflict"]')?.textContent

  it('keeps the reason when the ticket changed, and sends the new version only when pressed again', async () => {
    const on = await mount()
    await type(reason()!, 'Still flickers.')
    post.mockImplementationOnce(async () => Promise.reject(changed('done')))
    await press()
    expect(reason()?.value).toBe('Still flickers.')
    expect(notice()).toContain('PA-9 changed since you loaded it: impl-1 on box-b edited it.')
    expect([on.onDone, on.onClose, on.onChanged].map((f) => f.mock.calls.length)).toEqual([0, 0, 1])
    expect(toasts()).toEqual([])
    expect(post).toHaveBeenCalledTimes(1)
    await press()
    expect(sent(1)).toEqual({ expected_version: 5, to: 'ready', reason: 'Still flickers.' })
    expect(on.onDone).toHaveBeenCalledTimes(1)
  })

  it('keeps the reason and sends nothing more when the ticket is in another state', async () => {
    const on = await mount()
    await type(reason()!, 'Still flickers.')
    post.mockImplementationOnce(async () => Promise.reject(changed('dropped')))
    await press()
    expect(reason()?.value).toBe('Still flickers.')
    expect(notice()).toContain('It is in Dropped now, so this move was not made.')
    expect(go().disabled).toBe(true)
    await press()
    expect(post).toHaveBeenCalledTimes(1)
    expect(on.onDone).not.toHaveBeenCalled()
  })
})
