// Config's Coordinators card (D51 A): the coordinators a workspace names,
// by agent handle or by role, and the powers they hold, each on or off.
// The keys, groups, defaults and the words after "may now" come from the
// server's table (coordinatorPowers.gen.ts, pinned by a Go test); the
// labels, sentences and group lines are the card's own words, keyed by
// the same keys, so a power the server adds fails the typecheck here.
// Every function is pure.
import type { Config, Violation } from '../api/types'
import { COORDINATOR_POWERS, type PowerGroup, type PowerKey } from './coordinatorPowers.gen'
import { plural } from './format'
import type { TeamRow } from './team'

/** A workspace's coordinators setting, as config.get gives it. */
export type Coordinators = NonNullable<Config['coordinators']>

/** Each power's label and its one sentence, as the card shows them. */
const POWER_TEXT: Readonly<Record<PowerKey, { label: string; text: string }>> = {
  close: { label: 'Close work', text: 'Drop a project, or mark a ticket Won’t fix with its reason.' },
  review_moves: { label: 'Approve and send back', text: 'Approve or send back a ticket awaiting approval; send a project back from Plan review, Building or Checking.' },
  reopen: { label: 'Reopen and restore', text: 'Reopen a done or Won’t fix ticket or a done project; restore a dropped project to where it was.' },
  other_moves: { label: 'Other people-only moves', text: 'Any other move kept for people, such as Shape this or a people-only move an admin added.' },
  decisions: { label: 'Decisions', text: 'Answer any decision, including kinds people answer and those addressed to a person.' },
  questions: { label: 'Questions', text: 'Answer a question asked of any person.' },
  proposals: { label: 'Proposals', text: 'Approve or deny proposals of ticket and project moves, item edits, documents and the focus.' },
  pass_wip: { label: 'Full column', text: 'Confirm a move into a column at its limit.' },
  pass_waits: { label: 'Open waits', text: 'Confirm a move while the ticket has open waits.' },
  pass_review: { label: 'Review by someone else', text: 'Confirm a move that skips the review by someone else.' },
  cancel_wait: { label: 'Cancel a wait', text: 'Cancel a wait someone asked for.' },
  close_external: { label: 'Close an external wait', text: 'Close by hand a wait on something outside Baton.' },
  break_claim: { label: 'Break a claim', text: 'End another session’s claim, a person’s or an agent’s, without taking it, giving a reason.' },
  pass_roles: { label: 'Pass role gates', text: 'Make a move or answer a kind that names a role the coordinator does not hold.' },
  own_work: { label: 'Approve own work', text: 'Approve its own proposals; approve or send back tickets it held or moved into review.' },
}

/** Each group's one muted line of why. */
const GROUP_WHY: Readonly<Record<PowerGroup, string>> = {
  'Moves kept for people': 'Moves the workflows keep for people. The move needs the coordinator’s write or projects permission, as any move does.',
  Answering: 'An answer the coordinator gives leaves the person’s Decide or Approve list, named with a coordinator chip.',
  'Passing guards': 'A move that asks a person to confirm. The move records what was passed.',
  Unblocking: 'Undoing a stop someone else set.',
  'Role gates': 'Moves and decision kinds that name a role.',
  'Own work': 'A coordinator never answers a decision it raised, whatever this says.',
}

export interface Power {
  key: PowerKey
  label: string
  text: string
  /** Its state when no switch was changed. */
  def: boolean
  /** What it lets a coordinator do, after "may now". */
  words: string
}

/** The powers in the card's order. */
export const POWERS: readonly Power[] = COORDINATOR_POWERS.map((p) => ({ key: p.key, def: p.on, words: p.words, ...POWER_TEXT[p.key] }))

/** The six groups in order, each with its line of why and its powers. */
export const POWER_GROUPS: readonly { name: PowerGroup; why: string; powers: Power[] }[] = POWERS.reduce<{ name: PowerGroup; why: string; powers: Power[] }[]>((out, p) => {
  const group = COORDINATOR_POWERS.find((x) => x.key === p.key)!.group
  const last = out[out.length - 1]
  if (last?.name === group) last.powers.push(p)
  else out.push({ name: group, why: GROUP_WHY[group], powers: [p] })
  return out
}, [])

/** The acts kept for a person whatever the switches say: not switches. */
export const KEPT = [
  'Ratifying an answer',
  'Giving the first agent Admin',
  'Overriding an answer',
  'Delegating, recording or reclassifying a decision',
  'Editing a proposal before approving it',
  'Taking over a person’s claim',
  'Design documents: restore, ask, Still right',
  'People-only fields outside a move',
  'A person’s own account',
] as const

const agentsOf = (cfg: Config) => cfg.coordinators?.agents ?? []
const rolesOf = (cfg: Config) => cfg.coordinators?.roles ?? []

/** Whether a config names any coordinator, by handle or by role. */
export const named = (cfg: Config) => agentsOf(cfg).length > 0 || rolesOf(cfg).length > 0

/** A power as the server reads it: its key's value, its default when absent. */
export const powerOn = (cfg: Config, key: PowerKey): boolean => cfg.coordinators?.powers?.[key] ?? POWERS.find((p) => p.key === key)!.def

/** How many powers are on. */
export const onCount = (cfg: Config) => POWERS.filter((p) => powerOn(cfg, p.key)).length

/**
 * The coordinators with one part changed. A power set to its default is
 * written absent, which reads the same; nothing named and no power set
 * leaves the key out.
 */
export function withCoordinators(cfg: Config, change: { agents?: string[]; roles?: string[]; power?: [PowerKey, boolean] }): Config {
  const was: Coordinators = cfg.coordinators ?? {}
  const powers: Record<string, boolean> = { ...(was.powers ?? {}) }
  if (change.power) {
    const [key, on] = change.power
    if (on === POWERS.find((p) => p.key === key)!.def) delete powers[key]
    else powers[key] = on
  }
  const agents = change.agents ?? was.agents ?? []
  const roles = change.roles ?? was.roles ?? []
  const next: Coordinators = { ...(agents.length ? { agents } : {}), ...(roles.length ? { roles } : {}), ...(Object.keys(powers).length ? { powers } : {}) }
  const out = { ...cfg }
  if (Object.keys(next).length) out.coordinators = next
  else delete out.coordinators
  return out
}

const listChanges = (a: readonly string[], b: readonly string[]) => a.filter((x) => !b.includes(x)).length + b.filter((x) => !a.includes(x)).length

/** The card's changes: each agent or role added or removed, and each power whose state changes. */
export const coordinatorChanges = (read: Config, draft: Config) =>
  listChanges(agentsOf(read), agentsOf(draft)) + listChanges(rolesOf(read), rolesOf(draft)) + POWERS.filter((p) => powerOn(read, p.key) !== powerOn(draft, p.key)).length

/** A workspace member, as the card reads the member list. */
export interface MemberLike {
  handle: string
  kind: string
  access: string
  roles?: readonly string[] | null
}

/** The agents that hold any of the roles, by handle. */
export const holdersOf = (members: readonly MemberLike[], roles: readonly string[]) => members.filter((m) => m.kind === 'agent' && (m.roles ?? []).some((r) => roles.includes(r))).map((m) => m.handle)

/** The agents with Admin: they act as admins whatever the card says. */
export const adminAgents = (members: readonly MemberLike[]) => members.filter((m) => m.kind === 'agent' && m.access === 'admin').map((m) => m.handle)

/** "a", "a and b", or "a, b and c". */
export function listWords(s: readonly string[]): string {
  return s.length < 2 ? (s[0] ?? '') : `${s.slice(0, -1).join(', ')} and ${s[s.length - 1]}`
}

/** The agents a config makes coordinators, as far as the members show: named handles, then the holders of named roles. */
export function coordinatorAgents(cfg: Config, members: readonly MemberLike[]): string[] {
  return [...new Set([...agentsOf(cfg), ...holdersOf(members, rolesOf(cfg))])]
}

/**
 * The card's line when collapsed: "lead-coord, and role coordinator (2
 * agents); 11 of 15 powers on", the count once the members are read.
 */
export function coordinatorsSummary(cfg: Config, members?: readonly MemberLike[]): string {
  if (!named(cfg)) return 'Off: no coordinators named'
  const roles = rolesOf(cfg)
  const who = [agentsOf(cfg).join(', '), roles.length ? `${roles.length > 1 ? 'roles' : 'role'} ${listWords(roles)}` : ''].filter(Boolean).join(', and ')
  const n = members ? ` (${plural(coordinatorAgents(cfg, members).length, 'agent')})` : ''
  return `${who}${n}; ${onCount(cfg)} of ${POWERS.length} powers on`
}

/** Who a role names, for the amber line: its holders, or "agents acting as <role>" when none is seen. */
function whoOf(members: readonly MemberLike[], agents: readonly string[], roles: readonly string[]): string[] {
  const out = [...agents]
  for (const r of roles) {
    const held = holdersOf(members, [r])
    out.push(...(held.length ? held : [`agents acting as ${r}`]))
  }
  return [...new Set(out)]
}

/**
 * The amber line (R398): what the draft opens to coordinators that the
 * config read did not, as config.validate's floor_lowered warnings count
 * it. Naming the first coordinators opens every power on; after that, a
 * newly named agent or role, and each power that comes into force. Empty
 * when it opens nothing.
 */
export function coordinatorFloor(read: Config, draft: Config, members: readonly MemberLike[]): string {
  if (!named(draft)) return ''
  const added = whoOf(
    members,
    agentsOf(draft).filter((h) => !agentsOf(read).includes(h)),
    rolesOf(draft).filter((r) => !rolesOf(read).includes(r)),
  ).filter((h) => !named(read) || !coordinatorAgents(read, members).includes(h))
  const out: string[] = []
  if (!named(read)) {
    out.push(`${listWords(added)} may now act for people as coordinators, with ${onCount(draft)} of ${POWERS.length} powers on. Only people could before.`)
  } else {
    if (added.length) out.push(`${listWords(added)} may now act for people as coordinators. Only people could before.`)
    const opened = POWERS.filter((p) => powerOn(draft, p.key) && !powerOn(read, p.key))
    if (opened.length) out.push(`${listWords(whoOf(members, agentsOf(draft), rolesOf(draft)))} may now ${listWords(opened.map((p) => p.words))}. Only people could before.`)
  }
  return out.length ? `${out.join(' ')} Save asks first.` : ''
}

/** config.validate's warning: a people-only move the change adds while coordinators are named. */
export const COORDINATOR_MOVE_ADDED = 'coordinator_move_added'

/**
 * A coordinator_move_added warning in the card's words, to show beside
 * the move it names: "Coordinators may make this move while Close work is
 * on; it is on." Its detail as sent when it names no power the card knows.
 */
export function moveAddedWords(v: Violation): string {
  const m = /coordinator power ([a-z_]+), (on|off)\b/.exec(v.detail ?? '')
  const p = m && POWERS.find((x) => x.key === m[1])
  if (!m || !p) return v.detail ?? v.code
  return `Coordinators may make this move while ${p.label} is on; it is ${m[2]}.`
}

/**
 * A move's coordinator_power change in words: the moves a coordinator can
 * make now, or no longer can, since they are new, or the order of the
 * columns, a category or an approval put them under another power
 * (BAT-301), and the power by its
 * name on the Coordinators card. on is the moves, by label.
 */
export function coordinatorMoveWords(before: string, after: string, on: readonly string[]): { text: string; sub?: string } {
  const power = `“${POWERS.find((p) => p.key === (after || before))?.label ?? (after || before)}”`
  const what = on.length > 1 ? plural(on.length, 'move') : on[0]
  const text = after ? `A coordinator can now make ${what}, by the power ${power}` : `A coordinator can no longer make ${what}, which the power ${power} allowed`
  return on.length > 1 ? { text, sub: `The moves: ${listWords(on)}` } : { text }
}

// The coordinator's mark on the people's side (the owner's BAT-D55 A):
// who a workspace's config names a coordinator, and which agents hold
// Admin, read on the web from the config and member.list. The chip on an
// act a coordinator did (the bell, Finished) comes from the server's own
// mark on the act, never from here.

/** The config names the agent a coordinator: by its handle, or by a role it acts with there. */
export function namedCoordinator(set: Coordinators | undefined | null, handle: string, roles: readonly string[] | null | undefined): boolean {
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
export function teamMarks(r: Pick<TeamRow, 'kind' | 'handle' | 'memberships'>, settingOf: (ws: string) => Coordinators | undefined | null): { coordinator: boolean; admin: boolean } {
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
