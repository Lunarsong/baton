// @vitest-environment jsdom
// R400 (BAT-178, inline): a page the text cites, `![…](attachment:at_…)`,
// that the read's refs list as a page shows its card in place, as a cited
// picture shows: its still (the page's preview.png thumbnail) when ready,
// else a placeholder with its title; its title, files and size, and Open,
// which opens it in the viewer named for the text's place. The pictures
// beside it keep their numbers; a clamped text shows a chip; a page the
// refs do not list stays as typed.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import { Markdown } from './Markdown'

const P1 = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const P2 = 'at_01JB7K2FBBBBBBBBBBBBBBBBBB'
const IMG = 'at_01JB7K2FCCCCCCCCCCCCCCCCCC'
const NOT = 'at_01JB7K2FDDDDDDDDDDDDDDDDDD'
const post = vi.fn(async (_p: string, ..._a: unknown[]) => ({ data: { url: '/pages/tok/', expires_at: Date.now() + 15 * 60_000 } }))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (p: string, ...a: unknown[]) => post(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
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
function mount(el: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const refs = [
  { id: P1, ticket: 'PA-26', kind: 'page' as const, state: 'ready' as const, filename: 'checkout-steps.zip', title: 'Checkout steps', files: 3, size: 18_400, sha256: '9f86d081884c' },
  { id: IMG, ticket: 'PA-26', kind: 'image' as const, state: 'ready' as const, filename: 'form.png', width: 800, height: 500, size: 40_000 },
  { id: P2, ticket: 'PA-26', kind: 'page' as const, state: 'no_preview' as const, filename: 'order.zip', title: 'Order status, step by step', size: 9_000 },
]
const text = `The prototype:\n\n![Checkout steps](attachment:${P1})\n\nThe form ![The form](attachment:${IMG})\n\n![Order](attachment:${P2})\n\n![Not listed](attachment:${NOT})\n`

it('shows each cited page as its card in place, its still or its title, its size and Open; the pictures keep their numbers', () => {
  const host = mount(<Markdown text={text} refs={refs} place="Section 2" />)
  const cards = [...host.querySelectorAll('[data-testid="page-card"]')]
  expect(cards.map((c) => c.getAttribute('data-page'))).toEqual([P1, P2])
  expect(cards[0].querySelector('img')?.getAttribute('src')).toBe(`/v1/tickets/PA-26/attachments/${P1}/thumbnail?v=9f86d081884c`)
  expect(cards[0].textContent).toContain('Interactive page')
  expect(cards[0].textContent).toContain('Checkout steps3 files, 18 KB')
  expect(cards[1].querySelector('img')).toBeNull()
  expect(cards[1].querySelector('[data-testid="page-placeholder"]')?.textContent).toBe('Order status, step by step')
  expect(cards[1].textContent).toContain('9 KB')
  // The page is no picture: the one picture is number 0, and nothing of a page is a picture's button.
  const shots = [...host.querySelectorAll('button[data-picture]')]
  expect(shots.map((b) => [b.getAttribute('data-picture'), b.getAttribute('data-index')])).toEqual([[IMG, '0']])
  // A page the refs do not list stays as typed and loads nothing.
  expect(host.textContent).toContain(`![Not listed](attachment:${NOT})`)
  // Nothing of the page runs in the card.
  expect(host.querySelector('iframe')).toBeNull()
  // In place: the card takes the citation's place, between the text around it, and the citation is not kept beside it.
  expect(host.querySelector(`[data-attachment="${P1}"], [data-attachment="${P2}"]`)).toBeNull()
  const at = (s: string) => host.textContent!.indexOf(s)
  expect(at('The prototype:')).toBeLessThan(at('Checkout steps'))
  expect(at('Checkout steps')).toBeLessThan(at('The form'))
})

it('opens the page in the viewer named for the text’s place', async () => {
  const host = mount(<Markdown text={text} refs={refs} place="Section 2" />)
  await act(async () => host.querySelector<HTMLButtonElement>(`[data-page="${P1}"] [data-testid="page-open"]`)!.click())
  await act(async () => {})
  const d = document.querySelector('dialog[data-testid="page-viewer"]')!
  expect(d.textContent).toContain('Interactive page · Section 2')
  expect(post.mock.calls[0][1]).toEqual({ params: { path: { key: 'PA-26', id: P1 } } })
  expect(d.querySelector('iframe')?.getAttribute('sandbox')).toBe('allow-scripts')
})

it('opens its viewer outside the text, so the text’s styles never reach it: from a card and from a chip', async () => {
  const card = mount(<Markdown text={text} refs={refs} place="Section 2" />)
  const chip = mount(<Markdown text={`See ![Checkout steps](attachment:${P1}) here`} refs={refs} pictureChips />)
  for (const open of [card.querySelector(`[data-page="${P1}"] [data-testid="page-open"]`), chip.querySelector('[data-testid="page-card"] button')]) {
    await act(async () => (open as HTMLButtonElement).click())
    const d = document.querySelector('dialog[data-testid="page-viewer"]')!
    expect(d.closest('[data-md]')).toBeNull()
    expect(d.parentElement).toBe(document.body)
    await act(async () => d.querySelector<HTMLButtonElement>('[data-testid="viewer-close"]')!.click())
    expect(document.querySelector('dialog[data-testid="page-viewer"]')).toBeNull()
  }
})

/** What a screen reader reads of an element, in order: its text, a control's aria-label in place of its own, nothing aria-hidden. */
function spoken(el: Element): string[] {
  return [...el.childNodes].flatMap((n): string[] => {
    if (n.nodeType === Node.TEXT_NODE) return n.textContent!.trim() ? [n.textContent!.trim()] : []
    if (!(n instanceof Element) || n.getAttribute('aria-hidden') === 'true') return []
    return n.hasAttribute('aria-label') ? [n.getAttribute('aria-label')!] : spoken(n)
  })
}

it('reads a page with no still by its title once: its placeholder is hidden from a screen reader', () => {
  const host = mount(<Markdown text={text} refs={refs} place="Section 2" />)
  const card = host.querySelector(`[data-page="${P2}"]`)!
  expect(spoken(card).filter((t) => t.includes('Order status, step by step'))).toEqual(['Order status, step by step', 'Open Order status, step by step'])
})

it('is a chip in a clamped text', () => {
  const host = mount(<Markdown text={`See ![Checkout steps](attachment:${P1}) here`} refs={refs} pictureChips />)
  const card = host.querySelector('[data-testid="page-card"]')!
  expect(card.querySelector('button')?.getAttribute('aria-label')).toBe('Open Checkout steps, an interactive page')
  expect(card.querySelector('img')).toBeNull()
})
