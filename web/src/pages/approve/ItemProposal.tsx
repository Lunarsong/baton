// An item.update proposal on the card (BAT-65): what the item becomes, in
// the words of the item's Edit… dialog, on the item it names. Only the card
// approves; nothing here does.
import { Link } from 'react-router'
import { Markdown } from '../../components/Markdown'
import { itemChange } from '../../lib/approvals'
import s from './Approve.module.css'

export function ItemProposal({ tkey, body, Title }: { tkey?: string; body: unknown; Title: 'h2' | 'h3' }) {
  const rows = itemChange(body)
  return (
    <div data-testid="item-proposal">
      <Title className={s.partTitle}>
        {tkey ? (
          <>
            What it changes on <Link to={`/t/${tkey}`}>{tkey}</Link>’s item
          </>
        ) : (
          'What it changes on the item'
        )}
      </Title>
      <dl className={s.factsDl}>
        {rows.map((r) => (
          <div key={r.label}>
            <dt>{r.label}</dt>
            <dd>{r.markdown ? <Markdown inline text={r.value} /> : r.value}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}
