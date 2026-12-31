// A proposed workspace (BAT-4) in words: what its card says of it, why no
// one can approve it as it stands, and the reason a denial then starts from.
import type { ProposalView } from '../api/types'

type Of = Partial<Pick<ProposalView, 'key' | 'operation' | 'body' | 'proposed' | 'approver_gone' | 'workspace_facts'>>

const asker = (p: Of) => p.proposed?.by?.handle ?? 'its proposer'
/** "a", "a and b", "a, b and c"; a comma before the last where it holds an "and" of its own. */
export const list = (w: readonly string[]) => (w.length < 2 ? (w[0] ?? '') : `${w.slice(0, -1).join(', ')}${w.at(-1)!.includes(' and ') ? ',' : ''} and ${w.at(-1)}`)

/** Its proposer let in as the workspace is made: the agent, its roles there in words, and what its connection may do. */
export interface Join {
  agent: string
  roles: string
  scopes: readonly string[]
}

/** The workspace a proposal makes, and who joins it; none for another operation's. */
export function newWorkspace(p: Of): { key: string; name: string; admin: string; join?: Join } | undefined {
  if (p.operation !== 'workspace.create') return undefined
  const b = (p.body ?? {}) as { key?: string; name?: string; admin?: string; join?: { roles?: string[]; scopes?: string[] } }
  const join = b.join && { agent: asker(p), roles: list(b.join.roles ?? []), scopes: b.join.scopes ?? [] }
  return { key: b.key ?? '', name: b.name ?? '', admin: b.admin ?? '', ...(join && { join }) }
}

/** What each permission lets an agent do in a workspace, after "can", in the order they are said. */
const CAN: Record<string, string[]> = {
  read: ['read'],
  write: ['write'],
  claim: ['claim tickets'],
  attach: ['attach files'],
  propose: ['propose'],
}
/** The same for those that a person weighs before giving them, the furthest-reaching first. */
const POWERS: Record<string, string[]> = {
  provision: ['add connections and agents where an admin allows it'],
  arcs_approve: ['change the focus without asking', 'approve plans', 'accept outcomes'],
  arcs: ['change the focus without asking'],
  arcs_propose: ['propose changes to the focus'],
  decide: ['answer the decisions its roles cover'],
}
// write holds claim, and each level of the projects permission those before it.
const WITHIN: Record<string, string[]> = { claim: ['write'], arcs_propose: ['arcs', 'arcs_approve'], arcs: ['arcs_approve'] }
const said = (scopes: readonly string[], words: Record<string, string[]>) =>
  Object.keys(words).filter((s) => scopes.includes(s) && !WITHIN[s]?.some((w) => scopes.includes(w))).flatMap((s) => words[s]!)

/** What an agent that joins may do there beyond reading, writing and proposing, by its connection's permissions; '' for nothing. One with no words here is named, first. */
export function joinPowers(scopes: readonly string[]): string {
  const all = [...scopes.filter((s) => !CAN[s] && !POWERS[s]).map((s) => `use the permission ${s}`), ...said(scopes, POWERS)]
  return all.length ? `It can ${list(all)} there.` : ''
}

/** The rest of what it may do there. */
export function joinCan(scopes: readonly string[]): string {
  const can = said(scopes, CAN)
  return can.length ? `It can ${joinPowers(scopes) && 'also '}${list(can)} there, and is not an admin` : 'It is not an admin'
}

/** Everything the permissions let it do, those that another holds too. */
const all = (scopes: readonly string[]) => {
  const words = { ...POWERS, ...CAN }
  const held = [...Object.keys(words).filter((s) => scopes.includes(s) || WITHIN[s]?.some((w) => scopes.includes(w))), ...scopes.filter((s) => !words[s])]
  return [...new Set(held.flatMap((s) => words[s] ?? [`use the permission ${s}`]))]
}

/** What it can do with the permissions after that it could not with those before. */
export const canGained = (before: readonly string[], after: readonly string[]) => all(after).filter((w) => !all(before).includes(w))

/** The workspace it was proposed in, which its approver is a member of. */
const home = (p: Of) => p.key?.replace(/-P\d+$/, '') ?? 'its workspace'
/** Why the person it names can approve it no more. */
const left = (p: Of) => `no longer runs this server or has left ${home(p)}`

/** Why no one can approve a proposed workspace as it stands, or "". */
export function workspaceStop(p: Of): string {
  const w = newWorkspace(p)
  if (!w) return ''
  if (p.approver_gone) return `${w.admin}, whom it names as admin, ${left(p)}, so no one can approve it. Deny it, and ${asker(p)} can propose it again with someone in ${home(p)} who runs this server.`
  if (p.workspace_facts?.key_in_use) return `Another workspace has the key ${w.key}, so this can’t be approved. Deny it, and ${asker(p)} can propose another key.`
  if (p.workspace_facts?.join_changed) return `The connection ${asker(p)} would join over has changed or ended since, so what this says it can do there is no longer true, and this can’t be approved. Deny it, and ${asker(p)} can propose it again.`
  return ''
}

/** Why this viewer can't approve a proposed workspace that someone can, or "" for another operation: its admin alone does. */
export function workspaceOthers(p: Of): string {
  const w = newWorkspace(p)
  return w ? `Only ${w.admin} can approve it, because ${asker(p)} named them as the workspace’s admin. You can deny it.` : ''
}

/** What a denial of a workspace no one can approve starts from, for its proposer to read, or "". */
export function workspaceDenial(p: Of): string {
  const w = newWorkspace(p)
  if (!w) return ''
  if (p.approver_gone) return `${w.admin} ${left(p)}. Propose it again, naming someone in ${home(p)} who runs it.`
  if (p.workspace_facts?.key_in_use) return `The key ${w.key} is already used. Propose it again with another key.`
  if (p.workspace_facts?.join_changed) return 'Your connection has changed or ended since you proposed this. Propose it again.'
  return ''
}
