// What happened to a project since its reader last looked (BAT-82), as the parts of one line near the top of its page:
// "Paused by lead, and back since Thu 09:30 · 2 tickets finished · 1 new note". It says how the project stands now, not
// each turn on the way there: a pause that is over, a plan sent back and approved since. Activity tells those.
//
// It agrees with "5 changed since you looked", which counts tickets (since_seen): both begin at the reader's marker, and
// both leave out what the reader did. A ticket that the reader changed last is in neither.
import type { components } from '../api/schema'
import type { EntryRow } from '../api/types'
import type { ArcChild } from './arcPage'
import type { Turn } from './arcStory'
import { answeredQuestions } from './entries'
import { dayClock, plural } from './format'

export interface News {
  /** The reader's handle: their own acts are not news. */
  me: string
  since: components['schemas']['ArcSinceSeen']
  /** The project's turns (arcTurns with since); cut says that they begin later than the look. */
  turns: readonly Turn[]
  cut?: boolean
  kids: readonly Pick<ArcChild, 'key' | 'category' | 'createdAt' | 'createdBy' | 'finishedAt' | 'finishedBy' | 'mergedInto'>[]
  /** The newest entries of its Activity, and whether there are older ones. */
  entries: readonly Pick<EntryRow, 'id' | 'seq' | 'type' | 'state' | 'author' | 'author_kind' | 'truncated' | 'target' | 'why'>[]
  more?: boolean
  /** An entry's writer by their whole handle (authorOf): a row cuts a long one. */
  writer?: (r: Pick<EntryRow, 'author' | 'author_kind' | 'truncated'>) => string
}

/** The most parts the line has; what is past them stands in Activity, where Show leads. */
export const MOST = 5

/** The entries that have a part of their own, in the line's order, after the questions. */
const TYPES: [type: string, one: string, many?: string][] = [
  ['decision', 'new decision'],
  ['note', 'new note'],
  ['correction', 'correction'],
  ['finding', 'new finding'],
  ['evidence', 'new piece of evidence', 'new pieces of evidence'],
  ['handoff', 'new hand-off'],
  ['status', 'new status', 'new statuses'],
  ['review', 'new review'],
]

const bare = (who = '') => who.split(' on ')[0]!
/** "paused by lead"; the system's hand is not named. */
const byWhom = (words: string, by?: string) => (by && by !== 'system' ? `${words} by ${by}` : words)

/** The line's parts, most telling first; undefined when nothing is new to the reader. */
export function arcNews({ me, since, turns, cut, kids, entries, more, writer = (r) => r.author }: News, now: number): string[] | undefined {
  const parts: string[] = []
  const fresh = turns.filter((t) => t.fresh)
  const say = (n: number, one: string, many?: string, atLeast = false) => n > 0 && parts.push(`${atLeast ? 'at least ' : ''}${plural(n, one, many)}`)

  // How it stands: its last move, then its place. What the reader did last themselves, they know.
  const move = fresh.filter((t) => t.kind === 'move' || t.kind === 'end').at(-1)
  if (move && move.by !== me) parts.push(byWhom(move.short ?? 'moved', move.by))
  const places = move?.kind === 'end' ? [] : fresh.filter((t) => t.kind === 'paused' || t.kind === 'back' || t.kind === 'placed')
  const place = places.at(-1)
  const back = place?.kind === 'paused' ? undefined : places.findLast((t) => t.kind === 'back')
  if (back && (back.by !== me || back === place)) {
    const pause = places.slice(0, places.indexOf(back)).findLast((t) => t.kind === 'paused')
    if (back.by !== me) parts.push(pause && pause.by !== me ? `${byWhom('paused', pause.by)}, and back since ${dayClock(back.at, now)}` : `back since ${dayClock(back.at, now)}`)
  } else if (place && place.by !== me) parts.push(byWhom(place.short!, place.by))

  // Its tickets, from their rows: those are read whole, however long the history is. The count's keys are all it counts
  // while they are as many: a ticket that is not among them was changed last by the reader.
  const counted = (since.keys ?? []).length >= since.count ? new Set(since.keys) : undefined
  const theirs = (at: number | undefined, by: string | undefined, key: string) => (at ?? 0) > since.since_at && bare(by) !== me && (!counted || counted.has(key))
  const ended = kids.filter((k) => theirs(k.finishedAt, k.finishedBy, k.key))
  say(ended.filter((k) => k.category === 'done').length, 'ticket finished', 'tickets finished')
  say(kids.filter((k) => theirs(k.createdAt, k.createdBy, k.key)).length, 'ticket opened', 'tickets opened')

  // Its entries. Where the oldest one read is newer than the look, older ones are too: how many, and of which kind, is not known.
  const theirsOf = entries.filter((r) => r.seq > since.since_seq && writer(r) !== me && r.state !== 'superseded' && r.state !== 'withdrawn')
  if (more && entries.every((r) => r.seq > since.since_seq)) say(theirsOf.length, 'new entry', 'new entries', true)
  else {
    const answers = answeredQuestions(entries as EntryRow[])
    const answered = new Set(theirsOf.flatMap((r) => (r.type === 'answer' ? [r.target ?? r.id] : answers.has(r.id) ? [answers.get(r.id)!.id] : [])))
    const rest = theirsOf.filter((r) => r.type !== 'answer' && !answers.has(r.id))
    say(rest.filter((r) => r.type === 'question' && r.state === 'open' && !answered.has(r.id)).length, 'new question')
    say(answered.size, 'question answered', 'questions answered')
    for (const [type, one, many] of TYPES) say(rest.filter((r) => r.type === type).length, one, many)
  }

  const steps = (what: string) => fresh.filter((t) => t.kind === 'step' && t.short === what && t.by !== me).reduce((n, t) => n + t.n, 0)
  for (const [what, word] of [['finished', 'done'], ['added', 'added'], ['dropped', 'dropped']] as const) say(steps(what), `step ${word}`, `steps ${word}`, cut)
  say(ended.filter((k) => k.category === 'closed' && !k.mergedInto).length, 'ticket closed, not built', 'tickets closed, not built')
  say(ended.filter((k) => k.category === 'closed' && k.mergedInto).length, 'ticket merged into another', 'tickets merged into others')

  if (parts.length === 0) return undefined
  return parts.length > MOST || cut ? [...parts.slice(0, MOST), 'and more'] : parts
}
