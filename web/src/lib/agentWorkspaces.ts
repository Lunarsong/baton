// An agent that may make workspaces by itself (BAT-4, workspace_grant), in
// words: what it may still make, why it can make no more, and what became of
// an answer the server refused. The page never says "grant" or the API's
// names of permissions: a person who has met neither reads it.
import type { WorkspaceGrantConnection, WorkspaceGrantRow } from '../api/types'
import { ApiError } from '../api/client'
import { clock, plural, shortDate } from './format'
import { canGained, list } from './newWorkspace'

/** The most workspaces and days one answer allows (the API's schema holds both). */
export const MOST = 5
export const DAYS = [1, 2, 3, 7, 14, 30] as const

/** "30 Dec 18:00", which no line breaks inside. */
export const dayTime = (at: number, now: number) => `${shortDate(at, now)} ${clock(at)}`.replaceAll(' ', '\u00a0')
const day = (at: number, now: number) => shortDate(at, now).replaceAll(' ', '\u00a0')

/** When one that was allowed at from, for so many days, ends: with its connection, if that is sooner. */
export function endOf(from: number, days: number, c?: Pick<WorkspaceGrantConnection, 'expires_at'>): { at: number; cut: boolean } {
  const at = from + days * 86_400_000
  return c?.expires_at && c.expires_at < at ? { at: c.expires_at, cut: true } : { at, cut: false }
}

/** After the agent and its computer: "may make 2 more of 3", or, once over, "made 1 of 3 workspaces". */
export function mayMake(g: Pick<WorkspaceGrantRow, 'state' | 'used_count' | 'max_count'>): string {
  if (g.state !== 'live') return `made ${g.used_count} of ${plural(g.max_count, 'workspace')}`
  return g.used_count ? `may make ${g.max_count - g.used_count} more of ${g.max_count}` : `may make ${plural(g.max_count, 'workspace')}`
}

/** Why it can make no more, and since when, as the start of its row's line; '' while it still can. me is the viewer's handle. */
export function whyOver(g: WorkspaceGrantRow, me: string, now: number): string {
  const by = g.ended_by === me ? 'You' : g.ended_by
  const on = g.ended_at ? ` on ${day(g.ended_at, now)}` : ''
  const gone = (what: string) => `Over${on && ` since ${day(g.ended_at!, now)}`}: ${what}`
  switch (g.state) {
    case 'live':
      return ''
    case 'used_up':
      return 'Over: it made all it was allowed'
    case 'expired':
      return g.connection_expires_at
        ? `Over since ${dayTime(g.connection_expires_at, now)}: its connection on ${g.host_label} has expired`
        : `Over since ${dayTime(g.expires_at, now)}, its last day`
    default:
      switch (g.end_reason) {
        case 'giver':
          return gone(`${g.giver === me ? 'you no longer run' : `${g.giver}, who allowed it, no longer runs`} this server`)
        case 'agent':
          return gone(`${g.agent} is disabled`)
        case 'connection_revoked':
          return gone(`${g.host_label} was disconnected${by ? ` by ${by === 'You' ? 'you' : by}` : ''}`)
        case 'connection_replaced':
          return gone(`${g.agent} was set up again on ${g.host_label}`)
        default:
          return `${by ?? 'Someone'} stopped it${on}`
      }
  }
}

/** The connections as the form names them: "coord-1 on box-k", with the end of its id where two read the same. */
export function named(all: readonly WorkspaceGrantConnection[]): { c: WorkspaceGrantConnection; name: string }[] {
  const plainName = (c: WorkspaceGrantConnection) => `${c.agent} on ${c.host_label}`
  return all.map((c) => ({ c, name: all.some((o) => o.id !== c.id && plainName(o) === plainName(c)) ? `${plainName(c)} (${c.id.slice(-4)})` : plainName(c) }))
}

/** The roles as typed, a comma list. */
export const rolesOf = (text: string) => [...new Set(text.split(',').map((r) => r.trim()).filter(Boolean))]

const ROLE = /^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$/
/** The server's rule for an agent let in with no one looking, in the page's words. */
export const NO_LEADER = 'It can’t be an admin, owner, coordinator or operator there. Write another role.'

/** Why the roles can't be sent, or ''. */
export function rolesProblem(text: string): string {
  const roles = rolesOf(text)
  if (!roles.length) return 'Write a role, such as implementer.'
  if (roles.length > MOST) return `At most ${MOST} roles.`
  const bad = roles.find((r) => !ROLE.test(r))
  return bad ? `“${bad}” can’t be a role: use letters, digits, dots and hyphens, with no spaces.` : ''
}

/** Why a key can't start so, or ''. */
export const keysProblem = (text: string) => (!text || /^[A-Z][A-Z0-9]{0,8}$/.test(text) ? '' : 'Capitals and digits, a letter first, at most 9.')

/** The fields a refusal is about. */
export function refusedFields(e: unknown): string[] {
  if (!(e instanceof ApiError)) return []
  return [e.problem.field, ...(e.problem.violations ?? []).map((v) => (v as { field?: string }).field)].filter((x): x is string => !!x)
}

/**
 * What changed between the connection as the form showed it and as it is now,
 * after a refusal: undefined when neither explains it, so that the server's
 * own words are shown.
 */
export function changedSince(name: string, was: WorkspaceGrantConnection, now: WorkspaceGrantConnection | undefined): string | undefined {
  if (!now) return `${name} can’t be chosen any more: it was disconnected, or may no longer add agents. Choose another, or see it on Team.`
  if (now.grant) return `${name} has been allowed to make workspaces since you opened this. Stop that first, or choose another.`
  const [more, less] = [canGained(was.scopes ?? [], now.scopes ?? []), canGained(now.scopes ?? [], was.scopes ?? [])]
  if (!more.length && !less.length) return undefined
  const what = [more.length ? `it can now ${list(more)}` : '', less.length ? `it can no longer ${list(less)}` : ''].filter(Boolean).join(', and ')
  return `What ${name} can do has changed since you opened this: ${what}. Read it below, then press Allow again.`
}
