// The coordinator's mark on the people's side (the owner's BAT-D55 A):
// who a workspace's config names a coordinator, and which agents hold
// Admin, read on the web from the config and member.list. The chip on an
// act a coordinator did (the bell, Finished) comes from the server's own
// mark on the act, never from here.
import type { Config } from '../api/types'
import type { TeamRow } from './team'

/** A workspace's coordinators setting, as config.get gives it. */
export type CoordSetting = NonNullable<Config['coordinators']>

/** The config names the agent a coordinator: by its handle, or by a role it acts with there. */
export function namedCoordinator(set: CoordSetting | undefined | null, handle: string, roles: readonly string[] | null | undefined): boolean {
  if (!set) return false
  if ((set.agents ?? []).includes(handle)) return true
  const named = set.roles ?? []
  return (roles ?? []).some((r) => named.includes(r))
}

/**
 * Team's marks for a row (A-team-*): an agent a workspace read names a
 * coordinator gets the grey chip; an agent holding Admin in one (its
 * membership's access is admin, BAT-D48 B) the amber one. A person gets
 * neither.
 */
export function teamMarks(r: Pick<TeamRow, 'kind' | 'handle' | 'memberships'>, settingOf: (ws: string) => CoordSetting | undefined | null): { coordinator: boolean; admin: boolean } {
  if (r.kind !== 'agent') return { coordinator: false, admin: false }
  return {
    coordinator: r.memberships.some((m) => namedCoordinator(settingOf(m.ws), r.handle, m.member.roles)),
    admin: r.memberships.some((m) => m.member.access === 'admin'),
  }
}

const TAKE_ACT: Record<string, string> = { decision: 'answer', approval: 'approve', proposal: 'approve' }

/**
 * The quiet line under a Decide or Approve row a coordinator may take too
 * (A-dash-*): "lead-coord may answer this too". The server names who may
 * (the row's may_take, judged as the act itself would be); the line only
 * words it, and draws none where it names no one.
 */
export function mayTakeLine(r: { kind: string; may_take?: readonly string[] | null }): string | undefined {
  const who = r.may_take ?? []
  const act = TAKE_ACT[r.kind]
  if (!act || who.length === 0) return undefined
  const names = who.length <= 2 ? who.join(' or ') : `${who[0]} or ${who.length - 1} other coordinators`
  return `${names} may ${act} this too`
}
