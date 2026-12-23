// A Send held for the undo window, once it goes (BAT-217). It may go as its
// page does (a closed tab, a reload, another site), so its request is kept
// alive past the page. A page the browser kept whole and brought back may
// never have heard the reply: the request then goes once more under its own
// key, which the server answers with what it stored.
import { ApiError } from '../api/client'
import { guard } from './guard'

const askAgain = guard('ui_hold_return', 'a page brought back says its held Send failed, though the server may have stored it')

/** Browsers keep at most 64 KiB alive past a page; some is left for another request. */
export const KEEP_MAX = 60_000

/** Whether a body is small enough to be kept alive past its page. */
export function keeps(body: unknown): boolean {
  return new TextEncoder().encode(JSON.stringify(body)).length <= KEEP_MAX
}

let gone = false
const waiting = new Set<() => void>()
if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', () => {
    gone = true
  })
  window.addEventListener('pageshow', () => {
    gone = false
    for (const w of [...waiting]) w()
    waiting.clear()
  })
}

// The Sends that wait or have no reply yet, each sent at once when called, with what each is about.
const unsent = new Map<() => Promise<unknown> | undefined, readonly string[]>()

/**
 * Tells sign-out of a Send that waits: go sends it at once and gives its
 * reply. keys are what it is about, by key alone; one that leaves the list
 * has its reply. The function returned forgets it.
 */
export function holding(go: () => Promise<unknown> | undefined, keys: readonly string[] = []): () => void {
  unsent.set(go, keys)
  return () => void unsent.delete(go)
}

/**
 * Sends all that waits while there is a session to send it in, and waits
 * for the replies, five seconds at most. Gives the keys of what had none by
 * then, for the sign-in page to say.
 */
export async function sendAllHeld(): Promise<string[]> {
  const open = new Map(unsent)
  if (open.size === 0) return []
  const replies = [...unsent.keys()].map(async (go) => {
    try {
      await go()
    } finally {
      open.delete(go)
    }
  })
  await Promise.race([Promise.allSettled(replies), new Promise((r) => setTimeout(r, 5_000))])
  unsent.clear()
  return [...new Set([...open.values()].flat())]
}

// How many sessions have ended in this tab.
let over = 0
/** The session has ended, by sign-out or by itself: the next one's sign-out neither waits for what this one sent nor names it. */
export function sessionOver(): void {
  over++
  unsent.clear()
}
/** Asked as a Send is pressed; the function returned says whether that session still runs. What waits longer is never sent: it would go as whoever signs in next. */
export function thisSession(): () => boolean {
  const mine = over
  return () => mine === over
}

/** Runs a held request; one that lost its reply with its page is asked again when the page is back. */
export async function sendHeld<R>(send: () => Promise<R>): Promise<R> {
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
    return await send()
  } finally {
    window.removeEventListener('pagehide', note)
  }
}
