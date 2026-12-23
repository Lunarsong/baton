// A the Dashboard section a busy server left unread (R225).
import { type ReactNode, useEffect, useRef, useState } from 'react'
import type { NeedsSection } from '../../api/types'
import { guard } from '../../lib/guard'
import { leavingSignal, readFor } from '../../lib/longRead'
import { UNREAD_LINE } from '../../lib/needs'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Loading } from '../../ui/Spinner'
import s from './Needs.module.css'

const autoReads = guard('ui_needs_unread_auto_read', 'an unread section shows its warning and Retry at once, and is read again only by Retry')

/** The waits before each automatic read of a section a busy server left unread: 2 s, 5 s, then 15 s. */
export const AUTO_READS: readonly number[] = [2_000, 5_000, 15_000]

/**
 * The automatic reads end 75 s after the section was left unread, a read
 * still running or not: the warning shows by then. Each asks the server for
 * up to 30 s (call()'s long), so two slow ones fit.
 */
export const AUTO_READS_END = 75_000

/**
 * The automatic reads of a section a busy server left unread: read, which
 * reads the section alone and says whether it was read, runs after each
 * wait of AUTO_READS in turn until one reads it. "reading" while they run;
 * "failed" once every one failed, or at AUTO_READS_END, when the warning
 * and Retry show. A read of the page that still leaves the section out
 * goes on with the reads as they stand; one that reads it ends them, and a
 * later one that leaves it out again starts them afresh. A read still
 * running when the page is left is stopped (readFor); one still running
 * when the warning shows goes on, and its rows show when they arrive.
 */
export function useAutoRead(unread: boolean, read: () => Promise<boolean>): 'reading' | 'failed' {
  const [failed, setFailed] = useState(false)
  const readRef = useRef(read)
  readRef.current = read
  const off = autoReads.off()
  useEffect(() => {
    setFailed(false)
    if (!unread || off) return
    let gone = false
    let timer: ReturnType<typeof setTimeout> | undefined
    const ctl = new AbortController()
    const fail = () => {
      gone = true
      clearTimeout(timer)
      setFailed(true)
    }
    const end = setTimeout(fail, AUTO_READS_END)
    const next = (i: number) => {
      if (i >= AUTO_READS.length) return fail()
      timer = setTimeout(() => {
        void readFor(ctl.signal, () => readRef.current()).then(
          (ok) => {
            if (gone) return
            if (!ok) return next(i + 1)
            // Read: no warning, now or at the end.
            gone = true
            clearTimeout(end)
          },
          () => !gone && next(i + 1),
        )
      }, AUTO_READS[i])
    }
    next(0)
    return () => {
      gone = true
      ctl.abort()
      clearTimeout(timer)
      clearTimeout(end)
    }
  }, [unread, off])
  return off || failed ? 'failed' : 'reading'
}

/** The sections the server reads as one part, Check's, in the order they are read again. */
export const CHECK_PART = ['check', 'fyi'] as const
export type CheckPartSection = (typeof CHECK_PART)[number]
/** Review, a part of its own. */
export const REVIEW_PART = ['review'] as const
/** A section the page reads again by itself. */
export type AutoSection = CheckPartSection | (typeof REVIEW_PART)[number]

/** The automatic reads of Check and FYI (usePartReads). */
export function useCheckPartReads(unread: ReadonlySet<string>, readSection: (section: CheckPartSection) => Promise<NeedsSection | undefined>) {
  return usePartReads(CHECK_PART, unread, readSection)
}

/**
 * The automatic reads of the sections the server reads as one part: one
 * chain of useAutoRead for them all, so a busy server is read once a round,
 * never once a section. Each round reads the part's sections alone in
 * order, FYI only once Check's read came back; a section read is kept, and
 * the next round reads only what is still unread. again is what they read,
 * until a read of the page reads the part again; state is the chain's.
 */
export function usePartReads<S extends string>(
  part: readonly S[],
  unread: ReadonlySet<string>,
  readSection: (section: S) => Promise<NeedsSection | undefined>,
): { state: 'reading' | 'failed'; again: Partial<Record<S, NeedsSection>> } {
  const [again, setAgain] = useState<Partial<Record<S, NeedsSection>>>({})
  const partUnread = part.some((n) => unread.has(n))
  // A read of the page that reads the part drops what these reads read, and
  // what a read still running brings back after it: each spell the part is
  // unread is its own.
  const spell = useRef(0)
  useEffect(() => {
    spell.current++
    if (!partUnread) setAgain((a) => (Object.keys(a).length ? {} : a))
  }, [partUnread])
  const left = part.filter((n) => unread.has(n) && !again[n])
  const state = useAutoRead(left.length > 0, async () => {
    const mine = spell.current
    const page = leavingSignal() // each read after the first is the same page's
    for (const n of left) {
      const sec = await readFor(page, () => readSection(n))
      if (!sec || spell.current !== mine) return false
      setAgain((a) => ({ ...a, [n]: sec }))
    }
    return true
  })
  return { state, again }
}

/**
 * An unread section while its automatic reads run: the page's quiet
 * loading, the section's name with "Reading Check…" and the kit's
 * skeleton rows, announced as a status; no warning and nothing to press.
 */
export function ReadingSection({ nameId, name, mark }: { nameId: string; name: string; mark: ReactNode }) {
  return (
    <div data-testid="needs-reading" role="status">
      <p className={s.empty}>
        <span className={s.mark}>{mark}</span>
        <b id={nameId}>{name}</b> Reading {name}…
      </p>
      <Loading what={`Reading ${name}`} rows={2} />
    </div>
  )
}

const unreadWarns = guard('ui_needs_unread_warning', "an unread section wears an empty section's dashed frame and muted words, so at a glance it reads as empty")

/**
 * An unread section's one line: the kit's warning notice, a solid frame
 * with the warning icon, the section's name and UNREAD_LINE in the page's
 * own words, and Retry, a button, which reads the section alone. Beside an
 * empty section's dashed line and muted words it reads as a warning, never
 * as "nothing here".
 */
export function UnreadSection({ nameId, name, mark, busy, onRetry }: { nameId: string; name: string; mark: ReactNode; busy: boolean; onRetry: () => void }) {
  if (unreadWarns.off()) {
    return (
      <p className={s.empty}>
        <span className={s.mark}>{mark}</span>
        <b id={nameId}>{name}</b>
        {UNREAD_LINE}
        <Button variant="link" size="sm" className={s.endBtn} busy={busy} onClick={onRetry} data-testid="needs-retry">
          Retry
        </Button>
      </p>
    )
  }
  return (
    <Alert
      tone="warning"
      role="none"
      className={s.unread}
      testid="needs-unread"
      action={
        <Button size="sm" busy={busy} onClick={onRetry} data-testid="needs-retry">
          Retry
        </Button>
      }
    >
      <p>
        <b id={nameId}>{name}</b> {UNREAD_LINE}
      </p>
    </Alert>
  )
}
