// @vitest-environment jsdom
// Sign-out while an answer waits out its undo window (BAT-217): it is sent
// before the session ends, never after it. Sign-out waits for the reply, but
// not for ever: the sign-in page says nothing of one that went, and names
// one refused or not confirmed. A session that ends by itself says what
// waited was not sent.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api, ApiError, call, toProblem } from './api/client'
import { heldDraft, type Said } from './lib/heldSend'
import { useUndoSend } from './pages/decide/SendBar'
import { LoginPage } from './pages/Login'
import { SessionProvider, useSession } from './session'
import { ToastProvider } from './ui/Toast'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let done = () => {}
let log: string[] = []
beforeEach(() => {
  log = []
  vi.useFakeTimers()
  vi.spyOn(api, 'GET').mockResolvedValue({ data: { csrf_token: 'x', person: { handle: 'ines' }, memberships: [], session: { id: 's' } }, response: new Response() } as never)
  vi.spyOn(api, 'POST').mockImplementation((async (path: string) => {
    log.push(path)
    return { data: {}, response: new Response() }
  }) as never)
})
afterEach(() => {
  done()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

async function mount(reply?: () => Promise<unknown>, held = true, says?: () => Said | undefined) {
  let hold!: ReturnType<typeof useUndoSend>
  let session!: ReturnType<typeof useSession>
  function Page() {
    hold = useUndoSend('decision:PA-D4')
    return null
  }
  let leave!: (b: boolean) => void
  function App() {
    const [away, setAway] = useState(false)
    leave = setAway
    session = useSession()
    return session.status === 'in' ? (away ? null : <Page />) : session.status === 'out' ? <LoginPage /> : null
  }
  const host = document.createElement('div')
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter><ToastProvider><SessionProvider><App /></SessionProvider></ToastProvider></MemoryRouter>))
  done = () => act(() => root.unmount())
  act(() => {
    hold.start(async () => {
      log.push('answer')
      await reply?.()
      log.push('stored')
    }, { what: 'PA-D4, B', keys: ['PA-D4'], ...(held ? { body: {} } : {}), says, back: { to: '/d/PA-D4', words: 'Open PA-D4' }, kept: { words: 'as typed' } })
  })
  return { host, leave: () => act(() => leave(true)), signOut: () => act(async () => void session.signOut()), undo: () => act(() => void hold.undo()), refresh: () => act(async () => void (await session.refresh().catch(() => {}))), signIn: (handle: string) => act(async () => session.signedIn({ csrf_token: 'z', person: { handle }, memberships: [], session: { id: 'z' } } as never)) }
}

it('sends what waits, and hears its reply, before the session ends', async () => {
  const { host, signOut } = await mount(undefined)
  await signOut()
  expect(log).toEqual(['answer', 'stored', '/v1/auth/logout'])
  // Its reply was heard in the session: the sign-in page says nothing of it.
  expect(host.querySelector('[data-testid="toast"]')).toBeNull()
  expect(host.querySelector('[data-testid="login-unconfirmed"]')).toBeNull()
})

it('an approval’s Send goes the same way, and never under the next person’s session', async () => {
  const { signOut } = await mount(undefined, false)
  await signOut()
  await act(async () => void vi.advanceTimersByTime(15_000))
  expect(log).toEqual(['answer', 'stored', '/v1/auth/logout'])
})

it('signs out after five seconds without a reply, and at once when nothing waits', async () => {
  const slow = await mount(() => new Promise(() => {}))
  await slow.signOut()
  expect(log).toEqual(['answer'])
  await act(async () => void vi.advanceTimersByTime(5_000))
  expect(log).toEqual(['answer', '/v1/auth/logout'])
  // By its key alone: whoever signs in next may read it.
  expect(slow.host.querySelector('[data-testid="login-unconfirmed"]')?.textContent).toBe('Signed out. Baton didn’t confirm PA-D4; check it when you sign in again.')
  done()
  log = []
  const undone = await mount(undefined)
  undone.undo()
  await undone.signOut()
  expect(log).toEqual(['/v1/auth/logout'])
})

it('held as the session ends by itself, it says it was not sent, never that it was', async () => {
  // As the server words it, for a client.
  const over = { status: 401, code: 'unauthenticated', title: 'Unauthorized', detail: 'decision.answer needs a credential: a web session\'s cookie, or a token sent as Authorization: Bearer.', fix: 'Sign in again, enrol again, or start a new session.' }
  const { host } = await mount(() => Promise.reject(new ApiError(toProblem(over, new Response(null, { status: 401 })))))
  await act(async () => void (await call(async () => ({ error: over, response: new Response(null, { status: 401 }) })).catch(() => {})))
  expect(log).toEqual([])
  expect([...host.querySelectorAll('[data-testid="toast"]')].map((t) => t.textContent)).toEqual(['Not sent: PA-D4. Your session ended. Sign in again.'])
})

it('an approval held as the session ends by itself never goes, though someone else has signed in by then', async () => {
  await mount(undefined, false)
  await act(async () => void (await call(async () => ({ error: { status: 401, code: 'session_ended' }, response: new Response(null, { status: 401 }) })).catch(() => {})))
  await act(async () => void vi.advanceTimersByTime(15_000))
  expect(log).toEqual([])
})

it('someone else’s session, read again in this tab, ends this one: what waited never goes as theirs (ui_same_person)', async () => {
  const { host, refresh } = await mount(undefined)
  vi.mocked(api.GET).mockResolvedValue({ data: { csrf_token: 'y', person: { handle: 'mo' }, memberships: [], session: { id: 't' } }, response: new Response() } as never)
  await refresh()
  expect(host.querySelector('[data-testid="login-ended"]')?.textContent).toBe('You’re signed out here: someone else signed in on this browser. Nothing you did here since was sent.')
  expect(host.querySelector('[data-testid="toast"]')?.textContent).toContain('Not sent: PA-D4. ')
  // A page that failed to save reads the session again, after the tab's own is over: it never becomes theirs.
  await refresh()
  expect(host.querySelector('[data-testid="login-ended"]')).not.toBeNull()
  await act(async () => void vi.advanceTimersByTime(15_000))
  expect(log).toEqual([])
})

it('a reply that comes after sign-out gave up on it is told by key alone: whoever signs in next may read it', async () => {
  let reply = () => {}
  const { host, signOut } = await mount(() => new Promise<void>((r) => (reply = r)))
  await signOut()
  await act(async () => void vi.advanceTimersByTime(5_000))
  await act(async () => reply())
  expect(host.querySelector('[data-testid="toast"]')?.textContent).toMatch(/^Sent: PA-D4\.(?! B)/)
})

it('someone else signs in here while it counts, by a link opened in the app: it never goes as theirs, and is told by its key', async () => {
  const { host, leave, signIn } = await mount(undefined)
  leave()
  await signIn('mo')
  expect([...host.querySelectorAll('[data-testid="held-line"]')]).toEqual([])
  expect(host.querySelector('[data-testid="toast"]')?.textContent).toMatch(/^Not sent: PA-D4\. (?!.*(B\b|Open))/)
  await act(async () => void vi.advanceTimersByTime(15_000))
  expect(log).toEqual([])
})

it('what the last session sent and never heard of is neither waited for nor named by the next one’s sign-out', async () => {
  const { host, signOut, signIn } = await mount(() => new Promise(() => {}))
  await act(async () => void vi.advanceTimersByTime(10_000))
  expect(log).toEqual(['answer'])
  await act(async () => void (await call(async () => ({ error: { status: 401, code: 'session_ended' }, response: new Response(null, { status: 401 }) })).catch(() => {})))
  await signIn('mo')
  await signOut()
  expect(log).toEqual(['answer', '/v1/auth/logout'])
  expect(host.querySelector('[data-testid="login-unconfirmed"]')).toBeNull()
})

it.each([true, false])('its page left (%s), the session ending by itself stops it at once: no words of it, no Undo and no draft for whoever signs in next (ui_hold_session)', async (left) => {
  const { host, leave, signIn } = await mount(undefined)
  if (left) {
    leave()
    expect(host.querySelector('[data-testid="held-words"]')?.textContent).toBe('Sending PA-D4, B, in 10 s.')
  }
  await act(async () => void (await call(async () => ({ error: { status: 401, code: 'session_ended' }, response: new Response(null, { status: 401 }) })).catch(() => {})))
  expect(host.querySelector('[data-testid="held-line"]')).toBeNull()
  expect(host.querySelector('[data-testid="held-said"]')?.textContent).toBe('')
  expect([...host.querySelectorAll('[data-testid="toast"]')].map((t) => t.textContent)).toEqual([expect.stringMatching(/^Not sent: PA-D4\. (?!.*(B\b|Open))/)])
  expect(heldDraft('decision:PA-D4')).toBeUndefined()
  await signIn('mo')
  await act(async () => void vi.advanceTimersByTime(15_000))
  expect(log).toEqual([])
})

it('refused as sign-out sends it, the sign-in page says it was not sent', async () => {
  const closed = { status: 409, code: 'decision_closed', title: 'Conflict', detail: 'PA-D4 is closed.' }
  const { host, signOut } = await mount(() => Promise.reject(new ApiError(toProblem(closed, new Response(null, { status: 409 })))))
  await signOut()
  expect(log).toEqual(['answer', '/v1/auth/logout'])
  // By its key alone, though the refusal was heard while the session ran.
  expect(host.querySelector('[data-testid="toast"]')?.textContent).toMatch(/^Not sent: PA-D4\. (?!.*B\b)/)
})

it('its reply lost as sign-out sends it, the sign-in page says so, by its key alone', async () => {
  const { host, signOut } = await mount(() => Promise.reject(new ApiError(toProblem({ status: 0, code: 'network', title: 'No reply', detail: 'Baton did not answer.' }, new Response(null, { status: 503 })))))
  await signOut()
  expect(host.querySelector('[data-testid="toast"]')?.textContent).toMatch(/^PA-D4: (?!.*B\b)/)
})

it('its reply heard while the sign-out itself is out, the sign-in page does not call it unconfirmed', async () => {
  let reply = () => {}
  let out = () => {}
  const { host, signOut } = await mount(() => new Promise<void>((r) => (reply = r)))
  vi.mocked(api.POST).mockImplementation((() => new Promise((r) => (out = () => r({ data: {}, response: new Response() })))) as never)
  await signOut()
  await act(async () => void vi.advanceTimersByTime(5_000))
  await act(async () => reply())
  await act(async () => out())
  expect(host.querySelector('[data-testid="toast"]')).toBeNull()
  expect(host.querySelector('[data-testid="login-unconfirmed"]')).toBeNull()
})

it.each([
  ['went whole', undefined, []],
  ['went in part', { not: '1 of 2 went. Not approved or denied: PA-P2.' }, ['1 of 2 went. Not approved or denied: PA-P2.']],
  ['in its own words', '1 sent, 1 refused. Not sent: PA-D4.', ['1 sent, 1 refused. Not sent: PA-D4.']],
])('a batch that %s as sign-out sends it: only what did not go is said on the sign-in page', async (_, said, toasts) => {
  const { host, signOut } = await mount(undefined, true, () => said)
  await signOut()
  expect([...host.querySelectorAll('[data-testid="toast"]')].map((t) => t.textContent)).toEqual(toasts)
})

it('its page left, sign-out sends it before the session ends, and leaves no toast on the sign-in page', async () => {
  const { host, leave, signOut } = await mount(undefined)
  leave()
  await signOut()
  expect(log).toEqual(['answer', 'stored', '/v1/auth/logout'])
  expect(host.querySelector('[data-testid="toast"]')).toBeNull()
})

it('undone on another page, its words are kept for its card, but not past the session (ui_hold_session)', async () => {
  const { host, leave } = await mount(undefined)
  leave()
  await act(async () => host.querySelector<HTMLElement>('[data-testid="held-undo"]')!.click())
  expect(heldDraft('decision:PA-D4')).toMatchObject({ kept: { words: 'as typed' } })
  await act(async () => void (await call(async () => ({ error: { status: 401, code: 'session_ended' }, response: new Response(null, { status: 401 }) })).catch(() => {})))
  expect(heldDraft('decision:PA-D4')).toBeUndefined()
  // The toast that waited with its way back says no more than the key now, and goes in its time.
  expect([...host.querySelectorAll('[data-testid="toast"]')].map((t) => t.textContent)).toEqual(['Not sent: PA-D4.'])
  await act(async () => void vi.advanceTimersByTime(15_000))
  expect(host.querySelector('[data-testid="toast"]')).toBeNull()
  expect(log).toEqual([])
})
