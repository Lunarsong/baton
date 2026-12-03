// Finished (BAT-249): the Dashboard's tab of tickets an independent review
// approved for the viewer under Approve by review, newest first, grouped
// by day. It is never counted in the Dashboard's count; its tab shows the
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
  const head = 'Tickets an independent review approved for you, in every workspace where Approve by review is on.'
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
