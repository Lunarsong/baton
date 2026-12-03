// @vitest-environment jsdom
// R400 (BAT-178, option B): a ticket's Pages line and its list, read from
// the Gallery's read; Open shows the page in the viewer's sandboxed frame
// from attachment.page_link, asked on each open; Open full screen fills
// the screen with the viewer itself, never a tab (R402); Download; a page
// withdrawn or redacted says so and the list is read again; on a phone the
// viewer is full screen with Back and Download alone.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, beforeEach, expect, it, vi } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
import { clearCache } from '../../api/useApi'
import { PagesPanel } from './PagesPanel'

const P1 = 'at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y'
const P2 = 'at_01JA6Z3E4M7Q8R2S5T6V7W8X9Z'
const row = (id: string, kind: string, state: string, more: Record<string, unknown> = {}) => ({ id, kind, state, at: 1, by: 'plan-1', filename: 'f.zip', linted: true, media_type: 'application/zip', size: 18_400, used: 0, ...more })
let rows: unknown[] = []
const get = vi.fn(async (_p: string, ..._a: unknown[]) => ({ data: { attachments: rows, total: rows.length, as_of_seq: 1, ticket: 'PA-26' } }))
const post = vi.fn(async (_p: string, ..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { url: `/pages/tok${post.mock.calls.length}/`, expires_at: Date.now() + 15 * 60_000, title: 'Checkout steps' } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (p: string, ...a: unknown[]) => get(p, ...a), POST: (p: string, ...a: unknown[]) => post(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let phone = false
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
  window.matchMedia = ((q: string) => ({ matches: phone && q.includes('max-width'), media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})
beforeEach(() => {
  rows = [
    row(P1, 'page', 'ready', { title: 'Checkout steps', files: 3, sha256: '9f86d081884c' }),
    row('at_01JA6Z3E4M7Q8R2S5T6V7W8XA0', 'image', 'ready'),
    row(P2, 'page', 'no_preview', { title: 'Order status, step by step', files: 2, size: 9_000 }),
    row('at_01JA6Z3E4M7Q8R2S5T6V7W8XA1', 'page', 'withdrawn', { title: 'Gone' }),
  ]
  document.documentElement.dataset.theme = 'dark'
  // The browser's full-screen mode, as Chromium has it: jsdom has none.
  fsEl = null
  Object.defineProperty(document, 'fullscreenEnabled', { configurable: true, value: true })
  Object.defineProperty(document, 'fullscreenElement', { configurable: true, get: () => fsEl })
  HTMLElement.prototype.requestFullscreen = vi.fn(function (this: HTMLElement) {
    fsEl = this
    document.dispatchEvent(new Event('fullscreenchange'))
    return Promise.resolve()
  })
  document.exitFullscreen = vi.fn(() => {
    fsEl = null
    document.dispatchEvent(new Event('fullscreenchange'))
    return Promise.resolve()
  })
})
let fsEl: Element | null = null
let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  unmount = undefined
  get.mockClear()
  post.mockClear()
  clearCache()
  phone = false
  vi.useRealTimers()
})

async function mount() {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<PagesPanel ticket="PA-26" />))
  unmount = () => {
    act(() => root.unmount())
    host.remove()
  }
  return host
}
const flush = () => act(async () => {})
const click = (el: Element | null | undefined) => act(async () => (el as HTMLElement).click())
const viewer = () => document.querySelector<HTMLDialogElement>('dialog[data-testid="page-viewer"]')

it('shows nothing when the ticket has no live page', async () => {
  rows = [row('at_01JA6Z3E4M7Q8R2S5T6V7W8XA0', 'image', 'ready'), row(P1, 'page', 'redacted')]
  const host = await mount()
  await flush()
  expect(host.querySelector('[data-testid="pages"]')).toBeNull()
})

it('is one closed line, Pages and its count; Show lists each page with its still or its title, its line and Open', async () => {
  const host = await mount()
  await flush()
  expect(host.querySelector('[data-testid="pages-count"]')?.textContent).toBe('2')
  const toggle = host.querySelector<HTMLButtonElement>('[data-testid="pages-toggle"]')!
  expect(toggle.textContent).toBe('Show the pages')
  expect(toggle.getAttribute('aria-expanded')).toBe('false')
  expect(host.querySelector('[data-testid="pages-list"]')).toBeNull()
  await click(toggle)
  expect(toggle.getAttribute('aria-expanded')).toBe('true')
  const items = [...host.querySelectorAll('[data-testid="pages-list"] li')]
  expect(items.map((li) => li.querySelector('b')?.textContent)).toEqual(['Checkout steps', 'Order status, step by step'])
  expect(items[0].querySelector('img')?.getAttribute('src')).toBe(`/v1/tickets/PA-26/attachments/${P1}/thumbnail?v=9f86d081884c`)
  expect(items[1].querySelector('img')).toBeNull()
  expect(items[1].querySelector('[data-testid="page-placeholder"]')?.textContent).toBe('Order status, step by step')
  expect(items[0].textContent).toContain('Interactive page · attached by plan-1 · 3 files, 18 KB')
  expect(items[1].querySelector('button')?.getAttribute('aria-label')).toBe('Open Order status, step by step')
  // A screen reader reads the title once: the placeholder, a picture of it, is aria-hidden.
  const spoken = (el: Element): string[] =>
    [...el.childNodes].flatMap((n): string[] =>
      n.nodeType === Node.TEXT_NODE ? [n.textContent!.trim()].filter(Boolean) : !(n instanceof Element) || n.getAttribute('aria-hidden') === 'true' ? [] : n.hasAttribute('aria-label') ? [n.getAttribute('aria-label')!] : spoken(n),
    )
  expect(spoken(items[1]).filter((t) => t.includes('Order status, step by step'))).toEqual(['Order status, step by step', 'Open Order status, step by step'])
  expect(get).toHaveBeenCalledTimes(1)
})

it('opens a page in the sandboxed frame from its link, with Open full screen and Download, and asks again on reopen', async () => {
  const host = await mount()
  await flush()
  await click(host.querySelector('[data-testid="pages-toggle"]'))
  await click(host.querySelector(`li[data-page="${P1}"] button`))
  await flush()
  const d = viewer()!
  expect(d.textContent).toContain('Interactive page · PA-26’s pages')
  expect(d.querySelector('h2')?.textContent).toBe('Checkout steps')
  expect(post).toHaveBeenCalledTimes(1)
  expect(post.mock.calls[0][1]).toEqual({ params: { path: { key: 'PA-26', id: P1 } } })
  const frame = d.querySelector('iframe')!
  expect(frame.getAttribute('sandbox')).toBe('allow-scripts')
  expect(frame.getAttribute('allow')).toBe('')
  expect(frame.getAttribute('referrerpolicy')).toBe('no-referrer')
  expect(frame.getAttribute('src')).toBe('/pages/tok1/#theme=dark')
  expect(frame.getAttribute('title')).toBe('Checkout steps, an interactive page')
  // Open full screen is the viewer's own: a button, never a link to the page or a new tab (R402).
  const full = d.querySelector('[data-testid="page-full-screen"]')!
  expect(full.tagName).toBe('BUTTON')
  expect(full.textContent).toBe('Open full screen')
  expect(d.querySelector('a[target="_blank"], a[href*="/pages/"]')).toBeNull()
  expect(d.querySelector('[data-testid="page-download"]')?.getAttribute('href')).toBe(`/v1/tickets/PA-26/attachments/${P1}/content?v=9f86d081884c`)
  // The line is the kit's warning notice, with its icon (R404): what a page's script can do.
  const notice = d.querySelector('[data-testid="page-notice"]')!
  expect(notice.getAttribute('data-tone')).toBe('warning')
  expect(notice.querySelector('svg')).not.toBeNull()
  expect(notice.textContent).toBe("Runs apart from your Baton session. Don't type passwords or secrets here: a page's script can send what you type to the internet.")
  expect(d.textContent).not.toContain('no network')
  await click(d.querySelector('[data-testid="viewer-close"]'))
  expect(viewer()).toBeNull()
  await click(host.querySelector(`li[data-page="${P1}"] button`))
  await flush()
  expect(post).toHaveBeenCalledTimes(2)
  expect(viewer()?.querySelector('iframe')?.getAttribute('src')).toBe('/pages/tok2/#theme=dark')
})

it('Open full screen fills the screen with the viewer’s box, the page running on in it; Leave full screen and Close end it', async () => {
  const host = await mount()
  await flush()
  await click(host.querySelector('[data-testid="pages-toggle"]'))
  await click(host.querySelector(`li[data-page="${P1}"] button`))
  await flush()
  const d = viewer()!
  const frame = d.querySelector('iframe')!
  const full = d.querySelector('[data-testid="page-full-screen"]')!
  await click(full)
  expect(HTMLElement.prototype.requestFullscreen).toHaveBeenCalledTimes(1)
  expect(fsEl).toBe(d.querySelector('[data-testid="page-box"]'))
  expect(full.textContent).toBe('Leave full screen')
  // The same frame, the same link: the page was not reloaded, and no new link was asked for.
  expect(d.querySelector('iframe')).toBe(frame)
  expect(frame.getAttribute('src')).toBe('/pages/tok1/#theme=dark')
  expect(post).toHaveBeenCalledTimes(1)
  await click(full)
  expect(document.exitFullscreen).toHaveBeenCalledTimes(1)
  expect(full.textContent).toBe('Open full screen')
  expect(viewer()).not.toBeNull()
  await click(full)
  await click(d.querySelector('[data-testid="viewer-close"]'))
  expect(fsEl).toBeNull()
  expect(viewer()).toBeNull()
})

it('offers no full screen where the browser has none', async () => {
  Object.defineProperty(document, 'fullscreenEnabled', { configurable: true, value: false })
  const host = await mount()
  await flush()
  await click(host.querySelector('[data-testid="pages-toggle"]'))
  await click(host.querySelector(`li[data-page="${P1}"] button`))
  await flush()
  expect(viewer()!.querySelector('[data-testid="page-full-screen"]')).toBeNull()
  expect(viewer()!.querySelector('iframe')?.getAttribute('src')).toBe('/pages/tok1/#theme=dark')
})

it('says a withdrawn or redacted page is gone, shows no frame, and reads the list again', async () => {
  const host = await mount()
  await flush()
  await click(host.querySelector('[data-testid="pages-toggle"]'))
  post.mockImplementationOnce(async () => {
    throw new ApiError({ status: 410, title: 'Gone', detail: 'The attachment was withdrawn.', code: 'gone' } as unknown as ProblemDoc)
  })
  await click(host.querySelector(`li[data-page="${P1}"] button`))
  await flush()
  const d = viewer()!
  expect(d.querySelector('iframe')).toBeNull()
  expect(d.querySelector('[role="alert"]')?.textContent).toBe('This page is no longer on PA-26: it was withdrawn or redacted.')
  expect(get).toHaveBeenCalledTimes(2)
})

it('shows the server’s words in place of the frame where pages open only over https, and Download still works', async () => {
  const host = await mount()
  await flush()
  await click(host.querySelector('[data-testid="pages-toggle"]'))
  // The server's words, apostrophes as it sends them (internal/attach/pages.go).
  const detail = "Interactive pages open only on a server reached over https, or on the server's own computer."
  const fix = "Download the page instead. For pages to open here, the server's operator serves Baton over https, with an https public_url; it is http://192.168.1.20:8080."
  post.mockImplementationOnce(async () => {
    throw new ApiError({ status: 403, title: 'Forbidden', detail, fix, code: 'pages_need_https' } as unknown as ProblemDoc)
  })
  await click(host.querySelector(`li[data-page="${P1}"] button`))
  await flush()
  const d = viewer()!
  expect(d.querySelector('iframe')).toBeNull()
  expect(d.querySelector('[data-testid="page-failed"]')?.textContent).toBe(`${detail} ${fix}`)
  expect(d.querySelector('[data-testid="page-notice"]')).toBeNull()
  expect(d.querySelector('[data-testid="page-download"]')?.getAttribute('href')).toBe(`/v1/tickets/PA-26/attachments/${P1}/content?v=9f86d081884c`)
  // Not gone: the list is not read again.
  expect(get).toHaveBeenCalledTimes(1)
})

it('fills a phone’s screen: Back, the title, and Download alone', async () => {
  phone = true
  const host = await mount()
  await flush()
  await click(host.querySelector('[data-testid="pages-toggle"]'))
  await click(host.querySelector(`li[data-page="${P1}"] button`))
  await flush()
  const d = viewer()!
  expect(d.querySelector('button[aria-label="Back to PA-26"]')).not.toBeNull()
  expect(d.querySelector('[data-testid="page-full-screen"]')).toBeNull()
  expect(d.querySelector('[data-testid="viewer-close"]')).toBeNull()
  expect(d.querySelector('[data-testid="page-download"]')?.getAttribute('aria-label')).toBe('Download Checkout steps')
  expect(d.querySelector('iframe')?.getAttribute('sandbox')).toBe('allow-scripts')
})
