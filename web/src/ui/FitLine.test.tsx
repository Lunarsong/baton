// @vitest-environment jsdom
// FitLine (review 40a F1): a line fits its box by width, not by a count of
// its parts. jsdom lays nothing out, so here the box is 300 pixels wide and
// each character 7.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest'
import { FitLine } from './FitLine'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const saved = {
  scrollWidth: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'scrollWidth'),
  clientWidth: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientWidth'),
}

// A character's width: a font that swaps in late changes it. The box's width: a resize changes it.
let ch = 7
let box = 300
beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'scrollWidth', { configurable: true, get(this: HTMLElement) { return (this.textContent ?? '').length * ch } })
  Object.defineProperty(HTMLElement.prototype, 'clientWidth', { configurable: true, get: () => box })
})

afterAll(() => {
  for (const k of ['scrollWidth', 'clientWidth'] as const) {
    const d = saved[k]
    if (d) Object.defineProperty(HTMLElement.prototype, k, d)
  }
})

let root: Root | undefined
let host: HTMLElement | undefined
afterEach(() => {
  act(() => root?.unmount())
  host?.remove()
  root = host = undefined
})

function show(lines: string[]): HTMLElement {
  if (!root) {
    host = document.body.appendChild(document.createElement('div'))
    root = createRoot(host)
  }
  act(() => root!.render(<FitLine data-testid="l" lines={lines} />))
  return host!.querySelector('[data-testid="l"]')!
}

describe('FitLine', () => {
  it('shows the longest line its box holds whole, with the first as its title', () => {
    const el = show(['a'.repeat(60), 'b'.repeat(50), 'c'.repeat(40), 'd'.repeat(10)])
    expect(el.textContent).toBe('c'.repeat(40))
    expect(el.getAttribute('title')).toBe('a'.repeat(60))
  })

  it('shows the first, with no title, when it fits', () => {
    const el = show(['a'.repeat(42), 'b'.repeat(10)])
    expect(el.textContent).toBe('a'.repeat(42))
    expect(el.hasAttribute('title')).toBe(false)
  })

  it('shows the last when none fits, for the box to cut', () => {
    expect(show(['a'.repeat(90), 'b'.repeat(80)]).textContent).toBe('b'.repeat(80))
  })

  it('starts again from the first when its lines change', () => {
    expect(show(['a'.repeat(60), 'b'.repeat(10)]).textContent).toBe('b'.repeat(10))
    expect(show(['e'.repeat(20), 'f'.repeat(10)]).textContent).toBe('e'.repeat(20))
  })

  // font-display: swap: the page's font may land after the first fit, widening the line but not its box.
  it('fits again once the fonts load', async () => {
    let loaded = () => {}
    Object.defineProperty(document, 'fonts', { configurable: true, value: { ready: new Promise<void>((r) => (loaded = r)) } })
    try {
      const el = show(['a'.repeat(42), 'b'.repeat(10)])
      expect(el.textContent).toBe('a'.repeat(42))
      ch = 8
      await act(async () => loaded())
      expect(el.textContent).toBe('b'.repeat(10))
      expect(el.getAttribute('title')).toBe('a'.repeat(42))
    } finally {
      ch = 7
      delete (document as { fonts?: unknown }).fonts
    }
  })

  // Review 42b N4: jsdom has no ResizeObserver, so the test brings one that it fires itself.
  it('fits again when its box narrows, and again when it widens', () => {
    const seen: (() => void)[] = []
    ;(globalThis as { ResizeObserver?: unknown }).ResizeObserver = class {
      constructor(f: () => void) {
        seen.push(f)
      }
      observe() {}
      disconnect() {}
    }
    const resize = (w: number) => {
      box = w
      act(() => seen.forEach((f) => f()))
    }
    try {
      const el = show(['a'.repeat(42), 'b'.repeat(30), 'c'.repeat(10)])
      expect(el.textContent).toBe('a'.repeat(42))
      resize(250)
      expect(el.textContent).toBe('b'.repeat(30))
      expect(el.getAttribute('title')).toBe('a'.repeat(42))
      resize(300)
      expect(el.textContent).toBe('a'.repeat(42))
      expect(el.hasAttribute('title')).toBe(false)
    } finally {
      box = 300
      delete (globalThis as { ResizeObserver?: unknown }).ResizeObserver
    }
  })
})
