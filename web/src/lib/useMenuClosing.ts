import { useEffect, type RefObject } from 'react'

/**
 * Closes a menu on a press elsewhere, and, as a disclosure does, when focus
 * leaves it, so it never covers what focus lands on (round 2, R2-09; WCAG
 * 2.4.11). Esc closes it while focus is in it or on its button, and gives
 * focus back to the button.
 */
export function useMenuClosing(open: boolean, close: () => void, box: RefObject<HTMLElement | null>, button: () => HTMLElement | null | undefined) {
  useEffect(() => {
    if (!open) return
    const el = box.current
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || !el?.contains(document.activeElement)) return
      close()
      button()?.focus()
    }
    const onDown = (e: PointerEvent) => {
      if (!el?.contains(e.target as Node)) close()
    }
    const onFocusOut = (e: FocusEvent) => {
      const to = e.relatedTarget as Node | null
      if (to && !el?.contains(to)) close()
    }
    window.addEventListener('keydown', onKey)
    window.addEventListener('pointerdown', onDown)
    el?.addEventListener('focusout', onFocusOut)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('pointerdown', onDown)
      el?.removeEventListener('focusout', onFocusOut)
    }
    // close and button are the caller's, the same each time it renders.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, box])
}
