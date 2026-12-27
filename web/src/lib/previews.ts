// A picture whose preview is being made shows itself once it is there. The
// server makes a picture's thumbnail a moment after its upload and records
// no event for it, so a read in that moment says `pending`, and each place
// that draws the picture says "On its way". While such a picture is on the
// page, this asks for its own row (attachment.get) until its state is
// another, and every place that draws it changes at once.
//
//   usePictures(pictures)        pictures as the kit draws them
//   usePreviews(rows, ticket?)   a read's refs or rows (the ticket, when a
//                                row does not name it)
//
// Both return the list they were given, or, once something is known of a
// pending one, a list with that one's state changed. What a read says
// stands, whenever it says anything but pending.
//
// One schedule for the page: a picture is asked for a second after it is
// drawn, then after waits each 1.6 times the last, to a minute, and 12
// times in all, about five minutes; then it stays "On its way", as its
// state is. A picture drawn in three places is asked for once, at most
// three are asked for at a time, and none in a hidden tab or once nothing
// draws it. An ask that changes nothing draws nothing, so a screen reader
// hears of the picture once, when it shows.
import { useCallback, useMemo, useSyncExternalStore } from 'react'
import { api, ApiError, call } from '../api/client'
import { forgetOnClear } from '../api/useApi'
import type { Picture } from '../ui/Thumbnail'
import { pictureFiles, type AttachmentState } from './attachments'
import { guard } from './guard'

const asks = guard('ui_preview_asks', 'a picture whose preview is being made says "On its way" until the page is read again')

/** How long after a picture is drawn it is first asked for. */
export const FIRST_MS = 1_000
/** Each wait is this many times the last, up to LONGEST_MS. */
export const GROWTH = 1.6
export const LONGEST_MS = 60_000
/** How many times a picture is asked for. */
export const ASKS = 12
/** How many pictures are asked for at a time. */
export const AT_ONCE = 3
/** How long an ask may go without an answer. */
const HUNG_MS = 20_000

/** How long after its nth ask a picture is asked for again. */
export function waitAfter(n: number): number {
  return Math.min(LONGEST_MS, Math.round(FIRST_MS * GROWTH ** n))
}

/** A picture on the page whose preview is being made. */
interface Waiting {
  ticket: string
  id: string
  /** How many places draw it. */
  places: number
  asked: number
  due: number
  asking: boolean
}

/** What was learnt of each picture a read said was pending, by its place. */
const learnt = new Map<string, AttachmentState>()
const waiting = new Map<string, Waiting>()
const drawers = new Set<() => void>()
let timer: ReturnType<typeof setTimeout> | undefined

const placeOf = (ticket: string, id: string) => `${ticket}/${id}`

/** Asks for each picture whose time has come, and wakes for the next. */
function plan(): void {
  clearTimeout(timer)
  timer = undefined
  if (document.visibilityState === 'hidden') return
  const now = performance.now()
  let free = AT_ONCE
  for (const w of waiting.values()) if (w.asking) free--
  let next = Infinity
  for (const w of waiting.values()) {
    if (w.asking || w.asked >= ASKS) continue
    if (w.due > now) next = Math.min(next, w.due)
    // One past the limit goes when an ask is answered, which plans again.
    else if (free > 0) {
      free--
      void ask(w)
    }
  }
  if (next < Infinity) timer = setTimeout(plan, next - now)
}

async function ask(w: Waiting): Promise<void> {
  w.asking = true
  w.asked++
  let state: AttachmentState = 'pending'
  try {
    const read = await call(() => api.GET('/v1/tickets/{key}/attachments/{id}', { params: { path: { key: w.ticket, id: w.id } }, signal: AbortSignal.timeout(HUNG_MS) }), { once: true })
    state = read.attachment.state
  } catch (e) {
    const p = e instanceof ApiError ? e.problem : undefined
    if (p?.status === 410) state = p.state === 'redacted' ? 'redacted' : 'withdrawn'
    // It may not be read any more: asking again would say the same.
    else if (p && [401, 403, 404].includes(p.status)) w.asked = ASKS
  }
  w.asking = false
  w.due = performance.now() + waitAfter(w.asked)
  if (state !== 'pending') {
    const place = placeOf(w.ticket, w.id)
    learnt.set(place, state)
    waiting.delete(place)
    for (const drawn of [...drawers]) drawn()
  }
  plan()
}

/** Asks for the pictures at these places while they are drawn. */
function watch(places: readonly string[], drawn: () => void): () => void {
  drawers.add(drawn)
  const mine = places.flatMap((place) => {
    if (learnt.has(place) || asks.off()) return []
    let w = waiting.get(place)
    if (!w) {
      const [ticket, id] = place.split('/')
      w = { ticket, id, places: 0, asked: 0, due: performance.now() + FIRST_MS, asking: false }
      if (waiting.size === 0) document.addEventListener('visibilitychange', plan)
      waiting.set(place, w)
    }
    w.places++
    return [w]
  })
  plan()
  return () => {
    drawers.delete(drawn)
    for (const w of mine) {
      w.places--
      if (w.places === 0 && waiting.get(placeOf(w.ticket, w.id)) === w) waiting.delete(placeOf(w.ticket, w.id))
    }
    if (waiting.size === 0) document.removeEventListener('visibilitychange', plan)
    plan()
  }
}

/** Forgets every picture, as at sign-out. */
export function forgetPreviews(): void {
  learnt.clear()
  if (waiting.size > 0) document.removeEventListener('visibilitychange', plan)
  waiting.clear()
  clearTimeout(timer)
  timer = undefined
}
forgetOnClear(forgetPreviews)

interface Drawn {
  id?: string
  ticket?: string
  state: Picture['state']
}

/** What is known now of a picture a read said was pending; undefined for any other. */
function stateNow(x: Drawn, ticket?: string): AttachmentState | undefined {
  const t = x.ticket ?? ticket
  return x.state === 'pending' && x.id && t ? learnt.get(placeOf(t, x.id)) : undefined
}

/**
 * Asks for the pending ones of a list while the component is mounted. The
 * answer changes when something is learnt of one of them, and only then.
 */
export function useWaiting(items: readonly Drawn[], ticket?: string): string {
  // As one string, so a list built again on every render asks nothing anew.
  const places = items
    .flatMap((x) => {
      const t = x.ticket ?? ticket
      return x.state === 'pending' && x.id && t ? [placeOf(t, x.id)] : []
    })
    .join(' ')
  const subscribe = useCallback((drawn: () => void) => (places ? watch([...new Set(places.split(' '))], drawn) : () => {}), [places])
  const known = useCallback(() => (places ? places.split(' ').map((p) => learnt.get(p) ?? '').join(' ') : ''), [places])
  return useSyncExternalStore(subscribe, known, known)
}

/** A picture as it is now: its addresses follow its state. */
export function pictureNow(p: Picture): Picture {
  const state = stateNow(p)
  return state ? { ...p, state, ...pictureFiles(p.ticket!, p.id!, state, p.v) } : p
}

function changed<T extends object>(list: readonly T[], now: (x: T) => T): readonly T[] {
  const next = list.map(now)
  return next.some((x, i) => x !== list[i]) ? next : list
}

/** A list of pictures, each pending one shown once its preview is made. */
export function usePictures<T extends Picture>(pictures: readonly T[]): readonly T[] {
  const known = useWaiting(pictures)
  // eslint-disable-next-line react-hooks/exhaustive-deps -- known says when what pictureNow reads has changed
  return useMemo(() => changed(pictures, (p) => pictureNow(p) as T), [pictures, known])
}

/** One picture, shown once its preview is made. */
export function usePicture<T extends Picture>(picture: T): T {
  return usePictures(useMemo(() => [picture], [picture]))[0]
}

/** A read's refs or rows, each pending one's state changed once its preview is made. */
export function usePreviews<T extends { id: string; ticket?: string; state: AttachmentState }>(rows: readonly T[], ticket?: string): readonly T[] {
  const known = useWaiting(rows, ticket)
  return useMemo(
    () =>
      changed(rows, (r) => {
        const state = stateNow(r, ticket)
        return state ? { ...r, state } : r
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- known says when what stateNow reads has changed
    [rows, ticket, known],
  )
}
