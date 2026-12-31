// @vitest-environment jsdom
// A question's row, open on the Dashboard: what is typed in its box answers
// that question from the first key, though the ticket's open questions are
// not read yet, or cannot be read on a busy server.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import type { EntryRow } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { OpenTicket, type RowQuestion } from './OpenTicket'

const { asks, post } = vi.hoisted(() => ({
  asks: { read: (): Promise<unknown[]> => new Promise(() => undefined) },
  post: vi.fn(async (..._a: unknown[]) => ({ data: { entry: { id: 'e_new', question_state: 'answered' }, event_seq: 9 } })),
}))
vi.mock('../../components/MoveFlow', () => ({ useMoveFlow: () => ({ open: false, node: null, review: () => {} }) }))
vi.mock('../ticket/SummaryPanel', () => ({ SummaryPanel: () => null }))
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as object),
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
  api: { GET: () => new Promise(() => undefined), POST: (...a: unknown[]) => post(...a) },
}))
vi.mock('../../api/queries', async (orig) => {
  const read = { data: { ticket: { key: 'PA-1', title: 'Codes', state: 'ready', version: 3 }, current: { summary: { version: 1 } }, as_of_seq: 8 }, reload: async () => {} }
  return { ...((await orig()) as object), openQuestions: () => asks.read(), getEntry: async () => ({ state: 'answered', version: 2 }), useConfig: () => ({ data: undefined }), useTicket: () => read, useMembers: () => ({}) }
})
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'ines', kind: 'human' } }, membership: () => ({ access: 'member', roles: [] }), isAdmin: () => false }
  return { ...((await orig()) as object), useSession: () => session, useMe: () => ({ person: { handle: 'ines' } }) }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let done = () => {}
afterEach(() => {
  done()
  post.mockClear()
})

const listed = (id: string, seq: number, excerpt: string): EntryRow => ({ id, type: 'question', state: 'open', version: 1, seq, created_at: seq, author: 'impl-1', author_kind: 'agent', addressee: 'ines', excerpt })

async function open(row: Partial<RowQuestion> = {}) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  const show = (more: Partial<RowQuestion>) =>
    act(async () => root.render(<MemoryRouter><ToastProvider><OpenTicket id="r1" ticket="PA-1" ws="PA" question={{ id: 'e_q1', asker: 'impl-1', at: 1_790_000_000_000, text: 'Which code comes first?', ...more }} /></ToastProvider></MemoryRouter>))
  await show(row)
  const area = () => host.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!
  return {
    area,
    show,
    was: () => host.querySelector('[data-testid="composer-question"] del')?.textContent,
    changed: () => host.querySelector('[data-testid="composer-question-changed"]')?.textContent,
    write: (text: string) =>
      act(async () => {
        area().focus()
        Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(area(), text)
        area().dispatchEvent(new Event('input', { bubbles: true }))
      }),
    send: () => act(async () => host.querySelector<HTMLButtonElement>('[data-testid="composer-add"]')!.click()),
    line: () => host.querySelector('[data-testid="composer-question"]')?.textContent,
  }
}
const sent = () => (post.mock.calls[0]?.[1] as { body: { type: string; fields?: { target?: string } } } | undefined)?.body

it.each([
  ['are not read yet', () => new Promise<unknown[]>(() => undefined)],
  ['cannot be read', () => Promise.reject(new Error('busy'))],
])('while the open questions %s, the box answers the row’s own', async (_, read) => {
  asks.read = read
  const b = await open()
  expect(b.area().placeholder).toContain('Answer impl-1’s question')
  await b.write('The oldest.')
  expect(b.line()).toContain('Which code comes first?')
  await b.send()
  expect(sent()).toMatchObject({ type: 'answer', fields: { target: 'e_q1' } })
})

it('what was typed before they are read stays an answer to the row’s own, whichever is older', async () => {
  let come = (_: unknown[]) => {}
  asks.read = () => new Promise((r) => (come = r))
  const b = await open()
  await b.write('The oldest.')
  await act(async () => come([listed('e_q0', 1, 'An older one'), listed('e_q1', 2, 'Which code comes first?')]))
  await b.send()
  expect(sent()).toMatchObject({ type: 'answer', fields: { target: 'e_q1' } })
})

it('once they are read and the row’s own is closed, the box answers it no more', async () => {
  asks.read = () => Promise.resolve([])
  const b = await open()
  await b.write('Too late.')
  await b.send()
  expect(sent()!.type).toBe('note')
})

// BAT-325: the ticket's entries keep the words a question was asked in, and
// its row in Answer has those that hold. The box says the row's, first.
const thursday = { text: 'Which code comes first on Thursday?', correction: 'e_c1', corrected: 1_790_000_060_000 }

it('a question corrected before its row opened: the box has the words that hold, over those it was asked in', async () => {
  asks.read = async () => [listed('e_q1', 5, 'Which code comes first?')]
  const b = await open(thursday)
  await b.write('The oldest.')
  expect(b.line()).toMatch(/^Answers impl-1’s question of .*, corrected .*: Which code comes first on Thursday\?Asked as: /)
  expect(b.was()).toBe('Which code comes first?')
  expect(b.changed()).toBeUndefined()
})

it('one corrected, and taken back, while its answer is being written says so, and what is typed stays', async () => {
  asks.read = async () => [listed('e_q1', 5, 'Which code comes first?')]
  const b = await open()
  await b.write('The oldest.')
  await b.show(thursday)
  expect(b.line()).toContain('Which code comes first on Thursday?')
  expect(b.changed()).toBe('The question was corrected since you opened it.')
  expect(b.area().value).toBe('The oldest.')
  done()
  const c = await open(thursday)
  await c.write('The oldest.')
  await c.show({})
  expect(c.line()).toContain('Which code comes first?')
  expect(c.line()).not.toContain('Thursday')
  expect(c.changed()).toBe('The question’s correction was taken back since you opened it.')
  expect(c.area().value).toBe('The oldest.')
  await c.send()
  expect(sent()).toMatchObject({ type: 'answer', fields: { target: 'e_q1' } })
})
