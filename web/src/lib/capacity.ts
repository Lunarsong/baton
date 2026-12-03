// The workspace's capacity, "Agents at once": the config's limits.workspace,
// the most claims held in the workspace at once, 0 or absent for no limit.
// Change focus sets it with one select ("No limit", then 1 to 30) and
// explains it in one line; Config's Capacity card sets it as a plain field
// (R391). A Change focus
// draft that also sets Agents at once is checked here against the drafted
// capacity, as focus.change checks it once the config is saved first
// (internal/focus/validate.go, Validate and Carried): focus.validate reads
// the stored one. Every function is pure.
import type { Config, Violation } from '../api/types'
import { plural } from './format'
import { setLimit } from './limits'
import type { ChangeRow, Draft } from './focusDraft'

/** The most the select offers; a larger stored capacity is offered too. */
export const CAPACITY_MAX = 30

/** The select's options: "No limit", then 1 to 30, and the stored capacity when it is larger. */
export function capacityOptions(stored: number): { value: string; label: string }[] {
  const n = Array.from({ length: CAPACITY_MAX }, (_, i) => i + 1)
  if (stored > CAPACITY_MAX) n.push(stored)
  return [{ value: '0', label: 'No limit' }, ...n.map((i) => ({ value: String(i), label: String(i) }))]
}

/** The capacity in words: "4" or "no limit". */
export function capacityWords(n: number): string {
  return n > 0 ? String(n) : 'no limit'
}

/** The select's one-line explanation, true for every value. */
export function capacityWhy(n: number): string {
  return n > 0
    ? `How many agents work on projects at once; planners count too while they shape. New work stops past ${plural(n, 'agent')}, but no agent’s session is ended.`
    : 'How many agents work on projects at once; planners count too while they shape. With no limit, any number may work at once.'
}

/** The workspace's capacity as a config holds it. */
export function capacityOf(cfg: Config | undefined): number {
  return cfg?.limits?.workspace || 0
}

/** The config with its capacity set; 0 takes limits.workspace out, which is no limit. */
export function withCapacity(cfg: Config, n: number): Config {
  return setLimit(cfg, 'workspace', n > 0 ? n : undefined)
}

/** The capacity's change as The changes list it: "Capacity, 6 agents at once" and "Capacity, no limit". */
export function capacityChange(before: number, after: number): ChangeRow[] {
  const what = (n: number) => (n > 0 ? `${plural(n, 'agent')} at once` : 'no limit')
  return [
    { sign: '-', place: 'Capacity', what: what(before) },
    { sign: '+', place: 'Capacity', what: what(after) },
  ]
}

const minimums = (d: Draft) => d.now.reduce((n, r) => n + (r.at_least || 0), 0)

/**
 * A focus draft's minimums against the capacity drafted with it, as
 * focus.change will check them once the config is saved: a problem when
 * Now's at least adds up past it, a warning instead when the focus as
 * stored was over it already and the draft adds none (Carried).
 */
export function minimumsAgainst(before: Draft, after: Draft, capacity: number): { problems: Violation[]; warnings: Violation[] } {
  const [b, a] = [minimums(before), minimums(after)]
  if (capacity <= 0 || a <= capacity) return { problems: [], warnings: [] }
  const v: Violation = {
    code: 'minimums_over_capacity',
    field: 'now',
    detail: `Now's projects keep at least ${a} agents between them; Agents at once is ${capacity} in this draft. Fix: lower at least on a project in Now, or raise Agents at once.`,
  }
  return b > capacity && a <= b ? { problems: [], warnings: [v] } : { problems: [v], warnings: [] }
}

/**
 * capacity_below_held against the drafted capacity, in focus.validate's
 * words for the stored one: the agents' claims held now (a person's is not
 * counted, R227) past it.
 */
export function heldAgainst(held: { taken: number; ws: string } | undefined, capacity: number): Violation[] {
  if (!held || capacity <= 0 || held.taken <= capacity) return []
  return [
    {
      code: 'capacity_below_held',
      field: 'capacity',
      detail: `Agents hold ${held.taken} claims in ${held.ws} now, above Agents at once of ${capacity} in this draft: nobody is stopped, and new claims wait until enough end.`,
    },
  ]
}

/** The dry run's problems and warnings with the ones it read against the stored capacity replaced by those against the drafted one; held, the agents' claims held now, when read. */
export function withDraftedCapacity(
  check: { violations?: Violation[] | null; warnings?: Violation[] | null },
  before: Draft,
  after: Draft,
  capacity: number,
  held?: { taken: number; ws: string },
): { problems: Violation[]; warnings: Violation[] } {
  const stale = (v: Violation) => v.code === 'minimums_over_capacity' || v.code === 'capacity_below_held'
  const m = minimumsAgainst(before, after, capacity)
  return {
    problems: [...(check.violations ?? []).filter((v) => !stale(v)), ...m.problems],
    warnings: [...(check.warnings ?? []).filter((v) => !stale(v)), ...m.warnings, ...heldAgainst(held, capacity)],
  }
}
