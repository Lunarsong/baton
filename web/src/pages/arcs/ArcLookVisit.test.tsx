// @vitest-environment jsdom
// A second visit to an arc's page in the same session (R410): the arc's
// read stays in the cache, trusted for TRUST_FEED, so the visit reads the
// arc once more and takes its look from that read: what changed since the
// first visit's look, and the marker moved to the new read's read_seq. A
// first visit reads once; each look reads the arc again after it.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { clearCache, TRUST_FEED } from '../../api/useApi'
import { useTicket } from '../../api/queries'
import { useArcLook, useShownSince } from './data'

type R = { since_seen?: { count: number; keys: string[]; since_seq: number }; read_seq: number }
let server: R = { read_seq: 40 }
const get = vi.fn(async (_path: string, ..._a: unknown[]) => ({ data: { ticket: { key: 'PA-5', type: 'arc' }, ...server } }))
const post = vi.fn(async (_path: string, ..._a: unknown[]) => ({ data: { scope: 'ticket', moved: true } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (p: string, ...a: unknown[]) => get(p, ...a), POST: (p: string, ...a: unknown[]) => post(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
afterEach(() => {
  vi.useRealTimers()
  clearCache()
  get.mockClear()
  post.mockClear()
})

/** The Ticket page's part: page is the route's key; only PA-5 is an arc. */
function Page({ page }: { page: string }) {
  const t = useTicket('PA-5', TRUST_FEED)
  const from = useShownSince(page)
  const arc = page === 'PA-5'
  const since = useArcLook(arc ? 'PA' : undefined, arc ? 'PA-5' : undefined, arc ? t : undefined, from)
  return <span data-testid="since">{since ? `${since.count}: ${(since.keys ?? []).join(' ')}` : 'none'}</span>
}

const settle = () => act(async () => new Promise((r) => setTimeout(r, 20)))
const seqs = () => post.mock.calls.map((c) => (c[1] as { body: { seq: number } }).body.seq)
const visit = async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<Page page="PA-5" />))
  await settle()
  const text = host.textContent
  act(() => root.unmount())
  host.remove()
  return text
}

it('a second in-app visit counts what changed since the first visit, and moves the marker past it', async () => {
  // Visit 1: no marker yet. The look sets it to 40, and the page reads the arc again.
  server = { read_seq: 40 }
  expect(await visit()).toBe('none')
  expect(seqs()).toEqual([40])
  expect(get).toHaveBeenCalledTimes(2)
  // Away from the page, two children change; the server now counts them.
  server = { since_seen: { count: 2, keys: ['PA-8', 'PA-6'], since_seq: 40 }, read_seq: 50 }
  expect(await visit()).toBe('2: PA-8 PA-6')
  expect(seqs()).toEqual([40, 50])
  // The cached read was shown; the visit read once more, and once after its look.
  expect(get).toHaveBeenCalledTimes(4)
})

it('a visit after the cached read is no longer trusted reads the arc once, and once after its look', async () => {
  vi.useFakeTimers({ toFake: ['Date'] })
  server = { read_seq: 40 }
  expect(await visit()).toBe('none')
  expect(get).toHaveBeenCalledTimes(2)
  // Past TRUST_FEED the page's own read fetches the arc again: the look waits for it rather than reading it twice.
  vi.setSystemTime(Date.now() + TRUST_FEED + 1000)
  server = { since_seen: { count: 1, keys: ['PA-6'], since_seq: 40 }, read_seq: 47 }
  expect(await visit()).toBe('1: PA-6')
  expect(seqs()).toEqual([40, 47])
  expect(get).toHaveBeenCalledTimes(4)
})

it('a page that goes to another ticket and back to the arc takes a new look', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  server = { read_seq: 40 }
  await act(async () => root.render(<Page page="PA-5" />))
  await settle()
  expect(seqs()).toEqual([40])
  await act(async () => root.render(<Page page="PA-6" />))
  await settle()
  server = { since_seen: { count: 1, keys: ['PA-6'], since_seq: 40 }, read_seq: 47 }
  await act(async () => root.render(<Page page="PA-5" />))
  await settle()
  expect(host.textContent).toBe('1: PA-6')
  expect(seqs()).toEqual([40, 47])
  act(() => root.unmount())
  host.remove()
})
