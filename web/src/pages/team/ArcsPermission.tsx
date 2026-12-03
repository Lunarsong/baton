// A person's arcs permission in their opened Team row (arcs plan, ruling 6;
// BAT-D40, BAT-D41, BAT-D44), as team-arcs-permission.html draws qa's:
// None, Propose only and Edit as one choice, "Not saved" once it differs
// from the level held, what each level allows with the chosen one marked,
// what saving does, then Cancel and Save. Save sends member.update's arcs
// alone; access and roles stay as they are. An admin holds edit by its
// access, so an admin's membership shows that in words, with no choice.
import { useId, useRef, useState } from 'react'
import { api, call } from '../../api/client'
import type { MemberView } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Check } from '../../icons'
import { cx } from '../../lib/cx'
import { PERSON_LEVEL_HINTS, PERSON_LEVEL_WORDS, PERSON_LEVELS, personLevel, type PersonLevel } from '../../lib/team'
import { useSubmit } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import { useFocusProposals } from '../arcs/data'
import { WorkspaceChip } from './Chip'
import { staleRefetch } from './MemberDialogs'
import s from './ArcsPermission.module.css'

/** What saving a level does, said before Save (the page's .conseq). */
function Consequence({ handle, level, example }: { handle: string; level: PersonLevel; example?: string }) {
  if (level === 'edit')
    return (
      <>
        Saving lets <b>{handle}</b> change the focus, move projects forward and answer proposals{example ? ' such as ' : ''}
        {example && <span className={s.key}>{example}</span>}. Each change {handle} makes to the focus is a focus version that names {handle}.
      </>
    )
  if (level === 'propose')
    return (
      <>
        Saving lets <b>{handle}</b> propose a change to the focus as a diff, which someone at edit level approves, changes or denies. {handle} cannot change the focus or move a project.
      </>
    )
  return (
    <>
      Saving takes the projects permission from <b>{handle}</b>: {handle} still sees Projects and works a project’s tickets, but cannot propose or change the focus.
    </>
  )
}

export function ArcsPermission({ ws, member, showWs, onSaved }: { ws: string; member: MemberView; showWs: boolean; onSaved: () => Promise<void> }) {
  const toast = useToast()
  const name = useId()
  const group = useRef<HTMLSpanElement>(null)
  const held = personLevel(member)
  const [chosen, setChosen] = useState<PersonLevel>(held)
  const changed = chosen !== held
  // A waiting focus proposal names what an edit level answers, as the page's PA-P9.
  const proposals = useFocusProposals(ws, changed && chosen === 'edit')
  const example = proposals.data?.find((p) => p.proposer !== member.handle)?.key
  const label = `${member.handle}’s projects permission${showWs ? ` in ${ws}` : ''}`
  const focusChosen = () => group.current?.querySelector<HTMLInputElement>('input:checked')?.focus()

  const save = useSubmit(async () => {
    await call(() =>
      api.PATCH('/v1/workspaces/{ws}/members/{handle}', {
        params: { path: { ws, handle: member.handle } },
        body: { expected_version: member.version, arcs: chosen },
      }),
    ).catch(staleRefetch(ws))
    toast(chosen === 'none' ? `${member.handle} no longer holds the projects permission in ${ws}.` : `${member.handle} now holds projects · ${PERSON_LEVEL_WORDS[chosen].toLowerCase()} in ${ws}.`, 'success')
    await onSaved()
    focusChosen()
  })

  if (member.access === 'admin')
    return (
      <p className={s.admin} data-testid="team-arcs-admin" data-ws={ws}>
        {showWs && <WorkspaceChip ws={ws} />}
        <span className={s.strong}>projects · edit</span>
        <span>
          {member.handle} holds edit as an admin of {ws}. An admin gives the projects permission and holds it at edit while their access is admin.
        </span>
      </p>
    )

  return (
    <section className={s.set} aria-label={label} data-testid="team-arcs-set" data-ws={ws}>
      <div className={s.top}>
        {showWs && <WorkspaceChip ws={ws} />}
        {/* Native radios, so the arrow keys move the choice (the grid's change dialog does the same). */}
        <span ref={group} className={s.seg} role="radiogroup" aria-label={label}>
          {PERSON_LEVELS.map((l) => (
            <label key={l} className={cx(s.opt, chosen === l && s.on)}>
              <input type="radio" name={name} value={l} checked={chosen === l} onChange={() => setChosen(l)} />
              {PERSON_LEVEL_WORDS[l]}
            </label>
          ))}
        </span>
        {changed && (
          <span className={s.unsaved} data-testid="team-arcs-unsaved">
            Not saved
          </span>
        )}
      </div>
      <ul className={s.levels} aria-label="What each level allows">
        {PERSON_LEVELS.map((l) => (
          <li key={l} className={cx(chosen === l && s.chosen)} data-level={l} data-on={chosen === l || undefined}>
            <Check size={14} className={s.mark} />
            <b>
              {PERSON_LEVEL_WORDS[l]}
              {chosen === l && <span className="sr-only">, chosen</span>}
            </b>
            <span>{PERSON_LEVEL_HINTS[l]}</span>
          </li>
        ))}
      </ul>
      {changed && (
        <p className={s.conseq} data-testid="team-arcs-conseq">
          <Consequence handle={member.handle} level={chosen} example={example} />
        </p>
      )}
      <ProblemNotice error={save.error} />
      <div className={s.acts}>
        <span className={s.hint}>
          Nothing changes until you save. {member.handle}’s access stays <b>{member.access}</b>.
        </span>
        <Button
          variant="ghost"
          disabled={!changed}
          onClick={() => {
            setChosen(held)
            // The choice goes back to the level held, and focus with it.
            requestAnimationFrame(focusChosen)
          }}
        >
          Cancel<span className="sr-only"> {label}</span>
        </Button>
        <Button busy={save.busy} disabled={!changed} onClick={() => void save.run()}>
          Save<span className="sr-only"> {label}</span>
        </Button>
      </div>
    </section>
  )
}
