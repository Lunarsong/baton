// The Dashboard's Finished tab (BAT-249, C's list, named Finished): the
// tickets an independent review approved for the viewer, newest first and
// grouped by day, never counted. Each row takes a checkbox; Select all
// takes every row read, those folded behind Show more too. Dismiss
// selected and Dismiss all mark rows read for the viewer alone. Send back
// selected, a row's Send back and a done row's Reopen ask for one reason,
// then read each ticket for its move (next_transitions) and send
// ticket.transition_many, each ticket its own move; the result line names
// each one not moved, with the reason and a link, as Approve selected's
// does.
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { needsKeys, useNeedsCounts } from '../../api/queries'
import type { Config } from '../../api/types'
import { invalidate, useApi } from '../../api/useApi'
import { Page } from '../../components/Page'
import { ProblemNotice } from '../../components/ProblemNotice'
import { batches, outcome, type NotApproved, type Planned } from '../../lib/approveSelected'
import { agoShort } from '../../lib/format'
import { backResultLine, dayGroups, dismissBody, finishedIntro, moreLine, planBack, reopenMove, sendBackMove, type BackKind, type FinishedRow, type Move } from '../../lib/finished'
import { useNow, usePhone } from '../../lib/hooks'
import { categoryOf, isFinished } from '../../lib/workflow'
import { useSession } from '../../session'
import { Button } from '../../ui/Button'
import { StateChip } from '../../ui/StateChip'
import { BackDialog } from './BackDialog'
import { DashTabs } from './DashTabs'
import a from '../needs/ApproveSelected.module.css'
import s from './Finished.module.css'

/** Rows shown before Show more. */
export const FOLD_AT = 25

export interface BackResult {
  kind: BackKind
  moved: number
  not: NotApproved[]
}

export interface FinishedListProps {
  rows: readonly FinishedRow[]
  /** Rows past those read (finished_more). */
  beyond: number
  now: number
  category: (ws: string, state: string) => string
  wsName: (ws: string) => string
  onDismiss: (body: { all: true } | { ids: string[] }) => Promise<number>
  onBack: (kind: BackKind, rows: FinishedRow[], reason: string) => Promise<BackResult>
}

const shortId = (id: string) => (id.length > 12 ? `${id.slice(0, 11)}…` : id)

/** Finished's list: the bar, the rows by day, the footer, the confirm and the result. */
export function FinishedList(p: FinishedListProps) {
  const phone = usePhone()
  const [open, setOpen] = useState(false)
  const shown = open ? p.rows : p.rows.slice(0, FOLD_AT)
  const listed = useMemo(() => p.rows.map((r) => r.id), [p.rows])
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set())
  const picked = listed.filter((id) => selected.has(id))
  const all = listed.length > 0 && picked.length === listed.length
  const [asking, setAsking] = useState<{ kind: BackKind; rows: FinishedRow[] }>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [result, setResult] = useState<BackResult | { dismissed: number }>()
  const toggle = (ids: readonly string[], on: boolean) =>
    setSelected((was) => {
      const next = new Set(was)
      for (const id of ids) if (on) next.add(id)
      else next.delete(id)
      return next
    })
  const byId = new Map(p.rows.map((r) => [r.id, r]))

  async function dismiss(everyRow: boolean) {
    setBusy(true)
    setError(undefined)
    try {
      const n = await p.onDismiss(dismissBody(everyRow, selected, listed))
      setResult({ dismissed: n })
      setSelected(new Set())
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  async function go(reason: string) {
    if (!asking) return
    setBusy(true)
    setError(undefined)
    try {
      setResult(await p.onBack(asking.kind, asking.rows, reason))
      setSelected(new Set())
      setAsking(undefined)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  const more = moreLine(p.rows.length - shown.length, p.beyond)
  return (
    <div data-testid="finished">
      <div className={a.bar} data-testid="finished-bar">
        <label className={a.all}>
          <input
            type="checkbox"
            className={a.pick}
            checked={all}
            disabled={listed.length === 0}
            ref={(el) => {
              if (el) el.indeterminate = picked.length > 0 && !all
            }}
            onChange={() => setSelected(all ? new Set() : new Set(listed))}
            data-testid="finished-select-all"
          />
          {`Select all ${listed.length}`}
        </label>
        <Button size="sm" disabled={picked.length === 0 || busy} onClick={() => void dismiss(false)} data-testid="finished-dismiss">
          Dismiss selected ({picked.length})
        </Button>
        <Button size="sm" variant="primary" disabled={picked.length === 0 || busy} onClick={() => (setError(undefined), setAsking({ kind: 'send', rows: picked.flatMap((id) => byId.get(id) ?? []) }))} data-testid="finished-send-back">
          Send back selected ({picked.length})
        </Button>
        <Button size="sm" variant="ghost" disabled={listed.length === 0 || busy} onClick={() => void dismiss(true)} data-testid="finished-dismiss-all">
          Dismiss all
        </Button>
      </div>
      {result && (
        <div className={a.result} role="status" data-testid="finished-result">
          {'dismissed' in result ? (
            <p className={a.line}>Dismissed {result.dismissed}.</p>
          ) : (
            <>
              <p className={a.line}>{backResultLine(result.kind, result.moved, result.not.length)}</p>
              {result.not.length > 0 && (
                <ul className={a.list}>
                  {result.not.map((x) => (
                    <li key={x.key} data-testid="finished-not" data-key={x.key}>
                      <Link to={`/t/${x.key}`} className={a.key}>
                        {x.key}
                      </Link>
                      {x.line.slice(x.key.length)}
                    </li>
                  ))}
                </ul>
              )}
            </>
          )}
        </div>
      )}
      {!asking && <ProblemNotice error={error} />}
      <div className={s.table} role="table" aria-label="Finished">
        <div className={s.head} role="row">
          <span role="columnheader" className={s.pickCol}>
            <span className={s.hidden}>Select</span>
          </span>
          <span role="columnheader">Ticket</span>
          {!phone && <span role="columnheader">Workspace</span>}
          {!phone && <span role="columnheader">Reviewed by</span>}
          <span role="columnheader">Now</span>
          <span role="columnheader">
            <span className={s.hidden}>Action</span>
          </span>
        </div>
        {dayGroups(shown, p.now).map((g) => {
          // The day's checkbox takes the day's rows folded behind Show all too, as Select all does.
          const ids = p.rows.filter((r) => dayGroups([r], p.now)[0]?.day === g.day).map((r) => r.id)
          const dayAll = ids.every((id) => selected.has(id))
          const whole = ids.length
          return (
            <div key={g.day} role="rowgroup" data-testid="finished-day">
              <div className={s.day} role="row">
                <span role="cell" className={s.pickCol}>
                  <input type="checkbox" className={a.pick} aria-label={`Select ${g.day}`} checked={dayAll} onChange={() => toggle(ids, !dayAll)} />
                </span>
                <span role="cell" className={s.dayName}>
                  {g.day} · {whole}
                </span>
              </div>
              {g.rows.map((r) => (
                <div key={r.id} className={s.row} role="row" data-testid="finished-row" data-key={r.ticket}>
                  <span role="cell" className={s.pickCol}>
                    <input type="checkbox" className={a.pick} aria-label={`Select ${r.ticket}`} checked={selected.has(r.id)} onChange={() => toggle([r.id], !selected.has(r.id))} data-testid="finished-pick" />
                  </span>
                  <span role="cell" className={s.tk}>
                    <span>
                      <Link to={`/t/${r.ticket}`} className={s.key}>
                        {r.ticket}
                      </Link>{' '}
                      <span className={s.title}>{r.title}</span>
                    </span>
                    <span className={s.sub}>
                      {r.reviewer?.handle ?? 'a reviewer'} · {agoShort(r.at, p.now)}
                    </span>
                  </span>
                  {!phone && <span role="cell">{p.wsName(r.workspace)}</span>}
                  {!phone && (
                    <span role="cell" className={s.by}>
                      {r.reviewer?.handle}{' '}
                      <Link to={`/t/${r.ticket}#entry-${r.review}`} className={s.review} title={r.review}>
                        {shortId(r.review)}
                      </Link>
                    </span>
                  )}
                  <span role="cell">
                    <StateChip state={r.state} category={p.category(r.workspace, r.state)} />
                  </span>
                  <span role="cell" className={s.act}>
                    {r.send_back ? (
                      <Button size="sm" onClick={() => (setError(undefined), setAsking({ kind: 'send', rows: [r] }))} aria-label={`Send back ${r.ticket}`} data-testid="finished-row-send-back">
                        Send back
                      </Button>
                    ) : r.reopen ? (
                      <Button size="sm" variant="ghost" onClick={() => (setError(undefined), setAsking({ kind: 'reopen', rows: [r] }))} aria-label={`Reopen ${r.ticket}`} data-testid="finished-row-reopen">
                        Reopen
                      </Button>
                    ) : null}
                  </span>
                </div>
              ))}
            </div>
          )
        })}
        {p.rows.length === 0 && <p className={s.empty}>Nothing an agent finished for you waits here.</p>}
        {more && (
          <p className={s.foot} data-testid="finished-more">
            {more}
            {p.rows.length > shown.length && (
              <>
                {' · '}
                <button type="button" className={s.link} onClick={() => setOpen(true)} data-testid="finished-show-all">
                  Show all
                </button>
              </>
            )}
          </p>
        )}
      </div>
      {asking && <BackDialog kind={asking.kind} rows={asking.rows} busy={busy} error={error} onCancel={() => setAsking(undefined)} onGo={(reason) => void go(reason)} />}
    </div>
  )
}

type Cfg = Config | undefined

let calls = 0

/** Each ticket as just read: its state, version and the moves it offers the viewer. */
async function readEach(keys: readonly string[]): Promise<Map<string, { state: string; version: number; next: Move[] }>> {
  const out = new Map<string, { state: string; version: number; next: Move[] }>()
  for (let i = 0; i < keys.length; i += 6) {
    await Promise.all(
      keys.slice(i, i + 6).map(async (key) => {
        const t = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key }, query: { view: 'current' } } })).catch(() => undefined)
        if (t) out.set(key, { state: t.ticket.state, version: t.ticket.version, next: (t.next_transitions ?? []) as Move[] })
      }),
    )
  }
  return out
}

/** Sends back (or reopens) the rows chosen, each its own move, and says how it went. */
export async function moveBack(kind: BackKind, rows: readonly FinishedRow[], reason: string, cfgOf: (ws: string) => Cfg): Promise<BackResult> {
  const planned: Planned[] = []
  const not: NotApproved[] = []
  const byWs = new Map<string, FinishedRow[]>()
  for (const r of rows) byWs.set(r.workspace, [...(byWs.get(r.workspace) ?? []), r])
  for (const [ws, list] of byWs) {
    const done = (st: string) => isFinished(cfgOf(ws), st)
    const read = await readEach(list.map((r) => r.ticket))
    const p = planBack(list.map((r) => ({ ...r, offered: kind === 'send' ? r.send_back : r.reopen })), read, (n) => (kind === 'send' ? sendBackMove(n, done) : reopenMove(n, done)), kind)
    planned.push(...p.planned)
    not.push(...p.not)
  }
  let moved = 0
  calls += 1
  const stamp = `ui-${kind === 'send' ? 'send-back' : 'reopen'}-${Date.now().toString(36)}-${calls}`
  for (const [i, b] of batches(planned).entries()) {
    const sent = await call(() => api.POST('/v1/tickets/transitions', { body: { idempotency_key: `${stamp}-${i}`, to: b.to, tickets: b.tickets, reason } }))
    const o = outcome((sent?.results ?? []) as Parameters<typeof outcome>[0], kind === 'send' ? 'send it back' : 'reopen it')
    moved += o.approved.length
    not.push(...o.not)
  }
  return { kind, moved, not }
}

const FINISHED_KEY = needsKeys.page('section=finished')

/** /?view=finished: Finished. */
export function FinishedPage() {
  const now = useNow()
  const counts = useNeedsCounts().data as { finished?: number } | undefined
  const read = useApi(FINISHED_KEY, () => call(() => api.GET('/v1/needs', { params: { query: { section: 'finished' } } })))
  const rows = useMemo(() => read.data?.finished ?? [], [read.data])
  const wsList = [...new Set(rows.map((r) => r.workspace))].sort()
  const cfgs = useApi(wsList.length ? `finished.config:${wsList.join(',')}` : null, async () => {
    const out = new Map<string, Cfg>()
    await Promise.all(wsList.map(async (ws) => out.set(ws, ((await call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws } } })).catch(() => undefined)) as { config?: Config } | undefined)?.config)))
    return out
  })
  const cfgOf = (ws: string) => cfgs.data?.get(ws)
  const { membership } = useSession()
  const wsName = (ws: string) => membership(ws)?.name || ws
  const changed = () => {
    invalidate(needsKeys.all)
    void read.reload()
  }
  return (
    <Page title="Dashboard" docTitle="Finished" testid="finished-page">
      <DashTabs current="finished" />
      <p className={s.intro} data-testid="finished-intro">
        {finishedIntro(counts?.finished)}
      </p>
      {read.error ? (
        <ProblemNotice error={read.error} />
      ) : !read.data ? (
        <p className={s.empty}>Reading Finished…</p>
      ) : (
        <FinishedList
          rows={rows}
          beyond={read.data.finished_more ?? 0}
          now={now}
          category={(ws, st) => categoryOf(cfgOf(ws), st) ?? (st === 'done' ? 'done' : '')}
          wsName={wsName}
          onDismiss={async (body) => {
            const out = await call(() => api.POST('/v1/finished/dismiss', { body }))
            changed()
            return out.dismissed
          }}
          onBack={async (kind, chosen, reason) => {
            try {
              return await moveBack(kind, chosen, reason, cfgOf)
            } finally {
              changed()
            }
          }}
        />
      )}
    </Page>
  )
}
