// The Dashboard (BAT-244, D115 A): home at /, with four views. Waiting on
// you is everything that waits on the viewer (the page this was before);
// Your tickets lists the tickets they filed or are assigned, in A's table
// rows; Decisions is the decision list whole, with its Answer, Ratify,
// Approve and Decided tabs, search and batch. Finished lists the tickets an
// independent review approved for the viewer (BAT-249), never counted. The nav keeps one count, the
// Waiting on you count; Your tickets' count is quiet, since nothing there
// waits on anyone.
import { useMemo, useState } from 'react'
import { Link, Navigate, useLocation } from 'react-router'
import { Page } from '../components/Page'
import { dashView, decisionsHref } from '../lib/dashboard'
import { agoShort } from '../lib/format'
import { useNow } from '../lib/hooks'
import { filterYours, stateName, statusCounts, yoursAs, type Status, type Whose, type YourTicket } from '../lib/yourTickets'
import { GroupedPicker } from '../ui/picker/Picker'
import type { PickerGroup } from '../ui/picker/types'
import { StateChip } from '../ui/StateChip'
import { Table, type Column } from '../ui/Table'
import { Tabs } from '../ui/Tabs'
import { DashTabs, useDashConfigs, useYourTickets } from './dashboard/DashTabs'
import { FinishedPage } from './dashboard/Finished'
import { DecidePage } from './Decide'
import { NeedsPage } from './Needs'
import s from './Dashboard.module.css'

/** / : the view ?view= names. */
export function DashboardPage() {
  const view = dashView(useLocation().search)
  if (view === 'tickets') return <YourTicketsPage />
  if (view === 'decisions') return <DecidePage />
  if (view === 'finished') return <FinishedPage />
  return <NeedsPage />
}

/** /decide: the Decisions view, every parameter kept. */
export function DecideRedirect() {
  return <Navigate to={decisionsHref(useLocation().search)} replace />
}

const STATE_GROUPS: PickerGroup[] = [
  {
    kind: 'values',
    title: 'Not done',
    options: [
      { value: 'c:backlog', label: 'Backlog' },
      { value: 'c:ready', label: 'Ready' },
      { value: 'c:active', label: 'In progress' },
      { value: 'c:review', label: 'In review' },
    ],
  },
  {
    kind: 'values',
    title: 'Done',
    options: [
      { value: 'c:done', label: 'Done' },
      { value: 'c:closed', label: 'Closed', detail: 'won’t fix, duplicate' },
    ],
  },
]

/** One menu in the row above the table: the grouped picker drawn as a button. */
function BarMenu(p: { label: string; groups: PickerGroup[]; value: string[]; onChange: (v: string[]) => void; testid: string }) {
  return <GroupedPicker bar multi label={p.label} groups={p.groups} value={p.value} onChange={p.onChange} placeholder={`Search ${p.label.toLowerCase()}`} testid={p.testid} />
}

function columns(now: number, name: (r: YourTicket) => string): Column<YourTicket>[] {
  return [
    {
      key: 't',
      header: 'Ticket',
      role: 'primary',
      render: (r) => (
        <span className={s.tk}>
          <Link to={`/t/${r.key}`} className={s.key}>
            {r.key}
          </Link>
          <span className={s.title}>{r.title}</span>
        </span>
      ),
    },
    { key: 's', header: 'State', label: 'State', role: 'meta', render: (r) => <StateChip state={name(r)} category={r.category ?? ''} /> },
    { key: 'r', header: 'Yours as', label: 'Yours as', role: 'meta', render: yoursAs },
    { key: 'w', header: 'Workspace', label: 'In', role: 'meta', render: (r) => r.wsName },
    { key: 'c', header: 'Changed', label: 'Changed', role: 'meta', render: (r) => (r.updated_at ? agoShort(r.updated_at, now) : '') },
  ]
}

/** /?view=tickets: Your tickets. */
export function YourTicketsPage() {
  const now = useNow()
  const read = useYourTickets(true, true)
  const rows = useMemo(() => read.data ?? [], [read.data])
  const cfgs = useDashConfigs([...new Set(rows.map((r) => r.ws))].sort()).data
  const [whose, setWhose] = useState<Whose>('all')
  const [status, setStatus] = useState<Status>('open')
  const [states, setStates] = useState<string[]>([])
  const [types, setTypes] = useState<string[]>([])
  const counts = statusCounts(rows, whose)
  const open = statusCounts(rows, 'all').open
  const shown = filterYours(rows, { whose, status, states, types })
  const typeGroups: PickerGroup[] = [{ kind: 'values', title: '', options: [...new Set(rows.map((r) => r.type))].sort().map((v) => ({ value: v, label: v })) }]
  return (
    <Page title="Dashboard" docTitle="Your tickets" testid="your-tickets">
      <DashTabs current="tickets" ticketsOpen={read.data ? open : undefined} />
      <div className={s.tools}>
        <Tabs
          variant="segmented"
          label="Status"
          value={status}
          onChange={(v) => setStatus(v as Status)}
          tabs={[
            { id: 'open', label: 'Not done', count: read.data ? counts.open : '–' },
            { id: 'done', label: 'Done', count: read.data ? counts.done : '–' },
            { id: 'any', label: 'Any' },
          ]}
        />
        <Tabs
          variant="segmented"
          label="Yours as"
          value={whose}
          onChange={(v) => setWhose(v as Whose)}
          tabs={[
            { id: 'all', label: 'All' },
            { id: 'assigned', label: 'Assigned' },
            { id: 'filed', label: 'Filed' },
          ]}
        />
        <BarMenu label="State" groups={STATE_GROUPS} value={states} onChange={setStates} testid="your-state" />
        <BarMenu label="Type" groups={typeGroups} value={types} onChange={setTypes} testid="your-type" />
      </div>
      <Table
        columns={columns(now, (r) => stateName(cfgs?.get(r.ws), r.type, r.state))}
        rows={shown}
        rowKey={(r) => r.key}
        rowTestId="your-ticket"
        caption="Your tickets"
        captionHidden
        what="Your tickets"
        error={read.error}
        onRetry={() => void read.reload()}
        empty={read.data ? <p className={s.empty}>{status === 'done' ? 'None of your tickets is done yet.' : 'No ticket of yours matches.'}</p> : <p className={s.empty}>Reading your tickets…</p>}
      />
    </Page>
  )
}
