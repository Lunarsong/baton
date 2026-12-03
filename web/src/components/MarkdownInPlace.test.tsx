// @vitest-environment jsdom
// A picture in a context or an entry opens in place (R473; bat9 ask 3, A):
// at the column's width after its line, the words around it kept; clicking
// it again, or Close, folds it back; Full screen opens the viewer. In
// compact or inline text its click opens the viewer as before.
import { act, StrictMode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { AttachmentInfo } from '../lib/attachments'
import pic from '../ui/Picture.module.css'
import { Markdown } from './Markdown'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})

const A = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const B = 'at_01JB7K2FBBBBBBBBBBBBBBBBBB'
const refs = (): AttachmentInfo[] => [
  { id: A, ticket: 'PA-9', state: 'ready', width: 2560, height: 6000 },
  { id: B, ticket: 'PA-9', state: 'ready', width: 1280, height: 800 },
]
const text = `Order 10482 today: ![Order 10482 in the shop admin](attachment:${A}) and ![The FAQ page](attachment:${B}) say the same.\n\nThe words after it.`
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})
function mount(el: React.ReactNode): [HTMLElement, Root] {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return [host, root]
}
const chipOf = (host: HTMLElement, id: string) => host.querySelector<HTMLButtonElement>(`button[data-picture="${id}"]`)!

describe('a picture opens in place', () => {
  it('in a context: after its paragraph, the words kept, folded by its chip or Close; Full screen opens the host’s viewer', () => {
    const open = vi.fn()
    const [host] = mount(<Markdown text={text} refs={refs()} pictureChips onPicture={open} pictureSet="PA-D1" />)
    const para = host.querySelector('[data-md] > p')!
    expect(chipOf(host, A).getAttribute('aria-expanded')).toBe('false')
    act(() => chipOf(host, A).click())
    expect(open).not.toHaveBeenCalled()
    const fig = host.querySelector('[data-testid="picture-in-place"]')!
    // After the chip's paragraph, before the words after it; the chip stays, marked open.
    expect(para.nextElementSibling!.contains(fig)).toBe(true)
    expect(para.nextElementSibling!.nextElementSibling!.textContent).toBe('The words after it.')
    expect(chipOf(host, A).getAttribute('aria-expanded')).toBe('true')
    expect(chipOf(host, A).hidden).toBe(false)
    expect(fig.querySelector('img')!.getAttribute('src')).toBe(`/v1/tickets/PA-9/attachments/${A}/content`)
    expect(fig.textContent).toContain('Order 10482 in the shop admin')
    expect(fig.textContent).toContain('2560 × 6000')
    // The second picture opens after the first.
    act(() => chipOf(host, B).click())
    const figs = host.querySelectorAll('[data-testid="picture-in-place"]')
    expect([...figs].map((f) => f.querySelector('b')!.textContent)).toEqual(['Order 10482 in the shop admin', 'The FAQ page'])
    act(() => figs[0].querySelector<HTMLButtonElement>('[data-testid="picture-full-screen"]')!.click())
    expect(open).toHaveBeenCalledWith(A)
    // The chip again folds it; Close folds the other.
    act(() => chipOf(host, A).click())
    expect(host.querySelectorAll('[data-testid="picture-in-place"]')).toHaveLength(1)
    expect(chipOf(host, A).getAttribute('aria-expanded')).toBe('false')
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="picture-fold"]')!.click())
    expect(host.querySelectorAll('[data-testid="picture-in-place"]')).toHaveLength(0)
    expect(host.querySelectorAll('[data-in-place]')).toHaveLength(0)
    expect(document.activeElement).toBe(chipOf(host, B))
  })

  it('in an entry: the thumbnail grows into it, and a click on the picture folds it back; with no host, Full screen opens the text’s viewer', () => {
    const [host] = mount(<Markdown text={text} refs={refs()} pictureSet="PA-9" />)
    const thumb = chipOf(host, B)
    act(() => thumb.click())
    const fig = host.querySelector('[data-testid="picture-in-place"]')!
    expect(thumb.nextElementSibling!.contains(fig)).toBe(true)
    expect(thumb.hidden).toBe(true)
    expect(document.activeElement).toBe(fig.querySelector('[data-testid="picture-fold"]'))
    act(() => fig.querySelector<HTMLButtonElement>('[data-testid="picture-full-screen"]')!.click())
    const viewer = document.querySelector('[data-testid="image-viewer"]')!
    expect(viewer.textContent).toContain('PA-9’s pictures · 2 of 2')
    act(() => fig.querySelector('img')!.dispatchEvent(new MouseEvent('click', { bubbles: true })))
    expect(host.querySelectorAll('[data-testid="picture-in-place"]')).toHaveLength(0)
    expect(thumb.hidden).toBe(false)
  })

  it('stays open when the refs are read again, and in compact text opens the viewer instead', () => {
    const open = vi.fn()
    const [host, root] = mount(<Markdown text={text} refs={refs()} pictureChips onPicture={open} />)
    act(() => chipOf(host, A).click())
    act(() => root.render(<Markdown text={text} refs={refs()} pictureChips onPicture={open} />))
    expect(host.querySelectorAll('[data-testid="picture-in-place"]')).toHaveLength(1)
    expect(chipOf(host, A).getAttribute('aria-expanded')).toBe('true')
    act(() => root.render(<Markdown text={text} refs={refs()} compact pictureChips onPicture={open} />))
    expect(host.querySelectorAll('[data-testid="picture-in-place"], [data-in-place]')).toHaveLength(0)
    act(() => chipOf(host, A).click())
    expect(open).toHaveBeenCalledWith(A)
    expect(host.querySelectorAll('[data-testid="picture-in-place"]')).toHaveLength(0)
  })

  it('folds every picture when the text changes, so no thumbnail stays hidden behind a picture gone', () => {
    const [host, root] = mount(<Markdown text={text} refs={refs()} pictureSet="PA-9" />)
    act(() => chipOf(host, B).click())
    expect(chipOf(host, B).hidden).toBe(true)
    act(() => root.render(<Markdown text={`${text}\n\nOne more line.`} refs={refs()} pictureSet="PA-9" />))
    expect(host.querySelectorAll('[data-testid="picture-in-place"], [data-in-place]')).toHaveLength(0)
    expect(chipOf(host, B).hidden).toBe(false)
    expect(chipOf(host, B).getAttribute('aria-expanded')).toBe('false')
  })

  it('folds a picture that can no longer open when the refs are read again, redacted or gone from them, never showing another in its place', () => {
    const [host, root] = mount(<Markdown text={text} refs={refs()} pictureChips pictureSet="PA-D1" />)
    const [a, b] = refs()
    act(() => chipOf(host, A).click())
    act(() => root.render(<Markdown text={text} refs={[{ ...a, state: 'redacted' }, b]} pictureChips pictureSet="PA-D1" />))
    expect(host.querySelectorAll('[data-testid="picture-in-place"], [data-in-place]')).toHaveLength(0)
    // Gone from the refs, the text unchanged: the next picture takes its number, and neither stays open.
    act(() => root.render(<Markdown text={text} refs={refs()} pictureChips pictureSet="PA-D1" />))
    act(() => chipOf(host, A).click())
    act(() => chipOf(host, B).click())
    act(() => root.render(<Markdown text={text} refs={[b]} pictureChips pictureSet="PA-D1" />))
    expect(host.querySelectorAll('[data-testid="picture-in-place"], [data-in-place]')).toHaveLength(0)
    expect(chipOf(host, B).getAttribute('aria-expanded')).toBe('false')
  })

  it('measures again when its width changes: a picture grown taller than the cut fades with Show all of it, and one grown short loses them', () => {
    const watching: { cb: ResizeObserverCallback; els: Element[] }[] = []
    const before = globalThis.ResizeObserver
    globalThis.ResizeObserver = class {
      els: Element[] = []
      constructor(public cb: ResizeObserverCallback) {
        watching.push(this)
      }
      observe(e: Element) {
        this.els.push(e)
      }
      unobserve() {}
      disconnect() {
        this.els = []
      }
    } as unknown as typeof ResizeObserver
    cleanup.push(() => {
      globalThis.ResizeObserver = before
    })
    const [host] = mount(<Markdown text={text} refs={refs()} pictureChips pictureSet="PA-D1" />)
    act(() => chipOf(host, B).click())
    const fig = host.querySelector('[data-testid="picture-in-place"]')!
    const img = fig.querySelector('img')!
    const crop = img.parentElement!
    expect(fig.querySelector('[data-testid="picture-show-all"]')).toBeNull()
    // The column widens: the picture is taller than the cut, which holds it at 520.
    const resize = (picture: number, shown: number) => {
      Object.defineProperty(img, 'offsetHeight', { configurable: true, value: picture })
      Object.defineProperty(crop, 'clientHeight', { configurable: true, value: shown })
      act(() => watching.filter((w) => w.els.includes(crop)).forEach((w) => w.cb([], w as unknown as ResizeObserver)))
    }
    resize(640, 520)
    expect(fig.querySelector('[data-testid="picture-show-all"]')!.textContent).toBe('Show all of it ▾')
    expect(crop.classList.contains(pic.fade)).toBe(true)
    // It narrows again: whole under the cut.
    resize(400, 400)
    expect(fig.querySelector('[data-testid="picture-show-all"]')).toBeNull()
    expect(crop.classList.contains(pic.fade)).toBe(false)
  })

  it('makes one slot for one click under StrictMode', () => {
    const [host] = mount(
      <StrictMode>
        <Markdown text={text} refs={refs()} pictureChips pictureSet="PA-D1" />
      </StrictMode>,
    )
    act(() => chipOf(host, A).click())
    expect(host.querySelectorAll('[data-in-place]')).toHaveLength(1)
  })
})
