// @vitest-environment jsdom
// The house popover keeps its panel inside the window (BAT-179): a panel
// that would open past the left edge, as an arc step's Done panel did on a
// 390 phone (x = -113, 358 wide), or past the right, shifts back to stand
// 8 pixels in.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { panelShift, panelTop, Popover } from './Popover'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  vi.restoreAllMocks()
})

/** A panel drawn at left, a number or a box a test moves while it is open. */
function openAt(at: number | { left: number }, width: number, window = 390) {
  Object.defineProperty(document.documentElement, 'clientWidth', { value: window, configurable: true })
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    // The shift moves the panel as drawn; the rest stays at the origin.
    const dx = parseFloat(this.style.translate) || 0
    const left = typeof at === 'number' ? at : at.left
    return this.getAttribute('role') === 'group' ? ({ left: left + dx, right: left + width + dx, width, top: 40, bottom: 200, height: 160 } as DOMRect) : ({ left: 0, right: 0, width: 0, top: 0, bottom: 0, height: 0 } as DOMRect)
  })
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Popover label="Step 2, done" testid="pop">{() => <p>Settled</p>}</Popover>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  act(() => (host.querySelector('[data-testid="pop"]') as HTMLElement).click())
  return host.querySelector<HTMLElement>('[data-testid="pop-panel"]')!
}

describe('Popover keeps its panel on screen', () => {
  it('shifts a panel opening past the left edge 8 pixels inside it', () => {
    expect(openAt(-113, 358).style.translate).toBe('121px 0')
  })
  it('shifts a panel opening past the right edge back, and leaves one inside alone', () => {
    expect(openAt(200, 220).style.translate).toBe('-38px 0')
    cleanup.forEach((c) => c())
    cleanup = []
    expect(openAt(16, 220).style.translate).toBe('')
  })
  it('follows its panel when what loads beside the button moves it while open, and stops looking once closed', () => {
    const frames = new Map<number, FrameRequestCallback>()
    let n = 0
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => (frames.set(++n, cb), n))
    vi.stubGlobal('cancelAnimationFrame', (id: number) => frames.delete(id))
    cleanup.push(() => vi.unstubAllGlobals())
    const frame = () => act(() => [...frames].forEach(([id, cb]) => (frames.delete(id), cb(0))))
    const at = { left: -46 }
    const p = openAt(at, 358)
    expect(p.style.translate).toBe('54px 0')
    frame()
    expect(p.style.translate).toBe('54px 0')
    // A link comes in after the button, which moves 112 to the left, and the panel with it.
    at.left = -158
    frame()
    expect(p.style.translate).toBe('166px 0')
    act(() => (document.querySelector('[data-testid="pop"]') as HTMLElement).click())
    expect(frames.size).toBe(0)
  })
  it('panelShift: the left edge wins when the panel is wider than the window', () => {
    expect(panelShift({ left: 20, right: 420 }, 390)).toBe(-12)
    expect(panelShift({ left: -10, right: 500 }, 390)).toBe(18)
    expect(panelShift({ left: 8, right: 382 }, 390)).toBe(0)
    expect(panelShift({ left: 3, right: 200 }, 390)).toBe(5)
  })
})

// A fixed popover (BAT-192): a Move menu on Change focus's bottom arc was cut
// by its lane's rounded box (overflow hidden), and at the window's foot it
// opened under the window. Its panel is placed from its button instead.
function openFixed(b: { left: number; top: number }, panel: { width: number; height: number }, align: 'start' | 'end' = 'end') {
  Object.defineProperty(document.documentElement, 'clientWidth', { value: 390, configurable: true })
  Object.defineProperty(document.documentElement, 'clientHeight', { value: 844, configurable: true })
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    if (this.getAttribute('role') === 'group') {
      const left = parseFloat(this.style.left) || 0
      const top = parseFloat(this.style.top) || 0
      return { left, top, right: left + panel.width, bottom: top + panel.height, ...panel } as DOMRect
    }
    // The box around the 44-pixel button.
    if (this.querySelector(':scope > button')) return { left: b.left, top: b.top, right: b.left + 44, bottom: b.top + 44, width: 44, height: 44 } as DOMRect
    return { left: 0, right: 0, width: 0, top: 0, bottom: 0, height: 0 } as DOMRect
  })
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Popover label="Move PA-24" fixed align={align} testid="pop">{() => <p>Move to Now</p>}</Popover>))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  act(() => (host.querySelector('[data-testid="pop"]') as HTMLElement).click())
  return host.querySelector<HTMLElement>('[data-testid="pop-panel"]')!
}

describe('a fixed Popover places its panel from its button', () => {
  it('opens under its button, its right edge on the button’s', () => {
    const p = openFixed({ left: 300, top: 400 }, { width: 200, height: 142 })
    expect([p.style.left, p.style.top, p.style.translate]).toEqual(['144px', '450px', ''])
  })
  it('opens above its button at the window’s foot', () => {
    expect(openFixed({ left: 300, top: 790 }, { width: 200, height: 142 }).style.top).toBe('642px')
  })
  it('keeps 8 pixels inside the right edge, and follows its button as the page scrolls', () => {
    const b = { left: 300, top: 400 }
    const p = openFixed(b, { width: 200, height: 142 }, 'start')
    expect([p.style.left, p.style.top]).toEqual(['182px', '450px'])
    b.top = 100
    act(() => window.dispatchEvent(new Event('scroll')))
    expect(p.style.top).toBe('150px')
  })
  it('follows its button as a box around it scrolls: a box’s scroll reaches the window only as it is captured', () => {
    const b = { left: 300, top: 400 }
    const p = openFixed(b, { width: 200, height: 142 })
    b.top = 100
    act(() => p.parentElement!.parentElement!.dispatchEvent(new Event('scroll')))
    expect(p.style.top).toBe('150px')
  })
  it('is placed again as what it holds changes size: a list read once it opens at the window’s foot stays above its button (BAT-193)', () => {
    const sized: (() => void)[] = []
    vi.stubGlobal(
      'ResizeObserver',
      class {
        cb: () => void
        constructor(cb: () => void) {
          this.cb = cb
        }
        observe() {
          sized.push(this.cb)
        }
        disconnect() {
          sized.splice(sized.indexOf(this.cb), 1)
        }
      },
    )
    cleanup.push(() => vi.unstubAllGlobals())
    const panel = { width: 200, height: 40 }
    const p = openFixed({ left: 300, top: 790 }, panel)
    expect(p.style.top).toBe('744px')
    panel.height = 142
    act(() => sized.forEach((cb) => cb()))
    expect(p.style.top).toBe('642px')
    // Closed, it stops watching the panel.
    act(() => (document.querySelector('[data-testid="pop"]') as HTMLElement).click())
    expect(sized).toEqual([])
  })
  it('follows its button when the page’s layout moves it while open, a frame later, and stops looking once closed (review-46a F2)', () => {
    const frames = new Map<number, FrameRequestCallback>()
    let n = 0
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => (frames.set(++n, cb), n))
    vi.stubGlobal('cancelAnimationFrame', (id: number) => frames.delete(id))
    cleanup.push(() => vi.unstubAllGlobals())
    const frame = () => act(() => [...frames].forEach(([id, cb]) => (frames.delete(id), cb(0))))
    const b = { left: 300, top: 400 }
    const p = openFixed(b, { width: 200, height: 142 })
    frame()
    expect(p.style.top).toBe('450px')
    // A row comes in above it: no scroll, no resize, only the next frame.
    b.top = 480
    frame()
    expect(p.style.top).toBe('530px')
    act(() => (document.querySelector('[data-testid="pop"]') as HTMLElement).click())
    expect(frames.size).toBe(0)
  })
  it('panelTop: under, above at the foot, else the roomier side kept inside the window', () => {
    expect(panelTop({ top: 400, bottom: 444 }, 142, 844)).toBe(450)
    expect(panelTop({ top: 790, bottom: 834 }, 142, 844)).toBe(642)
    expect(panelTop({ top: 120, bottom: 164 }, 200, 300)).toBe(92)
    expect(panelTop({ top: 200, bottom: 244 }, 250, 300)).toBe(8)
  })
})

describe('Popover and focus that leaves it', () => {
  it('stays open when focus lands on a box around it, as Safari puts it for a press on one of its buttons, and closes for another field', () => {
    const main = document.createElement('main')
    main.tabIndex = -1
    const other = document.createElement('input')
    const host = document.createElement('div')
    main.append(host, other)
    document.body.append(main)
    const root = createRoot(host)
    act(() => root.render(<Popover label="Filter" testid="pop">{() => <input aria-label="Words" />}</Popover>))
    cleanup.push(() => {
      act(() => root.unmount())
      main.remove()
    })
    act(() => (host.querySelector('[data-testid="pop"]') as HTMLElement).click())
    const panel = host.querySelector<HTMLElement>('[data-testid="pop-panel"]')!
    act(() => host.querySelector<HTMLElement>('[aria-label="Words"]')!.focus())
    act(() => main.focus())
    expect(document.activeElement).toBe(main)
    expect(panel.hidden).toBe(false)
    act(() => host.querySelector<HTMLElement>('[aria-label="Words"]')!.focus())
    act(() => other.focus())
    expect(panel.hidden).toBe(true)
  })
})
