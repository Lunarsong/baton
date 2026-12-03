// Swimlanes by holder, team, assignee or label, computed in the browser from
// the cards (plan section 6; board-3.html). A card in several lanes appears
// in each, marked, and counts once in its column's total. Lanes by holder
// are the default for a workspace with claims: a lane per holder, agents
// first, then people, then "Nobody holds". Lanes by team put a card under
// its holder's roles, else its assignees' roles, then "No team". Lanes by
// arc put a card under its nearest arc, in the focus's order, then "No arc"
// (arc-steps-compare.html).
import type { Card } from '../api/types'
import type { Shown } from './board'
import { guard } from './guard'

const countOnce = guard('ui_lane_count_once', 'a card in several lanes counts once per lane in its column total')
const holderLanes = guard('ui_lanes_holder', "lanes by holder put each card in its holder's lane and the rest under Nobody holds")

export type LaneMode = 'none' | 'holder' | 'team' | 'assignee' | 'label' | 'arc'

/** What lanes by holder and by team read beside the cards: each member's kind and role labels. */
export interface LaneContext {
  kinds?: Readonly<Record<string, string | undefined>>
  roles?: Readonly<Record<string, readonly string[] | null | undefined>>
  /** Lanes by arc: the arcs' keys in the order their lanes take (the focus's, then the rest). */
  arcs?: readonly string[]
}

function rolesOf(handles: readonly string[], ctx: LaneContext): string[] {
  return handles.flatMap((h) => [...(ctx.roles?.[h] ?? [])])
}

export interface Lane {
  id: string
  title: string
  /** Keys per column state, in the board's order. */
  cells: Record<string, string[]>
  /** Distinct cards in the lane. */
  count: number
}

export interface Lanes {
  lanes: Lane[]
  /** Per column: the cards it holds, each counted once. */
  totals: Record<string, number>
  /** How many lanes each card appears in, for cards in more than one. */
  multi: Record<string, number>
}

function laneKeys(card: Card, mode: LaneMode, ctx: LaneContext): string[] {
  let v: string[] = []
  if (mode === 'assignee') v = card.assignees ?? []
  else if (mode === 'label') v = card.labels ?? []
  else if (mode === 'arc') v = card.arc ? [card.arc] : []
  else if (mode === 'holder') v = card.holder && !holderLanes.off() ? [card.holder.actor] : []
  else if (mode === 'team') {
    v = card.holder ? rolesOf([card.holder.actor], ctx) : []
    if (!v.length) v = rolesOf(card.assignees ?? [], ctx)
  }
  return v.length ? [...new Set(v)] : ['']
}

/** Lanes' order: by holder, agents first and then people; otherwise by name; the empty lane last. */
function laneOrder(mode: LaneMode, ctx: LaneContext) {
  return (a: string, b: string) => {
    if (a === '' || b === '') return a === '' ? (b === '' ? 0 : 1) : -1
    if (mode === 'holder') {
      const ka = ctx.kinds?.[a] === 'agent' ? 0 : 1
      const kb = ctx.kinds?.[b] === 'agent' ? 0 : 1
      if (ka !== kb) return ka - kb
    }
    if (mode === 'arc' && ctx.arcs) {
      const ia = ctx.arcs.indexOf(a)
      const ib = ctx.arcs.indexOf(b)
      if (ia !== ib) return (ia < 0 ? Infinity : ia) - (ib < 0 ? Infinity : ib)
    }
    return a.localeCompare(b)
  }
}

/** The empty lane's name in each mode. */
export function emptyLaneName(mode: LaneMode): string {
  switch (mode) {
    case 'holder':
      return 'Nobody holds'
    case 'team':
      return 'No team'
    case 'label':
      return 'No label'
    case 'arc':
      return 'No project'
    default:
      return 'Unassigned'
  }
}

/** How many of a lane's cards are held: its claims, counted once. */
export function laneClaims(s: Shown, lane: Lane): number {
  return new Set(Object.values(lane.cells).flat().filter((k) => !!s.cards[k]?.holder)).size
}

export function buildLanes(s: Shown, mode: LaneMode, ctx: LaneContext = {}): Lanes {
  const totals: Record<string, number> = {}
  for (const c of s.columns) totals[c.state] = (s.layout[c.state] ?? []).length
  if (mode === 'none') {
    const cells: Record<string, string[]> = {}
    for (const c of s.columns) cells[c.state] = s.layout[c.state] ?? []
    const count = Object.values(cells).reduce((n, k) => n + k.length, 0)
    return { lanes: [{ id: '', title: '', cells, count }], totals, multi: {} }
  }
  const byLane = new Map<string, Record<string, string[]>>()
  const multi: Record<string, number> = {}
  for (const c of s.columns) {
    for (const key of s.layout[c.state] ?? []) {
      const card = s.cards[key]
      if (!card) continue
      const ls = laneKeys(card, mode, ctx)
      if (ls.length > 1) multi[key] = ls.length
      for (const l of ls) {
        let cells = byLane.get(l)
        if (!cells) byLane.set(l, (cells = Object.fromEntries(s.columns.map((col) => [col.state, [] as string[]]))))
        cells[c.state].push(key)
      }
    }
  }
  const ids = [...byLane.keys()].sort(laneOrder(mode, ctx))
  const empty = emptyLaneName(mode)
  const lanes = ids.map((id) => {
    const cells = byLane.get(id)!
    const count = new Set(Object.values(cells).flat()).size
    return { id, title: id || empty, cells, count }
  })
  if (countOnce.off()) {
    for (const c of s.columns) totals[c.state] = lanes.reduce((n, l) => n + (l.cells[c.state]?.length ?? 0), 0)
  }
  return { lanes, totals, multi }
}
