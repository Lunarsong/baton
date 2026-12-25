import { useCallback, useEffect, useRef, useState } from 'react'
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

/**
 * One request of a submit that sends several, for one account (who), under its
 * own key: what it sends (of) tells one form's content from another's. late
 * tells of an answer that comes once the form has gone, where it brings what is
 * shown only once.
 */
export type Step = <T>(who: string, key: ReturnType<typeof useIdemKey>, run: (key: string) => Promise<T>, of?: string, late?: (out: T) => void) => Promise<T>

/**
 * A submit that sends several requests in turn, which Cancel ends between any
 * two of them: once cancelled, or once the form is gone, step sends nothing.
 * cancel(then) runs then, which closes the form or says what was already
 * made. A request on its way cannot be called back, so its answer is waited
 * for first (stopping, in words), and a second cancel meanwhile changes
 * nothing until STOP_MS have passed: then it runs then. An answer that still
 * comes ends the submit as ever, or, once the form has gone, only runs late.
 * Once the answer is here:
 * - it was the last: the submit ends as ever, and then is not run;
 * - nobody can tell whether it was stored: the form stays, showing that.
 * unanswered is who the last request sent was for, when it may have been stored.
 */
export function useSteps(fn: (step: Step) => Promise<void>) {
  const cancelled = useRef(false)
  const gone = useRef(false)
  const sending = useRef(false)
  const asked = useRef('')
  const end = useRef<'done' | 'unknown' | undefined>(undefined)
  const last = useRef<Promise<void>>(Promise.resolve())
  const [stopping, setStopping] = useState<string>()
  useEffect(() => {
    gone.current = false
    return () => {
      gone.current = true
    }
  }, [])
  const step: Step = async (who, key, run, of, late) => {
    const stop = () => new DOMException('The form was cancelled.', 'AbortError')
    if (cancelled.current || gone.current) throw stop()
    sending.current = true
    asked.current = who
    try {
      const out = await run(key.get(of))
      key.settle()
      if (!gone.current) return out
      late?.(out)
      throw stop()
    } catch (e) {
      key.settle(e)
      if (mayHaveStored(e)) end.current = 'unknown'
      throw e
    } finally {
      sending.current = false
    }
  }
  const submit = useSubmit(async () => {
    end.current = undefined
    await fn(step)
    end.current = 'done'
  })
  const run = () => (last.current = submit.run())
  const cancel = async (then: () => void) => {
    if (cancelled.current && sending.current) return stopping === STILL_STOPPING ? then() : undefined
    cancelled.current = true
    if (sending.current) {
      setStopping(STOPPING)
      const still = setTimeout(() => setStopping(STILL_STOPPING), STOP_MS)
      await last.current
      clearTimeout(still)
      if (gone.current) return
      setStopping(undefined)
      if (end.current === 'done') return
      if (end.current === 'unknown') {
        cancelled.current = false
        return
      }
    }
    then()
  }
  return { busy: submit.busy, error: submit.error, run, stopping, unanswered: stopping === STILL_STOPPING || end.current === 'unknown' ? asked.current : undefined, cancel }
}

// What a form says while Cancel waits for the request on its way (useSteps), and once it has waited STOP_MS.
const STOPPING = 'Stopping: one request is on its way, and nothing more is sent.'
const STILL_STOPPING = 'Still no answer to the request on its way. Cancel again closes this without it.'
const STOP_MS = 10_000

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
