// The board as shown, and how a newer board from the server is merged into
// it (appendix C5, plan section 6): cards update in place at once, and
// anything that would reorder, add or remove cards waits behind an
// "n updates" control until the user applies it.
import type { Board, BoardAgent, Card, Category, Config } from '../api/types'
import { guard } from './guard'
import { stateLabel } from './workflow'

/** A state's name longer than this moves its count into the column's note beside "n of m for you", so the name stays whole. */
export const LONG_NAME = 13

/** Whether a column's head shows a long name: its label, else its key, as the head shows it. */
export function longColumnName(cfg: Config | undefined, state: string): boolean {
  return stateLabel(cfg, state).length > LONG_NAME
}

const noReorder = guard('ui_live_no_reorder', 'a live update reorders, adds and removes cards under the user at once')
const ownMoveApplies = guard('ui_own_move_applies', "the user's own move waits behind the updates control like anyone else's")

export interface ColumnMeta {
  state: string
  category: Category
  count: number
  wip?: number
  /** How many of its cards the viewer owes (board.get's for_you; ruling 18). */
  forYou?: number
}

/** What the board shows: the layout (keys per column) and each card's data. */
export interface Shown {
  columns: ColumnMeta[]
  layout: Record<string, string[]>
  cards: Record<string, Card>
  asOfSeq: number
  configVersion: number
  /** The Agents strip: the agents holding claims, at most 20, and how many in all when more (BAT-D42). */
  agents: BoardAgent[]
  agentsCount?: number
}

export function fromBoard(b: Board): Shown {
  const layout: Record<string, string[]> = {}
  const cards: Record<string, Card> = {}
  const columns: ColumnMeta[] = []
  for (const c of b.columns ?? []) {
    layout[c.state] = (c.cards ?? []).map((k) => k.key)
    for (const card of c.cards ?? []) cards[card.key] = card
    columns.push({ state: c.state, category: c.category, count: c.count, wip: c.wip || undefined, forYou: c.for_you || undefined })
  }
  return { columns, layout, cards, asOfSeq: b.as_of_seq, configVersion: b.config_version, agents: b.agents ?? [], agentsCount: b.agents_count || undefined }
}

function where(layout: Record<string, string[]>): Map<string, string> {
  const m = new Map<string, string>()
  for (const [state, keys] of Object.entries(layout)) for (const k of keys) m.set(k, state)
  return m
}

/**
 * Merges a newer board into the shown one. Cards that are in the same
 * column in both take the new data in place. Returns the merged board and
 * the keys whose place would change (moved to another column or within one,
 * added or removed): those wait for apply().
 */
export function merge(shown: Shown, next: Board): { shown: Shown; pending: string[] } {
  const n = fromBoard(next)
  if (noReorder.off()) return { shown: n, pending: [] }
  if (n.configVersion !== shown.configVersion) {
    // New columns: nothing can be placed in the old ones.
    return { shown, pending: Object.keys({ ...shown.cards, ...n.cards }) }
  }
  const before = where(shown.layout)
  const after = where(n.layout)
  const cards = { ...shown.cards }
  const pending = new Set<string>()
  for (const [key, state] of after) {
    if (before.get(key) === state) cards[key] = n.cards[key]
    else pending.add(key)
  }
  for (const key of before.keys()) if (!after.has(key)) pending.add(key)
  // Reorders within a column: each key whose index among the keys both
  // layouts hold there changed.
  for (const [state, keys] of Object.entries(shown.layout)) {
    const nk = n.layout[state] ?? []
    const common = keys.filter((k) => after.get(k) === state)
    const commonNext = nk.filter((k) => before.get(k) === state)
    common.forEach((k, i) => {
      if (commonNext[i] !== k) pending.add(k)
    })
  }
  // What the viewer owes in each column changes in place, as a card's data does.
  const forYou = new Map(n.columns.map((c) => [c.state, c.forYou]))
  const columns = shown.columns.map((c) => (forYou.get(c.state) === c.forYou ? c : { ...c, forYou: forYou.get(c.state) }))
  // The Agents strip moves no card, so it too changes in place.
  return { shown: { ...shown, columns, cards, agents: n.agents, agentsCount: n.agentsCount, asOfSeq: Math.max(shown.asOfSeq, n.asOfSeq) }, pending: [...pending] }
}

/**
 * Merges a newer board, then places the given keys where the newer board
 * has them (moved, added or removed): the user's own move shows at once,
 * while other changes stay behind the updates control.
 */
export function applyKeys(shown: Shown, next: Board, keys: string[]): { shown: Shown; pending: string[] } {
  const n = fromBoard(next)
  if (n.configVersion !== shown.configVersion) return { shown: n, pending: [] }
  const m = merge(shown, next)
  if (ownMoveApplies.off()) return m
  const layout: Record<string, string[]> = {}
  for (const [state, ks] of Object.entries(m.shown.layout)) layout[state] = [...ks]
  const cards = { ...m.shown.cards }
  for (const key of keys) {
    for (const state of Object.keys(layout)) layout[state] = layout[state].filter((k) => k !== key)
    const to = columnOf(n, key)
    if (!to) {
      delete cards[key]
      continue
    }
    const col = (layout[to] ??= [])
    const order = n.layout[to] ?? []
    const after = order.slice(order.indexOf(key) + 1)
    const at = col.findIndex((k) => after.includes(k))
    col.splice(at < 0 ? col.length : at, 0, key)
    cards[key] = n.cards[key]
  }
  const done = new Set(keys)
  return { shown: { ...m.shown, layout, cards }, pending: m.pending.filter((k) => !done.has(k)) }
}

/** The key of every card the board shows, column by column. */
export function allKeys(s: Shown): string[] {
  return s.columns.flatMap((c) => s.layout[c.state] ?? [])
}

/** Which column a key is in, as shown. */
export function columnOf(s: Shown, key: string): string | undefined {
  for (const c of s.columns) if ((s.layout[c.state] ?? []).includes(key)) return c.state
  return undefined
}

/**
 * The board as drawn: each column's cards that keep() keeps, in their
 * order (a finished column's hidden cards, the toolbar's filter). The
 * board's own layout, and so its counts, are untouched.
 */
export function narrow(s: Shown, keep: (card: Card, state: string) => boolean): Shown {
  const layout: Record<string, string[]> = {}
  for (const [state, keys] of Object.entries(s.layout)) layout[state] = keys.filter((k) => s.cards[k] && keep(s.cards[k], state))
  return { ...s, layout }
}
