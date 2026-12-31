// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useLookAgain } from './lookAgain'

type Counts = Parameters<typeof useLookAgain>[0]
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const look = vi.fn()
function Page({ counts }: { counts: Counts }) {
  useLookAgain(counts, look)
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
  const show = (counts: Counts) => act(() => root.render(<Page counts={counts} />))
  const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms))

  it('looks once when the time the counts gave is over, counted from when they came (ui_needs_look_again)', () => {
    show({ at: Date.now() - 10_000, data: { look_again_s: 60 } })
    wait(49_000)
    expect(look).toHaveBeenCalledTimes(0)
    wait(1_000)
    expect(look).toHaveBeenCalledTimes(1)
    // The next question's time is as long: it counts from its own arrival.
    show({ at: Date.now(), data: { look_again_s: 60 } })
    wait(59_000)
    expect(look).toHaveBeenCalledTimes(1)
    wait(1_000)
    expect(look).toHaveBeenCalledTimes(2)
    show({ at: Date.now(), data: {} })
    wait(3_600_000)
    expect(look).toHaveBeenCalledTimes(2)
  })

  it('keeps the soonest time said, also when counts read as it comes say another or none (ui_needs_look_kept)', () => {
    show({ at: Date.now(), data: { look_again_s: 60 } })
    wait(45_000)
    show({ at: Date.now(), data: { look_again_s: 86_400 } })
    wait(14_500)
    show({ at: Date.now(), data: {} })
    wait(500)
    expect(look).toHaveBeenCalledTimes(1)
    show({ at: Date.now(), data: { look_again_s: 86_400 } })
    wait(15_000)
    show({ at: Date.now(), data: { look_again_s: 30 } })
    wait(30_000)
    expect(look).toHaveBeenCalledTimes(2)
  })
})
