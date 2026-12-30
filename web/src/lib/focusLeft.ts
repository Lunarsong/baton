/**
 * Whether focus that lands on `to` has left the box el. A box around el is
 * not outside it: Safari gives a pressed button no focus, and the press
 * puts focus on what around the button takes any, the page's main at the
 * last. A menu or a form that closed for that would be gone, or have
 * moved, before the press ends on the button, and the press would be lost.
 */
export function focusLeft(el: Element | null | undefined, to: EventTarget | null): boolean {
  return to instanceof Node && !!el && !el.contains(to) && !to.contains(el)
}
