// @vitest-environment jsdom
// The composer starts as an answer when a question to the writer is open
// (R209 item 1; replies-compose.html view 2): the type reads Answer, the
// bar names the question, Post reads Answer; Post as a note instead
// switches all three; an untouched draft follows the questions as they
// arrive and close, and never posts an answer without its question.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { ApiError, networkProblem } from '../../api/client'
import type { EntryMove, EntryRow, EntryView } from '../../api/types'
import { atDayClock, dayClock } from '../../lib/format'
import { Composer, InlineComposer, questionClosed } from './Composer'
import { EntryMenu } from './EntryMenu'

const post = vi.fn(async (..._a: unknown[]) => ({ data: { entry: { id: 'e_new', question_state: 'answered' }, event_seq: 9 } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
    api: { GET: () => new Promise(() => undefined), POST: (...a: unknown[]) => post(...a) },
  }
})
// The entry menu's reads: the entry, the entries since it, the open questions.
const whole = vi.fn(async (_k: string, _id: string): Promise<EntryView> => ({}) as EntryView)
const since = vi.fn(async (_k: string, _id: string): Promise<EntryRow[]> => [])
const asks = vi.fn(async (_k: string): Promise<EntryRow[]> => [])
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, getEntry: (k: string, id: string) => whole(k, id), entriesSince: (k: string, id: string) => since(k, id), openQuestions: (k: string) => asks(k) }
})
// hold.keep makes keeping a post's cited pictures never settle (R289 N2).
const hold = { keep: false }
vi.mock('../../lib/uploads', async (orig) => {
  const real = (await orig()) as typeof import('../../lib/uploads')
  return {
    ...real,
    useUploads: (...a: Parameters<typeof real.useUploads>) => {
      const u = real.useUploads(...a)
      return hold.keep ? { ...u, keepCited: () => new Promise<void>(() => undefined) } : u
    },
  }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  post.mockClear()
  hold.keep = false
})

let n = 0
const question = (author: string, excerpt: string): EntryRow => {
  n++
  return { id: `e_q${n}`, type: 'question', state: 'open', version: 1, seq: n, created_at: 1_790_000_000 + n * 60, author, author_kind: 'agent', addressee: 'lead', excerpt }
}

/** The inline composer, given the open questions as read at `at` (as_of_seq; none known by default). */
function mount(questions: EntryRow[], at?: number) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const render = (qs: EntryRow[], at?: number) =>
    act(() =>
      root.render(
        <MemoryRouter>
          <InlineComposer ticket="PA-7" config={undefined} members={[]} asker={{ handle: 'lead', roles: [], human: true }} onAdded={() => undefined} questions={qs} questionsAt={at} />
        </MemoryRouter>,
      ),
    )
  render(questions, at)
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const q = <T extends Element>(sel: string) => host.querySelector<T>(sel)
  const area = () => q<HTMLTextAreaElement>('textarea[name="body"]')!
  const pick = (sel: string, value: string) =>
    act(() => {
      const el = q<HTMLSelectElement>(sel)!
      el.value = value
      el.dispatchEvent(new Event('change', { bubbles: true }))
    })
  return {
    render,
    area,
    type: () => q<HTMLSelectElement>('select[name="type"]')!.value,
    typeLabels: () => [...q<HTMLSelectElement>('select[name="type"]')!.options].map((o) => o.text),
    to: () => q<HTMLSelectElement>('select[name="target"]'),
    postWord: () => q<HTMLButtonElement>('[data-testid="composer-add"]')!.textContent,
    line: () => q<HTMLElement>('[data-testid="composer-question"]'),
    lineHead: () => q<HTMLElement>('[data-testid="composer-question"] b')?.textContent,
    switchIt: () => act(() => q<HTMLButtonElement>('[data-testid="composer-question-switch"]')!.click()),
    pick,
    use: () => act(() => area().focus()),
    write: (text: string) =>
      act(() => {
        const set = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!
        set.call(area(), text)
        area().dispatchEvent(new Event('input', { bubbles: true }))
      }),
    send: async () => {
      await act(async () => {
        q<HTMLFormElement>('form')!.requestSubmit()
      })
    },
  }
}

const sent = () => (post.mock.calls.at(-1)?.[1] as { body: Record<string, unknown> }).body

describe('the composer starts as an answer to a question open to the writer (R209 item 1)', () => {
  it('reads Answer in the type, names the question in the bar, and Post reads Answer; it posts the answer to it', async () => {
    const q = question('impl-2', 'Run scripts/export.sh for October and tell me when it is done.')
    const m = mount([q])
    expect(m.type()).toBe('answer')
    expect(m.typeLabels()[0]).toBe('Answer')
    expect(m.to()?.value).toBe(q.id)
    expect(m.to()?.selectedOptions[0].text).toBe(`impl-2’s question of ${dayClock(q.created_at, Date.now())}`)
    expect(m.postWord()).toBe('Answer')
    expect(m.area().placeholder).toBe(`Answer impl-2’s question of ${dayClock(q.created_at, Date.now())}. Markdown works.`)
    m.use()
    expect(m.lineHead()).toBe(`Answers impl-2’s question of ${dayClock(q.created_at, Date.now())}:`)
    expect(m.line()?.textContent).toContain('Run scripts/export.sh for October')
    expect(m.line()?.textContent).toContain('Post as a note instead')
    m.write('Done.')
    await m.send()
    expect(sent()).toMatchObject({ type: 'answer', body: 'Done.', fields: { target: q.id } })
  })

  it('Post as a note instead switches the type, the bar and Post at once, and back', async () => {
    const q = question('impl-2', 'Run the export.')
    const m = mount([q])
    m.use()
    m.switchIt()
    expect(m.type()).toBe('note')
    expect(m.to()).toBeNull()
    expect(m.postWord()).toBe('Post note')
    expect(m.lineHead()).toBe(`impl-2 asked you ${atDayClock(q.created_at, Date.now())}:`)
    expect(m.line()?.textContent).toContain('Post as its answer instead')
    m.switchIt()
    expect([m.type(), m.to()?.value, m.postWord(), m.lineHead()]).toEqual(['answer', q.id, 'Answer', `Answers impl-2’s question of ${dayClock(q.created_at, Date.now())}:`])
    m.switchIt()
    m.write('Done.')
    await m.send()
    expect(sent()).toEqual({ type: 'note', body: 'Done.', idempotency_key: expect.any(String) })
    // The question is still open: the next entry starts as its answer again.
    expect([m.type(), m.postWord()]).toEqual(['answer', 'Answer'])
  })

  it('with no question open to the writer it is a note as before', () => {
    const m = mount([])
    m.use()
    expect(m.type()).toBe('note')
    expect(m.typeLabels()).not.toContain('Answer')
    expect(m.postWord()).toBe('Post')
    expect(m.line()).toBeNull()
  })

  it('aims an untouched draft as questions arrive; leaves a switched one; moves on when its question closes', () => {
    const a = question('impl-2', 'First?')
    const b = question('impl-1', 'Second?')
    const m = mount([])
    expect(m.type()).toBe('note')
    m.render([a, b])
    expect(m.type()).toBe('answer')
    expect(m.to()?.value).toBe(a.id)
    m.pick('select[name="target"]', b.id)
    expect(m.to()?.value).toBe(b.id)
    m.render([a])
    expect(m.to()?.value).toBe(a.id)
    m.render([])
    expect(m.type()).toBe('note')
    expect(m.postWord()).toBe('Post')
    m.render([a])
    m.pick('select[name="type"]', 'status')
    m.render([a, b])
    expect(m.type()).toBe('status')
    expect(m.postWord()).toBe('Post status')
  })

  it('after its answer is posted it aims the next question, or a note, never an answer without its question', async () => {
    const a = question('impl-2', 'First?')
    const b = question('impl-1', 'Second?')
    const m = mount([a, b])
    m.write('Done.')
    await m.send()
    expect(sent()).toMatchObject({ type: 'answer', fields: { target: a.id } })
    expect(m.type()).toBe('answer')
    expect(m.to()?.value).toBe(b.id)
    m.write('Yes.')
    await m.send()
    expect(sent()).toMatchObject({ type: 'answer', fields: { target: b.id } })
    expect(m.type()).toBe('note')
    expect(m.postWord()).toBe('Post')
  })

  it('drops a question the reply dialog answered at once, before the open questions are read again (BAT-93)', async () => {
    const q = question('impl-1', 'Is the receipt order decided?')
    const m = mount([q])
    expect(m.type()).toBe('answer')
    // r's dialog on the same ticket answers the question.
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const start = { type: 'answer' as const, target: { id: q.id, type: 'question', author: 'impl-1', excerpt: q.excerpt } }
    act(() =>
      root.render(
        <MemoryRouter>
          <Composer ticket="PA-7" start={start} config={undefined} members={[]} asker={{ handle: 'lead', roles: [], human: true }} onAdded={() => undefined} onClose={() => undefined} />
        </MemoryRouter>,
      ),
    )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const reply = host.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(reply, 'Yes: the code first.')
      reply.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => {
      host.querySelector<HTMLFormElement>('form')!.requestSubmit()
    })
    expect(sent()).toMatchObject({ type: 'answer', body: 'Yes: the code first.', fields: { target: q.id } })
    // The page's read of the open questions has not come back: the inline
    // composer is still given the question, and is a note all the same.
    m.render([q])
    m.use()
    expect([m.type(), m.to(), m.postWord()]).toEqual(['note', null, 'Post'])
    m.write('a note typed with e, a, j and x.')
    await m.send()
    expect(sent()).toEqual({ type: 'note', body: 'a note typed with e, a, j and x.', idempotency_key: expect.any(String) })
  })

  it('keeps a question whose answer from the reply dialog the server refused (BAT-93)', async () => {
    const q = question('impl-1', 'Is the receipt order decided?')
    const m = mount([q])
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const start = { type: 'answer' as const, target: { id: q.id, type: 'question', author: 'impl-1', excerpt: q.excerpt } }
    act(() => root.render(<MemoryRouter><Composer ticket="PA-7" start={start} config={undefined} members={[]} asker={{ handle: 'lead', roles: [], human: true }} onAdded={() => undefined} onClose={() => undefined} /></MemoryRouter>))
    cleanup.push(() => (act(() => root.unmount()), host.remove()))
    const reply = host.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!
    act(() => void (Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(reply, 'Yes.'), reply.dispatchEvent(new Event('input', { bubbles: true }))))
    post.mockRejectedValueOnce(new Error('409 version_conflict'))
    await act(async () => host.querySelector<HTMLFormElement>('form')!.requestSubmit())
    expect(post).toHaveBeenCalledTimes(1)
    m.render([q])
    expect([m.type(), m.to()?.value, m.postWord()]).toEqual(['answer', q.id, 'Answer'])
  })

  it('forgets a dropped question on a read at or past the event that closed it, so one reopened is offered again (R287, R289 N1)', () => {
    const q = question('impl-1', 'Is the receipt order decided?')
    const m = mount([q], 8)
    expect(m.type()).toBe('answer')
    act(() => questionClosed('PA-7', q.id, 9))
    // A read older than the close still lists it: it stays dropped.
    m.render([q], 8)
    expect([m.type(), m.to(), m.postWord()]).toEqual(['note', null, 'Post'])
    // The read at the close, without it; then one after it was reopened.
    m.render([], 9)
    m.render([q], 10)
    expect([m.type(), m.to()?.value, m.postWord()]).toEqual(['answer', q.id, 'Answer'])
  })

  it('offers a reopened question again when the read without it landed before the post that closed it (R289 N1)', () => {
    const q = question('impl-1', 'Is the receipt order decided?')
    const m = mount([q], 8)
    // The feed's read past the answer comes back first, then the post resolves.
    m.render([], 10)
    act(() => questionClosed('PA-7', q.id, 9))
    // Someone reopens it; the next read lists it.
    m.render([q], 11)
    expect([m.type(), m.to()?.value, m.postWord()]).toEqual(['answer', q.id, 'Answer'])
  })

  it('drops a question its answer from the reply dialog closed as soon as the post settles, before the cited pictures are kept (R289 N2)', async () => {
    const q = question('impl-1', 'Is the receipt order decided?')
    const m = mount([q])
    hold.keep = true
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const start = { type: 'answer' as const, target: { id: q.id, type: 'question', author: 'impl-1', excerpt: q.excerpt } }
    act(() => root.render(<MemoryRouter><Composer ticket="PA-7" start={start} config={undefined} members={[]} asker={{ handle: 'lead', roles: [], human: true }} onAdded={() => undefined} onClose={() => undefined} /></MemoryRouter>))
    cleanup.push(() => (act(() => root.unmount()), host.remove()))
    const reply = host.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!
    act(() => void (Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(reply, 'Yes.'), reply.dispatchEvent(new Event('input', { bubbles: true }))))
    await act(async () => host.querySelector<HTMLFormElement>('form')!.requestSubmit())
    expect(post).toHaveBeenCalledTimes(1)
    m.render([q])
    expect([m.type(), m.to(), m.postWord()]).toEqual(['note', null, 'Post'])
  })
})

describe('a question closed from the entry menu leaves the inline composer at once (R285, R287)', () => {
  // impl-1 asked lead; lead's note since answers it, and impl-1's newer
  // question replaces it. The page's read of the open questions has not
  // come back, so the inline composer is still given the question.
  async function closeBy(how: 'mark' | 'this answers' | 'withdraw' | 'supersede') {
    const q = question('impl-1', 'Is the receipt order decided?')
    const note: EntryRow = { id: 'e_note', type: 'note', state: 'current', version: 1, seq: q.seq + 1, created_at: q.created_at + 60, author: 'lead', author_kind: 'human', excerpt: 'Yes: the code first.' }
    const newer = question('impl-1', 'Is the receipt order decided for refunds too?')
    const who = { actors: ['impl-1', 'lead'] }
    const move = {
      mark: { to: 'answered', who_can: who, needs: ['answer'] },
      'this answers': { to: 'answered', who_can: who, needs: ['answer'] },
      withdraw: { to: 'withdrawn', who_can: who },
      supersede: { to: 'superseded', who_can: who, needs: ['superseded_by'] },
    }[how]
    whole.mockImplementation(async (_k, id) =>
      (id === q.id
        ? { id, type: 'question', state: 'open', version: 3, body: q.excerpt, created: { seq: q.seq, by: { handle: 'impl-1' } }, moves: [move] }
        : { id, type: 'note', state: 'current', version: 1, body: note.excerpt, created: { seq: note.seq, by: { handle: 'lead' } }, moves: [] }) as unknown as EntryView,
    )
    since.mockResolvedValue([note])
    asks.mockResolvedValue([q])
    const m = mount([q])
    expect(m.type()).toBe('answer')
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => {
      root.render(
        <MemoryRouter>
          <EntryMenu ticket="PA-7" row={how === 'this answers' ? note : q} viewer={{ handle: 'lead', access: 'member', roles: [] }} rows={[q, note, newer]} start={how === 'this answers' ? undefined : (move.to as EntryMove['to'])} onDone={() => undefined} onClose={() => undefined} />
        </MemoryRouter>,
      )
    })
    await act(async () => undefined)
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    if (how === 'supersede')
      act(() => {
        const by = document.querySelector<HTMLSelectElement>('select[name="superseded_by"]')!
        by.value = newer.id
        by.dispatchEvent(new Event('change', { bubbles: true }))
      })
    await act(async () => {
      ;(how === 'this answers' ? host.querySelector<HTMLButtonElement>(`[data-item="answers:${q.id}"]`) : document.querySelector<HTMLButtonElement>('[data-testid="move-submit"]'))!.click()
    })
    expect(sent()).toMatchObject(
      { mark: { state: 'answered', answer: note.id }, 'this answers': { state: 'answered', answer: note.id }, withdraw: { state: 'withdrawn' }, supersede: { state: 'superseded', superseded_by: newer.id } }[how],
    )
    m.render([q])
    m.use()
    return m
  }

  it.each(['mark', 'this answers', 'withdraw', 'supersede'] as const)('%s: the composer is a note, and a note typed in it posts as a note', async (how) => {
    const m = await closeBy(how)
    expect([m.type(), m.to(), m.postWord()]).toEqual(['note', null, 'Post'])
    m.write('a note after the question closed.')
    await m.send()
    expect(sent()).toEqual({ type: 'note', body: 'a note after the question closed.', idempotency_key: expect.any(String) })
  })
})

describe('one entry is stored once (BAT-233)', () => {
  const lost = () => new ApiError(networkProblem(new Error('offline')))
  const keys = () => post.mock.calls.map((c) => (c[1] as { body: { idempotency_key: string } }).body.idempotency_key)

  it('Post again after a lost reply keeps the key; changed words take a new one', async () => {
    const m = mount([])
    m.use()
    m.write('The export is done.')
    post.mockRejectedValueOnce(lost())
    await m.send()
    post.mockRejectedValueOnce(lost())
    await m.send()
    m.write('The export is done, refunds included.')
    await m.send()
    expect(keys()).toHaveLength(3)
    expect(keys()[1]).toBe(keys()[0])
    expect(keys()[2]).not.toBe(keys()[0])
  })

  it('Post pressed twice posts once; the same words written again later are a new entry', async () => {
    const m = mount([])
    m.use()
    m.write('Seen.')
    await act(async () => {
      m.area().form!.requestSubmit()
      m.area().form!.requestSubmit()
    })
    expect(keys()).toHaveLength(1)
    m.write('Seen.')
    await m.send()
    expect(keys()).toHaveLength(2)
    expect(keys()[1]).not.toBe(keys()[0])
  })
})
