// A prepared config.change from a refusal (find-step plan, section 9):
// duplicate_state_missing's fix_call, a PUT of the workspace's whole config
// with the duplicate state and its unmerge move added, at the version it
// was made from. The merge dialog's Open Config carries it in the router's
// state to Config's workflow card, which shows it as a diff with Apply, as
// the workflow editor does. The state goes with its history entry: a page
// opened afresh shows no prepared change, and merging again prepares one.
import type { ProblemDoc } from '../api/client'
import type { Config } from '../api/types'

export interface Prepared {
  /** The whole config, as the refusal prepared it. */
  config: Config
  /** The config's version it was made from. */
  expected_version: number
}

/** The refusal's prepared config.change for ws's config; undefined for any other refusal. */
export function preparedOf(p: Pick<ProblemDoc, 'code' | 'fix_call'> | undefined, ws: string): Prepared | undefined {
  const f = p?.fix_call
  if (p?.code !== 'duplicate_state_missing' || !f || f.method !== 'PUT' || f.path !== `/v1/workspaces/${ws}/config`) return undefined
  return preparedFrom({ prepared: f.body })
}

/** The router state that carries a prepared change. */
export function preparedState(x: Prepared): { prepared: Prepared } {
  return { prepared: x }
}

/**
 * The prepared change a location's state carries, whole, or undefined: the
 * state's own object, so it stays the same from one render to the next.
 */
export function preparedFrom(state: unknown): Prepared | undefined {
  const x = (state as { prepared?: Partial<Prepared> } | null | undefined)?.prepared
  if (!x || typeof x !== 'object' || !x.config?.workflow || typeof x.expected_version !== 'number') return undefined
  return x as Prepared
}
