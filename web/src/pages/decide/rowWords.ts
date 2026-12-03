// Decide's row in words (R466, R469, R472; d16b A): what a decision is
// about, from the list page's tickets and arcs; who asked whom, as the
// decision's card says it; and the tickets that wait on it.
import type { DecisionList, DecisionRow } from '../../api/types'
import { askedWhom, cutText } from '../../lib/decisions'

export type ListTicket = NonNullable<DecisionList['tickets']>[number]
export type ListArc = NonNullable<DecisionList['arcs']>[number]

/** A row's about line: the ticket's title, then where it sits ("in the Gift cards effort"). */
export interface RowAbout {
  title: string
  where?: string
}

/**
 * What a decision is about, in words (R469): its ticket's title, then "in
 * the <name> project" or "in the <name> effort". A project or an effort
 * the decision is itself about is named once, with what it is ("Gift
 * cards · a project"); a ticket in no project, by its title alone. None
 * when the row names no ticket or the page does not list it.
 */
export function aboutOf(ticket: string | undefined, tickets: ReadonlyMap<string, ListTicket>, arcs: ReadonlyMap<string, ListArc>): RowAbout | undefined {
  const t = ticket ? tickets.get(ticket) : undefined
  if (!t) return undefined
  const title = cutText(t.title, t.truncated)
  const a = t.arc ? arcs.get(t.arc) : undefined
  if (!a) return { title }
  if (a.key === t.key) return { title, where: a.parent ? 'an effort' : 'a project' }
  return { title, where: `in the ${cutText(a.title, a.truncated)} ${a.parent ? 'effort' : 'project'}` }
}

/**
 * Who asked whom, as the card's "impl-1 asked you" says it (askedWhom):
 * "You" on a decision the viewer raised, and "yourself" when it asks them
 * too; the addressees a row leaves out, as "and 2 more".
 */
export function askedLine(
  r: Pick<DecisionRow, 'raised_by' | 'addressee' | 'addressees' | 'addressees_omitted'>,
  viewer: { handle: string; roles: readonly string[] },
): { who: string; whom: string } {
  const mine = !!viewer.handle && r.raised_by === viewer.handle
  const list = r.addressees?.length ? r.addressees : r.addressee ? [r.addressee] : []
  let whom = list.length ? askedWhom(list, viewer) : ''
  if (mine) whom = whom.replace(/^you\b/, 'yourself')
  const more = r.addressees_omitted ?? 0
  if (whom && more > 0) whom = `${whom}${whom.includes(' and ') ? ',' : ''} and ${more} more`
  return { who: mine ? 'You' : r.raised_by, whom }
}

/** The tickets a decision holds up: the ones the row lists, and how many more it blocks. */
export function waitsOn(r: Pick<DecisionRow, 'blocks' | 'blocks_count'>): { keys: string[]; more: number } | undefined {
  const keys = r.blocks ?? []
  const n = r.blocks_count ?? keys.length
  if (n <= 0 && keys.length === 0) return undefined
  return { keys, more: Math.max(0, n - keys.length) }
}
