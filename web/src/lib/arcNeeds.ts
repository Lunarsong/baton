// The Dashboard's arc rows (needs-me-phone.html): an arc's plan or outcome and a
// focus proposal under Approve, and the arc a decision's or a question's
// ticket is under. Each row opens the arc's own page in full; nothing is
// approved from the list.
import type { OwedRow } from '../api/types'
import type { ArcPhase } from './arcPage'
import { dayDate } from './arcs'
import { clock } from './format'

/**
 * An arc row's place in its the Dashboard section, carried to the arc's page in
 * its link's state: on a phone the page opens with "‹ the Dashboard · 1 of 2 to
 * approve" in place of the crumbs (plan-review-phone.html:188).
 */
export interface NeedsPlace {
  n: number
  of: number
  words: string
}

/** The place a link's state carries, or undefined when it carries none. */
export function needsPlace(state: unknown): NeedsPlace | undefined {
  const p = (state as { needs?: Partial<NeedsPlace> } | null | undefined)?.needs
  return p && typeof p.n === 'number' && typeof p.of === 'number' && typeof p.words === 'string' && p.n > 0 ? { n: p.n, of: p.of, words: p.words } : undefined
}

/**
 * Whether an approval row is an arc's plan or outcome: needs.get names who
 * asked for the plan when it waits on that person (BAT-245), else the party
 * it waits on, arcs_approvers (R257's G6, R279's B-B3), so a ticket
 * workflow's state of the same name never reads as an arc's.
 */
export function arcApprovalState(r: Pick<OwedRow, 'kind' | 'owed_by' | 'asked_by'>): boolean {
  return r.kind === 'approval' && (!!r.asked_by || r.owed_by === 'arcs_approvers')
}

/** A focus proposal's row, told by its operation: its proposer's reason ('' when none), else undefined. */
export function focusReason(r: Pick<OwedRow, 'kind' | 'operation' | 'reason'>): string | undefined {
  return r.kind === 'proposal' && r.operation === 'focus.change' ? (r.reason ?? '') : undefined
}

/** The words before an arc's key on its approval row: "Plan for PA-40", "Accept the outcome of PA-10". */
export function arcApprovalHead(phase: ArcPhase): string {
  if (phase === 'plan-review') return 'Plan for'
  if (phase === 'checking') return 'Accept the outcome of'
  return 'Approve'
}

/** When, as the rows say it: the clock today ("09:55"), else the day and the clock ("Sat 17 Oct, 09:12"). */
export function whenWords(at: number, now: number): string {
  return new Date(at).toDateString() === new Date(now).toDateString() ? clock(at) : `${dayDate(at, now)}, ${clock(at)}`
}

/**
 * Where an arc row opens: an arc's approval on the arc's page, in Plan
 * review or Checking; a focus proposal on the focus proposal's page.
 * Undefined for any other row.
 */
export function arcRowHref(r: Pick<OwedRow, 'kind' | 'operation' | 'reason' | 'ticket' | 'object' | 'workspace'>, arcApproval: boolean): string | undefined {
  if (arcApproval && r.kind === 'approval' && r.ticket) return `/t/${r.ticket}`
  if (focusReason(r) !== undefined && r.object) return `/w/${encodeURIComponent(r.workspace)}/arcs/focus?proposal=${encodeURIComponent(r.object)}`
  return undefined
}

/** The arc a decision's or a question's ticket is under, in words: a decision "holds PA-22", a question is "on PA-22"; then "in Gift cards". */
export function underArcWords(kind: OwedRow['kind'], ticket: string, arcTitle: string): { verb: string; key: string; rest: string } | undefined {
  if (kind !== 'decision' && kind !== 'question') return undefined
  return { verb: kind === 'decision' ? 'holds' : 'on', key: ticket, rest: `in ${arcTitle}` }
}
