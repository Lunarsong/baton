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
    return reads++ === 0 ? Promise.resolve({ events: [], next_after: 3, next_mark: 'aaaaaaaa', has_more: false }) : new Promise(() => {})
  }) as never)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<History />))
  await vi.waitFor(() => expect(vi.mocked(call)).toHaveBeenCalledTimes(2))

  const query = (i: number) => (vi.mocked(api.GET).mock.calls[i] as unknown as [string, { params: { query: Record<string, unknown> } }])[1].params.query
  const [history, feed] = vi.mocked(call).mock.calls
  expect(query(0)).toMatchObject({ order: 'newest', wait: 0 })
  expect(history[1]).toEqual({ feed: false })
  // The feed reads from where the page started, a long-poll at once, the
  // history's read having just answered (BAT-160): a busy answer is the
  // feed's to wait out, never call()'s to send again. The mark the history's
  // read gave is another event's, so none goes.
  expect(query(1)).toMatchObject({ after: 5, mark: undefined, wait: 25 })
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
    if (!opts.feed) return Promise.resolve({ epoch: 'e1', events: restored ? [at(1)] : [at(9), at(1)], next_after: restored ? 3 : 9, has_more: false })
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

it.each([
  ['before', 12, [1, 109, 111]],
  ['after', 13, [1, 109, 111, 113]],
])('whose place was passed again since the server went back to a backup, shows the history it has now, each line once, with what came while it was read (its read %s that) (BAT-285)', async (_when, head, answered) => {
  // Each event's time tells the one the backup lost from the one that has its number now.
  const at = (time: number) => ({ seq: time % 100, at: time, type: 'ticket.updated', object_type: 'ticket', object: 'PA-1' })
  const sent: string[] = []
  let histories = 0
  let answer = (_: unknown) => {}
  vi.mocked(api.GET).mockClear()
  vi.mocked(call).mockImplementation(((fn: () => unknown, opts: { feed: boolean }) => {
    fn()
    const { after, mark } = (vi.mocked(api.GET).mock.lastCall as unknown as [string, { params: { query: { after: number; mark?: string } } }])[1].params.query
    if (!opts.feed) return histories++ === 0 ? Promise.resolve({ epoch: 'e1', events: [at(9), at(1)], next_after: 9, next_mark: 'aaaaaaaa', has_more: false }) : new Promise((r) => (answer = r))
    sent.push(`${after}-${mark}`)
    if (after === 9) return Promise.resolve({ epoch: 'restarted-1', events: [], next_after: 12, next_mark: 'bbbbbbbb', head_seq: 12, has_more: false, restarted: true })
    return after === 12 ? Promise.resolve({ epoch: 'e1', events: [at(113)], next_after: 13, next_mark: 'cccccccc', head_seq: 13, has_more: false }) : new Promise(() => {})
  }) as never)
  const told = vi.fn()
  function Shown() {
    return <p>{useHistory('PA', 'PA-1', 9, () => {}, told).events.map((e) => e.at).join()}</p>
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<Shown />))
  await vi.waitFor(() => expect(sent).toEqual(['9-aaaaaaaa', '12-bbbbbbbb', '13-cccccccc']))
  await act(async () => answer({ epoch: 'e1', events: [...answered].reverse().map(at), next_after: head, next_mark: 'dddddddd', has_more: false }))
  expect(host.querySelector('p')!.textContent).toBe('1,109,111,113')
  expect(histories).toBe(2)
  expect(told).toHaveBeenCalledTimes(1)
  act(() => root.unmount())
  host.remove()
})

/** A server with n events of one ticket, two to a page, and what the history asked of it. */
function longHistory(n: number) {
  const asked: { order?: string; before?: number; types?: string[] }[] = []
  vi.mocked(api.GET).mockClear()
  vi.mocked(call).mockImplementation(((fn: () => unknown, opts: { feed: boolean }) => {
    fn()
    if (opts.feed) return new Promise(() => {})
    const { order, before, types } = (vi.mocked(api.GET).mock.lastCall as unknown as [string, { params: { query: (typeof asked)[number] } }])[1].params.query
    asked.push({ order, before, types })
    const last = Math.min(n, (before ?? n + 1) - 1)
    const events = [last, last - 1].filter((x) => x > 0).map((seq) => ({ seq, at: seq, type: 'ticket.updated', object_type: 'ticket', object: 'PA-1' }))
    const more = last > 2
    return Promise.resolve({ epoch: 'e1', events, next_after: n, next_mark: 'aaaaaaaa', head_seq: n, has_more: more, next_before: more ? last - 1 : undefined })
  }) as never)
  return asked
}

it('reads a long history from its end, says that it goes further back, and reads on from there when asked (BAT-82)', async () => {
  const asked = longHistory(26)
  let h: ReturnType<typeof useHistory>
  function Shown() {
    h = useHistory('PA', 'PA-1', 26, () => {})
    return null
  }
  const host = document.createElement('div')
  const root = createRoot(host)
  await act(async () => root.render(<Shown />))
  await vi.waitFor(() => expect(h.events.map((e) => e.seq)).toEqual(Array.from({ length: 20 }, (_, i) => i + 7)))
  expect(asked.map((a) => a.before)).toEqual([undefined, 25, 23, 21, 19, 17, 15, 13, 11, 9])
  expect(h!.earlier).toBeDefined()
  await act(async () => {
    h.earlier!()
    h.earlier!() // a second press while it reads asks for nothing more
  })
  await vi.waitFor(() => expect(h.events.map((e) => e.seq)).toEqual(Array.from({ length: 26 }, (_, i) => i + 1)))
  expect(asked.slice(10).map((a) => a.before)).toEqual([7, 5, 3])
  expect(h!.earlier).toBeUndefined()
  act(() => root.unmount())
})

it('waits until it is known whether the ticket is a project, and then reads the history once (BAT-82)', async () => {
  const asked = longHistory(2)
  function Shown({ project }: { project: boolean | null }) {
    useHistory('PA', 'PA-1', 2, () => {}, undefined, project)
    return null
  }
  const root = createRoot(document.createElement('div'))
  await act(async () => root.render(<Shown project={null} />))
  expect(asked).toEqual([])
  await act(async () => root.render(<Shown project />))
  await vi.waitFor(() => expect(asked).toHaveLength(1))
  expect(asked[0]!.types![0]).toContain('focus.changed')
  act(() => root.unmount())
})
