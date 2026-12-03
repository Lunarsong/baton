// @vitest-environment jsdom
// The viewer over the whole window (R473; bat9 ask 3, B): Fit, Width and
// 100%, zoom, the map while the picture is bigger than the screen, the
// arrows and Esc; and the arithmetic that lays a picture out.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { clampView, ImageViewer, mapFrame, modeScale, modeView, zoomAt, type Area } from './ImageViewer'
import type { Picture } from './Thumbnail'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
// A window of 1280 × 800 under a bar 50 pixels tall.
const sizes: [string, number][] = [
  ['clientWidth', 1280],
  ['clientHeight', 800],
  ['offsetHeight', 50],
]
const saved = sizes.map(([k]) => [k, Object.getOwnPropertyDescriptor(HTMLElement.prototype, k)] as const)
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
  for (const [k, n] of sizes) Object.defineProperty(HTMLElement.prototype, k, { configurable: true, get: () => n })
})
afterAll(() => {
  for (const [k, d] of saved) if (d) Object.defineProperty(HTMLElement.prototype, k, d)
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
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
const pic = (n: number, w: number, h: number): Picture => ({
  key: `at_${n}`,
  id: `at_${n}`,
  src: `/v1/tickets/PA-9/attachments/at_${n}/thumbnail`,
  href: `/v1/tickets/PA-9/attachments/at_${n}/content`,
  alt: `Picture ${n}`,
  state: 'ready',
  width: w,
  height: h,
})

describe('laying a picture out', () => {
  const a: Area = { left: 70, top: 50, width: 1140, height: 750 }
  it('fits a tall screenshot to the screen, to its width, or a pixel a pixel', () => {
    expect(modeScale('fit', 2560, 6000, a)).toBeCloseTo(734 / 6000, 4)
    expect(modeScale('width', 2560, 6000, a)).toBeCloseTo(1140 / 2560, 4)
    expect(modeScale('actual', 2560, 6000, a)).toBe(1)
    // Fit never enlarges a small picture.
    expect(modeScale('fit', 300, 200, a)).toBe(1)
    // Width starts at the picture's top, centred across; Fit is centred.
    expect(modeView('width', 2560, 6000, a)).toEqual({ x: 70, y: 50, scale: 1140 / 2560 })
    const f = modeView('fit', 2560, 6000, a)
    expect(f.y).toBeCloseTo(58, 4)
    expect(f.x + (2560 * f.scale) / 2).toBeCloseTo(640, 4)
  })
  it('keeps the picture on the screen, zooms about a point, and frames the map', () => {
    const v = { x: 70, y: 50, scale: 1140 / 2560 }
    // Dragged past its top or bottom, it stops at the area's edge.
    expect(clampView({ ...v, y: 400 }, 2560, 6000, a).y).toBe(50)
    expect(clampView({ ...v, y: -1e6 }, 2560, 6000, a).y).toBeCloseTo(800 - 6000 * v.scale, 4)
    // The point under (640, 400) stays there.
    const z = zoomAt(v, 1, 640, 400, 2560, 6000, a)
    expect((640 - z.x) / z.scale).toBeCloseTo((640 - v.x) / v.scale, 4)
    expect((400 - z.y) / z.scale).toBeCloseTo((400 - v.y) / v.scale, 4)
    // At its width, the top of a tall picture: the whole width, its first eighth.
    const m = mapFrame(v, 2560, 6000, a)
    expect([m.left, m.top, m.width]).toEqual([0, 0, 100])
    expect(m.height).toBeCloseTo((750 / (6000 * v.scale)) * 100, 0)
  })
})

describe('ImageViewer over the whole window', () => {
  it('opens fitted; Width shows the map, + zooms, 100% is a pixel a pixel; → steps and Esc closes', () => {
    const close = vi.fn()
    const host = mount(<ImageViewer pictures={[pic(1, 2560, 6000), pic(2, 1280, 800)]} index={0} setName={(_p, i, n) => `PA-D1’s pictures · ${i + 1} of ${n}`} backLabel="PA-D1" onClose={close} />)
    const dlg = host.querySelector('dialog')!
    const q = (id: string) => dlg.querySelector<HTMLElement>(`[data-testid="${id}"]`)
    const pressed = () => [...dlg.querySelectorAll('[role="group"] button')].map((b) => `${b.textContent}:${b.getAttribute('aria-pressed')}`)
    expect(dlg.textContent).toContain('PA-D1’s pictures · 1 of 2 · 2560 × 6000')
    expect(pressed()).toEqual(['Fit:true', 'Width:false', '100%:false'])
    expect(q('viewer-zoom')!.textContent).toBe('12%')
    expect(q('viewer-map')).toBeNull()
    expect(q('viewer-hint')!.textContent).toBe('Scroll or + to zoom · ← → the next picture · Esc closes')
    act(() => q('viewer-width')!.click())
    expect(pressed()).toEqual(['Fit:false', 'Width:true', '100%:false'])
    expect(q('viewer-zoom')!.textContent).toBe('45%')
    expect(q('viewer-map')).not.toBeNull()
    expect(q('viewer-picture')!.style.width).toBe('1140px')
    expect(q('viewer-hint')!.textContent).toContain('Drag or scroll to move')
    // Arrow down moves along it; + zooms and no size is pressed.
    act(() => dlg.querySelector('div')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true })))
    expect(q('viewer-picture')!.style.transform).toBe('translate(70px, -30px)')
    act(() => q('viewer-zoom-in')!.click())
    expect(q('viewer-zoom')!.textContent).toBe('56%')
    expect(pressed()).toEqual(['Fit:false', 'Width:false', '100%:false'])
    act(() => q('viewer-actual')!.click())
    expect(q('viewer-zoom')!.textContent).toBe('100%')
    expect(q('viewer-picture')!.style.width).toBe('2560px')
    act(() => dlg.querySelector('div')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true })))
    expect(dlg.textContent).toContain('PA-D1’s pictures · 2 of 2 · 1280 × 800')
    expect(pressed()).toEqual(['Fit:true', 'Width:false', '100%:false'])
    expect(q('viewer-zoom')!.textContent).toBe('89%')
    // One close, named for where it goes back to; no box's Full screen or Actual size.
    expect(q('viewer-close')!.getAttribute('aria-label')).toBe('Close, back to PA-D1')
    expect(q('viewer-full')).toBeNull()
    expect(dlg.textContent).not.toContain('Actual size')
    act(() => {
      dlg.dispatchEvent(new Event('cancel', { cancelable: true }))
    })
    expect(close).toHaveBeenCalledWith(1)
  })

  it('keeps a caller’s parts: Compare, the instruction, the note, the callouts', () => {
    const host = mount(
      <ImageViewer
        pictures={[pic(1, 1280, 800), pic(2, 1280, 800)]}
        index={0}
        setName={(_p, i, n) => `Option C · ${i + 1} of ${n}`}
        note={() => 'Attached by impl-1'}
        instruction="To answer, close this and choose on the card."
        marks={() => [{ x: 10, y: 20, label: 'The total' }]}
        onCompare={() => {}}
        backLabel="Card"
        onClose={() => {}}
      />,
    )
    const dlg = host.querySelector('dialog')!
    expect(dlg.querySelectorAll('[data-testid="viewer-compare"]')).toHaveLength(1)
    expect(dlg.querySelector('[data-testid="viewer-hint"]')!.textContent).toBe('To answer, close this and choose on the card.')
    expect(dlg.textContent).toContain('Attached by impl-1')
    expect(dlg.querySelectorAll('[data-testid="pin"]')).toHaveLength(1)
    expect(dlg.querySelector('[data-testid="viewer-callouts"]')!.textContent).toContain('The total')
    for (const b of dlg.querySelectorAll('button')) expect(b.textContent).not.toMatch(/^(Choose|Send|Move)/)
  })

  it('keeps focus on an arrow at the end of the pictures, so the arrow keys still step back', () => {
    const props = { pictures: [pic(1, 1280, 800), pic(2, 1280, 800)], index: 0, setName: () => 'PA-9’s pictures', backLabel: 'PA-9', onClose: () => {} }
    const host = mount(<ImageViewer {...props} />)
    const place = () => host.querySelector('[data-testid="viewer-image"]')!.getAttribute('src')
    const next = host.querySelector<HTMLButtonElement>('[data-testid="viewer-next"]')!
    next.focus()
    act(() => next.click())
    const atEnd = place()
    // A disabled button would lose its focus to the page, where the keys do nothing.
    expect(next.disabled).toBe(false)
    expect(next.getAttribute('aria-disabled')).toBe('true')
    expect(document.activeElement).toBe(next)
    act(() => next.click())
    expect(place()).toBe(atEnd)
    act(() => next.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true })))
    expect(place()).not.toBe(atEnd)
  })

  it('keeps the Background choice: Dark first, Light or Checkered behind a picture’s transparency, kept from picture to picture; in the foot on a phone', () => {
    const props = { pictures: [pic(1, 1280, 800), pic(2, 1280, 800)], index: 0, setName: () => 'PA-9’s pictures', backLabel: 'PA-9', onClose: () => {} }
    const host = mount(<ImageViewer {...props} />)
    const stage = host.querySelector<HTMLElement>('[data-testid="viewer-stage"]')!
    const group = host.querySelector<HTMLElement>('[role="radiogroup"][aria-label="Background"]')!
    const checked = () => [...group.querySelectorAll('[role="radio"]')].map((b) => `${b.textContent}:${b.getAttribute('aria-checked')}`)
    expect(checked()).toEqual(['Light:false', 'Dark:true', 'Checkered:false'])
    expect(stage.dataset.ground).toBe('dark')
    act(() => group.querySelector<HTMLElement>('[data-chip="light"]')!.click())
    expect(checked()).toEqual(['Light:true', 'Dark:false', 'Checkered:false'])
    expect(stage.dataset.ground).toBe('light')
    act(() => host.querySelector<HTMLElement>('[data-testid="viewer-next"]')!.click())
    expect(stage.dataset.ground).toBe('light')
    expect(group.closest('[data-testid="viewer-foot"]')).toBeNull()
    // One compact control, as Fit, Width and 100% are: its name is read, not shown.
    expect(host.textContent).not.toContain('Background')
    // The arrow keys move the choice and the one Tab stop with it.
    act(() => group.querySelector<HTMLElement>('[data-chip="light"]')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true })))
    expect(checked()).toEqual(['Light:false', 'Dark:true', 'Checkered:false'])
    expect([...group.querySelectorAll('[role="radio"]')].map((b) => b.getAttribute('tabindex'))).toEqual(['-1', '0', '-1'])
    expect(document.activeElement).toBe(group.querySelector('[data-chip="dark"]'))
    const was = window.matchMedia
    window.matchMedia = ((q: string) => ({ matches: true, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
    try {
      const phone = mount(<ImageViewer {...props} />)
      expect(phone.querySelector('[role="radiogroup"][aria-label="Background"]')!.closest('[data-testid="viewer-foot"]')).not.toBeNull()
    } finally {
      window.matchMedia = was
    }
  })
})
