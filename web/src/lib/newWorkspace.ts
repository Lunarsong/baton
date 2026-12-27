// A proposed workspace (BAT-4) in words: what its card says of it, why no
// one can approve it as it stands, and the reason a denial then starts from.
import type { ProposalView } from '../api/types'

type Of = Partial<Pick<ProposalView, 'operation' | 'body' | 'proposed' | 'approver_gone' | 'workspace_facts'>>

/** The workspace a proposal makes; none for another operation's. */
export function newWorkspace(p: Of): { key: string; name: string; admin: string } | undefined {
  if (p.operation !== 'workspace.create') return undefined
  const b = (p.body ?? {}) as { key?: string; name?: string; admin?: string }
  return { key: b.key ?? '', name: b.name ?? '', admin: b.admin ?? '' }
}

const asker = (p: Of) => p.proposed?.by?.handle ?? 'its proposer'

/** Why no one can approve a proposed workspace as it stands, or "". */
export function workspaceStop(p: Of): string {
  const w = newWorkspace(p)
  if (!w) return ''
  if (p.approver_gone) return `${w.admin}, whom it names as admin, no longer runs this server, so no one can approve it. Deny it, and ${asker(p)} can propose it again with someone who does.`
  if (p.workspace_facts?.key_in_use) return `Another workspace has the key ${w.key}, so this can’t be approved. Deny it, and ${asker(p)} can propose another key.`
  return ''
}

/** Why this viewer can't approve a proposed workspace that someone can, or "" for another operation: its admin alone does. */
export function workspaceOthers(p: Of): string {
  const w = newWorkspace(p)
  return w ? `It names ${w.admin} as the new workspace’s admin, so only ${w.admin} can approve it. You can deny it.` : ''
}

/** What a denial of a workspace no one can approve starts from, for its proposer to read, or "". */
export function workspaceDenial(p: Of): string {
  const w = newWorkspace(p)
  if (!w) return ''
  if (p.approver_gone) return `${w.admin} no longer runs this server. Propose it again, naming someone who does as admin.`
  if (p.workspace_facts?.key_in_use) return `The key ${w.key} is already used. Propose it again with another key.`
  return ''
}

/** The workspace a proposed one could be taken for, in a few words, or "". */
export function looksLike(p: Of): string {
  const l = newWorkspace(p) && p.workspace_facts?.looks_like
  if (!l) return ''
  return l.same_name ? `${l.key} has this name too: ${l.name}.` : `Looks like ${l.key}, ${l.name}.`
}
