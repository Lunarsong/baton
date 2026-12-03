// Where a problem that stops a save is drawn (slice 2d plan, section 6;
// workflow-editor.html, "Problems that stop a save"): on its column and its
// row, in words, with how to fix it. config.validate names a state by its
// key (workflow.states.<key>), by its index in the config sent
// (workflow.states[i]), through a move (workflow.transitions[i].from[j]),
// through the map (state_map.<key>) or as the initial state.

import type { Config, Violation } from '../api/types'
import { projectWords } from './problem'

export type ProblemTab = 'states' | 'moves' | 'fields'

export interface ProblemAt {
  /** The state it is drawn on, or '' when it names none. */
  state: string
  /** The setting it names (awaits_human, category, required_fields, …), or ''. */
  part: string
  /** The tab that holds that setting. */
  tab: ProblemTab
}

const PART_TAB: Record<string, ProblemTab> = { required_fields: 'fields', required_one_of: 'fields' }

/** The state and setting a problem names in the config sent (cfg). */
export function problemAt(v: Pick<Violation, 'field'>, cfg: Config): ProblemAt {
  const f = v.field ?? ''
  const states = cfg.workflow.states ?? []
  const of = (state: string, part = '', tab?: ProblemTab): ProblemAt => ({ state, part, tab: tab ?? PART_TAB[part] ?? 'states' })
  let m = /^workflow\.states\[(\d+)\](?:\.([a-z_]+))?/.exec(f)
  if (m) return of(states[Number(m[1])]?.name ?? '', m[2] ?? '')
  m = /^workflow\.states\.([^.[\]]+)(?:\.([a-z_]+))?/.exec(f)
  if (m) return of(m[1], m[2] ?? '')
  m = /^workflow\.transitions\[(\d+)\](?:\.from\[(\d+)\])?/.exec(f)
  if (m) {
    const t = cfg.workflow.transitions?.[Number(m[1])]
    return of((m[2] !== undefined ? t?.from?.[Number(m[2])] : t?.from?.[0]) ?? '', '', 'moves')
  }
  m = /^state_map\.(.+)$/.exec(f)
  if (m) return of(m[1], 'state_map')
  if (f === 'workflow.initial') return of(cfg.workflow.initial ?? '', 'initial')
  return of('')
}

export interface ProblemWords {
  /** What is wrong, in the state's own name. */
  what: string
  /** How to fix it, or '' where the server's words say it. */
  fix: string
  /** The state's moves are where it is fixed. */
  moves: boolean
}

const tickets = (n: number) => (n === 1 ? '1 ticket' : `${n} tickets`)

/** A problem in words (the drawn page's), falling back to the server's detail. */
export function problemWords(v: Violation, at: ProblemAt, label: (key: string) => string, count: number): ProblemWords {
  const s = at.state ? label(at.state) : ''
  const held = count > 0 ? `its ${tickets(count)}` : 'its tickets'
  const server = projectWords(v.detail) || [v.code.replace(/_/g, ' '), v.field].filter(Boolean).join(': ')
  switch (s ? v.code : '') {
    case 'approval_no_exit':
      return {
        what: `${s} waits for a person, but no human-only move leads from ${s} to an open state, so ${held} could never be approved.`,
        fix: `Make a move from ${s} to an open state human only, or turn Awaits a human off.`,
        moves: true,
      }
    case 'category_in_use':
      return { what: `${s} holds ${tickets(count)}, and its new category would close or reopen them with no move.`, fix: `Keep ${s}’s category, or move its tickets out first.`, moves: false }
    case 'dead_end_in_use':
      return { what: `${s} holds ${tickets(count)} and has no move out.`, fix: `Allow a move out of ${s}, or move its tickets out first.`, moves: true }
    case 'state_in_use':
      return { what: `${s} is removed while it holds ${tickets(count)}.`, fix: `Choose where its tickets go, or keep ${s}.`, moves: false }
    case 'remap_invalid':
    case 'remap_terminal':
      return { what: server, fix: `Choose another state for ${s}’s tickets.`, moves: false }
    default:
      return { what: server, fix: '', moves: at.tab === 'moves' }
  }
}

/** Problems by the state they are drawn on; those that name none under ''. */
export function problemsByState(vs: readonly Violation[], cfg: Config): Map<string, { v: Violation; at: ProblemAt }[]> {
  const out = new Map<string, { v: Violation; at: ProblemAt }[]>()
  for (const v of vs) {
    const at = problemAt(v, cfg)
    const list = out.get(at.state) ?? []
    list.push({ v, at })
    out.set(at.state, list)
  }
  return out
}
