// What agents decided without the viewer and recorded (decision.record_own;
// BAT-185): the lists of them, by agent, and what is said of each. They
// stand by themselves, so nothing here is among what waits on the viewer.
import type { DecisionAnswerBatchResult, DecisionRow, DecisionView } from '../api/types'
import { guard } from './guard'
import { shortDate } from './format'

const saysWaits = guard('ui_own_waits', 'an agent’s record that waits for the viewer, its kind closed to agents since, is said to stand by itself')

const lasts = guard('ui_own_lasts', 'a decision an agent made without asking reads as one it asked itself, once it is confirmed, changed or stands')

const DAY = 86_400_000

/** A card shows its lines at once up to this many; past it, they fold behind its head. */
export const OWN_OPEN = 5

/** Whether an agent's record waits for a person: agents may no longer answer its kind, so it stands no longer by itself. */
export const ownWaits = (r: Pick<DecisionRow | DecisionView, 'own_record'>): boolean => !r.own_record?.stands_at && !saysWaits.off()

/** The day it stands, "2 Jan": days away, so the year goes without saying. */
const standsOn = (r: Pick<DecisionRow | DecisionView, 'own_record'>): string => {
  const at = r.own_record?.stands_at ?? 0
  return shortDate(at, at)
}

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
  const waits = waiting.length ? `${waiting.length === rows.length && rows.length > 1 ? 'All wait' : waiting.length === 1 ? (rows.length === 1 ? 'It waits' : '1 waits') : `${waiting.length} wait`} for you: ${waiting.length > 1 ? 'none of them stands by itself' : 'it does not stand by itself'}.` : ''
  if (!rest.length) return { waits, stands: '' }
  const days = new Set(rest.map((r) => Math.round((r.own_record!.stands_at! - r.raised_at) / DAY)))
  const n = [...days][0]
  const when = days.size > 1 ? (rest.length > 1 ? 'on the day it says' : '') : n > 0 ? `after ${n} ${n === 1 ? 'day' : 'days'}` : 'within a day'
  return { waits, stands: `${waits ? '' : 'Nothing waits on you. '}${rest.length > 1 ? (waits ? 'Each of the others stands' : 'Each stands') : waits ? 'The other stands' : 'It stands'} by itself ${when}.` }
}

/** A line's small print: "PA-8 · pull request 52 · stands on 2 Jan". */
export function ownLine(r: DecisionRow): string {
  return [r.ticket, r.own_record?.source, ownWaits(r) ? 'waits for you' : `stands on ${standsOn(r)}`].filter(Boolean).join(' · ')
}

/** What a change does, and does not, and who is told. */
export function changeNote(r: Pick<DecisionRow, 'ticket' | 'raised_by'>): string {
  return `Your words take its place${r.ticket ? ` on ${r.ticket}` : ''}, and ${r.raised_by} is told. It undoes nothing by itself: work already done stays until someone changes it.`
}

/** Whether a decision is an agent's record of its own, not yet confirmed, changed or stood. */
export const ownDecision = (d: Pick<DecisionView, 'own_record'>): boolean => !!d.own_record

/** Whether an agent made the decision without asking, for good: only a record has a source, and a person's is raised by a person. */
export const agentsOwn = (d: Pick<DecisionView, 'source' | 'raised' | 'own_record'>): boolean => ownDecision(d) || (!!d.source && d.raised.by.kind === 'agent' && !lasts.off())

/** What became of an agent's record, in its page's badge: the ratification in the words its page uses. */
export const OWN_ENDS: Record<string, string> = { ratified: 'confirmed', overridden: 'changed', stood: 'stood, never confirmed' }

/** What an answer to an agent's record did, in the words of its page's buttons: the agent's own, then a person's. */
export const OWN_ANSWERS: Record<string, string> = { other: 'decided without asking', ratify: 'confirmed', override: 'changed' }

/** Who confirms it, and what happens if nobody does. */
export function ownConfirms(d: Pick<DecisionView, 'own_record' | 'ratified_by'>, when: (at: number) => string): string {
  const who = d.ratified_by?.startsWith('role:') ? `Role ${d.ratified_by.slice(5)}` : d.ratified_by || 'A person'
  if (!d.own_record) return `${who}.`
  return ownWaits(d) ? `${who}. It waits for them: it does not stand by itself.` : `${who}. If nobody confirms or changes it by ${when(d.own_record.stands_at ?? 0)}, it stands.`
}

/** What its own page says of it first: who decided it, unless its card is there to say so, and whether it waits for anyone. */
export function ownLead(d: Pick<DecisionView, 'own_record' | 'raised' | 'ratified_by'>, confirms: boolean, card: boolean): string {
  const by = card ? '' : `${d.raised.by.handle ?? 'An agent'} decided this without asking. `
  const whom = confirms ? 'you' : d.ratified_by?.startsWith('role:') ? `role ${d.ratified_by.slice(5)}` : d.ratified_by || 'a person'
  if (ownWaits(d)) return `${by}It waits for ${whom}: it does not stand by itself.`
  return `${by}Nothing waits on ${whom}: it stands by itself on ${standsOn(d)}.`
}

/** What a person reads when one was answered since they read it, on Confirm or, their words kept, on a change; '' for any other refusal, whose own words say it. */
export function changedSince(code: string | undefined, change = false): string {
  if (code === 'version_conflict') return `It changed since you read it. ${change ? 'Your words are kept: open it to see what stands now.' : 'Look again, then confirm it.'}`
  return code === 'decision_closed' ? 'It was settled since you read it.' : ''
}

/** What confirming several did not do, by decision, from the replies in the order sent. */
export function notConfirmed(keys: readonly string[], results: readonly (DecisionAnswerBatchResult | undefined)[]): Record<string, string> {
  const out: Record<string, string> = {}
  keys.forEach((k, i) => {
    const r = results[i]
    if (r && r.status >= 200 && r.status < 300) return
    out[k] = changedSince(r?.problem?.code) || [r?.problem?.detail, r?.problem?.fix].filter(Boolean).join(' ') || 'The server gave no answer for it.'
  })
  return out
}
