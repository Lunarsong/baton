// @vitest-environment jsdom
// What changed since you looked (R410). Opening an arc's page is the
// person's look: read_marker.set, scope ticket, to the first read's read_seq,
// once, while the page keeps that read's changes for the visit (the next
// read counts from the new marker). An agent's read has no read_seq, so
// nothing is set. On the Arcs page's Now and Next rows the hint is "N changed
// since you looked", whose tap lists the keys and their states; else "Changed
// <time> ago"; else Quiet, so a row says at most one. Other rows keep Quiet.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { clearCache } from '../../api/useApi'
import type { ArcInfo, ArcLook } from '../../lib/arcs'
import { ArcTags } from '../Arcs'
import { useArcLook } from './data'

const get = vi.fn(async (_path: string, ..._a: unknown[]) => ({ data: { tickets: [{ key: 'PA-6', state: 'done' }, { key: 'PA-8', state: 'in-progress' }, { key: 'PA-9', state: 'ready' }] } }))
const post = vi.fn(async (_path: string, ..._a: unknown[]) => ({ data: { scope: 'ticket', moved: true } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (p: string, ...a: unknown[]) => get(p, ...a), POST: (p: string, ...a: unknown[]) => post(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
  get.mockClear()
  post.mockClear()
  clearCache()
})

function mounted() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  const render = async (node: ReactNode) => {
    await act(async () => root.render(<MemoryRouter>{node}</MemoryRouter>))
  }
  return { host, render }
}
const q = (host: ParentNode, id: string) => host.querySelector<HTMLElement>(`[data-testid="${id}"]`)

function Look({ got }: { got: ArcLook | undefined }) {
  // Reads that arrived during the visit, which began at 1.
  const since = useArcLook('PA', 'PA-5', got && { data: got, at: 1, loading: false, reload: async () => {} }, 1)
  return <span data-testid="since">{since ? `${since.count}: ${(since.keys ?? []).join(' ')}` : 'none'}</span>
}

it('sets the person’s marker on the arc once, to the first read’s read_seq, and keeps that read’s changes for the visit', async () => {
  const { host, render } = mounted()
  await render(<Look got={undefined} />)
  expect(post).not.toHaveBeenCalled()
  await render(<Look got={{ since_seen: { count: 3, keys: ['PA-9', 'PA-8', 'PA-6'], since_seq: 30, since_at: 1 }, read_seq: 42 }} />)
  expect(post).toHaveBeenCalledTimes(1)
  expect(post.mock.calls[0]![0]).toBe('/v1/read-markers')
  expect(post.mock.calls[0]![1]).toEqual({ body: { scope: 'ticket', workspace: 'PA', ticket: 'PA-5', seq: 42 } })
  expect(q(host, 'since')?.textContent).toBe('3: PA-9 PA-8 PA-6')
  // The arc read again after the look counts from the new marker: the visit keeps the first read's.
  await render(<Look got={{ since_seen: { count: 0, keys: [], since_seq: 42, since_at: 1 }, read_seq: 44 }} />)
  expect(post).toHaveBeenCalledTimes(1)
  expect(q(host, 'since')?.textContent).toBe('3: PA-9 PA-8 PA-6')
})

it('sets no marker for an agent’s read, which has no read_seq, and shows no changes before a first look', async () => {
  const { host, render } = mounted()
  await render(<Look got={{}} />)
  expect(post).not.toHaveBeenCalled()
  expect(q(host, 'since')?.textContent).toBe('none')
})

const NOW = Date.parse('2026-11-15T12:00:00')
const H = 3_600_000
const arc = (extra: Partial<ArcInfo>, rollup: Partial<NonNullable<ArcInfo['rollup']>> = {}): ArcInfo => ({
  key: 'PA-5',
  title: 'Checkout that takes gift cards',
  state: 'building',
  category: 'active',
  changedAt: NOW - 5 * H,
  rollup: { hill: 'uphill', states: { active: 2, done: 1 }, blocked: [{ key: 'PA-8', owed_by: 'lead' }], ...rollup },
  ...extra,
})
const labels = { building: 'Building' }

it('says what changed since the viewer looked, in place of Quiet, and a tap lists the keys and their states', async () => {
  const { host, render } = mounted()
  await render(<ArcTags a={arc({ since: { count: 3, keys: ['PA-6', 'PA-8', 'PA-9'], since_seq: 30, since_at: 1 } }, { quiet: true, last_at: NOW - 50 * H })} labels={labels} now={NOW} tip me="lead" ws="PA" />)
  expect(q(host, 'arc-since')?.textContent).toBe('3 changed since you looked')
  expect(q(host, 'arc-recent')).toBeNull()
  expect(q(host, 'arc-quiet')).toBeNull()
  await act(async () => void q(host, 'arc-since')!.dispatchEvent(new MouseEvent('click', { bubbles: true })))
  expect(get).toHaveBeenCalledWith('/v1/workspaces/{ws}/tickets', { params: { path: { ws: 'PA' }, query: { parent: 'PA-5', limit: 200, cursor: undefined } } })
  expect(q(host, 'arc-since-tip')?.textContent).toBe('PA-6 done · PA-8 waits on you · PA-9 ready')
})

it('says when it changed within the day when nothing changed since the look, and Quiet when neither', async () => {
  const { host, render } = mounted()
  await render(<ArcTags a={arc({ since: { count: 0, keys: [], since_seq: 30, since_at: 1 } }, { last_at: NOW - 2 * H })} labels={labels} now={NOW} tip me="lead" ws="PA" />)
  expect(q(host, 'arc-recent')?.textContent).toBe('Changed 2 h ago')
  expect(q(host, 'arc-since')).toBeNull()
  await render(<ArcTags a={arc({}, { quiet: true, last_at: NOW - 50 * H })} labels={labels} now={NOW} tip me="lead" ws="PA" />)
  expect(q(host, 'arc-recent')).toBeNull()
  expect(q(host, 'arc-quiet')?.textContent).toMatch(/^ ?Quiet/)
  expect(get).not.toHaveBeenCalled()
})

it('counts Quiet’s days from the last change on the arc or its tickets, not the arc’s own', async () => {
  const { host, render } = mounted()
  await render(<ArcTags a={arc({ changedAt: NOW - 240 * H }, { quiet: true, last_at: NOW - 50 * H })} labels={labels} now={NOW} tip me="lead" />)
  expect(q(host, 'arc-quiet')?.textContent).toBe(' Quiet 2 days')
})

it('gives a row outside Now and Next (no ws) no hint: Quiet as before', async () => {
  const { host, render } = mounted()
  await render(<ArcTags a={arc({ since: { count: 2, keys: ['PA-6', 'PA-9'], since_seq: 30, since_at: 1 } }, { quiet: true })} labels={labels} now={NOW} tip me="lead" />)
  expect(q(host, 'arc-since')).toBeNull()
  expect(q(host, 'arc-quiet')).not.toBeNull()
})
