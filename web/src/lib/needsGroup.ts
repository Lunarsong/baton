// The Dashboard's two groupings and Start here (R464, R465, R469, R472; d15c,
// d17b C4): by kind, today's sections in today's order; by project, each
// project's rows under its name, an effort's under its parent, the rows in
// no project last. Start here's why and its one button, the quiet tail's
// line, and the lines a row draws from its arc and the read's arcs.
import type { components } from '../api/schema'
import type { CheckRow, NeedsSection, OwedRow } from '../api/types'
import { ACTION_SECTIONS, ARC_STEPS, checkLineKey, owedId, rowKey, type SectionName } from './needs'

export type ArcBrief = components['schemas']['ArcBrief']
export type NeedsStart = components['schemas']['NeedsStart']
export type NeedsGroup = 'kind' | 'project'

/** The sections whose rows a project holds: the action sections, then Check. FYI stays in the quiet tail. */
export const GROUPED: readonly SectionName[] = [...ACTION_SECTIONS, 'check']

/** "Group by: kind · project": the person's saved choice, kind unless it says project. */
export function groupOf(saved: string | undefined): NeedsGroup {
  return saved === 'project' ? 'project' : 'kind'
}

/** The read's arcs by key. */
export function arcsByKey(arcs: readonly ArcBrief[] | null | undefined): ReadonlyMap<string, ArcBrief> {
  return new Map((arcs ?? []).map((a) => [a.key, a]))
}

/** The project an arc belongs to: itself, or its parent when it is an effort; with the effort. */
export function projectOf(arc: string | undefined, arcs: ReadonlyMap<string, ArcBrief>): { project: string; effort?: ArcBrief } | undefined {
  if (!arc) return undefined
  const a = arcs.get(arc)
  if (a?.parent) return { project: a.parent, effort: a }
  return { project: arc }
}

/** A row in a project's group: its kind (the section it is listed in) and the row. */
export interface GroupRow {
  id: string
  section: SectionName
  owed?: OwedRow
  check?: CheckRow
}

export interface ProjectGroup {
  key: string
  title: string
  rows: GroupRow[]
}

/**
 * The rows by project (d15c): projects in the order of their first row,
 * walking the sections in today's order, the Start here row first; each
 * group's rows in that order. Start here's row is drawn once, on its card.
 * Rows in no project come back as loose, drawn last under "Not in a project".
 */
export function groupByProject(sections: readonly NeedsSection[], arcs: ReadonlyMap<string, ArcBrief>, start?: NeedsStart): { projects: ProjectGroup[]; loose: GroupRow[] } {
  const by = new Map<string, ProjectGroup>()
  const loose: GroupRow[] = []
  const skip = start ? owedId(start.row) : undefined
  // The start's project comes first, though its row is on the card.
  const lead = start && projectOf(start.row.arc, arcs)
  if (lead) by.set(lead.project, { key: lead.project, title: arcs.get(lead.project)?.title ?? lead.project, rows: [] })
  const put = (arc: string | undefined, row: GroupRow) => {
    const p = projectOf(arc, arcs)
    if (!p) return void loose.push(row)
    let g = by.get(p.project)
    if (!g) by.set(p.project, (g = { key: p.project, title: arcs.get(p.project)?.title ?? p.project, rows: [] }))
    g.rows.push(row)
  }
  const of = new Map(sections.map((s) => [s.section, s]))
  for (const name of GROUPED) {
    const sec = of.get(name)
    for (const r of sec?.rows ?? []) {
      const id = owedId(r)
      if (id !== skip) put(r.arc, { id, section: name, owed: r })
    }
    // A steps row's ticket is its arc: the row drops `arc` first at the byte limit.
    for (const c of sec?.checks ?? []) put(c.arc ?? (c.source === ARC_STEPS ? c.ticket : undefined), { id: `${name}:${checkLineKey(c)}`, section: name, check: c })
  }
  return { projects: [...by.values()].filter((g) => g.rows.length > 0), loose }
}

/** A span in words: "20 min", "3 hours", "1 day", "2 days". */
function spanWords(ms: number): string {
  const min = Math.max(1, Math.floor(ms / 60_000))
  if (min < 60) return `${min} min`
  const h = Math.floor(min / 60)
  if (h < 24) return h === 1 ? '1 hour' : `${h} hours`
  const d = Math.floor(h / 24)
  return d === 1 ? '1 day' : `${d} days`
}

/** Why Start here's item stands out, the server's reason first, then what else is true of it: "overdue 2 days", "high urgency", "blocks PA-6", "impl-1 waits on it". */
export function startWhy(st: NeedsStart, now: number): string[] {
  const r = st.row
  const overdue = r.overdue && r.due_at ? `overdue ${spanWords(now - r.due_at)}` : r.overdue ? 'overdue' : undefined
  const urgency = r.urgency === 'urgent' ? 'urgent' : r.urgency === 'high' ? 'high urgency' : undefined
  const holds = [st.holds && `blocks ${st.holds}`, st.waiting && `${st.waiting} waits on it`].filter((x): x is string => !!x)
  const first = st.why === 'overdue' ? [overdue ?? 'overdue'] : st.why === 'urgency' ? [urgency ?? `${r.urgency} urgency`] : holds
  const rest = [st.why !== 'overdue' && overdue, st.why !== 'urgency' && urgency, ...(st.why === 'holds' ? [] : holds)].filter((x): x is string => !!x)
  return [...first, ...rest]
}

/** Start here's one button: the section's verb and the item's key ("Decide PA-D1"); an approval opens what it approves. */
export function startVerb(r: OwedRow): string {
  const verb: Record<OwedRow['section'], string> = { decide: 'Decide', ratify: 'Ratify', approve: 'Open', answer: 'Answer', unblock: 'Unblock', review: 'Review' }
  const key = rowKey(r) ?? r.ticket
  return key ? `${verb[r.section]} ${key}` : verb[r.section]
}

const NOTHING_TO: Record<SectionName, string> = { decide: 'decide', ratify: 'ratify', approve: 'approve', answer: 'answer', unblock: 'unblock', review: 'review', check: 'check', fyi: '' }

/** The quiet tail's line after "Not waiting on you.": the empty kinds in one sentence, then FYI's lead-in when it has news. */
export function emptyKindsWords(empty: readonly SectionName[], news: boolean): string {
  const words = empty.filter((n) => n !== 'fyi').map((n) => NOTHING_TO[n])
  if (words.length === 0) return news ? 'News since you last looked:' : ''
  const list = words.length === 1 ? words[0] : `${words.slice(0, -1).join(', ')} or ${words[words.length - 1]}`
  return `Nothing to ${list}${news ? '; news since you last looked:' : '.'}`
}

/**
 * R472's quiet line over a row's title, by kind: the project the row
 * belongs to, and its effort ("Gift cards › Gift card refunds"). A project's own row names nothing (its title
 * does); an effort's own row names its project.
 */
export function projectLine(r: { arc?: string; ticket?: string }, arcs: ReadonlyMap<string, ArcBrief>): { project: string; effort?: string } | undefined {
  const p = projectOf(r.arc, arcs)
  if (!p) return undefined
  const project = arcs.get(p.project)?.title ?? p.project
  if (r.arc === r.ticket) return p.effort ? { project } : undefined
  return { project, effort: p.effort?.title }
}

/**
 * A project's own approval row inside its group (d15c): the group's head
 * names the project, so the row names neither it nor its key. A plan in
 * Plan review is "Its plan: 8 steps, waiting for your approval", from the
 * read's steps; an outcome in Checking waits to be accepted.
 */
export function groupApprovalHead(phase: string | undefined, steps: number): string {
  if (phase === 'plan-review') return steps > 0 ? `Its plan: ${steps} ${steps === 1 ? 'step' : 'steps'}, waiting for your approval` : 'Its plan, waiting for your approval'
  if (phase === 'checking') return 'Its outcome, waiting for you to accept it'
  return 'Waiting for your approval'
}

/** The type's word: an arc's Project or Effort, a ticket's type capitalised ("Task"). */
export function typeWord(t: string): string {
  return t.charAt(0).toUpperCase() + t.slice(1)
}

/**
 * R465's line for a row whose subject is a ticket: a project's or an
 * effort's own row has its word and steps; a ticket's row its type and
 * state. Nothing when the row names no type, or a ticket no state.
 */
export function typeLine(
  r: { ticket?: string; ticket_type?: string; state?: string },
  arcs: ReadonlyMap<string, ArcBrief>,
  label: (state: string) => string = (s) => s,
): { word: string; steps?: { done: number; total: number }; state?: string } | undefined {
  if (!r.ticket_type) return undefined
  const a = r.ticket ? arcs.get(r.ticket) : undefined
  if (a) return { word: a.parent ? 'Effort' : 'Project', steps: { done: a.steps_done, total: a.steps } }
  if (!r.state) return undefined
  return { word: typeWord(r.ticket_type), state: label(r.state) }
}

/**
 * Where a section goes on the page, by kind: with rows, unread, or with a
 * filter's others waiting, in the main part; empty, as a word in the quiet
 * tail's line, or its own line in the tail when it carries more (You asked,
 * what is asked of someone else). A section whose only row is Start here's
 * is drawn nowhere: its item is on the card. A section the person just
 * emptied (kept: Acknowledge) keeps its own line in the tail, which says
 * what was done.
 */
export function sectionPlace(sec: NeedsSection, o: { unread?: boolean; askedUnread?: boolean; filtered?: boolean; start?: OwedRow; kept?: boolean }): 'main' | 'line' | 'tail' | 'none' {
  if (o.unread) return 'main'
  const startId = o.start && o.start.section === sec.section ? owedId(o.start) : undefined
  const rows = sec.rows ?? []
  const listed = sec.section === 'check' || sec.section === 'fyi' ? (sec.checks ?? []).length : rows.filter((r) => owedId(r) !== startId).length
  const beyond = startId && !rows.some((r) => owedId(r) === startId) ? 1 : 0
  if (listed > 0 || sec.more - beyond > 0) return 'main'
  if (o.filtered && sec.count - (startId ? 1 : 0) > 0) return 'main'
  if ((sec.asked ?? []).length > 0 || sec.others || o.askedUnread || o.kept) return 'tail'
  return startId ? 'none' : 'line'
}
