// @vitest-environment jsdom
// The board's ticket peek starts a question at whoever works the ticket
// (R306), as the ticket page does: the live claim's holder first, before
// the agent that last updated the summary and the one assignee.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import type { EntryRow, MemberView } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { PeekText, TicketPeek } from './TicketPeek'

const get = vi.fn(async (path: string, ..._a: unknown[]) =>
  path.endsWith('/snapshot') ? { data: { claim: { active: { actor: 'impl-2' } } } } : { data: { entries: [] } },
)
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (p: string, ...a: unknown[]) => get(p, ...a), POST: vi.fn() } }
})
const member = (handle: string, kind: 'human' | 'agent'): MemberView => ({ handle, kind, roles: [], access: kind === 'agent' ? 'agent' : 'member', display_name: handle, version: 1 })
const members = [member('lead', 'human'), member('impl-1', 'agent'), member('impl-2', 'agent')]
// One answer for every render, as the app's cache gives: an entry's words name members from it.
const membersRead = { data: { members } }
const ticket = {
  ticket: { key: 'PA-7', title: 'The receipt page', state: 'in_progress', version: 1, assignees: ['impl-1'], labels: [] },
  current: { summary: { edited: { by: { handle: 'impl-1', kind: 'agent' }, at: Date.now() } }, activity: { total: 0 } },
  next_transitions: [],
}
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    useMembers: () => membersRead,
    useConfig: () => ({ data: undefined }),
    useTicket: () => ({ data: ticket, reload: async () => {} }),
  }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ workspace: 'PA', roles: [], access: 'member' }) }
  return { ...real, useSession: () => session }
})
// The composers say whom a question starts at; the panel's other blocks read
// nothing here.
const startsAt: string[] = []
// The inline composer's onAdded: a post from the panel, which may hand the ticket off and end its claim.
const added: { fn?: () => void } = {}
vi.mock('../ticket/Composer', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    useQuestionsToMe: () => [],
    InlineComposer: (p: { defaultTo?: string; onAdded?: () => void }) => {
      startsAt.push(p.defaultTo ?? '')
      added.fn = p.onAdded
      return null
    },
  }
})
vi.mock('../ticket/SummaryPanel', () => ({ SummaryPanel: () => null }))
vi.mock('../ticket/WaitsBlock', () => ({ WaitsBlock: () => null }))
vi.mock('../ticket/ItemsBlock', async (orig) => ({ ...((await orig()) as Record<string, unknown>), ItemsBlock: () => null }))
vi.mock('../ticket/DecisionsBlock', () => ({ DecisionsBlock: () => null }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
})

it("starts a question at the live claim's holder, before the summary's agent and the one assignee", async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  await act(async () => {
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <TicketPeek ticketKey="PA-7" onChanged={() => {}} onClose={() => {}} returnFocus={() => undefined} />
        </ToastProvider>
      </MemoryRouter>,
    )
  })
  await act(async () => {})
  expect(startsAt.at(-1)).toBe('impl-2')
  expect(get).toHaveBeenCalledWith('/v1/tickets/{key}/snapshot', expect.anything())
})

// Not moved in the panel's facts hides neither that the ticket is quiet nor when it goes back to Ready.
it.each([false, true])('a quiet ticket’s mark in the panel; Not moved %s', async (behind) => {
  const since = Date.now() - 60_000
  get.mockImplementation(async (path: string) =>
    (path.endsWith('/snapshot') ? { data: { claim: { quiet: { since, until: since + 4 * 3_600_000, back_to: 'ready', actor: 'impl-1' } } } } : { data: { entries: [] } }) as never,
  )
  const key = behind ? 'PA-20' : 'PA-21'
  Object.assign(ticket.current, { flags: behind ? { behind: { since, reasons: ['handed_off'], by: 'impl-1' } } : undefined })
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
    Object.assign(ticket.current, { flags: undefined })
  }
  await act(async () => {
    root.render(<MemoryRouter><ToastProvider><TicketPeek ticketKey={key} onChanged={() => {}} onClose={() => {}} returnFocus={() => undefined} /></ToastProvider></MemoryRouter>)
  })
  await act(async () => {})
  expect(host.querySelectorAll('[data-testid="ticket-not-moved"]')).toHaveLength(behind ? 1 : 0)
  expect(host.querySelectorAll('[data-testid="card-quiet"]')).toHaveLength(1)
  // In sight, not in the mark's tip alone.
  expect(host.querySelector('[data-testid="peek-quiet-next"]')?.textContent).toMatch(/^impl-1’s claim ran out, and it goes back to ready (on|at) /i)
})

// A ticket whose fields were left out to fit says truncated, with its title
// whole (BAT-293).
it('draws the title as the ticket has it, though a part of the ticket was left out', async () => {
  Object.assign(ticket.ticket, { truncated: true })
  const host = document.body.appendChild(document.createElement('div'))
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
    Object.assign(ticket.ticket, { truncated: undefined })
  }
  await act(async () => {
    root.render(<MemoryRouter><ToastProvider><TicketPeek ticketKey="PA-7" onChanged={() => {}} onClose={() => {}} returnFocus={() => undefined} /></ToastProvider></MemoryRouter>)
  })
  expect(host.querySelector('[data-testid="peek-title"]')?.textContent).toBe('The receipt page')
})

// A cut entry's More reads it whole (BAT-175): a read that fails is said,
// with Retry, never left as the excerpt under Less.
it('says the rest of a cut entry couldn’t be read when More’s read fails, and Retry reads it whole', async () => {
  globalThis.ResizeObserver ??= class {
    observe() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver
  const row = { id: 'e_1', type: 'note', state: 'current', version: 1, excerpt: 'Both drawings match', truncated: true, created_at: Date.now() } as unknown as EntryRow
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  const settle = () => act(async () => new Promise((ok) => setTimeout(ok, 0)))
  const line = () => host.querySelector('[data-testid="peek-entry-unread"]')
  act(() => root.render(<PeekText ticket="PA-7" row={row} refs={[]} />))
  get.mockRejectedValueOnce(new Error('busy'))
  await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="peek-entry-more"]')!.click())
  await settle()
  expect(line()?.textContent).toContain('The rest of this note couldn’t be read.')
  get.mockResolvedValueOnce({ data: { entry: { id: 'e_1', type: 'note', version: 1, body: 'Both drawings match at the rim.', refs: [] } } } as never)
  await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="peek-entry-retry"]')!.click())
  await settle()
  expect(line()).toBeNull()
  expect(host.querySelector('[data-testid="peek-entry-text"]')?.textContent?.trim()).toBe('Both drawings match at the rim.')
})

// Review 40b F5: the claim's read is trusted for 10 s, so the panel's own
// change (a post that hands off, a move that ends an agent's claim) reads it
// again, and a question then starts at whoever works the ticket now.
it('reads the claim again after its own change, so a question starts at the new holder', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  await act(async () => {
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <TicketPeek ticketKey="PA-7" onChanged={() => {}} onClose={() => {}} returnFocus={() => undefined} />
        </ToastProvider>
      </MemoryRouter>,
    )
  })
  await act(async () => {})
  expect(startsAt.at(-1)).toBe('impl-2')
  // impl-2 hands off in the panel's post; impl-1 now holds the ticket.
  get.mockImplementation(async (path: string) => (path.endsWith('/snapshot') ? { data: { claim: { active: { actor: 'impl-1' } } } } : { data: { entries: [] } }))
  await act(async () => added.fn!())
  await act(async () => {})
  expect(startsAt.at(-1)).toBe('impl-1')
})
