// The Share panel (R406 part 4; pair-2-share): people and roles, picked
// in the grouped picker (BAT-226: People, then Roles with who holds each;
// each pick a chip), and one of two levels: weigh in (each leans with a
// line; you decide) or decide / approve. A decision's Decide offers "I
// confirm": the sharer ratifies the answer.

import { useId, useLayoutEffect, useRef, useState } from 'react'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Button } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { GroupedPicker } from '../../ui/picker/Picker'
import type { PickerGroup } from '../../ui/picker/types'
import s from './SharePanel.module.css'

export interface ShareLevel {
  value: string
  /** The level's name, bold: "Weigh in". */
  name: string
  /** What it lets them do: "each leans on an option with a line; you decide". */
  words: string
}

export interface SharePanelProps {
  /** "Share PA-D2". */
  title: string
  /** People, then Roles: whom it may be shared with (shareChoices). */
  choices: PickerGroup[]
  /** The choices are people alone, so no word here names a role. */
  people?: boolean
  levels: ShareLevel[]
  /** The level that offers "I confirm" (a decision's decide). */
  confirmLevel?: string
  /** Sends the share; a refusal stays in the panel. */
  onShare: (to: string[], level: string, confirm: boolean) => Promise<void>
  onCancel: () => void
  testid?: string
}

export function SharePanel(p: SharePanelProps) {
  const id = useId()
  const [to, setTo] = useState<string[]>([])
  const [level, setLevel] = useState(p.levels[0]?.value ?? '')
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  // Closed, sent or not, it gives the focus back to what opened it, unless the focus has gone elsewhere.
  const panel = useRef<HTMLElement>(null)
  useLayoutEffect(() => {
    const from = document.activeElement
    const el = panel.current
    return () => {
      const at = document.activeElement
      if (from instanceof HTMLElement && (!at || at === document.body || el?.contains(at))) from.focus()
    }
  }, [])
  async function share() {
    setBusy(true)
    setError(undefined)
    try {
      await p.onShare(to, level, confirm && level === p.confirmLevel)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <section ref={panel} className={s.panel} aria-labelledby={`${id}-t`} data-testid={p.testid ?? 'share-panel'}>
      <h3 className={s.title} id={`${id}-t`}>
        {p.title}
      </h3>
      <GroupedPicker label={p.people ? 'With people' : 'With people or roles'} groups={p.choices} multi value={to} onChange={setTo} placeholder={p.people ? 'Search people' : 'Search people and roles'} empty="No one yet" disabled={busy} testid="share-to" />
      <fieldset className={s.levels}>
        <legend className={s.label}>They may</legend>
        {p.levels.map((l) => (
          <label key={l.value} className={s.level}>
            <input type="radio" name={`${id}-level`} value={l.value} checked={level === l.value} onChange={() => setLevel(l.value)} data-testid={`share-level-${l.value}`} />
            <span>
              <strong>{l.name}</strong>: {l.words}
            </span>
          </label>
        ))}
      </fieldset>
      {p.confirmLevel && level === p.confirmLevel && (
        <Checkbox label="I confirm: I ratify the answer they give" checked={confirm} onChange={(e) => setConfirm(e.target.checked)} data-testid="share-confirm" />
      )}
      {error !== undefined && <ProblemNotice error={error} />}
      <div className={s.actions}>
        <Button variant="primary" onClick={() => void share()} disabled={busy || to.length === 0} data-testid="share-send">
          Share
        </Button>
        <Button variant="ghost" onClick={p.onCancel} disabled={busy} data-testid="share-cancel">
          Cancel
        </Button>
      </div>
    </section>
  )
}
