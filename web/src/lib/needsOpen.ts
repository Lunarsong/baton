// The Dashboard's rows open in place (R471; bat9 ask 1 B): a decision's card, a
// question's ticket summary with the reply box, a ticket's summary with its
// actions, in the row under its title. What opens there, the row that opens
// after Send, where K and J go, and the Sent line's words. A project's plan
// or outcome, a focus change, a request and a proposal open their pages.
import type { OwedRow } from '../api/types'
import { arcApprovalState, arcRowHref } from './arcNeeds'

export type OpenKind = 'decision' | 'question' | 'ticket'

/** What a row opens in place, or undefined when its link opens its page. */
export function openKind(r: OwedRow): OpenKind | undefined {
  if (arcRowHref(r, arcApprovalState(r))) return undefined
  switch (r.kind) {
    case 'decision':
    case 'ratification':
      return r.object ? 'decision' : undefined
    case 'question':
      return r.ticket && r.object ? 'question' : undefined
    case 'approval':
    case 'review':
    case 'ticket':
    case 'role':
    case 'actor':
    case 'external':
    case 'items':
      return r.ticket ? 'ticket' : undefined
  }
  return undefined
}

/** The row that opens once `id` leaves: the next not leaving, else the one before, else none. */
export function nextAfter(order: readonly string[], id: string, leaving: ReadonlySet<string>): string | undefined {
  const i = order.indexOf(id)
  const after = order.slice(i + 1).find((x) => !leaving.has(x))
  if (after) return after
  return [...order.slice(0, Math.max(0, i))].reverse().find((x) => !leaving.has(x))
}

/** K and J: the row before or after `at`; with none, the last or the first; none past the ends. */
export function stepIn(order: readonly string[], at: string | undefined, dir: 1 | -1): string | undefined {
  if (!order.length) return undefined
  const i = at ? order.indexOf(at) : -1
  if (i < 0) return dir === 1 ? order[0] : order[order.length - 1]
  return order[i + dir]
}

/** "1 of 7": the row's place among the rows that open in place. */
export function placeOf(order: readonly string[], id: string): { n: number; of: number } | undefined {
  const i = order.indexOf(id)
  return i < 0 ? undefined : { n: i + 1, of: order.length }
}

export type SentOf =
  | { what: 'decision' | 'leaning'; key: string; chose: string; phase: 'waiting' | 'sending' | 'sent'; secs?: number }
  | { what: 'answer'; key: string; asker?: string; phase: 'sent' }

/**
 * What the Sent line says. A decision's answer and a leaning wait out the
 * undo window before they go, so Undo stops them, then say Sending until
 * the server has stored them, never Sent before; a question's answer is
 * stored at once, and Undo takes the question back to open.
 */
export function sentWords(s: SentOf): string {
  if (s.what === 'answer') return `Sent: your answer to ${whose(s.asker)} on ${s.key}. It left the list.`
  const on = s.what === 'leaning' ? `your leaning on ${s.key}` : s.key
  if (s.phase === 'waiting') return `Sending ${on} in ${Math.max(1, s.secs ?? 0)} s: ${s.chose}. It left the list.`
  if (s.phase === 'sending') return `Sending ${on} now: ${s.chose}. It left the list.`
  return `Sent: ${on}, ${s.chose}. It left the list.`
}

/** After a question's Undo: open again, and the answer written stays. */
export function undoneWords(s: { key: string; asker?: string }): string {
  const w = s.asker ? whose(s.asker) : 'The question'
  return `${w} on ${s.key} is open again; your answer stays on ${s.key}.`
}

function whose(asker: string | undefined): string {
  return asker ? `${asker}’s question` : 'the question'
}
