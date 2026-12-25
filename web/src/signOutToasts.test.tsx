// @vitest-environment jsdom
// A toast's words are for the person they were shown to: none is left up for
// whoever is at the page after a sign-out, or after someone else signs in. A
// session that ends by itself leaves them to the same person, who may come
// back for what one of them holds.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api, unauthenticated } from './api/client'
import type { SignedIn } from './api/types'
import { holdSend } from './lib/heldSend'
import { SessionProvider, useSession } from './session'
import { ToastProvider, useToast, type Show } from './ui/Toast'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
const as = (handle: string) => ({ csrf_token: 'x', person: { handle }, memberships: [], session: { id: `s-${handle}` } }) as unknown as SignedIn
let done = () => {}
let toast!: Show
let session!: ReturnType<typeof useSession>

beforeEach(async () => {
  vi.spyOn(api, 'GET').mockResolvedValue({ data: as('ines'), response: new Response() } as never)
  vi.spyOn(api, 'POST').mockResolvedValue({ data: {}, response: new Response() } as never)
  function App() {
    toast = useToast()
    session = useSession()
    return null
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
