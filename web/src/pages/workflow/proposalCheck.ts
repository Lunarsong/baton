// What config.validate, the check a save runs, says of a proposal's config
// against the one stored now: read by the workflow editor's review of it
// and by its card (BAT-298).
import { useEffect, useState } from 'react'
import { api, call } from '../../api/client'
import type { Config, ConfigValidateOut } from '../../api/types'
import { everyChange } from '../../lib/workflowDraft'

/** A config.change proposal's body: the config proposed, its map and the version it was made against. */
export interface ProposedConfig {
  config: Config
  state_map?: Record<string, string>
  expected_version?: number
}

/** The check's answer for proposal pkey, asked again when against changes; undefined until it is read, and for a reader who may not ask. */
export function useProposalCheck(ws: string | undefined, pkey: string, body: ProposedConfig | undefined, against: unknown): ConfigValidateOut | undefined {
  const [check, setCheck] = useState<ConfigValidateOut>()
  useEffect(() => {
    if (!body?.config || !ws) return
    let live = true
    const sent = { config: body.config, ...(body.state_map ? { state_map: body.state_map } : {}) }
    everyChange((full) => call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws }, ...(full ? { query: { full } } : {}) }, body: sent }))).then(
      (r) => live && setCheck(r),
      () => live && setCheck(undefined),
    )
    return () => {
      live = false
    }
    // The proposal's body and what it is compared with decide the answer.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pkey, ws, against])
  return check
}
