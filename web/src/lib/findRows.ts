// The find step's the Dashboard rows (find-step plan, section 9). An agent's
// merge or unmerge is a person's Check row with Undo…: merge.Check sends
// both as source merged, its code saying which (merged or unmerged), with
// the other ticket in target; a line of one agent's merges and unmerges
// has no code. A ticket a done fixer may have fixed is a fixed_by row with
// Close… and Not fixed: its ticket is the fixed one, its target the fixer
// and its object the fixed-by link. A ticket an agent filed as distinct
// from the person's is an FYI row, not_duplicate: its object is the ticket
// filed, its ticket the person's, and its words the agent's because, or
// the filed ticket's title.
import type { CheckRow } from '../api/types'

/** A merged row's way, by its code; undefined for any other row, and for a line, which has no code. */
export function mergedWay(r: Pick<CheckRow, 'source' | 'code'>): 'merge' | 'unmerge' | undefined {
  if (r.source !== 'merged') return undefined
  return r.code === 'unmerged' ? 'unmerge' : r.code === 'merged' ? 'merge' : undefined
}

/** Close…'s reason on a ticket a done fixer may have fixed: "Fixed by PA-7". */
export function fixedReason(fixer: string): string {
  return `Fixed by ${fixer}`
}

/** A not_duplicate row's words: "impl-2 filed it as distinct from your PA-12"; its key names the ticket filed. */
export function notDuplicateWords(r: Pick<CheckRow, 'actor' | 'ticket'>): string {
  return `${r.actor ?? 'An agent'} filed it as distinct from your ${r.ticket ?? 'ticket'}`
}
