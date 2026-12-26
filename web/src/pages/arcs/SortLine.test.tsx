// @vitest-environment jsdom
// The project's ask to its planner as the page reads and sends it (BAT-182):
// which of the project's questions it is, what it reads and when, and what a
// press does when someone else pressed first. Its words are
// lib/sortSteps.test.ts's; the whole way is e2e 305's.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { clearCache } from '../../api/useApi'
import type { ArcChild, PlanGroup } from '../../lib/arcPage'
import { askText } from '../../lib/sortSteps'
import { SortLine } from './SortLine'

const now = 1_800_000_000_000
const step = 'i_01JA6Z3E4M7Q8R2S5T6V7W8X01'
const row = (id: string, state: string, more = {}) => ({ id, type: 'question', state, sort_steps: true, addressee: 'plan-1', created_at: now - 600_000, ...more })
const net = vi.hoisted(() => ({ pages: [] as unknown[][], human: false, live: true, get: vi.fn(), post: vi.fn() }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (p: string, o: unknown) => net.get(p, o), POST: (p: string, o: unknown) => net.post(p, o) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const body = askText({ ws: 'PA', arc: 'PA-1', tickets: ['PA-5'], steps: [{ id: step, n: 1, text: 'One' }], tag: 't' })
beforeEach(() => {
  Object.assign(net, { pages: [[]], human: false, live: true })
  net.post.mockReset().mockResolvedValue({ data: {} })
  net.get.mockReset().mockImplementation(async (p: string, o: { params: { path: { id?: string }; query?: { cursor?: string; sort_steps?: boolean } } }) => {
    if (p.endsWith('/snapshot')) return { data: { claim: { last: { actor: 'plan-1', human: net.human, taken_at: 1 } } } }
    if (p.endsWith('/members/{handle}')) return { data: { member: { handle: 'plan-1', kind: 'agent', live_connection: net.live } } }
    if (p.endsWith('/entries')) {
      const n = Number(o.params.query?.cursor ?? 0)
      return { data: { entries: (net.pages[n] as { sort_steps?: boolean }[]).filter((r) => r.sort_steps || !o.params.query?.sort_steps), next_cursor: n + 1 < net.pages.length ? String(n + 1) : undefined } }
    }
    const id = o.params.path.id
    return { data: { entry: id === 'e_answer' ? { id, body: 'It fits none.', fields: {}, created: { at: now - 60_000, by: { handle: 'plan-1' } } } : { id, body, fields: { addressee: 'plan-1' }, created: { at: now - 600_000, by: { handle: 'lead' } } } } }
  })
})
let done: (() => void) | undefined
afterEach(() => {
  done?.()
  clearCache()
})

async function draw(none = ['PA-5']) {
  const host = document.createElement('div')
  const root = createRoot(host)
  done = () => act(() => root.unmount())
  const kids = ['PA-5', 'PA-6'].map((key): ArcChild => ({ key, title: key, state: 'backlog', category: 'backlog', fromItem: none.includes(key) ? undefined : step }))
  const groups = [{ item: { id: step, state: 'open', position: 1, text: 'One' } }] as unknown as Pick<PlanGroup, 'item'>[]
  await act(async () => root.render(<MemoryRouter><SortLine ws="PA" arc="PA-1" children={kids} groups={groups} none={kids.filter((k) => none.includes(k.key))} now={now} /></MemoryRouter>))
  for (let i = 0; i < 5; i++) await act(async () => {})
  return host
}
const reads = (end: string) => net.get.mock.calls.filter(([p]) => String(p).endsWith(end)).length

it('takes the open ask over an answered one, and passes over other questions and an ask withdrawn or closed', async () => {
  net.pages = [[row('e_other', 'open', { sort_steps: undefined }), row('e_gone', 'withdrawn'), row('e_shut', 'closed'), row('e_was', 'answered', { why: { by: 'e_answer', at: now } })]]
  const host = await draw()
  expect(host.querySelector('[data-testid="arc-sort-said"]')?.textContent).toBe('PA-5 is on no step. plan-1 answered 1 minute ago: “It fits none.”')
  // Read out as the answer comes, and never again as its time moves on.
  expect(host.querySelector('[role="status"]')?.textContent).toBe('PA-5 is on no step.')
  done?.()
  clearCache()
  net.pages = [[row('e_was', 'answered', { why: { by: 'e_answer', at: now } }), row('e_open', 'open')]]
  const asked = await draw()
  expect(asked.textContent).toBe('plan-1 was asked to put PA-5 on a step, 10 minutes ago.')
  expect(asked.querySelector('[role="status"]')?.textContent).toBe('')
})

it('reads on until it finds the ask, and no page after it', async () => {
  net.pages = [[row('e_other', 'open', { sort_steps: undefined })], [row('e_open', 'open')], [row('e_old', 'open')]]
  expect((await draw()).textContent).toContain('plan-1 was asked')
  expect(reads('/entries')).toBe(2)
})

it('reads the planner’s connection only while the ask is offered, and never a person’s', async () => {
  net.pages = [[row('e_open', 'open')]]
  await draw()
  expect(reads('/members/{handle}')).toBe(0)
  done?.()
  clearCache()
  net.pages = [[]]
  expect((await draw()).querySelector('button')?.textContent).toBe('Ask plan-1 to sort it')
  expect(reads('/members/{handle}')).toBe(1)
  done?.()
  clearCache()
  net.live = false
  expect((await draw()).querySelector('button')).toBeNull()
  done?.()
  clearCache()
  net.human = true
  const host = await draw()
  expect(host.querySelector('button')).toBeNull()
  expect(host.textContent).toBe('1 ticket is on no step. Put it on its step from the ticket’s own page.')
  expect(reads('/members/{handle}')).toBe(2)
})

it('shows the ask that stands when someone else pressed first, and any other refusal as it is', async () => {
  const host = await draw()
  const press = async () => {
    await act(async () => host.querySelector('button')!.click())
    for (let i = 0; i < 5; i++) await act(async () => {})
  }
  const refused = (code: string, status: number) => new ApiError({ code, status, detail: 'Refused.', title: 'Refused', type: code, retryable: false } as unknown as ConstructorParameters<typeof ApiError>[0])
  net.post.mockRejectedValueOnce(refused('not_member', 422))
  await press()
  expect(host.querySelector('[role="alert"]')?.textContent).toContain('Refused.')
  net.post.mockRejectedValueOnce(refused('already_asked', 409))
  net.pages = [[row('e_theirs', 'open')]]
  await press()
  expect(host.querySelector('[role="alert"]')).toBeNull()
  expect(host.textContent).toBe('plan-1 was asked to put PA-5 on a step, 10 minutes ago.')
  expect(net.post.mock.calls[1]![1]).toMatchObject({ params: { path: { key: 'PA-1' } }, body: { type: 'question', fields: { addressee: 'plan-1', sort_steps: true } } })
})
