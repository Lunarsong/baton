// A prepared change (find-step plan, section 9): duplicate_state_missing's
// config.change, carried from the merge dialog's Open Config, shown in
// Config's workflow card and above the workflow editor's map. Its changes
// come from the check a save runs (config.validate), drawn as the editor's
// diff; Apply sends the whole config as the refusal prepared it, at the
// version it was made from, as the admin's own edit (adding a state lowers
// no human-only rule, so no proposal is asked). A config saved since says
// so, and Apply is gone: merging again prepares a fresh one.
import { useEffect, useState, type ReactNode } from 'react'
import { api, call } from '../../api/client'
import { keys } from '../../api/queries'
import type { Config, ConfigValidateOut } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Warning } from '../../icons'
import type { Prepared } from '../../lib/prepared'
import { useSubmit } from '../../lib/useSubmit'
import { stateLabel } from '../../lib/workflow'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import { ChangeList, splitNotes, violationWords } from './dialogs'
import pc from './PreparedChange.module.css'
import s from './Workflow.module.css'

export interface PreparedChangeProps {
  ws: string
  prepared: Prepared
  /** The config's version stored now. */
  version: number
  /** Saved: the config as applied and its new version. */
  onApplied: (config: Config, version: number) => void
  /** Not now: the change is put away, nothing saved. */
  onDismiss: () => void
  /** Another way to it, such as the workflow editor's. */
  more?: ReactNode
}

export function PreparedChange({ ws, prepared, version, onApplied, onDismiss, more }: PreparedChangeProps) {
  const toast = useToast()
  const [check, setCheck] = useState<ConfigValidateOut>()
  useEffect(() => {
    let live = true
    call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws } }, body: { config: prepared.config } })).then(
      (r) => live && setCheck(r),
      () => live && setCheck(undefined),
    )
    return () => {
      live = false
    }
  }, [ws, prepared])
  const stale = version !== prepared.expected_version
  const apply = useSubmit(async () => {
    const r = await call(() => api.PUT('/v1/workspaces/{ws}/config', { params: { path: { ws } }, body: { config: prepared.config, expected_version: prepared.expected_version } }))
    toast(`Config saved: version ${r.config_version}. Tickets in ${ws} can be merged now.`, 'success')
    invalidate(keys.config(ws))
    invalidate(`board.get:${ws}`)
    onApplied(prepared.config, r.config_version)
  })
  const label = (key: string) => stateLabel(prepared.config, key)
  // A coordinator_move_added warning shows beside its move.
  const { placed, rest: warnings } = splitNotes(check?.changes ?? [], check?.warnings ?? [])
  return (
    <section className={pc.panel} aria-labelledby="prepared-h" data-testid="prepared-change">
      <h3 className={pc.head} id="prepared-h">
        A prepared change: the duplicate state
      </h3>
      <p className={pc.why}>Merging a ticket into another needs a duplicate state, and the move from it back to ready that unmerges. This change adds both to {ws}’s workflow; nothing else changes.</p>
      {check && <ChangeList changes={check.changes ?? []} more={check.changes_more ?? 0} label={label} effects={check.effects ?? []} notes={placed} />}
      {warnings.length > 0 && (
        <ul className={`${s.fx} ${s.warn}`} data-testid="prepared-warnings">
          {warnings.map((v, i) => (
            <li key={i}>
              <Warning size={14} />
              <span>{violationWords(v)}</span>
            </li>
          ))}
        </ul>
      )}
      {stale && (
        <Alert tone="warning" testid="prepared-stale">
          The config changed after this change was prepared: version {version} is saved now. Mark the ticket as a duplicate again for a fresh one.
        </Alert>
      )}
      <ProblemNotice error={apply.error} />
      <div className={pc.acts}>
        {!stale && (
          <Button variant="primary" size="sm" busy={apply.busy} onClick={() => void apply.run()} data-testid="prepared-apply">
            Apply
          </Button>
        )}
        {more}
        <Button variant="ghost" size="sm" onClick={onDismiss} data-testid="prepared-dismiss">
          Not now
        </Button>
      </div>
    </section>
  )
}
