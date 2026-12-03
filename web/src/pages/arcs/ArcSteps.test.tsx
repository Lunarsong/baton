// @vitest-environment jsdom
// R465's line under a project's or an effort's title: useArcSteps reads the
// plan's items under the key ArcPlan reads them by, so the page reads them
// once, and gives the live steps as numbers; a ticket that is no arc reads
// nothing and gets none.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { clearCache } from '../../api/useApi'
import { useArcItems, useArcSteps } from './ArcPage'

const items = [
  { id: 'i1', state: 'done', position: 1, text: 'One' },
  { id: 'i2', state: 'open', position: 2, text: 'Two' },
  { id: 'i3', state: 'dropped', position: 3, text: 'Three' },
]
const get = vi.fn(async (path: string, ..._a: unknown[]) => ({ data: path.endsWith('/config') ? { config: { arc_type: 'project' } } : { items } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (p: string, ...a: unknown[]) => get(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
  get.mockClear()
  clearCache()
})

async function run(t: { key: string; type: string }) {
  const seen: (ReturnType<typeof useArcSteps>)[] = []
  function Probe() {
    seen.push(useArcSteps('PA', t))
    // ArcPlan's own read of the same items, beside it on the page.
    useArcItems(t.type === 'project' ? t.key : undefined)
    return null
  }
  const host = document.createElement('div')
  const root = createRoot(host)
  unmount = () => act(() => root.unmount())
  await act(async () => root.render(<Probe />))
  await act(async () => {})
  return seen.at(-1)
}

const itemReads = () => get.mock.calls.filter(([p]) => p === '/v1/tickets/{key}/items').length

it('gives a project its live steps as numbers, from one read of its items', async () => {
  expect(await run({ key: 'PA-1', type: 'project' })).toEqual({ done: 1, total: 2 })
  expect(itemReads()).toBe(1)
})

it('gives a ticket that is no project none, and reads no items for it', async () => {
  expect(await run({ key: 'PA-2', type: 'task' })).toBeUndefined()
  expect(itemReads()).toBe(0)
})
