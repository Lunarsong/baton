// The Dashboard's Finished tab (BAT-249, C's list, named Finished; the
// owner's BAT-D54 C): the tickets an independent review approved for the
// viewer, and the acts coordinators did in the viewer's place, newest
// first and grouped by day, never counted. A filter keeps All, Approved by
// review or By coordinators (by= in the URL); Done by names the reviewer
// or the coordinator, with its chip; each act's row says what happened and
// why and offers its own undo, as the server gives it: Restore to
// restore_to (the arc page's dialog), Reopen, Override (the decision's
// page), else Open. Each row takes a checkbox; Select all
// takes every row read, those folded behind Show more too. Dismiss
// selected and Dismiss all mark rows read for the viewer alone. Send back
// selected and a row's Send back ask for one reason, then read each
// ticket for its move (next_transitions) and send
// ticket.transition_many, each ticket its own move; the result line names
// each one not moved, with the reason and a link, as Approve selected's
// does. A row's Reopen is the ticket page's move (FinishedReopen), whose
// dialog asks for the fields the move needs.
import { useEffect, useMemo, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { api, call } from '../../api/client'
import { needsKeys, useNeedsCounts } from '../../api/queries'
import type { Config } from '../../api/types'
import { invalidate, useApi } from '../../api/useApi'
import { Page } from '../../components/Page'
import { ProblemNotice } from '../../components/ProblemNotice'
import { batches, outcome, type NotApproved, type Planned } from '../../lib/approveSelected'
import { agoShort } from '../../lib/format'
import {
  actLine,
  actUndo,
  backResultLine,
  byCoordinator,
  dayGroups,
  dismissBody,
  filterOf,
  filterRows,
  finishedHref,
  finishedIntro,
  moreLine,
  pickedNote,
  planBack,
  reopenMove,
  rowHref,
  rowKey,
  sendBackMove,
  type BackKind,
  type FinishedFilter,
  type FinishedRow,
  type Move, midSentence } from '../../lib/finished'
import { useNow, usePhone } from '../../lib/hooks'
import { restoreDialog } from '../../lib/restore'
import { categoryOf, isFinished, stateLabel } from '../../lib/workflow'
import { CoordChip } from '../../ui/CoordChip'
import { Tabs } from '../../ui/Tabs'
import { Note, Undo } from '../../icons'
import type { ArcMove } from '../../lib/arcActions'
import { MoveDialog } from '../arcs/ArcActions'
import { useToast } from '../../ui/Toast'
import { useMoveFlow } from '../../components/MoveFlow'
import type { components } from '../../api/schema'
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
  /** The filter (BAT-D54 C); All when not given. */
  filter?: FinishedFilter
  onFilter?: (f: FinishedFilter) => void
  /** A state's label in a workspace. */
  label?: (ws: string, state: string) => string
  /** A drop's Restore: opens the arc page's dialog for the row. */
  onRestore?: (r: FinishedRow) => void
  /** A row's Reopen: the ticket's own move, as the ticket page makes it; else the reason dialog and transition_many. */
  onReopen?: (r: FinishedRow) => void
}

const plainLabel = (st: string) => (st ? st[0].toUpperCase() + st.slice(1).replace(/-/g, ' ') : st)

const shortId = (id: string) => (id.length > 12 ? `${id.slice(0, 11)}…` : id)

/** Finished's list: the bar, the rows by day, the footer, the confirm and the result. */
export function FinishedList(p: FinishedListProps) {
  const phone = usePhone()
  const [open, setOpen] = useState(false)
  const filter = p.filter ?? 'all'
  const kept = useMemo(() => filterRows(p.rows, filter), [p.rows, filter])
  const shown = open ? kept : kept.slice(0, FOLD_AT)
  const listed = useMemo(() => kept.map((r) => r.id), [kept])
  const label = p.label ?? ((_ws: string, st: string) => plainLabel(st))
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
  const pickedRows = picked.flatMap((id) => byId.get(id) ?? [])
  const toSend = pickedRows.filter((r) => !byCoordinator(r))
  const note = pickedNote(pickedRows)
  const acts = p.rows.filter(byCoordinator).length
  const reopen = (r: FinishedRow) => {
    setError(undefined)
    if (p.onReopen) p.onReopen(r)
    else setAsking({ kind: 'reopen', rows: [r] })
  }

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

  const more = moreLine(kept.length - shown.length, p.beyond)
  return (
    <div data-testid="finished">
      <div className={s.filter} data-testid="finished-filter">
        <Tabs
          label="Show"
          variant="segmented"
          value={filter}
          onChange={(v) => (setSelected(new Set()), p.onFilter?.(v as FinishedFilter))}
          tabs={[
            { id: 'all', label: 'All', count: p.rows.length },
            { id: 'review', label: 'Approved by review', count: p.rows.length - acts },
            { id: 'coordinators', label: 'By coordinators', count: acts },
          ]}
        />
      </div>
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
        <Button size="sm" variant="primary" disabled={toSend.length === 0 || busy} onClick={() => (setError(undefined), setAsking({ kind: 'send', rows: toSend }))} data-testid="finished-send-back">
          Send back selected ({toSend.length})
        </Button>
        <Button size="sm" variant="ghost" disabled={listed.length === 0 || busy} onClick={() => void dismiss(true)} data-testid="finished-dismiss-all">
          Dismiss all
        </Button>
      </div>
      {note && (
        <p className={s.note} data-testid="finished-picked-note">
          {note}
        </p>
      )}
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
          <span role="columnheader">Ticket or decision</span>
          {!phone && <span role="columnheader">Workspace</span>}
          {!phone && <span role="columnheader">Done by</span>}
          {!phone && <span role="columnheader">Now</span>}
          <span role="columnheader">
            <span className={s.hidden}>Action</span>
          </span>
        </div>
        {dayGroups(shown, p.now).map((g) => {
          // The day's checkbox takes the day's rows folded behind Show all too, as Select all does.
          const ids = kept.filter((r) => dayGroups([r], p.now)[0]?.day === g.day).map((r) => r.id)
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
              {g.rows.map((r) => {
                const key = rowKey(r)
                const coord = byCoordinator(r)
                const undo = coord ? actUndo(r) : undefined
                const by = coord ? (
                  <>
                    <span className={s.handle}>{r.actor}</span> <CoordChip />
                  </>
                ) : (
                  <span className={s.handle}>{r.reviewer?.handle ?? 'a reviewer'}</span>
                )
                return (
                  <div key={r.id} className={s.row} role="row" data-testid="finished-row" data-key={key} data-by={r.by}>
                    <span role="cell" className={s.pickCol}>
                      <input type="checkbox" className={a.pick} aria-label={`Select ${key}`} checked={selected.has(r.id)} onChange={() => toggle([r.id], !selected.has(r.id))} data-testid="finished-pick" />
                    </span>
                    <span role="cell" className={s.tk}>
                      <span>
                        <Link to={rowHref(r)} className={s.key}>
                          {key}
                        </Link>{' '}
                        <span className={s.title}>{r.title}</span>
                      </span>
                      <span className={s.sub} data-testid="finished-line">
                        {actLine(r, (st) => label(r.workspace, st))} · {agoShort(r.at, p.now)}
                        {phone && <> · {by}</>}
                      </span>
                    </span>
                    {!phone && <span role="cell">{p.wsName(r.workspace)}</span>}
                    {!phone && (
                      <span role="cell" className={s.by} data-testid="finished-by">
                        {by}
                        {!coord && r.review && (
                          <>
                            {' '}
                            <Link to={`/t/${r.ticket}#entry-${r.review}`} className={s.review} title={r.review}>
                              {shortId(r.review)}
                            </Link>
                          </>
                        )}
                      </span>
                    )}
                    {!phone && (
                      <span role="cell">
                        <StateChip state={r.state && midSentence(label(r.workspace, r.state))} category={p.category(r.workspace, r.state)} testid="finished-now" />
                      </span>
                    )}
                    <span role="cell" className={s.act}>
                      {undo?.kind === 'restore' ? (
                        <Button size="sm" onClick={() => p.onRestore?.(r)} aria-label={`Restore ${key} to ${label(r.workspace, undo.to)}`} data-testid="finished-row-restore">
                          <span className={s.cut}>{phone ? 'Restore…' : `Restore to ${label(r.workspace, undo.to)}…`}</span>
                        </Button>
                      ) : undo?.kind === 'reopen' ? (
                        <Button size="sm" onClick={() => reopen(r)} aria-label={`Reopen ${r.ticket}`} data-testid="finished-row-reopen">
                          Reopen…
                        </Button>
                      ) : undo?.kind === 'override' ? (
                        <Link to={rowHref(r)} className={s.undoLink} aria-label={`Override ${key}`} data-testid="finished-row-override">
                          Override…
                        </Link>
                      ) : undo ? (
                        <Link to={rowHref(r)} className={s.open} data-testid="finished-row-open">
                          Open {key}
                        </Link>
                      ) : r.send_back ? (
                        <Button size="sm" onClick={() => (setError(undefined), setAsking({ kind: 'send', rows: [r] }))} aria-label={`Send back ${key}`} data-testid="finished-row-send-back">
                          Send back
                        </Button>
                      ) : r.reopen ? (
                        <Button size="sm" variant="ghost" onClick={() => reopen(r)} aria-label={`Reopen ${key}`} data-testid="finished-row-reopen">
                          Reopen
                        </Button>
                      ) : null}
                    </span>
                  </div>
                )
              })}
            </div>
          )
        })}
        {kept.length === 0 && <p className={s.empty}>{p.rows.length === 0 ? 'Nothing an agent finished for you waits here.' : 'No rows of this kind wait here.'}</p>}
        {more && (
          <p className={s.foot} data-testid="finished-more">
            {more}
            {kept.length > shown.length && (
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
    const p = planBack(list.map((r) => ({ ...r, offered: kind === 'send' ? r.send_back : r.reopen || r.undo === 'reopen' })), read, (n) => (kind === 'send' ? sendBackMove(n, done) : reopenMove(n, done)), kind)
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
/**
 * Finished's Restore (BAT-D54 C; BAT-D56 B): the arc page's dialog, read
 * from the ticket as it stands, to restore_to; the server's refusal shows
 * in it.
 */
function FinishedRestore({ row, onClose, onDone }: { row: FinishedRow; onClose: () => void; onDone: () => void }) {
  const toast = useToast()
  const t = useApi(`finished.restore:${row.id}`, () => call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: row.ticket }, query: { view: 'current' } } })))
  if (t.error) return <ProblemNotice error={t.error} />
  if (!t.data) return null
  const to = t.data.restore_to || row.restore_to || ''
  const move: ArcMove = { to, label: plainLabel(to) }
  const words = restoreDialog(row.ticket, move.label)
  return (
    <MoveDialog
      t={t.data.ticket as components['schemas']['TicketView']}
      open={{ kind: 'back', move, title: words.title, ask: 'Why?', words: words.words, marks: [<Undo size={14} />, <Note size={14} />], send: words.send }}
      place={undefined}
      onClose={onClose}
      onDone={() => {
        toast(`Restored to ${move.label}. Claims and waits the drop ended stay ended.`, 'success')
        onDone()
      }}
    />
  )
}

/**
 * A row's Reopen (BAT-30), as the ticket page's: the ticket read as it
 * stands, its reopen move from next_transitions, sent through the move's
 * own flow, whose dialog asks by name for the fields the move needs (a
 * reason, a goal) and sends them. A move that needs none asks for its
 * reason first. One the viewer may not make says so.
 */
function FinishedReopen({ row, config, onClose, onDone }: { row: FinishedRow; config: Cfg; onClose: () => void; onDone: () => void }) {
  const toast = useToast()
  const [step, setStep] = useState<'read' | 'reason' | 'sent'>('read')
  const [opened] = useState(() => Date.now())
  const t = useApi(`finished.reopen:${row.id}:${opened}`, () => call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: row.ticket }, query: { view: 'current' } } })))
  const flow = useMoveFlow({
    config,
    onMoved: (_t, to) => {
      toast(`Reopened ${row.ticket}: it is in ${stateLabel(config, to)}.`, 'success')
      onDone()
    },
    onConflict: (_t, p) => {
      toast(p.detail || p.title, 'error')
      onClose()
    },
  })
  const tk = t.data?.ticket
  const target = t.data ? reopenMove((t.data.next_transitions ?? []) as Move[], (st) => isFinished(config, st)) : undefined
  const subject = tk && { key: tk.key, version: tk.version, from: tk.state, title: tk.title }
  useEffect(() => {
    if (step !== 'read' || !t.data) return
    if (!target || !subject) {
      toast(`${row.ticket}: You may not reopen it from here.`, 'error')
      onClose()
    } else if (target.needs?.length) {
      setStep('sent')
      flow.move(subject, target.to)
    } else setStep('reason')
    // Once, when the ticket is read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [t.data])
  // The flow's dialog closed without a move.
  useEffect(() => {
    if (step === 'sent' && !flow.open && !flow.busy) onClose()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, flow.open, flow.busy])
  if (t.error) return <ProblemNotice error={t.error} />
  if (step === 'reason' && subject && target)
    return (
      <BackDialog
        kind="reopen"
        rows={[{ ticket: row.ticket, title: row.title }]}
        busy={flow.busy}
        onCancel={onClose}
        onGo={(reason) => {
          setStep('sent')
          flow.move(subject, target.to, reason)
        }}
      />
    )
  return <>{flow.ui}</>
}

export function FinishedPage() {
  const now = useNow()
  const navigate = useNavigate()
  const search = new URLSearchParams(useLocation().search)
  const filter = filterOf(search.get('by'))
  const [restoring, setRestoring] = useState<FinishedRow>()
  const [reopening, setReopening] = useState<FinishedRow>()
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
          filter={filter}
          onFilter={(f) => navigate(finishedHref(f, search.get('ws')), { replace: true })}
          label={(ws, st) => {
            const l = stateLabel(cfgOf(ws), st)
            return l && l !== st ? l : plainLabel(st)
          }}
          onRestore={setRestoring}
          onReopen={setReopening}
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
      {reopening && (
        <FinishedReopen
          key={reopening.id}
          row={reopening}
          config={cfgOf(reopening.workspace)}
          onClose={() => setReopening(undefined)}
          onDone={() => {
            setReopening(undefined)
            changed()
          }}
        />
      )}
      {restoring && (
        <FinishedRestore
          row={restoring}
          onClose={() => setRestoring(undefined)}
          onDone={() => {
            setRestoring(undefined)
            changed()
          }}
        />
      )}
    </Page>
  )
}
