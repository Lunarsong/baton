// A redaction takes words out of what the server keeps, and the pages that
// are open let go of them too: everything a page shows is read again, and
// what it keeps besides is forgotten. A page learns of one from its feed,
// at once, or from the app bar's counts, read every 15 s and on focus on
// every page, whose number of redactions grows with each. Both name the
// redaction by its id, so one learnt both ways is read for once. What is
// read again goes four at a time, since every open page does it at once.
import { useEffect, useRef, useSyncExternalStore } from 'react'
import { ApiError } from '../api/client'
import { forgetKept, forgetOnClear, invalidate } from '../api/useApi'
import { guard } from './guard'
import { limiter } from './queue'

const heard = guard('ui_redaction_heard', "a redaction the page's feed brings leaves its words on the page until it is loaded again")
const counted = guard('ui_redaction_counted', 'a page no feed tells of a redaction goes on showing the words until it is loaded again')
const under = guard('ui_redacted_editor', 'an editor open as its text is redacted keeps the words where nothing was typed, and does not say that what was typed may hold them')
const once = guard('ui_redaction_once', 'a redaction both the feed and the counts tell of has the page read everything twice')
const few = guard('ui_redaction_few', 'a redaction has the page send everything it reads again at once')

const seen = guard('ui_over_redacted', 'a save over a text shown as redacted does not say so, and is refused each time')

export const REDACTED = 'redaction.applied'

let turn = 0
const readers = new Set<() => void>()
/** What the counts said last, how many redactions and the newest's id; undefined before the first, and once signed out. */
let known: { n: number; last: string } | undefined
/** The redactions the feed brought that are later than any the counts told of. */
const heardIds = new Set<string>()
/** The newest id the counts had told of when they first told of one the feed had not brought: those after it, up to known's, were read for then. */
let toldAfter: string | undefined
forgetOnClear(() => {
  known = toldAfter = undefined
  heardIds.clear()
}, true)

const four = limiter(4)
/** Sends a read made again because of a redaction: at most four of them are under way at once. */
export const afterRedaction = <T>(read: () => Promise<T>): Promise<T> => (few.off() ? read() : four(read))

/** The cached reads that hold no words a redaction can take out: the workspaces, their config and members, and the counts, which are numbers. */
const NO_WORDS = /^(workspace\.(list|get)|config\.get|member\.list)(:|$)|^needs\.get:counts$/

function readAgain(): void {
  forgetKept()
  turn++
  invalidate((key) => !NO_WORDS.test(key), undefined, afterRedaction)
  for (const r of [...readers]) r()
}

/** The page's feed brought redactions, each by its id. One the counts told of before has been read for. */
export function redactionHeard(ids: readonly string[]): void {
  if (heard.off()) return
  const last = known?.last ?? ''
  for (const id of ids) if (id > last) heardIds.add(id)
  const read = (id: string) => toldAfter !== undefined && id > toldAfter && id <= last && !once.off()
  if (!ids.every(read)) readAgain()
}

/**
 * The counts said how many redactions there were in the reader's
 * workspaces, and the newest. The first answer is only remembered, and so
 * is a lower number, as after a workspace was archived. More of them read
 * the page again, unless its feed brought each one more: two redactions of
 * which it brought one are read for.
 */
export function redactionsCounted(n = 0, last = ''): void {
  const was = known
  known = { n, last }
  const brought = [...heardIds].filter((id) => id <= last)
  for (const id of brought) heardIds.delete(id)
  if (!was || counted.off()) return
  const heardOf = once.off() ? [] : brought.filter((id) => id > was.last)
  if (n - was.n <= heardOf.length && (last <= was.last || heardOf.includes(last))) return
  toldAfter ??= was.last
  readAgain()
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

/** Gives f each text of a value with the member it is in, a list's texts with the list's. */
function eachText(v: unknown, f: (text: string, at: string) => void, at = ''): void {
  if (typeof v === 'string') f(v, at)
  else if (typeof v === 'object' && v !== null) for (const [k, x] of Object.entries(v)) eachText(x, f, Array.isArray(v) ? at : k)
}

/**
 * redactedUnder for a draft of lists, whose rows the person moves, adds and
 * takes out: each text they left as it was read takes the text as redacted,
 * wherever its row is by now. told says that a redacted text is no longer
 * there as it was, while the draft holds one of their own.
 */
export function redactedWithin<T>(was: T, now: T, draft: T): { draft: T; told: boolean } {
  const read: [text: string, at: string][] = []
  const mark = new Map<string, string>()
  const name = (text: string, at: string) => `${at} ${text}`
  eachText(was, (text, at) => void read.push([text, at]))
  let i = 0
  eachText(now, (text) => {
    const [old, at] = read[i++] ?? [text, '']
    if (old !== text) mark.set(name(old, at), text)
  })
  if (mark.size === 0 || under.off()) return { draft, told: false }
  const known = new Set(read.map(([text, at]) => name(text, at)))
  const left = new Set(mark.keys())
  let typed = false
  const swap = (v: unknown, at = ''): unknown => {
    if (typeof v === 'string') {
      const n = name(v, at)
      left.delete(n)
      typed ||= v.trim() !== '' && !known.has(n)
      return mark.get(n) ?? v
    }
    if (typeof v !== 'object' || v === null) return v
    if (Array.isArray(v)) return v.map((x) => swap(x, at))
    return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, swap(x, k)]))
  }
  const out = swap(draft) as T
  return { draft: out, told: typed && left.size > 0 }
}

/** Whether a value is a redaction's marker, or has a text that is one, as the server tests it (core.IsRedactionMarker). */
export function marked(v: unknown): boolean {
  if (typeof v === 'string') return v.startsWith('redacted by ') && new TextEncoder().encode(v).length <= 120
  return typeof v === 'object' && v !== null && Object.values(v).some(marked)
}

/**
 * What a save says of the texts it writes over, as its editor holds them:
 * over_redacted once one is a redaction's marker, which the writer then has
 * before them. An editor that still holds the words says nothing, and its
 * save is refused (saidRedacted): the text is read again, the writer told,
 * and the next save says it.
 */
export function overRedacted(...held: unknown[]): { over_redacted?: true } {
  return !seen.off() && held.some(marked) ? { over_redacted: true } : {}
}

/** A save refused because a redaction took out words of the text it writes over. */
export const saidRedacted = (e: unknown): boolean => e instanceof ApiError && e.code === 'text_redacted'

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
