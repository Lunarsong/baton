// @vitest-environment jsdom
// The clock banner's own reads of the events: after a restore from an older
// backup they start again from the first, so the banner names what the server
// holds now (BAT-285).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { ClockBanner } from './ClockBanner'

vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: (fn: () => unknown) => fn(), api: { GET: vi.fn() } }
})
const me = { memberships: [{ workspace: 'PA', access: 'admin' }] }
vi.mock('../session', () => ({ useSession: () => ({ me, isAdmin: (ws?: string) => ws === 'PA' }) }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

it('reads the jumps again from the start when its place is not in the server’s history', async () => {
  vi.useFakeTimers()
  const jump = (seq: number, jump_ms: number) => ({ workspace: 'PA', seq, at: Date.now() - 1000 * (100 - seq), data: { jump_ms } })
  const asked: string[] = []
  let restored = false
  vi.mocked(api.GET).mockImplementation(((_: string, o: { params: { query: { after: string } } }) => {
    const { after } = o.params.query
    asked.push(after)
    if (!restored) return Promise.resolve({ events: after === 'PA:0' ? [jump(40, 40_000)] : [], next_after: 'PA:50-aaaaaaaa', has_more: false })
    if (after === 'PA:50-aaaaaaaa') return Promise.resolve({ events: [], next_after: 'PA:30-bbbbbbbb', has_more: false, restarted: ['PA'] })
    return Promise.resolve({ events: after === 'PA:0' ? [jump(20, 20_000)] : [], next_after: 'PA:30-bbbbbbbb', has_more: false })
  }) as never)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<ClockBanner />))
  expect(host.textContent).toContain('jumped 40 s')

  restored = true
  await act(async () => vi.advanceTimersByTimeAsync(10 * 60_000))
  expect(host.textContent).toContain('jumped 20 s')
  await act(async () => vi.advanceTimersByTimeAsync(10 * 60_000))
  expect(asked).toEqual(['PA:0', 'PA:50-aaaaaaaa', 'PA:0', 'PA:30-bbbbbbbb'])
  act(() => root.unmount())
  host.remove()
  vi.useRealTimers()
})
