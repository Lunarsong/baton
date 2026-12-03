// Open drafts (R361): nothing a person typed is lost by leaving the page.
// An editor holds a draft while it has changes. While one is open, the app
// shell (components/LeaveGuard) asks "Discard your text?" before an in-app
// link, Back or Forward leaves the page, and a reload or a closed tab gets
// the browser's own leave prompt. Product-wide: any editor that calls
// useDraft is covered.
import { useEffect } from 'react'

const open = new Set<object>()

/** The browser's leave prompt, for a reload or a closed tab while a draft is open. */
function warn(e: BeforeUnloadEvent) {
  e.preventDefault()
  // Older engines show the prompt only when returnValue is set.
  e.returnValue = ''
}

/** Opens a draft; the function returned closes it. */
export function openDraft(): () => void {
  const d = {}
  open.add(d)
  if (open.size === 1) window.addEventListener('beforeunload', warn)
  return () => {
    if (open.delete(d) && open.size === 0) window.removeEventListener('beforeunload', warn)
  }
}

/** Whether any draft is open. */
export function hasDraft(): boolean {
  return open.size > 0
}

/** Discard: every open draft closes, so the leave the person asked for goes on. */
export function discardDrafts() {
  if (open.size === 0) return
  open.clear()
  window.removeEventListener('beforeunload', warn)
}

/** The shell's ask (components/LeaveGuard), which calls then on Discard. */
type Ask = (then: () => void) => void
let asker: Ask | undefined

/** The shell sets its ask; the function returned takes it away. */
export function setLeaveAsk(a: Ask): () => void {
  asker = a
  return () => {
    if (asker === a) asker = undefined
  }
}

/**
 * For a control that leaves by navigate() in code, not by a link (the
 * shell's keyboard shortcuts, the quick-action "+", the workspace switcher):
 * with no draft open it goes at once; with one, it goes only once the
 * person chooses Discard in the shell's ask.
 */
export function leaveThen(go: () => void) {
  if (!hasDraft() || !asker) go()
  else asker(go)
}

/** Holds a draft while changed is true, and closes it when the editor goes. */
export function useDraft(changed: boolean) {
  useEffect(() => (changed ? openDraft() : undefined), [changed])
}

/** What a click needs to say whether it leaves the page by an in-app link. */
export interface LinkClick {
  button: number
  modified: boolean
  defaultPrevented: boolean
  /** The link's resolved address, its target and whether it downloads or carries the draft along. */
  href: string
  target: string
  download: boolean
  keepsDraft: boolean
}

/**
 * Whether a click leaves the page by an in-app link: a plain click on a
 * same-origin link that opens here and goes to another path or query. A
 * link to a place on the same page, one opened elsewhere, a download and a
 * link that carries the draft along (data-keeps-draft) stay.
 */
export function leavesBy(c: LinkClick, here: { origin: string; pathname: string; search: string }): boolean {
  if (c.button !== 0 || c.modified || c.defaultPrevented || c.download || c.keepsDraft) return false
  if (c.target !== '' && c.target !== '_self') return false
  let to: URL
  try {
    to = new URL(c.href)
  } catch {
    return false
  }
  if (to.origin !== here.origin) return false
  return to.pathname !== here.pathname || to.search !== here.search
}
