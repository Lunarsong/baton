// Writing a document a section at a time (R344; docs/design/blend
// doc-edit-b.html). doc.save takes the whole text, so the page puts the
// section it wrote into the whole text of the version it read and sends
// that. When someone saved meanwhile (409 version_conflict), the page reads
// the new version: when only other sections changed, it puts the section
// into the new text and sends again; when this section changed too, it
// shows both and saves nothing. Pure, so the page and its tests share one
// reading.
import { lineChanges } from './diff'

/** A section of a version: its id and its markdown from its heading line, as doc.read gives it. */
export interface Part {
  id: string
  text: string
  /** A redacted version's section has no heading line: its text under the heading its outline keeps, as a save sends it. */
  headed?: string
}

/** A version read whole: its number, who saved it, and its sections in order. */
export interface Base {
  version: number
  by?: string
  parts: Part[]
}

/** What a person wrote: a section's new markdown, or a new section after another (null: first). */
export type Change = { kind: 'edit'; id: string; text: string } | { kind: 'add'; after: string | null; text: string }

/** A heading line's level, from a section's markdown; 2 when it has none. */
export function headingLevel(text: string): number {
  const m = /^ {0,3}(#{1,6})(?:[ \t]|$)/.exec(text)
  return m ? m[1]!.length : 2
}

/** A text that starts with an ATX heading line. */
const HEADING = /^ {0,3}#{1,6}(?:[ \t\n]|$)/

/**
 * A whole text split as the server splits it (internal/doc/split.go): at
 * each ATX heading line outside fenced code. Any text before the first
 * heading comes first, as a part without one.
 */
export function sectionsOf(text: string): string[] {
  const out: string[] = []
  let fence: string | undefined
  let cur = ''
  for (const line of text.split(/(?<=\n)/)) {
    const l = line.replace(/\n$/, '')
    const f = /^ {0,3}(`{3,}|~{3,})/.exec(l)?.[1]
    if (fence) {
      if (f && f[0] === fence[0] && f.length >= fence.length && /^ {0,3}[`~]+[ \t]*$/.test(l)) fence = undefined
    } else if (f) fence = f
    else if (HEADING.test(l) && cur) {
      out.push(cur)
      cur = ''
    }
    cur += line
  }
  if (cur) out.push(cur)
  return out
}

/** The headings a whole text's sections start at, as the server splits it. */
export function headingsOf(text: string): string[] {
  return sectionsOf(text)
    .filter((s) => HEADING.test(s))
    .map(headingOf)
}

/** Each heading's section in a whole text, with where in the text it starts. */
export function headingStarts(text: string): { heading: string; at: number }[] {
  const out: { heading: string; at: number }[] = []
  let at = 0
  for (const s of sectionsOf(text)) {
    if (HEADING.test(s)) out.push({ heading: headingOf(s), at })
    at += s.length
  }
  return out
}

/**
 * Where a picture goes in the whole text for a caret at `at` (R361): one put
 * in above the first heading, where the server's split would refuse the
 * save, goes after that heading's line; anywhere else, at the caret.
 */
export function pictureAt(text: string, at: number): number {
  const first = headingStarts(text)[0]
  if (!first || at > first.at) return at
  const end = text.indexOf('\n', first.at)
  return end < 0 ? text.length : end
}

/** A section's heading line's words, without its #s. */
export function headingOf(text: string): string {
  const first = text.split('\n', 1)[0] ?? ''
  return first.replace(/^ {0,3}#{1,6}[ \t]*/, '').replace(/[ \t]+#+[ \t]*$/, '').trim()
}

/** A section's markdown from its level, heading and text: the heading line, a blank line, the text, one newline. */
export function composeSection(level: number, heading: string, body: string): string {
  const line = `${'#'.repeat(Math.min(Math.max(level, 1), 6))} ${heading.trim()}\n`
  const text = body.replace(/^\n+/, '').trimEnd()
  return text ? `${line}\n${text}\n` : line
}

/** A section as read, and as a save sends it. */
export function partOf(o: { id: string; level: number; heading: string }, text: string): Part {
  return HEADING.test(text) ? { id: o.id, text } : { id: o.id, text, headed: composeSection(o.level, o.heading, text) }
}

/** A section's text ending in a blank line, so the next heading starts its own block. */
function spaced(text: string): string {
  const t = text.endsWith('\n') ? text : `${text}\n`
  return t.endsWith('\n\n') ? t : `${t}\n`
}

/** The whole text with the change made: every other section exactly as read. */
export function applyChange(parts: readonly Part[], c: Change): string {
  const texts = parts.map((p) => p.headed ?? p.text)
  if (c.kind === 'edit') {
    const i = parts.findIndex((p) => p.id === c.id)
    if (i < 0) throw new Error(`section ${c.id} is not in the text`)
    texts[i] = c.text
  } else {
    const i = c.after === null ? -1 : parts.findIndex((p) => p.id === c.after)
    if (c.after !== null && i < 0) throw new Error(`section ${c.after} is not in the text`)
    texts.splice(i + 1, 0, c.text)
  }
  return texts.map((t, i) => (i < texts.length - 1 ? spaced(t) : t)).join('')
}

/** What the page does with a refused save: send the new text, or show theirs beside yours. */
export type Rebase = { ok: true; text: string } | { ok: false; theirs?: Part }

/**
 * Puts the change onto the version saved meanwhile. An edit goes on when its
 * section is still there and reads as it did (only other sections changed);
 * otherwise theirs is returned to show, absent when they removed it. A new
 * section goes after the section it was asked after, or, when that one is
 * gone, at the place it had.
 */
export function rebase(base: Base, next: Base, c: Change): Rebase {
  if (c.kind === 'edit') {
    const was = base.parts.find((p) => p.id === c.id)
    const now = next.parts.find((p) => p.id === c.id)
    if (!now) return { ok: false }
    if (!was || was.text.trimEnd() !== now.text.trimEnd()) return { ok: false, theirs: now }
    return { ok: true, text: applyChange(next.parts, c) }
  }
  if (c.after === null || next.parts.some((p) => p.id === c.after)) return { ok: true, text: applyChange(next.parts, c) }
  const at = Math.min(base.parts.findIndex((p) => p.id === c.after), next.parts.length - 1)
  return { ok: true, text: applyChange(next.parts, { ...c, after: at < 0 ? null : next.parts[at]!.id }) }
}

/**
 * Carry mine over: the change made again on the version saved meanwhile.
 * An edit of a section they removed comes back as a new section after the
 * section before it.
 */
export function carryOver(base: Base, next: Base, c: Change): Change {
  if (c.kind !== 'edit' || next.parts.some((p) => p.id === c.id)) return c
  const i = base.parts.findIndex((p) => p.id === c.id)
  return { kind: 'add', after: i > 0 ? base.parts[i - 1]!.id : null, text: c.text }
}

export function isVersionConflict(e: unknown): boolean {
  const p = (e as { problem?: { status?: number; code?: string } } | undefined)?.problem
  return p?.status === 409 && p.code === 'version_conflict'
}

export interface SaveIO {
  save: (text: string, expected: number) => Promise<{ version: number }>
  /** The current version, whole. */
  read: () => Promise<Base>
}

export type SaveOutcome = { saved: number } | { refused: Base; theirs?: Part }

/**
 * Saves the change onto base; on a version_conflict, reads the new version
 * and sends again onto it while only other sections changed (at most tries
 * times), else returns the new version and theirs. Any other refusal throws.
 */
export async function saveChange(io: SaveIO, base: Base, c: Change, tries = 3): Promise<SaveOutcome> {
  let text = applyChange(base.parts, c)
  let expected = base.version
  for (let i = 0; ; i++) {
    try {
      return { saved: (await io.save(text, expected)).version }
    } catch (e) {
      if (!isVersionConflict(e) || i >= tries) throw e
    }
    const next = await io.read()
    const r = rebase(base, next, c)
    if (!r.ok) return { refused: next, theirs: r.theirs }
    text = r.text
    expected = next.version
  }
}

/** A word that ends a sentence: its stop, then any closing quotes or brackets. */
const STOP = /[.!?]["'’”)\]]*$/
/** A word that starts a sentence: any opening quotes or brackets, then a capital. */
const START = /^["'‘“(\[]*\p{Lu}/u

/**
 * The sentence of before (counted from 0) that both theirs and mine changed,
 * from the word diff each makes against it; undefined when they changed
 * different sentences. A sentence ends at a word ending in . ! or ? that the
 * text's last word or a capital follows, so "e.g. the" stays in one; words
 * put in after a sentence's end belong to the next sentence, and a sentence
 * added after the last changes none.
 */
export function bothChanged(before: string, theirs: string, mine: string): number | undefined {
  const a = before.split(/\s+/).filter((w) => w !== '')
  const ends = a.map((w, i) => STOP.test(w) && (i === a.length - 1 || START.test(a[i + 1]!)))
  const of: number[] = []
  for (let i = 0; i < a.length; i++) of[i] = i === 0 ? 0 : of[i - 1]! + (ends[i - 1] ? 1 : 0)
  const touched = (after: string): Set<number> | undefined => {
    const b = after.split(/\s+/).filter((w) => w !== '')
    if (a.length * b.length > MARK_LIMIT) return undefined
    const out = new Set<number>()
    let i = 0
    for (const c of lineChanges(a, b)) {
      if (c.before !== undefined) {
        if (c.before !== c.after) out.add(of[i]!)
        i++
      } else if (i < a.length) out.add(i > 0 && !ends[i - 1] ? of[i - 1]! : of[i]!)
      else if (i > 0 && !ends[i - 1]) out.add(of[i - 1]!)
    }
    return out
  }
  const t = touched(theirs)
  const m = touched(mine)
  if (!t || !m) return undefined
  const both = [...t].filter((s) => m.has(s))
  return both.length ? Math.min(...both) : undefined
}

const ORDINALS = ['first', 'second', 'third', 'fourth', 'fifth', 'sixth', 'seventh', 'eighth', 'ninth', 'tenth']

/** A sentence by its place (from 0): "the first sentence", or "sentence 12" past the tenth. */
export function sentenceWords(i: number): string {
  return i < ORDINALS.length ? `the ${ORDINALS[i]} sentence` : `sentence ${i + 1}`
}

/** A piece of a section's text beside the version it changed: kept, put in or taken out. */
export interface Mark {
  text: string
  mark?: 'ins' | 'del'
}

/** Above this many word pairs the marks are left out and the text shows as it is. */
const MARK_LIMIT = 1_500_000

/** The words after reads in, marked against before: what one side put in and took out. */
export function wordMarks(before: string, after: string): Mark[] {
  const a = before.split(/(\s+)/).filter((w) => w !== '')
  const b = after.split(/(\s+)/).filter((w) => w !== '')
  if (a.length * b.length > MARK_LIMIT) return [{ text: after }]
  const out: Mark[] = []
  // Spaces between two words of one mark join them, so a run put in reads as one mark.
  let gap = ''
  const push = (text: string, mark?: Mark['mark']) => {
    if (mark === undefined && /^\s+$/.test(text)) {
      gap += text
      return
    }
    const last = out[out.length - 1]
    if (last && last.mark === mark) last.text += gap + text
    else if (mark === undefined) out.push({ text: gap + text })
    else {
      if (gap && last && last.mark === undefined) last.text += gap
      else if (gap) out.push({ text: gap })
      out.push({ text, mark })
    }
    gap = ''
  }
  for (const c of lineChanges(a, b)) {
    if (c.before === c.after) push(c.after!)
    else {
      if (c.before !== undefined && !/^\s+$/.test(c.before)) push(c.before, 'del')
      if (c.after !== undefined) push(c.after, /^\s+$/.test(c.after) ? undefined : 'ins')
    }
  }
  const last = out[out.length - 1]
  if (gap && last && last.mark === undefined) last.text += gap
  else if (gap) out.push({ text: gap })
  return out
}

/** What Carry mine over makes of a whole text written on base once next was saved. */
export interface Merged {
  /** next's text with mine's changes put in. */
  text: string
  /** The sections of base (counted from 1) that mine changed or took out. */
  changed: number[]
  /** How many sections mine put in. */
  added: number
  /** Whether mine put base's sections in another order. */
  moved: boolean
  /** The headings of the sections both changed: kept with both texts marked, or, taken out by one side and changed by the other, kept. */
  both: string[]
}

const MARK_MINE = '<<<<<<< Yours'

/** Whether a text still holds a place Carry mine over marked for the person to choose. */
export function hasMarks(text: string): boolean {
  return text.split('\n').includes(MARK_MINE)
}

/** A section's heading line, then mine's and theirs' texts between marks. */
function marked(mine: string, theirs: string, next: Base): string {
  const body = (t: string) => t.replace(/^[^\n]*\n?/, '').replace(/^\n+/, '').trimEnd()
  return `${mine.split('\n', 1)[0]}\n\n${MARK_MINE}\n${body(mine)}\n=======\n${body(theirs)}\n>>>>>>> Version ${next.version}, ${next.by ?? 'theirs'}’s\n`
}

/**
 * Carry mine over for the whole text, a section at a time as the section
 * editor carries one over. Mine's sections are matched to base's by heading
 * (the k-th of a heading to the k-th) and next's to base's by id. A section
 * only mine changed takes mine; only next changed, next's; both changed
 * alike, mine; both changed otherwise, its heading with both texts between
 * marks, to choose. Mine's order stands; next's new sections go after the
 * section they follow, and a section one side took out and the other
 * changed is kept, so nothing either wrote is lost. A heading mine renamed
 * reads as a section taken out and one put in.
 */
export function mergeWhole(base: Base, next: Base, mine: string): Merged {
  const same = (a: string, b: string) => a.trimEnd() === b.trimEnd()
  const num = (id: string) => base.parts.findIndex((p) => p.id === id) + 1
  const theirs = new Map(next.parts.map((p) => [p.id, p]))
  const pool = new Map<string, Part[]>()
  for (const p of base.parts) pool.set(headingOf(p.text), [...(pool.get(headingOf(p.text)) ?? []), p])
  const r: Merged = { text: '', changed: [], added: 0, moved: false, both: [] }
  const out: { id?: string; text: string }[] = []
  const used = new Set<string>()
  let last = 0
  for (const m of sectionsOf(mine)) {
    const b = HEADING.test(m) ? pool.get(headingOf(m))?.shift() : undefined
    if (!b) {
      r.added++
      out.push({ text: m })
      continue
    }
    used.add(b.id)
    if (num(b.id) < last) r.moved = true
    last = num(b.id)
    const t = theirs.get(b.id)
    const mineChanged = !same(m, b.text)
    if (mineChanged) r.changed.push(num(b.id))
    if (t && same(t.text, b.text)) out.push({ id: b.id, text: m })
    else if (!mineChanged) {
      // Only theirs changed it, or took it out.
      if (t) out.push({ id: b.id, text: t.text })
    } else if (!t || same(m, t.text)) {
      if (!t) r.both.push(headingOf(m))
      out.push({ id: b.id, text: m })
    } else {
      r.both.push(headingOf(m))
      out.push({ id: b.id, text: marked(m, t.text, next) })
    }
  }
  for (const p of base.parts) if (!used.has(p.id)) r.changed.push(num(p.id))
  // next's new sections, and those mine took out that next changed.
  next.parts.forEach((p, i) => {
    const was = base.parts.find((x) => x.id === p.id)
    if (was && (used.has(p.id) || same(was.text, p.text))) return
    if (was) r.both.push(headingOf(p.text))
    let at = 0
    for (let k = i - 1; k >= 0 && at === 0; k--) at = out.findIndex((o) => o.id === next.parts[k]!.id) + 1
    out.splice(at, 0, { id: p.id, text: p.text })
  })
  r.changed.sort((a, b) => a - b)
  r.text = out.map((o, i) => (i < out.length - 1 ? spaced(o.text) : o.text)).join('')
  return r
}
