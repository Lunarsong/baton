import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { useLocation, useSearchParams } from 'react-router'
import { guard } from './guard'

const queryFromAddress = guard(
  'ui_query_from_address',
  "a change to the page's query starts from the last render, so a second change made before the first has rendered (a search typed right after a chip is chosen) writes the first one back",
)

/**
 * A page's section, brought to the top when the address names it
 * (/me#signins): once it is ready, so that nothing read later pushes it
 * away, and again when a link to it is followed; a later read moves
 * nothing, nor one that makes it ready a second time.
 */
export function useNamedSection(id: string, ready = true, block: ScrollLogicalPosition = 'start') {
  const ref = useRef<HTMLElement>(null)
  const { hash, key } = useLocation()
  const shown = useRef<string>(undefined)
  useEffect(() => {
    if (hash !== `#${id}`) shown.current = undefined
    else if (ready && shown.current !== key) {
      shown.current = key
      ref.current?.scrollIntoView({ block })
    }
  }, [hash, key, id, ready, block])
  return ref
}

/** Whether a media query matches, following changes; false where the window has no matchMedia (a test's DOM). */
export function useMedia(query: string): boolean {
  return useSyncExternalStore(
    (cb) => {
      if (typeof window.matchMedia !== 'function') return () => {}
      const m = window.matchMedia(query)
      m.addEventListener('change', cb)
      return () => m.removeEventListener('change', cb)
    },
    () => typeof window.matchMedia === 'function' && window.matchMedia(query).matches,
    () => false,
  )
}

/** The phone layout's breakpoint (plan section 6): below 700 CSS pixels. */
export function usePhone(): boolean {
  return useMedia('(max-width: 699px)')
}

/** The time now, updated every `every` ms, for "4 min ago" and countdowns. */
export function useNow(every = 30_000): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), every)
    return () => clearInterval(t)
  }, [every])
  return now
}

/** A value kept in this browser's storage; storage that fails leaves the default. */
export function useStored<T extends string>(key: string, fallback: T, allowed: readonly T[]): [T, (v: T) => void] {
  const [v, setV] = useState<T>(() => {
    try {
      const s = localStorage.getItem(key) as T | null
      return s && allowed.includes(s) ? s : fallback
    } catch {
      return fallback
    }
  })
  const set = (x: T) => {
    setV(x)
    try {
      localStorage.setItem(key, x)
    } catch {
      // A convenience only.
    }
  }
  return [v, set]
}

/**
 * Whether an element's content is cut by its box (a line clamp or an
 * ellipsis), followed as it resizes; false once nothing is cut.
 */
export function useOverflow<T extends HTMLElement>(ref: { current: T | null }, deps: unknown[] = []): boolean {
  const [over, setOver] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const check = () => setOver(el.scrollHeight > el.clientHeight + 1 || el.scrollWidth > el.clientWidth + 1)
    check()
    const ro = new ResizeObserver(check)
    ro.observe(el)
    return () => ro.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps)
  return over
}

/** The ticket page's two-column top screen (appendix C4): from 1,200 pixels. */
export function useTwoColumns(): boolean {
  return useMedia('(min-width: 1200px)')
}

/**
 * Moves the cursor to the first field in root that needs attention, scrolled
 * to the middle: a field marked aria-invalid, or the first control inside a
 * group so marked (a CheckList's fieldset). Nothing happens when none is.
 */
export function focusFirstInvalid(root: ParentNode | null): void {
  const first = root?.querySelector<HTMLElement>('[aria-invalid="true"]')
  if (!first) return
  const target = first.matches('input, select, textarea') ? first : (first.querySelector<HTMLElement>('input, select, textarea') ?? first)
  target.scrollIntoView({ block: 'center' })
  target.focus({ preventScroll: true })
}

/**
 * The page's query, and a setter that changes some of its keys in place,
 * replacing the history entry; an empty value removes a key, and the other
 * keys are kept. The setter starts from the address as it is now, not from
 * the last render: BrowserRouter applies each navigation in a React
 * transition, so an input event can render before it does, and a query
 * built from the rendered params would write back what the waiting
 * navigation changed (Team's chip was lost to a search typed right after
 * it). The browser's address is current at once: the router changes it
 * before it renders.
 */
export function useQuery(): [URLSearchParams, (changes: Record<string, string>) => void] {
  const [params, setParams] = useSearchParams()
  const set = useCallback(
    (changes: Record<string, string>) => {
      const next = new URLSearchParams(queryFromAddress.off() ? params : window.location.search)
      for (const [k, v] of Object.entries(changes)) {
        if (v) next.set(k, v)
        else next.delete(k)
      }
      setParams(next, { replace: true })
    },
    [params, setParams],
  )
  return [params, set]
}
