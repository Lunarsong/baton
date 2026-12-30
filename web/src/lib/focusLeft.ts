// Whether a key was struck since the last press: what moves the focus next.
let byKey = false
if (typeof window !== 'undefined') {
  window.addEventListener('keydown', () => void (byKey = true), true)
  window.addEventListener('pointerdown', () => void (byKey = false), true)
}

/**
 * Whether focus that lands on `to` has left the box el. A box around el is
 * not outside it for a press: Safari gives a pressed button no focus, and
 * the press puts focus on what around the button takes any, the page's main
 * at the last. A menu or a form that closed for that would be gone, or have
 * moved, before the press ends on the button, and the press would be lost.
 * From the keyboard it is left for: Shift+Tab goes from the first menu of
 * the board's columns to the columns' own region.
 */
export function focusLeft(el: Element | null | undefined, to: EventTarget | null): boolean {
  return to instanceof Node && !!el && !el.contains(to) && (byKey || !to.contains(el))
}
