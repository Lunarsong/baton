// @vitest-environment jsdom
import { act, useRef } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { useStickyBar } from './stickyBar'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

// jsdom lays nothing out: each bar's height is its data-h, and its observer
// calls once, as it starts to observe.
vi.stubGlobal(
  'ResizeObserver',
  class {
    constructor(private readonly told: () => void) {}
    observe() {
      this.told()
    }
    disconnect() {}
  },
)
vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
  return { height: Number(this.dataset.h) } as DOMRect
})

function Bar({ h, on = true }: { h: number; on?: boolean }) {
  const ref = useRef<HTMLDivElement>(null)
  useStickyBar(ref, on)
  return <div ref={ref} data-h={h} />
}

const root = createRoot(document.createElement('div'))
const draw = (...bars: [string, number, boolean?][]) => act(() => root.render(bars.map(([key, h, on]) => <Bar key={key} h={h} on={on} />)))
const told = () => document.documentElement.style.getPropertyValue('--sendbar-h')
afterEach(() => draw())

it('tells its height while it is pinned, and nothing once it is not', () => {
  draw(['call', 163.4])
  expect(told()).toBe('163px')
  draw(['call', 163.4, false])
  expect(told()).toBe('')
})

it('tells the taller of two, and the one left when the other goes', () => {
  draw(['call', 163], ['send', 67])
  expect(told()).toBe('163px')
  draw(['call', 163])
  expect(told()).toBe('163px')
  draw(['send', 67], ['call', 163])
  draw(['send', 67])
  expect(told()).toBe('67px')
})
