// @vitest-environment jsdom
// Mark answered… (R209 item 2, replies-mark.html views 2 and 6): what it
// offers comes from the server, the entries written since the question
// (entry.list's since), loaded in the stream or not, newest last, with the
// rule moveCandidates keeps: by anyone but its asker, not withdrawn. The
// one asked's own newest is chosen first; the asker's form starts on the
// oldest. Mark answered sends the pick as the answer.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import type { EntryRow, EntryView } from '../../api/types'
import { dayClock } from '../../lib/format'
import { EntryMenu } from './EntryMenu'

const post = vi.fn(async (..._args: unknown[]) => ({ data: { entry: {} }, response: { ok: true, status: 200 } }))
const since = vi.fn(async (_key: string, _id: string): Promise<EntryRow[]> => [])
const whole = vi.fn(async (_key: string, _id: string): Promise<EntryView> => question)
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a) } }
})
const asks = vi.fn(async (_key: string): Promise<EntryRow[]> => [])
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, getEntry: (k: string, id: string) => whole(k, id), entriesSince: (k: string, id: string) => since(k, id), openQuestions: (k: string) => asks(k) }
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
})

const at = (m: number) => Date.UTC(2026, 10, 4, 13, m)
const row = (id: string, seq: number, author: string, type: string, excerpt: string, state = 'current'): EntryRow =>
  ({ id, seq, author, author_kind: author === 'lead' ? 'human' : 'agent', type, state, excerpt, created_at: at(seq), version: 1 }) as unknown as EntryRow
const qRow: EntryRow = { ...row('e_q', 3, 'lead', 'question', 'What is the exact command?', 'open'), addressee: 'impl-2' }
const question = {
  id: 'e_q',
  type: 'question',
  state: 'open',
  version: 4,
  number: 2,
  body: 'What is the exact command?',
  created: { seq: 3, by: { handle: 'lead' } },
  moves: [{ to: 'answered', who_can: { actors: ['lead', 'impl-2'] }, needs: ['answer'] }],
} as unknown as EntryView
// The server's rows, newest first: none of them is in the stream's rows.
const written = [
  row('e_own', 8, 'lead', 'note', 'Thanks.'),
  row('e_gone', 7, 'impl-2', 'note', 'Wrong one.', 'withdrawn'),
  row('e_done', 6, 'impl-2', 'status', 'Done.'),
  row('e_cmd', 5, 'impl-2', 'note', 'scripts/export.sh --month 10'),
]

async function open(viewer: string, rows = written) {
  since.mockResolvedValue(rows)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => {
    root.render(<EntryMenu ticket="PA-31" row={qRow} viewer={{ handle: viewer, access: 'member', roles: [] }} rows={[qRow]} start="answered" onDone={() => undefined} onClose={() => undefined} />)
  })
  await act(async () => undefined)
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const cands = () => [...document.querySelectorAll<HTMLElement>('[data-testid="mark-candidate"]')]
  return { cands, picked: () => cands().find((c) => c.querySelector<HTMLInputElement>('input')!.checked)?.dataset.entry }
}

describe('Mark answered…: the entries written since, from the server (R209 item 2)', () => {
  it('reads entry.list since the question and offers what the stream has not loaded, newest last, not the asker’s own or a withdrawn one', async () => {
    const m = await open('lead')
    expect(since).toHaveBeenCalledWith('PA-31', 'e_q')
    expect(m.cands().map((c) => c.dataset.entry)).toEqual(['e_cmd', 'e_done'])
    expect(m.picked()).toBe('e_cmd')
    expect(document.querySelector('[data-testid="mark-note"]')?.textContent).toContain(`answered by impl-2’s note of ${dayClock(at(5), Date.now())}”`)
    // The question and each entry say their day when it is not today.
    expect(document.querySelector('[data-testid="mark-subject"]')?.textContent).toContain(`· ${dayClock(at(3), Date.now())}`)
    expect(m.cands()[0].textContent).toContain(dayClock(at(5), Date.now()))
  })

  it('chooses the one asked’s own newest first, and sends it as the answer', async () => {
    const m = await open('impl-2')
    expect(m.picked()).toBe('e_done')
    await act(async () => {
      document.querySelector<HTMLButtonElement>('[data-testid="move-submit"]')!.click()
    })
    expect(post).toHaveBeenCalledTimes(1)
    const body = (post.mock.calls[0][1] as { body: Record<string, unknown> }).body
    expect(body).toMatchObject({ state: 'answered', answer: 'e_done', expected_version: 4 })
  })

  it('names the words it shows; refused since others hold, it shows those, and the next press names them (BAT-326)', async () => {
    const fix = { id: 'e_c1', seq: 9, created_at: at(9), author: 'lead', excerpt: 'And the command for November?' }
    post.mockRejectedValueOnce(new ApiError({ type: '', title: '', status: 409, code: 'question_corrected', detail: '', current: fix } as never))
    await open('impl-2')
    const press = () => act(async () => document.querySelector<HTMLButtonElement>('[data-testid="move-submit"]')!.click())
    await press()
    expect(document.querySelector('[data-testid="mark-subject"]')?.textContent).toContain('And the command for November?')
    expect(document.querySelector('[data-testid="question-moved"]')?.textContent).toBe(
      'The question was corrected since you opened it. It says now: “And the command for November?” Nothing is marked yet: press Mark answered again if the entry answers that.',
    )
    // Corrected once more in the moment of the next press.
    post.mockRejectedValueOnce(new ApiError({ type: '', title: '', status: 409, code: 'question_corrected', detail: '', current: { ...fix, id: 'e_c2', seq: 10, created_at: at(10), excerpt: 'And the one for December?' } } as never))
    await press()
    expect(document.querySelector('[data-testid="mark-subject"]')?.textContent).toContain('And the one for December?')
    await press()
    expect(post.mock.calls.map((c) => (c[1] as { body: { as_read?: string } }).body.as_read)).toEqual(['e_q', 'e_c1', 'e_c2'])
  })

  it('leaves out the reader’s own note that replies to another entry, and keeps one to the question (BAT-78)', async () => {
    const to = (id: string, seq: number, target: string): EntryRow => ({ ...row(id, seq, 'impl-2', 'note', 'Agreed.'), target })
    const m = await open('impl-2', [to('e_aimed', 10, 'e_own'), to('e_here', 9, 'e_q'), ...written])
    expect(m.cands().map((c) => c.dataset.entry)).toEqual(['e_cmd', 'e_done', 'e_here'])
    expect(m.picked()).toBe('e_here')
  })
})

describe('This answers…: an entry’s menu marks an open question answered with it (replies-mark.html view 4)', () => {
  const done = row('e_done', 6, 'impl-2', 'status', 'Done.')
  const other = { ...row('e_q2', 4, 'ops-1', 'question', 'Which month?', 'open'), addressee: 'impl-2' } as EntryRow
  const later = { ...row('e_q3', 7, 'lead', 'question', 'And November?', 'open'), addressee: 'impl-2' } as EntryRow
  async function menu(viewer: string, of: EntryRow = done) {
    asks.mockResolvedValue([later, other, qRow])
    whole.mockImplementation(async (_k, id) => (id === 'e_q' ? question : ({ id, type: of.type, state: 'current', version: 1, body: of.excerpt, created: { seq: of.seq, by: { handle: of.author } }, moves: [] } as unknown as EntryView)))
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => {
      root.render(<EntryMenu ticket="PA-31" row={of} viewer={{ handle: viewer, access: 'member', roles: [] }} rows={[]} onDone={() => undefined} onClose={() => undefined} />)
    })
    await act(async () => undefined)
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    return [...host.querySelectorAll<HTMLButtonElement>('[data-item^="answers:"]')]
  }

  it('offers the asker their own question asked before the entry, with its words, and marks it answered with this entry', async () => {
    const items = await menu('lead')
    expect(items.map((b) => b.dataset.item)).toEqual(['answers:e_q'])
    expect(items[0].textContent).toContain(`This answers your question of ${dayClock(at(3), Date.now())}`)
    expect(items[0].textContent).toContain('“What is the exact command?”')
    await act(async () => items[0].click())
    expect(post).toHaveBeenCalledTimes(1)
    const [, req] = post.mock.calls[0] as [string, { params: { path: { id: string } }; body: Record<string, unknown> }]
    expect(req.params.path.id).toBe('e_q')
    expect(req.body).toMatchObject({ state: 'answered', answer: 'e_done', expected_version: 4 })
  })

  it('offers the one asked each question to them before it, named by its asker; nothing on the asker’s own entry, or to a bystander', async () => {
    const items = await menu('impl-2')
    expect(items.map((b) => b.dataset.item)).toEqual(['answers:e_q2', 'answers:e_q'])
    expect(items[1].textContent).toContain('This answers lead’s question of')
    expect(await menu('lead', row('e_own', 8, 'lead', 'note', 'Thanks.'))).toEqual([])
    expect(await menu('rev-1')).toEqual([])
  })
})

describe('Reopen: an answered question’s menu takes it back to open (replies-needs.html B, Undo)', () => {
  const answered = { ...question, state: 'answered', version: 6, moves: [{ to: 'open', who_can: { actors: ['lead', 'impl-2'] } }] } as unknown as EntryView
  async function menu(viewer: string) {
    asks.mockResolvedValue([])
    whole.mockImplementation(async () => answered)
    since.mockClear()
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => {
      root.render(<EntryMenu ticket="PA-31" row={{ ...qRow, state: 'answered' }} viewer={{ handle: viewer, access: 'member', roles: [] }} rows={[]} onDone={() => undefined} onClose={() => undefined} />)
    })
    await act(async () => undefined)
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    return host.querySelector<HTMLButtonElement>('[data-item="open"]')
  }

  it('offers Reopen to whom entry.get names, saying what it does, and sends open with the version read', async () => {
    const item = await menu('impl-2')
    expect(since).not.toHaveBeenCalled()
    expect(item?.disabled).toBe(false)
    expect(item?.textContent).toContain('Reopen')
    expect(item?.textContent).toContain('Take the question back to open: the answer is let go, and what waits on it waits again.')
    await act(async () => item!.click())
    await act(async () => {
      document.querySelector<HTMLButtonElement>('[data-testid="move-submit"]')!.click()
    })
    expect(post).toHaveBeenCalledTimes(1)
    const [, req] = post.mock.calls[0] as [string, { params: { path: { id: string } }; body: Record<string, unknown> }]
    expect(req.params.path.id).toBe('e_q')
    expect(req.body).toMatchObject({ state: 'open', expected_version: 6 })
  })

  it('shows a bystander Reopen as not theirs, naming who may', async () => {
    const item = await menu('rev-1')
    expect(item?.disabled).toBe(true)
    expect(item?.textContent).toContain('Not for you: only lead or impl-2')
  })
})
