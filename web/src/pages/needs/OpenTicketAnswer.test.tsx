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
import { OpenTicket } from './OpenTicket'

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

async function open() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  await act(async () => root.render(<MemoryRouter><ToastProvider><OpenTicket id="r1" ticket="PA-1" ws="PA" question={{ id: 'e_q1', asker: 'impl-1', at: 1_790_000_000_000, text: 'Which code comes first?' }} /></ToastProvider></MemoryRouter>))
  const area = () => host.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!
  return {
    area,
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
