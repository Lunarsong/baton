// A workspace setting's switch (slice 2b follow-up plan, section 6): "Others
// may answer" on the authority view (R50) and the provisioning grants'
// switch on the grants page (ruling 10). An admin's click sends
// config.change with the whole config as read and that one setting changed
// (lib/approvals.ts withSetting), so it is a recorded config version like
// any other; anyone else reads the setting and who may change it.
import { api, ApiError, call } from '../api/client'
import { keys } from '../api/queries'
import type { Config } from '../api/types'
import { invalidate } from '../api/useApi'
import { withSetting } from '../lib/approvals'
import { conflictText } from '../lib/problem'
import { useSubmit } from '../lib/useSubmit'
import { Button } from '../ui/Button'
import { Switch } from '../ui/Check'
import { useToast } from '../ui/Toast'
import { useReadOnlyWhy } from './Archived'
import { ProblemNotice } from './ProblemNotice'
import s from './SettingSwitch.module.css'

export interface SettingSwitchProps {
  ws: string
  name: 'others_may_answer' | 'provisioning_grants' | 'assign_on_claim'
  label: string
  on: boolean
  /** What on and off mean, in a sentence each. */
  onText: string
  offText: string
  config: Config
  version: number
  admin: boolean
  /** Why the switch cannot be used now, such as unsaved edits elsewhere. */
  blocked?: string
  onSaved?: (config: Config, version: number) => void
  testid?: string
}

export function SettingSwitch(p: SettingSwitchProps) {
  const toast = useToast()
  const flip = useSubmit(async () => {
    const next = withSetting(p.config, p.name, !p.on) as Config
    const r = await call(() => api.PUT('/v1/workspaces/{ws}/config', { params: { path: { ws: p.ws } }, body: { config: next, expected_version: p.version } }))
    invalidate(keys.config(p.ws))
    toast(`${p.label}: ${!p.on ? 'on' : 'off'}. Saved as config version ${r.config_version}.`, 'success')
    p.onSaved?.(next, r.config_version)
  })
  const err = flip.error instanceof ApiError ? flip.error.problem : undefined
  const id = `setting-${p.name}`
  // Who may change it, or in an archived workspace its banner's words (R397).
  const why = useReadOnlyWhy(p.ws, 'it')
  return (
    <div className={s.setting} data-testid={p.testid ?? id} data-on={p.on ? 'true' : 'false'}>
      {/* account.html's switch row: the setting in bold over its line, then
          the kit's switch with its state in a word beside the track. The
          switch is named by the setting alone and described by its line
          (round 3, R3-29). Anyone who may not change it reads the state in
          the setting's words. */}
      <div className={s.text}>
        <b className={s.label}>
          <span id={`${id}-label`}>{p.label}</span>
          {!p.admin && (
            <>
              : <strong>{p.on ? 'on' : 'off'}</strong>
            </>
          )}
        </b>
        <span className={s.what} id={`${id}-what`}>
          {p.on ? p.onText : p.offText}
        </span>
        {!p.admin && <span className={s.what}>{why}</span>}
        {p.admin && p.blocked && <span className={s.what}>{p.blocked}</span>}
      </div>
      {p.admin && (
        <Switch
          checked={p.on}
          stateWord
          busy={flip.busy}
          disabled={!!p.blocked}
          aria-labelledby={`${id}-label`}
          aria-describedby={`${id}-what`}
          onChange={() => void flip.run()}
          data-testid={`${id}-switch`}
        />
      )}
      {err?.code === 'version_conflict' ? (
        <div role="alert" className={s.conflict}>
          {conflictText('The config', err)} Nothing was saved.{' '}
          <Button size="sm" onClick={() => invalidate(keys.config(p.ws))}>
            Read it again
          </Button>
        </div>
      ) : (
        <ProblemNotice error={flip.error} />
      )}
    </div>
  )
}
