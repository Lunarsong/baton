// @vitest-environment jsdom
// Sign-out while an answer waits out its undo window (BAT-217): it is sent
// before the session ends, never after it, and a toast says so. Sign-out
// waits for the reply, but not for ever.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from './api/client'
import { useUndoSend } from './pages/decide/SendBar'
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

async function mount(reply: Promise<unknown> | undefined, held = true) {
  let hold!: ReturnType<typeof useUndoSend>
  let session!: ReturnType<typeof useSession>
  function Page() {
    hold = useUndoSend()
    return null
  }
  function App() {
    session = useSession()
    return session.status === 'in' ? <Page /> : null
  }
  const host = document.createElement('div')
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter><ToastProvider><SessionProvider><App /></SessionProvider></ToastProvider></MemoryRouter>))
  done = () => act(() => root.unmount())
  act(() =>
    hold.start(async () => {
      log.push('answer')
      await reply
      log.push('stored')
    }, held ? { what: 'PA-D4, B', body: {} } : undefined),
  )
  return { host, signOut: () => act(async () => void session.signOut()), undo: () => act(() => void hold.undo()) }
}

it('sends what waits, and hears its reply, before the session ends', async () => {
  const { host, signOut } = await mount(undefined)
  await signOut()
  expect(log).toEqual(['answer', 'stored', '/v1/auth/logout'])
  expect(host.querySelector('[data-testid="toast"]')!.textContent).toContain('Sent: PA-D4, B.')
})

it('an approval’s Send goes the same way, and never under the next person’s session', async () => {
  const { signOut } = await mount(undefined, false)
  await signOut()
  await act(async () => void vi.advanceTimersByTime(15_000))
  expect(log).toEqual(['answer', 'stored', '/v1/auth/logout'])
})

it('signs out after five seconds without a reply, and at once when nothing waits', async () => {
  const slow = await mount(new Promise(() => {}))
  await slow.signOut()
  expect(log).toEqual(['answer'])
  await act(async () => void vi.advanceTimersByTime(5_000))
  expect(log).toEqual(['answer', '/v1/auth/logout'])
  done()
  log = []
  const undone = await mount(undefined)
  undone.undo()
  await undone.signOut()
  expect(log).toEqual(['/v1/auth/logout'])
})
