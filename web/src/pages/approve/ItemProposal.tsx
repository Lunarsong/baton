// An item.update proposal on the card (BAT-65): what the item is and what
// it becomes, in the words of the item's Edit… dialog, with the words
// taken out and put in marked. An approval no longer waiting shows what
// the item became. Only the card approves; nothing here does.
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { allPages } from '../../lib/pages'
import { useApi } from '../../api/useApi'
import { Markdown } from '../../components/Markdown'
import { itemChange } from '../../lib/approvals'
import { Change } from './Change'
import s from './Approve.module.css'

export function ItemProposal({ tkey, id, body, open, Title }: { tkey?: string; id?: string; body: unknown; open: boolean; Title: 'h2' | 'h3' }) {
  const items = useApi(open && tkey && id ? `item.list:${tkey}:all` : null, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/tickets/{key}/items', { params: { path: { key: tkey! }, query: { state: 'all', limit: 200, cursor } } })), 'items'),
  )
  const was = open ? items.data?.items?.find((i) => i.id === id) : undefined
  const made = (body as { expected_version?: number } | null)?.expected_version
  const rows = itemChange(body, was)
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
      {was && made !== undefined && was.version !== made && (
        <p className={s.muted} data-testid="item-moved">
          The item has changed since this was proposed, so the words it changes are the item’s as it stands now.
        </p>
      )}
      <dl className={s.factsDl}>
        {rows.map((r) => (
          <div key={r.label}>
            <dt>{r.label}</dt>
            <dd>{r.was !== undefined && r.was !== r.value ? <Change was={r.was} now={r.value} /> : r.markdown ? <Markdown inline text={r.value} /> : r.value}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}
