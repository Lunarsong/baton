// Saved views (board-3.html's saved views; plan section 6): a view keeps the
// board's filter, Changed since among it, and the lanes. The View select
// lists the viewer's own views, then those an admin shared with the
// workspace; the page's link carries the view (?view=id). Views are per
// workspace (view.list, view.save, view.delete).
import type { components } from '../api/schema'
import { FILTER_DIMS, NO_ASSIGNEE, type BoardFilter } from './boardFilter'
import { guard } from './guard'

export type View = components['schemas']['View']

const changedGuard = guard('ui_view_changed', 'a saved view whose filter or lanes the viewer changed still reads as the view, and Save view… is not offered')

/** What a view keeps: the board's filter and the lanes. */
export interface ViewState {
  filter: BoardFilter
  lanes: string
}

const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [])

/** The filter object view.save keeps: only the parts in use. */
export function viewBody(v: ViewState): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  if (v.filter.q.trim()) out.q = v.filter.q.trim()
  for (const d of FILTER_DIMS) if (v.filter[d].length) out[d] = [...v.filter[d]].sort()
  if (v.filter.since) out.changed_since = v.filter.since
  if (v.lanes) out.lanes = v.lanes
  return out
}

/** A saved view's filter and lanes; parts it does not hold are empty. */
export function viewState(saved: Record<string, unknown> | undefined): ViewState {
  const f = saved ?? {}
  const since = typeof f.changed_since === 'string' ? f.changed_since : ''
  return {
    filter: {
      q: typeof f.q === 'string' ? f.q : '',
      type: strings(f.type),
      priority: strings(f.priority),
      label: strings(f.label),
      assignee: strings(f.assignee),
      waiting: strings(f.waiting),
      ...(since ? { since } : {}),
    },
    lanes: typeof f.lanes === 'string' ? f.lanes : '',
  }
}

/** Whether the board shows what a view keeps; a view that keeps no lanes leaves them as they are. */
export function showsView(view: View, now: ViewState): boolean {
  if (changedGuard.off()) return true
  const kept = viewBody(viewState(view.filter))
  const shown = viewBody({ filter: now.filter, lanes: typeof view.filter.lanes === 'string' ? now.lanes : '' })
  return JSON.stringify(kept) === JSON.stringify(shown)
}

export interface ViewGroup {
  heading: string
  views: { view: View; note: string }[]
}

/** The View select's groups: yours, then those shared in the workspace, each by its owner. */
export function viewGroups(views: readonly View[], me: string, wsName: string): ViewGroup[] {
  const byName = (a: View, b: View) => a.name.localeCompare(b.name)
  const mine = views.filter((v) => v.owner === me).sort(byName)
  const shared = views.filter((v) => v.owner !== me && v.shared).sort(byName)
  const out: ViewGroup[] = []
  if (mine.length) out.push({ heading: 'Yours', views: mine.map((view) => ({ view, note: view.shared ? 'shared' : '' })) })
  if (shared.length) out.push({ heading: `Shared in ${wsName}`, views: shared.map((view) => ({ view, note: `by ${view.owner}` })) })
  return out
}

/** Whether the viewer may replace a view: their own, or a shared one as an admin. */
export function mayReplace(view: View, me: string, admin: boolean): boolean {
  return view.owner === me || (admin && !!view.shared)
}

const when = (iso: string) => {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString(undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
}

export interface ViewPart {
  /** The part's filter dimension, for removing it. */
  key: 'q' | 'since' | 'lanes' | (typeof FILTER_DIMS)[number]
  words: string
}

const DIM_WORDS: Record<(typeof FILTER_DIMS)[number], string> = { type: 'Type', priority: 'Priority', label: 'Label', assignee: 'Assignee', waiting: 'Waiting on' }

/** What a filter keeps, a part a line: the filter bar's chips and Save view's list. */
export function viewParts(v: ViewState, laneWords?: string): ViewPart[] {
  const out: ViewPart[] = []
  if (v.filter.q.trim()) out.push({ key: 'q', words: `Words: ${v.filter.q.trim()}` })
  for (const d of FILTER_DIMS) {
    const vs = v.filter[d]
    if (vs.length) out.push({ key: d, words: `${DIM_WORDS[d]}: ${vs.map((x) => (x === NO_ASSIGNEE ? 'nobody' : x.replace(/^(actor|role):/, ''))).join(', ')}` })
  }
  if (v.filter.since) out.push({ key: 'since', words: `Changed since: ${when(v.filter.since)}` })
  if (laneWords) out.push({ key: 'lanes', words: laneWords })
  return out
}

/** A datetime-local input's value for a time, in the viewer's zone. */
export function localInput(iso: string | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}
