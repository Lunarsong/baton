// Two markdown texts compared as a reader sees them: each is rendered as the
// document renders it (lib/markdown, both its layers), and the two pages are
// compared block by block, then word by word. A table is compared by column
// and by row, a list by item, a code block by line; a paragraph, a cell, an
// item or a line that stays keeps its words, with those taken out and those
// put in marked, each with its own formatting. A block only one side has is
// taken out or put in whole. DocDiff.tsx draws the result: both sides in one
// text, or each on its own.
import type { AttachmentInfo } from './attachments'
import { renderMarkdown, type Refs } from './markdown'
import { wordOps } from './docProposal'

/** Which side a block is on: both, the text before, or the text after. */
export type Side = 'both' | 'before' | 'after'

/** Formatting around a word, outermost first: an element's name and the attributes drawn. */
export interface Wrap {
  tag: string
  attrs: Record<string, string>
}

/** Words of one formatting in a run. */
export interface Piece {
  text: string
  wraps: Wrap[]
}

/** Neighbouring words kept, taken out or put in; space says a space comes before. */
export interface Run {
  kind: 'same' | 'del' | 'ins'
  space: boolean
  pieces: Piece[]
}

export interface Leaf {
  type: 'leaf'
  tag: string
  attrs: Record<string, string>
  side: Side
  runs: Run[]
}
export interface Group {
  type: 'group'
  tag: string
  attrs: Record<string, string>
  side: Side
  children: Block[]
}
export type Block = Leaf | Group

const CONTAINERS = new Set(['ul', 'ol', 'li', 'blockquote', 'table', 'thead', 'tbody', 'tr', 'pre'])
const BLOCKS = new Set([...CONTAINERS, 'p', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'td', 'th'])
const INLINE = new Set(['a', 'strong', 'em', 's', 'del', 'code', 'span'])
const ATTRS = ['href', 'title', 'target', 'rel', 'start', 'data-align', 'data-task', 'data-diagram']

const tagOf = (e: Element) => e.tagName.toLowerCase()
const attrsOf = (e: Element): Record<string, string> => Object.fromEntries(ATTRS.filter((a) => e.hasAttribute(a)).map((a) => [a, e.getAttribute(a)!]))

/** A word as rendered: its text, its formatting, and whether a space comes before it. */
interface Word {
  text: string
  wraps: Wrap[]
  space: boolean
}

const keyOf = (w: Word) => `${w.wraps.map((x) => x.tag + JSON.stringify(x.attrs)).join('>')}\u0000${w.text}`

/** An element's words, in order, spaces between them collapsed as a page draws them. */
function wordsOf(root: Node, whole = false): Word[] {
  const out: Word[] = []
  let space = false
  const walk = (n: Node, wraps: Wrap[]) => {
    if (n.nodeType === 3) {
      for (const part of (n.textContent ?? '').split(whole ? /()/ : /(\s+)/)) {
        if (part === '') continue
        if (/^\s+$/.test(part) && !whole) space = true
        else {
          out.push({ text: part, wraps, space: space && out.length > 0 })
          space = false
        }
      }
      return
    }
    if (n.nodeType !== 1) return
    const e = n as Element
    const tag = tagOf(e)
    if (tag === 'br') {
      out.push({ text: '\n', wraps, space: false })
      space = false
      return
    }
    if (e.hasAttribute('data-attachment')) {
      // A picture Baton keeps: its words, as the picture itself is the document's; another picture under the same words is a change.
      out.push({ text: `[picture${e.getAttribute('data-alt') ? `: ${e.getAttribute('data-alt')}` : ''}]`, wraps: [...wraps, { tag: 'span', attrs: { 'data-picture': e.getAttribute('data-attachment')! } }], space: space && out.length > 0 })
      space = false
      return
    }
    // A nested block's words (a paragraph in an item) stand apart.
    if (BLOCKS.has(tag) && out.length) space = true
    const next = INLINE.has(tag) && !(tag === 'span' && !e.hasAttribute('data-task')) ? [...wraps, { tag, attrs: attrsOf(e) }] : wraps
    for (const c of e.childNodes) walk(c, next)
  }
  for (const c of root.childNodes) walk(c, [])
  return out
}

/** Ops over words as runs: neighbours of one kind together, neighbouring words of one formatting in one piece. */
function runsOf(ops: { kind: Run['kind']; w: Word }[]): Run[] {
  const out: Run[] = []
  for (const { kind, w } of ops) {
    const run = out[out.length - 1]
    const sig = keyOf({ ...w, text: '' })
    if (run?.kind === kind) {
      const last = run.pieces[run.pieces.length - 1]!
      const gap = w.space ? ' ' : ''
      if (w.text !== '\n' && last.text !== '\n' && keyOf({ text: '', wraps: last.wraps, space: false }) === sig) last.text += gap + w.text
      else {
        if (gap) run.pieces.push({ text: gap, wraps: [] })
        run.pieces.push({ text: w.text, wraps: w.wraps })
      }
    } else out.push({ kind, space: w.space, pieces: [{ text: w.text, wraps: w.wraps }] })
  }
  return out
}

/** The words of two texts compared: those kept as the text after has them. */
function wordRuns(a: Word[], b: Word[]): Run[] {
  let i = 0
  let j = 0
  return runsOf(
    wordOps(a.map(keyOf), b.map(keyOf)).map((op) => {
      if (op.kind === 'del') return { kind: 'del' as const, w: a[i++]! }
      if (op.kind === 'ins') return { kind: 'ins' as const, w: b[j++]! }
      i++
      return { kind: 'same' as const, w: b[j++]! }
    }),
  )
}

/** A part of a block to compare: its element, or a code line's words. */
interface Part {
  tag: string
  attrs: Record<string, string>
  words: Word[]
  kids?: Part[]
}

function partOf(e: Element): Part {
  const tag = tagOf(e)
  const attrs = attrsOf(e)
  if (tag === 'pre') {
    const lines = (e.textContent ?? '').replace(/\n$/, '').split('\n')
    const kids = lines.map((line): Part => ({ tag: 'line', attrs: {}, words: lineWords(line) }))
    return { tag, attrs, words: kids.flatMap((k) => k.words), kids }
  }
  const words = wordsOf(e)
  const blocks = [...e.children].filter((c) => BLOCKS.has(tagOf(c)))
  if (!CONTAINERS.has(tag) || (tag === 'li' && blocks.length === 0)) return { tag, attrs, words }
  // An item's own words before a nested list are a part of their own.
  const kids: Part[] = []
  let loose: Node[] = []
  const flush = () => {
    const box = e.ownerDocument.createElement('div')
    for (const n of loose) box.append(n.cloneNode(true))
    loose = []
    const ws = wordsOf(box)
    if (ws.length) kids.push({ tag: 'text', attrs: {}, words: ws })
  }
  for (const c of e.childNodes) {
    if (c.nodeType === 1 && BLOCKS.has(tagOf(c as Element))) {
      flush()
      kids.push(partOf(c as Element))
    } else loose.push(c)
  }
  flush()
  return { tag, attrs, words, kids }
}

/** A code line's words: its spaces are its own, kept as typed. */
function lineWords(line: string): Word[] {
  return line
    .split(/(\s+|[^\w\s])/)
    .filter((x) => x !== '')
    .map((text) => ({ text, wraps: [], space: false }))
}

/** A part whose words stay but whose drawing changes (a list's first number, a column's alignment, code drawn as a diagram) is a change. */
const sameAttrs = (a: Part, b: Part) => JSON.stringify(a.attrs) === JSON.stringify(b.attrs)

const sameWords = (a: Part, b: Part) => a.words.length === b.words.length && a.words.every((w, i) => keyOf(w) === keyOf(b.words[i]!))

/** How alike two parts are, 0 to 1: the share of their words they have in common. */
function alike(a: Part, b: Part): number {
  if (a.tag !== b.tag) return 0
  if (sameWords(a, b)) return 1
  const n = a.words.length + b.words.length
  const had = new Map<string, number>()
  for (const w of a.words) had.set(w.text, (had.get(w.text) ?? 0) + 1)
  let common = 0
  for (const w of b.words) {
    const left = had.get(w.text) ?? 0
    if (left > 0) {
      common++
      had.set(w.text, left - 1)
    }
  }
  const share = n === 0 ? 1 : (2 * common) / n
  // A row is told by its first cell.
  const named = a.tag === 'tr' && a.kids?.[0] && b.kids?.[0] && a.kids[0].words.length > 0 && sameWords(a.kids[0], b.kids[0])
  return named ? Math.max(share, 0.6) : share
}

/** Below this, two blocks are one taken out and one put in. */
const ALIKE = 0.35
/** A container is the same one however its parts changed. */
const WHOLE = new Set(['ul', 'ol', 'table', 'thead', 'tbody', 'blockquote', 'pre'])
const MAX_PAIRS = 90_000

/** Two lists of parts side by side, in order: a pair is one part on both sides, the rest are on one. */
function align(a: readonly Part[], b: readonly Part[]): [Part | undefined, Part | undefined][] {
  const n = a.length
  const m = b.length
  const exact = n * m > MAX_PAIRS
  const score = (x: Part, y: Part) => {
    if (exact) return x.tag === y.tag && sameWords(x, y) ? 1 : 0
    const s = alike(x, y)
    if (x.tag === y.tag && WHOLE.has(x.tag)) return Math.max(s, 0.2)
    return s >= ALIKE ? s : 0
  }
  const w = m + 1
  const t = new Float64Array((n + 1) * w)
  const s = new Float64Array(n * m)
  for (let i = n - 1; i >= 0; i--)
    for (let j = m - 1; j >= 0; j--) {
      const v = (s[i * m + j] = score(a[i]!, b[j]!))
      t[i * w + j] = Math.max(t[(i + 1) * w + j]!, t[i * w + j + 1]!, v > 0 ? v + t[(i + 1) * w + j + 1]! : 0)
    }
  const out: [Part | undefined, Part | undefined][] = []
  let i = 0
  let j = 0
  while (i < n || j < m) {
    const v = i < n && j < m ? s[i * m + j]! : 0
    if (v > 0 && t[i * w + j]! <= v + t[(i + 1) * w + j + 1]! + 1e-9) out.push([a[i++], b[j++]])
    else if (i < n && (j >= m || t[(i + 1) * w + j]! >= t[i * w + j + 1]!)) out.push([a[i++], undefined])
    else out.push([undefined, b[j++]])
  }
  return out
}

/** A part only one side has, whole. */
function only(p: Part, side: 'before' | 'after'): Block {
  if (p.kids) return { type: 'group', tag: p.tag, attrs: p.attrs, side, children: p.kids.map((k) => only(k, side)) }
  return { type: 'leaf', tag: p.tag, attrs: p.attrs, side, runs: runsOf(p.words.map((w) => ({ kind: side === 'before' ? 'del' : 'ins', w }))) }
}

/** A table's columns on both sides, the table before's and the table after's each in its order. */
type Columns = [number | undefined, number | undefined][]

/** Below this share of cells in common, two columns under other headings are not one renamed. */
const SAME_COLUMN = 0.5

/** A table's cells in a column, its heading left out. */
const columnCells = (t: Part, i: number) => (t.kids ?? []).slice(1).flatMap((b) => b.kids ?? []).map((row) => row.kids?.[i]?.words.map((w) => w.text).join(' ') ?? '')

/** Whether two columns hold mostly the same cells. */
function sameColumn(a: string[], b: string[]): boolean {
  const left = [...b]
  let common = 0
  for (const c of a) {
    const i = left.indexOf(c)
    if (i < 0) continue
    common++
    left.splice(i, 1)
  }
  return a.length + b.length === 0 || (2 * common) / (a.length + b.length) >= SAME_COLUMN
}

/**
 * The columns told by their headings. One that moved is taken out where it
 * was and put in where it is; one whose heading alone changed, in the same
 * place with mostly the same cells, is renamed; the rest are taken out or
 * put in. Undefined when nothing tells which column is which: some left
 * over on both sides, which may be one renamed, or a heading twice.
 */
function columns(a: Part, b: Part): Columns | undefined {
  const head = (t: Part) => t.kids?.[0]?.kids?.[0]?.kids ?? []
  const ha = head(a)
  const hb = head(b)
  const keys = (h: Part[]) => h.map((c) => c.words.map((w) => w.text).join(' '))
  const ka = keys(ha)
  const kb = keys(hb)
  const twice = (k: string[]) => new Set(k).size < k.length
  if (ka.join('\u0000') !== kb.join('\u0000') && (twice(ka) || twice(kb))) return undefined
  const out: Columns = []
  let lost = 0
  let found = 0
  let i = 0
  let j = 0
  let dels: number[] = []
  let adds: number[] = []
  const flush = () => {
    const gone = dels.filter((d) => !kb.includes(ka[d]!))
    const come = adds.filter((d) => !ka.includes(kb[d]!))
    const renamed = new Map<number, number>()
    let next = 0
    for (const d of gone) {
      const like = come.slice(next).filter((c) => sameColumn(columnCells(a, d), columnCells(b, c)))
      if (like.length !== 1) continue
      renamed.set(d, like[0]!)
      next = come.indexOf(like[0]!) + 1
    }
    lost += gone.length - renamed.size
    found += come.length - renamed.size
    let at = 0
    for (const d of dels) {
      const to = renamed.get(d)
      if (to === undefined) {
        out.push([d, undefined])
        continue
      }
      while (adds[at]! < to) out.push([undefined, adds[at++]])
      out.push([d, adds[at++]])
    }
    for (; at < adds.length; at++) out.push([undefined, adds[at]])
    dels = []
    adds = []
  }
  for (const op of wordOps(ka, kb)) {
    if (op.kind === 'del') dels.push(i++)
    else if (op.kind === 'ins') adds.push(j++)
    else {
      flush()
      out.push([i++, j++])
    }
  }
  flush()
  return lost && found ? undefined : out
}

function pair(a: Part, b: Part, cols?: Columns): Block {
  const at = { tag: b.tag, attrs: b.attrs, side: 'both' as const }
  if (a.tag === 'table') cols = columns(a, b)
  if (a.tag === 'tr' && cols && a.kids && b.kids) {
    const children = cols.flatMap(([x, y]): Block[] => {
      const ca = x === undefined ? undefined : a.kids![x]
      const cb = y === undefined ? undefined : b.kids![y]
      return ca && cb ? [pair(ca, cb)] : ca ? [only(ca, 'before')] : cb ? [only(cb, 'after')] : []
    })
    return { type: 'group', ...at, children }
  }
  if (a.kids || b.kids) {
    const loose = (p: Part): Part[] => p.kids ?? [{ tag: 'text', attrs: {}, words: p.words }]
    return { type: 'group', ...at, children: children(loose(a), loose(b), cols) }
  }
  if (!sameAttrs(a, b)) return { type: 'leaf', ...at, runs: runsOf([...a.words.map((w) => ({ kind: 'del' as const, w })), ...b.words.map((w) => ({ kind: 'ins' as const, w }))]) }
  return { type: 'leaf', ...at, runs: wordRuns(a.words, b.words) }
}

function children(a: readonly Part[], b: readonly Part[], cols?: Columns): Block[] {
  return align(a, b).flatMap(([x, y]) => {
    // Two tables whose columns cannot be told apart show whole, the one before and the one after.
    if (x && y) return (x.tag === 'table' && !columns(x, y)) || (x.kids && !sameAttrs(x, y)) ? [only(x, 'before'), only(y, 'after')] : [pair(x, y, cols)]
    return [x ? spread(only(x, 'before'), cols, 'before') : spread(only(y!, 'after'), cols, 'after')]
  })
}

/** A row only one side has, under both sides' columns: an empty cell where its side has no such column. */
function spread(row: Block, cols: Columns | undefined, side: 'before' | 'after'): Block {
  if (!cols || row.type !== 'group' || row.tag !== 'tr') return row
  const cells = cols.map(([x, y]) => {
    const at = side === 'before' ? x : y
    // A column the row's side has not: the cell is the other side's alone, empty.
    return (at === undefined ? undefined : row.children[at]) ?? ({ type: 'leaf', tag: 'td', attrs: {}, side: side === 'before' ? 'after' : 'before', runs: [] } satisfies Leaf)
  })
  return { ...row, children: cells }
}

/** A picture's attachment, as a text cites it (lib/attachments' ATTACHMENT_REF). */
const CITED = /\]\(attachment:(at_[0-9A-HJKMNP-TV-Z]{26})/g

function parts(text: string): Part[] {
  // Every picture the text cites is read as one, so its words show in place of its markdown.
  const refs: Refs = new Map([...text.matchAll(CITED)].map(([, id]) => [id!, { id: id!, ticket: '', state: 'ready' } satisfies AttachmentInfo]))
  const body = new DOMParser().parseFromString(renderMarkdown(text, refs), 'text/html').body
  return [...body.children].map(partOf)
}

/** What changed from one markdown text to another, as blocks to draw. */
export function docDiff(before: string, after: string): Block[] {
  return children(parts(before), parts(after))
}

/** Whether the blocks hold a table of more than three columns, too wide for half the page. */
export function hasWideTable(blocks: readonly Block[]): boolean {
  return blocks.some((b) => b.type === 'group' && (b.tag === 'tr' ? b.children.length > 3 : hasWideTable(b.children)))
}

/** How many changes a reader counts: each run of words, each block, row, item or line one side has, and each column once. */
export function diffCount(blocks: readonly Block[]): number {
  let n = 0
  const walk = (b: Block, head: boolean) => {
    if (b.side !== 'both') {
      if ((b.tag !== 'td' || head) && !(b.type === 'leaf' && b.runs.length === 0)) n++
      return
    }
    if (b.type === 'group') {
      for (const c of b.children) walk(c, b.tag === 'thead')
      return
    }
    let inRun = false
    for (const r of b.runs) {
      const changed = r.kind !== 'same'
      if (changed && !inRun) n++
      inRun = changed
    }
  }
  for (const b of blocks) walk(b, false)
  return n
}
