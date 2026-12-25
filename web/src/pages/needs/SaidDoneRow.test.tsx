// @vitest-environment jsdom
// The said-done row (BAT-251; BAT-D50 B): an agent said the work is done on
// a ticket not yet in review, and its person's Check row offers Move it…,
// which moves the ticket into review through ticket.transition (the
// fields it needs asked for in the move's dialog), and Not done, which
// takes the row from the person alone and changes nothing on the ticket.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CheckRow, Config } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { CheckRowView } from './rows'

// Basic's workflow, its moves into and out of review.
const basic = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', label: 'Ready', category: 'ready' },
      { name: 'in-progress', label: 'In progress', category: 'active' },
      { name: 'in-review', label: 'In review', category: 'review' },
      { name: 'done', category: 'done' },
    ],
    transitions: [
      { from: ['backlog'], to: 'ready' },
      { from: ['ready'], to: 'in-progress' },
      { from: ['in-progress'], to: 'ready' },
      { from: ['in-progress'], to: 'in-review' },
      { from: ['in-review'], to: 'done' },
    ],
  },
} as unknown as Config

let ticket: Record<string, unknown> = {}
let next: unknown[] | undefined
let members: CheckRow[] = []
const section = vi.fn(async (..._a: unknown[]) => ({ checks: members }))
const get = vi.fn(async (path: string, ..._a: unknown[]): Promise<{ data: unknown }> => {
  if (path === '/v1/tickets/{key}') return { data: { ticket, next_transitions: next } }
  if (path === '/v1/decisions') return { data: { decisions: [] } }
  throw new Error(`unexpected GET ${path}`)
})
const post = vi.fn(async (path: string, ..._a: unknown[]): Promise<{ data: unknown }> => {
  if (path === '/v1/said-done/dismiss') return { data: { dismissed: 1 } }
  return { data: { ticket: { ...ticket, state: 'in-review', version: Number(ticket.version) + 1 }, event_seq: 51 } }
})
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
    api: { GET: (p: string, ...a: unknown[]) => get(p, ...a), POST: (p: string, ...a: unknown[]) => post(p, ...a) },
  }
})
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: { config: basic } }), needsSection: (...a: unknown[]) => section(...a) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: ['admin'], name: 'Project A' }), isAdmin: () => true }
  return { ...real, useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
beforeEach(() => {
  get.mockClear()
  post.mockClear()
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  document.body.innerHTML = ''
})

const now = 1000 + 5 * 3600_000
const said: CheckRow = { id: 'e1.60', at: 1000, source: 'behind', workspace: 'PA', ticket: 'PA-12', actor: 'impl-1', code: 'done_unmoved', state: 'in-progress', span_s: 5 * 3600, what: "impl-1 said it's done, but it's still in In progress", read: 'ticket.get' }

function mount(r: CheckRow, onChanged?: (said?: string) => void) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <ul>
            <CheckRowView r={r} now={now} onChanged={onChanged} />
          </ul>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => act(() => root.unmount()))
  return host
}

const flush = () => act(async () => {})
const byId = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`)

describe('the said-done row', () => {
  beforeEach(() => {
    ticket = { key: 'PA-12', state: 'in-progress', version: 5, title: 'Refunds total negative' }
    next = [{ to: 'ready' }, { to: 'in-review' }]
    members = []
  })

  it('offers Move it… and Not done; a behind row for another reason offers neither', () => {
    mount(said)
    expect(byId('needs-said-done-move')!.textContent).toBe('Move it…')
    expect(byId('needs-said-done-not')!.textContent).toBe('Not done')
    document.body.innerHTML = ''
    mount({ ...said, id: 'e1.61', code: 'working_unmoved', what: 'impl-1 worked on it' })
    expect(byId('needs-said-done-move')).toBeNull()
    expect(byId('needs-said-done-not')).toBeNull()
  })

  it('Move it… reads the ticket and moves it into review through ticket.transition, at its version', async () => {
    mount(said)
    act(() => byId('needs-said-done-move')!.click())
    await flush()
    expect(get).toHaveBeenCalledWith('/v1/tickets/{key}', { params: { path: { key: 'PA-12' } } })
    const moves = post.mock.calls.filter((c) => c[0] === '/v1/tickets/{key}/transition')
    expect(moves).toHaveLength(1)
    const [, opts] = moves[0]! as [string, { params: unknown; body: Record<string, unknown> }]
    expect(opts.params).toEqual({ path: { key: 'PA-12' } })
    expect(opts.body).toMatchObject({ to: 'in-review', expected_version: 5 })
    expect(post).not.toHaveBeenCalledWith('/v1/said-done/dismiss', expect.anything())
  })

  it('Move it… with no move into review from here opens the move dialog with a line saying so, and moves nothing', async () => {
    ticket = { key: 'PA-12', state: 'ready', version: 3, title: 'Refunds total negative' }
    next = [{ to: 'in-progress' }]
    mount({ ...said, state: 'ready' })
    act(() => byId('needs-said-done-move')!.click())
    await flush()
    expect(document.querySelector('dialog')!.textContent).toContain('Move PA-12')
    expect(byId('move-note')!.textContent).toBe('No move from Ready leads to review here; pick one, or move it on first.')
    expect(post).not.toHaveBeenCalled()
  })

  it('Not done sends the row’s id to said_done.dismiss alone: no read of the ticket, no move', async () => {
    const changed = vi.fn()
    mount(said, changed)
    act(() => byId('needs-said-done-not')!.click())
    await flush()
    expect(post).toHaveBeenCalledTimes(1)
    expect(post).toHaveBeenCalledWith('/v1/said-done/dismiss', { body: { id: 'e1.60' } })
    expect(get).not.toHaveBeenCalledWith('/v1/tickets/{key}', expect.anything())
    expect(document.body.textContent).toContain('Not done: PA-12 stays where it is, and the row leaves your Check.')
    // The toast says it; the page's own status line does not say it again.
    expect(changed.mock.calls).toEqual([[]])
  })

  it('one agent’s said-done line lists each ticket with Move it… and Not done', async () => {
    members = ['PA-12', 'PA-13'].map((k, i) => ({ ...said, id: `e1.6${2 + i}`, ticket: k }))
    const line: CheckRow = { id: 'e1.63', at: 1000, source: 'behind', workspace: 'PA', actor: 'impl-1', code: 'done_unmoved', group: 'g1.done_unmoved.a_1', count: 2, tickets: ['PA-12', 'PA-13'], what: '' }
    mount(line)
    expect(byId('needs-said-done-move')).toBeNull()
    act(() => byId('needs-group-show')!.click())
    await flush()
    const rows = [...document.querySelectorAll('[data-testid="needs-group-ticket"]')]
    expect(rows.map((x) => x.getAttribute('data-key'))).toEqual(['PA-12', 'PA-13'])
    expect(rows.map((x) => [!!x.querySelector('[data-testid="needs-said-done-move"]'), !!x.querySelector('[data-testid="needs-said-done-not"]')])).toEqual([
      [true, true],
      [true, true],
    ])
  })
})
