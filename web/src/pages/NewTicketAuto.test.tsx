// @vitest-environment jsdom
// New ticket's Assignees start at Automatic (BAT-225, R476): State turns to
// the ready state and says so, Create sends assign auto with no assignees,
// and the toast says what the server did, never the preview. Backlog may
// still be chosen, and then the board picks nobody and nothing is sent.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ToastProvider } from '../ui/Toast'
import { NewTicketPage } from './NewTicket'

const replies: Record<string, unknown> = {}
let suggestFails = false
const post = vi.fn(async (path: string, ..._a: unknown[]) => {
  if (suggestFails && path === '/v1/workspaces/{ws}/assignee/suggest') throw new Error('offline')
  return { data: replies[path] }
})
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (p: string, ...a: unknown[]) => post(p, ...a), PATCH: vi.fn(), GET: vi.fn() } }
})
const config = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', category: 'ready', required_fields: ['summary.goal'] },
    ],
    transitions: [{ from: ['backlog'], to: 'ready' }],
  },
  types: ['task'],
  priorities: ['normal'],
  labels: ['payments', 'refunds'],
  fields: {},
}
const members = [
  { handle: 'lead', kind: 'human', access: 'admin', roles: ['owner'], display_name: 'lead', version: 1 },
  { handle: 'impl-2', kind: 'agent', access: 'agent', roles: ['implementer'], display_name: 'impl-2', version: 1 },
]
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: { config }, loading: false }), useMembers: () => ({ data: { members } }) }
})
vi.mock('./Templates', () => ({ useTemplates: () => ({ data: { templates: [] } }), templateName: (k: string) => k }))
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

function type(el: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement, value: string) {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : el instanceof HTMLSelectElement ? HTMLSelectElement.prototype : HTMLInputElement.prototype
  act(() => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }))
  })
}
const settle = (ms = 0) =>
  act(async () => {
    await new Promise((r) => setTimeout(r, ms))
    for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 0))
  })

let cleanup: (() => void)[] = []
beforeEach(() => {
  post.mockClear()
  suggestFails = false
  replies['/v1/workspaces/{ws}/assignee/suggest'] = { as_of_seq: 1, to: 'impl-2', sure: true, reason: 'similar', n: 3, tickets: ['PA-7', 'PA-9', 'PA-10'] }
  replies['/v1/workspaces/{ws}/similar'] = { rows: [] }
  replies['/v1/workspaces/{ws}/tickets'] = { ticket: { key: 'PA-12', version: 1 }, assigned: { to: 'impl-1', sure: true, reason: 'similar', n: 2, tickets: ['PA-8'] }, event_seq: 2 }
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter initialEntries={['/w/PA/new']}>
        <ToastProvider>
          <Routes>
            <Route path="/w/:ws/new" element={<NewTicketPage />} />
            <Route path="/t/:key" element={<p data-testid="made">made</p>} />
          </Routes>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const state = (host: HTMLElement) => host.querySelector<HTMLSelectElement>('[data-testid="new-state"]')!
const createBody = () => (post.mock.calls.find((c) => c[0] === '/v1/workspaces/{ws}/tickets')![1] as { body: Record<string, unknown> }).body
async function create(host: HTMLElement) {
  act(() => [...host.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent?.includes('Create ticket'))!.click())
  await settle()
}

describe('New ticket with Automatic', () => {
  it('starts at Automatic with State at ready, and says why beside it', () => {
    const host = mount()
    expect(host.querySelector('[data-testid="picker-chip"]')?.getAttribute('data-value')).toBe('@automatic')
    expect(state(host).value).toBe('ready')
    // Before the server answers where the create would file it, the hint says Ready on its condition.
    expect(host.textContent).toContain('Automatic files it in Ready if it may move there, where agents see it.')
  })

  it('searches Assignees as agents and people, the groups it offers', () => {
    const host = mount()
    act(() => host.querySelector<HTMLElement>('[data-testid="new-assignees"] [data-testid="picker-open"]')!.click())
    const search = host.querySelector<HTMLInputElement>('[data-testid="new-assignees"] [role="combobox"]')!
    expect(search.placeholder).toBe('Search agents and people')
    type(search, 'zzz')
    expect(host.querySelector('[data-testid="new-assignees"] [data-testid="picker-none"]')!.textContent).toBe('No agent or person matches “zzz”.')
  })

  it('names the board pick under Assignees once the title is written', async () => {
    const host = mount()
    type(host.querySelector<HTMLInputElement>('[name="title"]')!, 'Gift card balance is stale after a refund')
    await settle(450)
    expect(host.textContent).toContain('Automatic: impl-2 · worked on 3 similar tickets: PA-7, PA-9, PA-10.')
    const ask = post.mock.calls.find((c) => c[0] === '/v1/workspaces/{ws}/assignee/suggest')![1] as { body: { text: string; type: string } }
    expect(ask.body.type).toBe('task')
    expect(ask.body.text).toContain('Gift card balance')
  })

  it('sends the labels chosen in the preview, as create ranks them, so the line names whom create picks', async () => {
    const host = mount()
    type(host.querySelector<HTMLInputElement>('[name="title"]')!, 'Gift card balance is stale after a refund')
    await settle(450)
    const asks = () => post.mock.calls.filter((c) => c[0] === '/v1/workspaces/{ws}/assignee/suggest').map((c) => (c[1] as { body: Record<string, unknown> }).body)
    expect(asks()[0]).not.toHaveProperty('labels')
    act(() => host.querySelector<HTMLInputElement>('input[type="checkbox"][data-value="refunds"]')!.click())
    await settle(450)
    expect(asks().at(-1)!.labels).toEqual(['refunds'])
    await create(host)
    expect(createBody().labels).toEqual(asks().at(-1)!.labels)
  })

  it('sends assign auto with no assignees and moves nothing; the toast is the reply, not the preview', async () => {
    const host = mount()
    type(host.querySelector<HTMLInputElement>('[name="title"]')!, 'Gift card balance is stale after a refund')
    await settle(450)
    await create(host)
    expect(createBody()).toMatchObject({ assign: 'auto', assignees: [] })
    expect(post.mock.calls.some((c) => c[0] === '/v1/tickets/{key}/transition')).toBe(false)
    expect(document.body.textContent).toContain('PA-12 created in Ready and assigned automatically to impl-1.')
  })

  it('says Ready for sure only while the server’s answer is for the draft as it is now: hedged while the next ask waits, and after it fails', async () => {
    replies['/v1/workspaces/{ws}/assignee/suggest'] = { as_of_seq: 1, to: 'impl-2', sure: true, reason: 'similar', n: 3, tickets: ['PA-7'], files_in: { state: 'ready' } }
    const host = mount()
    const sure = 'Automatic files it in Ready, where agents see it.'
    const hedged = 'Automatic files it in Ready if it may move there, where agents see it.'
    type(host.querySelector<HTMLInputElement>('[name="title"]')!, 'Gift card balance is stale after a refund')
    await settle(450)
    expect(host.textContent).toContain(sure)
    // The draft changes: the answer is the older draft's until the next comes.
    act(() => host.querySelector<HTMLInputElement>('input[type="checkbox"][data-value="refunds"]')!.click())
    expect(host.textContent).toContain(hedged)
    await settle(450)
    expect(host.textContent).toContain(sure)
    // The next ask fails: the last answer is an older draft's, so the hint stays hedged.
    suggestFails = true
    act(() => host.querySelector<HTMLInputElement>('input[type="checkbox"][data-value="payments"]')!.click())
    await settle(450)
    expect(host.textContent).toContain(hedged)
    expect(host.textContent).not.toContain(sure)
  })

  it('in backlog, says the board picks nobody and sends no assign auto', async () => {
    const host = mount()
    type(state(host), 'backlog')
    expect(host.textContent).toContain('Automatic files a ticket in Ready. In Backlog, the board picks nobody: choose Ready, or name its assignees.')
    type(host.querySelector<HTMLInputElement>('[name="title"]')!, 'Gift card balance is stale after a refund')
    await create(host)
    expect(createBody().assign).toBeUndefined()
    expect(createBody().assignees).toEqual([])
  })
})
