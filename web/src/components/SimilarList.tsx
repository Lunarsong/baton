// The rows of New ticket's Similar tickets panel and the ticket page's Similar
// section (R425, option B): each row's key and title, its state, an arc's or a
// design document's kind (R414), Strong match or Possible, its reasons in
// words, who judged the pair distinct (R439), and the place's own actions.
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { useConfig } from '../api/queries'
import { wsOfTicket } from '../lib/current'
import { distinctWords, kindWord, whyWords, type ShownRow } from '../lib/similar'
import { stateLabel } from '../lib/workflow'
import { Badge, stateLook } from '../ui/Badge'
import s from './SimilarList.module.css'

export interface SimilarListProps {
  rows: readonly ShownRow[]
  /** A row's actions: Open and the place's own. */
  actions: (r: ShownRow) => ReactNode
  /** Its key opens in a new tab, so a draft being written stays (New ticket). */
  newTab?: boolean
}

export function SimilarList({ rows, actions, newTab }: SimilarListProps) {
  // Similar tickets are of one workspace, whose config names their states; a project's are its arc workflow's.
  const cfg = useConfig(rows[0] && wsOfTicket(rows[0].key)).data
  const flow = (kind: string) => cfg && (kind === 'arc' ? { workflow: cfg.arc_workflow_effective } : cfg.config)
  return (
    <ul className={s.rows}>
      {rows.map((r) => {
        const kind = kindWord(r.kind)
        const why = whyWords(r.why)
        const distinct = distinctWords(r.judged)
        return (
          <li key={r.key} className={s.row} data-testid="similar-row" data-key={r.key} data-band={r.band}>
            <div className={s.top}>
              <Link to={`/t/${r.key}`} className={s.key} {...(newTab ? { target: '_blank', rel: 'noopener' } : {})}>
                {r.key}
              </Link>
              <span className={s.title}>{r.title}</span>
            </div>
            <div className={s.meta}>
              <Badge {...stateLook(r.state)}>{stateLabel(flow(r.kind), r.state)}</Badge>
              {kind && (
                <Badge outline testid="similar-kind">
                  {kind}
                </Badge>
              )}
              {r.band === 'strong' ? (
                <Badge tone="warning" testid="similar-strong">
                  Strong match
                </Badge>
              ) : (
                <span className={s.muted}>Possible</span>
              )}
              {why && <span className={s.muted}>{why}</span>}
              {distinct && (
                <span className={s.muted} data-testid="similar-distinct">
                  {distinct}
                </span>
              )}
            </div>
            <div className={s.acts}>{actions(r)}</div>
          </li>
        )
      })}
    </ul>
  )
}
