// The ticket's own Fields missing notice (ticket-2d.html, "a remapped ticket
// with fields missing"): a workflow save mapped the ticket into a state that
// asks for fields it lacks. Who moved it, from which state and in which
// version come from the ticket's ticket.state_remapped entry; the fields are
// the ticket's present flags, so the notice goes once they are filled.
import type { FeedEvent } from '../api/types'
import { SUMMARY_LABELS, type SummaryField } from './summary'

/** "a, b and c". */
function listWords(xs: readonly string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}

/**
 * What the remap entry says: who saved the workflow, the state the ticket
 * left (its key, and its label when it had one), and the workflow's version.
 */
export type RemapEntry = { by: string; from: string; fromLabel?: string; version: number }

/**
 * The remap that put the ticket in its present state: the ticket's newest
 * move is a workflow save's map into that state. A move after it, or a map
 * into another state, means the notice no longer applies.
 */
export function lastRemap(events: readonly FeedEvent[], state: string): RemapEntry | undefined {
  for (let i = events.length - 1; i >= 0; i--) {
    const e = events[i]
    if (e.type === 'ticket.transitioned') return undefined
    if (e.type !== 'ticket.state_remapped') continue
    const d = (e.data ?? {}) as { from?: string; from_label?: string; to?: string; config_version?: number }
    if (d.to !== state || !d.from) return undefined
    return { by: e.actor?.handle || 'someone', from: d.from, ...(d.from_label ? { fromLabel: d.from_label } : {}), version: d.config_version ?? 0 }
  }
  return undefined
}

/** A missing field as the notice names it: a field by its name, a summary field by its label. */
function fieldName(f: string): string {
  if (f.startsWith('summary.')) {
    const k = f.slice('summary.'.length) as SummaryField
    return (SUMMARY_LABELS[k] ?? k).toLowerCase()
  }
  return f.replace(/^fields\./, '')
}

/**
 * The notice's first paragraph: "Review asks for head_revision and
 * verification, and PB-4 has neither. pat moved it here from QA when QA was
 * removed, in version 6 of the workflow." fromLabel is the state's present
 * name, undefined when the state the ticket left is no longer in the
 * workflow: then it is named by the label the remap entry kept, or by its
 * key when it had none.
 */
export function fieldsMissingWords(o: { key: string; stateLabel: string; missing: readonly string[]; remap: RemapEntry; fromLabel?: string }): string {
  const n = o.missing.length
  const lacks = n === 1 ? `${o.key} lacks it` : n === 2 ? `${o.key} has neither` : `${o.key} has none of them`
  const from = o.fromLabel ?? o.remap.fromLabel ?? o.remap.from
  const when = o.fromLabel === undefined ? ` when ${from} was removed,` : ''
  return `${o.stateLabel} asks for ${listWords(o.missing.map(fieldName))}, and ${lacks}. ${o.remap.by} moved it here from ${from}${when} in version ${o.remap.version} of the workflow.`
}
