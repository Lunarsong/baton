// What an agent's opened row on Team says of its connections (BAT-68): the
// one it works through first, what it may do there, each permission it lacks
// given with one press, and the rest folded into one line.
import type { ConnectionRow } from '../api/types'
import { ARC_SCOPES, CHOSEN_SCOPES, connectionConfirm, isArcScope, powerName, SCOPE_ORDER, scopeChange, type Power } from './approvals'
import { ago } from './format'
import { guard } from './guard'

const inUseFirst = guard('ui_connection_in_use_first', "an agent's opened row lists its connections by host alone, so the one it works through may come last")
const waitingOut = guard('ui_connection_waiting_out', 'a connection waiting for its code or its confirmation folds away with those not in use')
const sessionHeld = guard('ui_connection_session_held', 'a permission a live session does not hold yet is shown as one the agent has')

/** A session that has not ended works through it. */
export const inUse = (m: Pick<ConnectionRow, 'revoked_at' | 'live_sessions'>) => !m.revoked_at && m.live_sessions > 0

/** Someone has something to do on it: use its code, or confirm it. */
const waits = (m: ConnectionRow) => !m.revoked_at && (!m.enrolled_at || !m.responsible_confirmed_at)

const lastUse = (m: ConnectionRow) => m.last_used_at ?? 0

/**
 * The connections in sight, and those that fold into one line. In sight:
 * those in use, the newest session's first; with none in use, the one last
 * used; then each that waits for its code or its confirmation. A
 * disconnected one is in sight only when the agent has no other.
 */
export function shelve(ms: readonly ConnectionRow[]): { front: ConnectionRow[]; folded: ConnectionRow[] } {
  if (inUseFirst.off()) return { front: [...ms], folded: [] }
  // By when a session started, which stays still between two reads of the
  // list, as the time last used does not.
  const using = ms.filter(inUse).sort((a, b) => (b.latest_session?.started_at ?? 0) - (a.latest_session?.started_at ?? 0))
  const idle = ms.filter((m) => !inUse(m)).sort((a, b) => Number(!!a.revoked_at) - Number(!!b.revoked_at) || lastUse(b) - lastUse(a))
  const first = using.length > 0 ? using : idle.slice(0, 1)
  const front = [...first, ...idle.filter((m) => waits(m) && !waitingOut.off() && !first.includes(m))]
  return { front, folded: idle.filter((m) => !front.includes(m)) }
}

/** The folded line's words: how many, where, and when the last of them was used. */
export function foldedWords(ms: readonly ConnectionRow[], now: number): { what: string; when: string } {
  const hosts = [...new Set(ms.map((m) => m.host_label))]
  const on = hosts.length > 2 ? `${hosts.length} hosts` : hosts.join(' and ')
  const last = Math.max(0, ...ms.map(lastUse))
  return { what: `${ms.length} more on ${on}, ${ms.every((m) => m.revoked_at) ? 'disconnected' : 'not in use'}`, when: last ? `last used ${ago(last, now)}` : '' }
}

/** What each permission lets an agent do, in the few words a button has room for. */
const MAY_WORDS: Record<string, string> = {
  read: 'See tickets',
  write: 'Change tickets',
  claim: 'Claim tickets',
  attach: 'Attach pictures and files',
  decide: 'Answer decisions',
  propose: 'Propose admin changes',
  provision: 'Add agents',
}

/** A stronger permission is asked about once more before it is given (R95(a), revised). */
export const asksFirst = (scope: string) => CHOSEN_SCOPES.includes(scope)

export interface MaySlot {
  scope: string
  /** In words; the projects level by its name alone, which has no key of its own. */
  words: string
  key?: string
  held: boolean
}

/**
 * What an agent may do through a connection: each permission in one order,
 * held or not, so none moves when one is given; then what else it holds, the
 * projects level among it, which Team's projects column changes. A live
 * session may hold less than its connection: a permission one of them lacks
 * is not held yet, and giving it again gives it to that session too.
 */
export function maySlots(m: Pick<ConnectionRow, 'scopes'>, sessions: readonly { session_scopes?: string[] | null }[] = []): MaySlot[] {
  const scopes = m.scopes ?? []
  const held = scopes.filter((sc) => sessionHeld.off() || sessions.every((x) => !x.session_scopes || x.session_scopes.includes(sc)))
  const others = held.filter((sc) => !(SCOPE_ORDER as readonly string[]).includes(sc)).sort((a, b) => Number(isArcScope(a)) - Number(isArcScope(b)))
  return [...SCOPE_ORDER, ...others].map((scope) => (isArcScope(scope) ? { scope, words: powerName(scope), held: true } : { scope, words: MAY_WORDS[scope] ?? scope, key: scope, held: held.includes(scope) }))
}

type ConnectionScope = (typeof SCOPE_ORDER)[number] | (typeof ARC_SCOPES)[number] | 'claim'

/** connection.update's set for one permission more: the connection's own, whole, with it. A set short of one it holds would take that away and end its sessions. */
export function withScope(m: Pick<ConnectionRow, 'scopes'>, scope: string): { scopes: ConnectionScope[]; confirm?: Power[] } {
  const { next } = scopeChange(m.scopes ?? [], [...(m.scopes ?? []), scope])
  return { scopes: next as ConnectionScope[], confirm: connectionConfirm(next, m.scopes ?? []) }
}

/** What a permission given does, said once it is given (BAT-D123): at once in a session it is in, else from its next. */
export function givenWords(m: Pick<ConnectionRow, 'agent' | 'host_label' | 'revoked_at' | 'live_sessions'>, scope: string): string {
  return inUse(m) ? `${m.agent} can use ${scope} on ${m.host_label} now; Baton tells it with its next reply.` : `${m.agent} can use ${scope} on ${m.host_label} when it next connects.`
}
