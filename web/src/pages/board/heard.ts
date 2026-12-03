import { keys as cacheKeys } from '../../api/queries'
import type { FeedEvent } from '../../api/types'
import { claimKey } from '../ticket/HoldLine'

/**
 * The reads a batch of one workspace's board events makes stale: the config
 * on a config change, each ticket an event names, and that ticket's claim on
 * a claim taken, renewed away, released, taken over or broken, which the open
 * peek reads for whom a question starts at (R306).
 */
export function heardReads(events: readonly FeedEvent[], ws: string): string[] {
  const out = new Set<string>()
  if (events.some((e) => e.type.startsWith('config.'))) out.add(cacheKeys.config(ws))
  for (const e of events)
    for (const k of e.tickets ?? []) {
      out.add(cacheKeys.ticket(k))
      if (e.type.startsWith('claim.')) out.add(claimKey(k))
    }
  return [...out]
}
