import { createContext, useContext, useEffect } from 'react'

/**
 * The arc whose own page shows, so the app bar marks Arcs current there as
 * the arc pages draw it (arc-building.html and the others). Only the ticket
 * page knows a ticket's type, so it says so once it knows the ticket is the
 * config's arc type, and unsays it as it goes; the layout holds the key.
 */
export const ArcPageContext = createContext<(key: string | undefined) => void>(() => {})

/** Says that key's page is an arc's own page while the caller shows it. */
export function useArcPage(key: string | undefined): void {
  const set = useContext(ArcPageContext)
  useEffect(() => {
    if (!key) return
    set(key)
    return () => set(undefined)
  }, [key, set])
}

/**
 * Whether the path is the arc's own page: its key alone does not say so,
 * since a plain ticket opened from the arc is drawn before the arc's page
 * unsays it.
 */
export function onArcPage(pathname: string, arc: string | undefined): boolean {
  return !!arc && pathname === `/t/${arc}`
}
