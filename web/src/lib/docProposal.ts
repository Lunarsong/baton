// A proposed edit to a document, compared in the browser (design-docs plan,
// section 6; doc-proposal.html; BAT-D48; R348, R354): doc.approval names the
// sections approving changes, without their words, and doc.history diffs
// stored versions only. A text is split at its headings as the server splits
// a version (ATX headings outside fenced code); a decided proposal's
// sections are matched to its version's by heading, in order; and a
// section's words are compared as doc.history's are: by
// whitespace, the common start and end kept, a longest common subsequence
// between, cut to removed-then-added past a bound. Blank lines are kept as
// paragraph breaks, so each side still reads as paragraphs.

import type { DocSectionChange, WordPart } from './docHistory'

/** A section of a text: its heading, level and body (the text under its heading line). */
export interface TextSection {
  heading: string
  level: number
  body: string
}

/** A section of the document as stored now: its id, heading and body. */
export interface CurrentSection {
  id: string
  heading: string
  body: string
}

const HEADING = /^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$/
const FENCE = /^ {0,3}(`{3,}|~{3,})/

/** The text's sections, one per ATX heading outside fenced code; text before the first heading starts none. */
export function splitSections(text: string): TextSection[] {
  const out: (TextSection & { lines: string[] })[] = []
  let fence = ''
  for (const raw of text.split('\n')) {
    const line = raw.replace(/\r$/, '')
    const f = FENCE.exec(line)
    if (fence) {
      if (f && f[1]![0] === fence[0] && f[1]!.length >= fence.length && line.trim() === f[1]) fence = ''
      out[out.length - 1]?.lines.push(line)
      continue
    }
    if (f) {
      fence = f[1]!
      out[out.length - 1]?.lines.push(line)
      continue
    }
    const h = HEADING.exec(line)
    if (h) {
      out.push({ heading: (h[2] ?? '').trim(), level: h[1]!.length, body: '', lines: [] })
      continue
    }
    out[out.length - 1]?.lines.push(line)
  }
  return out.map(({ heading, level, lines }) => ({ heading, level, body: lines.join('\n').replace(/^\n+/, '').replace(/\s+$/, '') }))
}

/** A paragraph break between words. */
const BREAK = '\n\n'

/** A body's words, with a break between paragraphs. */
export function tokens(body: string): string[] {
  const out: string[] = []
  for (const para of body.split(/\n[ \t]*\n/)) {
    const words = para.split(/\s+/).filter(Boolean)
    if (words.length === 0) continue
    if (out.length) out.push(BREAK)
    out.push(...words)
  }
  return out
}

/** One word kept, taken out or put in. */
export interface Op {
  kind: WordPart['kind']
  tok: string
}

/** The word diff's bound, as the server's (split.go's maxWordCells): past it, the middle is taken out and put in whole. */
export const MAX_WORD_CELLS = 1 << 22

/** The words of b against a: the common start and end kept, a longest common subsequence between. */
export function wordOps(a: readonly string[], b: readonly string[], maxCells = MAX_WORD_CELLS): Op[] {
  let pre = 0
  while (pre < a.length && pre < b.length && a[pre] === b[pre]) pre++
  let suf = 0
  while (suf < a.length - pre && suf < b.length - pre && a[a.length - 1 - suf] === b[b.length - 1 - suf]) suf++
  const ma = a.slice(pre, a.length - suf)
  const mb = b.slice(pre, b.length - suf)
  const out: Op[] = a.slice(0, pre).map((tok) => ({ kind: 'same', tok }))
  const n = ma.length
  const m = mb.length
  if (n > 0 && m > 0 && n * m <= maxCells) {
    const w = m + 1
    const t = new Uint32Array((n + 1) * w)
    for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) t[i * w + j] = ma[i] === mb[j] ? t[(i + 1) * w + j + 1]! + 1 : Math.max(t[(i + 1) * w + j]!, t[i * w + j + 1]!)
    let i = 0
    let j = 0
    const dels: Op[] = []
    const adds: Op[] = []
    const flush = () => {
      out.push(...dels.splice(0), ...adds.splice(0))
    }
    while (i < n && j < m) {
      if (ma[i] === mb[j]) {
        flush()
        out.push({ kind: 'same', tok: ma[i]! })
        i++
        j++
      } else if (t[(i + 1) * w + j]! >= t[i * w + j + 1]!) dels.push({ kind: 'del', tok: ma[i++]! })
      else adds.push({ kind: 'ins', tok: mb[j++]! })
    }
    for (; i < n; i++) dels.push({ kind: 'del', tok: ma[i]! })
    for (; j < m; j++) adds.push({ kind: 'ins', tok: mb[j]! })
    flush()
  } else {
    for (const tok of ma) out.push({ kind: 'del', tok })
    for (const tok of mb) out.push({ kind: 'ins', tok })
  }
  for (const tok of a.slice(a.length - suf)) out.push({ kind: 'same', tok })
  return out
}

/** A paragraph's runs of words. */
export type Para = WordPart[]

/**
 * The ops as paragraphs: the words of the kinds kept, each run in one part,
 * a space between runs as kept text, and a new paragraph at a break of the
 * kinds that break (the new text's breaks in the text, each side's own in
 * its column).
 */
export function paras(ops: readonly Op[], keep: readonly WordPart['kind'][], breakOn: readonly WordPart['kind'][]): Para[] {
  const out: Para[] = [[]]
  for (const op of ops) {
    if (!keep.includes(op.kind)) continue
    const p = out[out.length - 1]!
    if (op.tok === BREAK) {
      if (breakOn.includes(op.kind) && p.length) out.push([])
      continue
    }
    const last = p[p.length - 1]
    if (last && last.kind === op.kind) {
      last.text += ` ${op.tok}`
      continue
    }
    if (last && last.kind === 'same') last.text += ' '
    else if (last && op.kind === 'same') {
      p.push({ kind: 'same', text: ` ${op.tok}` })
      continue
    } else if (last) p.push({ kind: 'same', text: ' ' })
    p.push({ kind: op.kind, text: op.tok })
  }
  return out.filter((p) => p.length > 0)
}

/** The changes a section's ops make: each run of words taken out or put in, kept words between. */
export function changeCount(ops: readonly Op[]): number {
  let n = 0
  let inRun = false
  for (const op of ops) {
    const changed = op.kind !== 'same'
    if (changed && !inRun) n++
    inRun = changed
  }
  return n
}

/** "1 change", "2 changes". */
export function changesWords(n: number): string {
  return n === 1 ? '1 change' : `${n} changes`
}

/** "changes 2 sections, adds 1 and removes 1": what the proposal does to the document's sections. */
export function sectionsTouched(changes: readonly Pick<ProposedChange, 'change'>[]): string {
  const count = (...of: DocSectionChange['change'][]) => changes.filter((c) => of.includes(c.change)).length
  const acts: [string, number][] = [
    ['changes', count('changed', 'renamed')],
    ['adds', count('added')],
    ['moves', count('moved')],
    ['removes', count('removed')],
  ]
  const said = acts.filter(([, n]) => n > 0).map(([act, n], i) => `${act} ${n}${i > 0 ? '' : n === 1 ? ' section' : ' sections'}`)
  return said.length ? andNumbers(said) : 'changes no section'
}

/** A section the proposal changes, as the review draws it. */
export interface ProposedChange {
  /** The current section's id; a section the proposal adds has its own. */
  id: string
  /** Its number in the proposed document; none for a section it removes. */
  n?: number
  heading: string
  change: DocSectionChange['change']
  /** In the text: one column, the words taken out struck and those put in underlined. */
  inline: Para[]
  /** Side by side: the current version's words, with those taken out struck. */
  before: Para[]
  /** Side by side: the proposal's words, with those put in underlined. */
  after: Para[]
  count: number
  /** The markdown on each side, for the page to draw formatted (lib/docDiff). */
  texts: { before: string; after: string }
}

export interface ProposedDiff {
  changes: ProposedChange[]
  /** The proposed document's sections in order, with ids (a section it adds has its own), for "Sections 1, 2 and 4 are unchanged". */
  outline: { id: string }[]
}

function changeOf(id: string, n: number | undefined, heading: string, a: string, b: string, change: DocSectionChange['change']): ProposedChange {
  const ops = wordOps(tokens(a), tokens(b))
  return {
    id,
    n,
    heading,
    change,
    inline: paras(ops, ['same', 'del', 'ins'], ['same', 'ins']),
    before: paras(ops, ['same', 'del'], ['same', 'del']),
    after: paras(ops, ['same', 'ins'], ['same', 'ins']),
    count: changeCount(ops),
    texts: { before: a, after: b },
  }
}

/** Indexes of a longest increasing run kept in order: the sections that did not move. */
function stayed(order: readonly number[]): Set<number> {
  const n = order.length
  const len = new Array<number>(n).fill(1)
  const prev = new Array<number>(n).fill(-1)
  for (let i = 0; i < n; i++)
    for (let j = 0; j < i; j++)
      if (order[j]! < order[i]! && len[j]! + 1 > len[i]!) {
        len[i] = len[j]! + 1
        prev[i] = j
      }
  let at = -1
  for (let i = 0; i < n; i++) if (at < 0 || len[i]! > len[at]!) at = i
  const out = new Set<number>()
  for (; at >= 0; at = prev[at]!) out.add(order[at]!)
  return out
}

/**
 * The proposed text against the current sections: each section added,
 * removed, renamed (its heading changed), changed (its words) or moved, in
 * the proposal's order, then those it removes; sections it leaves alone are
 * left out. A section is matched by its heading, in order; one whose
 * heading changed shows as removed and added.
 */
export function proposedDiff(current: readonly CurrentSection[], proposedText: string | readonly Pick<TextSection, 'heading' | 'body'>[]): ProposedDiff {
  const proposed = typeof proposedText === 'string' ? splitSections(proposedText) : proposedText
  const used = new Set<number>()
  const match = proposed.map((s) => {
    const i = current.findIndex((c, k) => !used.has(k) && c.heading === s.heading)
    if (i >= 0) used.add(i)
    return i
  })
  const keep = stayed(match.filter((i) => i >= 0))
  const changes: ProposedChange[] = []
  const outline: { id: string }[] = []
  proposed.forEach((s, k) => {
    const i = match[k]!
    const id = i >= 0 ? current[i]!.id : `new-${k + 1}`
    outline.push({ id })
    if (i < 0) {
      changes.push(changeOf(id, k + 1, s.heading, '', s.body, 'added'))
      return
    }
    const c = current[i]!
    const same = tokens(c.body).join(' ') === tokens(s.body).join(' ')
    if (!same) changes.push(changeOf(id, k + 1, s.heading, c.body, s.body, 'changed'))
    else if (!keep.has(i)) changes.push(changeOf(id, k + 1, s.heading, c.body, s.body, 'moved'))
  })
  current.forEach((c, i) => {
    if (!used.has(i)) changes.push(changeOf(c.id, undefined, c.heading, c.body, '', 'removed'))
  })
  return { changes, outline }
}

/** How a proposed edit shows: side by side, or in the text. */
export type EditView = 'sbs' | 'inline'

/** Side by side from 700 pixels and in the text below, unless the person chose (BAT-D48): the choice holds at any width. */
export function editView(chosen: EditView | undefined, width: number): EditView {
  return chosen ?? (width >= 700 ? 'sbs' : 'inline')
}

const VIEW_KEY = 'baton.docs.editView'

/** The person's choice, kept in this browser; none when storage is off or holds something else. */
export function storedEditView(store: Pick<Storage, 'getItem'> | undefined = globalThis.localStorage): EditView | undefined {
  try {
    const v = store?.getItem(VIEW_KEY)
    return v === 'sbs' || v === 'inline' ? v : undefined
  } catch {
    return undefined
  }
}

/** Keeps the person's choice in this browser, if storage allows. */
export function keepEditView(v: EditView, store: Pick<Storage, 'setItem'> | undefined = globalThis.localStorage): void {
  try {
    store?.setItem(VIEW_KEY, v)
  } catch {
    // Storage off: the choice lasts this page.
  }
}

const KEY = /\b[A-Z][A-Z0-9]{1,9}-D?[1-9][0-9]{0,17}\b/g

/** The ticket and decision keys the proposal's sections name that the current document does not, each with the first section that names it. */
export function namesAdded(current: readonly CurrentSection[], proposedText: string | readonly Pick<TextSection, 'heading' | 'body'>[]): { name: string; n: number }[] {
  const had = new Set(current.flatMap((c) => [...`${c.heading}\n${c.body}`.matchAll(KEY)].map((m) => m[0])))
  const out: { name: string; n: number }[] = []
  ;(typeof proposedText === 'string' ? splitSections(proposedText) : proposedText).forEach((s, k) => {
    for (const m of `${s.heading}\n${s.body}`.matchAll(KEY)) {
      if (!had.has(m[0]) && !out.some((o) => o.name === m[0])) out.push({ name: m[0], n: k + 1 })
    }
  })
  return out
}

/** A section approving changes, as doc.approval names it: its id, its heading where it ends up, and how it changes. */
export interface ApprovalChange {
  id: string
  heading: string
  change: DocSectionChange['change']
}

/**
 * What approving saves against the version it applies onto, section by
 * section as the server names the changes (doc.approval's sections, R354), so
 * the page and the server agree on a section renamed or moved; the words are
 * compared here, since the read carries none. The saved text is split at its
 * headings and walked in order: a section the server leaves out is the next
 * unchanged one of the version, the rest are its changes in the text's
 * order, then the sections it removes. A renamed section's heading is
 * compared with its words.
 */
export function approvalDiff(version: readonly CurrentSection[], savedText: string, changes: readonly ApprovalChange[]): ProposedDiff {
  const saved = splitSections(savedText)
  const touched = new Set(changes.map((c) => c.id))
  const left = version.filter((c) => !touched.has(c.id))
  const placed = changes.filter((c) => c.change !== 'removed')
  const byId = new Map(version.map((c) => [c.id, c]))
  const words = (x: Pick<TextSection, 'heading' | 'body'>, renamed: boolean) => (renamed ? `${x.heading}\n\n${x.body}` : x.body)
  const out: ProposedChange[] = []
  const outline: { id: string }[] = []
  let u = 0
  let k = 0
  saved.forEach((s, i) => {
    const same = left[u] && left[u]!.heading === s.heading && tokens(left[u]!.body).join(' ') === tokens(s.body).join(' ')
    const c = placed[k]
    if (same || !c) {
      outline.push({ id: left[u]?.id ?? `saved-${i + 1}` })
      u++
      return
    }
    k++
    const was = byId.get(c.id)
    const renamed = c.change === 'renamed'
    out.push(changeOf(c.id, i + 1, s.heading, was ? words(was, renamed) : '', words(s, renamed), c.change))
    outline.push({ id: c.id })
  })
  for (const c of changes) {
    if (c.change !== 'removed') continue
    out.push(changeOf(c.id, undefined, c.heading, byId.get(c.id)?.body ?? '', '', 'removed'))
  }
  return { changes: out, outline }
}

/** A version saved since the proposal's, as doc.approval's since names it. */
export interface SavedSince {
  version: number
  saved_by: string
  approved_by?: string
  sections: readonly string[] | null
}

/** "lead saved version 8", or for a version an approval saved, "plan-1’s edit, approved by lead, saved version 7" (R357). */
function whoSaved(by: string, approver: string | undefined, versions: readonly number[]): string {
  const vs = `${versions.length === 1 ? 'version' : 'versions'} ${andNumbers(versions)}`
  return approver ? `${by}’s ${versions.length === 1 ? 'edit' : 'edits'}, approved by ${approver}, saved ${vs}` : `${by} saved ${vs}`
}

/**
 * The design's line for the versions saved since the proposal's
 * (doc-proposal.html: "pat saved version 7, which changes section 2 only"):
 * each saver, and for an approved edit its approver, with their versions
 * oldest first, then the sections those versions change, numbered by
 * `number` (a section no longer in the document by its number before).
 * `more` counts the older versions the read left out.
 */
export function sinceWords(since: readonly SavedSince[], number: (id: string) => number | undefined, only: boolean, more = 0): string {
  const groups: { by: string; approver?: string; ns: number[] }[] = []
  for (const v of [...since].sort((a, b) => a.version - b.version)) {
    const g = groups.find((x) => x.by === v.saved_by && x.approver === v.approved_by)
    if (g) g.ns.push(v.version)
    else groups.push({ by: v.saved_by, approver: v.approved_by, ns: [v.version] })
  }
  const earlier = more > 0 ? `, after ${more} earlier ${more === 1 ? 'version' : 'versions'}` : ''
  const saved = `${andNumbers(groups.map((g) => whoSaved(g.by, g.approver, g.ns)))}${earlier}`
  const ns = [...new Set(since.flatMap((v) => (v.sections ?? []).map(number)).filter((n): n is number => n !== undefined))].sort((a, b) => a - b)
  if (ns.length === 0) return saved
  return `${saved}, which ${since.length + more === 1 ? 'changes' : 'change'} ${ns.length === 1 ? 'section' : 'sections'} ${andNumbers(ns)}${only ? ' only' : ''}`
}

/** A section that blocks approving, as doc.approval's blocked names it: the latest version since that changed it, and who saved that. */
export interface Blocked {
  id: string
  heading: string
  version?: number
  saved_by?: string
  approved_by?: string
}

/**
 * Who changed the sections that block approving (doc-proposal.html: "lead
 * saved version 8, which rewrites the sentence plan-1 changes"): each
 * version with its saver and approver and the sections it changed; a
 * section no one version changed, as a move two saves made together, is
 * named as changed by the saves since.
 */
export function blockedWords(blocked: readonly Blocked[], number: (id: string) => number | undefined): string {
  const sections = (bs: readonly Blocked[]) => {
    const ns = bs.map((b) => number(b.id) ?? `“${b.heading}”`)
    return `${ns.length === 1 ? 'section' : 'sections'} ${andNumbers(ns)}`
  }
  const groups: Blocked[][] = []
  for (const b of blocked) {
    const g = groups.find((x) => x[0]!.version === b.version && x[0]!.saved_by === b.saved_by && x[0]!.approved_by === b.approved_by)
    if (g) g.push(b)
    else groups.push([b])
  }
  return groups
    .map((g) => {
      const v = g[0]!
      return v.version === undefined ? `the saves since changed ${sections(g)}` : `${whoSaved(v.saved_by ?? 'someone', v.approved_by, [v.version])}, which changes ${sections(g)}`
    })
    .join('; ')
}

/** "3 and 5", "1, 2 and 4". */
export function andNumbers(ns: readonly (number | string)[]): string {
  if (ns.length <= 1) return ns.join('')
  return `${ns.slice(0, -1).join(', ')} and ${ns[ns.length - 1]}`
}

/** A proposal as its link needs it: one read whole, or a row of it. */
interface Linked {
  key: string
  operation?: string
  state?: string
  doc?: string
  params?: Record<string, string> | null
}

/**
 * A proposal's page: a document's edit its review on the document's page, a
 * focus change that waits its page in Projects, any other /p/KEY. A decided
 * focus change stays at /p/KEY: the Projects page sets a change against the
 * focus as it is now, which is no longer what it was proposed against.
 */
export function proposalLink(p: Linked): string {
  const ws = p.key.replace(/-P\d+$/, '')
  const doc = p.doc || editedDoc(p)
  if (doc) return proposalHref(ws, doc, p.key)
  if (p.operation === 'focus.change' && (p.state ?? 'pending') === 'pending') return `/w/${ws}/arcs/focus?proposal=${encodeURIComponent(p.key)}`
  return `/p/${p.key}`
}

/** The document a proposal edits, by key; none for any other operation. */
export function editedDoc(p: { operation?: string; params?: Record<string, string> | null }): string | undefined {
  return p.operation === 'doc.save' ? p.params?.doc : undefined
}

/** The proposal's own path on the document's page. */
export function proposalHref(ws: string, key: string, proposal: string): string {
  return `/w/${ws}/docs/${key}?proposal=${encodeURIComponent(proposal)}`
}
