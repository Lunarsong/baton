// The leave guard (R361), in the app shell: while an editor holds a draft
// (lib/drafts), an in-app link, Back or Forward asks the house "Discard your
// text?" first. Keep editing stays on the page with the text as it was;
// Discard leaves. A reload or a closed tab gets the browser's own prompt
// (lib/drafts). The router (BrowserRouter) has no blocker, so the guard
// catches a link's click in the capture phase, before the link's own
// handler, and a pop before the router's handler; a pop has already moved
// the address, so the guard puts the page's place back while it asks.
import { useLayoutEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { cx } from '../lib/cx'
import { discardDrafts, draftsSettle, hasDraft, leavesBy, setLeaveAsk, shellAsks } from '../lib/drafts'
import { Button } from '../ui/Button'
import d from '../ui/Dialog.module.css'
import s from './LeaveGuard.module.css'

/** The router's place for this history entry (BrowserRouter keeps it in history.state.idx). */
function idxOf(): number | undefined {
  const i = (window.history.state as { idx?: unknown } | null)?.idx
  return typeof i === 'number' ? i : undefined
}

export function LeaveGuard() {
  const location = useLocation()
  const navigate = useNavigate()
  const ref = useRef<HTMLDialogElement>(null)
  // What Discard does: follows the link, or makes the pop again.
  const [go, setGo] = useState<(() => void) | null>(null)
  const from = useRef<Element | null>(null)
  const here = useRef<{ path: string; idx?: number }>({ path: '' })
  // Pops the guard makes itself, to put the page's place back; the router never sees them.
  const own = useRef(0)
  // Discard pressed while such a pop is under way: the browser drops a second one, so it goes on after the first.
  const after = useRef<(() => void) | null>(null)
  // The ask closes to leave, not to go back to the text.
  const going = useRef(false)

  useLayoutEffect(() => {
    here.current = { path: location.pathname + location.search, idx: idxOf() }
    draftsSettle()
    // The page went by itself while it asked (the session ended), its text with it: there is nothing left to ask.
    if (ref.current?.open && !hasDraft()) {
      going.current = true
      ref.current.close()
    }
  }, [location])

  const ask = (then: () => void) => {
    shellAsks()
    from.current = document.activeElement
    setGo(() => then)
    if (!ref.current?.open) ref.current?.showModal()
  }

  useLayoutEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (!hasDraft()) return
      const a = e.target instanceof Element ? e.target.closest('a[href]') : null
      if (!(a instanceof HTMLAnchorElement) || ref.current?.contains(a)) return
      const click = { button: e.button, modified: e.metaKey || e.ctrlKey || e.shiftKey || e.altKey, defaultPrevented: e.defaultPrevented, href: a.href, target: a.target, download: a.hasAttribute('download'), keepsDraft: !!a.closest('[data-keeps-draft]') }
      if (!leavesBy(click, window.location)) return
      e.preventDefault()
      e.stopPropagation()
      ask(() => (a.isConnected ? a.click() : navigate(a.pathname + a.search + a.hash)))
    }
    const onPop = (e: PopStateEvent) => {
      if (own.current > 0) {
        e.stopImmediatePropagation()
        // Another Back or Forward beside it may take its place, or arrive first: the page's place is put back from where that led.
        const [at, place] = [idxOf(), here.current.idx]
        if (at !== undefined && place !== undefined && at !== place) return window.history.go(place - at)
        own.current--
        const then = after.current
        after.current = null
        then?.()
        return
      }
      const path = window.location.pathname + window.location.search
      if (path === here.current.path) {
        // A place on the same page: a fragment link's new entry takes the next place.
        if (idxOf() === undefined && here.current.idx !== undefined) window.history.replaceState({ ...(window.history.state as object | null), idx: here.current.idx + 1 }, '')
        return
      }
      const idx = idxOf()
      if (!hasDraft() || idx === undefined || here.current.idx === undefined) return
      e.stopImmediatePropagation()
      const delta = idx - here.current.idx
      own.current++
      window.history.go(-delta)
      ask(() => window.history.go(delta))
    }
    // Capture: ahead of a link's handler and of the router's pop handler.
    document.addEventListener('click', onClick, true)
    window.addEventListener('popstate', onPop, true)
    // A control that leaves by navigate() asks through lib/drafts' leaveThen.
    const unset = setLeaveAsk(ask)
    return () => {
      document.removeEventListener('click', onClick, true)
      window.removeEventListener('popstate', onPop, true)
      unset()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- installed once; navigate and ask read refs
  }, [])

  // Keep editing (or Esc) puts the focus back where it was; Discard goes on.
  const closed = () => {
    const stays = !going.current
    going.current = false
    // The browser tells of a close a frame later, when the next ask may be up: that one keeps its leave.
    if (ref.current?.open) return
    setGo(null)
    if (stays && from.current instanceof HTMLElement) from.current.focus()
  }
  const discard = () => {
    going.current = true
    ref.current?.close()
    discardDrafts()
    if (own.current > 0) after.current = go
    else go?.()
  }

  return (
    <dialog ref={ref} className={cx(d.dialog, s.leave)} role="alertdialog" aria-modal="true" aria-labelledby="leave-discard-q" data-testid="leave-discard" onClose={closed}>
      {/* Always drawn (a closed dialog shows nothing), so opening it focuses Keep editing. */}
      <div className={cx(d.discard, s.band)}>
        <span id="leave-discard-q">Discard your text?</span>
        <Button onClick={() => ref.current?.close()}>Keep editing</Button>
        <Button variant="danger" onClick={discard}>
          Discard
        </Button>
      </div>
    </dialog>
  )
}
