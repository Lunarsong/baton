// The Team page (ruling R102): people and agents in one list, scoped by the
// workspace switcher, with an agent's connections under it. Each rule the
// page follows is a pure function here, so a unit test pins it.
//
// One workspace reads member.list there; all workspaces reads member.list
// for each workspace the viewer may list, and for an operator person.list
// and agent.list too, so an account in no workspace still shows. An admin
// or an operator also reads person.list for each person's invitation
// (R102). Connections are connection.list's rows, and
// Waiting for you is enrolment.list's pending requests, which the server
// already limits to those the viewer may see, and the people whose
// invitation is unused. A request from an agent no workspace read lists is
// a row of its own, "Asking to join", as team.html draws it (R121b).
import type { AgentView, ConnectionRow, ConnectionView, EnrolmentRequestRow, MemberView, PersonView, SessionRow } from '../api/types'
import { ARC_SCOPES, LEVEL_WORDS, levelOf } from './approvals'
import { guard } from './guard'

const sharedOnly = guard('ui_team_shared_workspaces', "Team names an outside agent's workspaces that the viewer is not in, where ruling R109e counts them")
const invitationsWait = guard('ui_invitation_pending', "Team's Waiting for you leaves out the people whose invitation is unused, so an expired link goes unnoticed")
const latestWhole = guard('ui_latest_session_whole', "a connection's Details lists no live session when its list row was cut to its budget, though the connection read whole names its latest")

/** A person's invitation as person.list gives it: unused and live, or expired unused. */
export interface Invitation {
  state: 'pending' | 'expired'
  /** When a pending invitation's link expires. */
  expires_at?: number
}

/** A workspace membership as one member.list row gives it. */
export interface TeamMembership {
  ws: string
  member: MemberView
}

/** One person or agent on Team. */
export interface TeamRow {
  handle: string
  name: string
  kind: 'human' | 'agent'
  /** Account facts, known from person.list and agent.list when they list every account (an operator's All). */
  account?: Pick<PersonView, 'disabled'> & { operator?: boolean }
  /** A person's unused invitation, from person.list (an admin's or an operator's). */
  invitation?: Invitation
  /** Memberships in the workspaces read, in workspace order. */
  memberships: TeamMembership[]
  /** The agent's connections the viewer may list, not revoked first. */
  connections: ConnectionRow[]
  /** Pending enrolment requests for this agent the viewer may see. */
  requests: EnrolmentRequestRow[]
  /**
   * The agent is in none of the workspaces read and asks to join them: its
   * row comes from its pending requests alone (R121b's "Asking to join").
   */
  asking?: boolean
}

export type Chip = 'everyone' | 'people' | 'agents' | 'pending'

export const CHIPS: { id: Chip; label: string }[] = [
  { id: 'everyone', label: 'Everyone' },
  { id: 'people', label: 'People' },
  { id: 'agents', label: 'Agents' },
  { id: 'pending', label: 'Pending' },
]

/** The chip a URL names, Everyone by default. */
export function chipOf(v: string | null): Chip {
  return CHIPS.some((c) => c.id === v) ? (v as Chip) : 'everyone'
}

/**
 * Team's rows: every member of the workspaces read, merged by handle, and,
 * for an operator's All (everyone), every account person.list and
 * agent.list give (an account in no workspace has no memberships). A
 * person's invitation, connections and requests join on the handle. People
 * first, then agents, each by handle.
 */
export function teamRows(input: {
  members: { ws: string; members: readonly MemberView[] }[]
  /** person.list's rows: each person's invitation, and with everyone a row for each. */
  people?: readonly PersonView[]
  /** agent.list's rows, read with everyone: a row for each. */
  agents?: readonly AgentView[]
  /** people and agents list every account on the server (an operator's All). */
  everyone?: boolean
  connections?: readonly ConnectionRow[]
  requests?: readonly EnrolmentRequestRow[]
  /** The time: a request from an unlisted agent makes its row only until it expires. */
  now?: number
}): TeamRow[] {
  const rows = new Map<string, TeamRow>()
  const row = (handle: string, kind: 'human' | 'agent', name: string): TeamRow => {
    let r = rows.get(handle)
    if (!r) {
      r = { handle, name, kind, memberships: [], connections: [], requests: [] }
      rows.set(handle, r)
    }
    return r
  }
  if (input.everyone) {
    for (const p of input.people ?? []) row(p.handle, 'human', p.display_name).account = p
    for (const a of input.agents ?? []) row(a.handle, 'agent', a.display_name).account = a
  }
  for (const { ws, members } of input.members) {
    for (const m of members) {
      const r = row(m.handle, m.kind, m.display_name)
      if (!r.memberships.some((x) => x.ws === ws)) r.memberships.push({ ws, member: m })
      if (!r.name || r.name === r.handle) r.name = m.display_name || r.name
    }
  }
  for (const p of input.people ?? []) {
    const r = rows.get(p.handle)
    if (r && r.kind === 'human' && p.invitation) r.invitation = { state: p.invitation, expires_at: p.invitation_expires_at }
  }
  for (const c of input.connections ?? []) {
    const r = rows.get(c.agent)
    if (r && !r.connections.some((x) => x.id === c.id)) r.connections.push(c)
  }
  for (const q of input.requests ?? []) {
    let r = rows.get(q.agent)
    // An agent no workspace read lists, asking to join: a row of its own.
    if (!r && q.state === 'pending' && (input.now === undefined || q.expires_at > input.now)) {
      r = row(q.agent, 'agent', q.agent)
      r.asking = true
    }
    if (r && r.kind === 'agent' && !r.requests.some((x) => x.id === q.id)) r.requests.push(q)
  }
  for (const r of rows.values()) {
    r.connections.sort((a, b) => Number(!!a.revoked_at) - Number(!!b.revoked_at) || a.host_label.localeCompare(b.host_label))
  }
  return [...rows.values()].sort((a, b) => Number(a.kind === 'agent') - Number(b.kind === 'agent') || Number(!!a.asking) - Number(!!b.asking) || a.handle.localeCompare(b.handle))
}

/** Whether the account is disabled, as its own row or, for one who doesn't run the server, its membership says. */
export function isDisabled(r: Pick<TeamRow, 'account' | 'memberships'>): boolean {
  return !!r.account?.disabled || r.memberships.some((x) => x.member.disabled)
}

/** An invitation's state now: a pending one past its expiry is expired, as the server derives it on read. */
export function invitationState(inv: Invitation | undefined, now: number): Invitation['state'] | undefined {
  if (!inv) return undefined
  return inv.state === 'pending' && inv.expires_at !== undefined && inv.expires_at <= now ? 'expired' : inv.state
}

/**
 * What is pending on a row, in words: a person's unused invitation, a
 * connection waiting for its enrolment code, one its responsible human has
 * not confirmed, and a request to connect waiting for approval. Empty when
 * nothing is.
 */
export function pendingOf(r: TeamRow, now: number): string[] {
  const out: string[] = []
  const inv = invitationState(r.invitation, now)
  if (inv) out.push(inv === 'pending' ? `${r.handle} has not used their invitation yet` : `${r.handle}'s invitation expired unused`)
  for (const c of r.connections) {
    if (c.revoked_at) continue
    if (!c.enrolled_at) out.push(c.code_expires_at && c.code_expires_at > now ? `${c.host_label} waits for its code to be used` : `${c.host_label}'s code expired: reissue it`)
    else if (!c.responsible_confirmed_at) out.push(`${c.host_label} waits for ${c.responsible} to confirm it`)
  }
  for (const q of r.requests) if (q.state === 'pending' && q.expires_at > now) out.push(`${q.host_label} asks to connect`)
  return out
}

/**
 * What waits on a row, part by part, each a tag of its own beside the name
 * (R121b), so the cell wraps between them rather than widening the table
 * (round 3, R3-01). mine marks what waits on the viewer: a connection they
 * confirm, and a request, which the server lists only to those who may
 * approve it; those take the accent, the rest the quiet outline (R110). A
 * person's unused invitation is "Invited", or "Invitation expired".
 */
export function pendingParts(r: TeamRow, now: number, me?: string): { text: string; mine?: boolean }[] {
  const inv = invitationState(r.invitation, now)
  let unused = 0
  let expired = 0
  let asks = 0
  // Who must confirm, named (round 2, R2-40): "2 wait for pat to confirm",
  // or "1 for you to confirm" when it is the viewer.
  const confirm = new Map<string, number>()
  for (const c of r.connections) {
    if (c.revoked_at) continue
    if (!c.enrolled_at) {
      if (c.code_expires_at && c.code_expires_at > now) unused++
      else expired++
    } else if (!c.responsible_confirmed_at) confirm.set(c.responsible, (confirm.get(c.responsible) ?? 0) + 1)
  }
  for (const q of r.requests) if (q.state === 'pending' && q.expires_at > now) asks++
  const confirms = [...confirm.entries()]
    .sort(([a], [b]) => (a === me ? -1 : b === me ? 1 : a.localeCompare(b)))
    .map(([who, n]) => (who === me ? { text: `${n} for you to confirm`, mine: true } : { text: `${n} ${n === 1 ? 'waits' : 'wait'} for ${who} to confirm` }))
  return [
    { text: inv === 'pending' ? 'Invited' : inv === 'expired' ? 'Invitation expired' : '' },
    ...confirms,
    { text: asks ? `${asks} ${asks === 1 ? 'request' : 'requests'}` : '', mine: true },
    { text: unused ? `${unused} ${unused === 1 ? 'code' : 'codes'} not used yet` : '' },
    { text: expired ? `${expired} ${expired === 1 ? 'code' : 'codes'} expired` : '' },
  ].filter((p) => p.text)
}

/**
 * Where an invitation is to, for its title after "Invitation for <handle>"
 * (R102): the workspaces the viewer shares with the person, and
 * their access when it is the same in each: " to PA, as a member", " to PA
 * and PB, as an admin", " to PA and PB". Empty when they share none.
 */
export function invitationTo(r: TeamRow, mine: (ws: string) => boolean): string {
  const ms = r.memberships.filter((m) => mine(m.ws))
  if (ms.length === 0) return ''
  const keys = ms.map((m) => m.ws)
  const list = keys.length === 1 ? keys[0] : `${keys.slice(0, -1).join(', ')} and ${keys[keys.length - 1]}`
  const access = [...new Set(ms.map((m) => m.member.access))]
  if (access.length !== 1) return ` to ${list}`
  return ` to ${list}, as ${access[0] === 'admin' ? 'an' : 'a'} ${access[0]}`
}

/**
 * The people whose invitation is unused, for Waiting for you (R102):
 * expired ones first, then the live ones, the soonest to expire
 * first.
 */
export function waitingInvitations(rows: readonly TeamRow[], now: number): TeamRow[] {
  if (invitationsWait.off()) return []
  const rank = (r: TeamRow) => (invitationState(r.invitation, now) === 'expired' ? 0 : 1)
  return rows
    .filter((r) => r.kind === 'human' && invitationState(r.invitation, now))
    .sort((a, b) => rank(a) - rank(b) || (a.invitation?.expires_at ?? 0) - (b.invitation?.expires_at ?? 0) || a.handle.localeCompare(b.handle))
}

/**
 * Rows in the order they were first shown (shown: their handles), so a
 * row never moves under the pointer while the page is open: reissuing an
 * invitation's link gives it a later expiry, which would otherwise move it
 * below the next one (BAT-31). Rows not shown before come after, in the
 * order given; rows that are gone are left out.
 */
export function keepOrder<R extends { handle: string }>(shown: readonly string[], rows: readonly R[]): R[] {
  const at = new Map(shown.map((h, i) => [h, i]))
  const known = rows.filter((r) => at.has(r.handle)).sort((a, b) => (at.get(a.handle) ?? 0) - (at.get(b.handle) ?? 0))
  return [...known, ...rows.filter((r) => !at.has(r.handle))]
}

/** How many of a row's connections wait for the viewer's confirmation (round 2, R2-40). */
export function toConfirmBy(r: TeamRow, me: string): number {
  return r.connections.filter((c) => !c.revoked_at && c.enrolled_at && !c.responsible_confirmed_at && c.responsible === me).length
}

/**
 * Whether a row matches the search, ignoring case: its handle or name, or
 * the host of one of its connections or requests (team.html's "Search by
 * handle or host").
 */
export function matches(r: TeamRow, q: string): boolean {
  const t = q.trim().toLowerCase()
  if (!t) return true
  const hosts = [...r.connections.map((c) => c.host_label), ...r.requests.map((x) => x.host_label)]
  return r.handle.toLowerCase().includes(t) || r.name.toLowerCase().includes(t) || hosts.some((h) => h.toLowerCase().includes(t))
}

/** The rows a chip and a search keep. */
export function filterRows(rows: readonly TeamRow[], chip: Chip, q: string, now: number): TeamRow[] {
  return rows.filter((r) => matches(r, q) && inChip(r, chip, now))
}

function inChip(r: TeamRow, chip: Chip, now: number): boolean {
  switch (chip) {
    case 'people':
      return r.kind === 'human'
    case 'agents':
      return r.kind === 'agent'
    case 'pending':
      return pendingOf(r, now).length > 0
    default:
      return true
  }
}

/** Each chip's count under the search, so the chips never disagree with the list. */
export function chipCounts(rows: readonly TeamRow[], q: string, now: number): Record<Chip, number> {
  const found = rows.filter((r) => matches(r, q))
  return {
    everyone: found.length,
    people: found.filter((r) => r.kind === 'human').length,
    agents: found.filter((r) => r.kind === 'agent').length,
    pending: found.filter((r) => pendingOf(r, now).length > 0).length,
  }
}

/**
 * The tags beside a row's name (R121b): "Asking to join" for an agent that
 * is in none of the workspaces read, else what waits on it, by kind.
 */
export function nameTags(r: TeamRow, now: number, me?: string): { text: string; mine?: boolean; outline?: boolean }[] {
  if (r.asking) return [{ text: 'Asking to join', outline: true }]
  return pendingParts(r, now, me).map((p) => (p.mine ? p : { ...p, outline: true }))
}

/**
 * A membership's word on its workspace chip, as team.html's .ws-chip: a person's access,
 * an agent's role (its access is always agent), "+1" for each more; every
 * role is in the chip's title and the opened row.
 */
export function chipText(m: Pick<MemberView, 'access' | 'roles' | 'roles_count'>): { text: string; title: string } {
  const roles = m.roles ?? []
  const count = m.roles_count ?? roles.length
  const text = m.access === 'agent' ? `${roles[0] ?? 'agent'}${count > 1 ? ` +${count - 1}` : ''}` : m.access
  const title = `${m.access}${roles.length ? `, ${roles.join(', ')}` : ''}${count > roles.length ? ` and ${count - roles.length} more` : ''}`
  return { text, title }
}

/** When an agent was last seen: the newest use of any of its connections' tokens. */
export function lastSeenOf(r: TeamRow): number | undefined {
  let at: number | undefined
  for (const c of r.connections) if (c.last_used_at && (at === undefined || c.last_used_at > at)) at = c.last_used_at
  return at
}

/** How many of an agent's connections are not revoked. */
export function connectionCount(r: TeamRow): number {
  return r.connections.filter((c) => !c.revoked_at).length
}

/**
 * A person's arcs permission (membership.arcs; arcs plan, ruling 6): none,
 * propose only or edit. member.list reads an admin as edit (BAT-D40).
 */
export type PersonLevel = 'none' | 'propose' | 'edit'
export const PERSON_LEVELS: readonly PersonLevel[] = ['none', 'propose', 'edit']
export const PERSON_LEVEL_WORDS: Record<PersonLevel, string> = { none: 'None', propose: 'Propose only', edit: 'Edit' }

/** What each level lets a person do (team-arcs-permission.html, for a person). */
export const PERSON_LEVEL_HINTS: Record<PersonLevel, string> = {
  none: 'Sees Projects, the focus and every project. Files a new idea and works a project’s tickets like any others. Cannot change the focus, edit a brief or move a project.',
  propose: 'Proposes a change to the focus as a diff, which someone at edit level approves, changes or denies. Cannot edit a brief or move a project.',
  edit: 'Changes the focus: the rank, the release, the limits and what is paused; approves, changes or denies proposals. On a project: edits the brief, presses Shape this, approves or sends back a plan, accepts or sends back an outcome, and drops it.',
}

export const personLevel = (m: Pick<MemberView, 'arcs'>): PersonLevel => m.arcs ?? 'none'

/** One level in a row's Arcs cell, as team-arcs-permission.html's .tarcs chip. */
export interface ArcsHeld {
  /** The membership's workspace, for a person; an agent's level is its connection's. */
  ws?: string
  /** "arcs · edit", the grid's review words. */
  chip: string
  /** Edit and above, in the accent (.perm.strong). */
  strong: boolean
  /** An admin holds edit by its access (BAT-D40): "as admin". */
  asAdmin: boolean
}

/**
 * A row's Arcs cell: a person's level in each membership read, or an
 * agent's levels as its live connections hold them (in the scope's
 * workspace when one is chosen), one chip for each level held, lowest
 * first; nothing for none.
 */
export function arcsHeld(r: TeamRow, scope?: string): ArcsHeld[] {
  if (r.kind !== 'agent') {
    return r.memberships.flatMap(({ ws, member }) => {
      const l = personLevel(member)
      return l === 'none' ? [] : [{ ws, chip: `projects · ${PERSON_LEVEL_WORDS[l].toLowerCase()}`, strong: l === 'edit', asAdmin: member.access === 'admin' }]
    })
  }
  const held = new Set(r.connections.filter((c) => !c.revoked_at && (!scope || (c.workspaces ?? []).includes(scope))).map((c) => levelOf(c.scopes ?? [])))
  return ARC_SCOPES.filter((l) => held.has(l)).map((l) => ({ chip: `projects · ${LEVEL_WORDS[l].toLowerCase()}`, strong: l !== 'arcs_propose', asAdmin: false }))
}

export type Sort = 'seen' | 'handle' | 'kind'

export const SORTS: { id: Sort; label: string }[] = [
  { id: 'seen', label: 'Sort: last seen' },
  { id: 'handle', label: 'Sort: name' },
  { id: 'kind', label: 'Sort: kind' },
]

/** The sort a URL names, last seen by default. */
export function sortOf(v: string | null): Sort {
  return SORTS.some((x) => x.id === v) ? (v as Sort) : 'seen'
}

/**
 * The rows in a sort's order, as team.html's Sort offers them. By name:
 * everyone by handle, the name the Name column leads with. By kind: people,
 * then agents, then the agents asking to join, each by handle. By last
 * seen (the default): people first, by handle, since no read says when a
 * person was last seen (R121b); then agents, the one seen last first, those
 * never seen after them by handle; then the agents asking to join.
 */
export function sortRows(rows: readonly TeamRow[], sort: Sort): TeamRow[] {
  const byHandle = (a: TeamRow, b: TeamRow) => a.handle.localeCompare(b.handle)
  if (sort === 'handle') return [...rows].sort(byHandle)
  const rank = (r: TeamRow) => (r.kind !== 'agent' ? 0 : r.asking ? 2 : 1)
  if (sort === 'kind') return [...rows].sort((a, b) => rank(a) - rank(b) || byHandle(a, b))
  return [...rows].sort((a, b) => rank(a) - rank(b) || (rank(a) === 1 ? (lastSeenOf(b) ?? 0) - (lastSeenOf(a) ?? 0) : 0) || byHandle(a, b))
}

/**
 * The workspaces of an outside agent's connection or request as the viewer
 * may be told them (ruling R109e, the proposals review's PS-24): by name
 * only those the viewer shares with it, the rest as a count. An operator
 * shares every workspace. listed are the keys the row names; count how
 * many there are in all, when the row was cut to its budget and names only
 * the first.
 */
export function sharedWorkspaces(listed: readonly string[], count: number | undefined, mine: (ws: string) => boolean): { names: string[]; notMine: number; unlisted: number } {
  const names = sharedOnly.off() ? [...listed] : listed.filter(mine)
  return { names, notMine: listed.length - names.length, unlisted: Math.max(0, (count ?? 0) - listed.length) }
}

/** "PA", "PA and 1 workspace you are not in", "2 workspaces you are not in", "PA, BAT and 3 more". */
export function sharedText(s: { names: string[]; notMine: number; unlisted: number }): string {
  const parts: string[] = []
  if (s.names.length) parts.push(s.names.join(', '))
  if (s.notMine) parts.push(s.notMine === 1 ? (s.names.length ? '1 workspace you are not in' : 'a workspace you are not in') : `${s.notMine} workspaces you are not in`)
  if (s.unlisted) parts.push(`${s.unlisted} more`)
  if (!parts.length) return 'none'
  return parts.length === 1 ? parts[0] : `${parts.slice(0, -1).join(', ')} and ${parts[parts.length - 1]}`
}

/** The reach line under Team's title (R100's words, R102's scope). */
export function reachText(scope: string, operator: boolean, wsName?: string): string {
  if (scope) return `Who works in ${wsName ? `${scope} · ${wsName}` : scope}, with their access and roles there, and where each agent connects from.`
  return operator ? 'Everyone with an account on this Baton server, and the workspaces each is in.' : 'Everyone you share a workspace with, and the workspaces each is in.'
}

/** A live session as a connection's Details lists it: its id and start, and its row when one was read. */
export interface ListedSession {
  id: string
  started_at: number
  row?: SessionRow
}

/**
 * The live sessions a connection's Details lists (team.html's .sessions):
 * every one, once session.list has read them; else the latest, from the
 * connection read whole (connection.get, which Details reads), or from its
 * connection.list row, which leaves the latest out when it is cut to its
 * budget (appendix C2).
 */
export function listedSessions(all: readonly SessionRow[] | undefined, whole: Pick<ConnectionView, 'latest_session'> | undefined, row: Pick<ConnectionRow, 'latest_session'>): ListedSession[] {
  if (all) return all.map((x) => ({ id: x.id, started_at: x.started_at, row: x }))
  const latest = latestWhole.off() ? undefined : whole?.latest_session
  if (latest) return [{ id: latest.id, started_at: latest.started_at, row: latest }]
  return row.latest_session ? [row.latest_session] : []
}
