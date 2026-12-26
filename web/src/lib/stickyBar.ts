// A bar pinned to the foot of the screen tells the page its height in
// --sendbar-h, so that the toasts rise above it (Toast.module.css) and the
// page's last lines are not under it. One bar at a time stands there: a
// project's buttons go back to their place while the Send bar of a decision
// open on its page does. Of two for a moment, the taller is told, and the one
// left when the other goes.
import { useCallback, useEffect, useLayoutEffect, useRef, useSyncExternalStore, type RefObject } from 'react'

const bars = new Set<HTMLElement>()

function tell() {
  const root = document.documentElement
  if (!bars.size) root.style.removeProperty('--sendbar-h')
  else root.style.setProperty('--sendbar-h', `${Math.max(...Array.from(bars, (b) => Math.round(b.getBoundingClientRect().height)))}px`)
}

export function useStickyBar(ref: RefObject<HTMLElement | null>, on: boolean): void {
  useEffect(() => {
    const el = ref.current
    if (!on || !el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(tell)
    bars.add(el)
    ro.observe(el)
    return () => {
      ro.disconnect()
      bars.delete(el)
      tell()
    }
  }, [ref, on])
}

let answering = 0
const heard = new Set<() => void>()
function count(by: number) {
  answering += by
  heard.forEach((f) => f())
}

/** Says, while on, that a Send bar stands at the foot of the screen. */
export function useAnswering(on: boolean): void {
  useEffect(() => {
    if (!on) return
    count(1)
    return () => count(-1)
  }, [on])
}

/**
 * Whether another page part's buttons may be pinned at the foot: no Send bar
 * stands there. While they are not, they take room in their place, above the
 * decision being answered: the page scrolls by as much as the part they are in,
 * their parent, grows or shrinks, so nothing moves under the reader's finger.
 */
export function useFootFree(buttons: RefObject<HTMLElement | null>): boolean {
  const was = useRef<number>(undefined)
  const free = useSyncExternalStore(
    useCallback(
      (f) => {
        const told = () => {
          was.current = buttons.current?.parentElement?.offsetHeight
          f()
        }
        heard.add(told)
        return () => heard.delete(told)
      },
      [buttons],
    ),
    () => answering === 0,
  )
  useLayoutEffect(() => {
    const now = buttons.current?.parentElement?.offsetHeight
    if (was.current !== undefined && now !== undefined && now !== was.current) window.scrollBy({ top: now - was.current, behavior: 'instant' })
    was.current = undefined
  }, [free, buttons])
  return free
}
