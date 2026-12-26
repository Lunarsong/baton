// A bar pinned to the foot of the screen tells the page its height in
// --sendbar-h, so that the toasts rise above it (Toast.module.css) and the
// page's last lines are not under it. Of two at once, a project's buttons and
// the Send bar of a decision open on its page, the taller is told, and the one
// left when the other goes.
import { useEffect, type RefObject } from 'react'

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
