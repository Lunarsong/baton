// What a slow read and the page that waits for it know of each other. A
// read the server stopped at its read limit is asked for again with more
// time (api/client.ts's call()): meanwhile a page with nothing to show says
// it is still reading, and a page that is left stops the read.
import { useEffect, useState, useSyncExternalStore } from 'react'
import { guard } from './guard'

const stillGuard = guard('ui_still_reading', 'a page with nothing to show yet says nothing of it while a busy server reads for longer')

// The signal of the page whose read starts now: set only while readFor runs
// start, so a read started any other way has none.
let leaving: AbortSignal | undefined

/** Runs start, which starts a read, for a page whose leaving aborts signal: call() finds it with leavingSignal. */
export function readFor<T>(signal: AbortSignal | undefined, start: () => T): T {
  const before = leaving
  leaving = signal
  try {
    return start()
  } finally {
    leaving = before
  }
}

/** The signal that ends when the page the read starting now is for is left; none for a read of no page. */
export function leavingSignal(): AbortSignal | undefined {
  return leaving
}

/** One signal that ends when the first of a and b does. */
export function either(a: AbortSignal | undefined, b: AbortSignal | undefined): AbortSignal | undefined {
  if (!a || !b || a === b) return a ?? b
  const ctl = new AbortController()
  for (const s of [a, b]) {
    if (s.aborted) ctl.abort()
    else s.addEventListener('abort', () => ctl.abort(), { once: true, signal: ctl.signal })
  }
  return ctl.signal
}

const heard = new Set<() => void>()
const tell = () => heard.forEach((l) => l())
const listen = (l: () => void) => {
  heard.add(l)
  return () => void heard.delete(l)
}

let longReads = 0

/** Says that a read the server answered busy is being asked for again; the function returned says it ended. */
export function askingAgain(): () => void {
  longReads++
  tell()
  let ended = false
  return () => {
    if (ended) return
    ended = true
    longReads--
    tell()
  }
}

/** How long a page loads before it may say that it is still reading. */
export const STILL_READING_MS = 4_000
export const STILL_READING = 'Still reading. Baton is slow because this computer is busy.'

// The loading shapes on screen that have been there STILL_READING_MS: the first says it for all.
let loading: object[] = []

/**
 * Whether a loading shape says STILL_READING: once it has stood for
 * STILL_READING_MS while a busy server is asked again, and one alone
 * however many the page has.
 */
export function useStillReading(): boolean {
  const [me] = useState(() => ({}))
  useEffect(() => {
    const t = setTimeout(() => {
      loading = [...loading, me]
      tell()
    }, STILL_READING_MS)
    return () => {
      clearTimeout(t)
      loading = loading.filter((l) => l !== me)
      tell()
    }
  }, [me])
  return useSyncExternalStore(listen, () => longReads > 0 && loading[0] === me && !stillGuard.off())
}
