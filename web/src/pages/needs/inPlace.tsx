// The Dashboard's rows open in place (R471; bat9 ask 1 B): one row at a time
// grows under its title, at every width, to hold its item: a decision's
// card with Send, a question's ticket summary with the reply box, a
// ticket's summary with its actions. Its head says the kind and its place
// ("Decide · 1 of 7"), links the full page (Share, Change kind, Withdraw,
// the crumbs and the history stay there) and closes it. Escape, Close, or
// opening another row closes it; K and J move between rows, opening the
// next when one is open. Focus goes to the item's first control once it
// has loaded, and back to the row's title when it closes. An item holding
// a draft (a comment, a choice, a reply typed) stays mounted, hidden, when
// its row closes, so opening the row again brings the draft back (R361).
//
// Send is R471's one move under the user (R175 holds for the rest): the
// answered row leaves the list, the Sent line over the list says what was
// sent with Undo for a moment, and the next row opens. A leaving row stays
// mounted, hidden, so a send still in its undo window can be stopped and a
// failed one comes back with its card.
import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode, type RefObject } from 'react'
import { Link } from 'react-router'
import { Check, ChevronUp } from '../../icons'
import { undoWindowMs } from '../../lib/decisions'
import { liveHolds, showHold, undoHold, watchHolds, type Card as HoldCard, type Hold } from '../../lib/heldSend'
import { isTypingTarget } from '../../lib/keys'
import { nextAfter, placeOf, sentWords, stepIn } from '../../lib/needsOpen'
import { useShortcuts } from '../../lib/shortcuts'
import { Button } from '../../ui/Button'
import s from './Needs.module.css'

export interface SentLine {
  /** The row it is about: a row speaks over its own line, never over another's that can still be undone. */
  id?: string
  words: string
  /** Undo while it can still be done; none once it cannot. */
  undo?: () => void
  /** What Undo does, for a screen reader. */
  undoWords?: string
  /**
   * A countdown: when it ends, and the words with so many seconds left, 0
   * once it has. The line counts by itself, so it goes on when its row is
   * drawn again or dropped; at 0 Undo goes.
   */
  count?: { until: number; words: (secs: number) => string }
  /** The held Send it shows, so that the toasts don't. */
  hold?: Hold
}

/** A held Send's line, counting down with its Undo; then that it is going, or gone. */
export function heldLine(id: string, h: Hold): SentLine {
  const of = h.held.line!
  const at = (secs: number) => sentWords({ ...of, phase: secs ? 'waiting' : 'sending', secs })
  if (h.phase !== 'waiting') return { id, hold: h, words: h.phase === 'sent' ? sentWords({ ...of, phase: 'sent' }) : at(0) }
  const left = h.pending.left()
  return { id, hold: h, words: at(Math.ceil(left / 1000)), undo: () => void undoHold(h), undoWords: `stops it before it is sent; ${of.key} opens again`, count: { until: Date.now() + left, words: at } }
}

/** The row of what a held Send is about, wherever it was pressed: a decision's own, or the ticket whose approval it leans on. */
function rowOfHold(list: HTMLElement | null, h: Hold): string | undefined {
  const key = h.held.line?.key
  const li = key && [...(list?.querySelectorAll<HTMLElement>('[data-open-id]') ?? [])].find((el) => (/-D\d+$/.test(key) ? el.dataset.object === key : el.dataset.kind === 'approval' && el.dataset.ticket === key))
  return li ? li.dataset.openId : undefined
}

export interface InPlace {
  open?: string
  leaving: ReadonlySet<string>
  /** The rows whose item holds a draft: closed, it stays mounted and hidden, the draft in it. */
  drafts: ReadonlySet<string>
  /** An item says whether it holds a draft. */
  drafted: (id: string, has: boolean) => void
  toggle: (id: string) => void
  close: (refocus?: boolean) => void
  /** Send: the row leaves the list, the line says so, the next row opens. */
  leave: (id: string, line: SentLine) => void
  /** The Sent line's words. */
  say: (line: SentLine | undefined) => void
  /** The line goes, if it is the row's. */
  drop: (id: string) => void
  /** Undo, or a send that failed: the row comes back and opens again. */
  back: (id: string) => void
  place: (id: string) => { n: number; of: number } | undefined
  /** A row's dialog opened (1) or closed (-1): while one is open the list stays as shown. */
  hold: (by: 1 | -1) => void
  /** The open item has loaded: focus goes to its first control when it was opened to be used. */
  ready: (id: string, body: HTMLElement | null) => void
}

export const InPlaceContext = createContext<InPlace | undefined>(undefined)
export const useInPlace = () => useContext(InPlaceContext)
/** By ticket key, the newest event the list's feed heard that may change the ticket's open questions: the box that answers one reads them again (BAT-325). */
export const QuestionsHeard = createContext<ReadonlyMap<string, number>>(new Map())

/** The line, as what shows a held Send. */
const LINE: HoldCard = { shows: true }

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex="0"]'
/** The row of an item that opens in place. */
export const rowSel = (id: string) => `[data-open-id="${id.replace(/["\\]/g, '\\$&')}"]`

/** The rows that open in place, in the page's order, leaving ones left out. */
function orderOf(list: HTMLElement | null): string[] {
  return [...(list?.querySelectorAll<HTMLElement>('[data-open-id]') ?? [])].filter((el) => !el.closest('[hidden]')).map((el) => el.dataset.openId ?? '')
}

export function useInPlaceHost(list: RefObject<HTMLElement | null>): { ctx: InPlace; line?: SentLine; said: string; held: boolean } {
  const [open, setOpen] = useState<string>()
  const [leaving, setLeaving] = useState<ReadonlySet<string>>(new Set())
  const [line, setLine] = useState<SentLine>()
  const [said, setSaid] = useState('')
  const openRef = useRef(open)
  openRef.current = open
  const lineRef = useRef(line)
  lineRef.current = line
  const leavingRef = useRef(leaving)
  leavingRef.current = leaving
  const [holds, setHolds] = useState(0)
  const hold = useCallback((by: 1 | -1) => setHolds((n) => n + by), [])
  const [drafts, setDrafts] = useState<ReadonlySet<string>>(new Set())
  const drafted = useCallback((id: string, has: boolean) => {
    setDrafts((ids) => {
      if (ids.has(id) === has) return ids
      const next = new Set(ids)
      if (has) next.add(id)
      else next.delete(id)
      return next
    })
  }, [])
  // The row whose item takes the focus once it has loaded, and where the
  // focus was when it opened: a focus the person moved meanwhile stays.
  const wants = useRef<string | undefined>(undefined)
  const wantsFrom = useRef<Element | null>(null)
  // A Send opened the open row: its title is to be shown once that Send is drawn.
  const showNext = useRef(false)

  const titleOf = useCallback((id: string) => list.current?.querySelector<HTMLElement>(`${rowSel(id)} [data-open-title]`) ?? null, [list])
  const openRow = useCallback(
    (id: string | undefined) => {
      wants.current = id
      wantsFrom.current = document.activeElement
      setOpen(id)
      if (id) titleOf(id)?.scrollIntoView?.({ block: 'nearest' })
    },
    [titleOf],
  )
  // Once the sent row is hidden and the line drawn, which each move the next
  // row: its title is scrolled clear of the line, where it is not already.
  useLayoutEffect(() => {
    if (!showNext.current) return
    showNext.current = false
    if (openRef.current) titleOf(openRef.current)?.scrollIntoView?.({ block: 'nearest' })
  })
  const close = useCallback(
    (refocus = false) => {
      const was = openRef.current
      wants.current = undefined
      setOpen(undefined)
      if (refocus && was) titleOf(was)?.focus()
    },
    [titleOf],
  )
  // tick marks a countdown, which a screen reader is not told.
  // The held Send the line shows: another's line, or none, gives it to the toasts.
  const shows = useRef<{ h: Hold; off: () => void }>(undefined)
  const put = useCallback((l: SentLine | undefined, tick = false) => {
    lineRef.current = l
    if (shows.current?.h !== l?.hold) {
      shows.current?.off()
      shows.current = l?.hold && { h: l.hold, off: showHold(l.hold, LINE) }
    }
    setLine(l)
    if (!tick) setSaid(l?.words ?? '')
  }, [])
  const say = useCallback(
    (l: SentLine | undefined) => {
      const cur = lineRef.current
      // A row's news never covers another row's Undo, but a screen reader
      // is still told it, after the line it gives way to.
      if (l?.id && cur?.id !== l.id && cur?.undo) return setSaid(l.words)
      put(l)
    },
    [put],
  )
  // A sent row the list has dropped is forgotten, so the row shows if the list brings it back.
  const kept = useCallback(
    (ids: ReadonlySet<string>) => new Set([...ids].filter((x) => list.current?.querySelector(rowSel(x)))),
    [list],
  )
  const ctx = useMemo<InPlace>(
    () => ({
      open,
      leaving,
      drafts,
      drafted,
      toggle: (id) => (openRef.current === id ? close(true) : openRow(id)),
      close,
      leave: (id, l) => {
        const gone = kept(leavingRef.current).add(id)
        const next = nextAfter(orderOf(list.current), id, gone)
        leavingRef.current = gone
        setLeaving(gone)
        put(l)
        openRow(next)
        showNext.current = true
        if (!next) list.current?.closest('main')?.querySelector<HTMLElement>('h1')?.focus()
      },
      say,
      drop: (id) => {
        if (lineRef.current?.id === id) put(undefined)
      },
      back: (id) => {
        const still = kept(leavingRef.current)
        still.delete(id)
        leavingRef.current = still
        setLeaving(still)
        openRow(id)
      },
      place: (id) => placeOf(orderOf(list.current), id),
      hold,
      ready: (id, body) => {
        if (wants.current !== id || !body) return
        wants.current = undefined
        // Moved by the person while the item loaded (another title, a
        // field): K and J keep working from there.
        const at = document.activeElement
        if (at && at !== document.body && at !== wantsFrom.current && !body.contains(at)) return
        body.querySelector<HTMLElement>(FOCUSABLE)?.focus()
      },
    }),
    [open, leaving, drafts, drafted, close, openRow, say, put, kept, list, hold],
  )

  useEffect(() => {
    const count = line?.count
    if (!count) return
    const t = setInterval(() => {
      const secs = Math.max(0, Math.ceil((count.until - Date.now()) / 1000))
      const words = count.words(secs)
      if (secs === 0) put({ id: line.id, words, hold: line.hold })
      else if (words !== line.words) put({ ...line, words }, true)
    }, 200)
    return () => clearInterval(t)
  }, [line, put])

  // The line stays for the undo window, Undo with it; a countdown renews it each second.
  useEffect(() => {
    if (!line) return
    const t = setTimeout(() => {
      put(undefined)
      setLeaving((ids) => (leavingRef.current = kept(ids)))
    }, Math.max(4000, undoWindowMs()))
    return () => clearTimeout(t)
  }, [line, put, kept])

  // Escape closes the open row, unless a dialog over it has the key. In a
  // field of the row holding typed text it only leaves the field for the
  // row's title, the draft kept, as the decision page never drops one.
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || document.querySelector('dialog[open]')) return
      e.preventDefault()
      const t = e.target
      if ((t instanceof HTMLTextAreaElement || t instanceof HTMLInputElement) && isTypingTarget(t) && t.value !== '' && t.closest('[data-open]')) return void titleOf(open)?.focus()
      close(true)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, close, titleOf])

  // The rows held, wherever their Send was pressed: off the list and out of
  // its counts while it counts, the newest on the line, those before it with
  // the toasts. Nothing opens for one that was held before the page did.
  useSyncExternalStore(watchHolds, liveHolds)
  const heldRows = useRef(new Map<Hold, string>())
  useLayoutEffect(() => {
    const rows = heldRows.current
    let fresh: Hold | undefined
    for (const h of liveHolds()) {
      const id = rowOfHold(list.current, h)
      if (!id || rows.get(h) === id) continue
      rows.set(h, id)
      if (leavingRef.current.has(id)) continue
      fresh = h
      leavingRef.current = new Set(leavingRef.current).add(id)
      if (openRef.current === id) setOpen(undefined)
    }
    if (fresh) {
      setLeaving(leavingRef.current)
      if (!lineRef.current?.undo) put(heldLine(rows.get(fresh)!, fresh))
    }
    for (const [h, id] of rows) {
      const mine = lineRef.current?.hold === h
      if (h.phase === 'waiting') continue
      if (h.phase === 'sending') {
        if (mine && lineRef.current?.undo) put(heldLine(id, h))
        continue
      }
      rows.delete(h)
      if (h.phase === 'sent') {
        if (mine) put(heldLine(id, h))
        continue
      }
      // Undone or refused: the row comes back open, if the list still has it.
      const there = list.current?.querySelector(rowSel(id))
      if (mine) put(h.phase === 'undone' && there ? { id, words: `Not sent: ${h.held.line!.key} is back in the list.` } : undefined)
      if (there) ctx.back(id)
    }
  })
  useEffect(() => () => {
    shows.current?.off()
    shows.current = undefined
  }, [])

  // K and J: the next or previous row; with one open, it opens there.
  useShortcuts((a) => {
    if (a === 'undo' && lineRef.current?.undo) {
      lineRef.current.undo()
      return true
    }
    if (a !== 'down' && a !== 'up') return false
    const at = openRef.current ?? (document.activeElement?.closest<HTMLElement>('[data-open-id]')?.dataset.openId || undefined)
    const to = stepIn(orderOf(list.current), at, a === 'down' ? 1 : -1)
    if (!to) return false
    if (openRef.current) openRow(to)
    else titleOf(to)?.focus()
    return true
  })
  return { ctx, line, said, held: holds > 0 }
}

/** Tells the page the room a pinned line takes under the app bar, or that none does. */
function pinned(p: HTMLElement | null) {
  const root = document.documentElement.style
  if (p && getComputedStyle(p).position === 'sticky') root.setProperty('--pinned-h', `${p.offsetHeight + 8}px`)
  else root.removeProperty('--pinned-h')
}

/**
 * The Sent line over the list: what was sent, and Undo while it can be done.
 * It stays under the app bar as the page scrolls, so its height goes to the
 * page's scroll padding (theme.css): what is scrolled to, or takes the
 * focus, stops clear of it (WCAG 2.4.11).
 */
export function SentLineView({ line, said }: { line?: SentLine; said: string }) {
  const el = useRef<HTMLParagraphElement>(null)
  // Each time it is drawn, as its words may take more lines, and before the next row's title is scrolled to.
  useLayoutEffect(() => pinned(el.current))
  useLayoutEffect(() => {
    const again = () => pinned(el.current)
    window.addEventListener('resize', again)
    return () => {
      window.removeEventListener('resize', again)
      pinned(null)
    }
  }, [])
  return (
    <>
      <span className="sr-only" role="status" data-testid="needs-sent-said">
        {said}
      </span>
      {line && (
        <p className={s.sent} ref={el} data-testid="needs-sent">
          <Check size={14} />
          <span>{line.words}</span>
          {line.undo && (
            <Button variant="link" size="sm" className={s.sentUndo} onClick={line.undo} data-testid="needs-sent-undo">
              Undo{line.undoWords && <span className="sr-only">: {line.undoWords}</span>}
            </Button>
          )}
        </p>
      )}
    </>
  )
}

const OpenReady = createContext<() => void>(() => {})
/** Called by an open item once it has loaded, so the focus can go to it. */
export function useOpenReady(loaded: boolean) {
  const ready = useContext(OpenReady)
  useEffect(() => {
    if (loaded) ready()
  }, [loaded, ready])
}

/**
 * An item says whether it holds a draft, in the commit that changes it, so
 * a Close pressed at once keeps it; the draft goes with the item.
 */
export function useDrafted(id: string, has: boolean) {
  const drafted = useInPlace()?.drafted
  useLayoutEffect(() => {
    if (!drafted || !has) return
    drafted(id, true)
    return () => drafted(id, false)
  }, [drafted, id, has])
}

/** While a row's dialog is open, the list stays as shown: a read that drops the row waits, so what is typed in the dialog stays. */
export function useHoldList(open: boolean) {
  const hold = useInPlace()?.hold
  useLayoutEffect(() => {
    if (!hold || !open) return
    hold(1)
    return () => hold(-1)
  }, [hold, open])
}

/** The open row's part under its title: its head, then the item; hidden while the row is closed or leaving. */
export function RowOpen({ id, kind, label, href, hidden, children }: { id: string; kind: string; label: string; href: string; hidden?: boolean; children: ReactNode }) {
  const ip = useInPlace()
  const body = useRef<HTMLDivElement>(null)
  const [at, setAt] = useState<{ n: number; of: number }>()
  useLayoutEffect(() => {
    if (!hidden) setAt(ip?.place(id))
  }, [ip, id, hidden])
  const ready = useCallback(() => ip?.ready(id, body.current), [ip, id])
  return (
    <div className={s.open} hidden={hidden || undefined} id={`needs-open-${id}`} role="region" aria-label={`${label}, open here`} data-testid="needs-open-item">
      <div className={s.openHead}>
        <span className={s.openPlace} data-testid="needs-open-place">
          {kind}
          {at ? ` · ${at.n} of ${at.of}` : ''}
        </span>
        <Link className={s.openPage} to={href} data-testid="needs-open-page">
          Open the full page <span aria-hidden="true">↗</span>
        </Link>
        <Button variant="ghost" size="sm" className={s.openClose} icon={<ChevronUp size={14} />} onClick={() => ip?.close(true)} data-testid="needs-open-close">
          Close
        </Button>
      </div>
      <div className={s.openBody} ref={body}>
        <OpenReady.Provider value={ready}>{children}</OpenReady.Provider>
      </div>
    </div>
  )
}
