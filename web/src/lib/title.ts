// The tab's title (slice 2c plan, section 0): every page sets its own
// title here, and the one count is put before it, "(9) the Dashboard · Baton",
// so a background tab shows what waits; none while the count is unknown or
// zero. A count a busy server read in part is marked as the bar's is, "(3+)"
// (R225). One place writes document.title, so no page's title loses the count
// and no count outlives the session that read it.
import { useEffect } from 'react'
import { titleWithCount } from './needs'

let base = 'Baton'
let total: number | undefined
let partial = false

function apply() {
  if (typeof document !== 'undefined') document.title = titleWithCount(base, total, partial)
}

/** Sets the page's own title, whole ("Board · Baton"); the count goes before it. */
export function setTitle(title: string): void {
  base = title
  apply()
}

/** The page's own title, without the count: what a panel puts back when it closes. */
export function pageTitle(): string {
  return base
}

/** The count the title carries, and whether a busy server read it in part; undefined while it is not known, and after sign-out. */
export function setTitleCount(n: number | undefined, part = false): void {
  total = n
  partial = part
  apply()
}

/** Sets the page's title while it is shown: "Board" becomes "Board · Baton". */
export function useTitle(text: string | undefined): void {
  useEffect(() => {
    if (text !== undefined) setTitle(text ? `${text} · Baton` : 'Baton')
  }, [text])
}
