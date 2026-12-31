// The reads pages share, each under one cache key, so that a write or a
// feed event can invalidate it by name (useApi's invalidate).
import { allPages } from '../lib/pages'
import { redactionsCounted } from '../lib/redacted'
import { useSession } from '../session'
import { ApiError, api, call, onRefusal, type CallOptions } from './client'
import type { AgentView, DecisionRow, NeedsSection, PersonView, WorkspaceSummary } from './types'
import { invalidate, prefetch, TRUST_FEED, TRUST_JUST_READ, TRUST_UNHEARD, useApi } from './useApi'

export const keys = {
  workspaces: 'workspace.list',
  workspace: (ws: string) => `workspace.get:${ws}`,
  config: (ws: string) => `config.get:${ws}`,
  members: (ws: string) => `member.list:${ws}`,
  ticket: (key: string) => `ticket.get:${key}`,
  summary: (key: string) => `summary.get:${key}`,
  activity: (key: string) => `event.read:ticket:${key}`,
  connections: (ws: string) => `connection.list:${ws}`,
  myConnections: 'connection.list:responsible=me',
  tokens: 'token.list',
  /** person.list, whole or for one workspace (person.list:PA); invalidate(keys.people) clears both. */
  people: 'person.list',
  agents: 'agent.list',
  workspaceGrants: 'workspace_grant.list',
  /** Team's reads of several workspaces' members, and every connection the caller may list. */
  team: 'team',
}

/**
 * A workspace archived while someone is in it (R364): its refusal reads
 * the workspace list again, so the switcher drops it.
 */
onRefusal((p) => {
  if (p.code === 'workspace_archived') invalidate(keys.workspaces)
})

/** Every workspace the caller sees: each page, followed to the last. */
export function useWorkspaces() {
  return useApi(keys.workspaces, liveWorkspaces)
}

const liveWorkspaces = () => allPages((cursor?: string) => call(() => api.GET('/v1/workspaces', { params: { query: { limit: 200, cursor } } })), 'workspaces')

/**
 * The archived workspaces (workspace.list archived=true; R364), an
 * operator's read: Server admin's Archived list, and an archived
 * workspace's own pages (R397). With read false it reads nothing.
 */
export function useArchivedWorkspaces(read = true) {
  return useApi(read ? `${keys.workspaces}:archived` : null, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/workspaces', { params: { query: { archived: true, limit: 200, cursor } } })), 'workspaces'),
  )
}

/**
 * The archived workspace ws, as a page of it shows it (R397): read only
 * for an operator, its only reader (R364), and only once the live list
 * is read and does not hold it. Invalidating keys.workspaces reads both
 * lists again, so a restore or an archive shows at once.
 */
export function useArchived(ws: string | undefined): WorkspaceSummary | undefined {
  const { me } = useSession()
  const operator = !!ws && !!me?.person.operator
  const live = useApi(operator ? keys.workspaces : null, liveWorkspaces)
  const read = operator && !!live.data && !(live.data.workspaces ?? []).some((w) => w.key === ws)
  const archived = useArchivedWorkspaces(read)
  return read ? archived.data?.workspaces?.find((w) => w.key === ws) : undefined
}

/**
 * A workspace.list row whole: workspace.get, which a cut row names, gives
 * the name and the caller's role labels uncut.
 */
export async function wholeWorkspace(row: WorkspaceSummary): Promise<WorkspaceSummary> {
  const { workspace: w } = await call(() => api.GET('/v1/workspaces/{ws}', { params: { path: { ws: row.key } } }))
  return { ...row, name: w.name, roles: w.membership?.roles ?? row.roles, roles_count: undefined, truncated: false }
}

/**
 * A workspace's config, read again at once after the page's own change to
 * it: trusted a minute, or for as long as trust says where the page's feed
 * invalidates it (the board's, TRUST_FEED; R385).
 */
export function useConfig(ws: string | undefined, trust = TRUST_UNHEARD) {
  return useApi(ws ? keys.config(ws) : null, () => call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws: ws! } } })), { trust })
}

/** Every member of a workspace: each page, followed to the last; trusted a minute, as no page hears member events (R385). */
export function useMembers(ws: string | undefined) {
  return useApi(
    ws ? keys.members(ws) : null,
    () => allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/members', { params: { path: { ws: ws! }, query: { limit: 200, cursor } } })), 'members'),
    { trust: TRUST_UNHEARD },
  )
}

/**
 * A workspace's connections as the caller may list them: every one for an
 * admin or an operator, else only those the caller answers for.
 */
export function useConnections(ws: string | undefined) {
  return useApi(ws ? keys.connections(ws) : null, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/connections', { params: { query: { workspace: ws!, limit: 200, cursor } } })), 'connections'),
  )
}

/**
 * Every member of each workspace named (Team's All, ruling R102): one
 * member.list per workspace, each followed to its last page, read together.
 * A workspace the caller may no longer read is left out, not a failure of
 * the whole list.
 */
export function useTeamMembers(wss: readonly string[] | null) {
  const sig = wss ? [...wss].sort().join(',') : null
  return useApi(sig === null ? null : `${keys.team}:members:${sig}`, async () => {
    const read = await Promise.allSettled(
      (wss ?? []).map(async (ws) => ({
        ws,
        page: await allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/members', { params: { path: { ws }, query: { limit: 200, cursor } } })), 'members'),
      })),
    )
    const got = read.flatMap((r) => (r.status === 'fulfilled' ? [r.value] : []))
    // Nothing read at all is a failure the page says, with Try again.
    if (wss?.length && got.length === 0 && read[0]?.status === 'rejected') throw read[0].reason
    return got.map(({ ws, page }) => ({ ws, members: page.members ?? [], page }))
  })
}

/** Every connection (connection.list) the caller may list, in every workspace. */
export function useAllConnections(enabled = true) {
  return useApi(enabled ? `${keys.team}:connections` : null, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/connections', { params: { query: { limit: 200, cursor } } })), 'connections'),
  )
}

/** One member whole: what a cut member.list row names. */
export async function getMember(ws: string, handle: string) {
  return (await call(() => api.GET('/v1/workspaces/{ws}/members/{handle}', { params: { path: { ws, handle } } }))).member
}

/**
 * Every person the caller may list (person.list): every one for an
 * operator, those in the caller's workspaces for an admin; with ws, only
 * that workspace's. Each page, followed to the last.
 */
export function usePeople(enabled = true, ws?: string) {
  return useApi(enabled ? (ws ? `${keys.people}:${ws}` : keys.people) : null, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/people', { params: { query: { limit: 200, cursor, ...(ws ? { workspace: ws } : {}) } } })), 'people'),
  )
}

/** Every agent the caller may list (agent.list), as usePeople. */
export function useAgents(enabled = true) {
  return useApi(enabled ? keys.agents : null, () => allPages((cursor?: string) => call(() => api.GET('/v1/agents', { params: { query: { limit: 200, cursor } } })), 'agents'))
}

/** A person.list row whole: person.get, which a cut row names. */
export async function wholePerson(p: PersonView): Promise<PersonView> {
  return (await call(() => api.GET('/v1/people/{handle}', { params: { path: { handle: p.handle } } }))).person
}

/** Reads Team's lists again: a write may have changed them whose answer its form did not see through. */
export function rereadTeam(...workspaces: string[]): void {
  for (const key of [keys.team, keys.people, keys.agents, ...workspaces.flatMap((ws) => [keys.members(ws), keys.connections(ws)])]) invalidate(key)
}

/**
 * Whether the server has an account of this kind by this name, asked at the
 * moment a form needs it: a list read when the form opened may still be on
 * its way, or be out of date.
 */
export async function hasAccount(kind: 'person' | 'agent', handle: string): Promise<boolean> {
  const params = { path: { handle } }
  try {
    if (kind === 'person') await call(() => api.GET('/v1/people/{handle}', { params }))
    else await call(() => api.GET('/v1/agents/{handle}', { params }))
    return true
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return false
    throw e
  }
}

/** An agent.list row whole: agent.get, which a cut row names. */
export async function wholeAgent(a: AgentView): Promise<AgentView> {
  return (await call(() => api.GET('/v1/agents/{handle}', { params: { path: { handle: a.handle } } }))).agent
}

/**
 * A ticket whole, its next moves, and its current-state view (slice 2a
 * plan, section 5): the summary, flags, last hand-off, open findings and
 * questions, latest evidence and activity counts. A component that mounts
 * it just after it arrived (the review step's, or the page after Next's
 * prefetch) is shown it without a new read; the ticket's page, whose feed
 * brings every event after the read's as_of_seq, trusts it for longer.
 */
export function useTicket(key: string | undefined, trust = TRUST_JUST_READ) {
  return useApi(key ? keys.ticket(key) : null, () => readTicket(key!), { trust })
}

function readTicket(key: string) {
  return call(() => api.GET('/v1/tickets/{key}', { params: { path: { key }, query: { full: true, view: 'current' } } }))
}

/** Starts useTicket's read of a ticket before its page opens (the review step's Next). */
export function prefetchTicket(key: string): void {
  prefetch(keys.ticket(key), () => readTicket(key))
}

/** A ticket's summary whole: the current-state view cuts its notes to 400 characters. */
/** A ticket's summary whole, with the read's refs: the attachments its text and evidence cite. */
export async function getSummary(key: string) {
  const r = await call(() => api.GET('/v1/tickets/{key}/summary', { params: { path: { key } } }))
  return { ...r.summary, refs: r.refs ?? [] }
}

/** One entry whole: its body, fields, why it collapsed, and who may move it. */
export async function getEntry(key: string, id: string) {
  return (await call(() => api.GET('/v1/tickets/{key}/entries/{id}', { params: { path: { key, id } } }))).entry
}

/**
 * The entries of a ticket written since one of its entries, in every
 * state, newest first, every page (entry.list's since): what may mark a
 * question answered, whether or not the stream has loaded them (R209 item 2).
 */
export async function entriesSince(key: string, id: string) {
  return (await allPages((cursor?: string) => call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key }, query: { since: id, state: 'all', limit: 200, cursor } } })), 'entries')).entries ?? []
}

/** A ticket's open questions, every page: what an entry's This answers… may close (R209 item 2). */
export async function openQuestions(key: string) {
  return (await allPages((cursor?: string) => call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key }, query: { type: ['question'], state: 'open', limit: 200, cursor } } })), 'entries')).entries ?? []
}

// Slice 2b: decisions. A decision's cache keys start "decision.get:<key>"
// (whole) and "decision.card:<key>" (view=card), so a write or a feed event
// on it invalidates both with invalidate(decisionKeys.of(key)).
export const decisionKeys = {
  whole: (key: string) => `decision.get:${key}`,
  card: (key: string) => `decision.card:${key}`,
  /** Matches every cached read of one decision. */
  of: (key: string) => (k: string) => k === `decision.get:${key}` || k === `decision.card:${key}`,
  list: (q: string) => `decision.list:${q}`,
}

export type DecisionListQuery = {
  waiting_on?: string
  /** With waiting_on: what they may still answer that is asked of someone else (R406). */
  others?: boolean
  /** With waiting_on: what agents decided without asking and recorded, which no ticket waits on (BAT-185). */
  own_records?: boolean
  workspace?: string
  urgency?: 'low' | 'normal' | 'high' | 'urgent'
  kind?: string
  state?: 'open' | 'delegated' | 'answered' | 'defaulted' | 'withdrawn' | 'moot'
  ticket?: string
  q?: string
  cursor?: string
  limit?: number
}

/** A decision whole: its answers verbatim, the chain, its waits. */
export function useDecision(key: string | undefined) {
  return useApi(key ? decisionKeys.whole(key) : null, () => call(() => api.GET('/v1/decisions/{key}', { params: { path: { key: key! } } })))
}

/** A decision's card (view=card): at most 8 KB, the question and options never cut. */
export function useDecisionCard(key: string | undefined) {
  return useApi(key ? decisionKeys.card(key) : null, () => call(() => api.GET('/v1/decisions/{key}', { params: { path: { key: key! }, query: { view: 'card' } } })))
}

export async function getDecision(key: string, card = false) {
  return call(() => api.GET('/v1/decisions/{key}', { params: { path: { key }, query: card ? { view: 'card' } : {} } }))
}

/** One page of decision.list; trust as useApi's (ms). */
export function useDecisionList(q: DecisionListQuery | null, trust?: number) {
  const key = q ? decisionKeys.list(new URLSearchParams(Object.entries(q).filter(([, v]) => v !== undefined && v !== '') as [string, string][]).toString()) : null
  return useApi(key, () => call(() => api.GET('/v1/decisions', { params: { query: q! } })), { trust })
}

/** The most pages of agents' records read for one list, about 20 to a page; past them the list says how many it shows. */
export const OWN_PAGES = 10

/**
 * What agents decided without asking and recorded, that the viewer may
 * confirm or change (BAT-185): every page, so that Confirm all means all.
 */
export function useOwnRecords(q: Omit<DecisionListQuery, 'waiting_on' | 'own_records' | 'limit' | 'cursor'> | null) {
  const query: DecisionListQuery | null = q && { ...q, waiting_on: 'me', own_records: true, limit: 50 }
  const key = query ? decisionKeys.list(`all&${new URLSearchParams(Object.entries(query).filter(([, v]) => v !== undefined && v !== '') as [string, string][]).toString()}`) : null
  return useApi(key, async () => {
    const rows: DecisionRow[] = []
    let total = 0
    let cursor: string | undefined
    for (let page = 0; page < OWN_PAGES; page++) {
      const r = await call(() => api.GET('/v1/decisions', { params: { query: { ...query!, cursor } } }))
      for (const d of r.decisions ?? []) if (!rows.some((x) => x.key === d.key)) rows.push(d)
      total = r.total
      cursor = r.next_cursor
      if (!cursor) break
    }
    return { rows, total: cursor ? total : rows.length }
  })
}

/**
 * The decisions waiting on the viewer, the first page: what they asked of
 * others, and what waits on them. The ticket page's move and its
 * decisions read it once: the second to mount shows the first's read, and
 * the page's decision events read it again (BAT-160).
 */
export function useDecisionQueue() {
  return useDecisionList({ waiting_on: 'me', limit: 50 }, TRUST_JUST_READ)
}

// Slice 2c: what waits on the viewer. needs.get is the Dashboard's one read and,
// with fields=counts, the app bar's count; every count on screen reads it
// (plan section 0, ruling 21). Its cache keys start "needs.get", so a write
// that changes what waits invalidates them all with invalidate(needsKeys.all).
export const needsKeys = {
  all: (k: string) => k.startsWith('needs.get') || k.startsWith('owed.list'),
  counts: 'needs.get:counts',
  page: (q: string) => `needs.get:${q}`,
  owed: (q: string) => `owed.list:${q}`,
}

export type NeedsQuery = {
  workspace?: string
  urgency?: 'low' | 'normal' | 'high' | 'urgent'
  section?: 'decide' | 'ratify' | 'approve' | 'answer' | 'unblock' | 'review' | 'check' | 'fyi' | 'asked'
  cursor?: string
  limit?: number
  /** With section check: one Check group's tickets (R403). */
  group?: string
  /** With section decide or approve: its quiet line's rows, never counted (R406). */
  others?: boolean
}

const queryText = (q: Record<string, unknown>) => new URLSearchParams(Object.entries(q).filter(([, v]) => v !== undefined && v !== '').map(([k, v]) => [k, String(v)])).toString()

/**
 * The one count and its breakdown (needs.get?fields=counts, 1 KB): the app
 * bar, the title, Decide's tabs and Team's panel; with the sections a busy
 * server left unread, which the count leaves out (R225).
 */
export function useNeedsCounts(enabled = true) {
  // Trusted until an event or a write changes it: the app bar's focus and
  // 15 s reads keep it fresh besides (BAT-160).
  return useApi(enabled ? needsKeys.counts : null, () => call(() => api.GET('/v1/needs', { params: { query: { fields: 'counts' } } })).then((r) => (redactionsCounted(r.redactions, r.last_redaction), { ...r.counts, unread: r.unread, look_again_s: r.look_again_s })), {
    trust: TRUST_FEED,
  })
}

/** The Dashboard: every section's count and first rows, the filters narrowing the rows, never the counts. */
export function useNeeds(q: NeedsQuery | null) {
  return useApi(q ? needsKeys.page(queryText(q)) : null, () => call(() => api.GET('/v1/needs', { params: { query: q! } })))
}

/**
 * One section of needs.get whole, each page followed to the last: Decide's
 * Approve tab (the whole queue, R63), Team's requests and the next
 * approval read the Approve source here (review round 3, S2).
 */
export function useNeedsSection(section: NonNullable<NeedsQuery['section']> | null, workspace?: string) {
  const q = section ? { section, workspace: workspace || undefined, limit: 50 } : null
  return useApi(q ? needsKeys.page(`${queryText(q)}&whole`) : null, () => wholeNeedsSection(q!))
}

/** Every row of one section under the page's own query, or nothing read when q is null. */
export function useNeedsWhole(q: (NeedsQuery & { section: NonNullable<NeedsQuery['section']> }) | null) {
  const whole = q ? { ...q, cursor: undefined, limit: 50 } : null
  return useApi(whole ? needsKeys.page(`${queryText(whole)}&whole`) : null, () => wholeNeedsSection(whole!))
}

/** One page of one section of needs.get. */
export async function needsSection(q: NeedsQuery & { section: NonNullable<NeedsQuery['section']> }, opts?: CallOptions) {
  const r = await call(() => api.GET('/v1/needs', { params: { query: q } }), opts)
  return r.sections?.[0]
}

/**
 * Approve's quiet line opened (R406): the approvals and proposals the viewer
 * may give that wait on someone else, at most 50, never counted. A needs.get
 * key, so the live feed reads it again.
 */
export function useNeedsOthers(section: 'approve' | null) {
  const q = section ? { section, others: true, limit: 50 } : null
  return useApi(q ? needsKeys.page(queryText(q)) : null, () => needsSection(q!))
}

/**
 * Every row of one section of needs.get, its pages followed to the last
 * (lib/pages' allPages), as one section: its more counts only the rows no
 * page read, when it stopped short.
 */
export async function wholeNeedsSection(q: NeedsQuery & { section: NonNullable<NeedsQuery['section']> }): Promise<NeedsSection> {
  const empty: NeedsSection = { section: q.section, count: 0, more: 0, rows: [] }
  // The first page's rows and more are every row the filters keep.
  let total = 0
  const all = await allPages(
    (cursor?: string) =>
      needsSection({ ...q, cursor }).then((sec) => {
        if (!cursor) total = (sec?.rows ?? []).length + (sec?.more ?? 0)
        return sec ?? empty
      }),
    'rows',
  )
  return { ...all, more: all.next_cursor ? Math.max(0, total - (all.rows ?? []).length) : 0 }
}

export type OwedQuery = {
  dir: 'by' | 'to'
  party: string
  section?: 'decide' | 'ratify' | 'approve' | 'answer' | 'unblock'
  workspace?: string
  urgency?: 'low' | 'normal' | 'high' | 'urgent'
  cursor?: string
  limit?: number
}

/** One page of owed.list: what a party owes, or what is owed to it. */
export function useOwed(q: OwedQuery | null) {
  return useApi(q ? needsKeys.owed(queryText(q)) : null, () => call(() => api.GET('/v1/owed', { params: { query: q! } })))
}
