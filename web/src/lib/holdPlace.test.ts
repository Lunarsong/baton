// @vitest-environment jsdom
// The box somebody writes in stays where it is while entries come in above
// it (BAT-317), and only while it is in view and has the focus.
import { afterEach, describe, expect, it, vi } from 'vitest'
import { rememberFocus } from './holdPlace'

afterEach(() => {
  document.body.replaceChildren()
  vi.restoreAllMocks()
})

/** A list whose box stands at top, 40 tall, in a window 800 high, and by how much the page scrolled once it moved by 300. */
function scrolledBy(top: number, focus: 'box' | 'elsewhere'): number | undefined {
  const [list, box, other] = [document.createElement('ol'), document.createElement('textarea'), document.createElement('input')]
  list.append(box)
  document.body.append(list, other)
  Object.defineProperty(document, 'scrollingElement', { value: document.documentElement, configurable: true })
  Object.defineProperty(document.documentElement, 'clientHeight', { value: 800, configurable: true })
  let at = top
  box.getBoundingClientRect = () => ({ top: at, bottom: at + 40, height: 40 }) as DOMRect
  const scrollBy = vi.fn()
  document.documentElement.scrollBy = scrollBy as typeof document.documentElement.scrollBy
  ;(focus === 'box' ? box : other).focus()
  const back = rememberFocus(list)
  at += 300
  back()
  return (scrollBy.mock.calls[0]?.[0] as ScrollToOptions | undefined)?.top
}

describe('rememberFocus', () => {
  it('scrolls the box with the focus back to where it stood', () => {
    expect(scrolledBy(500, 'box')).toBe(300)
  })
  it('leaves the page alone for a box out of view, and when the focus is elsewhere', () => {
    expect(scrolledBy(900, 'box')).toBeUndefined()
    expect(scrolledBy(-60, 'box')).toBeUndefined()
    expect(scrolledBy(500, 'elsewhere')).toBeUndefined()
  })
})
