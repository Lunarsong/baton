// @vitest-environment jsdom
// A toast's words are for the person they were shown to: none is left up for
// whoever is at the page after a sign-out, or after someone else signs in. A
// session that ends by itself leaves them to the same person, who may come
// back for what one of them holds.
import { act, useState, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api, unauthenticated } from './api/client'
import type { ProposalView, SignedIn } from './api/types'
import { holdSend } from './lib/heldSend'
import { useProposalSend } from './pages/approve/Flow'
import { newProposalDraft } from './pages/approve/ProposalCard'
import { SessionProvider, useSession } from './session'
import { ToastProvider, useToast, type Show } from './ui/Toast'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
const as = (handle: string) => ({ csrf_token: 'x', person: { handle }, memberships: [], session: { id: `s-${handle}` } }) as unknown as SignedIn
let done = () => {}
let toast!: Show
let session!: ReturnType<typeof useSession>
let open!: (page: ReactNode) => Promise<void>

beforeEach(async () => {
  vi.spyOn(api, 'GET').mockResolvedValue({ data: as('ines'), response: new Response() } as never)
  vi.spyOn(api, 'POST').mockResolvedValue({ data: {}, response: new Response() } as never)
  function App() {
    toast = useToast()
    session = useSession()
    const [page, setPage] = useState<ReactNode>(null)
    open = async (x) => act(async () => setPage(x))
    return page
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter><ToastProvider><SessionProvider><App /></SessionProvider></ToastProvider></MemoryRouter>))
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  act(() => {
    toast('PA-4 moved to In review', 'success')
    toast('Your reply on PA-4 was not sent: the ticket is closed.', 'error', () => true)
  })
  expect(shown()).toBe(2)
})
afterEach(() => {
  done()
  vi.restoreAllMocks()
})
const shown = () => document.querySelectorAll('[data-testid="toast"]').length

it('leaves no toast up after a sign-out', async () => {
  await act(async () => session.signOut())
  expect(session.status).toBe('out')
  expect(shown()).toBe(0)
})

it('says what waited and did not go as it was sent at the sign-out, by its key alone', async () => {
  act(() => void holdSend('decision:PA-D3', () => Promise.reject(new Error('no reply')), { what: 'PA-D3, B: Gift card first', keys: ['PA-D3'] }))
  await act(async () => session.signOut())
  expect(shown()).toBe(1)
  const said = document.querySelector('[data-testid="toast"]')!.textContent
  expect(said).toContain('PA-D3')
  expect(said).not.toContain('Gift card')
})

it('says nothing of what an approval sent at the sign-out warns of (BAT-294)', async () => {
  const full = 'The focus is full, so PA-1 is not placed; place it by hand.'
  vi.mocked(api.POST).mockResolvedValue({ data: { warnings: [{ code: 'focus_full', field: 'focus', detail: full }, { code: 'wait_loop', field: 'waits', detail: 'PA-1 and PA-3 wait on each other for ever.' }] }, response: new Response() } as never)
  const p = { key: 'PA-P1', operation: 'ticket.transition', params: { key: 'PA-1' }, body: { to: 'idea', expected_version: 3 }, state: 'pending', may_approve: true, expires_at: 9e15 } as unknown as ProposalView
  vi.mocked(api.GET).mockResolvedValue({ data: { proposal: p }, response: new Response() } as never)
  let send = () => {}
  function Page() {
    send = useProposalSend({ p, setP: () => {}, draft: newProposalDraft('approve'), onActed: () => {}, now: 1 }).send
    return null
  }
  await open(<Page />)
  act(() => send())
  await act(async () => session.signOut())
  expect(vi.mocked(api.POST).mock.calls.map((c) => c[0])).toEqual(['/v1/tickets/PA-1/transition', '/v1/auth/logout'])
  expect(shown()).toBe(0)
})

it('leaves none for someone else who signs in here', async () => {
  await act(async () => session.signedIn(as('omar')))
  expect(session.me?.person.handle).toBe('omar')
  expect(shown()).toBe(0)
})

it('keeps them when a session ends by itself and the same person signs in again', async () => {
  await act(async () => unauthenticated({ type: '', title: '', status: 401, code: 'session_ended', detail: 'The session ended.' } as never))
  expect(session.status).toBe('out')
  await act(async () => session.signedIn(as('ines')))
  expect(shown()).toBe(2)
})
