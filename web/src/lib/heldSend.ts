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
