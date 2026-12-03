import { useCallback, useRef, useState } from 'react'
import { ApiError, isAbort } from '../api/client'

/**
 * Runs a form's request: busy while it runs, the refusal kept for the form
 * to show. The function may throw an ApiError, which becomes the error.
 */
export function useSubmit<A extends unknown[]>(fn: (...a: A) => Promise<void>) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const fnRef = useRef(fn)
  fnRef.current = fn
  const run = useCallback(async (...a: A) => {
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
 * An idempotency key for one form: the same key is resent only after a
 * network failure, when the first request may have taken effect; any answer
 * from the server starts a new key, so a corrected form is a new request.
 * Given what the request sends (of), the key is resent only for the same
 * content: a batch's items are keyed by their index, so a retry whose items
 * changed is a new request, and no item's key comes back with another item.
 */
export function useIdemKey() {
  const ref = useRef<{ key: string; of?: string } | undefined>(undefined)
  return {
    get: (of?: string) => {
      if (!ref.current || ref.current.of !== of) ref.current = { key: newKey(), of }
      return ref.current.key
    },
    settle: (e?: unknown) => {
      if (!(e instanceof ApiError && e.problem.code === 'network')) ref.current = undefined
    },
  }
}
