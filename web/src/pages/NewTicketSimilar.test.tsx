// @vitest-environment jsdom
// New ticket's Similar tickets (R425, option B): while a person writes, a
// debounced ticket.similar on the draft fills a column beside the form at
// desktop widths, and one line under the title below them. Add my report to
// it sends duplicate_of and files nothing, and clears when its row leaves the
// panel (R439); Related sends relates_to, 5 at most, and follows its row the
// same way (R441). It never
// blocks: people are never refused (R413). An arc is marked by its kind and
// never takes a report (R414). The workspace's human_create off hides it.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ToastProvider } from '../ui/Toast'
import { NewTicketPage } from './NewTicket'
import { SIMILAR_WAIT } from './NewTicketSimilar'

const similarRows = [
  { key: 'PA-4', title: 'Checkout flow: wrong total when a discount code and a gift card are both applied', state: 'in-progress', type: 'bug', kind: 'ticket', score: 91, why: ['words gift, card, discount, total'] },
  { key: 'PA-5', title: 'Checkout total wrong with gift card after discount', state: 'ready', type: 'task', kind: 'ticket', score: 74, why: ['words gift, card, discount'] },
  { key: 'PA-7', title: 'Gift card checkout rework', state: 'shaping', type: 'arc', kind: 'arc', score: 52, why: ['words gift, card'] },
  { key: 'PA-3', title: 'Gift card balance shows the old amount after a refund', state: 'ready', type: 'task', kind: 'ticket', score: 44, why: ['words gift, card'] },
  { key: 'PA-2', title: 'Discount codes round totals the wrong way', state: 'ready', type: 'task', kind: 'ticket', score: 21, why: ['words discount'] },
]
/** What ticket.similar answers now. */
let rowsNow: { key: string; score: number; kind: string; [k: string]: unknown }[] = similarRows
let created: Record<string, unknown> = { ticket: { key: 'PA-9', version: 1 } }
const post = vi.fn(async (path: string, ..._a: unknown[]) => (path.endsWith('/similar') ? { data: { rows: rowsNow, as_of_seq: 40 } } : { data: created }))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (p: string, ...a: unknown[]) => post(p, ...a), PATCH: vi.fn(), GET: vi.fn() } }
})
let similar: Record<string, unknown> | undefined
const config = () => ({ workflow: { initial: 'triage', states: [{ name: 'triage' }, { name: 'in-progress', label: 'In progress' }], transitions: [] }, types: ['task'], priorities: ['normal'], fields: {}, ...(similar ? { similar } : {}) })
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: { config: config(), arc_workflow_effective: { states: [{ name: 'shaping', label: 'Shaping' }] } }, loading: false }), useMembers: () => ({ data: { members: [] } }) }
})
vi.mock('./Templates', () => ({ useTemplates: () => ({ data: { templates: [] } }), templateName: (k: string) => k }))
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let wide = true
let cleanup: (() => void)[] = []
beforeEach(() => {
  wide = true
  similar = undefined
  rowsNow = similarRows
  created = { ticket: { key: 'PA-9', version: 1 } }
  post.mockClear()
  window.matchMedia = ((q: string) => ({ matches: q.includes('min-width: 1000px') ? wide : q.includes('max-width: 699px') ? !wide : false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter initialEntries={['/w/PA/new']}>
        <ToastProvider>
          <Routes>
            <Route path="/w/:ws/new" element={<NewTicketPage />} />
            <Route path="/t/:key" element={<p data-testid="made">made</p>} />
          </Routes>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

/** Types into a field as a person does: the title is a growing text area. */
function type(el: HTMLInputElement | HTMLTextAreaElement, value: string) {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  act(() => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

const pause = (ms: number) => act(() => new Promise((r) => setTimeout(r, ms)))
const similarCalls = () => post.mock.calls.filter((c) => String(c[0]).endsWith('/similar'))
const button = (root: ParentNode, words: string) => [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === words)!
const submit = (root: ParentNode) => [...root.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => /^(Create ticket|Add my report to )/.test(b.textContent?.trim() ?? ''))!

async function typed(host: HTMLElement, title = 'Gift card total is wrong after a discount code') {
  type(host.querySelector<HTMLInputElement>('[name="title"]')!, title)
  await pause(SIMILAR_WAIT + 60)
}

describe('New ticket, Similar tickets', () => {
  it('asks once the person pauses, and draws the possible and stronger rows in a column beside the form', async () => {
    const host = mount()
    type(host.querySelector<HTMLInputElement>('[name="title"]')!, 'Gift card total')
    type(host.querySelector<HTMLInputElement>('[name="title"]')!, 'Gift card total is wrong after a discount code')
    expect(similarCalls()).toHaveLength(0)
    await pause(SIMILAR_WAIT + 60)
    expect(similarCalls()).toHaveLength(1)
    expect(similarCalls()[0]![1]).toMatchObject({ params: { path: { ws: 'PA' } }, body: { text: 'Gift card total is wrong after a discount code', limit: 5 } })
    const column = host.querySelector('[data-testid="similar-column"]')!
    expect(column.previousElementSibling?.getAttribute('data-testid')).toBe('new-ticket')
    const panel = column.querySelector('[data-testid="similar-panel"]')!
    expect(panel.querySelector('h2')?.textContent).toContain('Similar tickets')
    expect([...panel.querySelectorAll('[data-testid="similar-row"]')].map((r) => [r.getAttribute('data-key'), r.getAttribute('data-band')])).toEqual([
      ['PA-4', 'strong'],
      ['PA-5', 'strong'],
      ['PA-7', 'possible'],
      ['PA-3', 'possible'],
    ])
    const first = panel.querySelector('[data-key="PA-4"]')!
    expect(first.textContent).toContain('Strong match')
    // Its state by its label, as the board names it (BAT-75).
    expect(first.textContent).toContain('In progress')
    expect(first.textContent).toContain('Same words: gift, card, discount, total')
    expect(first.querySelector('a[href="/t/PA-4"]')?.getAttribute('target')).toBe('_blank')
    expect(host.querySelector('[data-testid="similar-line"]')).toBeNull()
  })

  it('marks an arc as a project, in people’s words (R457), and offers it no report', async () => {
    const host = mount()
    await typed(host)
    const arc = host.querySelector('[data-key="PA-7"]')!
    expect(arc.querySelector('[data-testid="similar-kind"]')?.textContent).toBe('Project')
    expect(arc.textContent, 'its state by the arc workflow’s label').toContain('Shaping')
    expect(button(arc, 'Add my report to it')).toBeUndefined()
    expect(button(arc, 'Related')).toBeDefined()
  })

  it('is one line under the title below desktop widths, which opens to the rows', async () => {
    wide = false
    const host = mount()
    await typed(host)
    expect(host.querySelector('[data-testid="similar-column"]')).toBeNull()
    const line = host.querySelector<HTMLDetailsElement>('[data-testid="similar-line"]')!
    expect(line.querySelector('summary')?.textContent).toContain('4 similar tickets · 2 strong matches')
    expect(line.open).toBe(false)
    const title = host.querySelector('[name="title"]')!.closest('[data-field]') ?? host.querySelector('[name="title"]')!.parentElement!
    expect(title.compareDocumentPosition(line) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(line.querySelectorAll('[data-testid="similar-row"]')).toHaveLength(4)
  })

  it('Add my report to it sends duplicate_of, files nothing, and opens the ticket it went to', async () => {
    const host = mount()
    await typed(host)
    act(() => button(host.querySelector('[data-key="PA-4"]')!, 'Add my report to it').click())
    expect(button(host.querySelector('[data-key="PA-4"]')!, 'Add my report to it').getAttribute('aria-pressed')).toBe('true')
    act(() => button(host.querySelector('[data-key="PA-3"]')!, 'Related').click())
    created = { ticket: { key: 'PA-4', version: 6 }, added_to: 'PA-4' }
    const send = [...host.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent?.includes('Add my report to PA-4'))!
    act(() => send.click())
    await pause(20)
    const create = post.mock.calls.find((c) => String(c[0]).endsWith('/tickets'))!
    expect((create[1] as { body: Record<string, unknown> }).body).toMatchObject({ title: 'Gift card total is wrong after a discount code', duplicate_of: 'PA-4' })
    expect((create[1] as { body: Record<string, unknown> }).body.relates_to).toBeUndefined()
    expect(host.querySelector('[data-testid="made"]')).not.toBeNull()
    expect(document.body.textContent).toContain('Your report was added to PA-4.')
  })

  it('Related files the ticket with relates_to, and pressed again takes it back', async () => {
    const host = mount()
    await typed(host)
    act(() => button(host.querySelector('[data-key="PA-3"]')!, 'Related').click())
    act(() => button(host.querySelector('[data-key="PA-5"]')!, 'Related').click())
    act(() => button(host.querySelector('[data-key="PA-5"]')!, 'Related').click())
    act(() => button(host.querySelector('[data-key="PA-4"]')!, 'Related').click())
    const send = [...host.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent?.includes('Create ticket'))!
    act(() => send.click())
    await pause(20)
    const create = post.mock.calls.find((c) => String(c[0]).endsWith('/tickets'))!
    expect((create[1] as { body: Record<string, unknown> }).body).toMatchObject({ relates_to: ['PA-3', 'PA-4'] })
    expect((create[1] as { body: Record<string, unknown> }).body.duplicate_of).toBeUndefined()
  })

  it('clears Add my report to it when its row leaves the panel, and the button reads Create ticket again (R439)', async () => {
    const host = mount()
    await typed(host)
    act(() => button(host.querySelector('[data-key="PA-4"]')!, 'Add my report to it').click())
    expect(submit(host).textContent).toBe('Add my report to PA-4')
    rowsNow = similarRows.filter((r) => r.key !== 'PA-4')
    await typed(host, 'Gift card balance is wrong after a refund')
    expect(host.querySelector('[data-key="PA-4"]')).toBeNull()
    expect(submit(host).textContent).toBe('Create ticket')
    // The choice is gone, not hidden: the row coming back does not bring it.
    rowsNow = similarRows
    await typed(host)
    expect(button(host.querySelector('[data-key="PA-4"]')!, 'Add my report to it').getAttribute('aria-pressed')).toBe('false')
    act(() => submit(host).click())
    await pause(20)
    const create = post.mock.calls.find((c) => String(c[0]).endsWith('/tickets'))!
    expect((create[1] as { body: Record<string, unknown> }).body.duplicate_of).toBeUndefined()
  })

  it('Related follows its row (R441): a key whose row left the panel is not sent, and its place is free for another', async () => {
    const row = (key: string) => ({ key, title: `Gift card total ${key}`, state: 'ready', type: 'task', kind: 'ticket', score: 60, why: ['words gift, card'] })
    const five = ['PA-11', 'PA-12', 'PA-13', 'PA-14', 'PA-15']
    rowsNow = five.map(row)
    const host = mount()
    await typed(host)
    for (const k of five) act(() => button(host.querySelector(`[data-key="${k}"]`)!, 'Related').click())
    // PA-15 leaves the panel and PA-16 comes in: PA-16's Related is taken, as four are left of the five.
    rowsNow = ['PA-11', 'PA-12', 'PA-13', 'PA-14', 'PA-16'].map(row)
    await typed(host, 'Gift card refunds go to the wrong card')
    act(() => button(host.querySelector('[data-key="PA-16"]')!, 'Related').click())
    expect(button(host.querySelector('[data-key="PA-16"]')!, 'Related').getAttribute('aria-pressed')).toBe('true')
    // The choice is gone, not hidden: PA-15 coming back is not related.
    rowsNow = ['PA-11', 'PA-12', 'PA-13', 'PA-15', 'PA-16'].map(row)
    await typed(host)
    expect(button(host.querySelector('[data-key="PA-15"]')!, 'Related').getAttribute('aria-pressed')).toBe('false')
    act(() => submit(host).click())
    await pause(20)
    const create = post.mock.calls.find((c) => String(c[0]).endsWith('/tickets'))!
    expect((create[1] as { body: Record<string, unknown> }).body.relates_to).toEqual(['PA-11', 'PA-12', 'PA-13', 'PA-16'])
  })

  it('asks nothing for a short title, and nothing when the workspace turns the panel off', async () => {
    const host = mount()
    await typed(host, 'Gift')
    expect(similarCalls()).toHaveLength(0)
    expect(host.querySelector('[data-testid="similar-panel"]')).toBeNull()
    cleanup.forEach((c) => c())
    cleanup = []
    similar = { human_create: 'off' }
    const off = mount()
    await typed(off)
    expect(similarCalls()).toHaveLength(0)
    expect(off.querySelector('[data-testid="similar-column"]')).toBeNull()
  })
})
