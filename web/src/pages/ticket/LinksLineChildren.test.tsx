// @vitest-environment jsdom
// The links line's "189 children" menu lists every one of them, each by its
// whole title, however many pages they fill, and says so when they could not
// be read (BAT-293).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { ToastProvider } from '../../ui/Toast'
import { LinksLine } from './LinksLine'

const page = vi.fn()
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: (f: () => Promise<unknown>) => f(),
  api: { GET: (_: string, o: { params: { query: Record<string, unknown> } }) => page(o.params.query) },
}))
vi.mock('../../session', async (orig) => ({ ...((await orig()) as object), useSession: () => ({ me: { person: { handle: 'lead', kind: 'human' } } }) }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let close = () => {}
afterEach(() => close())
async function menu(): Promise<string[]> {
  const at = document.body.appendChild(document.createElement('div'))
  const root = createRoot(at)
  close = () => (act(() => root.unmount()), at.remove())
  await act(async () => root.render(<ToastProvider><MemoryRouter><LinksLine ticket="PA-30" version={1} links={{ children: 3 } as never} canWrite={false} onAdd={() => {}} onChanged={() => {}} /></MemoryRouter></ToastProvider>))
  const button = [...at.querySelectorAll('button')].find((b) => b.textContent === '3 children')!
  await act(async () => button.focus())
  await act(async () => button.click())
  const rows = [...at.querySelectorAll('li')].map((li) => li.textContent ?? '')
  return rows.length ? rows : [at.textContent ?? '']
}
const row = (n: number) => ({ key: `PA-${30 + n}`, title: `Part ${n}` })

it('lists every child, page after page', async () => {
  page.mockImplementation(async (q: { cursor?: string }) => (q.cursor ? { tickets: [row(3)] } : { tickets: [row(1), row(2)], next_cursor: 'more' }))
  expect(await menu()).toEqual(['PA-31 Part 1', 'PA-32 Part 2', 'PA-33 Part 3'])
  expect(page.mock.calls.map(([q]) => q)).toEqual([undefined, 'more'].map((cursor) => ({ parent: 'PA-30', with: 'child', limit: 200, cursor })))
})

it('says when they could not be read', async () => {
  page.mockImplementation(async (q: { cursor?: string }) => (q.cursor ? Promise.reject(new Error('busy')) : { tickets: [row(1), row(2)], next_cursor: 'more' }))
  expect((await menu()).join()).toContain('The children could not be read.')
})
