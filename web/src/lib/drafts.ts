// Open drafts (R361): nothing a person typed is lost by leaving the page.
// An editor holds a draft while it has changes. While one is open, the app
// shell (components/LeaveGuard) asks "Discard your text?" before an in-app
// link, Back or Forward leaves the page, and a reload or a closed tab gets
// the browser's own leave prompt. Product-wide: any editor that calls
// useDraft is covered, and any dialog of the kit that is told it is dirty.
//
// Every field for a person's own words holds one while its text is neither
// sent nor as it was at the start. The fields that hold none: a search or a
// filter, a code or a password, a text only tried, and an editor that keeps
// each change in the browser by itself (the workflow, the arcs' plan, a new
// project).
import { createContext, useContext, useEffect, useLayoutEffect, useRef } from 'react'

/** What a dialog's Discard lets go of: the drafts of the editors in it, never those of the page under it. */
export type Scope = object
interface Draft {
  scope?: Scope
}

const open = new Set<Draft>()
/** Let go by a Discard, their editors not gone yet. */
const passed = new Set<Draft>()

/** The browser's leave prompt, for a reload or a closed tab while a draft is open. */
function warn(e: BeforeUnloadEvent) {
  e.preventDefault()
  // Older engines show the prompt only when returnValue is set.
  e.returnValue = ''
}

function hold(d: Draft) {
  open.add(d)
  if (open.size === 1) window.addEventListener('beforeunload', warn)
}

/** Opens a draft; the function returned closes it. */
export function openDraft(scope?: Scope): () => void {
  const d = { scope }
  hold(d)
  return () => {
    passed.delete(d)
    if (open.delete(d) && open.size === 0) window.removeEventListener('beforeunload', warn)
  }
}

/** Whether any draft is open, or any of one dialog's. */
export function hasDraft(scope?: Scope): boolean {
  return scope ? [...open].some((d) => d.scope === scope) : open.size > 0
}

/** How long a leave may take before what it let go of is held again. */
const LEAVE_MS = 3000
let leaving = false
let late: ReturnType<typeof setTimeout> | undefined

/**
 * Discard: every open draft, or those of one dialog, is let go, so the leave
 * the person asked for goes on. An editor still there once it has gone on
 * (draftsSettle), or that nothing took away, holds its text again.
 */
export function discardDrafts(scope?: Scope) {
  for (const d of open) {
    if (scope && d.scope !== scope) continue
    open.delete(d)
    passed.add(d)
  }
  if (!passed.size) return
  if (!scope) leaving = true
  if (!open.size) window.removeEventListener('beforeunload', warn)
  clearTimeout(late)
  late = setTimeout(() => {
    leaving = false
    draftsSettle()
  }, LEAVE_MS)
}

const leftListeners = new Set<() => void>()
const askListeners = new Set<() => void>()

/** The shell tells of a new address: what a Discard let go of and is still there is held again. */
export function draftsSettle() {
  clearTimeout(late)
  for (const d of passed) hold(d)
  passed.clear()
  if (!leaving) return
  leaving = false
  for (const l of leftListeners) l()
}

/** For what stays over a change of page (the shell's own dialogs): fn runs once a Discard's leave has gone, to close them with the page. */
export function useLeft(fn: () => void) {
  useListener(leftListeners, fn)
}

/** For an ask of an editor's or a dialog's own: fn runs as the shell's comes up, to put that one away, so that one asks at a time. */
export function useShellAsks(fn: () => void) {
  useListener(askListeners, fn)
}

function useListener(set: Set<() => void>, fn: () => void) {
  const latest = useRef(fn)
  latest.current = fn
  useEffect(() => {
    const l = () => latest.current()
    set.add(l)
    return () => void set.delete(l)
  }, [set])
}

/** The shell says that its ask comes up, before it does. */
export function shellAsks() {
  for (const l of askListeners) l()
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

/** The dialog an editor is in (ui/Dialog gives it). */
export const DraftScope = createContext<Scope | undefined>(undefined)

/**
 * Holds a draft while changed is true, and closes it when the editor goes:
 * in the same commit, so that a key pressed next already asks, and an editor
 * that went with its page holds nothing on the next one. changed is false
 * while the text is sent.
 */
export function useDraft(changed: boolean, of?: Scope) {
  const within = useContext(DraftScope)
  const scope = of ?? within
  useLayoutEffect(() => (changed ? openDraft(scope) : undefined), [changed, scope])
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
