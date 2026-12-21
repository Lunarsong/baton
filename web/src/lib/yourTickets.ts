// Your tickets (BAT-244, D114 B with A's rows): the tickets a person filed
// or is assigned, in every workspace in scope. The web asks each workspace
// in turn, ticket.list created_by=me and assignee=me, and merges the two
// lists here by key, so a ticket both filed and assigned counts once.
import type { components } from '../api/schema'
import { midSentence } from './finished'
import { plainLabel, stateLabel } from './workflow'

export type Whose = 'all' | 'assigned' | 'filed'
export type Status = 'open' | 'done' | 'any'

/** One row of a workspace's ticket.list, as far as this list reads it. */
export interface ListedTicket {
  key: string
  title: string
  type: string
  state: string
  category?: string
  updated_at?: number
}

/** One workspace's two lists: what the person filed, and what they are assigned. */
export interface WorkspaceLists {
  ws: string
  name: string
  filed: ListedTicket[]
  assigned: ListedTicket[]
}

export interface YourTicket extends ListedTicket {
  ws: string
  wsName: string
  filed: boolean
  assigned: boolean
}

/** Done or closed: a state's category that is no longer open. */
export const isDone = (category?: string) => category === 'done' || category === 'closed'

/** Every workspace's lists as one list, each ticket once, the latest change first. */
export function mergeYours(lists: WorkspaceLists[]): YourTicket[] {
  const by = new Map<string, YourTicket>()
  for (const l of lists) {
    for (const [rows, filed] of [[l.filed, true], [l.assigned, false]] as const) {
      for (const r of rows) {
        const had = by.get(r.key)
        const t = had ?? { ...r, ws: l.ws, wsName: l.name, filed: false, assigned: false }
        if (filed) t.filed = true
        else t.assigned = true
        by.set(r.key, t)
      }
    }
  }
  return [...by.values()].sort((a, b) => (b.updated_at ?? 0) - (a.updated_at ?? 0) || a.key.localeCompare(b.key))
}

/**
 * A row's state as its chip shows it, as Finished's Now does: its label in
 * its type's workflow (a project's in the project workflow), else its key in
 * words, mid-sentence.
 */
export function stateName(cfg: Pick<components['schemas']['ConfigGetOut'], 'config' | 'arc_workflow_effective'> | undefined, type: string, state: string): string {
  const arc = cfg && type === (cfg.config.arc_type || 'arc')
  const l = stateLabel(arc ? { ...cfg.config, workflow: cfg.arc_workflow_effective } : cfg?.config, state)
  return midSentence(l === state ? plainLabel(state) : l)
}

/** The Yours as column: Filed, Assigned, or Filed, assigned. */
export function yoursAs(t: YourTicket): string {
  return t.filed && t.assigned ? 'Filed, assigned' : t.assigned ? 'Assigned' : 'Filed'
}

export const ofWhose = (t: YourTicket, whose: Whose) => (whose === 'filed' ? t.filed : whose === 'assigned' ? t.assigned : t.filed || t.assigned)

export const ofStatus = (t: YourTicket, status: Status) => (status === 'open' ? !isDone(t.category) : status === 'done' ? isDone(t.category) : true)

/** The Not done and Done counts above the table, for the chosen tab. */
export function statusCounts(rows: YourTicket[], whose: Whose): { open: number; done: number } {
  const w = rows.filter((t) => ofWhose(t, whose))
  return { open: w.filter((t) => !isDone(t.category)).length, done: w.filter((t) => isDone(t.category)).length }
}

export interface YourFilter {
  whose: Whose
  status: Status
  /** State menu values: c:<category> or a state's own name. */
  states: string[]
  types: string[]
}

/** The rows the table shows under the tabs, the switch and the menus. */
export function filterYours(rows: YourTicket[], f: YourFilter): YourTicket[] {
  return rows.filter(
    (t) =>
      ofWhose(t, f.whose) &&
      ofStatus(t, f.status) &&
      (f.states.length === 0 || f.states.some((v) => v === `c:${t.category}` || v === t.state)) &&
      (f.types.length === 0 || f.types.includes(t.type)),
  )
}
