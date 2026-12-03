// A ticket opened in place from the board (the owner's report F2): a plain
// click on a card, or Enter on it, opens the ticket in a side panel over the
// board, addressed in the URL as ?peek=KEY, so Back closes it and a shared
// link opens the board with it. A click that asks for a new tab or window
// (Cmd, Ctrl, Shift or Alt held, or the middle button) is the link's own:
// the card's link is the ticket's full page.
import { guard } from './guard'

const plainOnly = guard('ui_peek_plain_click', 'every click on a card opens it in place, so a Cmd-, Ctrl-, Shift- or middle click no longer opens the full page in a new tab or window')

/** The parts of a click the rule reads. */
export interface ClickLike {
  button: number
  metaKey: boolean
  ctrlKey: boolean
  shiftKey: boolean
  altKey: boolean
  defaultPrevented?: boolean
}

/**
 * Whether a click on a card's link opens the ticket in place: a plain click
 * of the main button, which Enter on the focused link also sends; never one
 * that asks for a new tab or window, nor one something already handled.
 */
export function opensInPlace(e: ClickLike): boolean {
  if (e.defaultPrevented) return false
  if (plainOnly.off()) return true
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}

/** The search parameter that names the ticket in place. */
export const PEEK_PARAM = 'peek'

/** The board's search with the ticket in place set, or cleared when key is undefined; the other parameters kept. */
export function peekSearch(search: string, key: string | undefined): string {
  const ps = new URLSearchParams(search)
  if (key) ps.set(PEEK_PARAM, key)
  else ps.delete(PEEK_PARAM)
  const s = ps.toString()
  return s ? `?${s}` : ''
}

/** What the board keeps of its place for a history entry, so Back from a ticket's page finds it as it was. */
export interface BoardPlace {
  /** The board's sideways scroll. */
  x: number
  /** The page's scroll. */
  y: number
  /** On a phone, the state shown. */
  tab?: string
  /** The card last focused or opened. */
  focus?: string
}

const places = new Map<string, BoardPlace>()
const storeKey = 'baton.board-places'
const KEEP = 30

/**
 * Remembers the board's place for a history entry (its location key), in
 * memory and in this tab's session storage, so a reload keeps it too. The
 * newest KEEP entries are kept.
 */
export function rememberPlace(entry: string, place: BoardPlace): void {
  places.delete(entry)
  places.set(entry, place)
  while (places.size > KEEP) places.delete(places.keys().next().value!)
  try {
    sessionStorage.setItem(storeKey, JSON.stringify([...places.entries()]))
  } catch {
    // Storage can be off or full; the place is only a convenience.
  }
}

/** The board's place remembered for a history entry, if any. */
export function recallPlace(entry: string): BoardPlace | undefined {
  if (!places.has(entry)) {
    try {
      const all = JSON.parse(sessionStorage.getItem(storeKey) ?? '[]') as [string, BoardPlace][]
      for (const [k, v] of all) if (!places.has(k) && validPlace(v)) places.set(k, v)
    } catch {
      // Unreadable: nothing remembered.
    }
  }
  return places.get(entry)
}

function validPlace(v: unknown): v is BoardPlace {
  const p = v as BoardPlace
  return !!p && typeof p === 'object' && Number.isFinite(p.x) && Number.isFinite(p.y)
}

/** Forgets every remembered place (tests). */
export function forgetPlaces(): void {
  places.clear()
  try {
    sessionStorage.removeItem(storeKey)
  } catch {
    // Nothing to forget.
  }
}
