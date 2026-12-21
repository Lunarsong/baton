// Finished (BAT-249; BAT-D54 C): the Dashboard's tab of tickets an
// independent review approved for the viewer under Approve by review, and
// of acts coordinators did in the viewer's place, newest first, grouped
// by day, with a filter (All, Approved by review, By coordinators). It is never counted in the Dashboard's count; its tab shows the
// rows not dismissed. Dismiss marks rows read for the viewer alone; Send
// back moves each approved ticket back to review with one reason, each
// its own move through ticket.transition_many, like Approve selected; a
// done row offers Reopen. The targets come from each ticket's
// next_transitions, never from a state's name. Every function is pure.
import type { components } from '../api/schema'
import { dayWords } from './security'
import type { NotApproved, Planned } from './approveSelected'

export type FinishedRow = components['schemas']['FinishedRow']

/** A move a ticket offers the viewer, as ticket.get's next_transitions lists it. */
export interface Move {
  to: string
  label?: string
  human_only?: boolean
  needs?: string[] | null
}

/** The intro under the tabs: what the tab lists, how many are not dismissed, and that it is not counted. */
export function finishedIntro(unread: number | undefined): string {
  const head = 'What agents finished for you: tickets an independent review approved, and what coordinators did in your place.'
  return unread === undefined ? `${head} Newest first. Not counted.` : `${head} Newest first; ${unread} since you last looked. Not counted.`
}

/** The rows by day, newest first: "Today", "Yesterday", a weekday within the week, else the date. */
export function dayGroups<R extends { at: number }>(rows: readonly R[], now: number): { day: string; rows: R[] }[] {
  const out: { day: string; rows: R[] }[] = []
  for (const r of rows) {
    const w = dayWords(r.at, now)
    const day = w.charAt(0).toUpperCase() + w.slice(1)
    const last = out[out.length - 1]
    if (last?.day === day) last.rows.push(r)
    else out.push({ day, rows: [r] })
  }
  return out
}

/**
 * The move that sends an approved ticket back: the first human-only move
 * it offers to a state neither done nor closed, as ticket.get's approval
 * reads send_back.
 */
export function sendBackMove(next: readonly Move[], finished: (state: string) => boolean): Move | undefined {
  return next.find((m) => m.human_only && !finished(m.to))
}

/** The move that reopens a done ticket: one labelled reopen, else the first to a state neither done nor closed. */
export function reopenMove(next: readonly Move[], finished: (state: string) => boolean): Move | undefined {
  const open = next.filter((m) => !finished(m.to))
  return open.find((m) => /reopen/i.test(m.label ?? '')) ?? open[0]
}

export type BackKind = 'send' | 'reopen'

/**
 * Each row chosen, planned from its ticket as just read: the move that
 * sends it back (or reopens it) at the version read, or why it is not
 * moved (it could not be read, it moved since the list was read, or it
 * offers the viewer no such move).
 */
export function planBack(
  rows: readonly (Pick<FinishedRow, 'ticket' | 'state'> & { offered?: boolean })[],
  read: ReadonlyMap<string, { state: string; version: number; next: readonly Move[] }>,
  pick: (next: readonly Move[]) => Move | undefined,
  kind: BackKind,
): { planned: Planned[]; not: NotApproved[] } {
  const planned: Planned[] = []
  const not: NotApproved[] = []
  for (const r of rows) {
    const key = r.ticket
    if (r.offered === false) {
      not.push({ key, line: `${key}: ${kind === 'send' ? 'It cannot be sent back now; a done ticket offers Reopen.' : 'It is not done, so there is nothing to reopen.'}` })
      continue
    }
    const t = read.get(key)
    const to = t && pick(t.next)
    if (!t) not.push({ key, line: `${key}: It could not be read.` })
    else if (t.state !== r.state) not.push({ key, line: `${key}: It moved to ${t.state} since this list was read.` })
    else if (!to) not.push({ key, line: `${key}: You may not ${kind === 'send' ? 'send it back' : 'reopen it'} from here.` })
    else planned.push({ key, version: t.version, to: to.to })
  }
  return { planned, not }
}

/** "Sent back 3.", or "Sent back 2. 1 not sent back:"; Reopen's the same in its words. */
export function backResultLine(kind: BackKind, moved: number, not: number): string {
  const [done, notDone] = kind === 'send' ? ['Sent back', 'not sent back'] : ['Reopened', 'not reopened']
  return not > 0 ? `${done} ${moved}. ${not} ${notDone}:` : `${done} ${moved}.`
}

/** What Dismiss sends: every row the viewer has now, or the ids chosen that the list still has, in its order. */
export function dismissBody(all: boolean, selected: ReadonlySet<string>, listed: readonly string[]): { all: true } | { ids: string[] } {
  return all ? { all: true } : { ids: listed.filter((id) => selected.has(id)) }
}

/** Finished's footer: the rows folded behind Show more, and those past the rows read. */
export function moreLine(folded: number, beyond: number): string {
  const parts: string[] = []
  if (folded > 0) parts.push(`${folded} more`)
  if (beyond > 0) parts.push(`${beyond} past the newest ${folded > 0 ? 'rows read' : 'ones listed'}; dismiss some to list them`)
  return parts.join(' · ')
}

/** Finished's filter (BAT-D54 C): every row, the tickets approved by review, or the acts coordinators did for the viewer. */
export type FinishedFilter = 'all' | 'review' | 'coordinators'

/** The filter a URL's by= names: /?view=finished&by=coordinators opens on By coordinators. */
export function filterOf(by: string | null | undefined): FinishedFilter {
  return by === 'review' || by === 'coordinators' ? by : 'all'
}

/** The Dashboard's Finished with a filter, as a link: Config's Coordinators card links the By coordinators one. */
export function finishedHref(f: FinishedFilter, ws?: string | null): string {
  const p = new URLSearchParams({ view: 'finished' })
  if (f !== 'all') p.set('by', f)
  if (ws) p.set('ws', ws)
  return `/?${p}`
}

/** Whether a row is a coordinator's act rather than a review's approval. */
export const byCoordinator = (r: Pick<FinishedRow, 'by'>) => r.by === 'coordinator'

/** The rows a filter keeps, in their order. */
export function filterRows<R extends Pick<FinishedRow, 'by'>>(rows: readonly R[], f: FinishedFilter): R[] {
  return f === 'all' ? [...rows] : rows.filter((r) => byCoordinator(r) === (f === 'coordinators'))
}

/** A row's key, what it links and names: its ticket, or the decision or proposal it is on. */
export function rowKey(r: Pick<FinishedRow, 'ticket' | 'object' | 'read'>): string {
  return (r.read === 'decision.get' && r.object) || r.ticket || r.object || ''
}

/** Where a row opens: a decision's page, its ticket's, or a proposal's on no ticket. */
export function rowHref(r: Pick<FinishedRow, 'ticket' | 'object' | 'read'>): string {
  if (r.read === 'decision.get' && r.object) return `/d/${r.object}`
  return !r.ticket && r.read === 'proposal.get' && r.object ? `/p/${r.object}` : `/t/${r.ticket || r.object}`
}

/** Each guard a move passed, as Finished's line names it after "past". */
const PASSED: Record<string, string> = {
  full_column: 'the full column',
  open_waits: 'open waits',
  review: 'the review by someone else',
}

/** "the full column", "the full column and open waits". */
function passedWords(passed: readonly string[] | null | undefined): string {
  const xs = (passed ?? []).map((p) => PASSED[p] ?? p)
  return xs.length > 1 ? `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}` : (xs[0] ?? '')
}

/**
 * A state's label as it reads mid-sentence or on a chip: its first letter
 * lowered when the next is lower case ("Won't fix" reads "won't fix"),
 * an acronym kept ("QA review" stays).
 */
export function midSentence(label: string): string {
  return /^[A-Z][a-z']/.test(label) ? label.charAt(0).toLowerCase() + label.slice(1) : label
}

/**
 * What happened, and why (BAT-D54 C's row): "Approved by review", or a
 * coordinator's act in words, its reason after a colon, as "Dropped: no
 * budget this quarter". A move past a guard names it ("Moved to in
 * progress past the full column"); an approved proposal names the move it
 * made ("Approved PA-P1, moving PA-9 to won't fix"), or else what it
 * approved ("Approved PA-P2: Set PA's focus: Now PA-3"). label names a state.
 */
export function actLine(r: Pick<FinishedRow, 'by' | 'act' | 'to' | 'reason' | 'object' | 'passed' | 'approved'> & { ticket?: string }, label: (state: string) => string = (s) => s): string {
  if (!byCoordinator(r)) return 'Approved by review'
  const to = (r.to && midSentence(label(r.to))) || 'another state'
  const past = passedWords(r.passed)
  const moved = `Moved to ${to}${past ? ` past ${past}` : ''}`
  const proposal = r.object ?? 'a proposal'
  const what: Record<string, string> = {
    dropped: 'Dropped',
    wont_fix: moved,
    moved,
    proposal_approved: r.ticket && r.to ? `Approved ${proposal}, moving ${r.ticket} to ${to}${past ? ` past ${past}` : ''}` : `Approved ${proposal}${r.approved ? `: ${r.approved}` : ''}`,
    proposal_denied: `Denied ${proposal}`,
    answered: 'Answered',
    question_answered: 'Answered a question',
    wait_cancelled: 'Cancelled a wait',
    wait_closed: 'Closed a wait',
    claim_broken: 'Broke the claim',
  }
  const head = what[r.act ?? ''] ?? 'Acted for you'
  return r.reason ? `${head}: ${r.reason}` : head
}

/** A coordinator's row's own undo, as the server offers it: Restore, Reopen, Override, or Open with none. */
export type ActUndo = { kind: 'restore'; to: string } | { kind: 'reopen' } | { kind: 'override' } | { kind: 'open' }

export function actUndo(r: Pick<FinishedRow, 'undo' | 'restore_to' | 'object'>): ActUndo {
  if (r.undo === 'restore' && r.restore_to) return { kind: 'restore', to: r.restore_to }
  if (r.undo === 'reopen') return { kind: 'reopen' }
  if (r.undo === 'override' && r.object) return { kind: 'override' }
  return { kind: 'open' }
}

/** The bar's note when coordinators' acts are among the rows picked: Send back takes the approved tickets alone. */
export function pickedNote(picked: readonly Pick<FinishedRow, 'by'>[]): string | undefined {
  const acts = picked.filter(byCoordinator).length
  if (acts === 0) return undefined
  return `Send back moves approved tickets only: ${picked.length - acts} of the ${picked.length} picked. A coordinator’s act has its own undo on its row.`
}
