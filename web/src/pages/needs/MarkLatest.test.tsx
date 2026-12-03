// @vitest-environment jsdom
// The Dashboard's question row for the one asked (replies-needs.html B): with an
// entry of theirs since the question, the row reads "Your status, 14:20:
// Done." and Mark answered makes it the answer in one click, the toast
// offering Undo, which takes the question back to open. Without one, Mark
// answered… opens the ticket on the question's dialog.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { EntryView, OwedRow } from '../../api/types'
import { dayClock } from '../../lib/format'
import { ToastProvider } from '../../ui/Toast'
import { OwedRowView } from './rows'

const post = vi.fn(async (..._args: unknown[]) => ({ data: { entry: { version: 5 } }, response: { ok: true, status: 200 } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a) } }
})
const whole = vi.fn(async (_key: string, _id: string) => ({ id: 'e_q', version: 4 }) as unknown as EntryView)
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, getEntry: (k: string, id: string) => whole(k, id), useConfig: () => ({}) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  post.mockClear()
})

const at = Date.UTC(2026, 10, 4, 14, 20)
const base = {
  section: 'answer',
  kind: 'question',
  workspace: 'PA',
  ticket: 'PA-31',
  object: 'e_q',
  what: 'Run the export for October and tell me when it is done.',
  by: 'impl-2',
  owed_by: 'lead',
  since: at - 60 * 60_000,
  read: 'entry.get',
} as OwedRow

function mount(r: OwedRow, onChanged = vi.fn(), now = at + 60_000) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <ul>
            <OwedRowView r={r} now={now} kindOf={() => 'agent'} onChanged={onChanged} />
          </ul>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const flush = () => act(async () => new Promise((r) => setTimeout(r, 0)))

describe('Dashboard question row, the one asked', () => {
  it('with an entry of theirs since: the line, Mark answered in one click, and Undo', async () => {
    const onChanged = vi.fn()
    const host = mount({ ...base, latest: { entry: 'e_st', type: 'status', at, text: 'Done.' } }, onChanged)
    const line = host.querySelector('[data-testid="needs-latest"]')
    expect(line?.textContent).toMatch(/^Your status, \d\d:\d\d:Done\.$/)
    const mark = host.querySelector<HTMLButtonElement>('[data-testid="needs-mark-answered"]')!
    expect(mark.tagName).toBe('BUTTON')
    expect(mark.textContent).toMatch(/^Mark answered: PA-31, with your status of/)
    await act(async () => mark.click())
    await flush()
    expect(whole).toHaveBeenCalledWith('PA-31', 'e_q')
    expect(post).toHaveBeenCalledTimes(1)
    const [path, opts] = post.mock.calls[0] as [string, { params: { path: unknown }; body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/entries/{id}/state')
    expect(opts.params.path).toEqual({ key: 'PA-31', id: 'e_q' })
    expect(opts.body).toMatchObject({ state: 'answered', answer: 'e_st', expected_version: 4 })
    expect(onChanged).toHaveBeenCalledTimes(1)
    expect(document.body.textContent).toContain('impl-2’s question on PA-31 is answered by your status of')
    const undo = document.querySelector<HTMLButtonElement>('[data-testid="toast-undo"]')!
    await act(async () => undo.click())
    await flush()
    expect(post).toHaveBeenCalledTimes(2)
    const [, back] = post.mock.calls[1] as [string, { body: Record<string, unknown> }]
    expect(back.body).toMatchObject({ state: 'open', expected_version: 5 })
    expect(back.body.answer).toBeUndefined()
    expect(document.body.textContent).toContain('impl-2’s question on PA-31 is open again.')
    expect(undo.disabled).toBe(true)
  })

  it('says the day of an entry and a question not from today', async () => {
    const now = at + 2 * 86_400_000
    const host = mount({ ...base, latest: { entry: 'e_st', type: 'status', at, text: 'Done.' } }, vi.fn(), now)
    const day = dayClock(at, now)
    expect(day).toMatch(/^[A-Z][a-z]{2}\u00a0\d\d:\d\d$/)
    expect(host.querySelector('[data-testid="needs-latest"]')?.textContent).toBe(`Your status, ${day}:Done.`)
    const mark = host.querySelector<HTMLButtonElement>('[data-testid="needs-mark-answered"]')!
    expect(mark.textContent).toBe(`Mark answered: PA-31, with your status of ${day}`)
    await act(async () => mark.click())
    await flush()
    expect(document.body.textContent).toContain(`impl-2’s question on PA-31 is answered by your status of ${day}.`)
  })

  it('with none: no line, and Mark answered… opens the ticket on the question', () => {
    const host = mount(base)
    expect(host.querySelector('[data-testid="needs-latest"]')).toBeNull()
    const mark = host.querySelector<HTMLAnchorElement>('[data-testid="needs-mark-answered"]')!
    expect(mark.tagName).toBe('A')
    expect(mark.getAttribute('href')).toBe('/t/PA-31?answered=e_q')
    expect(mark.textContent).toMatch(/^Mark answered…/)
  })
})
