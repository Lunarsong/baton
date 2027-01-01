// The words of a question that an answer is given to (BAT-326). Each way to
// answer, or to mark a question answered, names the entry whose words it
// shows: the question, or the correction of it. Where others hold by then,
// the server refuses it with those and stores nothing: the page shows them
// in place of the old ones, and the next press names them.
import { useCallback, useEffect, useMemo, useState } from 'react'
import { ApiError } from '../api/client'
import type { EntryRow } from '../api/types'
import { guard } from './guard'
import { plainText } from './markdown'

const namesRead = guard('ui_answer_as_read', 'an answer does not name the words that the page shows, so one sent in the moment of a correction is taken as an answer to the new words')
const showsHeld = guard('ui_answer_held', 'after a refusal for other words the page keeps the old ones, so each further press is refused as well')
const saysGiven = guard('ui_given_to', 'an answer given to words that hold no more shows nothing of it')

type Words = EntryRow['correction']
type Shown = Pick<EntryRow, 'id' | 'correction'>

const idShown = (q: Shown) => q.correction?.id ?? q.id

/** The entry whose words question q is shown in, as an answer to it names it. */
export const readId = (q: Shown): string | undefined => (namesRead.off() ? undefined : idShown(q))

/** What the refusal of an answer says holds now: the question's correction, or none where its own words do. */
export interface HeldWords {
  id: string
  correction: Words
  words: string
  at: number
  seq: number
}

/** The words that hold, from the refusal of an answer to `question` that named others; none from any other error. */
export function heldWords(e: unknown, question: string): HeldWords | undefined {
  const w = e instanceof ApiError && e.code === 'question_corrected' ? (e.problem.current as Words) : undefined
  if (!w?.id || showsHeld.off()) return undefined
  return { id: w.id, correction: w.id === question ? undefined : w, words: `${plainText(w.excerpt, { cut: w.truncated })}${w.truncated ? '…' : ''}`, at: w.created_at, seq: w.seq }
}

/** What holds, and the entries whose words were refused on the way: each may be what the page's last read still has. */
interface Refused {
  not: readonly string[]
  now: HeldWords
}

/** How a question's words changed, from those a box had at first to those that hold. */
export function changeSays(had: number | undefined, now: number | undefined): string {
  return now !== undefined && now >= (had ?? 0) ? 'The question was corrected since you opened it.' : 'The question’s correction was taken back since you opened it.'
}

/**
 * The questions a box answers, each in the words that hold: as the page's
 * last read has them, or as the refusal of an answer to older ones does,
 * until a read as new as that. `changed` says how a question's words changed
 * since the box first had it, or since the answer that was refused.
 */
export function useAnswerWords(questions: readonly EntryRow[], readAt?: number) {
  const [first] = useState(() => new Map<string, Words>())
  const [held, setHeld] = useState<Refused & { question: string }>()
  useEffect(() => setHeld((h) => (h && readAt !== undefined && readAt >= h.now.seq ? undefined : h)), [questions, readAt])
  const rows = useMemo(() => questions.map((q) => (held?.question === q.id && held.not.includes(idShown(q)) ? { ...q, correction: held.now.correction } : q)), [questions, held])
  useEffect(() => {
    for (const q of rows) if (!first.has(q.id)) first.set(q.id, q.correction)
  }, [rows, first])
  const changed = (q: Shown | undefined): string | undefined => {
    if (!q || !first.has(q.id)) return undefined
    const had = first.get(q.id)
    return had?.id === q.correction?.id ? undefined : changeSays(had?.created_at, q.correction?.created_at)
  }
  // The question as the refused answer's writer had it, and the refusal.
  const refused = useCallback(
    (q: Shown, e: unknown) => {
      const now = heldWords(e, q.id)
      if (!now) return
      first.set(q.id, q.correction)
      setHeld((h) => ({ question: q.id, not: [...(h?.question === q.id ? h.not : []), idShown(q)], now }))
    },
    [first],
  )
  return { rows, changed, refused }
}

/** A question as a row shows it, whose press marks it answered: the entry its words are from, and since when they hold (0: as it was asked). */
export interface RowWords {
  question: string
  read: string
  words: string
  at: number
}

export const rowWords = (q: EntryRow): RowWords => ({
  question: q.id,
  read: idShown(q),
  words: `${plainText((q.correction ?? q).excerpt, { cut: (q.correction ?? q).truncated })}${(q.correction ?? q).truncated ? '…' : ''}`,
  at: q.correction?.created_at ?? 0,
})

/**
 * A press that marks a question answered from its row: `read` is what it
 * names, the row's words, or those a refusal said hold while the row still
 * shows the ones refused. `moved` says how they changed and what they are
 * now, from a refusal until the question is marked.
 */
export function useWordsAtPress(row: RowWords) {
  const [held, setHeld] = useState<Refused & { says: string }>()
  const on = held && (held.not.includes(row.read) || row.read === held.now.id) ? held.now : undefined
  return {
    read: namesRead.off() ? undefined : (on?.id ?? row.read),
    moved: held && { says: held.says, words: on ? on.words : row.words },
    /** Whether the press was refused for other words, which it then says. */
    refused: (e: unknown): boolean => {
      const now = heldWords(e, row.question)
      if (now) setHeld({ not: [...(on ? held!.not : []), on?.id ?? row.read], says: changeSays(row.at, now.correction && now.at), now })
      return !!now
    },
    done: () => setHeld(undefined),
  }
}

/** What an answer says of the words it was given to, once others hold; none where those hold. Under its question, whose card has the words, it says so in one short line. */
export function givenSays(g: { excerpt?: string; text?: string; truncated?: boolean; taken_back?: boolean } | undefined, under = false): string | undefined {
  if (!g || saysGiven.off()) return undefined
  if (g.taken_back) return 'Written to a correction of the question that was taken back since.'
  if (under) return 'Written before the correction.'
  const words = plainText(g.excerpt ?? g.text ?? '', { cut: g.truncated })
  return words ? `Written when the question still said: “${words}${g.truncated ? '…' : ''}”` : 'Written before the question was corrected.'
}
