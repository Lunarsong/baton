// The workspace's decision authority, read-only (design 8; appendix A6;
// slice 2b plan, section 6): each kind, strictest first, with who may
// answer it, whether it may be delegated, whether a default may apply, its
// earliest deadline and its ratification; then the raise rules. Admins
// change it on Config's Decisions card, each save a recorded config
// version that applies from the next answer.
import type { ReactNode } from 'react'
import type { Config } from '../../api/types'
import { cap, durationText, humanOnlyKind, kindsOf, raiseRulesOf, strictOrder, whoAnswersText } from '../../lib/decisions'
import s from './Decide.module.css'
import { plainTable } from '../../ui/Table'
import { Panel } from '../../ui/Panel'

/** Whether a human may answer a request addressed to another human (R50): on unless the config says false. */
export function othersMayAnswer(config: Config | undefined): boolean {
  return config?.others_may_answer !== false
}

/**
 * The authority table, read only. `edited` says where authority is edited,
 * as the workflow editor's Authority tab does (R189's FM-3).
 */
export function AuthorityTable({ config, edited }: { config: Config | undefined; edited?: ReactNode }) {
  const kinds = strictOrder(kindsOf(config))
  const rules = raiseRulesOf(config)
  return (
    // Team's panel (team.html's .panel): its head in the panel head's role,
    // then its line, the table in Team's table style and the
    // raise rules (the written layouts, "Workspace config").
    <Panel title="Decision authority" id="authority" testid="authority" className={s.authPanel}>
      <div className={s.authBody}>
      <p className={s.authLine} data-testid="authority-line">
        Strictest first. {config?.decision_kinds?.length ? 'From this config’s decision_kinds.' : 'This config names no decision_kinds, so it reads as the seed.'}{' '}
        {edited ?? 'Change it on Config’s Decisions card; each save is a recorded config version and applies from the next answer.'}
      </p>
      </div>
      {/* A box that scrolls sideways is reachable and named (audit F30). */}
      <div className={s.tableScroll} tabIndex={0} role="region" aria-label="Decision authority table" data-testid="authority-scroll">
        <table className={`${s.optionsTable} ${s.authTable} ${plainTable}`}>
          <thead>
            <tr>
              <th scope="col">Kind</th>
              <th scope="col">Who may answer</th>
              <th scope="col">Delegable</th>
              <th scope="col">Default may apply</th>
              <th scope="col">Earliest deadline</th>
              <th scope="col">Ratification</th>
            </tr>
          </thead>
          <tbody>
            {kinds.map((k) => (
              <tr key={k.name} data-kind={k.name}>
                {/* The kind's name whole, on one line; who may answer is said once,
                    in the next column (round 3, R3-48). */}
                <td className={s.nowrap}>
                  <strong>{k.name}</strong>
                </td>
                <td>{cap(whoAnswersText(k))}.</td>
                <td>{k.delegable ? 'yes' : 'no'}</td>
                <td>{k.auto_default && !humanOnlyKind(k) ? 'yes, where agents may answer' : 'no: it escalates'}</td>
                <td>{k.min_deadline ? `${durationText(k.min_deadline * 1000)} after the raise` : 'any'}</td>
                <td>
                  {(k.ratification ?? 'none').replace('_', ' ')}
                  {k.ratification && k.ratification !== 'none' ? `${k.ratification_blocks ? ', blocking' : ''}; by ${k.ratified_by ?? 'the asker’s responsible human'}` : ''}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className={s.authBody}>
      <p className={s.authRules}>
        Agents may raise any humans-only kind and, of the others, only {(rules.agent_kinds ?? []).join(' and ') || 'none'}; any other kind they send is stored as {rules.agent_default_kind}. A request addressed to a human, to any human or to role owner is
        humans only whatever its kind. {othersMayAnswer(config) ? 'A request addressed to one human may be answered by another whose authority covers its kind.' : 'A request addressed to one human is answered by that human only.'}{' '}
        {config?.answers_need_web === false ? 'Humans may answer from a personal token with the decide permission; such answers are not human-backed.' : 'Humans answer from a web session.'}
      </p>
      </div>
    </Panel>
  )
}
