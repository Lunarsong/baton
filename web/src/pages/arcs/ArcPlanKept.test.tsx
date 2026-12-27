// @vitest-environment jsdom
// A project's page when a read of its tickets fails (BAT-293): they come in
// one list, so a failed one brings none. The plan read before stays, under a
// notice with Try again, until a read succeeds; a read that says the project
// is not this person's to see keeps none, in any part of the page, and with
// nothing read before the failure stands alone, with Try again.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { clearCache, invalidate } from '../../api/useApi'
import { ToastProvider } from '../../ui/Toast'
import { itemsKey } from '../ticket/ItemsBlock'
import { ArcPlan, ArcReadAgain, useArcChildren, useArcItems, type ArcProps } from './ArcPage'

const tickets = vi.fn()
const oneStep = () => Promise.resolve({ items: [{ id: 'i_1', text: 'The total counts the discount', state: 'open', position: 1, version: 1 }] })
const steps = vi.fn(oneStep)
const never = () => new Promise(() => {})
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: (f: () => Promise<unknown>) => f(),
  api: {
    GET: (path: string) => {
      if (path === '/v1/workspaces/{ws}/tickets') return tickets()
      if (path === '/v1/tickets/{key}/items') return steps()
      return never()
    },
  },
}))
vi.mock('../../session', async (orig) => ({
  ...((await orig()) as object),
  useSession: () => ({ me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }),
}))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const list = (...titles: string[]) => () => Promise.resolve({ tickets: titles.map((title, i) => ({ key: `PA-${31 + i}`, title, type: 'task', state: 'ready', category: 'ready', item: 'i_1', child: { created_at: 5 } })) })
const refused = (status: number, code: string) => () =>
  Promise.reject(new ApiError({ type: '', title: '', status, code, detail: 'Baton is slow because this computer is busy.', fix: 'Try again.', retryable: status >= 500 } as ConstructorParameters<typeof ApiError>[0]))
const KEPT = 'The plan and its tickets could not be read again. The page shows what was read before.'

let close = () => {}
beforeEach(() => (clearCache(), void steps.mockImplementation(oneStep)))
afterEach(() => close())
async function show(also?: ReactNode): Promise<HTMLElement> {
  const at = document.body.appendChild(document.createElement('div'))
  const root = createRoot(at)
  close = () => (act(() => root.unmount()), at.remove())
  const p = { t: { key: 'PA-30', type: 'arc', state: 'building', category: 'active' }, ws: 'PA', me: 'lead', roles: [], now: 9, stateLabel: (st: string) => st, phase: 'building' } as unknown as ArcProps
  await act(async () => root.render(<ToastProvider><MemoryRouter><ArcReadAgain t={p.t} ws="PA" /><ArcPlan {...p} />{also}</MemoryRouter></ToastProvider>))
  return at
}
const readAgain = () => act(async () => invalidate('arc.children:PA-30'))

it('keeps the tickets read before under a notice while a read again fails, and Try again reads them', async () => {
  tickets.mockImplementation(list('Count the discount'))
  const at = await show()
  expect(at.textContent).toContain('Count the discount')
  expect(at.textContent).not.toContain(KEPT)
  tickets.mockImplementation(refused(503, 'busy'))
  await readAgain()
  expect(at.textContent).toContain('Count the discount')
  expect(at.textContent).toContain(KEPT)
  tickets.mockImplementation(list('Count the discount', 'Round the total'))
  await act(async () => [...at.querySelectorAll('button')].find((b) => b.textContent === 'Try again')!.click())
  expect(at.textContent).toContain('Round the total')
  expect(at.textContent).not.toContain(KEPT)
})

it.each([[401, 'unauthenticated'], [403, 'forbidden'], [404, 'not_found']])('keeps none of them when the read again answers %d', async (status, code) => {
  tickets.mockImplementation(list('Count the discount'))
  const at = await show()
  tickets.mockImplementation(refused(status, code))
  await readAgain()
  expect(at.textContent).not.toContain('Count the discount')
  expect(at.textContent).not.toContain(KEPT)
})

it('shows the failure alone when nothing was read before, and Try again reads the plan', async () => {
  tickets.mockImplementation(refused(503, 'busy'))
  const at = await show()
  expect(at.textContent).toContain('Baton is slow because this computer is busy.')
  expect(at.textContent).not.toContain(KEPT)
  tickets.mockImplementation(list('Count the discount'))
  await act(async () => [...at.querySelectorAll('button')].find((b) => b.textContent === 'Try again')!.click())
  expect(at.textContent).toContain('Count the discount')
  expect(at.textContent).not.toContain('could not be read')
})

// Every part of the page reads the tickets and the steps through these two, so what one drops, all do.
it.each([[401, 'unauthenticated', 0], [403, 'forbidden', 0], [404, 'not_found', 0], [503, 'busy', 1]])('a read again answering %d leaves every part of the page the same tickets and steps', async (status, code, kept) => {
  tickets.mockImplementation(list('Count the discount'))
  const seen: number[][] = []
  const Part = () => {
    seen.push([useArcChildren('PA', 'PA-30').data?.length ?? 0, useArcItems('PA-30').data?.items?.length ?? 0])
    return null
  }
  await show(<Part />)
  expect(seen.at(-1)).toEqual([1, 1])
  tickets.mockImplementation(refused(status, code))
  steps.mockImplementation(refused(status, code))
  await act(async () => (invalidate('arc.children:PA-30'), invalidate(itemsKey('PA-30'))))
  expect(seen.at(-1)).toEqual([kept, kept])
})
