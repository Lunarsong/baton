// Design documents in words (design-docs plan, section 6; docs/design/blend:
// docs.html, doc.html): a row of the Docs list as the page says it, the
// filters as doc.list takes them, every page of doc.list, where a document
// opens, and who may write. Pure, so the pages and their tests share one
// reading.
import type { components } from '../api/schema'
import { stateWords } from './arcPage'
import { ago, plural } from './format'

type S = components['schemas']
export type DocRow = S['DocRow']
export type DocRead = S['DocReadOut']
export type DocComment = S['DocComment']
export type DocName = S['DocName']
export type DocNeedsUpdating = S['DocNeedsUpdating']
export type DocChange = S['DocChange']
export type DocThread = S['DocThread']
type DocLinked = S['DocLinked']
type LinkRow = S['LinkRow']

const DAY = 24 * 60 * 60 * 1000

/** A row's open comment threads: "3 open", or "0" (docs.html). */
export function commentWords(n: number | undefined): string {
  return n && n > 0 ? `${n} open` : '0'
}

/**
 * A design document under the arc page's Design row (R360, arc-shaping.html):
 * who wrote it and its open comments when it has any. doc.list gives no
 * section count, so the design's "5 sections" is left out.
 */
export function designDocWords(d: Pick<DocRow, 'author' | 'open_comments'>): string {
  const n = d.open_comments ?? 0
  return `a design document in Baton, by ${d.author}${n > 0 ? ` · ${n === 1 ? '1 comment' : `${n} comments`}` : ''}`
}

/** The sections that need updating, in words beside the mark; nothing when none do. */
export function updateWords(n: number | undefined): string | undefined {
  if (!n || n <= 0) return undefined
  return n === 1 ? '1 section needs updating' : `${n} sections need updating`
}

/** The arc a document is about: the first, and how many more; "No arc" when it names none. */
export function arcWords(arcs: readonly string[] | null | undefined): string {
  if (!arcs || arcs.length === 0) return 'No project'
  return arcs.length === 1 ? arcs[0] : `${arcs[0]} +${arcs.length - 1}`
}

/** When it last changed, as the list says it: "10 min ago", "1 h ago", "yesterday", "2 days ago", then the date. */
export function changedWords(at: number, now: number): string {
  const d = Math.max(0, now - at)
  if (d < DAY || d >= 30 * DAY) return ago(at, now)
  const days = Math.floor(d / DAY)
  return days === 1 ? 'yesterday' : `${plural(days, 'day')} ago`
}

/** The Docs list's search and filters. */
export interface DocFilter {
  q: string
  arc?: string
  author?: string
  needs: boolean
}

export const noFilter: DocFilter = { q: '', needs: false }

/** doc.list's query for a filter: only what is on, the search trimmed. */
export function docListQuery(f: DocFilter): { q?: string; arc?: string; author?: string; needs?: 'updating' } {
  const out: { q?: string; arc?: string; author?: string; needs?: 'updating' } = {}
  const q = f.q.trim()
  if (q) out.q = q
  if (f.arc) out.arc = f.arc
  if (f.author) out.author = f.author
  if (f.needs) out.needs = 'updating'
  return out
}

/** How many filters are on, the search apart. */
export function filterCount(f: DocFilter): number {
  return (f.arc ? 1 : 0) + (f.author ? 1 : 0) + (f.needs ? 1 : 0)
}

/** The arcs or authors the rows name, each once, sorted: the Arc and Author filters' choices. */
export function choices(rows: readonly DocRow[], what: 'arc' | 'author'): string[] {
  const seen = new Set<string>()
  for (const r of rows) {
    if (what === 'author') seen.add(r.author)
    else for (const a of r.arcs ?? []) seen.add(a)
  }
  return [...seen].sort((a, b) => a.localeCompare(b, 'en', { numeric: true }))
}

/** How many pages of doc.list the list reads at most (16 KB each). */
export const DOC_PAGES = 20

/** Every page of doc.list, following next, up to max pages; more says the list stopped short. */
export async function docPages(page: (cursor?: string) => Promise<{ docs?: DocRow[] | null; next?: string }>, max = DOC_PAGES): Promise<{ docs: DocRow[]; more: boolean }> {
  const first = await page()
  const docs = [...(first.docs ?? [])]
  let cursor = first.next
  let n = 1
  for (; cursor && n < max; n++) {
    const next = await page(cursor)
    docs.push(...(next.docs ?? []))
    if (!next.next || next.next === cursor) {
      cursor = undefined
      break
    }
    cursor = next.next
  }
  return { docs, more: !!cursor && n >= max }
}

/** The Docs list's path. */
export function docsPath(ws: string): string {
  return `/w/${ws}/docs`
}

/** A document's page: at its top, at a section (#h3), or at a comment (#comment-<id>, R329). */
export function docHref(ws: string, key: string, at?: { section?: string; comment?: string }): string {
  const base = `${docsPath(ws)}/${key}`
  if (at?.comment) return `${base}#comment-${at.comment}`
  if (at?.section) return `${base}#${at.section}`
  return base
}

/** Who writes a document: a member or an admin. A viewer reads (design-docs plan, section 4). */
export function mayWriteDocs(access: string | undefined): boolean {
  return access === 'admin' || access === 'member'
}

export type DocOutline = S['DocOutline']

/** A section as the page shows it: its outline row, its text under its heading, its open comments, and the names its text makes. */
export interface DocSection {
  n: number
  outline: DocOutline
  body: string
  /** Its markdown as doc.read gives it, from its heading line: what an edit puts back into the whole text. */
  text: string
  comments: DocComment[]
  names: DocName[]
  /** When it needs an update: what changed, whom Baton asked, and the agent's edit waiting (doc.read's needs_updating). */
  needs?: DocNeedsUpdating
}

/**
 * The names a section's text shows as chips with their state (doc.html's
 * .ref): its tickets and arcs, the kinds doc.read gives a state. A decision
 * key stays the button that opens its answer in place (lib/decisionKeys);
 * operations, workflow states and files stay as they are written.
 */
export function chipNames(names: readonly DocName[]): DocName[] {
  return names.filter((n) => n.kind === 'ticket' || n.kind === 'arc')
}

/** One row of Linked here: what links to the document, and how. */
export interface LinkedRow {
  key: string
  /** An arc's title, read beside its key (doc.html: "PA-40 Guest checkout"). */
  title?: string
  why: string
  /** A ticket's or arc's page (/t/), or a decision's (/d/). */
  to: string
}

const LINK_WHY: Record<string, [string, string]> = {
  'relates-to': ['Links to this document', 'Links to this document'],
  duplicates: ['Duplicated by this document', 'Duplicates this document'],
  supersedes: ['Superseded by this document', 'Supersedes this document'],
}

/**
 * Linked here (doc.html): the arcs the document is about, whose Design row
 * names it, then the decisions whose Links name it (doc.read's
 * linked), then the tickets linked to its ticket (link.list), each once.
 * A link's reverse reads it from the other end: that ticket duplicates or
 * supersedes this document. An arc reads with its title; a decision's row
 * names the section its look points to by number (R351), else the document.
 */
export function linkedHere(arcs: readonly string[], links: readonly LinkRow[], decisions: readonly DocLinked[] = [], at: { sections?: ReadonlyMap<string, number>; titles?: Readonly<Record<string, string>> } = {}): LinkedRow[] {
  const t = (key: string) => `/t/${encodeURIComponent(key)}`
  const out: LinkedRow[] = arcs.map((key) => ({ key, ...(at.titles?.[key] ? { title: at.titles[key] } : {}), why: 'The project’s Design row', to: t(key) }))
  const seen = new Set(arcs)
  for (const d of decisions) {
    if (seen.has(d.key)) continue
    seen.add(d.key)
    const n = d.section ? at.sections?.get(d.section) : undefined
    out.push({ key: d.key, why: n ? `Links: section ${n}` : 'Links: this document', to: `/d/${encodeURIComponent(d.key)}` })
  }
  for (const l of links) {
    const why = LINK_WHY[l.kind]
    if (!l.ticket || l.removed || !why || seen.has(l.ticket)) continue
    seen.add(l.ticket)
    out.push({ key: l.ticket, why: why[l.reverse ? 1 : 0], to: t(l.ticket) })
  }
  return out
}

/** A document whole: the head and outline, then every section (doc.read takes one section at a time). */
export interface DocWhole {
  head: DocRead
  sections: DocSection[]
}

/** A section's text without its heading line: the page draws the heading itself. */
export function sectionBody(text: string | undefined): string {
  const t = text ?? ''
  return /^#{1,6}[ \t]/.test(t) ? t.replace(/^[^\n]*\n?/, '').replace(/^\n+/, '') : t
}

/**
 * Reads the head and outline, then each section, in order (doc.read without
 * and with section), each at the head's version, so a save between the
 * reads never mixes two versions in one whole.
 */
export async function readWhole(read: (section?: string, version?: number) => Promise<DocRead>): Promise<DocWhole> {
  const head = await read()
  const outline = head.outline ?? []
  const parts = await Promise.all(outline.map((o) => read(o.id, head.version)))
  return {
    head,
    sections: outline.map((o, i) => ({ n: i + 1, outline: parts[i]!.section ?? o, body: sectionBody(parts[i]!.text), text: parts[i]!.text ?? '', comments:parts[i]!.comments ?? [], names: parts[i]!.names ?? [], needs: parts[i]!.needs_updating })),
  }
}

/** A thread: its first comment and the replies to it, oldest first. */
export interface Thread {
  root: DocComment
  replies: DocComment[]
}

/**
 * A section's comments as threads, in the order they started. doc.read lists
 * every comment not itself resolved, oldest first, so a reply whose thread
 * is not here answers a resolved thread: it is left out with its thread.
 */
export function threads(comments: readonly DocComment[]): Thread[] {
  const out: Thread[] = []
  const byId = new Map<string, Thread>()
  for (const c of [...comments].sort((a, b) => a.at - b.at)) {
    const to = c.reply_to ? byId.get(c.reply_to) : undefined
    if (to) {
      to.replies.push(c)
      byId.set(c.id, to)
      continue
    }
    if (c.reply_to) continue
    const t: Thread = { root: c, replies: [] }
    out.push(t)
    byId.set(c.id, t)
  }
  return out
}

export type CommentLayout = 'beside' | 'under'

/** Where comments sit: the person's choice on a wide screen, beside by default; always under below 1,100 pixels (BAT-D47). */
export function commentPlace(chosen: CommentLayout | undefined, width: number): CommentLayout {
  return width < 1100 ? 'under' : (chosen ?? 'beside')
}

/** The comment a page's #comment-<id> names, if any (R329). */
export function commentFromHash(hash: string): string | undefined {
  const m = /^#comment-(.+)$/.exec(hash)
  return m ? decodeURIComponent(m[1]!) : undefined
}

/** The folded row's words: "1 comment", "3 comments". */
export function threadWords(n: number): string {
  return n === 1 ? '1 comment' : `${n.toLocaleString('en')} comments`
}

/** The meta line's version (doc.html): "Version 6, saved by lead 2 h ago", the version read's saver, not its creator. */
export function savedWords(head: Pick<DocRead, 'version' | 'saved_by' | 'saved_at'>, now: number): string {
  return `Version ${head.version}, saved by ${head.saved_by} ${changedWords(head.saved_at, now)}`
}

/** The meta line on a phone, one line (design-docs-phone.html): "plan-1 · version 7 · 10 min ago", the version read's saver. */
export function savedLine(head: Pick<DocRead, 'version' | 'saved_by' | 'saved_at'>, now: number): string {
  return `${head.saved_by} · version ${head.version} · ${changedWords(head.saved_at, now)}`
}

type Change = DocChange['change']
// A change as a chip says it (doc.html's .ref.changed: "answered again"),
// and as the Needs updating mark's sentence does ("which was answered again").
const CHANGE: Record<Change, [string, string]> = {
  done: ['done', 'is done'],
  closed: ['closed', 'was closed'],
  reopened: ['reopened', 'was reopened'],
  sent_back: ['sent back', 'was sent back'],
  plan_approved: ['plan approved', 'had its plan approved'],
  answered: ['answered', 'was answered'],
  answered_again: ['answered again', 'was answered again'],
  withdrawn: ['withdrawn', 'was withdrawn'],
  superseded: ['superseded', 'was superseded'],
  gone: ['gone', 'is gone'],
  changed: ['changed', 'changed'],
}

/** What changed, said of who changed it (doc.html: "PA-D7, which lead answered again"); a change no one made (gone) has none. */
const DONE_BY: Partial<Record<Change, (by: string) => string>> = {
  done: (by) => `which ${by} marked done`,
  closed: (by) => `which ${by} closed`,
  reopened: (by) => `which ${by} reopened`,
  sent_back: (by) => `which ${by} sent back`,
  plan_approved: (by) => `whose plan ${by} approved`,
  answered: (by) => `which ${by} answered`,
  answered_again: (by) => `which ${by} answered again`,
  withdrawn: (by) => `which ${by} withdrew`,
  superseded: (by) => `which ${by} superseded`,
}

/**
 * One change as the mark says it after its name (doc.html): who made it
 * and when, the answer given and the one it replaced; without who, the
 * change alone ("which is gone").
 */
function changeClause(c: DocChange, now: number): string {
  const said = c.by && c.at !== undefined ? DONE_BY[c.change]?.(c.by) : undefined
  if (!said) return `, which ${CHANGE[c.change]?.[1] ?? 'changed'}`
  return `, ${said} ${changedWords(c.at!, now)}${c.answer ? `: ${c.answer}` : ''}${c.replaced ? `, where the answer was ${c.replaced}` : ''}`
}

/**
 * What changed after the read Mark as still right sent (R356): the changes
 * past its through, which keep the section marked. Empty when none did.
 */
export function sinceRead(nu: DocNeedsUpdating, through: number): string {
  const later = (nu.changed ?? []).filter((c) => (c.seq ?? 0) > through)
  if (later.length === 0) return ''
  const said = later.map((c) => `${changeLine(c)}${c.by ? ` by ${c.by}` : ''}`)
  const list = said.length === 1 ? said[0] : `${said.slice(0, -1).join(', ')} and ${said[said.length - 1]}`
  return `Since you read it, ${list}, so this section still needs updating.`
}

/** What changed, as a chip says it. */
export function changeWord(c: Change): string {
  return CHANGE[c]?.[0] ?? 'changed'
}

/** What changed, as a line says it: "PA-D7 was answered again". */
export function changeLine(c: DocChange): string {
  return `${c.name} ${CHANGE[c.change]?.[1] ?? 'changed'}`
}

/** Each name a section's Needs updating says changed, with its word: the chips' and About's changed edge. The first section to say it wins. */
export function changedByName(sections: readonly Pick<DocSection, 'needs'>[]): Map<string, string> {
  const out = new Map<string, string>()
  for (const x of sections) for (const c of x.needs?.changed ?? []) if (!out.has(c.name)) out.set(c.name, changeWord(c.change))
  return out
}

/** One key of About (doc.html:86): an arc with its title and state, a ticket or decision with its state, or what changed with the changed edge. */
export interface AboutRow {
  key: string
  kind: 'arc' | 'ticket' | 'decision'
  /** An arc's title, read before its state ("Guest checkout · Building"); a phone leaves it out (design-docs-phone.html). */
  title?: string
  st?: string
  changed: boolean
}

/**
 * About on a phone (design-docs-phone.html: "PA-40 Building", "PA-D7
 * answered", "+3"): two names, every changed one first and then the arcs,
 * the decisions and the tickets, in About's order, and the count of the
 * rest for +N. At most two names, changed ones too (R362).
 */
export function aboutFold(rows: readonly AboutRow[], keep = 2): { shown: AboutRow[]; more: number } {
  if (rows.length <= keep) return { shown: [...rows], more: 0 }
  const rank = (r: AboutRow) => (r.changed ? 0 : r.kind === 'arc' ? 1 : r.kind === 'decision' ? 2 : 3)
  const picked = new Set([...rows].sort((a, b) => rank(a) - rank(b)).slice(0, keep))
  const shown = rows.filter((r) => picked.has(r))
  return { shown, more: rows.length - shown.length }
}

/**
 * A state as About and the chips say it (R355): a ticket's by its workflow
 * label (R31's stateLabel, passed as label), an arc's in the arc page's
 * words, each a bare key made words; a decision's as the server says it.
 */
export function stateSaid(kind: string, state: string, label: (key: string) => string): string {
  if (kind === 'ticket') return stateWords(label(state))
  return kind === 'arc' ? stateWords(state) : state
}

export function aboutRows(head: Pick<DocRead, 'arcs' | 'tickets' | 'decisions' | 'states' | 'titles'>, changed: ReadonlyMap<string, string>, say: (kind: string, state: string) => string = (_k, st) => st): AboutRow[] {
  const row = (key: string, kind: AboutRow['kind']): AboutRow => {
    const c = changed.get(key)
    const was = head.states?.[key]
    const title = kind === 'arc' ? head.titles?.[key] || undefined : undefined
    return { key, kind, ...(title ? { title } : {}), st: c ?? (was ? say(kind, was) : undefined), changed: c !== undefined }
  }
  return [...(head.arcs ?? []).map((k) => row(k, 'arc')), ...(head.tickets ?? []).map((k) => row(k, 'ticket')), ...(head.decisions ?? []).map((k) => row(k, 'decision'))]
}

/** A part of the Needs updating sentence: words, or a name that changed. */
export type StalePart = { text: string } | { name: string; kind: DocChange['kind'] }

/**
 * The Needs updating mark's sentence (doc.html): what this section names
 * that changed, then whom Baton asked and the agent's edit that waits, or
 * that the document has no agent to ask. The proposal is a part of its own
 * so the page links it to the proposed edit. Its state, read from
 * proposal.get, says once it was decided, by whom and when (R355); decided
 * says the edit waits for no review.
 */
export function staleSentence(nu: DocNeedsUpdating, agent: string | undefined, now = Date.now(), edit?: EditState): { names: StalePart[]; asked: string; proposal?: string; after: string; decided: boolean } {
  const r = staleWords(nu, agent, now)
  if (!r.proposal || !edit || edit.state === 'pending') return { ...r, decided: false }
  if (edit.state === 'expired') return { ...r, after: ' expired before anyone reviewed it.', decided: true }
  return { ...r, after: ` was ${edit.state}${edit.by ? ` by ${edit.by}` : ''}${edit.at !== undefined ? ` ${changedWords(edit.at, now)}` : ''}.`, decided: true }
}

/** A waiting edit's state as proposal.get gives it: pending, or who decided it and when. */
export interface EditState {
  state: 'pending' | 'approved' | 'denied' | 'withdrawn' | 'expired'
  by?: string
  at?: number
}

/** The Resolved tab's label: no number when the read failed, and a plus when the read stopped short (threadPages' more). */
export function resolvedLabel(n: number, failed: boolean, more: boolean): string {
  if (failed) return 'Resolved'
  return `Resolved ${n.toLocaleString('en')}${more ? '+' : ''}`
}

function staleWords(nu: DocNeedsUpdating, agent: string | undefined, now: number): { names: StalePart[]; asked: string; proposal?: string; after: string } {
  const changed = nu.changed ?? []
  const names: StalePart[] = []
  if (changed.length > 0) {
    names.push({ text: 'This section names ' })
    changed.forEach((c, i) => {
      if (i > 0) names.push({ text: i === changed.length - 1 ? ', and ' : ', ' })
      names.push({ name: c.name, kind: c.kind })
      names.push({ text: changeClause(c, now) })
    })
    names.push({ text: '.' })
    if (nu.changed_more) names.push({ text: ` ${plural(nu.changed_more, 'more name')} changed too.` })
  } else {
    names.push({ text: 'Something this section names has changed since the section was last saved.' })
  }
  const who = nu.asked ?? agent
  if (nu.asked) return nu.proposal ? { names, asked: ` Baton asked ${nu.asked}, the document’s agent, and its edit `, proposal: nu.proposal, after: ' waits for review.' } : { names, asked: ` Baton asked ${nu.asked}, the document’s agent.`, after: '' }
  if (nu.proposal) return { names, asked: ` ${who ? `${who}’s` : 'An'} edit `, proposal: nu.proposal, after: ' waits for review.' }
  return { names, asked: agent ? '' : ' This document has no agent to ask.', after: '' }
}

/** A proposed edit of a document (B2b's page): /w/:ws/docs/:key?proposal=KEY. */
export function proposalHref(ws: string, key: string, proposal: string): string {
  return `${docsPath(ws)}/${key}?proposal=${encodeURIComponent(proposal)}`
}

/** A thread doc.comments gives, as the page's threads are: its first comment and its replies. */
export function asThread(t: DocThread): Thread {
  const { replies, replies_more: _more, section: _section, ...root } = t
  return { root, replies: replies ?? [] }
}

/** Every page of doc.comments, following next, up to max pages; more says the list stopped short. */
export async function threadPages(page: (cursor?: string) => Promise<{ threads?: DocThread[] | null; next?: string }>, max = DOC_PAGES): Promise<{ threads: DocThread[]; more: boolean }> {
  const out: DocThread[] = []
  let cursor: string | undefined
  for (let n = 0; n < max; n++) {
    const p = await page(cursor)
    out.push(...(p.threads ?? []))
    if (!p.next || p.next === cursor) return { threads: out, more: false }
    cursor = p.next
  }
  return { threads: out, more: true }
}

/** A resolved thread's foot (doc.html): "Resolved by lead, 4 days ago". */
export function resolvedWords(t: Pick<DocComment, 'resolved_by' | 'resolved_at'>, now: number): string {
  if (!t.resolved_by) return 'Resolved'
  return t.resolved_at ? `Resolved by ${t.resolved_by}, ${changedWords(t.resolved_at, now)}` : `Resolved by ${t.resolved_by}`
}

/**
 * The section the outline marks (doc.html): a section a link or the outline
 * just opened, until the page scrolls; else the last section once the page
 * is at its end, since a short last section's top never reaches the band;
 * else the last whose top has reached the band, else the first.
 */
export function sectionOnScreen(tops: readonly { id: string; top: number }[], band: number, atEnd: boolean, pinned?: string): string | undefined {
  if (pinned && tops.some((t) => t.id === pinned)) return pinned
  if (atEnd && tops.length > 0) return tops[tops.length - 1]!.id
  let id = tops[0]?.id
  for (const t of tops) {
    if (t.top > band) break
    id = t.id
  }
  return id
}
