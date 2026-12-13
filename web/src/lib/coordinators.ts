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

/** The powers the may-take line reads, with their defaults (the server's table, internal/workflow/powers.go: both on). */
const TAKE_POWER = { decision: 'decisions', approval: 'review_moves' } as const

/**
 * The quiet line under a Decide or Approve row a coordinator may take too
 * (A-dash-*): "lead-coord may answer this too". None when the workspace
 * names no coordinator, when the row's power is off, or when the only
 * coordinator named is the row's asker, which never answers its own
 * decision. Coordinators named by a role read "a planner coordinator".
 */
export function mayTakeLine(set: CoordSetting | undefined | null, kind: string, asker?: string): string | undefined {
  if (!set || (kind !== 'decision' && kind !== 'approval')) return undefined
  if (set.powers?.[TAKE_POWER[kind]] === false) return undefined
  const who = [...(set.agents ?? []).filter((h) => h !== asker), ...(set.roles ?? []).map((r) => `a ${r} coordinator`)]
  if (who.length === 0) return undefined
  const names = who.length <= 2 ? who.join(' or ') : `${who[0]} or ${who.length - 1} other coordinators`
  return `${names} may ${kind === 'decision' ? 'answer' : 'approve'} this too`
}
