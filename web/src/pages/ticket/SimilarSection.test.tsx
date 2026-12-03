// @vitest-environment jsdom
// The ticket page's Similar section (R425, option B): ticket.similar for the
// ticket, its possible and stronger rows less a pair someone dismissed; a pair
// judged distinct stays, marked with who said so (R439). Each has Open and,
// for a writer, Not related (similar.dismiss), which takes the row away. An
// arc or a design document is marked by its kind (R414). With no row to
// show, an open ticket's reads None found and a closed one's is not drawn
// (R453). The ranking is read again when the
// ticket's title, labels or signals change, and not for a move.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
import { clearCache } from '../../api/useApi'
import { ToastProvider } from '../../ui/Toast'
import { ranksOf, SimilarSection } from './SimilarSection'

let rows: unknown[] = []
let refuse: ProblemDoc | undefined
const post = vi.fn(async (path: string, ..._a: unknown[]): Promise<{ data: unknown }> => {
  if (path.endsWith('/dismiss')) {
    if (refuse) throw new ApiError(refuse)
    return { data: { ticket: { key: 'PA-5', version: 2 }, dismissed: 'PA-3', event_seq: 41 } }
  }
  return { data: { rows, as_of_seq: 40 } }
})
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (p: string, ...a: unknown[]) => post(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

beforeEach(() => {
  clearCache()
  post.mockClear()
  refuse = undefined
  rows = [
    { key: 'PA-4', title: 'Checkout flow: wrong total when a discount code and a gift card are both applied', state: 'in-progress', type: 'bug', kind: 'ticket', score: 88, why: ['same error fingerprint', 'test TestCheckoutTotals', 'path checkout/totals.go'] },
    { key: 'PA-6', title: 'Gift card refunds', state: 'ready', type: 'task', kind: 'ticket', score: 61, why: ['words gift, card'], judged: 'distinct, impl-2' },
    { key: 'PA-8', title: 'Gift card totals on receipts', state: 'ready', type: 'task', kind: 'ticket', score: 58, why: ['words gift, card'], judged: 'dismissed, lead' },
    { key: 'PA-3', title: 'Gift card balance shows the old amount after a refund', state: 'ready', type: 'task', kind: 'ticket', score: 47, why: ['words gift, card'] },
    { key: 'DOC-2', title: 'Checkout totals design', state: 'open', type: 'design', kind: 'design', score: 42, why: ['path checkout/totals.go'] },
    { key: 'PA-2', title: 'Discount codes round totals the wrong way', state: 'ready', type: 'task', kind: 'ticket', score: 22, why: ['words discount'] },
  ]
})
const merged = vi.fn()
let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
  document.body.innerHTML = ''
})

async function mount(canWrite = true, open = true) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <SimilarSection ticket="PA-5" ws="PA" version={3} ranks={ranksOf({ title: 'Gift card totals', labels: null })} canWrite={canWrite} onMerged={open ? merged : undefined} />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  await act(async () => {
    for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0))
  })
  unmount = () => act(() => root.unmount())
  return host
}

const keys = (host: ParentNode) => [...host.querySelectorAll('[data-testid="similar-row"]')].map((r) => r.getAttribute('data-key'))
const button = (root: ParentNode, words: string) => [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === words)

it('asks for the ticket’s similar ones and draws the possible and stronger rows, less a pair someone dismissed', async () => {
  const host = await mount()
  expect(post).toHaveBeenCalledWith('/v1/workspaces/{ws}/similar', { params: { path: { ws: 'PA' } }, body: { for: 'PA-5', limit: 10 } })
  const section = host.querySelector('[data-testid="similar-section"]')!
  expect(section.querySelector('h2')?.textContent).toMatch(/^Similar/)
  expect(keys(section)).toEqual(['PA-4', 'PA-6', 'PA-3', 'DOC-2'])
  // Judged distinct, it stays, marked with who said so, and a person may still dismiss it (R439).
  const distinct = section.querySelector('[data-key="PA-6"]')!
  expect(distinct.querySelector('[data-testid="similar-distinct"]')?.textContent).toBe('Not a duplicate, said impl-2')
  expect(button(distinct, 'Not related')).toBeDefined()
  expect(section.querySelector('[data-key="PA-4"] [data-testid="similar-distinct"]')).toBeNull()
  const first = section.querySelector('[data-key="PA-4"]')!
  expect(first.textContent).toContain('Strong match')
  expect(first.textContent).toContain('Same error · test TestCheckoutTotals · checkout/totals.go')
  expect(first.querySelector('a[href="/t/PA-4"]')?.getAttribute('target')).toBeNull()
  expect(section.querySelector('[data-key="PA-3"]')!.textContent).toContain('Possible')
  expect(section.querySelector('[data-key="DOC-2"] [data-testid="similar-kind"]')?.textContent).toBe('Design document')
  expect(button(first, 'Open')).toBeUndefined()
  expect([...first.querySelectorAll('a')].map((a) => a.textContent?.trim())).toContain('Open')
})

it('Not related dismisses the pair and takes the row away', async () => {
  const host = await mount()
  await act(async () => button(host.querySelector('[data-key="PA-3"]')!, 'Not related')!.click())
  await act(async () => {
    for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0))
  })
  expect(post).toHaveBeenCalledWith('/v1/tickets/{key}/similar/dismiss', { params: { path: { key: 'PA-5' } }, body: { other: 'PA-3' } })
  expect(keys(host)).toEqual(['PA-4', 'PA-6', 'DOC-2'])
  expect(document.body.textContent).toContain('PA-3 won’t be suggested with PA-5 again.')
})

it('keeps the row and says why when Not related is refused', async () => {
  refuse = { type: 'about:blank', title: 'Not found', status: 404, code: 'not_found', detail: 'PA-3 was not found.' } as ProblemDoc
  const host = await mount()
  await act(async () => button(host.querySelector('[data-key="PA-3"]')!, 'Not related')!.click())
  await act(async () => {
    for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0))
  })
  expect(keys(host)).toEqual(['PA-4', 'PA-6', 'PA-3', 'DOC-2'])
  expect(document.body.textContent).toContain('PA-3 was not found.')
})

it('offers a viewer Open alone', async () => {
  const host = await mount(false)
  expect(keys(host)).toEqual(['PA-4', 'PA-6', 'PA-3', 'DOC-2'])
  expect(button(host, 'Not related')).toBeUndefined()
})

it('with no row possible or stronger, reads None found on an open ticket, with Mark as duplicate of… for a writer; a closed ticket’s is not drawn', async () => {
  rows = [{ key: 'PA-2', title: 'Discount codes round totals the wrong way', state: 'ready', type: 'task', kind: 'ticket', score: 22, why: ['words discount'] }]
  let host = await mount()
  const section = host.querySelector('[data-testid="similar-section"]')!
  expect(section.querySelector('h2')?.textContent).toBe('Similar')
  expect(section.querySelector('[data-testid="similar-none"]')?.textContent).toBe('None found')
  expect(keys(section)).toEqual([])
  expect(section.querySelector('[data-testid="similar-merge"]')?.textContent).toBe('Mark as duplicate of…')
  unmount?.()
  host = await mount(false)
  expect(host.querySelector('[data-testid="similar-none"]')?.textContent).toBe('None found')
  expect(host.querySelector('[data-testid="similar-merge"]')).toBeNull()
  unmount?.()
  host = await mount(true, false)
  expect(host.querySelector('[data-testid="similar-section"]')).toBeNull()
})

it('has Mark as duplicate of… in its head for a writer, opening the merge dialog with its rows’ tickets', async () => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  const host = await mount()
  const head = host.querySelector('[data-testid="similar-section"] [data-testid="similar-merge"]') as HTMLButtonElement
  expect(head.textContent).toBe('Mark as duplicate of…')
  act(() => head.click())
  const of = document.querySelector<HTMLSelectElement>('[data-testid="merge-of"]')!
  // PA-8 was dismissed and DOC-2 is a design document: neither is offered.
  expect([...of.options].map((o) => o.value)).toEqual(['PA-4', 'PA-6', 'PA-3', '_other'])
  unmount?.()
  document.body.innerHTML = ''
  const viewer = await mount(false)
  expect(viewer.querySelector('[data-testid="similar-merge"]')).toBeNull()
})

it('reads the ranking again when the title, labels or signals change, and not for a move, which changes the version alone', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  unmount = () => act(() => root.unmount())
  const draw = async (version: number, t: Parameters<typeof ranksOf>[0]) => {
    await act(async () =>
      root.render(
        <MemoryRouter>
          <ToastProvider>
            <SimilarSection ticket="PA-5" ws="PA" version={version} ranks={ranksOf(t)} canWrite onMerged={merged} />
          </ToastProvider>
        </MemoryRouter>,
      ),
    )
    await act(async () => {
      for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0))
    })
  }
  await draw(3, { title: 'Gift card totals', labels: ['checkout'] })
  expect(post).toHaveBeenCalledTimes(1)
  // Approved: the version moves on, and nothing the ranking reads changed.
  await draw(4, { title: 'Gift card totals', labels: ['checkout'] })
  expect(post).toHaveBeenCalledTimes(1)
  expect(keys(host)).toEqual(['PA-4', 'PA-6', 'PA-3', 'DOC-2'])
  await draw(5, { title: 'Gift card totals on receipts', labels: ['checkout'] })
  expect(post).toHaveBeenCalledTimes(2)
  await draw(6, { title: 'Gift card totals on receipts', labels: ['checkout', 'receipts'] })
  expect(post).toHaveBeenCalledTimes(3)
  await draw(7, { title: 'Gift card totals on receipts', labels: ['checkout', 'receipts'], signals: { paths: ['checkout/receipt.go'] } })
  expect(post).toHaveBeenCalledTimes(4)
  await draw(8, { title: 'Gift card totals on receipts', labels: ['checkout', 'receipts'], signals: { paths: ['checkout/receipt.go'] }, signal_counts: { tests: 1 } })
  expect(post).toHaveBeenCalledTimes(5)
})
