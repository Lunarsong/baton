// What agents decided without the viewer and recorded (decision.record_own;
// BAT-185): the lists of them, by agent, and what is said of each. They
// stand by themselves, so nothing here is among what waits on the viewer.
import type { DecisionAnswerBatchResult, DecisionRow, DecisionView } from '../api/types'
import { guard } from './guard'
import { shortDate } from './format'

const saysWaits = guard('ui_own_waits', 'an agent’s record that waits for the viewer, its kind closed to agents since, is said to stand by itself')

const DAY = 86_400_000

/** A card shows its lines at once up to this many; past it, they fold behind its head. */
export const OWN_OPEN = 5

/** Whether an agent's record waits for a person: agents may no longer answer its kind, so it stands no longer by itself. */
export const ownWaits = (r: Pick<DecisionRow, 'own_record'>): boolean => !r.own_record?.stands_at && !saysWaits.off()

export interface OwnGroup {
  agent: string
  rows: DecisionRow[]
}

/** One group for each agent, the one that recorded last first; in each, what waits for a person, then the newest. */
export function ownGroups(rows: readonly DecisionRow[]): OwnGroup[] {
  const by = new Map<string, DecisionRow[]>()
  for (const r of [...rows].sort((a, b) => b.raised_at - a.raised_at || (a.key < b.key ? 1 : -1))) by.set(r.raised_by, [...(by.get(r.raised_by) ?? []), r])
  return [...by].map(([agent, rs]) => ({ agent, rows: [...rs.filter(ownWaits), ...rs.filter((r) => !ownWaits(r))] }))
}

/** What a card's head says of whether anything is asked: what waits for the viewer, if any, and when the rest stand. */
export function ownWords(rows: readonly DecisionRow[]): { waits: string; stands: string } {
  const waiting = rows.filter(ownWaits)
  const rest = rows.filter((r) => !ownWaits(r))
  const waits = waiting.length ? `${waiting.length === rows.length && rows.length > 1 ? 'All wait' : waiting.length === 1 ? (rows.length === 1 ? 'It waits' : '1 waits') : `${waiting.length} wait`} for you: agents may no longer decide this kind.` : ''
  if (!rest.length) return { waits, stands: '' }
  const days = new Set(rest.map((r) => Math.round((r.own_record!.stands_at! - r.raised_at) / DAY)))
  const n = [...days][0]
  const when = days.size > 1 ? (rest.length > 1 ? 'on the day it says' : '') : n > 0 ? `after ${n} ${n === 1 ? 'day' : 'days'}` : 'within a day'
  return { waits, stands: `${waits ? '' : 'Nothing waits on you. '}${rest.length > 1 ? (waits ? 'Each of the others stands' : 'Each stands') : waits ? 'The other stands' : 'It stands'} by itself ${when}.` }
}

/** A line's small print: "PA-8 · pull request 52 · stands on 2 Jan". */
export function ownLine(r: DecisionRow, now: number): string {
  const at = r.own_record?.stands_at
  return [r.ticket, r.own_record?.source, ownWaits(r) ? 'waits for you' : at ? `stands on ${shortDate(at, now)}` : ''].filter(Boolean).join(' · ')
}

/** What a change does, and does not, and who is told. */
export function changeNote(r: Pick<DecisionRow, 'ticket' | 'raised_by'>): string {
  return `Your words take its place${r.ticket ? ` on ${r.ticket}` : ''}, and ${r.raised_by} is told. It undoes nothing by itself: work already done stays until someone changes it.`
}

/** Whether a decision is an agent's record of its own, not yet confirmed, changed or stood: only the record operations write a source, and decision.record is a person's. */
export const ownDecision = (d: Pick<DecisionView, 'source' | 'ratification' | 'raised'>): boolean => !!d.source && d.raised.by.kind === 'agent' && d.ratification === 'pending'

/** What its own page says of it first: who decided it, and whether it waits for anyone. */
export function ownLead(d: Pick<DecisionView, 'human_only' | 'raised' | 'ratification_due' | 'ratified_by'>, confirms: boolean, now: number): string {
  const by = d.raised.by.handle ?? 'An agent'
  const whom = confirms ? 'you' : d.ratified_by?.startsWith('role:') ? `role ${d.ratified_by.slice(5)}` : d.ratified_by || 'a person'
  if (d.human_only) return `${by} decided this without asking. Agents may no longer decide this kind, so it waits for ${whom}.`
  return `${by} decided this without asking. Nothing waits on ${whom}: it stands by itself${d.ratification_due ? ` on ${shortDate(d.ratification_due, now)}` : ''}.`
}

/** What confirming several did not do, by decision, from the replies in the order sent. */
export function notConfirmed(keys: readonly string[], results: readonly (DecisionAnswerBatchResult | undefined)[]): Record<string, string> {
  const out: Record<string, string> = {}
  keys.forEach((k, i) => {
    const r = results[i]
    if (r && r.status >= 200 && r.status < 300) return
    out[k] = r?.problem?.code === 'version_conflict' ? 'It changed since you read it. Look again, then confirm it.' : r?.problem?.code === 'decision_closed' ? 'It was settled since you read it.' : [r?.problem?.detail, r?.problem?.fix].filter(Boolean).join(' ') || 'The server gave no answer for it.'
  })
  return out
}
