// A bar pinned to the foot of the screen tells the page its height in
// --sendbar-h, so that the toasts rise above it (Toast.module.css) and the
// page's last lines are not under it.
import { useEffect, type RefObject } from 'react'

export function useStickyBar(ref: RefObject<HTMLElement | null>, on: boolean): void {
  useEffect(() => {
    const el = ref.current
    if (!on || !el || typeof ResizeObserver === 'undefined') return
    const root = document.documentElement
    const ro = new ResizeObserver(() => root.style.setProperty('--sendbar-h', `${Math.round(el.getBoundingClientRect().height)}px`))
    ro.observe(el)
    return () => {
      ro.disconnect()
      root.style.removeProperty('--sendbar-h')
    }
  }, [ref, on])
}
