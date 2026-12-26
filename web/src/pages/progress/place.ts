// The reader's place on the Progress page (BAT-66), kept for the history
// entry as the board keeps its own: the days on screen, the lists opened and
// how much of each, the scroll, and the link followed. Back from a ticket,
// or Forward to the page, finds them again. The days are read again behind
// it, so one that changed since shows what it holds now under the same open
// lists; where the followed link's ticket has left its day, the day's
// heading takes the focus.
import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useRef, useState, type RefObject, type SyntheticEvent } from 'react'
import { useLocation } from 'react-router'
import { placesOf } from '../../lib/places'
import type { DayRead } from '../../lib/progress'

/** A day on screen, as its last read left it. */
export type ShownDay = DayRead & { asOf: number; title?: string }

/** A link, or a button of a ticket's row: the nth with its href, or the nth button, in its row, else its day, else the page. */
interface Followed {
  day?: string
  ticket?: string
  href?: string
  n: number
}

interface ProgressPlace {
  y: number
  loads: number
  reads: [number, ShownDay][]
  opened: [string, boolean | number][]
  at?: Followed
}

const valid = (v: unknown): v is ProgressPlace => {
  const p = v as ProgressPlace
  return !!p && typeof p === 'object' && Number.isFinite(p.y) && Number.isFinite(p.loads) && Array.isArray(p.reads) && Array.isArray(p.opened)
}

// The first entry of a page load is always named default: a place it had
// before a reload may be another visit's.
export const progressPlaces = placesOf('baton.progress-places', valid, (entry) => entry !== 'default')

/** The elements a Followed counts among, inside its scope. */
const alike = (scope: Element, href?: string): HTMLElement[] => (href === undefined ? [...scope.querySelectorAll('button')] : [...scope.querySelectorAll('a')].filter((a) => a.getAttribute('href') === href))

function followedOf(page: Element, el: Element | null): Followed | undefined {
  if (!el || !page.contains(el)) return undefined
  const day = el.closest('[data-day]')
  const row = el.closest('[data-ticket]')
  const href = el.getAttribute('href') ?? undefined
  if (href === undefined && !row) return undefined
  return { day: day?.getAttribute('data-day') ?? undefined, ticket: row?.getAttribute('data-ticket') ?? undefined, href, n: alike(row ?? day ?? page, href).indexOf(el as HTMLElement) }
}

const dayOf = (page: Element, f: Followed) => (f.day === undefined ? null : page.querySelector(`[data-day="${f.day}"]`))

function find(page: Element, f: Followed): HTMLElement | undefined {
  const day = f.day === undefined ? page : dayOf(page, f)
  const scope = f.ticket === undefined ? day : day?.querySelector(`[data-ticket="${f.ticket}"]`)
  return scope ? alike(scope, f.href)[f.n] : undefined
}

/** Whether nothing holds the focus: an element that had it has gone, or none did. */
export function focusLost(): boolean {
  const on = document.activeElement
  return !on || on === document.body || on.id === 'main'
}

const Opened = createContext<{ opened: Map<string, boolean | number>; drawn: () => void }>({ opened: new Map(), drawn: () => {} })
export const OpenedProvider = Opened.Provider

/** What the reader opened, or how much of it, under a name of its own on the page: kept with the place while it is on screen. */
export function useOpened<T extends boolean | number | null>(name: string, start: T): [T, (v: T) => void] {
  const { opened } = useContext(Opened)
  const [v, set] = useState<T>(() => (opened.get(name) as T | undefined) ?? start)
  useLayoutEffect(() => {
    if (v === null || v === start) return
    opened.set(name, v)
    return () => void opened.delete(name)
  }, [opened, name, v, start])
  return [v, set]
}

/** Tells the page that a list's read has arrived or failed: a place waits until every list it holds is drawn. */
export function useDrawn(read: { data?: unknown; error?: unknown }): void {
  const { drawn } = useContext(Opened)
  useLayoutEffect(drawn, [drawn, read.data, read.error])
}

/**
 * This entry's place: what it had when it was left, if it was here before;
 * and keep, which says what is on screen now, for when it is left. list is
 * the days; what is still being read there says data-waiting.
 */
export function usePlace(list: RefObject<HTMLElement | null>) {
  const { key } = useLocation()
  const [saved] = useState(() => progressPlaces.recall(key))
  const [opened] = useState(() => new Map(saved?.opened))
  const pending = useRef(saved)
  const held = useRef<Followed>(undefined)
  const now = useRef<{ loads: number; reads: ReadonlyMap<number, ShownDay> }>({ loads: 1, reads: new Map() })
  const last = useRef<Element | null>(null)

  // Kept as the entry is left, while the page is still drawn. One left
  // before its place was found again keeps the place it had.
  useLayoutEffect(
    () => () => {
      const page = list.current?.parentElement
      if (!page) return
      progressPlaces.remember(key, pending.current ?? { y: window.scrollY, loads: now.current.loads, reads: [...now.current.reads], opened: [...opened], at: followedOf(page, last.current) })
    },
    [key, list, opened],
  )

  const drawn = useCallback(() => {
    const page = list.current?.parentElement
    if (!page) return
    const p = pending.current
    if (p && !page.querySelector('[data-waiting]')) {
      pending.current = undefined
      held.current = p.at
      window.scrollTo({ left: window.scrollX, top: p.y, behavior: 'instant' })
      if (p.at && focusLost()) find(page, p.at)?.focus({ preventScroll: true })
    }
    // Its ticket has left the day, now or as the day is read again.
    const at = held.current
    if (!at || !focusLost() || find(page, at)) return
    held.current = undefined
    dayOf(page, at)?.querySelector<HTMLElement>('h2')?.focus({ preventScroll: true })
  }, [list])
  useLayoutEffect(drawn)

  // A reader who moves on while the days are still being read stays there.
  useEffect(() => {
    const kinds = ['wheel', 'touchmove', 'keydown', 'pointerdown'] as const
    const moved = () => {
      pending.current = undefined
      held.current = undefined
    }
    for (const k of kinds) window.addEventListener(k, moved, { passive: true })
    return () => {
      for (const k of kinds) window.removeEventListener(k, moved)
    }
  }, [])

  const [context] = useState(() => ({ opened, drawn }))
  // The link or button last focused or pressed: Safari gives a pressed link no focus.
  const follow = (e: SyntheticEvent) => {
    last.current = (e.target as Element).closest('a, button')
  }
  return { saved, context, keep: (loads: number, reads: ReadonlyMap<number, ShownDay>) => void (now.current = { loads, reads }), follows: { onFocusCapture: follow, onClickCapture: follow } }
}
