// Who a question or a decision is addressed to (ruling R94): one list for
// the Ask dialog, the composer and the raise form, members grouped as people and
// agents, then roles, then "any human"; whether the choice comes back to
// the asker; and, for an agent, the decision kinds it may answer, judged
// as the server's agentCould does (internal/decision/authority.go): a kind
// that is not human-only and admits any agent, or a role the agent holds.
import type { ConnectionRow, DecisionKind, MemberView } from '../api/types'
import type { Option } from '../ui/Select'
import { memberGroups } from '../ui/picker/groups'
import type { PickerGroup } from '../ui/picker/types'
import { humanOnlyKind } from './decisions'
import { guard } from './guard'

const questionDefault = guard('ui_question_default', "a question starts with no addressee, so one asked without opening the picker is refused, or reaches nobody it is owed to")

export interface Asker {
  handle: string
  /** The asker's role labels in the workspace. */
  roles: readonly string[]
  human: boolean
}

/** Members who can answer: neither viewers nor (by their access) unable to write. */
function answerers(members: readonly MemberView[]): MemberView[] {
  return members.filter((m) => m.access !== 'viewer')
}

/**
 * The addressee choices, grouped: Anyone (any human), People, Agents (each
 * marked "agent"), Roles. self: whether the asker's own handle is offered
 * (a question never is; ruling R94).
 */
export function addresseeOptions(members: readonly MemberView[], asker: Pick<Asker, 'handle'>, opts: { self?: boolean; choose?: string } = {}): Option[] {
  const list = answerers(members)
  const roles = [...new Set(list.flatMap((m) => m.roles ?? []))].sort()
  const mine = (m: MemberView) => m.handle === asker.handle && !opts.self
  const people = list.filter((m) => m.kind === 'human' && !mine(m)).sort((a, b) => a.handle.localeCompare(b.handle))
  const agents = list.filter((m) => m.kind === 'agent' && !mine(m)).sort((a, b) => a.handle.localeCompare(b.handle))
  return [
    { value: '', label: opts.choose ?? 'Choose who answers…' },
    { value: 'any_human', label: 'Any human', group: 'Anyone' },
    ...people.map((m) => ({ value: m.handle, label: m.handle === asker.handle ? `${m.handle} (you)` : m.handle, group: 'People' })),
    ...agents.map((m) => ({ value: m.handle, label: `${m.handle} (agent)`, group: 'Agents' })),
    ...roles.map((r) => ({ value: `role:${r}`, label: `Role ${r}`, group: 'Roles' })),
  ]
}

/**
 * A question's To in the grouped picker (BAT-226): Agents and People who
 * can answer, the asker left out (a question never asks its asker, R94),
 * then Roles; Any human goes after them as the picker's extra row.
 */
export function questionGroups(members: readonly MemberView[], asker: Pick<Asker, 'handle'>): PickerGroup[] {
  return memberGroups(members, { canHold: (m) => m.access !== 'viewer' })
    .map((g) => (g.kind === 'roles' ? g : { ...g, options: g.options.filter((o) => o.value !== asker.handle) }))
    .filter((g) => g.options.length > 0)
}

/**
 * Whom a question on a ticket is addressed to before the asker chooses
 * (R306): who works it, the live claim's holder; else the agent that last
 * updated its summary; else the ticket's assignee when it has exactly
 * one. Never the asker, and only a member who can answer. "" when none
 * applies, and the asker chooses.
 */
export function defaultAddressee(o: { holder?: string; assignees: readonly string[]; summaryBy?: { handle?: string; kind?: string }; members: readonly MemberView[]; asker: Pick<Asker, 'handle'> }): string {
  if (questionDefault.off()) return ''
  const can = new Set(answerers(o.members).map((m) => m.handle))
  const ok = (h: string | undefined): h is string => !!h && h !== o.asker.handle && can.has(h)
  if (ok(o.holder)) return o.holder
  if (o.summaryBy?.kind === 'agent' && ok(o.summaryBy.handle)) return o.summaryBy.handle
  if (o.assignees.length === 1 && ok(o.assignees[0])) return o.assignees[0]
  return ''
}

/** The member an addressee names, if it names one. */
export function memberOf(addressee: string, members: readonly MemberView[]): MemberView | undefined {
  if (!addressee || addressee === 'any_human' || addressee.startsWith('role:')) return undefined
  return members.find((m) => m.handle === addressee)
}

/**
 * Why a request to addressee would come back to the asker, in words, or
 * '': "This goes to you.", "This goes to you, as role owner."
 */
export function backToAsker(addressee: string, asker: Asker): string {
  if (!addressee) return ''
  if (addressee === asker.handle) return 'This goes to you: you would answer it yourself.'
  if (addressee.startsWith('role:')) {
    const r = addressee.slice(5)
    if (asker.roles.includes(r)) return `This goes to you, as role ${r}: you could answer it yourself.`
  }
  if (addressee === 'any_human' && asker.human) return 'Any human may answer it, you included.'
  return ''
}

/**
 * Whether an agent member may answer a decision of kind k addressed to it
 * by handle: the kind is not human-only, and admits any agent or a role
 * the agent holds (the server's agentCould).
 */
export function agentMayAnswer(k: DecisionKind, agent: Pick<MemberView, 'roles'>): boolean {
  if (humanOnlyKind(k)) return false
  const by = k.answerable_by ?? []
  if (by.includes('any')) return true
  const held = agent.roles ?? []
  return by.some((a) => a.startsWith('role:') && held.includes(a.slice(5)))
}

/**
 * Whether some agent could answer a decision of kind k addressed to role
 * r: never for role owner, which makes a request human-only; otherwise an
 * agent member holds r and the kind admits any agent, or agents in r.
 */
export function roleAgentsMayAnswer(k: DecisionKind, role: string, members: readonly MemberView[]): boolean {
  if (humanOnlyKind(k) || role === 'owner') return false
  const by = k.answerable_by ?? []
  if (!by.includes('any') && !by.includes(`role:${role}`)) return false
  return answerers(members).some((m) => m.kind === 'agent' && (m.roles ?? []).includes(role))
}

/** The kinds an agent may answer, and the rest, each in the order given. */
export function kindsForAgent(kinds: readonly DecisionKind[], agent: Pick<MemberView, 'roles'>): { may: DecisionKind[]; not: DecisionKind[] } {
  const may = kinds.filter((k) => agentMayAnswer(k, agent))
  return { may, not: kinds.filter((k) => !may.includes(k)) }
}

/** Why an agent may not answer kind k, in words. */
export function whyAgentMayNot(k: DecisionKind): string {
  if (humanOnlyKind(k)) return `${k.name} is humans only`
  const roles = (k.answerable_by ?? []).filter((a) => a.startsWith('role:')).map((a) => a.slice(5))
  return `${k.name} needs an agent with role ${roles.join(' or ')}`
}

export type DecideScope = { holds: true; connections: string[]; maybe: boolean } | { holds: false; sure: boolean }

/**
 * Whether one of the agent's connections that are not revoked, in ws, has
 * the decide scope: a fact about what it was given, not about whether it
 * runs now (review q-07). maybe is true when each such connection's
 * workspace list was cut, so it may or may not be in ws. sure is false when
 * the caller sees only some connections (one who is not an admin sees
 * those they answer for): then "none seen" proves nothing.
 */
export function decideScope(connections: readonly ConnectionRow[], agent: string, ws: string, seesAll: boolean): DecideScope {
  const listed = (c: ConnectionRow) => (c.workspaces ?? []).includes(ws)
  const cut = (c: ConnectionRow) => !listed(c) && (c.workspaces_count ?? 0) > (c.workspaces ?? []).length
  const mine = connections.filter((c) => c.agent === agent && !c.revoked_at && (listed(c) || cut(c)))
  const with_ = mine.filter((c) => (c.scopes ?? []).includes('decide'))
  return with_.length ? { holds: true, connections: with_.map((c) => c.host_label), maybe: with_.every(cut) } : { holds: false, sure: seesAll }
}
