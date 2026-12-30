// @vitest-environment jsdom
import { act, type ReactNode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { MemoryRouter, useLocation } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ReaderWorkspaces } from '../lib/keyRefs'
import { clearCache } from '../api/useApi'

const posts = vi.hoisted(() => [] as { body: { words: string; ws?: string }; signal: AbortSignal; answer: (a: unknown) => void; refuse: (e: unknown) => void }[])
vi.mock('../api/client', async (real) => ({
  ...(await real<typeof import('../api/client')>()),
  api: {
    POST: (_: string, o: { body: { words: string; ws?: string }; signal: AbortSignal }) =>
      new Promise((answer, refuse) => {
        posts.push({ ...o, answer, refuse })
        o.signal.addEventListener('abort', () => refuse(new DOMException('gone', 'AbortError')))
      }),
  },
  call: (send: () => unknown) => send(),
}))
vi.mock('../api/queries', () => ({
  useWorkspaces: () => ({ data: { workspaces: [{ key: 'PA', name: 'Project A', access: 'member' }, { key: 'PB', name: 'Project B', access: 'member' }, { key: 'PZ', name: 'An operator sees it', open_tickets: 1 }] } }),
  useConfig: () => ({ data: undefined }),
}))
vi.mock('../session', () => ({ useMe: () => ({ person: { handle: 'lead' } }) }))

const { SearchDialog } = await import('./SearchDialog')
await import('./SearchResults')

let root: Root
let place = ''
const Where = () => {
  const l = useLocation()
  place = l.pathname + l.hash
  return null
}
const closed = vi.fn()
const show = async (more?: ReactNode, ws = 'PA') => {
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () =>
    root.render(
      <MemoryRouter initialEntries={['/w/PA/board']}>
        <ReaderWorkspaces.Provider value={new Set(['PA', 'PB'])}>
          <Where />
          {more}
          <SearchDialog ws={ws} onClose={closed} onLeft={closed} opener={() => null} />
        </ReaderWorkspaces.Provider>
      </MemoryRouter>,
    ),
  )
}
const field = () => document.querySelector<HTMLInputElement>('[data-testid="search-field"]')!
const type = (v: string) =>
  act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(), v)
    field().dispatchEvent(new Event('input', { bubbles: true }))
  })
const press = (key: string, more: KeyboardEventInit = {}) => act(async () => void field().dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more })))
const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))
const rows = () => [...document.querySelectorAll('[data-testid="search-row"]')].map((r) => r.textContent)
const chosen = () => document.getElementById(field().getAttribute('aria-activedescendant') ?? '')?.dataset.key
const text = (id: string) => document.querySelector(`[data-testid="${id}"]`)?.textContent
const row = (key: string, more = {}) => ({ key, title: `Export of ${key}`, state: 'done', closed_as: 'done', updated_at: 1, in: 'title', ...more })
const answer = (n: number, a: object) => act(async () => posts[n].answer({ rows: [], ...a }))

beforeEach(() => {
  vi.useFakeTimers()
  posts.length = 0
  closed.mockClear()
  clearCache()
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.open = true
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.open = false
  }
  Element.prototype.scrollIntoView ??= () => {}
})
afterEach(async () => {
  await act(async () => root.unmount())
  document.body.replaceChildren()
  vi.useRealTimers()
})

it('asks from two letters, after a pause, and gives up the request a letter more makes stale', async () => {
  await show()
  await type('e')
  await pass(2000)
  expect(posts).toHaveLength(0)
  await type('ex')
  await pass(50)
  await type('exp')
  await pass(159)
  expect(posts).toHaveLength(0)
  await pass(1)
  expect(posts.map((p) => p.body)).toEqual([{ words: 'exp', ws: 'PA', limit: 20 }])
  await type('expo')
  expect(posts[0].signal.aborted).toBe(true)
})

it('keeps the rows it has until the new ones are there, and says the count once', async () => {
  await show()
  await type('export')
  await pass(200)
  await answer(0, { rows: [row('PA-1'), row('PA-2')] })
  expect([rows().length, chosen(), text('search-count')]).toEqual([2, 'PA-1', '2 tickets, a match in the title first, then the newest'])
  await type('exports')
  await pass(200)
  expect(rows()).toHaveLength(2)
  await answer(1, { rows: [row('PA-2')], next_cursor: 'x', filling: true })
  expect([rows().length, chosen(), text('search-count')]).toEqual([1, 'PA-2', 'The first ticket. One more word finds fewer'])
  expect(text('search-said')).toContain('still preparing its texts')
})

it('leads to a key typed whole at once, a decision’s too, and drops a ticket the server does not have', async () => {
  await show()
  await type('pa-d7')
  expect([rows(), chosen()]).toEqual([['Open PA-D7'], 'PA-D7'])
  await press('Enter')
  expect([place, closed.mock.calls.length, posts.length]).toEqual(['/d/PA-D7', 1, 0])
  await type('PA-9')
  expect(rows()).toEqual(['Open PA-9'])
  await pass(200)
  await answer(posts.length - 1, { rows: [row('PA-9', { in: 'key' }), row('PA-3')] })
  expect(rows()).toHaveLength(2)
  await type('PA-99')
  await pass(200)
  await answer(posts.length - 1, {})
  expect([rows(), text('search-said')]).toEqual([[], expect.stringContaining('No ticket in Project A has “PA-99” in it, open or closed.')])
})

it('Enter before the rows of these words are there waits for them; the arrows choose, and go round', async () => {
  await show()
  await type('export')
  await press('Enter')
  await pass(200)
  await answer(0, { rows: [row('PA-1', { in: 'entry', id: 'e_1', type: 'note', by: 'impl-1', text: 'the export' }), row('PA-2')] })
  expect(place).toBe('/t/PA-1#entry-e_1')
  await press('ArrowDown')
  expect(chosen()).toBe('PA-2')
  await press('ArrowDown')
  expect(chosen()).toBe('PA-1')
  await press('ArrowUp')
  await press('Enter')
  expect(place).toBe('/t/PA-2')
})

it('a row whose title has the words says what its ticket is for', async () => {
  await show()
  await type('export')
  await pass(200)
  await answer(0, { rows: [row('PA-1', { goal: 'Each export opens.' }), row('PA-2')] })
  expect(rows()).toEqual([expect.stringMatching(/Goal: Each export opens\.$/), expect.not.stringContaining('Goal')])
})

it('opens a row in a new tab with Mod+Enter and stays, and Escape closes with the words kept', async () => {
  const opened = vi.spyOn(window, 'open').mockReturnValue(null)
  const heard = vi.fn()
  document.addEventListener('keydown', heard)
  await show()
  await type('pa-d7')
  await press('Enter', { metaKey: true })
  expect(opened.mock.calls.map((c) => [new URL(c[0] as string).pathname, c[1]])).toEqual([['/d/PA-D7', '_blank']])
  expect([closed.mock.calls.length, heard.mock.calls.length, place]).toEqual([0, 0, '/w/PA/board'])
  document.removeEventListener('keydown', heard)
  await press('Escape')
  expect(closed).toHaveBeenCalledTimes(1)
  await act(async () => root.unmount())
  await show()
  expect([field().value, field().selectionEnd]).toEqual(['pa-d7', 5])
})

it('a busy server is asked once more, then it says so; an archived workspace is named', async () => {
  await show()
  await type('export')
  await pass(200)
  await act(async () => posts[0].refuse({ problem: { code: 'busy', retry_after_ms: 300 } }))
  expect(text('search-said')).toBe('')
  await pass(300)
  await act(async () => posts[1].refuse({ problem: { code: 'busy' } }))
  expect(text('search-said')).toBe('Baton is busy just now, so nothing was searched.Search again')
  await type('exports')
  await pass(200)
  await act(async () => posts[2].refuse({ problem: { code: 'workspace_archived' } }))
  expect(text('search-said')).toBe('Project A is archived, and search does not look in archived workspaces.Look in all workspaces')
  const all = document.querySelector<HTMLButtonElement>('[data-testid="search-said"] button')!
  await act(async () => (all.focus(), all.click()))
  await pass(200)
  expect(posts[3].body).toEqual({ words: 'exports', ws: undefined, limit: 20 })
  // The button went with what it said: the focus is in the field, so the keys go on.
  expect(document.activeElement).toBe(field())
})

it('an input method’s Enter, which WebKit sends as a key of its own, opens nothing', async () => {
  await show()
  await type('pa-d7')
  await press('Enter', { keyCode: 229 })
  expect([place, closed.mock.calls.length]).toEqual(['/w/PA/board', 0])
  await press('Escape', { keyCode: 229 })
  expect(closed).not.toHaveBeenCalled()
})

it('on the page of a workspace an operator is no member of, it looks in all of theirs', async () => {
  await show(undefined, 'PZ')
  await type('exporter')
  await pass(200)
  expect(posts[0].body).toEqual({ words: 'exporter', ws: undefined, limit: 20 })
  expect(document.querySelector('[aria-label="Where to look"]')).toBeNull()
})

it('a finger that scrolls the rows puts the phone’s keyboard away', async () => {
  await show()
  await type('export')
  await pass(200)
  await answer(posts.length - 1, { rows: [row('PA-1')] })
  expect(document.activeElement).toBe(field())
  await act(async () => void document.getElementById('search-rows')!.dispatchEvent(new Event('touchmove', { bubbles: true })))
  expect(document.activeElement).not.toBe(field())
})

it('says after a while that it is still looking', async () => {
  await show()
  await type('export')
  await pass(1400)
  expect(text('search-count')).toBe('Still looking…')
})
