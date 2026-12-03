// When a live list shows its new rows at once (R175; C5, P-13). A list
// that holds new rows behind a count ("n new", "n updates", "n new
// entries") does so only while something could move under the person:
// new rows appear at once when the list shows no rows, when the tab was
// hidden since the last read, or when neither the pointer nor the focus is
// in the list and no row's action is in flight. Rows that appear at once
// carry data-fresh for a few seconds: the accent's tint (theme.css), faded,
// or still under reduced motion.
import { useCallback, useEffect, useRef, useState } from 'react'
import { guard } from './guard'

const atOnce = guard('ui_news_at_once', 'a live list holds its new rows behind its count even when nothing would move under the pointer')

/** What a list's new rows wait on, at the moment they would appear. */
export interface Stillness {
  /** The list shows no rows. */
  empty: boolean
  /** The tab was hidden since the list's last read. */
  hidden: boolean
  /** The pointer is over the list. */
  pointer: boolean
  /** The focus is in the list. */
  focus: boolean
  /** A row's action is in flight: a busy button in the list, or an open dialog. */
  busy: boolean
}

/** Whether new rows appear at once rather than behind the list's count. */
export function showAtOnce(s: Stillness): boolean {
  if (atOnce.off()) return false
  return s.empty || s.hidden || (!s.pointer && !s.focus && !s.busy)
}

/**
 * Where the pointer and the focus are, and whether a row's action is in
 * flight, for the elements a list is drawn in (its rows, and a card open
 * beside them).
 */
export function stillnessOf(els: (Element | null)[], doc: Document = document): Pick<Stillness, 'pointer' | 'focus' | 'busy'> {
  const in_ = els.filter((el): el is Element => !!el)
  return {
    pointer: in_.some((el) => el.matches(':hover')),
    focus: in_.some((el) => el.contains(doc.activeElement)),
    // A modal open: a <dialog> only while it is open (the leave guard's is drawn closed on every page), any other element while marked aria-modal.
    busy: !!doc.querySelector('dialog[open], [aria-modal="true"]:not(dialog)') || in_.some((el) => !!el.querySelector('[aria-busy="true"]')),
  }
}

/**
 * Asks, at each read the feed brings, whether its new rows appear at once.
 * The tab counts as hidden from the moment it hides until the next read.
 */
export function useAtOnce(list: () => (Element | null)[]): (empty: boolean) => boolean {
  const hidden = useRef(false)
  useEffect(() => {
    const on = () => {
      if (document.visibilityState === 'hidden') hidden.current = true
    }
    document.addEventListener('visibilitychange', on)
    return () => document.removeEventListener('visibilitychange', on)
  }, [])
  const listRef = useRef(list)
  listRef.current = list
  return useCallback((empty: boolean) => {
    const wasHidden = hidden.current || document.visibilityState === 'hidden'
    hidden.current = false
    return showAtOnce({ empty, hidden: wasHidden, ...stillnessOf(listRef.current()) })
  }, [])
}

/** How long a row that appeared at once stays marked new. */
export const FRESH_MS = 4000

/**
 * The rows that appeared at once, by id, and how many they are, for a
 * polite live region: both for FRESH_MS.
 */
export function useFresh(): { fresh: ReadonlySet<string>; arrived: number; mark: (ids: string[]) => void } {
  const [state, setState] = useState<{ fresh: ReadonlySet<string>; arrived: number }>({ fresh: new Set(), arrived: 0 })
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  const mark = useCallback((ids: string[]) => {
    if (ids.length === 0) return
    clearTimeout(timer.current)
    setState({ fresh: new Set(ids), arrived: ids.length })
    timer.current = setTimeout(() => setState({ fresh: new Set(), arrived: 0 }), FRESH_MS)
  }, [])
  return { ...state, mark }
}
