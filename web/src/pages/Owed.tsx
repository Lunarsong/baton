// What a party owes and what is owed to it (slice 2c plan, sections 2 and
// 6): /owed for the viewer, or ?party=actor:<handle> for a person or an
// agent in a workspace the viewer shares, following the switcher (?ws=);
// /w/:ws/role/:label for a role. Lists in the Dashboard's row form, from
// owed.list, the overdue first; the rest show in place. Only the viewer's
// own rows act; another's say what waits and link to it.
import { useEffect, useMemo, useState } from 'react'
import { useParams } from 'react-router'
import { needsKeys, useOwed, type OwedQuery } from '../api/queries'
import { api, call } from '../api/client'
import type { OwedList, OwedRow } from '../api/types'
import { invalidate } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { ChevronDown } from '../icons'
import { useNow, useQuery } from '../lib/hooks'
import { owedId } from '../lib/needs'
import { setTitle } from '../lib/title'
import { useSession } from '../session'
import { Button } from '../ui/Button'
import { EmptyState } from '../ui/EmptyState'
import { ErrorState } from '../ui/ErrorState'
import { Skeleton } from '../ui/Skeleton'
import { Tabs } from '../ui/Tabs'
import { OwedRowView, useKinds } from './needs/rows'
import s from './needs/Needs.module.css'

const LIMIT = 25

export function OwedPage() {
  const [params, setQuery] = useQuery()
  const { me } = useSession()
  const ws = params.get('ws') ?? ''
  const party = params.get('party') || 'me'
  const self = party === 'me' || party === `actor:${me?.person.handle}`
  const who = self ? 'you' : party.replace(/^actor:/, '')
  const dir = params.get('dir') === 'to' ? 'to' : 'by'
  return (
    <OwedLists
      title={self ? 'What you owe' : `What ${who} owes`}
      sub={ws ? `In ${ws}.` : 'In every workspace you share.'}
      party={self ? 'me' : party}
      workspace={ws || undefined}
      dir={dir}
      onDir={(d) => setQuery({ dir: d === 'to' ? 'to' : '' })}
      tabs={self ? ['You owe', 'Owed to you'] : ['Owes', 'Owed to them']}
      mine={self}
    />
  )
}

export function RolePage() {
  const { ws = '', label = '' } = useParams()
  const [params, setQuery] = useQuery()
  const dir = params.get('dir') === 'to' ? 'to' : 'by'
  return (
    <OwedLists
      title={`Role ${label}`}
      sub={`In ${ws}: what its holders owe as role ${label}, and what is owed to it.`}
      party={`role:${label}`}
      workspace={ws}
      dir={dir}
      onDir={(d) => setQuery({ dir: d === 'to' ? 'to' : '' })}
      tabs={['Owes', 'Owed to it']}
      mine={false}
    />
  )
}

function OwedLists(p: { title: string; sub: string; party: string; workspace?: string; dir: 'by' | 'to'; onDir: (d: 'by' | 'to') => void; tabs: [string, string]; mine: boolean }) {
  const base = { party: p.party, workspace: p.workspace, limit: LIMIT }
  const by = useOwed({ ...base, dir: 'by' })
  const to = useOwed({ ...base, dir: 'to' })
  const read = p.dir === 'by' ? by : to
  const now = useNow(30_000)
  const [more, setMore] = useState<{ rows: OwedRow[]; cursor?: string }>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  useEffect(() => {
    setMore(undefined)
  }, [p.party, p.workspace, p.dir])
  useEffect(() => {
    setTitle(`${p.title} · Baton`)
  }, [p.title])
  const first: OwedList | undefined = read.data
  const rows = useMemo(() => [...(first?.rows ?? []), ...(more?.rows ?? [])], [first, more])
  const cursor = more ? more.cursor : first?.next_cursor
  const wss = useMemo(() => [...new Set(rows.map((r) => r.workspace).filter(Boolean) as string[])].sort(), [rows])
  const kindOf = useKinds(wss)

  async function showMore() {
    if (!cursor) return
    setBusy(true)
    setError(undefined)
    try {
      const q: OwedQuery = { party: p.party, workspace: p.workspace, dir: p.dir, limit: 50, cursor }
      const page = await call(() => api.GET('/v1/owed', { params: { query: q } }))
      setMore((m) => ({ rows: [...(m?.rows ?? []), ...(page.rows ?? [])], cursor: page.next_cursor }))
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  const tabs = (
    <Tabs
      label={p.title}
      value={p.dir}
      onChange={(id) => p.onDir(id === 'to' ? 'to' : 'by')}
      tabs={[
        { id: 'by', label: p.tabs[0], count: by.data ? by.data.total : '–', attention: p.mine },
        { id: 'to', label: p.tabs[1], count: to.data ? to.data.total : '–' },
      ]}
    />
  )

  return (
    // The Dashboard's frame, as its rows are the Dashboard's (slice 2c plan, section 6).
    <Page title={p.title} sub={p.sub} testid="owed-page">
      {tabs}
      <div className={s.owedList} data-testid="owed-list" data-dir={p.dir}>
        {read.error && !read.data ? (
          <ErrorState inline error={read.error} what="The list" title="The list could not be read." onRetry={() => read.reload()} />
        ) : !read.data ? (
          <Skeleton what="Reading the list" kind="rows" rows={4} />
        ) : rows.length === 0 ? (
          <EmptyState title={p.dir === 'by' ? 'Nothing owed.' : 'Nothing is owed to them.'} testid="owed-empty" />
        ) : (
          <div className={s.panel}>
            <ul className={s.rows} aria-label={`${p.title}: ${p.dir === 'by' ? p.tabs[0] : p.tabs[1]}`}>
              {rows.map((r) => (
                <OwedRowView key={owedId(r)} r={r} now={now} kindOf={kindOf} onChanged={() => invalidate(needsKeys.all)} testid="owed-row" asked={p.dir === 'to'} readOnly={!p.mine} />
              ))}
            </ul>
            {cursor && (
              <p className={s.foot}>
                <Button variant="link" size="sm" busy={busy} icon={<ChevronDown size={14} />} onClick={() => void showMore()} data-testid="owed-more">
                  Show {Math.max(0, (first?.total ?? 0) - rows.length)} more
                </Button>
              </p>
            )}
          </div>
        )}
        <ProblemNotice error={error} />
      </div>
    </Page>
  )
}
