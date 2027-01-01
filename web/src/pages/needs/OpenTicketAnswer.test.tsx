// @vitest-environment jsdom
// A question's row, open on the Dashboard: what is typed in its box answers
// that question from the first key, though the ticket's open questions are
// not read yet, or cannot be read on a busy server.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import type { EntryRow } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { QuestionsHeard } from './inPlace'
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
  const show = (more: Partial<RowQuestion>, heard?: number) =>
    act(async () => root.render(<MemoryRouter><ToastProvider><QuestionsHeard.Provider value={new Map(heard ? [['PA-1', heard]] : [])}><OpenTicket id="r1" ticket="PA-1" ws="PA" question={{ id: 'e_q1', asker: 'impl-1', at: 1_790_000_000_000, text: 'Which code comes first?', ...more }} /></QuestionsHeard.Provider></ToastProvider></MemoryRouter>))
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

// BAT-325: the box says the words that hold first, as the row or the
// ticket's read last had them, over those the question was asked in.
const thursday = { text: 'Which code comes first on Thursday?', correction: 'e_c1', corrected: 1_790_000_060_000 }

it('a question corrected before its row opened: the box has the words that hold, over those it was asked in', async () => {
  asks.read = async () => [{ ...listed('e_q1', 5, 'Which code comes first?'), correction: { id: 'e_c1', seq: 7, created_at: thursday.corrected, author: 'impl-1', excerpt: thursday.text } }]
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

// The row stands still while the list's news waits behind "1 new", in Start
// here, and after Show more: the box reads the ticket's questions again.
it('one corrected while its row stands still has the new words all the same, and so has one whose read was lost', async () => {
  const was = listed('e_q1', 5, 'Which code comes first?')
  asks.read = async () => [was]
  const b = await open()
  await b.write('The oldest.')
  asks.read = async () => [{ ...was, correction: { id: 'e_c1', seq: 9, created_at: 1_790_000_060_000, author: 'impl-1', excerpt: 'And on Thursday?' } }]
  await b.show({}, 9)
  expect(b.line()).toContain('And on Thursday?')
  expect(b.changed()).toBe('The question was corrected since you opened it.')
  // Taken back: the read is lost once, and made again.
  vi.useFakeTimers()
  asks.read = () => Promise.reject(new Error('the network went away'))
  await b.show({}, 10)
  expect(b.line()).toContain('And on Thursday?')
  asks.read = async () => [was]
  await act(async () => vi.advanceTimersByTimeAsync(3000))
  vi.useRealTimers()
  expect(b.line()).not.toContain('Thursday')
  expect(b.area().value).toBe('The oldest.')
})

it('a server that stays away is asked for the questions less and less often, and from the start once an event is heard', async () => {
  let reads = 0
  asks.read = () => (reads++, Promise.reject(new Error('the network went away')))
  vi.useFakeTimers()
  try {
    const b = await open()
    const pass = async (seconds: number) => {
      for (let second = 0; second < seconds; second++) await act(async () => vi.advanceTimersByTimeAsync(1000))
    }
    await pass(60)
    expect(reads).toBe(5) // at once, then after 3, 6, 12 and 24 seconds
    await pass(130)
    expect(reads).toBe(8) // and then every 48
    await b.show({}, 9)
    expect(reads).toBe(9)
    await pass(3)
    expect(reads).toBe(10)
  } finally {
    vi.useRealTimers()
  }
})

it('an answer sent while the line that says so is out of sight waits for a second press', async () => {
  asks.read = async () => [listed('e_q1', 5, 'Which code comes first?')]
  const b = await open()
  await b.write('The oldest.')
  await b.show(thursday)
  const line = document.querySelector<HTMLElement>('[data-testid="composer-question-changed"]')!
  line.scrollIntoView = vi.fn()
  line.getBoundingClientRect = () => new DOMRect(0, innerHeight + 40, 300, 20)
  await b.send()
  expect(post).not.toHaveBeenCalled()
  expect(line.scrollIntoView).toHaveBeenCalled()
  expect(b.changed()).toBe('The question was corrected since you opened it. Your answer is not sent yet: post it again to send it.')
  await b.send()
  expect(sent()).toMatchObject({ type: 'answer', fields: { target: 'e_q1' } })
})

// BAT-326: the answer names the words the box shows. Refused since others
// hold, the box has those at once, with no read, and the next one names them.
it('an answer refused since its question was corrected, or a correction was taken back, is kept beside the words that hold', async () => {
  const was = listed('e_q1', 5, 'Which code comes first?')
  const fix = { id: 'e_c1', seq: 9, created_at: 1_790_000_060_000, author: 'impl-1', excerpt: 'And on Thursday?' }
  const refuse = (current: object) => post.mockRejectedValueOnce(new ApiError({ type: '', title: '', status: 409, code: 'question_corrected', detail: 'Nothing was stored.', current } as never))
  const reads = () => post.mock.calls.map((c) => (c[1] as { body: { fields: { as_read?: string } } }).body.fields.as_read)
  asks.read = async () => [was]
  const b = await open()
  await b.write('The oldest.')
  refuse(fix)
  await b.send()
  expect(b.line()).toContain('And on Thursday?')
  expect(b.changed()).toBe('The question was corrected since you opened it. Your answer is not sent yet: post it again to send it.')
  expect(document.querySelector('[data-code="question_corrected"]')).toBeNull()
  expect(b.area().value).toBe('The oldest.')
  // Corrected once more in the moment of the next press, with no read between.
  refuse({ ...fix, id: 'e_c2', seq: 10, created_at: fix.created_at + 1, excerpt: 'And on Friday?' })
  await b.send()
  expect(b.line()).toContain('And on Friday?')
  expect(b.changed()).toBe('The question was corrected since you opened it. Your answer is not sent yet: post it again to send it.')
  refuse({ ...was, id: 'e_q1' })
  await b.send()
  expect(b.line()).toContain('Which code comes first?')
  expect(b.changed()).toBe('The question’s correction was taken back since you opened it. Your answer is not sent yet: post it again to send it.')
  // A read as new as the refusal has the last word.
  asks.read = async () => [{ ...was, correction: { ...fix, id: 'e_c3', seq: 11, excerpt: 'And on Sunday?' } }]
  await b.show({}, 11)
  expect(b.line()).toContain('And on Sunday?')
  await b.send()
  expect(reads()).toEqual(['e_q1', 'e_c1', 'e_c2', 'e_c3'])
})
