// @vitest-environment jsdom
// Reply on an entry (BAT-78): beside the "…" of every entry somebody else
// wrote, by its button and by the key r, a note to its writer. None where
// nobody would be told (the server's own entry, a disabled account, someone
// no longer a member), on one's own or a withdrawn entry, or for one who may
// not write; an open question keeps the Reply that answers it. A row cuts a
// long handle, so its writer is read from the entry, never taken from the row.
import { act, createRef } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import type { EntryRow, EntryView, MemberView } from '../../api/types'
import { Stream, type StreamHandle, type StreamProps } from './Stream'

const LONG = 'release-notes-writer-2'
const CUT = LONG.slice(0, 20)
let seq = 0
const row = (id: string, author: string, over: Partial<EntryRow> = {}) =>
  ({ id, seq: ++seq, version: 1, type: 'note', state: 'current', author, author_kind: 'agent', excerpt: `${id}’s words`, created_at: Date.UTC(2026, 10, 4, 13, seq), ...over }) as EntryRow
const ROWS = [
  row('note', 'impl-1'),
  row('finding', 'impl-1', { type: 'finding', state: 'open', number: 'F1' }),
  row('person', 'ana', { author_kind: 'human' }),
  row('cut', CUT, { truncated: true }),
  row('question', 'impl-1', { type: 'question', state: 'open' }),
  row('own', 'lead', { author_kind: 'human' }),
  row('server', 'system', { type: 'decision', author_kind: 'system' }),
  row('off', 'impl-9'),
  row('gone', 'impl-8'),
  // Withdrawn after an answer: still drawn as a card, its answer under it.
  row('withdrawn', 'impl-1', { type: 'question', state: 'withdrawn', why: { reason: 'withdrawn', at: 0 } }),
  row('answer', 'ana', { type: 'answer', author_kind: 'human', target: 'withdrawn' }),
]
const member = (handle: string, kind: 'human' | 'agent', disabled?: boolean) => ({ handle, kind, disabled }) as MemberView
// Members too: one whose handle is what the cut row reads, and one named as the server is.
const MEMBERS = [member('lead', 'human'), member('ana', 'human'), member('impl-1', 'agent'), member('impl-9', 'agent', true), member(CUT, 'agent'), member(LONG, 'agent'), member('system', 'agent')]

vi.mock('../../api/client', async (orig) => ({ ...(await orig<object>()), call: async () => ({ entries: [...ROWS].reverse(), refs: [], total: ROWS.length }) }))
const NONE = { data: undefined, loading: false }
vi.mock('../../api/queries', async (orig) => ({
  ...(await orig<object>()),
  useMembers: () => NONE,
  useConfig: () => NONE,
  getEntry: async (_t: string, id: string) => {
    const r = ROWS.find((x) => x.id === id)!
    return { ...r, body: r.excerpt, evidence: [], refs: [], fields: {}, created: { by: { handle: id === 'cut' ? LONG : r.author } } } as unknown as EntryView
  },
}))
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...(await orig<object>()), useSession: () => session, useMe: () => session.me }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver

let unmount = () => {}
afterEach(() => unmount())

const settle = () => act(async () => new Promise((ok) => setTimeout(ok, 0)))
async function open(canWrite = true, waiting?: ReadonlySet<string>) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const handle = createRef<StreamHandle>()
  const onReply = vi.fn()
  const onReplyTo = vi.fn()
  const noop = () => {}
  const props: StreamProps = { ticket: 'PA-7', canWrite, waiting, phone: false, newCount: 0, changed: [], viewer: 'lead', members: MEMBERS, onShownNew: noop, onReply, onReplyTo, onCorrect: noop, onMenu: noop, handle }
  act(() => root.render(<MemoryRouter><Stream {...props} /></MemoryRouter>))
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  await settle()
  await settle()
  const item = (id: string) => host.querySelector<HTMLElement>(`[data-item="${id}"]`)!
  return { host, onReply, onReplyTo, item, button: (id: string) => item(id).querySelector<HTMLElement>('[data-testid="entry-reply-to"]'), key: () => handle.current!.reply() }
}

/** What each Reply was for: the entry, and its writer by their whole handle. */
const told = (fn: ReturnType<typeof vi.fn>) => fn.mock.calls.map(([r, writer]) => `${(r as EntryRow).id}: ${writer}`)

it('stands beside the "…" of what somebody else wrote, and opens a note to its writer', async () => {
  const { host, item, button, onReplyTo } = await open()
  const names = ROWS.map((r) => [r.id, button(r.id)?.getAttribute('aria-label')]).filter(([, name]) => name)
  expect(Object.fromEntries(names)).toEqual({ note: 'Reply to impl-1', finding: 'Reply to impl-1', person: 'Reply to ana', cut: `Reply to ${LONG}`, answer: 'Reply to ana' })
  expect(button('note')!.nextElementSibling).toBe(item('note').querySelector('[data-testid="entry-menu"]'))
  // The question's own Reply, and the finding's Resolve and Decline, stay.
  expect([...host.querySelectorAll('[data-testid="entry-reply"]')]).toEqual([item('question').querySelector('[data-testid="entry-reply"]')])
  expect(item('finding').querySelector('[data-testid="entry-actions"]')!.textContent).toBe('ResolveDecline…')
  for (const id of ['finding', 'cut']) act(() => button(id)!.click())
  expect(told(onReplyTo)).toEqual(['finding: impl-1', `cut: ${LONG}`])
})

it('is the key r on the focused entry too, and an open question’s r still answers it', async () => {
  const { item, key, onReply, onReplyTo } = await open()
  const did: Record<string, boolean> = {}
  for (const r of ROWS) {
    act(() => item(r.id).focus())
    did[r.id] = key()
    await settle()
  }
  expect(Object.keys(did).filter((id) => did[id])).toEqual(['note', 'finding', 'person', 'cut', 'question', 'answer'])
  expect(told(onReplyTo)).toEqual(['note: impl-1', 'finding: impl-1', 'person: ana', `cut: ${LONG}`, 'answer: ana'])
  expect(onReply.mock.calls.map(([r]) => (r as EntryRow).id)).toEqual(['question'])
})

it('is not there for one who may not write', async () => {
  const { host, item, key, onReplyTo } = await open(false)
  expect(host.querySelector('[data-testid="entry-reply-to"]')).toBeNull()
  act(() => item('note').focus())
  expect(key()).toBe(false)
  expect(onReplyTo).not.toHaveBeenCalled()
})

it('is not in the head of an answer that waits on the viewer, whose own Reply is under it; r still replies', async () => {
  const { item, button, key, onReplyTo } = await open(true, new Set(['answer']))
  expect(button('answer')).toBeNull()
  expect(button('note')).not.toBeNull()
  act(() => item('answer').focus())
  expect(key()).toBe(true)
  expect(told(onReplyTo)).toEqual(['answer: ana'])
})
