// A change above what a person reads, as a picture that takes the place of
// "On its way", would push the line they read down. holdPlace makes the
// change and scrolls by as much as the first thing in view after it moved,
// so that line stays where it is; browsers do this in some layouts only.

/** What scrolls an element: its nearest scrolling ancestor, or the page. */
function scrollerOf(e: Element): Element {
  for (let at = e.parentElement; at; at = at.parentElement) {
    if (at.scrollHeight > at.clientHeight && /auto|scroll/.test(getComputedStyle(at).overflowY)) return at
  }
  return document.scrollingElement ?? document.documentElement
}

/** The first element after e in the page's order that reaches below top; undefined when none does. */
function nextInView(e: Element, scroller: Element, top: number): Element | undefined {
  for (let at: Element | null = e; at && at !== scroller; at = at.parentElement) {
    for (let next = at.nextElementSibling; next; next = next.nextElementSibling) {
      const r = next.getBoundingClientRect()
      if (r.height > 0 && r.bottom > top) return next
    }
  }
  return undefined
}

/** Makes a change to e, and keeps what is in view where it is when e is above it. */
export function holdPlace(e: Element, change: () => void): void {
  const scroller = scrollerOf(e)
  const top = scroller === document.scrollingElement ? 0 : scroller.getBoundingClientRect().top
  const read = e.getBoundingClientRect().bottom <= top ? nextInView(e, scroller, top) : undefined
  const was = read?.getBoundingClientRect().top
  change()
  if (!read || was === undefined) return
  const moved = read.getBoundingClientRect().top - was
  if (moved) scroller.scrollBy({ top: moved, behavior: 'instant' })
}

/**
 * Where the first of items in view stands: the function given back scrolls
 * it there again, once what is above it has changed. When only the foot of
 * the first is in view, the next stands for it: a line the first gains at
 * its foot would push down all that is read. While the first of all has its
 * top in view or below it, nothing of them lies above what is read: the
 * page stays as it is.
 */
export function rememberPlace(items: Iterable<Element>): () => void {
  let read: { e: Element; was: number; scroller: Element } | undefined
  let past = false
  for (const e of items) {
    const scroller = scrollerOf(e)
    const top = scroller === document.scrollingElement ? 0 : scroller.getBoundingClientRect().top
    const was = e.getBoundingClientRect()
    if (!was.height) continue
    if (!past && was.top >= top) break
    past = true
    if (was.bottom <= top) continue
    if (read && was.top >= top + scroller.clientHeight / 2) break
    const first = !read
    read = { e, was: was.top, scroller }
    if (!first || was.top >= top) break
  }
  return () => {
    const moved = read?.e.isConnected ? read.e.getBoundingClientRect().top - read.was : 0
    if (moved) read!.scroller.scrollBy({ top: moved, behavior: 'instant' })
  }
}

/**
 * Where the element of box that has the focus stands, when it is in view:
 * the function given back scrolls it there again, once box has gained
 * lines above it. Somebody writes there, or is about to.
 */
export function rememberFocus(box: Element | null): () => void {
  const e = document.activeElement
  if (!e || !box?.contains(e)) return () => {}
  const scroller = scrollerOf(e)
  const top = scroller === document.scrollingElement ? 0 : scroller.getBoundingClientRect().top
  const was = e.getBoundingClientRect()
  if (was.bottom <= top || was.top >= top + scroller.clientHeight) return () => {}
  return () => {
    const moved = e.isConnected ? e.getBoundingClientRect().top - was.top : 0
    if (moved) scroller.scrollBy({ top: moved, behavior: 'instant' })
  }
}
