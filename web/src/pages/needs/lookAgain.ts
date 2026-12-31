// A question that names no one moves on by the clock, with no event: from
// an agent that is gone to a coordinator, or to a person (BAT-313).
// needs.get says after how long to look again (look_again_s), counted from
// when its answer came, as this computer's clock may differ from the
// server's; the page then reads as it does for news. The app bar's counts
// say it, read every 15 s, so one asked while the page is open is in it.
import { useEffect, useRef } from 'react'
import { guard } from '../../lib/guard'

const lookGuard = guard('ui_needs_look_again', 'a question that comes to the viewer by time, with no event, is not on an open Dashboard until it is loaded again')
const keptGuard = guard('ui_needs_look_kept', 'counts read just as a question comes to the viewer put off the look at it, so the bar counts what the Dashboard does not show')

/**
 * Calls look when counts said that what waits may have changed by time. The
 * soonest time said is kept: counts read as it comes say the next one, and
 * the page would miss this. A look too many is one read.
 */
export function useLookAgain(counts: { at?: number; data?: { look_again_s?: number } }, look: () => void): void {
  const latest = useRef(look)
  latest.current = look
  const armed = useRef<{ due: number; timer: ReturnType<typeof setTimeout> }>(undefined)
  const { at } = counts
  const after = counts.data?.look_again_s
  useEffect(() => {
    if (keptGuard.off()) {
      clearTimeout(armed.current?.timer)
      armed.current = undefined
    }
    if (!after || at === undefined || lookGuard.off()) return
    const due = at + after * 1000
    if (armed.current && armed.current.due <= due) return
    clearTimeout(armed.current?.timer)
    const timer = setTimeout(() => {
      armed.current = undefined
      latest.current()
    }, Math.max(due - Date.now(), 0))
    armed.current = { due, timer }
  }, [at, after])
  useEffect(
    () => () => {
      clearTimeout(armed.current?.timer)
      armed.current = undefined
    },
    [],
  )
}
