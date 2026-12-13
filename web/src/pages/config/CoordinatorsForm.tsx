// Config's Coordinators card (D51 A, settings/shots/A-*): the agents and
// roles a workspace names as coordinators, the Admin agents line, the 15
// powers in six groups of switch rows, what stays a person's, the amber
// line for what a save opens, and the line on where acts are listed. A member who is
// not an admin reads each power as "Close work: on", with no control.
import { Link } from 'react-router'
import type { Config, Violation } from '../../api/types'
import { useMembers } from '../../api/queries'
import { useReadOnlyWhy } from '../../components/Archived'
import { Warning } from '../../icons'
import { adminAgents, coordinatorFloor, holdersOf, KEPT, listWords, POWER_GROUPS, powerOn, withCoordinators, type MemberLike } from '../../lib/coordinators'
import { cx } from '../../lib/cx'
import { Switch } from '../../ui/Check'
import s from '../ConfigCards.module.css'
import { ChipList } from './ApproveByReviewForm'
import m from './CoordinatorsForm.module.css'
import { finishedHref } from '../../lib/finished'

export interface CoordinatorsFormProps {
  ws: string
  read: Config
  draft: Config
  setDraft: (c: Config) => void
  ro: boolean
  /** The save's problems on this card. */
  violations: readonly Violation[]
}

export function CoordinatorsForm(p: CoordinatorsFormProps) {
  const why = useReadOnlyWhy(p.ws, 'them')
  const list = useMembers(p.ws)
  const members: readonly MemberLike[] = list.data?.members ?? []
  // Who holds a role, and who holds Admin, are said once the members are read.
  const loaded = !!list.data
  const agents = p.draft.coordinators?.agents ?? []
  const roles = p.draft.coordinators?.roles ?? []
  const held = holdersOf(members, roles)
  const admins = adminAgents(members)
  const floor = p.ro ? '' : coordinatorFloor(p.read, p.draft, members)
  return (
    <>
      <p className={s.why}>Coordinators are agents that may act for people in {p.ws}. Each power below opens one kind of act to them; what a power leaves off stays a person’s.</p>
      <div className={s.rows}>
        <div className={s.row}>
          <span className={s.l} id="coord-agents-l">
            Coordinator agents
          </span>
          <ChipList
            id="coord-agents"
            label="Coordinator agents"
            values={agents}
            options={members.filter((x) => x.kind === 'agent').map((x) => x.handle)}
            addText="Add agent"
            chipClass={m.agent}
            ro={p.ro}
            onChange={(v) => p.setDraft(withCoordinators(p.draft, { agents: v }))}
          />
          <span className={s.hint}>{agents.length || !p.ro ? `Agents in ${p.ws}, by handle.` : 'None named.'}</span>
        </div>
        <div className={s.row}>
          <span className={s.l} id="coord-roles-l">
            Coordinator roles
          </span>
          <ChipList id="coord-roles" label="Coordinator roles" values={roles} addText="Add role" ro={p.ro} onChange={(v) => p.setDraft(withCoordinators(p.draft, { roles: v }))} />
          <span className={s.hint} data-testid="coord-roles-hint">
            {roles.length && loaded ? (held.length ? `Held now by ${listWords(held)}. ` : 'No agent holds it now. ') : ''}Only a person, or an agent with Admin, gives an agent {roles.length === 1 ? 'this role' : 'a role'}, on Team.
          </span>
        </div>
      </div>
      {p.violations.map((v, i) => (
        <p key={i} className={s.err} role="alert" data-testid="coord-problem">
          {v.detail ?? v.code}
        </p>
      ))}
      <p className={m.line} data-testid="coord-admins">
        <b>Agents with Admin</b> act as admins whatever this card says: {!loaded ? '…' : admins.length ? admins.map((h) => <span key={h} className={cx(m.tag, m.agent)}>{h}</span>) : 'none now'}. Admin is given and taken away on <Link to="/team">Team ↗</Link>
      </p>
      {POWER_GROUPS.map((g) => (
        <div key={g.name} data-testid="coord-group">
          <h3 className={s.sub}>{g.name}</h3>
          <p className={cx(s.why, m.gwhy)}>{g.why}</p>
          <div className={cx(s.rows, m.prow)}>
            {g.powers.map((x) => {
              const on = powerOn(p.draft, x.key)
              return (
                <div key={x.key} className={cx(s.row, m.row, on !== powerOn(p.read, x.key) && s.changed)} data-testid={`coord-power-${x.key}`} data-on={on ? 'true' : 'false'}>
                  <span className={s.l} id={`coord-${x.key}-l`}>
                    {p.ro ? `${x.label}: ${on ? 'on' : 'off'}` : x.label}
                  </span>
                  <span className={s.c}>{!p.ro && <Switch checked={on} stateWord aria-labelledby={`coord-${x.key}-l`} aria-describedby={`coord-${x.key}-hint`} onChange={() => p.setDraft(withCoordinators(p.draft, { power: [x.key, !on] }))} />}</span>
                  <span className={s.hint} id={`coord-${x.key}-hint`}>
                    {x.text}
                    {on === x.def ? '' : ` Default: ${x.def ? 'on' : 'off'}.`}
                  </span>
                </div>
              )
            })}
          </div>
        </div>
      ))}
      {p.ro && <p className={s.hint}>{why}</p>}
      <details className={m.kept} data-testid="coord-kept">
        <summary>Not switches: kept for a person ({KEPT.length})</summary>
        <p className={s.hint}>{KEPT.join(' · ')}. A coordinator without Admin never names coordinators, gives roles or raises its own scopes.</p>
      </details>
      {floor && (
        <p className={s.floor} role="note" data-testid="cfg-floor">
          <Warning size={14} aria-hidden="true" />
          <span>{floor}</span>
        </p>
      )}
      <p className={m.line} data-testid="coord-done">
        <b>Every act is listed.</b> People see each act these switches open on the Dashboard’s Finished tab, under <Link to={finishedHref('coordinators')}>By coordinators ↗</Link>, with its undo; history marks it with a <span className={m.tag}>coordinator</span> chip.
      </p>
    </>
  )
}
