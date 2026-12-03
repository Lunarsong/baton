// @vitest-environment jsdom
// Ruling R91: the shared send bar's Send now, beside Undo while the
// 10-second window runs, and Cmd or Ctrl+Enter pressed again during it,
// each send at once and once only, cancelling the window's timer.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SendBar, useUndoSend, windowLeft } from './SendBar'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.useFakeTimers()
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  vi.useRealTimers()
})

/** A bar with its own undo window; sent counts what was sent. */
function mount() {
  const sent = { n: 0 }
  function Harness() {
    const undo = useUndoSend()
    return (
      <SendBar
        summary="Answer A"
        canSend={!undo.waiting}
        waiting={undo.waiting}
        msLeft={undo.msLeft}
        onSend={() => undo.start(() => sent.n++)}
        onUndo={undo.undo}
        onSendNow={undo.sendNow}
      />
    )
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Harness />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const q = (id: string) => host.querySelector<HTMLButtonElement>(`[data-testid="${id}"]`)
  return { host, q, sent }
}

const click = (b: HTMLElement | null) => act(() => void b!.click())
const modEnter = () =>
  act(() => {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, metaKey: true, bubbles: true, cancelable: true }))
  })

describe('SendBar (ruling R91)', () => {
  it('shows Send now beside Undo while the window runs, and Send now sends once, at once', () => {
    const { q, sent } = mount()
    expect(q('send-now')).toBeNull()
    click(q('send'))
    expect(q('undo')).not.toBeNull()
    expect(q('send-now')!.textContent).toBe('Send now')
    expect(sent.n).toBe(0)
    click(q('send-now'))
    expect(sent.n).toBe(1)
    expect(q('send-now')).toBeNull()
    expect(q('send')).not.toBeNull()
    // The window's timer was cancelled: nothing more is sent when it would have ended.
    act(() => void vi.advanceTimersByTime(15_000))
    expect(sent.n).toBe(1)
  })

  it('Cmd or Ctrl+Enter sends, and pressed again during the window sends at once', () => {
    const { q, sent } = mount()
    modEnter()
    expect(q('undo')).not.toBeNull()
    expect(sent.n).toBe(0)
    modEnter()
    expect(sent.n).toBe(1)
    act(() => void vi.advanceTimersByTime(15_000))
    expect(sent.n).toBe(1)
  })

  it('Undo still stops it: nothing is sent', () => {
    const { q, sent } = mount()
    click(q('send'))
    click(q('undo'))
    act(() => void vi.advanceTimersByTime(15_000))
    expect(sent.n).toBe(0)
  })

  it('keeps focus in the bar: Send to Undo when the window starts, and back to Send (review q-10)', async () => {
    const { q } = mount()
    act(() => q('send')!.focus())
    click(q('send'))
    expect(document.activeElement).toBe(q('undo'))
    click(q('undo'))
    await act(async () => {})
    expect(document.activeElement).toBe(q('send'))
  })

  it('leaves focus where it is when it was never in the bar', () => {
    const { q } = mount()
    const outside = document.createElement('button')
    document.body.append(outside)
    cleanup.push(() => outside.remove())
    act(() => outside.focus())
    modEnter()
    expect(q('undo')).not.toBeNull()
    expect(document.activeElement).toBe(outside)
  })
})

describe('windowLeft (the bar\'s rule, R121b)', () => {
  it('runs from 1 down to 0 over the window, and is 0 with no window', () => {
    expect(windowLeft(10_000, 10_000)).toBe(1)
    expect(windowLeft(8_000, 10_000)).toBe(0.8)
    expect(windowLeft(0, 10_000)).toBe(0)
    expect(windowLeft(12_000, 10_000)).toBe(1)
    expect(windowLeft(500, 0)).toBe(0)
  })
})
