// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { LOOK_AFTER_ERROR, useLookAgain } from './lookAgain'

type Read = Parameters<typeof useLookAgain>[0]
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const look = vi.fn()
function Page({ read }: { read: Read }) {
  useLookAgain(read, look)
  return null
}

describe('looking again when a question may have come by time', () => {
  let root: Root
  beforeEach(() => {
    vi.useFakeTimers()
    look.mockClear()
    root = createRoot(document.createElement('div'))
  })
  afterEach(() => {
    act(() => root.unmount())
    vi.useRealTimers()
  })
  const show = (read: Read) => act(() => root.render(<Page read={read} />))
  const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms))

  it('looks once when the time the read gave is over, counted from when it came (ui_needs_look_again)', () => {
    const at = Date.now() - 10_000
    show({ at, data: { look_again_s: 60 } })
    wait(49_000)
    expect(look).toHaveBeenCalledTimes(0)
    wait(1_000)
    expect(look).toHaveBeenCalledTimes(1)
    // The same answer again, as the next question's time is as long: it counts from its own arrival.
    show({ at: Date.now(), data: { look_again_s: 60 } })
    wait(59_000)
    expect(look).toHaveBeenCalledTimes(1)
    wait(1_000)
    expect(look).toHaveBeenCalledTimes(2)
    show({ at: Date.now(), data: {} })
    wait(3_600_000)
    expect(look).toHaveBeenCalledTimes(2)
  })

  it('looks again a while after a read that failed, not at once', () => {
    const read = { at: Date.now(), data: { look_again_s: 5 } }
    show(read)
    wait(5_000)
    expect(look).toHaveBeenCalledTimes(1)
    show({ ...read, error: new Error('away') })
    wait(LOOK_AFTER_ERROR - 1_000)
    expect(look).toHaveBeenCalledTimes(1)
    wait(1_000)
    expect(look).toHaveBeenCalledTimes(2)
  })
})
