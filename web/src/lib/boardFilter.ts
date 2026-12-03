// The board's filter (R121b; board.html's toolbar): the words typed in "Filter
// cards", and the types, priorities, labels, assignees and whom a card waits
// on chosen under Filter (slice 2c plan, section 6). It is kept in the
// page's address (?q=, ?type=, ?priority=, ?label=, ?assignee=,
// ?waiting=), so Back, a shared link and the ticket opened in place keep it.
import type { Card, MemberView } from '../api/types'
import { memberGroups } from '../ui/picker/groups'
import type { PickerGroup } from '../ui/picker/types'
import { guard } from './guard'

const everyWord = guard('ui_board_filter_terms', "the board's filter shows a card that matches any one of the words typed, not every one")

/** The assignee choice that means a card with none. Handles never start with "_". */
export const NO_ASSIGNEE = '_none'

export const FILTER_DIMS = ['type', 'priority', 'label', 'assignee', 'waiting'] as const
export type FilterDim = (typeof FILTER_DIMS)[number]

export interface BoardFilter {
  q: string
  type: string[]
  priority: string[]
  label: string[]
  assignee: string[]
  /** Whom the card waits on: me, actor:<handle> or role:<label>, each an open wait it owes (ticket.list's waiting_on). */
  waiting: string[]
  /** Changed since (?since=): a time; the cards whose tickets changed at or after it (ticket.list's changed_since). */
  since?: string
}

/** A filter with nothing chosen. */
export const NO_FILTER: BoardFilter = { q: '', type: [], priority: [], label: [], assignee: [], waiting: [] }

/** The filter an address holds. */
export function filterFrom(params: URLSearchParams): BoardFilter {
  return {
    q: params.get('q') ?? '',
    type: params.getAll('type'),
    priority: params.getAll('priority'),
    label: params.getAll('label'),
    assignee: params.getAll('assignee'),
    waiting: params.getAll('waiting'),
    ...(params.get('since') ? { since: params.get('since') ?? '' } : {}),
  }
}

/** The address's parameters with the filter's in place of any it had; the others kept. */
export function withFilter(params: URLSearchParams, f: BoardFilter): URLSearchParams {
  const out = new URLSearchParams(params)
  out.delete('q')
  if (f.q.trim()) out.set('q', f.q)
  for (const d of FILTER_DIMS) {
    out.delete(d)
    for (const v of f[d]) out.append(d, v)
  }
  out.delete('since')
  if (f.since) out.set('since', f.since)
  return out
}

/** How many choices are made under Filter, Changed since one of them (the words typed are not counted). */
export function chosenCount(f: BoardFilter): number {
  return FILTER_DIMS.reduce((n, d) => n + f[d].length, f.since ? 1 : 0)
}

/** Whether the filter hides anything at all. */
export function filtering(f: BoardFilter): boolean {
  return f.q.trim() !== '' || chosenCount(f) > 0
}

/**
 * Whether a card shows under the filter: every word typed is found in its
 * key, title, type, labels or assignees (any case), and for each kind of
 * choice made, the card has one of the chosen. Waiting on is answered by
 * the server (ticket.list's waiting_on): the keys of the tickets with an
 * open wait a chosen party owes; until they are read, nothing is hidden
 * for it.
 */
export function cardMatches(card: Card, f: BoardFilter, waitingKeys?: ReadonlySet<string>, changedKeys?: ReadonlySet<string>): boolean {
  if (f.since && changedKeys && !changedKeys.has(card.key)) return false
  const words = f.q.toLowerCase().split(/\s+/).filter(Boolean)
  if (words.length) {
    const hay = [card.key, card.title, card.type, ...(card.labels ?? []), ...(card.assignees ?? [])].join(' ').toLowerCase()
    if (everyWord.off() ? !words.some((w) => hay.includes(w)) : !words.every((w) => hay.includes(w))) return false
  }
  if (f.type.length && !f.type.includes(card.type)) return false
  if (f.priority.length && !f.priority.includes(card.priority)) return false
  if (f.label.length && !(card.labels ?? []).some((l) => f.label.includes(l))) return false
  if (f.assignee.length) {
    const as = card.assignees ?? []
    if (!(as.length === 0 ? f.assignee.includes(NO_ASSIGNEE) : as.some((a) => f.assignee.includes(a)))) return false
  }
  if (f.waiting.length && waitingKeys && !waitingKeys.has(card.key)) return false
  return true
}

/**
 * Whom the board's Assignee filter offers, as the grouped picker draws
 * them (BAT-226): Agents and People who can hold a ticket, each A to Z;
 * an assignee is a handle, so no role. A handle chosen now stays listed.
 */
export function assigneeGroups(members: readonly MemberView[], chosen: readonly string[]): PickerGroup[] {
  return memberGroups(members, { kinds: ['agents', 'people'], canHold: (m) => m.access !== 'viewer', keep: chosen })
}
