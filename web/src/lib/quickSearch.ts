// What the search box (BAT-296) does with words and rows: when they are
// enough to search by, a key typed whole, where a row's words are, and which
// letters of a text to mark. The server finds the tickets (search.query,
// internal/search); the marks compare as it does, as far as a page needs.
import type { components } from '../api/schema'
import { TYPE_LABELS } from './entries'
import { shortDate } from './format'
import { keysIn } from './keyRefs'

export type SearchRow = components['schemas']['SearchRow']

/** The signs around a word that belong to its sentence (internal/search's marks). */
const EDGES = /^[`*"'“”«»„,;:.!?()[\]{}<>、。「」]+|[`*"'“”«»„,;:.!?()[\]{}<>、。「」]+$/g
const KEY = /^[a-z][a-z0-9]{1,9}-[1-9][0-9]{0,17}$/
const PART = /[\p{L}\p{N}]/u
/** Scripts that join words with no blank between them: a word starts anywhere. */
const NO_BLANKS = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}]/u

/** One letter as a search compares it: no case, accent or width. Nothing for a mark or a blank of no width. */
function foldLetter(ch: string): string {
  return ch
    .normalize('NFKD')
    .toLowerCase()
    .replace(/[\p{Mn}\u00ad\u200b]/gu, '')
    .replace(/ß/g, 'ss')
    .replace(/ς/g, 'σ')
    .replace(/[‘’ʼ]/g, "'")
    .replace(/\u2010/g, '-')
}

/** A text folded, and where in the text each folded unit starts and ends. */
function fold(text: string): { folded: string; from: number[]; to: number[] } {
  let folded = ''
  const from: number[] = []
  const to: number[] = []
  let i = 0
  for (const ch of text) {
    const f = foldLetter(ch)
    // An accent that is a letter of its own belongs to the letter before it.
    if (!f && to.length) to[to.length - 1] = i + ch.length
    for (let k = 0; k < f.length; k++) {
      from.push(i)
      to.push(i + ch.length)
    }
    folded += f
    i += ch.length
  }
  return { folded, from, to }
}

/** The words typed, folded, each once. */
function wordsOf(typed: string): string[] {
  const words = fold(typed).folded.split(/\s+/).map((w) => w.replace(EDGES, '') || w)
  return [...new Set(words)].filter(Boolean)
}

/** Whether the words are enough to search by: one letter alone would read every text. */
export function enough(typed: string): boolean {
  return wordsOf(typed).some((w) => [...w].length >= 2 && PART.test(w))
}

/** The key typed whole, in either case: a ticket's or a document's, a decision's or a proposal's, in one of the reader's workspaces. */
export function wholeKey(typed: string, ws: ReadonlySet<string> | undefined): string | undefined {
  const up = typed.trim().toUpperCase()
  const ref = keysIn(up, ws)[0]
  return ref && ref.start === 0 && ref.end === up.length ? ref.key : undefined
}

export interface Piece {
  text: string
  marked: boolean
}

/** A text in pieces, those of the words typed marked: a word of up to three letters, or a key, at the start of a word only, as the server finds it. */
export function marked(text: string, typed: string): Piece[] {
  const { folded, from, to } = fold(text)
  const hits: [number, number][] = []
  for (const w of wordsOf(typed)) {
    const key = KEY.test(w)
    const start = key || [...w.normalize('NFC')].length <= 3
    for (let i = folded.indexOf(w); i >= 0; i = folded.indexOf(w, i + 1)) {
      const before = folded.slice(0, i).match(/.$/su)?.[0] ?? ''
      const at = w.match(/^./su)?.[0] ?? ''
      if (start && PART.test(before) && PART.test(at) && !NO_BLANKS.test(before) && !NO_BLANKS.test(at)) continue
      if (key && /\d/.test(folded[i + w.length] ?? '')) continue
      hits.push([from[i], to[i + w.length - 1]])
    }
  }
  hits.sort((a, b) => a[0] - b[0])
  const out: Piece[] = []
  let done = 0
  for (const [a, b] of hits) {
    if (b <= done) continue
    const s = Math.max(a, done)
    if (s > done) out.push({ text: text.slice(done, s), marked: false })
    // Words that touch are one mark.
    if (s === done && out.at(-1)?.marked) out.at(-1)!.text += text.slice(s, b)
    else out.push({ text: text.slice(s, b), marked: true })
    done = b
  }
  if (done < text.length) out.push({ text: text.slice(done), marked: false })
  return out
}

const PLACES: Record<Exclude<SearchRow['in'], 'key' | 'entry'>, string> = {
  title: 'Title',
  goal: 'Goal',
  status: 'Status',
  'next step': 'Next step',
  notes: 'Notes',
  field: 'A field',
  step: 'Step',
  'dropped step': 'Dropped step',
}

/** Where a row's sentence stands, before its colon: "Goal", "Note by impl-2, 14 Nov", "Your answer, 3 Nov". */
export function placeWords(r: SearchRow, me: string, now = Date.now()): string {
  if (r.in === 'key') return ''
  if (r.in !== 'entry') return PLACES[r.in]
  const type = TYPE_LABELS[r.type ?? ''] ?? 'Entry'
  const who = !r.by ? type : r.by === me ? `Your ${type.toLowerCase()}` : `${type} by ${r.by}`
  return [who, r.at ? shortDate(r.at, now) : '', (r.entry_state ?? '').replaceAll('_', ' ')].filter(Boolean).join(', ')
}

/** A row's page: its ticket, at the entry that has the words. */
export function rowHref(r: Pick<SearchRow, 'key' | 'in' | 'id'>): string {
  return `/t/${r.key}${r.in === 'entry' && r.id ? `#entry-${r.id}` : ''}`
}

/** The line over the rows. The server does not count further tickets, only says that there are some. */
export function countWords(n: number, more: boolean): string {
  if (!n) return ''
  if (more) return `The first ${n === 1 ? 'ticket' : `${n} tickets`}. One more word finds fewer`
  return n === 1 ? '1 ticket' : `${n} tickets, a match in the title first, then the newest`
}
