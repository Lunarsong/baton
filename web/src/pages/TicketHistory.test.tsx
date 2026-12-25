// @vitest-environment jsdom
// A ticket's history (useHistory): its own catch-up reads are retried quietly
// when busy; its live feed's reads pass feed, so call() leaves a busy read to
// the feed's own back-off, the feed's catch-up reads with a wait of 0 too.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { expect, it, vi } from 'vitest'
import { api, call } from '../api/client'
import { pastItsHead } from '../lib/feedClock.test-util'
import { useHistory } from './Ticket'

vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: vi.fn(), api: { GET: vi.fn() } }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

function History() {
  useHistory('PA', 'PA-1', 5, () => {})
  return null
}

it("passes feed on the live feed's reads, and not on the history's own", async () => {
  // Every read is sent: the history's first answers at once, the feed's waits.
  vi.mocked(api.GET).mockReturnValue(new Promise(() => {}) as never)
  let reads = 0
  vi.mocked(call).mockImplementation(((fn: () => unknown) => {
    fn()
    return reads++ === 0 ? Promise.resolve({ events: [], next_after: 3, has_more: false }) : new Promise(() => {})
  }) as never)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<History />))
  await vi.waitFor(() => expect(vi.mocked(call)).toHaveBeenCalledTimes(2))

  const query = (i: number) => (vi.mocked(api.GET).mock.calls[i] as unknown as [string, { params: { query: Record<string, unknown> } }])[1].params.query
  const [history, feed] = vi.mocked(call).mock.calls
  expect(query(0)).toMatchObject({ after: 0, wait: 0 })
  expect(history[1]).toEqual({ feed: false })
  // The feed reads from where the page started, a long-poll at once, the
  // history's read having just answered (BAT-160): a busy answer is the
  // feed's to wait out, never call()'s to send again.
  expect(query(1)).toMatchObject({ after: 5, wait: 25 })
  expect(feed[1]).toEqual({ feed: true })
  act(() => root.unmount())
  host.remove()
})

it('after a restore to before its cursor, reads the history again and tells its page (BAT-284)', async () => {
  const at = (seq: number) => ({ seq, at: seq, type: 'ticket.updated', object_type: 'ticket', object: 'PA-1' })
  let restored = false
  vi.mocked(api.GET).mockClear()
  vi.mocked(call).mockImplementation(((fn: () => unknown, opts: { feed: boolean }) => {
    fn()
    const { after, wait } = (vi.mocked(api.GET).mock.lastCall as unknown as [string, { params: { query: { after: number; wait: number } } }])[1].params.query
    if (!opts.feed) return Promise.resolve({ epoch: 'e1', events: restored ? [at(1)] : [at(1), at(9)], next_after: restored ? 3 : 9, has_more: false })
    if (after > 3) {
      restored = true
      return Promise.reject(pastItsHead())
    }
    return wait ? new Promise(() => {}) : Promise.resolve({ epoch: 'e1', events: [at(1)], next_after: 3, head_seq: 3, has_more: false })
  }) as never)
  const told = vi.fn()
  function Shown() {
    const { events, status } = useHistory('PA', 'PA-1', 9, () => {}, told)
    return <p data-state={status.state}>{events.map((e) => e.seq).join()}</p>
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<Shown />))
  const p = host.querySelector('p')!
  await vi.waitFor(() => expect(p.dataset.state).toBe('reconnecting'))
  expect(p.textContent).toBe('1,9')
  // Ends the feed's back-off, as the browser back online does.
  await act(async () => void window.dispatchEvent(new Event('online')))
  await vi.waitFor(() => expect(p.textContent).toBe('1'))
  expect(p.dataset.state).toBe('live')
  expect(told).toHaveBeenCalledTimes(1)
  act(() => root.unmount())
  host.remove()
})
