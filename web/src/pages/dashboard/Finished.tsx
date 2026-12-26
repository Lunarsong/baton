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
import { batches, outcome, type NotApproved } from '../../lib/approveSelected'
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
  type FinishedFilter,
  type FinishedRow,
  type Move,
  midSentence,
} from '../../lib/finished'
import { useNow, usePhone } from '../../lib/hooks'
import { conflictText } from '../../lib/problem'
import { restoreDialog } from '../../lib/restore'
import { wsOfTicket } from '../../lib/current'
import { categoryOf, isFinished, plainLabel, stateLabel } from '../../lib/workflow'
import { CoordChip } from '../../ui/CoordChip'
import { Tabs } from '../../ui/Tabs'
import { Note, Undo } from '../../icons'
import type { ArcMove } from '../../lib/arcActions'
import { MoveDialog } from '../arcs/ArcActions'
import { useToast } from '../../ui/Toast'
import { useMoveFlow, type MoveSubject } from '../../components/MoveFlow'
import { moveConflict, type MoveConflict } from '../../lib/moveConflict'
import type { components } from '../../api/schema'
import { useSession } from '../../session'
import { Button } from '../../ui/Button'
import { StateChip } from '../../ui/StateChip'
import { BackDialog } from './BackDialog'
import { DashTabs, useDashConfigs } from './DashTabs'
import a from '../needs/ApproveSelected.module.css'
import s from './Finished.module.css'

/** Rows shown before Show more. */
export const FOLD_AT = 25

export interface BackResult {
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
  onBack: (rows: FinishedRow[], reason: string) => Promise<BackResult>
  /** The filter (BAT-D54 C); All when not given. */
  filter?: FinishedFilter
  onFilter?: (f: FinishedFilter) => void
  /** A state's label in a workspace. */
  label?: (ws: string, state: string) => string
  /** A drop's Restore: opens the arc page's dialog for the row. */
  onRestore?: (r: FinishedRow) => void
  /** A row's Reopen: the ticket's own move, as the ticket page makes it. */
  onReopen: (r: FinishedRow) => void
}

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
  const [asking, setAsking] = useState<FinishedRow[]>()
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
    p.onReopen(r)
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
      setResult(await p.onBack(asking, reason))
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
        <Button size="sm" variant="primary" disabled={toSend.length === 0 || busy} onClick={() => (setError(undefined), setAsking(toSend))} data-testid="finished-send-back">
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
              <p className={a.line}>{backResultLine(result.moved, result.not.length)}</p>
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
                      ) : r.send_back ? (
                        <Button size="sm" onClick={() => (setError(undefined), setAsking([r]))} aria-label={`Send back ${key}`} data-testid="finished-row-send-back">
                          Send back
                        </Button>
                      ) : r.reopen ? (
                        <Button size="sm" variant="ghost" onClick={() => reopen(r)} aria-label={`Reopen ${key}`} data-testid="finished-row-reopen">
                          Reopen
                        </Button>
                      ) : (
                        <Link to={rowHref(r)} className={s.open} data-testid="finished-row-open">
                          Open {key}
                        </Link>
                      )}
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
      {asking && <BackDialog kind="send" rows={asking} busy={busy} error={error} onCancel={() => setAsking(undefined)} onGo={(reason) => void go(reason)} />}
    </div>
  )
}

type Cfg = Config | undefined

let calls = 0

/** Each ticket as just read: its state, version and the moves it offers the viewer. */
async function readEach(keys: readonly string[]): Promise<Map<string, { state: string; version: number; next: Move[]; backTo?: string }>> {
  const out = new Map<string, { state: string; version: number; next: Move[]; backTo?: string }>()
  for (let i = 0; i < keys.length; i += 6) {
    await Promise.all(
      keys.slice(i, i + 6).map(async (key) => {
        const t = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key }, query: { view: 'current' } } })).catch(() => undefined)
        if (t) out.set(key, { state: t.ticket.state, version: t.ticket.version, next: (t.next_transitions ?? []) as Move[], backTo: t.approval?.send_back_to })
      }),
    )
  }
  return out
}

/** Sends back the rows chosen, each its own move, and says how it went; label names a workspace's state. */
export async function moveBack(rows: readonly FinishedRow[], reason: string, label: (ws: string, state: string) => string): Promise<BackResult> {
  const { planned, not } = planBack(rows, await readEach(rows.map((r) => r.ticket)), (t, st) => midSentence(label(wsOfTicket(t) ?? '', st)))
  let moved = 0
  calls += 1
  const stamp = `ui-send-back-${Date.now().toString(36)}-${calls}`
  for (const [i, b] of batches(planned).entries()) {
    const sent = await call(() => api.POST('/v1/tickets/transitions', { body: { idempotency_key: `${stamp}-${i}`, to: b.to, tickets: b.tickets, reason } }))
    const o = outcome((sent?.results ?? []) as Parameters<typeof outcome>[0], 'send it back')
    moved += o.approved.length
    not.push(...o.not)
  }
  return { moved, not }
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
 * reason first. One the viewer may not make says so. A ticket that is no
 * longer where the row says is not moved: the person is told where it is,
 * and the list is read again (onDone). One that changes before the move is
 * sent is not moved either: the dialog stays with what was typed and says
 * what changed, and the list is read again under it (onChanged). A project
 * moves by its own workflow, projects.
 */
export function FinishedReopen({ row, config, projects, label, onClose, onDone, onChanged }: { row: FinishedRow; config: Cfg; projects?: NonNullable<Cfg>['workflow']; label: (state: string) => string; onClose: () => void; onDone: () => void; onChanged: () => void }) {
  const toast = useToast()
  const [step, setStep] = useState<'read' | 'reason' | 'sent'>('read')
  // The reason dialog's conflict, and the ticket at the version its next send names.
  const [again, setAgain] = useState<{ t: MoveSubject; conflict: MoveConflict }>()
  const [opened] = useState(() => Date.now())
  const t = useApi(`finished.reopen:${row.id}:${opened}`, () => call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: row.ticket }, query: { view: 'current' } } })))
  const tk = t.data?.ticket
  const movesBy = tk?.type === (config?.arc_type || 'arc') && projects ? { workflow: projects } : undefined
  const flow = useMoveFlow({
    config,
    movesBy,
    // The flow's own toast says it moved.
    onMoved: onDone,
    onConflict: (t, p, kept) => {
      if (kept) return onChanged()
      if (step === 'reason') {
        setAgain(moveConflict(t, p, movesBy ?? config))
        return onChanged()
      }
      toast(conflictText(row.ticket, p), 'error')
      onDone()
    },
  })
  const target = t.data ? reopenMove((t.data.next_transitions ?? []) as Move[], (st) => isFinished(movesBy ?? config, st)) : undefined
  const subject = tk && { key: tk.key, version: tk.version, from: tk.state, title: tk.title }
  useEffect(() => {
    if (step !== 'read' || !t.data) return
    if (tk && tk.state !== row.state) {
      toast(`${row.ticket} changed since this list was read: it is in ${midSentence(movesBy ? stateLabel(movesBy, tk.state) : label(tk.state))} now.`, 'error')
      onDone()
    } else if (!target || !subject) {
      toast(`${row.ticket}: You may not reopen it from here.`, 'error')
      onDone()
    } else if (target.needs?.length) {
      setStep('sent')
      flow.move(subject, target.to)
    } else setStep('reason')
    // Once, when the ticket is read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [t.data])
  // A send from the reason dialog that needs more: the flow's own dialog takes over, the reason in it.
  useEffect(() => {
    if (step === 'reason' && flow.open) setStep('sent')
  }, [step, flow.open])
  // The flow's dialog closed without a move.
  useEffect(() => {
    if (step === 'sent' && !flow.open && !flow.busy) onClose()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, flow.open, flow.busy])
  if (t.error) return <ProblemNotice error={t.error} />
  if (step === 'reason' && !flow.open && subject && target)
    return (
      <BackDialog
        kind="reopen"
        rows={[{ ticket: row.ticket, title: row.title }]}
        busy={flow.busy}
        conflict={again?.conflict}
        onCancel={onClose}
        onGo={(reason) => flow.move(again?.t ?? subject, target.to, reason)}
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
  const cfgs = useDashConfigs(wsList)
  const cfgOf = (ws: string) => cfgs.data?.get(ws)?.config
  const label = (ws: string, st: string) => {
    const l = stateLabel(cfgOf(ws), st)
    return l && l !== st ? l : plainLabel(st)
  }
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
          label={label}
          onRestore={setRestoring}
          onReopen={setReopening}
          onDismiss={async (body) => {
            const out = await call(() => api.POST('/v1/finished/dismiss', { body }))
            changed()
            return out.dismissed
          }}
          onBack={async (chosen, reason) => {
            try {
              return await moveBack(chosen, reason, label)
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
          projects={cfgs.data?.get(reopening.workspace)?.arc_workflow_effective}
          label={(st) => label(reopening.workspace, st)}
          onClose={() => setReopening(undefined)}
          onDone={() => {
            setReopening(undefined)
            changed()
          }}
          onChanged={changed}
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
