// @vitest-environment jsdom
// Whose name a write goes under (BAT-217): the browser keeps one session,
// which another tab's sign-in replaces, while this tab still shows the
// person it was opened as. The pages run through the real session and
// client, against a fetch that answers as the server does: it takes a write
// only with the token of the session the browser holds now.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

const server = vi.hoisted(() => {
  const state = { cookie: { handle: 'lead', token: 'csrf-lead' }, stored: [] as string[], down: false, hold: undefined as Promise<void> | undefined }
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
  // The client is made when its module loads, with the fetch there then.
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const r = input instanceof Request ? input : new Request(String(input), init)
    const path = new URL(r.url).pathname
    // The browser sends the cookie it holds as the request leaves.
    const { handle, token } = state.cookie
    const session = () => ({ csrf_token: token, memberships: [], person: { handle, display_name: handle, theme: 'dark', palette: 'slate', shortcuts: true, version: 1 }, session: { id: `s-${token}` } })
    if (state.down) throw new TypeError('Failed to fetch')
    if (path === '/v1/auth/session') return json(session())
    if (r.method === 'GET') return json({})
    if (r.headers.get('X-CSRF-Token') !== token) {
      await state.hold
      return json({ status: 403, code: 'csrf_failed', detail: 'No.', fix: '', retryable: false }, 403)
    }
    const { title } = JSON.parse((await r.text()) || '{}') as { title?: string }
    state.stored.push(`${title ?? path} by ${handle}`)
    await state.hold
    return json({ ticket: { key: 'PA-9' } })
  }) as typeof fetch
  return state
})

import { api, call } from './api/client'
import type { SignedIn } from './api/types'
import { failureText } from './lib/problem'
import { LoginPage } from './pages/Login'
import { MePage } from './pages/Me'
import { SessionProvider, useSession } from './session'
import { ToastProvider } from './ui/Toast'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const signIn = (handle: string, token = `csrf-${handle}`) => void (server.cookie = { handle, token })
const write = (title: string) => call(() => api.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws: 'PA' } }, body: { title } }))
/** A sign-in's answer. */
const answerTo = (handle: string, more: object = {}) => ({ csrf_token: `csrf-${handle}`, memberships: [], person: { handle, theme: 'dark', palette: 'slate' }, session: { id: `s-${handle}` }, ...more }) as unknown as SignedIn
const settle = () => act(async () => void (await new Promise((r) => setTimeout(r, 0))))

let done = () => {}
beforeEach(() => {
  signIn('lead')
  server.stored = []
  server.down = false
  server.hold = undefined
})
afterEach(() => done())

async function open(page?: React.ReactNode) {
  let session!: ReturnType<typeof useSession>
  function App() {
    session = useSession()
    return session.status === 'in' ? (page ?? null) : session.status === 'out' ? <LoginPage /> : null
  }
  const host = document.createElement('div')
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter><ToastProvider><SessionProvider><App /></SessionProvider></ToastProvider></MemoryRouter>))
  await settle()
  done = () => act(() => root.unmount())
  return { host, session: () => session }
}

it('a setting changed after someone else signed in from another tab ends this tab’s session: it never becomes theirs', async () => {
  const { host, session } = await open(<MePage />)
  signIn('mo')
  await act(async () => host.querySelector<HTMLInputElement>('input[name="theme"][value="light"]')!.click())
  await settle()
  await settle()
  expect(server.stored).toEqual([])
  expect(session().me?.person.handle).toBeUndefined()
  expect(host.querySelector('[data-testid="login-ended"]')?.textContent).toContain('someone else signed in on this browser')
})

it('a session that cannot be read again, the network down, is not over: the page stays as it is', async () => {
  const { session } = await open()
  server.down = true
  await act(async () => void (await session().refresh().catch(() => {})))
  expect(session().status).toBe('in')
  server.down = false
  await write('Checkout flow')
  expect(server.stored).toEqual(['Checkout flow by lead'])
})

it('two writes at once both go after the same person signed in again from another tab', async () => {
  await open()
  signIn('lead', 'csrf-lead-2')
  const got = await Promise.allSettled([write('Checkout flow'), write('Gift cards')])
  expect(got.map((g) => g.status)).toEqual(['fulfilled', 'fulfilled'])
  expect(server.stored.sort()).toEqual(['Checkout flow by lead', 'Gift cards by lead'])
})

it('of two writes at once after someone else signed in from another tab neither goes, and both say why', async () => {
  const { session } = await open()
  signIn('mo')
  let got: PromiseSettledResult<unknown>[] = []
  await act(async () => void (got = await Promise.allSettled([write('Checkout flow'), write('Gift cards')])))
  expect(got.map((g) => g.status === 'rejected' && failureText(g.reason))).toEqual(Array(2).fill('You’re signed out here: someone else signed in on this browser. Nothing you did here since was sent.'))
  expect(server.stored).toEqual([])
  expect(session().status).toBe('out')
})

it('what a page sends step by step stops when someone else signs in here: no later step goes as theirs (ui_same_person)', async () => {
  const { session } = await open()
  let reply = () => {}
  server.hold = new Promise((r) => (reply = r))
  void (async () => {
    await write('Checkout flow')
    await write('Its next step')
  })()
  await settle()
  server.hold = undefined
  await act(async () => void (await session().signOut()))
  signIn('mo')
  await act(async () => session().signedIn(answerTo('mo')))
  reply()
  await settle()
  expect(server.stored).not.toContain('Its next step by mo')
})

it('come back to after someone else signed in from another tab, it ends, and shows none of theirs (ui_same_person)', async () => {
  const { host, session } = await open()
  const back = async () => {
    await act(async () => void window.dispatchEvent(new Event('focus')))
    await settle()
  }
  // The network down, the same person's new session, or the same one, is no one else.
  server.down = true
  await back()
  server.down = false
  signIn('lead', 'csrf-lead-2')
  await back()
  expect(session().status).toBe('in')
  signIn('mo')
  await back()
  expect(session().status).toBe('out')
  expect(host.querySelector('[data-testid="login-ended"]')?.textContent).toContain('someone else signed in on this browser')
})

it('a write refused after someone else signed in from another tab leaves them signed in here, once they have signed in here too', async () => {
  const { session } = await open()
  signIn('mo')
  let reply = () => {}
  server.hold = new Promise((r) => (reply = r))
  void write('Checkout flow')
  await settle()
  await act(async () => session().signedIn(answerTo('mo')))
  await act(async () => reply())
  await settle()
  expect(session().me?.person.handle).toBe('mo')
  expect(server.stored).toEqual([])
})

it('a sign-in whose memberships did not fit reads the rest, and never becomes who signed in from another tab meanwhile', async () => {
  const { session } = await open()
  signIn('mo')
  await act(async () => session().signedIn(answerTo('lead', { truncated: true })))
  await settle()
  expect(session().me?.person.handle).toBe('lead')
})

it('Sign out after someone else signed in from another tab ends this tab’s session, and leaves theirs (ui_same_person)', async () => {
  const { session } = await open()
  signIn('mo')
  await act(async () => void (await session().signOut()))
  expect(session()).toMatchObject({ status: 'out', signedOut: true })
  expect(server.stored).toEqual([])
})
