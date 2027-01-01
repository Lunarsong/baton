// Who replies to whom on a ticket, as its page draws it (BAT-78): under an
// entry one line for each of its newest replies, and on a reply a line for
// what it answers. entry.list gives both with its pages (replies,
// answering), from the whole ticket whatever its filters leave out; a reply
// the stream loaded since then counts with them, so one just posted stands
// under an entry whose page was read before it. An entry's reply is an
// answer to it or a note that names it; a correction is none.
import type { EntryLine, EntryList, EntryReplies, EntryRow, EntryView, MemberView } from '../api/types'
import { authorOf } from './entries'
import { guard } from './guard'
import { plainText } from './markdown'

const countsNew = guard('ui_reply_lines_new', 'a reply loaded since its entry was read is neither counted nor shown under it')
const readsAgain = guard('ui_reply_lines_again', "a reply's line keeps the words it had before its entry was read again, redacted since")
const quotesGiven = guard('ui_answering_words', 'an answer to a corrected question quotes the words it was first asked in')
const saysGone = guard('ui_reply_lines_say', "a withdrawn, redacted, corrected or superseded reply's line looks like any other")

/** How many replies stand under an entry before "n earlier replies". */
export const REPLIES_SHOWN = 3

/** The entry a row answers: an answer's question, or what a note replies to. */
export function answersTo(r: Pick<EntryRow, 'type' | 'target'>): string | undefined {
  return r.type === 'answer' || r.type === 'note' ? r.target : undefined
}

/** What the stream's reads said of replies: each entry's, with the event its read saw; and every entry's line, by id. */
export interface KnownReplies {
  of: ReadonlyMap<string, { total: number; at: number }>
  /** Each entry's replies read, by id. */
  under: ReadonlyMap<string, ReadonlySet<string>>
  lines: ReadonlyMap<string, EntryLine>
}

export const NO_REPLIES: KnownReplies = { of: new Map(), under: new Map(), lines: new Map() }

/** What a read adds: a page of the list, or an entry's replies read alone. */
export function learn(k: KnownReplies, page: Pick<EntryList, 'as_of_seq' | 'answering'> & { replies?: EntryReplies[] | null; entries?: readonly EntryRow[] | null }): KnownReplies {
  // An entry read again says what its line does: a redacted one keeps none of its words there.
  const again = readsAgain.off() ? [] : (page.entries ?? []).filter((r) => k.lines.has(r.id) && !k.lines.get(r.id)!.redacted)
  if (!page.replies?.length && !page.answering?.length && !again.length) return k
  const of = new Map(k.of)
  const under = new Map(k.under)
  const lines = new Map(k.lines)
  for (const r of again) lines.set(r.id, { ...lineOf(r), author: lines.get(r.id)!.author })
  for (const r of page.replies ?? []) {
    if ((of.get(r.entry)?.at ?? -1) <= page.as_of_seq) of.set(r.entry, { total: r.total, at: page.as_of_seq })
    under.set(r.entry, new Set([...(under.get(r.entry) ?? []), ...(r.lines ?? []).map((l) => l.id)]))
    for (const l of r.lines ?? []) lines.set(l.id, l)
  }
  for (const l of page.answering ?? []) lines.set(l.id, l)
  return { of, under, lines }
}

/** A line once its entry was read again, its state moved; k itself when it holds none. */
export function relearn(k: KnownReplies, e: Pick<EntryView, 'id' | 'state' | 'why' | 'correction'>): KnownReplies {
  const was = k.lines.get(e.id)
  if (!was) return k
  const line = { ...was, state: e.state, corrected: e.why?.reason === 'corrected', correction: e.correction }
  if (line.state === 'withdrawn') delete line.excerpt
  return { ...k, lines: new Map(k.lines).set(e.id, line) }
}

/** A loaded row as a line, its writer named whole by the members. */
export function lineOf(r: EntryRow, members?: readonly MemberView[]): EntryLine {
  const { id, type, state, seq, created_at, author_kind, truncated, correction, given_to } = r
  return { id, type, state, seq, created_at, author: authorOf(r, members), author_kind, truncated, correction, given_to, corrected: r.why?.reason === 'corrected', excerpt: state === 'withdrawn' ? undefined : r.excerpt }
}

/** An entry's replies as the page shows them: how many, and those read, oldest first. */
export interface Replies {
  total: number
  lines: EntryLine[]
}

/** Each entry's replies, from the reads and the rows loaded (newest first). */
export function repliesOf(rows: readonly EntryRow[], k: KnownReplies, members?: readonly MemberView[]): Map<string, Replies> {
  const loaded = new Map<string, EntryRow[]>()
  for (const r of rows) {
    const to = answersTo(r)
    if (to) loaded.set(to, [...(loaded.get(to) ?? []), r])
  }
  const out = new Map<string, Replies>()
  for (const id of new Set([...k.of.keys(), ...loaded.keys()])) {
    const read = k.of.get(id)
    const since = countsNew.off() ? [] : (loaded.get(id) ?? [])
    const lines = new Map<string, EntryLine>()
    for (const x of k.under.get(id) ?? []) lines.set(x, k.lines.get(x)!)
    for (const r of since) if (!lines.has(r.id)) lines.set(r.id, k.lines.get(r.id) ?? lineOf(r, members))
    const total = (read?.total ?? 0) + since.filter((r) => r.seq > (read?.at ?? -1)).length
    if (total) out.set(id, { total: Math.max(total, lines.size), lines: [...lines.values()].sort((a, b) => a.seq - b.seq) })
  }
  return out
}

/**
 * What a reply answers, as a line: from its page's read, or its row;
 * undefined while neither names it. A corrected question has the words the
 * answer was given to: those that hold, unless the answer names others.
 */
export function answeredLine(r: EntryRow, k: KnownReplies, rowOf: (id: string) => EntryRow | undefined, members?: readonly MemberView[]): EntryLine | undefined {
  const to = answersTo(r)
  if (!to) return undefined
  const row = rowOf(to)
  const line = k.lines.get(to) ?? (row && lineOf(row, members))
  const words = r.given_to ?? line?.correction
  return line && words && r.type === 'answer' && !quotesGiven.off() ? { ...line, excerpt: words.excerpt, truncated: words.truncated, redacted: false } : line
}

/** What became of an entry, before its words or in their place: "Withdrawn", "Redacted", "Corrected", "Superseded". */
export function lineSays(l: EntryLine): string | undefined {
  if (saysGone.off()) return undefined
  if (l.redacted) return 'Redacted'
  if (l.state === 'withdrawn') return 'Withdrawn'
  if (l.corrected) return 'Corrected'
  return l.state === 'superseded' ? 'Superseded' : undefined
}

/** A line's words: none when withdrawn or redacted, else its plain text, without the "@handle" that only addressed the entry's own writer. */
export function lineWords(l: EntryLine, writer?: string): string {
  const words = plainText(l.excerpt ?? '', { cut: l.truncated })
  const at = `@${writer} `
  return writer && words.startsWith(at) ? words.slice(at.length).trimStart() : words
}

/** "3 replies"; "2 answers" when all of them read are answers and none is left out. */
export function repliesText(r: Replies): string {
  const word = r.lines.length === r.total && r.lines.every((l) => l.type === 'answer') ? ['answer', 'answers'] : ['reply', 'replies']
  return `${r.total} ${word[r.total === 1 ? 0 : 1]}`
}

/** The newest page read again, joined to the older rows still loaded; undefined when rows between them are not. */
export function renewed(rows: readonly EntryRow[], newest: readonly EntryRow[]): EntryRow[] | undefined {
  const last = newest.at(-1)
  const i = last ? rows.findIndex((r) => r.id === last.id) : -1
  return i < 0 ? undefined : [...newest, ...rows.slice(i + 1)]
}
