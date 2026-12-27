// @vitest-environment jsdom
// The Projects page when a read of its projects fails (BAT-293): it reads
// them all in one request, so a failed one brings no project's figures. What
// was read before stays under a notice with Try again, and goes once a read
// succeeds; a read that says the workspace is not this person's to see keeps
// none, and with nothing read before the failure stands alone.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import type { Snapshot } from '../api/useApi'
import { ToastProvider } from '../ui/Toast'
import { ArcsPage } from './Arcs'

let arcs: Snapshot<unknown>
const reload = vi.fn()
vi.mock('./arcs/data', async (orig) => ({
  ...((await orig()) as object),
  useArcs: () => ({ ...arcs, reload }),
  useFocus: () => ({ data: { version: 1, loose_at: 'last', now: [], next: [], paused: [] }, loading: false, reload }),
  useArcsFeed: () => ({ state: 'live' }),
  useArcsLevel: () => 'none',
  useAgentsNow: () => ({ loading: false }),
  useFocusProposals: () => ({ loading: false }),
}))
vi.mock('../session', async (orig) => ({
  ...((await orig()) as object),
  useSession: () => ({ me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }),
}))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let close = () => {}
beforeEach(() => vi.stubGlobal('fetch', () => new Promise(() => {})))
afterEach(() => {
  close()
  vi.unstubAllGlobals()
})

const DATA = { arcs: [{ key: 'PA-30', title: 'Checkout redesign', state: 'building', category: 'active', changedAt: 5, rollup: { states: { done: 3, ready: 2 }, last_at: 5 } }], labels: { building: 'Building' }, type: 'arc', asOf: 9 }
const failure = (status: number, code: string) => new ApiError({ type: '', title: '', status, code, detail: 'Baton is slow because this computer is busy.', fix: 'Try again.', retryable: status >= 500 } as ConstructorParameters<typeof ApiError>[0])
function show(a: Snapshot<unknown>): HTMLElement {
  arcs = a
  const at = document.body.appendChild(document.createElement('div'))
  const root = createRoot(at)
  close = () => (act(() => root.unmount()), at.remove())
  act(() => root.render(<ToastProvider><MemoryRouter initialEntries={['/w/PA/arcs']}><Routes><Route path="/w/:ws/arcs" element={<ArcsPage />} /></Routes></MemoryRouter></ToastProvider>))
  return at
}
const KEPT = 'The projects could not be read again. The page shows what was read before.'

it('keeps the projects read before under a notice while a read again fails', () => {
  const at = show({ data: DATA, error: failure(503, 'busy'), loading: false })
  expect(at.textContent).toContain('Checkout redesign')
  expect(at.textContent).toContain(KEPT)
  const again = [...at.querySelectorAll('button')].find((b) => b.textContent === 'Try again')!
  act(() => again.click())
  expect(reload).toHaveBeenCalled()
  close()
  const after = show({ data: DATA, loading: false })
  expect(after.textContent).toContain('Checkout redesign')
  expect(after.textContent).not.toContain(KEPT)
})

it.each([[401, 'unauthenticated'], [403, 'forbidden'], [404, 'not_found']])('keeps none of them when the read answers %d', (status, code) => {
  expect(show({ data: DATA, error: failure(status, code), loading: false }).textContent).not.toContain('Checkout redesign')
})

it('shows the failure alone when nothing was read before', () => {
  const text = show({ error: failure(503, 'busy'), loading: false }).textContent
  expect(text).toContain('could not be read.')
  expect(text).not.toContain(KEPT)
})
