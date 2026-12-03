// @vitest-environment jsdom
// A long entry's card reads it whole (BAT-175): its row's excerpt is the
// body's start on one line, cut. A read refused for the rate (429) is sent
// once more after its retry_after. A read that still fails is never hidden:
// the card keeps the excerpt as an excerpt, its "…" and all, and says "The
// rest of this note couldn’t be read." with Retry, which reads it again.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
import type { EntryRow, EntryView } from '../../api/types'
import { EntryCard, type CardProps } from './Stream'

const whole = vi.fn<(key: string, id: string) => Promise<EntryView>>()
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const none = { data: { members: [] }, loading: false }
  return { ...real, getEntry: (k: string, id: string) => whole(k, id), useMembers: () => none }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => session.me }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
// jsdom draws no layout: the card's overflow check observes nothing.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  whole.mockReset()
  vi.useRealTimers()
})
// The rate's wait on a fake clock: a loaded host's real timers may run late.
const clock = () => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))

const BODY = ['Both drawings match at the rim.', '**The gap:** the left panel sits flush, the right one a hand in.', '**The plan:** mirror the panel that faces it.'].join('\n\n')
const row = { id: 'e_long', seq: 4, author: 'impl-2', author_kind: 'agent', type: 'note', state: 'current', excerpt: 'Both drawings match at the rim. The gap: the left', truncated: true, created_at: Date.UTC(2026, 10, 4, 13, 4), version: 1 } as unknown as EntryRow
const entry = { id: 'e_long', type: 'note', state: 'current', version: 1, body: BODY, refs: [], evidence: [], created: { seq: 4, by: { handle: 'impl-2' } } } as unknown as EntryView
const refused = (status: number, code: string, retry_after_ms?: number) => new ApiError({ type: `urn:baton:problem:${code}`, title: '', status, code, detail: '', fix: '', retryable: true, retry_after_ms } as ProblemDoc)

function render(over: Partial<CardProps> = {}) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const props: CardProps = { ticket: 'PA-7', row, answers: [], canWrite: false, focused: false, showAll: false, onShowAll: () => {}, onFocus: () => {}, onReply: () => {}, onMenu: () => {}, onGo: () => {}, nameOf: () => undefined, evidenceOf: () => undefined, listRefs: [], ...over }
  act(() =>
    root.render(
      <MemoryRouter>
        <EntryCard {...props} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const settle = () => act(async () => new Promise((ok) => setTimeout(ok, 0)))
const bodyOf = (host: HTMLElement) => host.querySelector('[data-testid="entry-body"]')!
const unread = (host: HTMLElement) => host.querySelector('[data-testid="entry-unread"]')

describe('an entry card read whole', () => {
  it('shows the entry whole, its paragraphs kept, when the read answers', async () => {
    whole.mockResolvedValue(entry)
    const host = render()
    await settle()
    expect(bodyOf(host).querySelectorAll('p')).toHaveLength(3)
    expect(bodyOf(host).textContent).not.toContain('…')
    expect(unread(host)).toBeNull()
  })

  it('reads a short entry whose excerpt joined its lines, and shows its paragraphs (BAT-80); one of one line is drawn from its row, unread', async () => {
    const short = { id: 'e_short', type: 'answer', state: 'current', version: 1, body: 'Yes.\n\nFrom the second level.', refs: [], evidence: [], created: { seq: 5, by: { handle: 'impl-2' } } } as unknown as EntryView
    whole.mockResolvedValue(short)
    const joined = { ...row, id: 'e_short', type: 'answer', excerpt: 'Yes. From the second level.', truncated: undefined, joined: true } as unknown as EntryRow
    const host = render({ row: joined })
    await settle()
    expect(whole).toHaveBeenCalledWith('PA-7', 'e_short')
    expect([...bodyOf(host).querySelectorAll('p')].map((p) => p.textContent)).toEqual(['Yes.', 'From the second level.'])
    whole.mockClear()
    const one = render({ row: { ...row, id: 'e_one', type: 'answer', excerpt: 'Yes, from the second level.', truncated: undefined } as unknown as EntryRow })
    await settle()
    expect(whole).not.toHaveBeenCalled()
    expect(bodyOf(one).textContent?.trim()).toBe('Yes, from the second level.')
  })

  it('sends a read refused for the rate once more after its retry_after, and shows it whole', async () => {
    clock()
    whole.mockRejectedValueOnce(refused(429, 'rate_limited', 300)).mockResolvedValueOnce(entry)
    const host = render()
    await pass(299)
    // Within the wait: the excerpt, and no failure yet.
    expect(whole).toHaveBeenCalledTimes(1)
    expect(unread(host)).toBeNull()
    await pass(1)
    expect(whole).toHaveBeenCalledTimes(2)
    expect(bodyOf(host).querySelectorAll('p')).toHaveLength(3)
    expect(unread(host)).toBeNull()
  })

  it('keeps the excerpt as an excerpt when the read fails, says the rest could not be read, and Retry reads it whole', async () => {
    whole.mockRejectedValueOnce(refused(503, 'busy'))
    const host = render()
    await settle()
    expect(bodyOf(host).textContent?.trim()).toBe('Both drawings match at the rim. The gap: the left…')
    expect(unread(host)?.textContent).toContain('The rest of this note couldn’t be read.')
    let answer: (e: EntryView) => void = () => {}
    whole.mockReturnValueOnce(new Promise((ok) => (answer = ok)))
    const retry = host.querySelector<HTMLButtonElement>('[data-testid="entry-retry"]')!
    expect(retry.textContent).toBe('Retry')
    retry.focus()
    await act(async () => retry.click())
    // While Retry reads, the failure stays said: the excerpt never passes for the whole.
    expect(whole).toHaveBeenCalledTimes(2)
    expect(unread(host)?.textContent).toContain('The rest of this note couldn’t be read.')
    expect(host.querySelector('[data-testid="entry-retry"]')?.getAttribute('aria-busy')).toBe('true')
    await act(async () => answer(entry))
    await settle()
    expect(bodyOf(host).querySelectorAll('p')).toHaveLength(3)
    expect(unread(host)).toBeNull()
    // Retry went with its line: the keyboard's focus is on the card, not dropped to the page.
    expect(document.activeElement).toBe(host.querySelector('[data-testid="entry"]'))
  })

  it('says a hand-off whose read fails couldn’t be read: its card shows nothing of it without the read', async () => {
    whole.mockRejectedValueOnce(refused(503, 'busy'))
    const host = render({ row: { ...row, type: 'handoff', truncated: false, excerpt: 'Stopped at the rim.' } as EntryRow })
    await settle()
    expect(host.querySelector('[data-testid="entry-body"]')).toBeNull()
    expect(unread(host)?.textContent).toMatch(/^This hand-off couldn’t be read\.Retry$/)
  })

  it('waits out a rate refusal only once: a second one is a failure', async () => {
    clock()
    whole.mockRejectedValueOnce(refused(429, 'rate_limited', 250)).mockRejectedValueOnce(refused(429, 'rate_limited', 250))
    const host = render()
    await pass(249)
    expect(whole).toHaveBeenCalledTimes(1)
    await pass(1)
    expect(whole).toHaveBeenCalledTimes(2)
    expect(unread(host)?.textContent).toContain('The rest of this note couldn’t be read.')
  })

  it('says nothing is missing when a whole entry’s read fails: a finding read only for its evidence', async () => {
    whole.mockRejectedValueOnce(refused(503, 'busy'))
    const host = render({ row: { ...row, type: 'finding', truncated: false, excerpt: 'The rim is a hand short.' } as EntryRow })
    await settle()
    expect(bodyOf(host).textContent?.trim()).toBe('The rim is a hand short.')
    expect(unread(host)).toBeNull()
  })

  it('says a joined entry’s line breaks couldn’t be read when its read fails, and Retry shows its paragraphs (BAT-80)', async () => {
    whole.mockRejectedValueOnce(refused(503, 'busy'))
    const joined = { ...row, id: 'e_short', type: 'answer', excerpt: 'Yes. From the second level.', truncated: undefined, joined: true } as unknown as EntryRow
    const host = render({ row: joined })
    await settle()
    expect([...bodyOf(host).querySelectorAll('p')].map((p) => p.textContent)).toEqual(['Yes. From the second level.'])
    expect(unread(host)?.textContent).toMatch(/^This answer’s line breaks couldn’t be read\.Retry$/)
    whole.mockResolvedValueOnce({ ...entry, id: 'e_short', type: 'answer', body: 'Yes.\n\nFrom the second level.' } as EntryView)
    await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="entry-retry"]')!.click())
    await settle()
    expect([...bodyOf(host).querySelectorAll('p')].map((p) => p.textContent)).toEqual(['Yes.', 'From the second level.'])
    expect(unread(host)).toBeNull()
  })

  it('says the rest of a joined decision’s entry couldn’t be read when its read fails: its fields come only from the read', async () => {
    whole.mockRejectedValueOnce(refused(503, 'busy'))
    const host = render({ row: { ...row, type: 'decision', excerpt: 'Which rim? Left. Right.', truncated: undefined, joined: true } as unknown as EntryRow })
    await settle()
    expect(unread(host)?.textContent).toMatch(/^The rest of this decision couldn’t be read\.Retry$/)
  })
})
