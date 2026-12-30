// A redaction takes words out of what the server keeps, and the pages that
// are open let go of them too: everything a page shows is read again, and
// what it keeps besides is forgotten. A page learns of one from its feed,
// at once, or from the app bar's counts, read every 15 s and on focus on
// every page, whose number of redactions grows with each. A page may learn
// of one redaction both ways and reads twice: taking the second for the
// first could lose another made between them.
import { useEffect, useRef, useSyncExternalStore } from 'react'
import { forgetKept, forgetOnClear, invalidate } from '../api/useApi'
import { guard } from './guard'

const heard = guard('ui_redaction_heard', "a redaction the page's feed brings leaves its words on the page until it is loaded again")
const counted = guard('ui_redaction_counted', 'a page no feed tells of a redaction goes on showing the words until it is loaded again')
const under = guard('ui_redacted_editor', 'an editor open as its text is redacted keeps the words where nothing was typed, and does not say that what was typed may hold them')

export const REDACTED = 'redaction.applied'

let turn = 0
const readers = new Set<() => void>()
/** The number of redactions the counts said last; undefined before the first, and once signed out. */
let known: number | undefined
forgetOnClear(() => (known = undefined), true)

function readAgain(): void {
  forgetKept()
  turn++
  invalidate(() => true)
  for (const r of [...readers]) r()
}

/** The page's feed brought a redaction. */
export function redactionHeard(): void {
  if (!heard.off()) readAgain()
}

/**
 * The counts said how many redactions there were in the reader's
 * workspaces. The first number is only remembered, and so is a lower one,
 * as after a workspace was archived; a higher one reads the page again.
 */
export function redactionsCounted(n = 0): void {
  const was = known
  known = n
  if (was !== undefined && n > was && !counted.off()) readAgain()
}

/**
 * What an open editor makes of a redaction of its text: was, as it was
 * read, and now, the same version read again. A field the person left alone
 * takes the text as redacted; theirs stays, and told says that one of
 * theirs began from words taken out, which they hear before a save.
 */
export function redactedUnder<T extends object>(was: T, now: T, draft: T): { draft: T; told: boolean } {
  const out = { ...draft }
  let told = false
  for (const k of Object.keys(now) as (keyof T)[]) {
    if (now[k] === was[k] || under.off()) continue
    if (draft[k] === was[k]) out[k] = now[k]
    else told = true
  }
  return { draft: out, told }
}

/**
 * How many times this page has learnt of a redaction: a dependency of each
 * read a component keeps itself, outside useApi, so that it reads again.
 */
export function useRedactions(): number {
  return useSyncExternalStore(
    (r) => {
      readers.add(r)
      return () => readers.delete(r)
    },
    () => turn,
  )
}

/** Runs again after each redaction the page learns of, never as it mounts. */
export function useOnRedaction(again: () => void): void {
  const now = useRedactions()
  const done = useRef(now)
  const run = useRef(again)
  run.current = again
  useEffect(() => {
    if (done.current === now) return
    done.current = now
    run.current()
  }, [now])
}
