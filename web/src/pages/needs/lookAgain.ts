// A question that names no one moves on by the clock, with no event: from
// an agent that is gone to a coordinator, or to a person (BAT-313).
// needs.get says after how long to look again (look_again_s), counted from
// when its answer came, as this computer's clock may differ from the
// server's; the page then reads as it does for news.
import { useEffect, useRef } from 'react'
import { guard } from '../../lib/guard'

const lookGuard = guard('ui_needs_look_again', 'a question that comes to the viewer by time, with no event, is not on an open Dashboard until it is loaded again')

/** How long after a read that failed the page looks again, and the soonest it does at all (ms). */
export const LOOK_AFTER_ERROR = 15_000
export const LOOK_SOONEST = 1_000

/** Calls look when read says that what waits may have changed by time; each new answer sets the time again. */
export function useLookAgain(read: { at?: number; error?: unknown; data?: { look_again_s?: number } }, look: () => void): void {
  const latest = useRef(look)
  latest.current = look
  const { at, error } = read
  const after = read.data?.look_again_s
  useEffect(() => {
    if (!after || at === undefined || lookGuard.off()) return
    const due = Math.max(at + after * 1000 - Date.now(), error === undefined ? LOOK_SOONEST : LOOK_AFTER_ERROR)
    const t = setTimeout(() => latest.current(), due)
    return () => clearTimeout(t)
  }, [at, error, after])
}
