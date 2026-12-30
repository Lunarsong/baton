// A small read cache (plan section 6): useApi caches each read by a key made
// of its path and parameters, shares it between the components that show it,
// and fetches it again when invalidated, as the feed does when an event
// touches it. A read is fetched again behind each component that mounts it,
// unless it arrived within the time its caller trusts it; and a live event
// the page's own write made fetches nothing that write's invalidation
// already fetched (R375). A read no component shows any longer is stopped
// where it is slow enough to have been asked for again (api/client.ts).
import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { guard } from '../lib/guard'
import { readFor } from '../lib/longRead'

const leaveStops = guard('ui_leave_stops_read', 'a slow read asked for again runs on, on the server, after its page is left')

export interface Snapshot<T> {
  data?: T
  error?: unknown
  loading: boolean
  /** When the data last arrived from the server (ms): data shown from the cache is older than the page. */
  at?: number
}

interface Entry {
  snap: Snapshot<unknown>
  fetcher: () => Promise<unknown>
  stale: boolean
  inflight?: Promise<void>
  /** Ends when the last component showing the read's fetch is gone. */
  left?: AbortController
  gen: number
  /** The page's own writes, by workspace, that the read's last fetch began after: it shows their events. */
  shows?: Readonly<Record<string, number>>
}

const entries = new Map<string, Entry>()
const listeners = new Map<string, Set<() => void>>()
const EMPTY: Snapshot<never> = { loading: true }
/** The newest write each workspace had from this page, by its reply's event_seq: its first event. */
const written: Record<string, number> = {}
/** The first event of each of the page's writes, as ws:seq. */
const writes = new Set<string>()

/**
 * Records that the page's write in workspace ws made the events up to seq
 * (its reply's event_seq). Call it before the write's invalidations: each
 * read they start shows those events, so when the events come live,
 * invalidate(…, heard) passes it by.
 */
export function wrote(ws: string | undefined, seq: number | undefined): void {
  if (!ws || !seq) return
  writes.add(`${ws}:${seq}`)
  if (seq > (written[ws] ?? 0)) written[ws] = seq
}

/** After a restore, whose sequences start lower: asks every read on screen again and forgets the page's own writes. */
export function readAllAgain(): void {
  writes.clear()
  for (const ws of Object.keys(written)) delete written[ws]
  for (const e of entries.values()) e.shows = undefined
  invalidate(() => true)
}

/** A batch of live events of workspace ws, the newest at seq. */
export interface Heard {
  ws: string
  seq: number
}

/** A live event, as heardOf reads it. */
export interface HeardEvent {
  seq: number
  at?: number
  actor?: { handle?: string }
}

/**
 * The batch es heard in ws, for invalidate; undefined when it holds none.
 * A write's events share its first event's time and actor, so each event
 * of one of the page's own writes counts as that first event, which the
 * write's invalidations began after; any other event counts as itself.
 */
export function heardOf(ws: string | undefined, es: readonly HeardEvent[]): Heard | undefined {
  if (!ws || !es.length) return undefined
  const mark = (e: HeardEvent) => `${e.at}|${e.actor?.handle ?? ''}`
  const first = new Map<string, number>()
  for (const e of es) if (writes.has(`${ws}:${e.seq}`)) first.set(mark(e), e.seq)
  const seqs = es.map((e) => {
    const f = first.get(mark(e))
    return f !== undefined && e.seq >= f ? f : e.seq
  })
  return { ws, seq: Math.max(...seqs) }
}

function emit(key: string) {
  for (const l of listeners.get(key) ?? []) l()
}

function set(key: string, snap: Snapshot<unknown>) {
  const e = entries.get(key)
  if (!e) return
  e.snap = snap
  emit(key)
}

/** Whether key's fetch is under way now, as a page's read starts it before the page's next render shows it loading. */
export function fetching(key: string): boolean {
  return !!entries.get(key)?.inflight
}

/** Fetches key now, keeping the data shown until the new data arrives. */
export function refetch(key: string): Promise<void> {
  const e = entries.get(key)
  if (!e) return Promise.resolve()
  if (e.inflight) {
    e.stale = true
    return e.inflight
  }
  e.stale = false
  // A failed fetch shows no new writes: its data's stay those before it.
  const showed = e.shows
  e.shows = { ...written }
  const gen = ++e.gen
  set(key, { ...e.snap, loading: true })
  const left = new AbortController()
  e.left = left
  const p = readFor(left.signal, e.fetcher)
    .then(
      (data) => {
        if (e.gen === gen) set(key, { data, loading: false, at: Date.now() })
      },
      (error) => {
        if (e.gen !== gen) return
        e.shows = showed
        if (left.signal.aborted) {
          // Stopped, not refused: it keeps what it had, and whoever shows it
          // next reads it again.
          const shown = (listeners.get(key)?.size ?? 0) > 0
          e.stale = true
          if (e.snap.data === undefined && !shown && entries.get(key) === e) entries.delete(key)
          else set(key, { data: e.snap.data, loading: shown, at: e.snap.at })
          return
        }
        set(key, { data: e.snap.data, error, loading: false, at: e.snap.at })
      },
    )
    .finally(() => {
      e.inflight = undefined
      if (e.stale && (listeners.get(key)?.size ?? 0) > 0) void refetch(key)
    })
  e.inflight = p
  return p
}

/** Stops key's fetch once no component shows it: call() ends a read it has asked for again, and lets a first try finish. */
function leave(key: string): void {
  if ((listeners.get(key)?.size ?? 0) > 0 || leaveStops.off()) return
  const e = entries.get(key)
  if (e?.inflight) e.left?.abort()
}

/**
 * Marks every cached read whose key matches as stale: those on screen are
 * fetched again, the rest are dropped. For live events (heard), a read
 * whose fetch began after the page's own write of those events is left as
 * it is: it already shows them. Heard as a list (a batch of several
 * workspaces), the read is left only when it shows every one. The reads
 * are sent at once, or as send lets them go.
 */
export function invalidate(match: string | ((key: string) => boolean), heard?: Heard | readonly Heard[], send: (read: () => Promise<void>) => Promise<void> = (read) => read()): void {
  const test = typeof match === 'string' ? (k: string) => k === match || k.startsWith(match + ':') : match
  const all = heard === undefined ? [] : 'ws' in heard ? [heard] : heard
  for (const key of [...entries.keys()]) {
    if (!test(key)) continue
    const shows = entries.get(key)?.shows
    if (all.length && all.every((h) => (shows?.[h.ws] ?? 0) >= h.seq)) continue
    if ((listeners.get(key)?.size ?? 0) > 0) void send(() => refetch(key))
    else entries.delete(key)
  }
}

/** Reads again what is on screen under the keys that match, and waits for it: a form's Save stays busy till what it writes over is what is there now. */
export async function reread(match: string | ((key: string) => boolean)): Promise<void> {
  const reads: Promise<void>[] = []
  invalidate(match, undefined, (read) => {
    const p = read()
    reads.push(p)
    return p
  })
  await Promise.all(reads)
}

/** Replaces a cached read's data, as when a write's reply says what changed. */
export function mutate<T>(key: string, update: (data: T | undefined) => T | undefined): void {
  const e = entries.get(key)
  if (!e) return
  set(key, { ...e.snap, data: update(e.snap.data as T | undefined) })
}

/**
 * Starts a read before any page shows it, so the page that mounts it
 * next finds it under way or done. A read the cache already holds is left
 * as it is. A prefetch that fails is not kept: the page that opens next
 * reads it again rather than showing the error. A page already showing it
 * when it fails shows the error, as its own read's.
 */
export function prefetch<T>(key: string, fetcher: () => Promise<T>): void {
  if (entries.has(key)) return
  const e: Entry = { snap: { loading: true }, fetcher, stale: true, gen: 0 }
  entries.set(key, e)
  void refetch(key).then(() => {
    if (entries.get(key) === e && e.snap.error !== undefined && !e.inflight && (listeners.get(key)?.size ?? 0) === 0) entries.delete(key)
  })
}

/** What forgets each read kept outside the cache (forgetOnClear), and whether it is what the reader typed. */
const forgetters = new Map<() => void, boolean>()

/** Has clearCache, as at sign-out, forget reads kept outside the cache too, as the whole reads of a plan's steps; typed, what the reader wrote, which only that forgets. */
export function forgetOnClear(forget: () => void, typed = false): void {
  forgetters.set(forget, typed)
}

/** Forgets the reads kept outside the cache, as when a redaction took words out of them. */
export function forgetKept(): void {
  for (const [forget, typed] of forgetters) if (!typed) forget()
}

/** Drops every cached read, and every read kept outside the cache, as at sign-out. */
export function clearCache(): void {
  entries.clear()
  for (const forget of forgetters.keys()) forget()
  for (const key of listeners.keys()) emit(key)
}

/** A few minutes: how long a read is trusted that the live feed, or the page's own writes, keep fresh, and that no event of the page's covers past that. */
export const TRUST_FEED = 5 * 60_000
/** A minute: how long a read is trusted that no feed of the page invalidates, such as the members and the templates, and the config off the board (R385). */
export const TRUST_UNHEARD = 60_000
/** How long a read just made is trusted by the next component that mounts it. */
export const TRUST_JUST_READ = 10_000

export interface ReadOptions {
  /**
   * How long (ms) the read is trusted once it arrives: a component that
   * mounts it within that time is shown the cached data and fetches
   * nothing. An invalidation fetches it again at once, as ever.
   */
  trust?: number
}

/**
 * Reads key with fetcher, from the cache when it holds it. A null key reads
 * nothing (a read that waits for another).
 */
export function useApi<T>(key: string | null, fetcher: () => Promise<T>, opts?: ReadOptions): Snapshot<T> & { reload: () => Promise<void> } {
  const trust = opts?.trust ?? 0
  const subscribe = useCallback(
    (l: () => void) => {
      if (!key) return () => {}
      let ls = listeners.get(key)
      if (!ls) listeners.set(key, (ls = new Set()))
      ls.add(l)
      return () => {
        ls.delete(l)
        // The next page may show the same read: it mounts before this runs.
        if (!ls.size) setTimeout(() => leave(key), 0)
      }
    },
    [key],
  )
  const snap = useSyncExternalStore(subscribe, () => (key ? (entries.get(key)?.snap ?? EMPTY) : EMPTY)) as Snapshot<T>

  useEffect(() => {
    if (!key) return
    let e = entries.get(key)
    if (!e) {
      e = { snap: { loading: true }, fetcher, stale: true, gen: 0 }
      entries.set(key, e)
    } else {
      e.fetcher = fetcher
    }
    // Shown from the cache at once, and fetched again behind it unless it
    // arrived within the time trusted.
    const s = e.snap
    const trusted = trust > 0 && !e.stale && s.at !== undefined && s.error === undefined && Date.now() - s.at < trust
    if (!e.inflight && !trusted) void refetch(key)
    // The fetcher is captured per key; a new fetcher for the same key is
    // used on the next fetch.
  }, [key, trust])

  const reload = useCallback(() => (key ? refetch(key) : Promise.resolve()), [key])
  return { ...snap, reload }
}
