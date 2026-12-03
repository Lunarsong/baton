// How many entries each of the activity's chips shows, and the questions
// answered for At a glance (the owner's report F3), from the current-state
// view's entry_counts: the ticket's read, which the page reads again once
// for each batch of its live events, carries them, so they cost no read of
// their own (R375). Each chip counts its own types in every state
// (Questions holds the answers too, so its count is what choosing it
// shows). A count not yet read is undefined, which the chips show as "–".
import type { components } from '../../api/schema'
import { ACTIVITY_CHIPS } from '../../lib/entries'
import type { ChipCounts } from './Stream'

export interface EntryCounts {
  chips: ChipCounts
  answered?: number
}

const NONE: EntryCounts = { chips: {} }

/** The chips' counts and the questions answered, from the view's entry_counts. */
export function entryCounts(ec: components['schemas']['EntryCounts'] | undefined): EntryCounts {
  if (!ec) return NONE
  const by = ec.by_type ?? {}
  const chips = ACTIVITY_CHIPS.filter((c) => c.types.length > 0)
  return { chips: Object.fromEntries(chips.map((c) => [c.id, c.types.reduce((n, t) => n + (by[t] ?? 0), 0)])) as ChipCounts, answered: ec.answered }
}
