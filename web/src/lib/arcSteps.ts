// The Arc workflow tab's reading (arc-steps-compare.html, option B): the arc
// workflow's moves from each step to each, and who may make one, in words.
// Who moves an arc is the arcs permission's, narrowed by the move's guards,
// as the server's arcMove reads it: a human-only move needs a person at
// edit; the move out of a step the arcs approvers approve, a person at edit
// or an agent at edit and approve; any other move, whoever may move tickets.
import type { components } from '../api/schema'
import type { Config } from '../api/types'
import { edgeOf } from './workflowDraft'

type Workflow = components['schemas']['Workflow']

export interface ArcMove {
  from: string
  to: string
  /** The move's label with its first letter raised ("Approve plan"), or "". */
  label: string
  humanOnly: boolean
  who: string
}

/** The arc workflow as a config, for the workflow editor's helpers. */
export function arcConfig(wf: Workflow): Config {
  return { workflow: wf, fields: {} } as unknown as Config
}

/** Each move the arc workflow allows, by its steps' order: rows, then columns. */
export function arcMoves(wf: Workflow): ArcMove[] {
  const cfg = arcConfig(wf)
  const states = wf.states ?? []
  const out: ArcMove[] = []
  for (const f of states) {
    for (const t of states) {
      const e = f.name === t.name ? undefined : edgeOf(cfg, f.name, t.name)?.edge
      if (!e) continue
      const g = e.guards ?? {}
      const who = g.human_only
        ? `A person at edit level${g.requires_reason ? ', with a reason' : ''}; never an agent`
        : f.approvers
          ? 'A person at edit level, or an agent at edit and approve: the projects permission decides'
          : `Anyone who may move tickets${g.requires_claim ? ', once they claim the project' : ''}`
      const label = e.label ? e.label[0].toUpperCase() + e.label.slice(1) : ''
      out.push({ from: f.name, to: t.name, label, humanOnly: !!g.human_only, who })
    }
  }
  return out
}

/** The move the tab opens on: the first approval, out of an approvers step and not human only. */
export function firstApproval(wf: Workflow, moves: readonly ArcMove[]): ArcMove | undefined {
  const approves = new Set((wf.states ?? []).filter((s) => s.approvers).map((s) => s.name))
  return moves.find((m) => approves.has(m.from) && !m.humanOnly) ?? moves[0]
}
