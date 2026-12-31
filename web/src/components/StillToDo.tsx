// What an approver still wants of a ticket as they approve it (BAT-187;
// approve-b.png): the lines they wrote on it in the last day, a tick each,
// and one line of their own. With nothing of theirs it is one quiet line
// that opens the field. What is ticked or written goes with the approval as
// asks and is an open item of the ticket from then on.
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { api, call } from '../api/client'
import { getEntry } from '../api/queries'
import type { EntryRow } from '../api/types'
import { useApi } from '../api/useApi'
import { agoWords } from '../lib/sortSteps'
import { useSession } from '../session'
import { Checkbox } from '../ui/Check'
import field from '../ui/TextField.module.css'
import s from './StillToDo.module.css'

/** One ask of ticket.transition: an entry of the approver's, or their words. */
export interface Ask {
  entry?: string
  text?: string
}

/** What is ticked and written so far. */
export interface AsksDraft {
  ticked: string[]
  text: string
}

/** The most lines listed: with the one written they are the most a move takes, ASKS. */
const LINES = 4
/** The most asks a move takes (ticket.transition). */
export const ASKS = LINES + 1
const DAY = 24 * 60 * 60_000

/** The asks a draft sends, the ticks first; none when nothing is asked. */
export function asksOf(d: AsksDraft): Ask[] | undefined {
  const text = d.text.trim()
  const asks: Ask[] = [...d.ticked.map((entry) => ({ entry })), ...(text ? [{ text }] : [])]
  return asks.length > 0 ? asks : undefined
}

export interface OwnLine {
  id: string
  words: string
  what: string
  at: number
}

/**
 * The entries of rows that are me's own words of the last day, newest
 * first: a note, a question, an answer and an answer to a decision, but
 * none taken back or replaced; a corrected question's are its correction's. Each says what it is: "Your answer to
 * impl-1". words are those of an entry whose row shows none (a decision's
 * comment); one without any is left out.
 */
export function ownLines(rows: readonly EntryRow[], me: string, now: number, words: Record<string, string> = {}): OwnLine[] {
  const of = (r: EntryRow): string => {
    if (r.type === 'question') return r.addressee ? `Your question to ${r.addressee}` : 'Your question'
    if (r.type === 'decision') return r.decision ? `Your answer to ${r.decision}` : 'Your answer'
    if (r.type !== 'answer') return 'Your note'
    const asked = rows.find((x) => x.id === r.target)?.author
    return asked && asked !== r.author ? `Your answer to ${asked}` : 'Your answer'
  }
  return mine(rows, me, now)
    .map((r) => ({ id: r.id, words: r.excerpt ? `${(r.correction ?? r).excerpt}${(r.correction ?? r).truncated ? '…' : ''}` : (words[r.id] ?? ''), what: of(r), at: r.created_at }))
    .filter((l) => l.words.trim() !== '')
}

const GONE = ['withdrawn', 'superseded', 'overridden', 'reclassified']

function mine(rows: readonly EntryRow[], me: string, now: number): EntryRow[] {
  // A row's author is cut to 20 bytes.
  return rows.filter((r) => r.author_kind === 'human' && r.author === me.slice(0, 20) && now - r.created_at < DAY && !GONE.includes(r.state))
}

export interface OwnLines {
  /** Those the step lists, newest first; none until all are read, so that they come at once. */
  lines: OwnLine[]
  /** There are older ones of the last day. */
  more: boolean
  /** They are read, or could not be. */
  ready: boolean
}

let openings = 0

/**
 * The reader's own lines on ticket key, read while on: afresh each time the
 * step opens, as a line written since would else come late, and again when
 * the move is refused (problem), as one of them may be taken back.
 */
export function useOwnLines(key: string, on: boolean, now: number, problem?: unknown): OwnLines {
  const { me } = useSession()
  const handle = me?.person.handle ?? ''
  const [opening] = useState(() => ++openings)
  const list = useApi(on ? `entry.list:${key}:own-words:${opening}` : null, () =>
    call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key }, query: { state: 'all', type: ['note', 'question', 'answer', 'decision'], limit: 50 } } })),
  )
  const { reload } = list
  useEffect(() => {
    if (problem) void reload()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [problem])
  const rows = list.data?.entries ?? []
  // A decision answered with one of its options has its words in the comment, which a row leaves out.
  const bare = mine(rows, handle, now)
    .filter((r) => r.type === 'decision' && !r.excerpt)
    .slice(0, LINES)
    .map((r) => r.id)
  const whole = useApi(bare.length > 0 ? `entry.get:${key}:own-words:${bare.join()}` : null, () => Promise.all(bare.map((id) => getEntry(key, id))))
  const words = Object.fromEntries((whole.data ?? []).map((e) => [e.id, (e.decision?.comment ?? '').replace(/\s+/g, ' ').trim()]))
  const read = !!(list.data || list.error) && (bare.length === 0 || !!(whole.data || whole.error))
  const [was, setWas] = useState('')
  if (on && read && was !== key) setWas(key)
  const ready = on && (read || was === key)
  const lines = ready ? ownLines(rows, handle, now, words) : []
  return { lines: lines.slice(0, LINES), more: lines.length > LINES, ready }
}

/** The part of draft d that own lists: a tick on a line gone since goes with it. While they are read every tick stands. */
export function asListed(d: AsksDraft, own: OwnLines): AsksDraft {
  return own.ready ? { ...d, ticked: d.ticked.filter((id) => own.lines.some((l) => l.id === id)) } : d
}

export interface StillToDoProps {
  /** ticket.get's to_do_owner: who is told. */
  owner: string
  own: OwnLines
  draft: AsksDraft
  onChange: (d: AsksDraft) => void
  /** The field is open though nothing of theirs is listed. */
  opened: boolean
  onOpen: () => void
  now: number
}

export function StillToDo({ owner, own, draft, onChange, opened, onOpen, now }: StillToDoProps) {
  const { me } = useSession()
  const input = useRef<HTMLInputElement>(null)
  const shown = own.lines
  if (shown.length === 0 && !opened) {
    return (
      <div className={s.quiet}>
        <button
          type="button"
          className={s.open}
          onClick={() => {
            onOpen()
            requestAnimationFrame(() => input.current?.focus())
          }}
          data-testid="to-do-open"
        >
          Still something to do after this?
        </button>
      </div>
    )
  }
  const tick = (id: string, on: boolean) => onChange({ ...draft, ticked: on ? [...draft.ticked, id] : draft.ticked.filter((x) => x !== id) })
  const told: ReactNode = owner === me?.person.handle ? 'It is yours to do, and the ticket shows it until it is done.' : `${owner} is told, and the ticket shows it until it is done.`
  return (
    <div role="group" aria-labelledby="still-to-do" className={s.step} data-testid="to-do-step">
      <p className={s.head} id="still-to-do">
        <b>Still to do after this?</b> Optional
      </p>
      {shown.length > 0 && (
        <ul className={s.lines}>
          {shown.map((l) => (
            <li key={l.id}>
              <Checkbox
                className={s.line}
                checked={draft.ticked.includes(l.id)}
                onChange={(e) => tick(l.id, e.target.checked)}
                data-testid="to-do-line"
                data-entry={l.id}
                label={
                  <>
                    <span className={s.words}>“{l.words}”</span>
                    <span className={s.what}>
                      {l.what}, {agoWords(l.at, now)}
                    </span>
                  </>
                }
              />
            </li>
          ))}
          {own.more && <li className={s.what}>Your {LINES} newest of the last day. Write an older one below.</li>}
        </ul>
      )}
      <input
        ref={input}
        className={field.input}
        value={draft.text}
        maxLength={2000}
        placeholder={shown.length > 0 ? 'Something else' : 'What is still to do'}
        aria-label={shown.length > 0 ? 'Something else still to do' : 'What is still to do'}
        aria-describedby="still-to-do-told"
        onChange={(e) => onChange({ ...draft, text: e.target.value })}
        data-testid="to-do-text"
      />
      <p className={s.told} id="still-to-do-told">
        {told}
      </p>
    </div>
  )
}
