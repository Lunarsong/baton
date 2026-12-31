// What each event did, in a line, for the ticket page's activity. The
// identity line beside it comes from format.actorLine.
import type { FeedEvent } from '../api/types'
import { fieldLabel } from './format'
import { valueText } from './workflow'
import { SUMMARY_LABELS } from './summary'

type Data = Record<string, unknown>

function obj(v: unknown): Data {
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as Data) : {}
}

/** The fields an event set, as people read them: "head revision", "won’t fix reason". */
function names(v: unknown): string[] {
  return Object.keys(obj(v)).map((n) => fieldLabel(n).toLowerCase())
}

/** The proposal an approval's event names, its key (R82g), if any. */
export function eventProposal(e: FeedEvent): string | undefined {
  const k = obj(e.data).proposal
  return typeof k === 'string' && k ? k : undefined
}

/** "moved from In progress to In review", "changed title and labels", …; stateName names a ticket's state. */
export function describeEvent(e: FeedEvent, stateName: (key: string) => string = (k) => k): string {
  const d = obj(e.data)
  switch (e.type) {
    case 'ticket.created':
      return `created ${valueText(d.key) || 'the ticket'}${d.state ? ` in ${stateName(valueText(d.state))}` : ''}`
    case 'ticket.transitioned': {
      let s = `moved from ${stateName(valueText(d.from)) || '?'} to ${stateName(valueText(d.to)) || '?'}`
      // A move a human confirmed past the column's limit says so, as the WIP
      // dialog promised it would be recorded (round 3, R3-21).
      const wip = obj(d.confirmed_wip)
      if (typeof wip.limit === 'number') s += ` past its WIP limit (${typeof wip.count === 'number' ? wip.count : '?'} of ${wip.limit})`
      const set = names(d.fields)
      if (set.length) s += `, setting ${set.join(', ')}`
      if (typeof d.reason === 'string' && d.reason) s += `: “${d.reason}”`
      return s
    }
    case 'ticket.updated': {
      // The assignment a claim made of its claimer (R367, BAT-135).
      if (typeof d.claim === 'string' && d.claim) return 'became its assignee by claiming it'
      const set = obj(d.set)
      const parts = Object.keys(set).flatMap((k) => (k === 'fields' ? names(set.fields).map((f) => `field ${f}`) : [k]))
      if (parts.length === 0) return 'updated the ticket'
      if (parts.length === 1 && ['title', 'priority', 'type'].includes(parts[0])) return `set ${parts[0]} to “${valueText(set[parts[0]])}”`
      return `changed ${joinAnd(parts)}`
    }
    case 'summary.updated': {
      const changed = summaryChanges(e).map((c) => c.label.toLowerCase())
      return changed.length ? `edited the summary: ${joinAnd(changed)}` : 'edited the summary'
    }
    case 'entry.appended': {
      const entry = obj(d.entry ?? d)
      const type = valueText(entry.type) || 'entry'
      const num = valueText(entry.number)
      const what = type === 'handoff' ? 'a hand-off' : type === 'evidence' ? 'evidence' : `${/^[aeiou]/.test(type) ? 'an' : 'a'} ${type}`
      let s = `added ${what}${num ? ` ${num}` : ''}`
      if (typeof d.supersedes === 'string' && d.supersedes) s += `, superseding ${shortEntry(d.supersedes)}`
      return s
    }
    case 'entry.state_set': {
      const to = valueText(d.state ?? d.to)
      const num = valueText(d.number)
      const what = num || (e.object ? shortEntry(e.object) : 'an entry')
      // A question closed with its ticket, and opened again with it (R209).
      if (to === 'closed') return `closed ${what} with the ticket`
      if (to === 'open' && d.from === 'closed') return `opened ${what} again with the ticket`
      const verb = { resolved: 'resolved', declined: 'declined', withdrawn: 'withdrew', superseded: 'superseded', answered: 'accepted an answer to', current: 'restored' }[to] ?? `set ${to}`
      return `${verb} ${num || (e.object ? shortEntry(e.object) : 'an entry')}`
    }
    default:
      return e.type
  }
}

/** The summary fields a summary.updated event set, with their new text. */
export function summaryChanges(e: FeedEvent): { field: string; label: string; text: string }[] {
  const d = obj(e.data)
  // summary.updated holds the changed fields under set; ticket.created the
  // summary it was created with under summary.
  const src = obj(e.type === 'ticket.created' ? d.summary : (d.set ?? d.summary))
  const labels: Record<string, string> = { ...SUMMARY_LABELS, status_confidence: 'Status confidence', status_evidence: 'Status evidence' }
  return Object.keys(labels)
    .filter((k) => k in src)
    .map((k) => ({ field: k, label: labels[k], text: k === 'status_evidence' ? evidenceList(src[k]) : valueText(src[k]) }))
}

function evidenceList(v: unknown): string {
  return Array.isArray(v) ? v.map((r) => valueText(obj(r).url ?? obj(r).entry)).join(', ') : valueText(v)
}

function shortEntry(id: string): string {
  return id.length > 8 ? `e_…${id.slice(-4)}` : id
}

/**
 * The open waits a human moved a ticket past (Move anyway), as the blocked
 * dialog promised they would be recorded (round 3, R3-21): each decision by
 * its key, and how many other waits.
 */
export function skippedWaits(e: FeedEvent): { decisions: string[]; others: number } {
  const w = obj(e.data).confirmed_waits
  const waits = Array.isArray(w) ? w.map(obj) : []
  const decisions = waits.filter((x) => x.kind === 'decision' && typeof x.target === 'string' && x.target).map((x) => String(x.target))
  return { decisions, others: waits.length - decisions.length }
}

/** The guards a move passed without enforcing them, if any. */
export function pendingGuards(e: FeedEvent): string[] {
  const p = obj(e.data).pending_guards
  return Array.isArray(p) ? p.map(String) : []
}

function joinAnd(xs: string[]): string {
  if (xs.length <= 1) return xs.join('')
  return `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}
