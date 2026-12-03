// A workspace's workflow as an admin changes it, through config.change.
import { want, type BearerClient, type WebClient } from './api'

interface Edge {
  from: string[]
  to: string
  guards?: Record<string, unknown>
}

/**
 * A config with review_by_other on its move from in-review to
 * awaiting-approval, where an admin ticks it: the Basic workflow ships
 * with it off (R302).
 */
export function withReviewByOther<C extends { workflow: { transitions: Edge[] } }>(cfg: C): C {
  const transitions = cfg.workflow.transitions.map((e) =>
    e.to === 'awaiting-approval' && e.from.includes('in-review') ? { ...e, guards: { ...(e.guards ?? {}), review_by_other: true } } : e,
  )
  return { ...cfg, workflow: { ...cfg.workflow, transitions } }
}

/**
 * Ticks review_by_other on ws's move from in-review to awaiting-approval,
 * through config.change as an admin does. Its tickets in review then wait
 * on someone in the Dashboard's Review and count in the bar (R226).
 */
export async function reviewByOther(c: WebClient | BearerClient, ws = 'PA') {
  const cfg = want(await c.call('GET', `/v1/workspaces/${ws}/config`), 200, 'config.get')
  want(await c.call('PUT', `/v1/workspaces/${ws}/config`, { expected_version: cfg.config_version, config: withReviewByOther(cfg.config) }), 200, 'config.change')
}
