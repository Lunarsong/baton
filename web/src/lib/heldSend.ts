// The Sends held for the undo window (R47, BAT-217). They live here, not in
// a page: the person may go to any page of Baton while one counts. Whatever
// shows a Send says so (its card's bar, the Dashboard's line); one that
// nothing shows is drawn with the toasts (ui/HeldLines.tsx). A card that
// opens on an item whose Send still counts takes it, words and all.
//
// Leaving Baton sends what waits at once: signing out, and a page that goes
// (a closed tab, a reload, another site), past which its request is kept
// alive. A page the browser kept whole and brought back may never have
// heard the reply: the request then goes once more under its own key, which
// the server answers with what it stored. Nothing outlives its session.
import { ApiError, toProblem } from '../api/client'
import { PendingSend, undoWindowMs } from './decisions'
import { guard } from './guard'

const holdPageHide = guard('ui_hold_pagehide', 'a Send held when its tab closes is lost')
const holdFollows = guard('ui_hold_follows', 'a Send held when its page is left counts on with nothing on the screen, and no Undo')
const holdSession = guard('ui_hold_session', 'a Send held as its session ends stays on the screen, in full, for whoever signs in next')
const askAgain = guard('ui_hold_return', 'a page brought back says its held Send failed, though the server may have stored it')

/** Browsers keep at most 64 KiB alive past a page; some is left for another request. */
export const KEEP_MAX = 60_000

const size = (body: unknown) => new TextEncoder().encode(JSON.stringify(body)).length

/** Whether a body is small enough to be kept alive past its page. */
export function keeps(body: unknown): boolean {
  return size(body) <= KEEP_MAX
}

let gone = false
const waiting = new Set<() => void>()
if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', () => {
    gone = true
    // One with no body cannot outlive the page: an approval, which asked first.
    if (!holdPageHide.off()) for (const h of [...holds]) if (h.held.body !== undefined) h.pending.sendNow()
  })
  window.addEventListener('pageshow', () => {
    gone = false
    for (const w of [...waiting]) w()
    waiting.clear()
  })
}

/** What a held Send sends, in words, and what its card needs back. */
export interface Held {
  /** In words, for the toasts: "PA-D4, B: Guest checkout". */
  what: string
  /** The keys of what it is about, all that is said of it once the session is over: on the sign-in page, and in a toast there. */
  keys: readonly string[]
  /** The request's body: a page that goes can send only a small one. Without it none is sent then, and closing the tab asks first. */
  body?: unknown
  /** The way back to the item, once it was undone or refused from another page. */
  back?: { to: string; words: string }
  /** The card's draft as it stood at Send, for the card that opens on the item next. */
  kept?: unknown
  /** What the Dashboard's line says of it, if its row is there. */
  line?: { what: 'decision' | 'leaning'; key: string; chose: string }
  /** What of it did not go, by the reply, in the Send's own words, for the toasts. */
  says?: (reply: never) => Said | undefined
}
export type Said = { not: string }

/** One Send: waiting out its window, or sent and not yet answered; then how it ended. */
export interface Hold {
  readonly n: number
  readonly id: string
  readonly held: Held
  readonly pending: PendingSend
  /** Whether the session it was pressed in still runs. */
  readonly still: () => boolean
  phase: 'waiting' | 'sending' | 'sent' | 'refused' | 'undone'
  reply?: unknown
  error?: unknown
  /** Hidden from the toasts by its person: it goes all the same. */
  hidden?: boolean
}
export interface Card {
  /** It draws the countdown and the Undo; one that only hears the end does not. */
  shows: boolean
  ended?: (h: Hold) => void
}

let made = 0
let holds: Hold[] = []
let shown: Hold[] = []
const NONE: Hold[] = []
const cards = new Map<Hold, Set<Card>>()
/** Drafts of what was undone or refused with no card to go back to. */
const drafts = new Map<string, { kept: unknown; error?: unknown }>()
const watchers = new Set<() => void>()
const tellers = new Set<(h: Hold, focus: boolean) => void>()
// Its page is about to go with the session: a toast tells its end, whatever card is still there.
const signedOut = new WeakSet<Hold>()

const ask = (e: BeforeUnloadEvent) => e.preventDefault()
let asking = false
function changed(): void {
  shown = holds.filter((h) => !h.hidden && ![...(cards.get(h) ?? [])].some((c) => c.shows))
  // Closing the tab asks first while one waits that cannot outlive it: an
  // approval, or more than the browser keeps alive in all.
  const waits = holds.filter((h) => h.pending.waiting)
  const asks = waits.some((h) => h.held.body === undefined) || waits.reduce((n, h) => n + size(h.held.body), 0) > KEEP_MAX
  if (asks !== asking) window[asks ? 'addEventListener' : 'removeEventListener']('beforeunload', ask as EventListener)
  asking = asks
  for (const w of [...watchers]) w()
}

/** Hears every change to what is held. */
export function watchHolds(w: () => void): () => void {
  watchers.add(w)
  return () => void watchers.delete(w)
}
/** The Sends waiting or in flight, oldest first. */
export const liveHolds = (): readonly Hold[] => holds
/** Those that nothing on the page shows: the toasts draw them. */
export const loneHolds = (): readonly Hold[] => (holdFollows.off() ? NONE : shown)
export const holdOf = (id: string | undefined): Hold | undefined => holds.find((h) => h.id === id)
/** Whether a card on the page shows the Send of an item now. */
export const cardShows = (id: string): boolean => holds.some((h) => h.id === id && [...(cards.get(h) ?? [])].some((c) => c.shows))

/** Whether an item's Send goes as its person signs out: what its answer warns of would meet whoever is at the page next. */
export const signingOut = (id: string): boolean => holds.some((h) => h.id === id && signedOut.has(h))

/** A Send's end that no card on the page says is told here; focus says the person is on its Undo. */
export function onUntold(t: (h: Hold, focus: boolean) => void): () => void {
  tellers.add(t)
  return () => void tellers.delete(t)
}

/** Takes a Send for a card or a line on the page, until the function returned is called. */
export function showHold(h: Hold, card: Card): () => void {
  if (!holds.includes(h)) return () => {}
  const on = cards.get(h) ?? new Set()
  cards.set(h, on.add(card))
  changed()
  return () => {
    on.delete(card)
    if (holds.includes(h)) changed()
  }
}

/** The draft the item's card opens with: of the Send that counts, or of one undone or refused away from it. */
export function heldDraft<K>(id: string | undefined): { kept: K; error?: unknown } | undefined {
  if (id === undefined) return undefined
  const h = holdOf(id)
  return (h ? { kept: h.held.kept } : drafts.get(id)) as { kept: K; error?: unknown } | undefined
}
/** A card has the draft now. */
export function tookDraft(id: string): void {
  if (drafts.delete(id)) changed()
}
/** Whether the words of a Send undone or refused still wait for a card: its toast is the way back to them. */
export const draftWaits = (h: Hold): boolean => h.held.kept !== undefined && drafts.get(h.id)?.kept === h.held.kept

/** Holds a Send for the undo window, taken by the card it was pressed on; one at a time for each id. */
export function holdSend(id: string, send: () => unknown, held: Held, card?: Card): Hold | undefined {
  if (holdOf(id)) return undefined
  const h: Hold = { n: ++made, id, held, still: thisSession(), phase: 'waiting', pending: new PendingSend(() => go(h, send), undoWindowMs()) }
  drafts.delete(id)
  holds = [...holds, h]
  if (card) cards.set(h, new Set([card]))
  h.pending.start()
  changed()
  return h
}

const replies = new WeakMap<Hold, Promise<unknown>>()
function go(h: Hold, send: () => unknown): void {
  h.phase = 'sending'
  const reply = h.still() ? Promise.resolve(send()) : Promise.reject(signedOutError())
  replies.set(
    h,
    reply.then(
      (r) => ended(h, 'sent', r),
      (e: unknown) => ended(h, 'refused', e),
    ),
  )
  changed()
}

const signedOutError = () => new ApiError(toProblem(undefined, new Response(null, { status: 401 })))

function ended(h: Hold, phase: 'sent' | 'refused' | 'undone', what?: unknown, from?: { focus: boolean }): void {
  const on = [...(cards.get(h) ?? [])]
  h.phase = phase
  if (phase === 'sent') h.reply = what
  else h.error = what
  holds = holds.filter((x) => x !== h)
  cards.delete(h)
  // No card to go back to: its words wait for the one that opens next. So
  // do those undone with the toasts, whose link leads off the page of its card.
  const card = on.some((c) => c.ended)
  if (phase !== 'sent' && (!card || from) && h.held.kept !== undefined && h.still()) drafts.set(h.id, { kept: h.held.kept, error: what })
  for (const c of on) c.ended?.(h)
  if (from || signedOut.has(h) || !(phase === 'sent' ? on.some((c) => c.shows) : card)) for (const t of [...tellers]) t(h, !!from?.focus)
  changed()
}

/** Stops a Send that waits; from the toasts, they say so. */
export function undoHold(h: Hold | undefined, from?: { focus: boolean }): boolean {
  if (!h?.pending.undo()) return false
  ended(h, 'undone', undefined, from)
  return true
}

/** Its person closed its toast: it goes all the same, and its end is told. */
export function hideHold(h: Hold): void {
  h.hidden = true
  changed()
}

/**
 * Sends all that waits while there is a session to send it in, and waits
 * for the replies, five seconds at most. Gives a way to ask, once the
 * session is over, for the keys of what still has none, for the sign-in
 * page to say: one may be heard while the sign-out itself is answered.
 */
export async function sendAllHeld(): Promise<() => string[]> {
  const open = holds
  if (open.length === 0) return () => []
  for (const h of open) {
    signedOut.add(h)
    h.pending.sendNow()
  }
  await Promise.race([Promise.all(open.map((h) => replies.get(h))), new Promise((r) => setTimeout(r, 5_000))])
  return () => [...new Set(open.filter((h) => h.phase === 'sending').flatMap((h) => h.held.keys))]
}

// How many sessions have ended in this tab.
let over = 0
/**
 * The session has ended, by sign-out or by itself. What still waits is
 * stopped, and told by its keys alone; no draft of this person's stays; the
 * next session's sign-out neither waits for what this one sent nor names it.
 */
export function sessionOver(): void {
  over++
  if (holdSession.off()) return
  drafts.clear()
  const was = holds
  holds = []
  for (const h of was) {
    signedOut.add(h)
    if (h.pending.undo()) ended(h, 'refused', signedOutError())
  }
  changed()
}
/** Sent by its person's sign-out, and its reply heard before the session ended: the sign-in page has nothing to add. */
export const sentAtSignOut = (h: Hold): boolean => h.phase === 'sent' && signedOut.has(h) && h.still()

/** Asked as a Send is pressed; the function returned says whether that session still runs. What waits longer is never sent: it would go as whoever signs in next. */
export function thisSession(): () => boolean {
  const mine = over
  return () => mine === over
}

/** Runs a held request; one that lost its reply with its page is asked again when the page is back, in the session it was sent in alone. */
export async function sendHeld<R>(send: () => Promise<R>): Promise<R> {
  const still = thisSession()
  let hid = gone
  const note = () => {
    hid = true
  }
  window.addEventListener('pagehide', note)
  try {
    return await send()
  } catch (e) {
    if (!hid || !(e instanceof ApiError && e.problem.code === 'network') || askAgain.off()) throw e
    if (gone) await new Promise<void>((r) => void waiting.add(r))
    if (!still()) throw e
    return await send()
  } finally {
    window.removeEventListener('pagehide', note)
  }
}
