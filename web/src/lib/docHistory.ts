// A document's history in words (design-docs plan, section 6;
// docs/design/blend: doc-history.html, design-docs-phone.html; BAT-D49,
// BAT-D52): a version row as the list says it, the two versions chosen to
// compare, doc.history's diff by section and by word as parts to draw, and
// Restore's question. Pure, so the page and its tests share one reading.
import type { components } from '../api/schema'
import { plural } from './format'

type S = components['schemas']
export type DocVersionRow = S['DocVersionRow']
export type DocSectionChange = S['DocSectionChange']

/** A run of words: kept, taken out or put in. */
export interface WordPart {
  kind: 'same' | 'del' | 'ins'
  text: string
}

const MARK = /\[-([\s\S]*?)-\]|\{\+([\s\S]*?)\+\}/g

/** doc.history's words, which mark a change as [-taken out-]{+put in+}, as parts in order. */
export function markedParts(words: string | undefined): WordPart[] {
  const out: WordPart[] = []
  const push = (kind: WordPart['kind'], text: string) => {
    if (!text) return
    const last = out[out.length - 1]
    if (last && last.kind === kind) last.text += text
    else out.push({ kind, text })
  }
  const w = words ?? ''
  let at = 0
  for (const m of w.matchAll(MARK)) {
    push('same', w.slice(at, m.index))
    if (m[1] !== undefined) push('del', m[1])
    else push('ins', m[2] ?? '')
    at = m.index + m[0].length
  }
  push('same', w.slice(at))
  return out
}

/**
 * A section's parts without its heading line, which the card draws: the
 * diff starts at the section's heading ("## Finding an order later A guest
 * …"). A heading that changed stays, so the change shows.
 */
export function withoutHeading(parts: readonly WordPart[], heading: string): WordPart[] {
  const first = parts[0]
  if (!first || first.kind !== 'same') return [...parts]
  const m = /^#{1,6}[ \t]+/.exec(first.text)
  if (!m) return [...parts]
  const rest = first.text.slice(m[0].length)
  if (!rest.startsWith(heading)) return [...parts]
  const left = rest.slice(heading.length).replace(/^\s+/, '')
  return left ? [{ kind: 'same', text: left }, ...parts.slice(1)] : parts.slice(1)
}

/** A session id as the row shows it: its start and its last four ("s_…7RMA"); the whole id is the title. */
export function sessionWords(id: string): string {
  if (id.length <= 8) return id
  const cut = id.indexOf('_')
  return `${cut > 0 && cut < 4 ? id.slice(0, cut + 1) : ''}…${id.slice(-4)}`
}

/**
 * Who approved a version, in words (BAT-D52, R330, R338): a person's
 * approval names them; an agent's, which records its session, says it is
 * an agent's; an approval with a person's own edits says so.
 */
export function approvalWords(v: Pick<DocVersionRow, 'approved_by' | 'approver_session_id' | 'edited'>): string | undefined {
  if (!v.approved_by) return undefined
  if (v.edited) return `approved with edits by ${v.approved_by}`
  return v.approver_session_id ? `approved by ${v.approved_by}, an agent` : `approved by ${v.approved_by}`
}

/** What a version is, after who made it: a restore, an import, or nothing more. */
export function madeWords(v: Pick<DocVersionRow, 'restore_of' | 'import_commit'>): string | undefined {
  if (v.restore_of) return `restored version ${v.restore_of}`
  if (v.import_commit) return `imported from ${v.import_commit}`
  return undefined
}

/** A row's note: the note saved with it, else what a restore or import says. */
export function noteWords(v: Pick<DocVersionRow, 'note' | 'restore_of' | 'import_commit' | 'number'>): string {
  if (v.note) return v.note
  if (v.restore_of) return `Restores version ${v.restore_of}`
  if (v.import_commit) return 'Imported from a repository'
  return v.number === 1 ? 'The first version' : 'No note'
}

/** Choosing a row: at most two are chosen, and a third takes the place of the one chosen first. */
export function togglePick(picked: readonly number[], n: number): number[] {
  if (picked.includes(n)) return picked.filter((x) => x !== n)
  return [...picked, n].slice(-2)
}

/** The two versions chosen, older first; none until two are. */
export function pickPair(picked: readonly number[]): [number, number] | undefined {
  if (picked.length !== 2) return undefined
  const [a, b] = [...picked].sort((x, y) => x - y)
  return a === b ? undefined : [a!, b!]
}

/** A diff's sections counted as the compare line says it: "2 sections changed · 1 added". */
export function compareWords(diff: readonly Pick<DocSectionChange, 'change'>[], more = 0): string {
  if (diff.length === 0 && more === 0) return 'No section changed'
  const n = (c: DocSectionChange['change']) => diff.filter((d) => d.change === c).length
  const parts: string[] = []
  const changed = n('changed') + n('renamed')
  if (changed) parts.push(`${plural(changed, 'section')} changed`)
  for (const c of ['added', 'removed', 'moved'] as const) if (n(c)) parts.push(parts.length ? `${n(c)} ${c}` : `${plural(n(c), 'section')} ${c}`)
  if (more) parts.push(`${more} more`)
  return parts.join(' · ')
}

/** "1, 2 and 4". */
function andList(ns: readonly number[]): string {
  if (ns.length <= 1) return ns.join('')
  return `${ns.slice(0, -1).join(', ')} and ${ns[ns.length - 1]}`
}

/** The sections of the later version a diff leaves alone, by number: "Sections 1, 2 and 4 are unchanged." */
export function unchangedWords(outline: readonly { id: string }[], diff: readonly Pick<DocSectionChange, 'id'>[]): string | undefined {
  const touched = new Set(diff.map((d) => d.id))
  const same = outline.flatMap((o, i) => (touched.has(o.id) ? [] : [i + 1]))
  if (same.length === 0) return undefined
  return same.length === 1 ? `Section ${same[0]} is unchanged.` : `Sections ${andList(same)} are unchanged.`
}

/** A diff section's tone and word, as the design's badge draws it. */
export function changeBadge(c: DocSectionChange['change']): { tone: 'warning' | 'success' | 'danger' | 'neutral'; word: string } {
  switch (c) {
    case 'added':
      return { tone: 'success', word: 'added' }
    case 'removed':
      return { tone: 'danger', word: 'removed' }
    case 'moved':
      return { tone: 'neutral', word: 'moved' }
    case 'renamed':
      return { tone: 'warning', word: 'renamed' }
    default:
      return { tone: 'warning', word: 'changed' }
  }
}

/** Restore's question (doc-history.html): a new version with the old one's text; the versions between stay. */
export function restoreWords(of: number, current: number): { title: string; body: string; primary: string } {
  const next = current + 1
  const between = current - of
  const kept = between <= 0 ? 'Comments' : between === 1 ? `Version ${current} stays in the history, and comments` : `Versions ${of + 1} to ${current} stay in the history, and comments`
  return {
    title: `Restore version ${of}?`,
    body: `This saves version ${next} with version ${of}’s text and pictures. ${kept} stay on their sections.`,
    primary: `Restore as version ${next}`,
  }
}

/** History's path. */
export function historyHref(ws: string, key: string): string {
  return `/w/${ws}/docs/${key}/history`
}
