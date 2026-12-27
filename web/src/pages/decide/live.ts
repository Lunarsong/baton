// Who is looking, and the live feed of decision events (appendix C5): a
// card is marked at once when its decision is amended or answered by
// someone else, and the queue and the decision's page read again.
import { useEffect, useRef, useState } from 'react'
import { ApiError } from '../../api/client'
import { useMembers } from '../../api/queries'
import type { FeedEvent, MemberView } from '../../api/types'
import type { Viewer } from '../../lib/decisions'
import { stopOnPageHide, watchNetwork, type FeedStatus } from '../../lib/feed'
import { ListFeed } from '../../lib/listFeed'
import { openEventStream, readEventList } from '../../lib/stream'
import { useSession } from '../../session'
import { memberGroups } from '../../ui/picker/groups'
import type { PickerGroup } from '../../ui/picker/types'

/** The signed-in human as the decision rules read them, in a workspace. */
export function useViewer(ws: string | undefined): Viewer {
  const { me, membership } = useSession()
  const m = membership(ws)
  return { handle: me?.person.handle ?? '', human: true, access: m?.access, roles: m?.roles ?? [] }
}

/** Whom a decision may be handed to, as the grouped picker draws them: Agents, People and Roles of members who can write (BAT-226). */
export function delegateGroups(members: readonly MemberView[]): PickerGroup[] {
  return memberGroups(members, { canHold: (m) => m.access !== 'viewer' })
}

/** Whom a decision in ws may be delegated to: delegateGroups of its members. */
export function useDelegates(ws: string | undefined): PickerGroup[] {
  const members = useMembers(ws)
  return delegateGroups(members.data?.members ?? [])
}

/**
 * Follows decision.* events in each workspace named (the first three) and
 * hands each workspace's events on: one stream over them, falling back to
 * event.list's long-poll (ruling 14). from is the sequence the page was read
 * at (a single workspace), null for "from now", or undefined while the
 * page's read is still on its way.
 */
export function useDecisionFeed(workspaces: string[], onEvents: (ws: string, es: FeedEvent[]) => void, from: number | null | undefined): FeedStatus {
  const [status, setStatus] = useState<FeedStatus>({ state: 'connecting' })
  const cb = useRef(onEvents)
  cb.current = onEvents
  // The first three named, in the order given (the caller puts first the
  // workspaces it must hear).
  const list = [...new Set(workspaces)].slice(0, 3).sort().join(',')
  // The sequence a single workspace's page was read at, when it has one.
  const fromRef = useRef(from)
  if (fromRef.current === undefined) fromRef.current = from
  const started = from !== undefined

  // Nothing to follow: settled, not "Connecting…" for ever (round 3, R3-32).
  useEffect(() => {
    if (!list) setStatus({ state: 'idle' })
  }, [list])

  useEffect(() => {
    if (!list || !started) return
    const names = list.split(',')
    // From the page's sequence (one workspace), else from every head now:
    // earlier events are in what the page read.
    const from = fromRef.current
    const only = names.length === 1 ? names[0] : undefined
    const f = new ListFeed({
      ws: only,
      after: typeof from === 'number' && names.length === 1 ? `${names[0]}:${from}` : '',
      read: (after, signal, short) => readEventList(after, short, { limit: 200, types: ['decision.*'] }, signal),
      open: (after, resume, signal) => openEventStream(after, resume, { limit: 200, types: ['decision.*'] }, signal),
      onEvents: (es) => {
        for (const ws of names) {
          const own = es.filter((e) => e.workspace === ws)
          if (own.length > 0) cb.current(ws, own)
        }
      },
      onStatus: setStatus,
      fatal: (e) => e instanceof ApiError && (e.status === 401 || (!!only && e.status === 404)),
    })
    void f.run()
    const stops = [stopOnPageHide(f), watchNetwork(f)]
    return () => {
      for (const s of stops) s()
      f.stop()
    }
  }, [list, started])

  return status
}
