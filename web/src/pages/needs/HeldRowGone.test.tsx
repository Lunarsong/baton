// @vitest-environment jsdom
// A decision held in its Dashboard row whose row goes while it waits, the
// page staying (BAT-217): Group by draws the rows again, or the feed drops
// the row as someone else answers. The Undo line outlives the row, so what
// waits still goes when the tab closes, and a refusal is said, the row back
// if the list has it. Two rows held at once, and StrictMode's second mount.
import { act, StrictMode, useRef, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OwedRow } from '../../api/types'
import { api } from '../../api/client'
import { undoWindowMs } from '../../lib/decisions'
import { heldDraft, sendAllHeld, sessionOver } from '../../lib/heldSend'
import { owedId } from '../../lib/needs'
import { ToastProvider } from '../../ui/Toast'
import { InPlaceContext, SentLineView, useInPlaceHost } from './inPlace'
import { OwedRowView } from './rows'

vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const d = (key: string) => ({ key, version: 4, state: 'open', kind: 'product', question: 'Which first?', options: [{ key: 'A', label: 'Code first' }, { key: 'B', label: 'Gift card first' }], recommendation: { option: 'A', reason: 'Links.' }, raised: { by: { handle: 'impl-1', kind: 'agent' }, at: 1 }, addressee: 'ines', answers: [], leanings: [] })
  const reads: Record<string, unknown> = {}
  return { ...real, useDecision: (k: string) => (reads[k] ??= { data: { decision: d(k) }, reload: async () => {} }), useConfig: () => ({ data: undefined }), useMembers: () => ({}) }
})
vi.mock('../decide/live', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const v = { handle: 'ines', human: true, access: 'admin', roles: ['owner'] }
  return { ...real, useViewer: () => v, useDelegates: () => [] }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'ines', kind: 'human' } }, membership: () => ({ access: 'admin', roles: ['owner'] }), isAdmin: () => true }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'ines' } }) }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.spyOn(api, 'GET').mockReturnValue(new Promise(() => {}) as never)
  vi.useFakeTimers()
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  // What one test holds is not the next one's.
  sessionOver()
  vi.useRealTimers()
  vi.restoreAllMocks()
})
const row = (n: string) => ({ kind: 'decision', section: 'decide', workspace: 'PA', object: n, ticket: 'PA-1', title: 'Which first?', what: 'Decide', since: 1, by: 'dev-1' }) as unknown as OwedRow
const rows = [row('PA-D1'), row('PA-D2')]
function Host({ group, list: shown }: { group: string; list: OwedRow[] }) {
  const list = useRef<HTMLDivElement>(null)
  const ip = useInPlaceHost(list)
  return (
    <>
      <SentLineView line={ip.line} said={ip.said} />
      <div ref={list}>
        <InPlaceContext.Provider value={ip.ctx}>
          <ul key={group}>{shown.map((r) => <OwedRowView key={owedId(r)} r={r} now={0} kindOf={() => 'human'} onChanged={() => {}} />)}</ul>
        </InPlaceContext.Provider>
      </div>
    </>
  )
}
function mount(strict = false) {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const root = createRoot(el)
  const W = ({ children }: { children: ReactNode }) => (strict ? <StrictMode>{children}</StrictMode> : <>{children}</>)
  const draw = (group: string, list = rows, on = true) => act(async () => root.render(<W><MemoryRouter><ToastProvider>{on && <Host group={group} list={list} />}</ToastProvider></MemoryRouter></W>))
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return { el, draw }
}
const li = (el: HTMLElement, k: string) => el.querySelector<HTMLElement>(`li[data-object="${k}"]`)
async function hold(el: HTMLElement, k: string) {
  if (li(el, k)!.querySelector('[data-open-title]')!.getAttribute('aria-expanded') !== 'true') await act(async () => li(el, k)!.querySelector<HTMLElement>('[data-testid="needs-row-link"]')!.click())
  await act(async () => li(el, k)!.querySelector<HTMLElement>('[data-testid="option"][data-option="B"]')!.click())
  await act(async () => li(el, k)!.querySelector<HTMLElement>('[data-testid="send"]')!.click())
}
const said = (el: HTMLElement) => el.querySelector('[data-testid="needs-sent"]')?.textContent
const toasts = (el: HTMLElement) => [...el.querySelectorAll('[data-testid="toast"]')].map((t) => t.textContent)
const lines = (el: HTMLElement) => [...el.querySelectorAll('[data-testid="held-words"]')].map((t) => t.textContent)
const refusal = { error: { status: 409, code: 'decision_closed', title: 'Closed', detail: 'PA-D1 is answered.', fix: '' }, response: new Response(null, { status: 409 }) }

describe('a held answer whose row goes while it waits', () => {
  it('goes when the tab closes after Group by drew the rows again', async () => {
    const post = vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    expect(said(el)).toContain('Sending PA-D1 in')
    await draw('project')
    expect(said(el)).toContain('Sending PA-D1 in')
    act(() => void window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: false })))
    expect(post).toHaveBeenCalledTimes(1)
  })
  it('its line counts on after Group by drew the rows again, then says it is going, Undo gone', async () => {
    vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await draw('project')
    await act(async () => void vi.advanceTimersByTime(undoWindowMs() - 6500))
    expect(said(el)).toContain('Sending PA-D1 in 7 s: B')
    // Counted for the eye only: a screen reader is told the start and the end.
    expect(el.querySelector('[data-testid="needs-sent-said"]')!.textContent).toContain('Sending PA-D1 in 10 s')
    await act(async () => void vi.advanceTimersByTime(6800))
    expect(said(el)).toBe('Sending PA-D1 now: B: Gift card first. It left the list.')
  })
  it('refused after Group by drew the rows again, its row is back and says why', async () => {
    vi.spyOn(api, 'POST').mockResolvedValue(refusal as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await draw('project')
    await act(async () => void vi.advanceTimersByTime(undoWindowMs() + 100))
    await act(async () => void vi.advanceTimersByTime(3000))
    expect(said(el)).toBeUndefined()
    expect(li(el, 'PA-D1')!.hidden).toBe(false)
    expect(li(el, 'PA-D1')!.dataset.open).toBe('')
    expect(li(el, 'PA-D1')!.querySelector('[data-state="closed"]')).not.toBeNull()
    expect(toasts(el)).toEqual([])
  })
  it('refused after the feed dropped its row, it is said, and the row being answered stays open', async () => {
    vi.spyOn(api, 'POST').mockResolvedValue(refusal as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await draw('kind', [rows[1]])
    expect(li(el, 'PA-D2')!.dataset.open).toBe('')
    await act(async () => void vi.advanceTimersByTime(undoWindowMs() + 100))
    expect(toasts(el).join(' ')).toContain('Not sent: PA-D1, B: Gift card first. PA-D1 is answered.')
    expect(li(el, 'PA-D2')!.dataset.open).toBe('')
  })
  it('stored after its page was left with the row already gone, a toast says so', async () => {
    vi.spyOn(api, 'POST').mockResolvedValue({ data: { unblocked: [], entries_created: [] }, response: new Response() } as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await draw('project')
    window.history.pushState(null, '', '/board')
    await draw('project', rows, false)
    await act(async () => void vi.advanceTimersByTime(undoWindowMs() + 100))
    window.history.replaceState(null, '', '/')
    expect(toasts(el).join(' ')).toContain('Sent: PA-D1, B: Gift card first.')
  })
  it('undone after Group by drew the rows again, it never goes: not by the timer, the tab or sign-out', async () => {
    const post = vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await draw('project')
    await act(async () => el.querySelector<HTMLElement>('[data-testid="needs-sent-undo"]')!.click())
    expect(said(el)).toBe('Not sent: PA-D1 is back in the list.')
    expect(li(el, 'PA-D1')!.hidden).toBe(false)
    act(() => void window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: false })))
    act(() => void sendAllHeld())
    await act(async () => void vi.advanceTimersByTime(30_000))
    expect(post).not.toHaveBeenCalled()
  })
  it('two rows held at once: each goes once, under its own decision; Undo stops only its own', async () => {
    const post = vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await act(async () => void vi.advanceTimersByTime(2000))
    await hold(el, 'PA-D2')
    await act(async () => el.querySelector<HTMLElement>('[data-testid="needs-sent-undo"]')!.click())
    await act(async () => void vi.advanceTimersByTime(30_000))
    expect(post.mock.calls.map((c) => (c as never as [string, { params: { path: { key: string } } }])[1].params.path.key)).toEqual(['PA-D1'])
    expect(new Set(post.mock.calls.map((c) => (c as never as [string, { body: { idempotency_key: string } }])[1].body.idempotency_key)).size).toBe(1)
  })
  it('its page left, it counts on with the toasts; back on the Dashboard its line has it again, its row still off the list, nothing opened', async () => {
    const post = vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await act(async () => void vi.advanceTimersByTime(2000))
    await draw('kind', rows, false)
    expect(lines(el)).toEqual(['Sending PA-D1, B: Gift card first, in 8 s.'])
    await act(async () => void vi.advanceTimersByTime(2000))
    await draw('kind')
    expect([lines(el), said(el)]).toEqual([[], expect.stringContaining('Sending PA-D1 in 6 s: B')])
    expect(li(el, 'PA-D1')!.hidden).toBe(true)
    expect(li(el, 'PA-D2')!.dataset.open).toBeUndefined()
    await act(async () => el.querySelector<HTMLElement>('[data-testid="needs-sent-undo"]')!.click())
    expect(li(el, 'PA-D1')!.dataset.open).toBe('')
    expect(li(el, 'PA-D1')!.querySelector('[data-testid="option"][data-option="B"]')!.getAttribute('data-selected') ?? li(el, 'PA-D1')!.querySelector<HTMLInputElement>('[data-testid="option"][data-option="B"] input')?.checked).toBeTruthy()
    await act(async () => void vi.advanceTimersByTime(30_000))
    expect(post).not.toHaveBeenCalled()
  })
  it('two rows held at once: the line has the newest, the toasts the one before it, each with its Undo', async () => {
    vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    const { el, draw } = mount()
    await draw('kind')
    await hold(el, 'PA-D1')
    await act(async () => void vi.advanceTimersByTime(2000))
    await hold(el, 'PA-D2')
    expect(said(el)).toContain('Sending PA-D2 in 10 s')
    expect(lines(el)).toEqual(['Sending PA-D1, B: Gift card first, in 8 s.'])
    await act(async () => el.querySelector<HTMLElement>('[data-testid="held-undo"]')!.click())
    expect(li(el, 'PA-D1')!.hidden).toBe(false)
    expect(li(el, 'PA-D2')!.hidden).toBe(true)
    expect(said(el)).toContain('Sending PA-D2 in')
    // The toast's link leads off the Dashboard, and its row's card with it: the page it opens has the words.
    expect(el.querySelector('[data-testid="held-back"]')?.getAttribute('href')).toBe('/d/PA-D1')
    expect(heldDraft<{ draft: { option: string } }>('decision:PA-D1')?.kept.draft.option).toBe('B')
  })
  it('StrictMode: one Send is one request, and Undo none', async () => {
    const post = vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    const { el, draw } = mount(true)
    await draw('kind')
    await hold(el, 'PA-D1')
    expect(post).toHaveBeenCalledTimes(0)
    await act(async () => el.querySelector<HTMLElement>('[data-testid="needs-sent-undo"]')!.click())
    act(() => void window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })))
    await act(async () => void vi.advanceTimersByTime(30_000))
    expect(post).toHaveBeenCalledTimes(0)
    act(() => void window.dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })))
    await act(async () => li(el, 'PA-D1')!.querySelector<HTMLElement>('[data-testid="send"]')!.click())
    act(() => void window.dispatchEvent(new PageTransitionEvent('pagehide', { persisted: true })))
    await act(async () => void vi.advanceTimersByTime(30_000))
    expect(post).toHaveBeenCalledTimes(1)
  })
})
