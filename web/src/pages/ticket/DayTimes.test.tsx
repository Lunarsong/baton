// @vitest-environment jsdom
// BAT-90: every time on a ticket gives its day when it is not today
// ("Wed 14:24" within the week, "10 Nov" before), with no-break spaces so a
// line never breaks inside it: an entry's menu (its title, the Mark
// answered hint, the This answers toast), an entry's names and its code
// blocks' place, a wait's "since" and a progress note's "Quiet until".
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { components } from '../../api/schema'
import type { EntryRow, EntryView } from '../../api/types'
import { entryName, evidenceName } from '../../lib/entries'
import { EntryMenu } from './EntryMenu'
import { ProgressNotes } from './ProgressPanel'
import { EntryCard, type CardProps } from './Stream'
import { WholeWords } from './WaitsBlock'

const post = vi.fn(async (..._args: unknown[]) => ({ data: { entry: {} }, response: { ok: true, status: 200 } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a) } }
})
const whole = vi.fn(async (_key: string, _id: string): Promise<EntryView> => ({}) as EntryView)
const since = vi.fn(async (_key: string, _id: string): Promise<EntryRow[]> => [])
const asks = vi.fn(async (_key: string): Promise<EntryRow[]> => [])
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const none = { data: { members: [] }, loading: false }
  return { ...real, getEntry: (k: string, id: string) => whole(k, id), entriesSince: (k: string, id: string) => since(k, id), openQuestions: (k: string) => asks(k), useMembers: () => none }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => session.me }
})
const toast = vi.fn()
vi.mock('../../ui/Toast', async (orig) => ({ ...((await orig()) as Record<string, unknown>), useToast: () => toast }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver
})

// Friday 20 Nov 2026, 15:00, local time.
const now = new Date(2026, 10, 20, 15, 0).getTime()
const wed = new Date(2026, 10, 18, 14, 24).getTime()
const tenth = new Date(2026, 10, 10, 9, 5).getTime()
const sun = new Date(2026, 10, 22, 9, 30).getTime()

let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(now)
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  vi.useRealTimers()
  post.mockClear()
  toast.mockClear()
})

// A code block is named by its place only when it scrolls sideways.
const wide = () => {
  Object.defineProperty(HTMLPreElement.prototype, 'scrollWidth', { configurable: true, get: () => 500 })
  cleanup.push(() => delete (HTMLPreElement.prototype as { scrollWidth?: number }).scrollWidth)
}

async function mount(el: React.ReactNode): Promise<HTMLElement> {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter>{el}</MemoryRouter>))
  await act(async () => undefined)
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const row = (id: string, seq: number, author: string, type: string, excerpt: string, at: number, state = 'current'): EntryRow =>
  ({ id, seq, author, author_kind: author === 'lead' ? 'human' : 'agent', type, state, excerpt, created_at: at, version: 1 }) as unknown as EntryRow
const qRow: EntryRow = { ...row('e_q', 3, 'lead', 'question', 'What is the exact command?', wed, 'open'), addressee: 'impl-2' }
const question = {
  id: 'e_q',
  type: 'question',
  state: 'open',
  version: 4,
  body: 'What is the exact command?',
  created: { seq: 3, by: { handle: 'lead' } },
  moves: [{ to: 'answered', who_can: { actors: ['lead', 'impl-2'] }, needs: ['answer'] }],
} as unknown as EntryView
const viewer = (handle: string) => ({ handle, access: 'member', roles: [] }) as never

describe('an entry’s menu', () => {
  it('titles the entry with its author and day', async () => {
    const done = row('e_done', 6, 'impl-2', 'status', 'Done.', tenth)
    whole.mockResolvedValue({ id: 'e_done', type: 'status', state: 'current', version: 1, body: 'Done.', created: { seq: 6, by: { handle: 'impl-2' } }, moves: [] } as unknown as EntryView)
    await mount(<EntryMenu ticket="PA-31" row={done} viewer={viewer('lead')} rows={[]} onDone={() => undefined} onClose={() => undefined} />)
    expect(document.body.textContent).toContain('Status by impl-2 · 10\u00a0Nov')
  })

  it('names the one asked’s own entry since in Mark answered’s hint, by its day', async () => {
    whole.mockResolvedValue(question)
    since.mockResolvedValue([row('e_done', 6, 'impl-2', 'status', 'Done.', wed)])
    await mount(<EntryMenu ticket="PA-31" row={qRow} viewer={viewer('impl-2')} rows={[qRow]} onDone={() => undefined} onClose={() => undefined} />)
    expect(document.body.textContent).toContain('With your status of Wed\u00a014:24, or another entry since')
  })

  it('says the question’s day in the toast when This answers marks it answered', async () => {
    const done = row('e_done', 6, 'impl-2', 'status', 'Done.', now)
    asks.mockResolvedValue([qRow])
    whole.mockImplementation(async (_k, id) => (id === 'e_q' ? question : ({ id, type: 'status', state: 'current', version: 1, body: 'Done.', created: { seq: 6, by: { handle: 'impl-2' } }, moves: [] } as unknown as EntryView)))
    const host = await mount(<EntryMenu ticket="PA-31" row={done} viewer={viewer('lead')} rows={[]} onDone={() => undefined} onClose={() => undefined} />)
    const item = host.ownerDocument.querySelector<HTMLButtonElement>('[data-item="answers:e_q"]')!
    await act(async () => item.click())
    expect(toast).toHaveBeenCalledWith('Your question of Wed\u00a014:24 answered by this status.', 'success')
  })
})

describe('an entry’s names', () => {
  it('names an entry, and a piece of evidence by its key, with the day', () => {
    expect(entryName(row('e_1', 1, 'impl-2', 'note', '', wed), now)).toBe('the note of Wed\u00a014:24')
    expect(entryName(row('e_1', 1, 'impl-2', 'note', '', tenth), now)).toBe('the note of 10\u00a0Nov')
    expect(evidenceName({ ...row('e_2', 2, 'impl-2', 'evidence', '', wed), evidence_key: 'email-snapshots' }, now)).toBe('email-snapshots of Wed\u00a014:24')
    expect(evidenceName(row('e_3', 3, 'impl-2', 'handoff', '', tenth), now)).toBe('the hand-off of 10\u00a0Nov')
  })

  it('places an entry card’s code block by the entry’s day', async () => {
    wide()
    const note = { ...row('e_c', 4, 'impl-2', 'note', '```\nmake check\n```', wed), truncated: false } as EntryRow
    const props: CardProps = { ticket: 'PA-7', row: note, answers: [], canWrite: false, focused: false, showAll: false, onShowAll: () => {}, onFocus: () => {}, onReply: () => {}, onMenu: () => {}, onGo: () => {}, nameOf: () => undefined, evidenceOf: () => undefined, listRefs: [] }
    const host = await mount(<EntryCard {...props} />)
    expect(host.querySelector('pre')?.getAttribute('aria-label')).toBe('note of Wed\u00a014:24, code block 1: make check')
  })
})

describe('a wait and a progress note', () => {
  it('says since when a wait runs, by its day', async () => {
    const w = { ticket: 'PA-7', kind: 'actor', owed_by: { party: 'impl-2' }, added: { at: wed, by: { handle: 'lead' } } } as never
    const host = await mount(<WholeWords w={w} viewer={{ handle: 'lead', roles: [] }} now={now} />)
    expect(host.textContent).toContain('since Wed\u00a014:24, ')
  })

  it('says until when a note is quiet, by its day', async () => {
    type SnapshotClaim = components['schemas']['SnapshotClaim']
    const claim = { active: null, last: null, progress_count: 1, progress: [{ at: now - 60_000, claim: 'c_1', note: 'Running the suite.', quiet_until: sun }] } as unknown as SnapshotClaim
    const host = await mount(<ProgressNotes claim={claim} now={now} />)
    expect(host.querySelector('[data-testid="progress-quiet"]')?.textContent).toBe('Quiet until Sun\u00a009:30: ')
  })
})
