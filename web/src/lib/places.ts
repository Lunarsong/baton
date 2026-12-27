// A page's place for each history entry (its location key), so Back, or
// Forward, to the entry finds the page as it was left while a fresh visit,
// an entry of its own, starts afresh: the board's (peek.ts) and Progress's
// (pages/progress/place.ts).

export interface Places<T> {
  /** Remembers an entry's place, in memory and in this tab's session storage, so a reload keeps it too. The newest KEEP entries are kept. */
  remember: (entry: string, place: T) => void
  /** The place remembered for an entry, if any. */
  recall: (entry: string) => T | undefined
  /** Forgets every place (tests). */
  forget: () => void
}

const KEEP = 30

/**
 * The places of one page, under storeKey in session storage; valid says a
 * stored value is one. reloads says an entry's place outlives this page
 * load: every entry's, unless given.
 */
export function placesOf<T>(storeKey: string, valid: (v: unknown) => v is T, reloads: (entry: string) => boolean = () => true): Places<T> {
  const places = new Map<string, T>()
  return {
    remember(entry, place) {
      places.delete(entry)
      places.set(entry, place)
      while (places.size > KEEP) places.delete(places.keys().next().value!)
      try {
        sessionStorage.setItem(storeKey, JSON.stringify([...places.entries()].filter(([k]) => reloads(k))))
      } catch {
        // Storage can be off or full; the place is only a convenience.
      }
    },
    recall(entry) {
      if (!places.has(entry)) {
        try {
          const all = JSON.parse(sessionStorage.getItem(storeKey) ?? '[]') as [string, unknown][]
          for (const [k, v] of all) if (!places.has(k) && valid(v)) places.set(k, v)
        } catch {
          // Unreadable: nothing remembered.
        }
      }
      return places.get(entry)
    },
    forget() {
      places.clear()
      try {
        sessionStorage.removeItem(storeKey)
      } catch {
        // Nothing to forget.
      }
    },
  }
}
