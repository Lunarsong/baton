// @vitest-environment jsdom
// A new agent's request as a workspace's admin meets it (BAT-322): its card
// starts at Approve, says who answers for the agent and who sees it; refused
// for what changed since it was read, it is read again and starts at Deny.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import type { EnrolmentRequestView } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { ApprovePage } from '../Approve'

vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), useConfig: () => ({}), useMembers: () => ({}), usePeople: () => ({ data: { people: [{ handle: 'lead', operator: true }, { handle: 'pat', operator: false }] } }) }))
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'pat', kind: 'human', operator: false }, memberships: [] }, isAdmin: (ws: string) => ws === 'PA', membership: () => ({ access: 'admin', roles: [] }) }
  return { ...((await orig()) as object), useSession: () => session, useMe: () => session.me }
})
const v = {
  id: 'er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  state: 'pending',
  agent: 'rev-13',
  new_agent: true,
  agent_exists: false,
  agent_connections: [],
  host_label: 'box-k',
  label_in_use: false,
  install_id: '01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  client_address: '198.51.100.7',
  address_seen: true,
  client_version: '1.0.3',
  workspaces: [{ workspace: 'PA', role: 'reviewer' }],
  scopes: ['read', 'write'],
  requested_at: 1,
  expires_at: 9e15,
  version: 1,
} as unknown as EnrolmentRequestView
const h = vi.hoisted(() => ({ now: undefined as object | undefined, refuse: undefined as object | undefined, reads: 0 }))
vi.mock('./requests', async (orig) => ({
  ...((await orig()) as object),
  getRequest: async () => (h.reads++, { ...v, ...h.now }),
  approveRequest: async () => {
    throw new ApiError({ status: 409, code: 'agent_exists', detail: 'The server’s words.', fix: '', ...h.refuse } as ApiError['problem'])
  },
}))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
;(window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = 10
Element.prototype.scrollIntoView = () => {}
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })

let undraw = () => {}
afterEach(() => {
  undraw()
  Object.assign(h, { now: undefined, refuse: undefined, reads: 0 })
})
async function draw() {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  undraw = () => (act(() => root.unmount()), el.remove())
  await act(async () => root.render(<MemoryRouter initialEntries={[`/approve/${v.id}`]}><ToastProvider><Routes><Route path="/approve/:id" element={<ApprovePage key="by-id" />} /></Routes></ToastProvider></MemoryRouter>))
  return { el, q: <T extends HTMLElement>(id: string) => el.querySelector<T>(`[data-testid="${id}"]`) }
}

it('starts at Approve for an admin, and says that they answer for the agent and who sees it', async () => {
  const { q } = await draw()
  expect(q('send')!.textContent).toBe('Approve')
  expect(q('request-agent-case')!.textContent).toBe('Approving creates the agent rev-13 and its connection box-k. You answer for it, and lead sees that you made it.')
})

it('starts at Deny when the month is full, and names whom to ask', async () => {
  h.now = { workspaces: [{ workspace: 'PA', role: 'reviewer', next_agent_at: Date.now() + 86_400_000 }] }
  const { q } = await draw()
  expect([q('send')!.textContent, q('request-agent-case')!.textContent, q('copy-operator-link')!.textContent]).toEqual(['Deny', 'You can’t approve it now.', 'Copy link for lead'])
  expect(q('request-only-deny')!.textContent).toMatch(/ask lead to approve it now, .+ The link leaves out the code: lead types the one the device shows\./)
})

it('is read again when its name was taken meanwhile, and starts at Deny', async () => {
  const { el, q } = await draw()
  await act(async () => {
    const x = q<HTMLInputElement>('card-code')!
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(x), 'value')!.set!.call(x, 'WDJB-MJHT')
    x.dispatchEvent(new Event('input', { bubbles: true }))
  })
  for (const t of el.querySelectorAll<HTMLInputElement>('[data-tick] input')) await act(async () => t.click())
  h.now = { handle_refused: true }
  const before = h.reads
  await act(async () => q('send')!.click())
  await act(async () => vi.waitFor(() => expect(h.reads).toBeGreaterThan(before), 5_000))
  await vi.waitFor(() => expect(q('request-blocked')).not.toBeNull(), 5_000)
  expect(h.reads).toBeGreaterThan(before)
  expect(q('request-blocked')!.textContent).toContain('rev-13, or a name that reads like it, is in use on this server, so it cannot be approved.')
  expect([q('send')!.textContent, el.textContent]).toEqual(['Deny', expect.stringContaining('Something changed while this card was open.')])
  expect(el.textContent).not.toContain('The server’s words.')
})
