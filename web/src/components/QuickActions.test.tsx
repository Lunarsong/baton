// @vitest-environment jsdom
// The quick-action button (D68; R214, R241): its menu opens New ticket and
// Ask, it rises over a bar pinned at the window's foot, and it sits beside
// the page's cards where there is room, at the window's edge where there is
// not (BAT-76, R269).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { cardsEdge, liftOver, QuickActions, quickRight } from './QuickActions'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(onAsk: () => void, onNew: () => void = () => {}) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<QuickActions onNew={onNew} onAsk={onAsk} />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const click = (el: Element | null) => act(() => (el as HTMLElement).click())

describe('QuickActions', () => {
  it('opens a menu of New ticket and Ask; Ask calls onAsk', () => {
    const onAsk = vi.fn()
    const host = mount(onAsk)
    const button = host.querySelector('[data-testid="quick-actions"]')!
    expect(button.getAttribute('aria-label')).toBe('Quick actions')
    expect(button.getAttribute('aria-expanded')).toBe('false')
    click(button)
    expect(button.getAttribute('aria-expanded')).toBe('true')
    const items = [...host.querySelectorAll('[data-testid^="quick-"][type="button"]')].filter((b) => b !== button)
    expect(items.map((b) => b.textContent)).toEqual(['New ticketc', 'Ask a questionq'])
    click(host.querySelector('[data-testid="quick-ask"]'))
    expect(onAsk).toHaveBeenCalledOnce()
  })

  it('New ticket calls onNew, Layout’s, which opens New ticket or chooses a workspace first', () => {
    const onNew = vi.fn()
    const host = mount(() => {}, onNew)
    click(host.querySelector('[data-testid="quick-actions"]'))
    click(host.querySelector('[data-testid="quick-new"]'))
    expect(onNew).toHaveBeenCalledOnce()
  })
})

describe('liftOver', () => {
  it('rises over a bar touching the foot, and ignores bars above it or hidden', () => {
    expect(liftOver([], 800)).toBe(0)
    expect(liftOver([{ top: 728, bottom: 800, height: 72 }], 800)).toBe(72)
    // A bar in the page's flow, above the foot, lifts nothing.
    expect(liftOver([{ top: 500, bottom: 560, height: 60 }], 800)).toBe(0)
    expect(liftOver([{ top: 800, bottom: 800, height: 0 }], 800)).toBe(0)
    expect(liftOver([{ top: 740, bottom: 800, height: 60 }, { top: 700, bottom: 801, height: 101 }], 800)).toBe(100)
  })
  it('rises over a sticky bar resting in the page’s flow inside its band, as a proposal’s Approve bar does at the page’s end (BAT-179)', () => {
    expect(liftOver([{ top: 690, bottom: 780, height: 90 }], 844)).toBe(154)
    expect(liftOver([{ top: 690, bottom: 772, height: 82 }], 844)).toBe(0)
  })
})

describe('quickRight (R269)', () => {
  it("puts the button's left edge 16 pixels right of the cards' where the gap fits it and 16 on each side", () => {
    // The Dashboard's cards in a 1920 window (a 1,000-pixel frame less its 32-pixel gutter): a gap of 492.
    expect(quickRight(1428, 1920)).toBe(420)
    expect(1920 - quickRight(1428, 1920) - 56).toBe(1428 + 16)
    // The ticket's (1,240) at 1920, and the Dashboard's at 5120.
    expect(quickRight(1548, 1920)).toBe(300)
    expect(quickRight(3028, 5120)).toBe(2020)
    // A gap of exactly 88: beside the cards, which is also 16 from the window.
    expect(quickRight(1832, 1920)).toBe(16)
    expect(quickRight(1831, 1920)).toBe(17)
  })

  it("keeps 16 pixels from the window's edge where the gap is narrower, or there is no frame", () => {
    expect(quickRight(1833, 1920)).toBe(16)
    // The ticket's cards at 1280 (a gap of 52), a frame filling a 900 window (32), cards at the window's edge or past it.
    expect(quickRight(1228, 1280)).toBe(16)
    expect(quickRight(868, 900)).toBe(16)
    expect(quickRight(1920, 1920)).toBe(16)
    expect(quickRight(2000, 1920)).toBe(16)
    // The board: no frame.
    expect(quickRight(undefined, 1920)).toBe(16)
  })

  it('is what the measure sets as --quick-right, and refits when the frame changes', () => {
    const root = document.documentElement
    vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => (f(0), 1))
    vi.stubGlobal('cancelAnimationFrame', () => {})
    Object.defineProperty(root, 'clientWidth', { configurable: true, value: 1920 })
    const main = document.createElement('main')
    main.id = 'main'
    const frame = document.createElement('div')
    frame.setAttribute('data-page-frame', '')
    frame.style.paddingRight = '32px'
    let edge = 1460
    frame.getBoundingClientRect = () => ({ right: edge }) as DOMRect
    main.append(frame)
    document.body.append(main)
    mount(() => {})
    cleanup.push(() => {
      main.remove()
      delete (root as { clientWidth?: number }).clientWidth
      vi.unstubAllGlobals()
    })
    expect(root.style.getPropertyValue('--quick-right')).toBe('420px')
    // A frame 40 pixels short of the window: a gap of 8, so 16 from the window.
    edge = 1912
    act(() => void window.dispatchEvent(new Event('resize')))
    expect(root.style.getPropertyValue('--quick-right')).toBe('16px')
  })
})

describe('cardsEdge', () => {
  it("is the frame's right edge less its gutter, the right edge of the page's cards (R265)", () => {
    const frame = document.createElement('div')
    frame.style.paddingRight = '32px'
    frame.getBoundingClientRect = () => ({ right: 1460 }) as DOMRect
    expect(cardsEdge(frame)).toBe(1428)
    const bare = document.createElement('div')
    bare.getBoundingClientRect = () => ({ right: 1460 }) as DOMRect
    expect(cardsEdge(bare)).toBe(1460)
  })
})
