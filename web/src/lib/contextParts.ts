// A decision's context in parts (R466; d16b): the summary first, then
// labelled parts, each from one of the agent's bold leads or headings, and
// the pictures as a row of thumbnails. The page reads the stored Markdown
// as it is; nothing about the context changes on the server.
//
// - The summary is the first paragraph before any lead.
// - A part runs from one lead to the next. A lead is a heading, or a short
//   bold run that opens a paragraph and either ends in "." or ":" (inside
//   the bold or right after it) or is alone on its line, as a heading is.
//   "**Note** that …", bold words further into a paragraph, and a list item
//   that starts with bold are not leads.
// - A paragraph of pictures alone gives its pictures to its part.
// - A context with no leads is its summary and one part, "The rest of the
//   context"; paragraphs between the summary and the first lead are a part
//   of their own, "More context".
// - At most 600 characters as read (the server's context_long) nothing
//   folds: the page shows it whole.
import { imagesOf } from './markdown'

export interface ContextPicture {
  id: string
  alt: string
}

export interface ContextPart {
  label: string
  /** The part's Markdown, its lead and its paragraphs of pictures alone taken out. */
  body: string
  /** Its first paragraph in plain words: the line a folded part shows. */
  first: string
  /** Every picture in the part, in order. */
  pictures: ContextPicture[]
  /** The pictures of its paragraphs that hold only pictures: thumbnails at the part's end. */
  alone: ContextPicture[]
}

export interface ContextDigest {
  /** The first paragraph before any lead, as Markdown; '' when the context starts with a lead. */
  summary: string
  parts: ContextPart[]
  /** Every picture in the context, in order: the thumbnail row. */
  pictures: ContextPicture[]
  /** Pictures alone before the summary, in no part. */
  loose: ContextPicture[]
  /** Its length as read (readLength), as the server's context_long counts it. */
  chars: number
  words: number
  minutes: number
  /** The parts came from the agent's own leads. */
  leads: boolean
  /** Long enough to fold: past about 600 characters (R466's writing rule). */
  folds: boolean
}

/** R466: under about 600 characters a context is read whole (the server's context_long). */
export const CONTEXT_FOLD_CHARS = 600
/** A bold run longer than this is emphasis, not a part's label. */
const LEAD_MAX = 60
export const REST_LABEL = 'The rest of the context'
export const MORE_LABEL = 'More context'

const IMAGE = /!\[[^\]]*\]\([^)]*\)/g
const HEADING = /^ {0,3}#{1,6}[ \t]+(.+?)[ \t]*#*[ \t]*$/
const BOLD_LEAD = /^(\*\*|__)(?=\S)([^\n]+?)(?<=\S)\1/
const FENCE = /^ {0,3}(`{3,}|~{3,})/

/** Paragraphs (blocks split by blank lines), a fenced block kept whole. */
function blocks(src: string): string[] {
  const out: string[] = []
  let cur: string[] = []
  let fence = ''
  for (const line of src.replace(/\r\n?/g, '\n').split('\n')) {
    const f = FENCE.exec(line)
    if (fence) {
      cur.push(line)
      if (f && f[1][0] === fence[0] && f[1].length >= fence.length && line.trim() === f[1]) fence = ''
      continue
    }
    if (f) fence = f[1]
    // A heading starts a block, with or without a blank line before it.
    else if (cur.length && HEADING.test(line)) {
      out.push(cur.join('\n'))
      cur = []
    }
    if (line.trim() === '' && !fence) {
      if (cur.length) out.push(cur.join('\n'))
      cur = []
      continue
    }
    cur.push(line)
  }
  if (cur.length) out.push(cur.join('\n'))
  return out
}

/** A block that opens a part: its label and what follows the lead. */
function leadOf(block: string): { label: string; rest: string } | undefined {
  const nl = block.indexOf('\n')
  const line = nl < 0 ? block : block.slice(0, nl)
  const h = HEADING.exec(line)
  if (h) return { label: tidyLabel(plainText(h[1])), rest: nl < 0 ? '' : block.slice(nl + 1).trim() }
  const b = BOLD_LEAD.exec(block)
  if (!b || b[2].includes(b[1]) || b[2].length > LEAD_MAX) return undefined
  // It ends in "." or ":", inside the bold or right after it, or nothing
  // follows it on its line: "**Note** that …" is emphasis.
  const after = block.slice(b[0].length)
  if (!/[.:]$/.test(b[2]) && !/^[.:]/.test(after) && !/^[ \t]*(\n|$)/.test(after)) return undefined
  const label = tidyLabel(plainText(b[2]))
  if (!label) return undefined
  return { label, rest: after.replace(/^[.:]?[ \t]*/, '').trim() }
}

function tidyLabel(s: string): string {
  return s.replace(/[\s.:]+$/, '').trim()
}

/** Markdown in plain words, on one line: no pictures, link targets or marks. */
export function plainText(md: string): string {
  return md
    .replace(IMAGE, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/^ {0,3}(?:#{1,6}[ \t]+|[-*+][ \t]+|\d+[.)][ \t]+|>[ \t]?)/gm, '')
    .replace(/\*\*|__|`+/g, '')
    .replace(/(?<![\w*])[*_](?=\S)|(?<=\S)[*_](?![\w*])/g, '')
    .replace(/\s+/g, ' ')
    .trim()
}

const LIST_OR_QUOTE = /^ {0,3}(?:[-*+][ \t]|\d+[.)][ \t]|>)/
const REF_DEF = /^ {0,3}\[[^\]]+\]:[ \t]*\S+/
const REF_IMAGE = /!\[[^\]]*\]\[[^\]]*\]/g
const AUTOLINK = /<((?:https?|mailto):[^>\s]+)>/g

/**
 * The context's length as read, in characters, as the server's context_long
 * counts it (internal/mdref ReadLength): no Markdown marks, no link targets,
 * no pictures (their alt text included), code whole, and a line break inside
 * a paragraph one space; a paragraph break counts nothing.
 */
export function readLength(src: string): number {
  let n = 0
  for (const block of blocks(src)) {
    const lines = block.split('\n')
    if (FENCE.test(lines[0])) {
      const inner = lines.slice(1)
      if (inner.length && FENCE.test(inner[inner.length - 1])) inner.pop()
      n += inner.reduce((a, l) => a + [...l].length + 1, 0)
      continue
    }
    lines.forEach((line, i) => {
      if (REF_DEF.test(line)) return
      n += [...plainText(line.replace(REF_IMAGE, ' ').replace(AUTOLINK, '$1'))].length
      if (i > 0 && !LIST_OR_QUOTE.test(line) && !REF_DEF.test(lines[i - 1])) n++
    })
  }
  return n
}

type IsFile = (id: string) => boolean

function picturesOnly(block: string, isFile: IsFile): boolean {
  const all = imagesOf(block)
  return block.replace(IMAGE, '').trim() === '' && all.length > 0 && !all.some((x) => isFile(x.id))
}

/**
 * The context's summary, parts and pictures, as the page shows them. A
 * cited file that isFile says is no picture stays in its text (BAT-312).
 */
export function contextParts(src: string, isFile: IsFile = () => false): ContextDigest {
  const picturesOf = (text: string) => imagesOf(text).filter((x) => !isFile(x.id))
  let summary = ''
  let summed = false
  const loose: ContextPicture[] = []
  const parts: ContextPart[] = []
  // Paragraphs after the summary and before any lead.
  let pre: { texts: string[]; alone: ContextPicture[] } | undefined
  let cur: { label: string; texts: string[]; alone: ContextPicture[] } | undefined
  const done: { label: string; texts: string[]; alone: ContextPicture[] }[] = []
  for (const block of blocks(src)) {
    if (picturesOnly(block, isFile)) {
      const pics = imagesOf(block)
      if (cur) cur.alone.push(...pics)
      else if (summed) (pre ??= { texts: [], alone: [] }).alone.push(...pics)
      else loose.push(...pics)
      continue
    }
    const lead = FENCE.test(block) ? undefined : leadOf(block)
    if (lead) {
      summed = true
      cur = { label: lead.label, texts: lead.rest ? [lead.rest] : [], alone: [] }
      done.push(cur)
      continue
    }
    if (cur) cur.texts.push(block)
    else if (!summed) {
      summary = block
      summed = true
    } else (pre ??= { texts: [], alone: [] }).texts.push(block)
  }
  const leads = done.length > 0
  if (pre) done.unshift({ label: leads ? MORE_LABEL : REST_LABEL, ...pre })
  for (const p of done) {
    const body = p.texts.join('\n\n')
    const inline = p.texts.flatMap(picturesOf)
    parts.push({ label: p.label, body, first: plainText(p.texts[0] ?? ''), pictures: [...inline, ...p.alone].sort((a, b) => order(src, a) - order(src, b)), alone: p.alone })
  }
  const plain = plainText(src)
  const words = plain ? plain.split(' ').length : 0
  const chars = readLength(src)
  return { summary, parts, pictures: picturesOf(src), loose, chars, words, minutes: Math.max(1, Math.round(words / 200)), leads, folds: chars > CONTEXT_FOLD_CHARS }
}

function order(src: string, p: ContextPicture): number {
  return src.indexOf(p.id)
}

const count = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

/** "5 parts · 4 pictures · about 2 minutes to read", beside "Why this is asked". */
export function contextMeta(c: Pick<ContextDigest, 'parts' | 'pictures' | 'minutes'>): string {
  return [...(c.parts.length ? [count(c.parts.length, 'part')] : []), ...(c.pictures.length ? [count(c.pictures.length, 'picture')] : []), `about ${count(c.minutes, 'minute')} to read`].join(' · ')
}
