// Server admin's security section (/admin#security; security.html's first
// frame): what Baton refused or caught on this server, newest first, one
// row a credential, a reason and a minute with how many times, kept 90
// days, filtered by kind and time. Each row says who, from where and what,
// and opens where an operator acts: the account, or the agent on Team.
// Nothing here acts, so the view has no primary.
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { useAgents } from '../../api/queries'
import { useApi } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Info } from '../../icons'
import { cx } from '../../lib/cx'
import { useNow } from '../../lib/hooks'
import { SEC_KINDS, SEC_WINDOWS, secFilter, secHref, secKind, secShown, secWhat, secWhen, secWho, type SecKind, type SecurityEvent } from '../../lib/security'
import { useMe } from '../../session'
import { Select } from '../../ui/Select'
import { Skeleton } from '../../ui/Skeleton'
import { Avatar } from '../../ui/Who'
import s from './Security.module.css'

/** A page of the list, and how many pages a view reads: 2,000 rows. */
const PAGE = 200
const PAGES = 10

async function readEvents(): Promise<{ events: SecurityEvent[]; more: boolean }> {
  const events: SecurityEvent[] = []
  let after: number | undefined
  for (let i = 0; i < PAGES; i++) {
    const r = await call(() => api.GET('/v1/security-events', { params: { query: { limit: PAGE, ...(after ? { after } : {}) } } }))
    events.push(...(r.events ?? []))
    if (!r.next_after) return { events, more: false }
    after = r.next_after
  }
  return { events, more: true }
}

export function SecurityEvents() {
  const me = useMe()
  const now = useNow(60_000)
  const q = useApi('security_event.list', readEvents)
  const agentsRead = useAgents()
  const agents = useMemo(() => new Set((agentsRead.data?.agents ?? []).map((a) => a.handle)), [agentsRead.data])
  const [kind, setKind] = useState<SecKind | 'all'>('all')
  const [windowId, setWindowId] = useState('day')
  const windowMs = SEC_WINDOWS.find((w) => w.id === windowId)?.ms ?? SEC_WINDOWS[0]!.ms
  const rows = secFilter(q.data?.events ?? [], kind, windowMs, now)

  return (
    <div data-testid="security-events">
      <p className={s.explain}>
        <Info size={16} />
        <span>What Baton refused or caught on this server, newest first. Kept 90 days. Agents’ repeated attempts also reach the person who answers for them, in Check; failed sign-ins reach the account’s owner.</span>
      </p>
      <div className={s.tools}>
        <Select label="Kind" hideLabel value={kind} onChange={(e) => setKind(e.target.value as SecKind | 'all')} options={SEC_KINDS.map((k) => ({ value: k.id, label: k.label }))} data-testid="sec-kind" />
        <Select label="When" hideLabel value={windowId} onChange={(e) => setWindowId(e.target.value)} options={SEC_WINDOWS.map((w) => ({ value: w.id, label: w.label }))} data-testid="sec-window" />
        {q.data && (
          <span className={s.shown} data-testid="sec-shown">
            {secShown(rows)}
          </span>
        )}
      </div>
      <ProblemNotice error={q.error} />
      {q.loading && !q.data ? (
        <Skeleton kind="rows" what="Loading the security events" />
      ) : q.data ? (
        <div className={s.list} role="table" aria-label="Security events">
          <div className={cx(s.row, s.head)} role="row">
            <span role="columnheader">When</span>
            <span role="columnheader">Who</span>
            <span role="columnheader">From</span>
            <span role="columnheader">What happened</span>
            <span role="columnheader" className={s.n}>
              Times
            </span>
          </div>
          {rows.map((e, i) => {
            const who = secWho(e, agents)
            const href = secHref(who, me.person.handle)
            const cells = (
              <>
                <span role="cell" className={s.when}>
                  {secWhen(e.minute, now)}
                </span>
                <span role="cell" className={s.who}>
                  {who.handle && <Avatar handle={who.handle} kind={who.kind === 'agent' ? 'agent' : 'human'} size={20} />}
                  {who.name}
                </span>
                <span role="cell" className={s.from}>
                  {e.address ? <code>{e.address}</code> : 'No address'}
                </span>
                <span role="cell" className={s.what}>
                  {secWhat(e, who)}
                </span>
                <span role="cell" className={s.n}>
                  <span className="sr-only">Times: </span>
                  {e.count}
                </span>
              </>
            )
            const cls = cx(s.row, secKind(e) === 'address' && s.warn)
            const key = `${e.minute}-${i}`
            return href ? (
              <Link key={key} className={cls} role="row" to={href} data-testid="sec-row">
                {cells}
              </Link>
            ) : (
              <div key={key} className={cls} role="row" data-testid="sec-row">
                {cells}
              </div>
            )
          })}
          {rows.length === 0 && (
            <p className={s.more} role="row">
              <span role="cell">Nothing refused or caught {SEC_WINDOWS.find((w) => w.id === windowId)?.label.toLowerCase().replace('last', 'in the last')}.</span>
            </p>
          )}
          {q.data.more && (
            <p className={s.more} role="row">
              <span role="cell">Showing the newest {PAGE * PAGES} rows.</span>
            </p>
          )}
        </div>
      ) : null}
    </div>
  )
}
