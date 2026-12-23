import { useCallback, useRef, useState } from 'react'
import { ApiError, isAbort } from '../api/client'
import { guard } from './guard'

const submitOnce = guard('ui_submit_once', 'a second press while a form’s request runs sends it again')
const idemUnknown = guard('ui_idem_unknown', 'a request the server may have stored is sent again under a new key')

/**
 * Runs a form's request: busy while it runs, the refusal kept for the form
 * to show. The function may throw an ApiError, which becomes the error. The
 * same press again while it runs (a double click, Cmd+Enter held) is the
 * same request: it waits for the first and sends nothing.
 */
export function useSubmit<A extends unknown[]>(fn: (...a: A) => Promise<void>) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const fnRef = useRef(fn)
  fnRef.current = fn
  const running = useRef<{ args: A; done: Promise<void> } | undefined>(undefined)
  const once = useCallback(async (...a: A) => {
    setBusy(true)
    setError(undefined)
    try {
      await fnRef.current(...a)
    } catch (e) {
      if (!isAbort(e)) setError(e)
    } finally {
      setBusy(false)
    }
  }, [])
  const run = useCallback(
    (...a: A): Promise<void> => {
      const now = running.current
      if (now && now.args.length === a.length && now.args.every((x, i) => Object.is(x, a[i])) && !submitOnce.off()) return now.done
      const mine = {
        args: a,
        done: once(...a).finally(() => {
          if (running.current === mine) running.current = undefined
        }),
      }
      running.current = mine
      return mine.done
    },
    [once],
  )
  return { busy, error, run, setError }
}

/** A fresh idempotency key: "web:" and 26 random base32 characters. */
export function newKey(): string {
  const alphabet = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'
  const bytes = new Uint8Array(26)
  crypto.getRandomValues(bytes)
  return 'web:' + Array.from(bytes, (b) => alphabet[b & 31]).join('')
}

/**
 * Whether a failed request may still have been stored: no answer came, the
 * server says it cannot tell, or something between the page and the server
 * answered for it (a proxy's 502 or 524, which is no problem document).
 */
export function mayHaveStored(e: unknown): boolean {
  if (!(e instanceof ApiError)) return false
  const p = e.problem
  if (p.code === 'network') return true
  return (p.code === 'outcome_unknown' || (p.status >= 500 && p.code === 'internal')) && !idemUnknown.off()
}

/**
 * An idempotency key for one form: the same key is resent only after a
 * failure that may have stored the request (mayHaveStored); any other answer
 * from the server starts a new key, so a corrected form is a new request.
 * Given what the request sends (of), the key is resent only for the same
 * content: a batch's items are keyed by their index, so a retry whose items
 * changed is a new request, and no item's key comes back with another item.
 */
export function useIdemKey() {
  const ref = useRef<{ key: string; of?: string } | undefined>(undefined)
  const get = (of?: string) => {
    if (!ref.current || ref.current.of !== of) ref.current = { key: newKey(), of }
    return ref.current.key
  }
  const settle = (e?: unknown) => {
    if (!mayHaveStored(e)) ref.current = undefined
  }
  /** Takes up a key the form's last Send went under, when that may have been stored. */
  const resume = (last: { key: string; of?: string } | undefined, e: unknown) => {
    if (last && mayHaveStored(e)) ref.current = last
  }
  /** Sends one body to one place (a ticket, a thread) under the key of the two, and settles the key by what became of it. */
  const send = async <B extends object, T>(place: string, body: B, run: (body: B & { idempotency_key: string }) => Promise<T>): Promise<T> => {
    const idempotency_key = get(`${place} ${JSON.stringify(body)}`)
    try {
      const out = await run({ ...body, idempotency_key })
      settle()
      return out
    } catch (e) {
      settle(e)
      throw e
    }
  }
  return { get, settle, resume, send }
}
