// A ticket.transition proposal on the card (BAT-42, R244): the ticket it
// moves, by its key and title, and what the move sends with it in words.
// Only the card approves; nothing here does.
import { Link } from 'react-router'
import { moveChange } from '../../lib/approvals'
import s from './Approve.module.css'

export function MoveProposal({ tkey, title, body, Title }: { tkey?: string; title?: string; body: unknown; Title: 'h2' | 'h3' }) {
  const rows = moveChange(body)
  return (
    <div data-testid="move-proposal">
      <Title className={s.partTitle}>The move</Title>
      <dl className={s.factsDl}>
        <div>
          <dt>Ticket</dt>
          <dd data-testid="move-ticket">
            {tkey ? <Link to={`/t/${tkey}`}>{tkey}</Link> : 'Not named'}
            {title ? ` ${title}` : ''}
          </dd>
        </div>
        {rows.map((r) => (
          <div key={r.label}>
            <dt>{r.label}</dt>
            <dd>{r.value}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}
