// The arcs screens' reads (arcs plan section 6), each under one cache key so
// a write or a feed event can invalidate it by name. Every arc's rollup,
// parent and last change come from ticket.get, six at a time, since no list
// carries them (B2-G2); the viewer's arcs level from the session's
// membership (R257 G1); the focus's versions from focus.get's history.
import { useEffect, useMemo, useRef, useState } from 'react'
import { api, ApiError, call } from '../../api/client'
import type { CurrentApproval, FeedEvent, WaitBrief } from '../../api/types'
import { fetching, invalidate, useApi } from '../../api/useApi'
import { stopOnPageHide, watchNetwork, type FeedStatus } from '../../lib/feed'
import { ListFeed } from '../../lib/listFeed'
import { openEventStream } from '../../lib/stream'
import { ARC_ASK_UNREAD, arcAsk, onePerson, type ArcAsk } from '../../lib/arcApproval'
import { hasNone, type PlanTally } from '../../lib/arcPage'
import { approvalOf, arcAbove, arcsLevel, arcWalk, arcWorkflowOf, listedLane, type ArcInfo, type ArcLook, type ArcsLevel, type Focus, type SinceSeen } from '../../lib/arcs'
import { keys as queryKeys } from '../../api/queries'
import { actorShort } from '../../lib/format'
import { bodyOf, draftOf, othersProposals } from '../../lib/focusDraft'
import { allPages, inBatches } from '../../lib/pages'
import { approvalWait } from '../../lib/review'
import { useSession } from '../../session'
import { useApprovalWait } from '../ticket/ApprovalCall'

export const arcKeys = {
  focus: (ws: string) => `focus.get:${ws}`,
  arcs: (ws: string) => `arcs.list:${ws}`,
  proposals: (ws: string) => `arcs.proposals:${ws}`,
  agents: (ws: string) => `arcs.agents:${ws}`,
}

export { inBatches }

export function readFocus(ws: string): Promise<Focus> {
  return call(() => api.GET('/v1/workspaces/{ws}/focus', { params: { path: { ws } } }))
}

export function useFocus(ws: string | undefined) {
  return useApi(ws ? arcKeys.focus(ws) : null, () => readFocus(ws!))
}

/** Why Put it in Now (or Next) saved nothing, in a person's words. */
export class FocusMoved extends Error {}

/**
 * Put it in Now (or Next), as Change focus saves: the whole focus at the
 * version read, the arc added to the lane and, for Now, taken out of Next
 * (R411). A stale version (409) reads the focus again and tries once more
 * on what it read, unless the arc is in Now or that lane by then, or Now
 * filled meanwhile; that, or a second 409, ends in a FocusMoved, in a
 * person's words (review 44). The focus version, and the arc's lane.
 */
export async function putArc(ws: string, key: string, lane: 'now' | 'next', f: Focus): Promise<{ version: number; lane: 'now' | 'next' }> {
  const save = async (f: Focus) => {
    const d = draftOf(f)
    const next = d.next.filter((a) => a !== key)
    const draft = lane === 'now' ? { ...d, now: [...d.now, { arc: key, at_least: 0, at_most: 0 }], next } : { ...d, next: [...next, key] }
    const r = await call(() => api.PUT('/v1/workspaces/{ws}/focus', { params: { path: { ws } }, body: bodyOf(draft, f.version) }))
    return { version: r.version, lane }
  }
  const stale = (e: unknown) => e instanceof ApiError && e.code === 'version_conflict'
  const not = `${key} isn’t in ${lane === 'now' ? 'Now' : 'Next'}`
  try {
    return await save(f)
  } catch (e) {
    if (!stale(e)) throw e
  }
  const fresh = await readFocus(ws)
  const is = listedLane(fresh, key)
  if (is === 'now' || is === lane) return { version: fresh.version, lane: is }
  const inNow = (fresh.now ?? []).length
  const max = fresh.now_max || 3
  if (lane === 'now' && inNow >= max) throw new FocusMoved(`${not}: Now filled while this saved (${inNow} of ${max}). Nothing was saved.`)
  try {
    return await save(fresh)
  } catch (e) {
    if (stale(e)) throw new FocusMoved(`${not}: the focus changed while this saved, and again as it tried once more. Nothing was saved, so try again.`)
    throw e
  }
}

export interface ArcsRead {
  arcs: ArcInfo[]
  /** The arc workflow's state labels, by state name. */
  labels: Record<string, string>
  type: string
  /** The list's sequence number: where the page's live feed starts. */
  asOf: number
}

/** Who holds a ticket now, and since when (the claim's start); the last holder when none does. */
export interface Hold {
  actor: string
  human: boolean
  takenAt: number
  live: boolean
}

/** The live claim on a ticket, else its last one, from ticket.snapshot (ClaimBrief.taken_at is the claim's start). */
export async function readHold(key: string): Promise<Hold | undefined> {
  const c = (await call(() => api.GET('/v1/tickets/{key}/snapshot', { params: { path: { key } } }))).claim
  const b = c.active ?? c.last
  return b ? { actor: b.actor, human: !!b.human, takenAt: b.taken_at, live: !!c.active } : undefined
}

/**
 * A plan before its approval, counted as the arc's page counts it (R114): every ticket under the arc that is
 * no arc of type, its live steps, and the open ones no ticket is made from (hasNone).
 */
export async function readPlanTally(ws: string, key: string, type: string): Promise<PlanTally> {
  const [items, kids] = await Promise.all([
    allPages((cursor?: string) => call(() => api.GET('/v1/tickets/{key}/items', { params: { path: { key }, query: { state: 'all', limit: 200, cursor } } })), 'items'),
    allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { parent: key, limit: 200, cursor } } })), 'tickets'),
  ])
  const steps = (items.items ?? []).filter((i) => i.state !== 'dropped')
  return { tickets: (kids.tickets ?? []).filter((c) => c.type !== type).length, steps: steps.length, none: steps.filter(hasNone).length }
}

/** A plan waiting on its approval: its tickets and live steps, and the planner who wrote it (the arc's last holder). */
async function readPlan(ws: string, key: string, type: string): Promise<PlanTally & { by?: string }> {
  const [tally, hold] = await Promise.all([readPlanTally(ws, key, type), readHold(key).catch(() => undefined)])
  return { ...tally, by: hold?.actor }
}

/** Every arc of the workspace, whatever its state, with its rollup, parent and last change. */
export async function readArcs(ws: string): Promise<ArcsRead> {
  const cfg = await call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws } } }))
  const type = cfg.config.arc_type || 'arc'
  const states = arcWorkflowOf(cfg).states ?? []
  const labels = Object.fromEntries(states.map((st) => [st.name, st.label || st.name]))
  const categories = Object.fromEntries(states.map((st) => [st.name, st.category]))
  const list = await allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { type, limit: 200, cursor } } })), 'tickets')
  const rows = list.tickets ?? []
  const get = (key: string, view?: 'current') => call(() => api.GET('/v1/tickets/{key}', { params: { path: { key }, query: view ? { view } : {} } }))
  // One that waits for approval is read with its waits: the person it waits on (BAT-245). A view cut for size gives up its rollup, which its own read has.
  const got = await inBatches(rows, 6, async (r) => {
    if (!approvalOf(states, r.state)) return get(r.key).catch(() => undefined)
    const g = await get(r.key, 'current').catch(() => undefined)
    return g?.current?.omitted?.arc ? { ...(await get(r.key).catch(() => g)), current: g.current } : g
  })
  const waiting = rows.filter((r) => approvalOf(states, r.state) === 'plan')
  const plans = new Map(await inBatches(waiting, 6, async (r) => [r.key, await readPlan(ws, r.key, type).catch(() => undefined)] as const))
  // A parent that isn't an arc is walked past, as the claim check walks (review 44): each such ticket's own parent, read
  // once, up to the server's 100 steps. When every parent is an arc, as is usual, nothing more is read.
  const isArc = new Set(rows.map((r) => r.key))
  const ups = new Map<string, string | undefined>()
  const notArc = (ps: (string | undefined)[]) => [...new Set(ps.filter((p): p is string => !!p && !isArc.has(p) && !ups.has(p)))]
  for (let todo = notArc(got.map((g) => g?.ticket.parent)), steps = 0; todo.length && steps < 100; steps++) {
    const read = await inBatches(todo, 6, (k) => call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: k } } })).then((g) => g.ticket.parent, () => undefined))
    todo.forEach((k, i) => ups.set(k, read[i]))
    todo = notArc(read)
  }
  const arcs = rows.map((r, i): ArcInfo => {
    const g = got[i]
    return {
      key: r.key,
      title: g?.ticket.title ?? r.title,
      state: r.state,
      category: g?.ticket.category ?? categories[r.state] ?? 'backlog',
      createdBy: r.created_by ? { handle: actorShort(r.created_by), kind: r.created_by.kind ?? 'human' } : undefined,
      parent: g?.ticket.parent,
      above: arcAbove(g?.ticket.parent, (k) => isArc.has(k), (k) => ups.get(k)),
      changedAt: g?.ticket.changed.at,
      rollup: g?.rollup,
      owedByMe: r.owed_by_me,
      approval: approvalOf(states, r.state),
      waitsOn: onePerson(approvalWait(g?.current)?.owed_by),
      held: !!r.holder,
      plan: plans.get(r.key),
      finished: r.state_entered_at ? { at: r.state_entered_at, by: r.state_entered_by?.handle } : undefined,
      since: g?.since_seen,
    }
  })
  return { arcs, labels, type, asOf: list.as_of_seq }
}

/** An arc's tickets' states, by key, for the tip of what changed since the viewer looked (R410); under the arcs list's key, so its feed reads them again. */
export function useArcKidStates(ws: string, arc: string) {
  return useApi(`${arcKeys.arcs(ws)}:kids:${arc}`, async () => {
    const list = await allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { parent: arc, limit: 200, cursor } } })), 'tickets')
    return new Map((list.tickets ?? []).map((r) => [r.key, r.state] as const))
  })
}

/**
 * The arc page's look (R410). What changed since the viewer's last look, as
 * the page's first read of the arc said, is kept for the visit: the marker
 * moves at once, so later reads count only newer changes. The look itself is
 * read_marker.set (scope ticket) to that read's read_seq, once per arc
 * opened, for a person (an agent's read has no read_seq). The arc's read and
 * the Arcs page's list are read again after it, so neither shows the count
 * from before the look.
 *
 * The look takes only a read that arrived during the visit, which began at
 * `from` (useShownSince): the arc's read stays in the cache, trusted for
 * TRUST_FEED, so the one shown when the page opens again may be the
 * previous visit's, taken just after that look. While the read shown is
 * older than the visit, the look waits for a newer one: the read under way,
 * as the page's own read starts one once the cached read is no longer
 * trusted, or else one more read of the arc.
 */
export function useArcLook(ws: string | undefined, key: string | undefined, read: { data?: ArcLook; at?: number; loading: boolean; reload: () => Promise<void> } | undefined, from: number): SinceSeen | undefined {
  const [look, setLook] = useState<{ key: string; from: number; since?: SinceSeen }>()
  const forced = useRef<string>(undefined)
  const seen = look?.key === key && look?.from === from
  const got = read?.data
  const fresh = read?.at !== undefined && read.at >= from
  const loading = !!read?.loading
  const reload = read?.reload
  useEffect(() => {
    if (!ws || !key || !got || seen) return
    if (!fresh) {
      const visit = `${key}@${from}`
      if (!loading && reload && forced.current !== visit) {
        forced.current = visit
        if (!fetching(queryKeys.ticket(key))) void reload()
      }
      return
    }
    setLook({ key, from, since: got.since_seen })
    const seq = got.read_seq
    if (seq === undefined) return
    call(() => api.POST('/v1/read-markers', { body: { scope: 'ticket', workspace: ws, ticket: key, seq } }))
      .then(() => {
        invalidate(queryKeys.ticket(key))
        invalidate(arcKeys.arcs(ws))
      })
      .catch(() => undefined)
  }, [ws, key, got, seen, fresh, loading, reload, from])
  return seen ? look?.since : undefined
}

/** When the page began showing key (ms), reset as key changes: a read that arrived since is the visit's own (useArcLook). */
export function useShownSince(key: string | undefined): number {
  const [shown, setShown] = useState(() => ({ key, from: Date.now() }))
  if (shown.key === key) return shown.from
  const next = { key, from: Date.now() }
  setShown(next)
  return next.from
}

export function useArcs(ws: string | undefined) {
  return useApi(ws ? arcKeys.arcs(ws) : null, () => readArcs(ws!))
}

/**
 * The walk up from arc key, whose parent is parent, that the arc page's
 * placeOf and countsIn take (arcWalk), as Every arc's and the claim check's
 * do: by each arc's nearest arc above, past a parent that isn't an arc. The
 * arcs list is read only when the walk goes past the parent: the focus
 * places neither the arc itself nor its parent. Until the list is read, read
 * is false and the walk ends at the parent; failed says it could not be.
 */
export function useArcWalk(key: string, parent: string | undefined, ws: string, focus: Focus | undefined): { walk: (k: string) => string | undefined; read: boolean; failed: boolean } {
  const own = [...(focus?.now ?? []), ...(focus?.next ?? []), ...(focus?.paused ?? [])].some((r) => r.arc === key)
  const far = !!focus?.version && !!parent && !own && !listedLane(focus, parent)
  const { data: arcs, error } = useArcs(far ? ws : undefined)
  const walk = useMemo(() => arcWalk(new Map((arcs?.arcs ?? []).map((a) => [a.key, a])), key, parent), [arcs, key, parent])
  return { walk, read: !far || !!arcs, failed: far && !arcs && error !== undefined }
}

/**
 * The page's live feed, as the board's: one stream from the arcs list's
 * sequence number, falling back to event.list's long-poll (ruling 14). Any
 * event of the workspace reads the page's parts again, once a second at most.
 * A page with a scope (the arc page) reads again only for the events it
 * touches, its own keys beside these, and then calls its onMove.
 */
export interface FeedScope {
  touches: (e: FeedEvent) => boolean
  keys: string[]
  onMove: () => void
}

export function useArcsFeed(ws: string, asOf: number | undefined, scope?: FeedScope): FeedStatus {
  const [status, setStatus] = useState<FeedStatus>({ state: 'connecting' })
  const scoped = useRef(scope)
  scoped.current = scope
  useEffect(() => {
    if (asOf === undefined) return
    let timer: ReturnType<typeof setTimeout> | undefined
    const again = () => {
      if (timer) return
      timer = setTimeout(() => {
        timer = undefined
        for (const k of [arcKeys.focus(ws), arcKeys.arcs(ws), arcKeys.agents(ws), arcKeys.proposals(ws), ...(scoped.current?.keys ?? [])]) invalidate(k)
        scoped.current?.onMove()
      }, 1000)
    }
    const f = new ListFeed({
      after: `${ws}:${asOf}`,
      read: (after, signal, short) => call(() => api.GET('/v1/events', { params: { query: { ...(after ? { after } : {}), wait: short ? 1 : 25, limit: 500 } }, signal })),
      open: (after, resume, signal) => openEventStream(after, resume, { limit: 500 }, signal),
      onEvents: (all: FeedEvent[]) => {
        const touches = scoped.current?.touches ?? (() => true)
        if (all.some((e) => e.workspace === ws && touches(e))) again()
      },
      onReset: again,
      onStatus: setStatus,
      fatal: (e) => e instanceof ApiError && [401, 403, 404].includes(e.status),
    })
    void f.run()
    const unlisten = stopOnPageHide(f)
    const unwatch = watchNetwork(f)
    return () => {
      unlisten()
      unwatch()
      f.stop()
      clearTimeout(timer)
    }
    // The feed starts once per workspace, at the first read's sequence number.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ws, asOf === undefined])
  return status
}

/** An open approval as a project's page has it: its part of the current view, and its wait, which is read whole when the view was cut. */
export interface ArcApprovalRead {
  approval?: CurrentApproval
  wait?: WaitBrief
}

/**
 * Whom a project's open approval waits on for the viewer (arcAsk), the
 * approval itself, and its read again; none while nothing waits for approval.
 */
export function useArcAsk(key: string, ws: string, { approval, wait }: ArcApprovalRead): { ask?: ArcAsk; w?: Pick<CurrentApproval, 'owed_by' | 'shared' | 'leanings'>; reload: () => Promise<void> } {
  const { me, membership } = useSession()
  const m = membership(ws)
  const { w, reload } = useApprovalWait(key, wait?.id, approval)
  const ask = w ? arcAsk(w, me?.person.handle ?? '', m?.roles ?? [], arcsLevel(m?.access, m?.arcs) === 'edit') : wait ? ARC_ASK_UNREAD : undefined
  return { ask, w, reload }
}

/** The viewer's arcs level in a workspace, from the session's membership (R257 G1): an admin's edit, else its arcs (BAT-D40). */
export function useArcsLevel(ws: string | undefined): ArcsLevel {
  const m = useSession().membership(ws)
  return arcsLevel(m?.access, m?.arcs)
}

/** A focus proposal waiting in the workspace for the viewer to approve, the oldest first: never their own (R262). */
export function useFocusProposals(ws: string | undefined, enabled: boolean) {
  const handle = useSession().me?.person.handle
  return useApi(ws && enabled ? arcKeys.proposals(ws) : null, () =>
    call(() => api.GET('/v1/proposals', { params: { query: { workspace: ws!, state: 'pending', limit: 50 } } })).then((r) => othersProposals(r.proposals, handle).filter((p) => p.operation === 'focus.change')),
  )
}

/** One holding in Agents now: a board card held, or an arc a planner holds while it shapes it. */
export interface Holding {
  key: string
  title: string
  actor: string
  human: boolean
  /** The claim's start, when its snapshot was read. */
  since?: number
  /** The card's arc; absent for loose work and for an arc held itself. */
  arc?: string
  paused?: boolean
  /** An arc held itself: a planner shaping it. */
  shaping?: boolean
  /** A card's holder as the board reads it: where, whose agent, and the lease (BAT-156); absent for an arc held itself. */
  host?: string
  responsible?: string
  lease?: { expiresAt: number; leaseS: number; notRenewing?: boolean }
}

export interface AgentsRead {
  holdings: Holding[]
  /** Ready tickets with no arc, from the board's ready columns. */
  looseReady: number
  /** Agents holding loose work. */
  looseAgents: number
}

/**
 * Who holds what now: the board's held cards and the arcs held themselves
 * (a planner shaping; the board never shows an arc), an agent's first, each
 * with its claim's start from its snapshot, six at a time. And the loose
 * row's counts from the same board read.
 */
export function useAgentsNow(ws: string | undefined, arcs: readonly ArcInfo[] | undefined) {
  const heldArcs = (arcs ?? []).filter((a) => a.held)
  return useApi(ws && arcs ? `${arcKeys.agents(ws)}:${heldArcs.map((a) => a.key).join(',')}` : null, async (): Promise<AgentsRead> => {
    const b = await call(() => api.GET('/v1/workspaces/{ws}/board', { params: { path: { ws: ws! } } }))
    const cards = (b.columns ?? []).flatMap((c) => c.cards ?? [])
    const ready = (b.columns ?? []).filter((c) => c.category === 'ready').flatMap((c) => c.cards ?? [])
    const fromCards: Holding[] = cards.flatMap((c) =>
      c.holder
        ? [
            {
              key: c.key,
              title: c.title,
              actor: c.holder.actor,
              human: !!c.holder.human,
              arc: c.arc,
              paused: c.paused,
              host: c.holder.host_label || undefined,
              responsible: c.holder.responsible || undefined,
              lease: { expiresAt: c.holder.expires_at, leaseS: c.holder.lease_s, notRenewing: c.holder.not_renewing },
            },
          ]
        : [],
    )
    const fromArcs = (await inBatches(heldArcs, 6, (a) => readHold(a.key).catch(() => undefined))).flatMap((h, i): Holding[] =>
      h?.live ? [{ key: heldArcs[i]!.key, title: heldArcs[i]!.title, actor: h.actor, human: h.human, since: h.takenAt, shaping: true }] : [],
    )
    const since = await inBatches(fromCards, 6, (c) => readHold(c.key).catch(() => undefined))
    const holdings = [...fromCards.map((c, i) => ({ ...c, since: since[i]?.live ? since[i]!.takenAt : undefined })), ...fromArcs]
    return {
      holdings: holdings.sort((x, y) => Number(x.human) - Number(y.human)),
      looseReady: ready.filter((c) => !c.arc && !c.paused && !c.holder).length,
      looseAgents: new Set(fromCards.filter((c) => !c.arc && !c.human).map((c) => c.actor)).size,
    }
  })
}
