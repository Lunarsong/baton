// @vitest-environment jsdom
// The Dashboard's unread Check (R225) across page reads: what Retry or the
// automatic reads read belongs to the spell the section was unread and to
// the filter it was read under; a later busy spell, or a busy read under a
// new filter, shows as loading, never those rows.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CheckRow, NeedsGet, NeedsSection } from '../api/types'
import { ToastProvider } from '../ui/Toast'
import { NeedsPage } from './Needs'

let read: NeedsGet
// A later read of the page, as the feed brings one.
let push: (r: NeedsGet) => void = () => {}
// One section read alone: { once: true } is an automatic read's, none Retry's.
let section: (q: { section: string }, opts?: { once?: boolean; long?: boolean }) => Promise<NeedsSection | undefined>
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const { useEffect, useState } = await import('react')
  // Each filter is its own read, arriving after the page's first effects, as a fetched one does.
  const useNeeds = (q: { workspace?: string; urgency?: string }) => {
    const key = `${q.workspace ?? ''}|${q.urgency ?? ''}`
    const [got, setGot] = useState<{ key: string; data: NeedsGet }>()
    push = (data) => setGot({ key, data })
    useEffect(() => setGot({ key, data: read }), [key])
    return { data: got?.key === key ? got.data : undefined }
  }
  return {
    ...real,
    useNeeds,
    needsSection: (q: { section: string }, opts?: { once?: boolean; long?: boolean }) => section(q, opts),
    useNeedsSection: () => ({}),
    useConfig: () => ({}),
    useTicket: () => ({}),
    useMembers: () => ({}),
    useTeamMembers: () => ({}),
  }
})
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useSession: () => ({ me: { person: { handle: 'lead', kind: 'human', version: 3, needs_group: 'kind' }, memberships: [] }, membership: () => undefined, isAdmin: () => false, refresh: async () => {} }) }
})
vi.mock('../lib/listFeed', () => ({ ListFeed: class { run = () => new Promise(() => {}); stop = () => {} } }))
vi.mock('../lib/feed', async (orig) => ({ ...((await orig()) as object), watchNetwork: () => () => {}, stopOnPageHide: () => () => {} }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('fetch', () => new Promise(() => {}))
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const check = (what: string) => ({ id: what, source: 'reply', at: 0, workspace: 'PA', ticket: 'PA-6', ticket_type: 'task', state: 'in-progress', what }) as CheckRow
const sec = (name: 'check' | 'fyi', ...checks: CheckRow[]): NeedsSection => ({ section: name, count: checks.length, more: 0, checks })
const busy = new Error('busy')
/** A read of the page; busy leaves Check's part, Check and FYI, unread. */
function page(o: { unread?: boolean; check?: CheckRow[] } = {}): NeedsGet {
  return {
    counts: { total: 1, fyi: 0, asked: 0, check: o.check?.length ?? 0 } as NeedsGet['counts'],
    unread: o.unread ? ['check', 'fyi'] : undefined,
    sections: [
      { section: 'decide', count: 1, more: 0, rows: [{ section: 'decide', kind: 'decision', object: 'PA-D1', ticket: 'PA-6', workspace: 'PA', what: 'Should it?', since: 0, for: 'lead' }] },
      { section: 'check', count: o.check?.length ?? 0, more: 0, checks: o.check ?? [] },
      { section: 'fyi', count: 0, more: 0, checks: [] },
    ],
  } as unknown as NeedsGet
}

async function draw(): Promise<HTMLElement> {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  await act(async () => root.render(<MemoryRouter><ToastProvider><NeedsPage /></ToastProvider></MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}
const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))
const checkOf = (el: HTMLElement) => el.querySelector<HTMLElement>('[data-testid="needs-section"][data-section="check"]')

describe('the Dashboard’s unread Check across page reads (R225)', () => {
  it('drops what Retry read once a page read reads Check, so the next busy spell shows as loading, not those rows', async () => {
    section = async (q, opts) => {
      if (opts?.once) throw busy
      return sec(q.section as 'check', check('Retry read this.'))
    }
    read = page({ unread: true })
    const el = await draw()
    expect(checkOf(el)?.querySelector('[data-testid="needs-reading"]')).not.toBeNull()
    // The automatic reads all fail: the warning and Retry, which reads Check.
    await pass(31_000)
    await act(async () => checkOf(el)?.querySelector<HTMLButtonElement>('[data-testid="needs-retry"]')?.click())
    expect(checkOf(el)?.textContent).toContain('Retry read this.')
    // A page read reads Check; the next one leaves it out again.
    await act(async () => push(page({ check: [check('The page read this.')] })))
    expect(checkOf(el)?.textContent).toContain('The page read this.')
    await act(async () => push(page({ unread: true })))
    expect(checkOf(el)?.textContent).not.toContain('Retry read this.')
    expect(checkOf(el)?.querySelector('[data-testid="needs-reading"]')).not.toBeNull()
  })

  it('drops what a Retry still running brings back after a page read read Check', async () => {
    let answer: (s: NeedsSection) => void = () => {}
    section = (_q, opts) => (opts?.once ? Promise.reject(busy) : new Promise((r) => (answer = r)))
    read = page({ unread: true })
    const el = await draw()
    await pass(31_000)
    await act(async () => checkOf(el)?.querySelector<HTMLButtonElement>('[data-testid="needs-retry"]')?.click())
    // The page reads Check while Retry still runs; Retry answers after.
    await act(async () => push(page({ check: [check('The page read this.')] })))
    await act(async () => answer(sec('check', check('Retry read this late.'))))
    await act(async () => push(page({ unread: true })))
    expect(checkOf(el)?.textContent).not.toContain('Retry read this late.')
    expect(checkOf(el)?.querySelector('[data-testid="needs-reading"]')).not.toBeNull()
  })

  it('drops what an automatic read read under the old filter, so a busy read under the new one shows as loading, not those rows', async () => {
    section = async (q) => sec(q.section as 'check', check('Read under any urgency.'))
    read = page({ unread: true })
    const el = await draw()
    await pass(2_100)
    expect(checkOf(el)?.textContent).toContain('Read under any urgency.')
    // A new filter, whose read the busy server also leaves Check out of.
    section = async () => {
      throw busy
    }
    read = page({ unread: true })
    const urgency = el.querySelector<HTMLSelectElement>('select[data-testid="needs-urgency"]')!
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value')!.set!.call(urgency, 'high')
      urgency.dispatchEvent(new Event('change', { bubbles: true }))
    })
    await pass(0)
    expect(el.querySelector<HTMLSelectElement>('select[data-testid="needs-urgency"]')?.value).toBe('high')
    expect(checkOf(el)?.getAttribute('data-unread')).toBe('true')
    expect(checkOf(el)?.querySelector('[data-testid="needs-reading"]')).not.toBeNull()
    expect(checkOf(el)?.textContent).not.toContain('Read under any urgency.')
  })
  it('drops what Retry read of You asked once a page read reads it, so the next busy spell offers Retry again, not those rows', async () => {
    section = async (q) => {
      if (q.section !== 'asked') throw busy
      return { section: 'asked', count: 1, more: 0, rows: [{ section: 'asked', kind: 'question', object: 'PA-Q1', ticket: 'PA-6', workspace: 'PA', what: 'Retry read this question.', since: 0, for: 'builder' }] } as unknown as NeedsSection
    }
    const withAnswer = (unread: boolean): NeedsGet => {
      const r = page() as unknown as { unread?: string[]; sections: unknown[] }
      r.unread = unread ? ['asked'] : undefined
      r.sections.push({ section: 'answer', count: 1, more: 0, rows: [{ section: 'answer', kind: 'question', object: 'PA-Q2', ticket: 'PA-6', workspace: 'PA', what: 'Which one?', since: 0, for: 'lead' }], asked: [] })
      return r as unknown as NeedsGet
    }
    read = withAnswer(true)
    const el = await draw()
    const line = () => el.querySelector('[data-testid="needs-asked-unread"]')
    expect(line()).not.toBeNull()
    await act(async () => line()?.querySelector<HTMLButtonElement>('[data-testid="needs-asked-retry"]')?.click())
    await pass(1)
    expect(line()).toBeNull()
    expect(el.querySelector('[data-testid="needs-asked"]')).not.toBeNull()
    // A page read reads You asked; the next one leaves it out again.
    await act(async () => push(withAnswer(false)))
    await act(async () => push(withAnswer(true)))
    expect(line()).not.toBeNull()
    expect(el.querySelector('[data-testid="needs-asked"]')).toBeNull()
  })
})

describe('the Dashboard with Review left unread', () => {
  const review = (el: HTMLElement) => el.querySelector<HTMLElement>('[data-testid="needs-section"][data-section="review"]')
  it('shows the rest, says it is reading Review, and reads it again by itself with the longer time', async () => {
    const asked: [string, object | undefined][] = []
    let answer: (s: NeedsSection) => void = () => {}
    section = (q, opts) => {
      asked.push([q.section, opts])
      return new Promise((ok) => (answer = ok))
    }
    read = page()
    read.unread = ['review']
    read.sections?.push({ section: 'review', count: 0, more: 0, rows: [] })
    const el = await draw()
    expect(el.textContent).toContain('Should it?')
    expect(review(el)?.querySelector('[data-testid="needs-reading"]')?.textContent).toContain('Reading Review…')
    await pass(2_000)
    expect(asked).toEqual([['review', { once: true, long: true }]])
    // Half a minute of a busy server's reading, its wait for a turn before it.
    await pass(55_000)
    expect(review(el)?.querySelector('[data-testid="needs-unread"]')).toBeNull()
    await act(async () => answer({ section: 'review', count: 1, more: 0, rows: [{ section: 'review', kind: 'review', object: 'PA-7', ticket: 'PA-7', workspace: 'PA', what: 'Checkout flow', state: 'in-review', since: 0, for: 'lead' }] } as unknown as NeedsSection))
    expect(review(el)?.textContent).toContain('Checkout flow')
    await pass(60_000)
    expect(asked).toHaveLength(1)
    expect(review(el)?.querySelector('[data-testid="needs-unread"]')).toBeNull()
  })
  it('says it was not read, with Retry, once its automatic reads failed', async () => {
    const asked: string[] = []
    section = async (q) => {
      asked.push(q.section)
      throw busy
    }
    read = page()
    read.unread = ['review']
    read.sections?.push({ section: 'review', count: 0, more: 0, rows: [] })
    const el = await draw()
    await pass(23_000)
    expect(asked).toEqual(['review', 'review', 'review'])
    expect(review(el)?.querySelector('[data-testid="needs-unread"]')?.textContent).toContain('Review Not read in time: the server is busy.')
    expect(review(el)?.querySelector('[data-testid="needs-retry"]')).not.toBeNull()
  })
})
