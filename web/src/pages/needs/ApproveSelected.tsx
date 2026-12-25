// Approve selected (BAT-248): Approve's ticket approvals each take a
// checkbox; Select all and Approve selected (N) sit above the list. Select
// all selects every ticket approval of the section, the rows folded behind
// Show more too, and says how many. The confirm lists the tickets chosen
// from the rows already read. Approve reads each workspace's workflow and
// its tickets in the rows' states, once, for each ticket's version and the
// move that approves it, then sends ticket.transition_many, one call per
// target state, each ticket its own move and approval on the server. The
// result line says how many were approved and names each one not approved,
// with the reason and a link.
import { createContext, useContext, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { needsKeys, useNeedsWhole, type NeedsQuery } from '../../api/queries'
import type { OwedRow } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { approvalMoves } from '../../lib/approvalCall'
import { approvable, batches, chosen, outcome, plan, resultLine, selectable, type NotApproved, type Planned } from '../../lib/approveSelected'
import { configTargets, stateLabel } from '../../lib/workflow'
import { useSession } from '../../session'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import s from './ApproveSelected.module.css'

/** The section's selection, for each row's checkbox. */
export const PickRows = createContext<{ has: (key: string) => boolean; toggle: (key: string) => void } | undefined>(undefined)

/** A row's checkbox, when the row is a ticket approval and the section selects. */
export function RowPick({ r }: { r: OwedRow }) {
  const pick = useContext(PickRows)
  if (!pick) return null
  // A row with nothing to select keeps the checkbox's column, so the list's rows line up.
  if (!selectable(r) || !r.ticket) return <input type="checkbox" className={`${s.pick} ${s.spacer}`} tabIndex={-1} aria-hidden="true" disabled />
  const key = r.ticket
  return <input type="checkbox" className={s.pick} aria-label={`Select ${key}`} checked={pick.has(key)} onChange={() => pick.toggle(key)} data-testid="needs-row-pick" />
}

type Cfg = Parameters<typeof approvalMoves>[0]

/** A workspace's tickets in these states, every page: each one's state and version. */
async function readTickets(ws: string, states: string[]): Promise<Map<string, { state: string; version: number }>> {
  const out = new Map<string, { state: string; version: number }>()
  let cursor: string | undefined
  for (let i = 0; i < 50; i++) {
    const page = await call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { state: states.slice(0, 20), limit: 200, cursor } } }))
    for (const t of page?.tickets ?? []) out.set(t.key, { state: t.state, version: t.version })
    cursor = page?.next_cursor
    if (!cursor) break
  }
  return out
}

let calls = 0

/** Approve's list with its selection: the bar above, the checkboxes in it, the confirm and the result. */
export function ApproveSelected({ rows, folded, q, onChanged, children }: { rows: readonly OwedRow[]; folded: boolean; q: NeedsQuery; onChanged: () => void; children: ReactNode }) {
  const { membership } = useSession()
  // Rows folded behind Show more: the whole section, under the page's query, for Select all.
  const whole = useNeedsWhole(folded && rows.some(selectable) ? { ...q, section: 'approve' } : null).data
  const known = !folded || !!whole
  const every = useMemo(() => approvable(rows, folded && whole ? (whole.rows ?? []) : undefined), [rows, folded, whole])
  const listed = useMemo(() => every.map((r) => r.ticket ?? ''), [every])
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set())
  const [confirming, setConfirming] = useState<OwedRow[]>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [result, setResult] = useState<{ approved: number; not: NotApproved[] }>()
  const picked = chosen(selected, listed)
  const all = listed.length > 0 && picked.length === listed.length
  const pick = useMemo(
    () => ({
      has: (k: string) => selected.has(k),
      toggle: (k: string) =>
        setSelected((was) => {
          const next = new Set(was)
          if (!next.delete(k)) next.add(k)
          return next
        }),
    }),
    [selected],
  )
  if (listed.length === 0 && !result) return <>{children}</>

  // The confirm: the tickets chosen, from the rows already read.
  function confirm() {
    setError(undefined)
    const byKey = new Map(every.map((r) => [r.ticket ?? '', r]))
    setConfirming(picked.flatMap((k) => byKey.get(k) ?? []))
  }

  async function approve() {
    if (!confirming) return
    setBusy(true)
    setError(undefined)
    try {
      const planned: Planned[] = []
      const not: NotApproved[] = []
      const byWs = new Map<string, OwedRow[]>()
      for (const r of confirming) byWs.set(r.workspace, [...(byWs.get(r.workspace) ?? []), r])
      for (const [ws, list] of byWs) {
        const [got, read] = await Promise.all([
          call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws } } })),
          readTickets(ws, [...new Set(list.map((r) => r.state ?? ''))].filter(Boolean)),
        ])
        const cfg = (got as { config?: Cfg } | undefined)?.config
        const m = membership(ws)
        const viewer = { human: true, access: m?.access, roles: m?.roles ?? [] }
        const p = plan(list, read, (st) => approvalMoves(cfg, st, configTargets(cfg, st), viewer)?.primary?.to, (st) => stateLabel(cfg, st))
        planned.push(...p.planned)
        not.push(...p.not)
      }
      let approved = 0
      calls += 1
      const stamp = `ui-approve-${Date.now().toString(36)}-${calls}`
      for (const [i, b] of batches(planned).entries()) {
        const sent = await call(() => api.POST('/v1/tickets/transitions', { body: { idempotency_key: `${stamp}-${i}`, to: b.to, tickets: b.tickets } }))
        const o = outcome((sent?.results ?? []) as Parameters<typeof outcome>[0])
        approved += o.approved.length
        not.push(...o.not)
      }
      setResult({ approved, not })
      setSelected(new Set())
      setConfirming(undefined)
      invalidate(needsKeys.all)
      onChanged()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  const n = confirming?.length ?? 0
  return (
    <PickRows.Provider value={pick}>
      {listed.length > 0 && (
        <div className={s.bar} data-testid="approve-selected-bar">
          <label className={s.all}>
            <input
              type="checkbox"
              className={s.pick}
              checked={all}
              disabled={!known}
              ref={(el) => {
                if (el) el.indeterminate = picked.length > 0 && !all
              }}
              onChange={() => setSelected(all ? new Set() : new Set(listed))}
              data-testid="approve-select-all"
            />
            {known ? `Select all ${listed.length}` : 'Select all'}
          </label>
          <Button size="sm" variant="primary" disabled={picked.length === 0} onClick={confirm} data-testid="approve-selected">
            Approve selected ({picked.length})
          </Button>
        </div>
      )}
      {result && (
        <div className={s.result} role="status" data-testid="approve-result">
          <p className={s.line}>{resultLine(result.approved, result.not.length)}</p>
          {result.not.length > 0 && (
            <ul className={s.list}>
              {result.not.map((x) => (
                <li key={x.key} data-testid="approve-not" data-key={x.key}>
                  <Link to={`/t/${x.key}`} className={s.key}>
                    {x.key}
                  </Link>
                  {x.line.slice(x.key.length)}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      {children}
      {confirming && (
        <Dialog
          title={`Approve ${n} ${n === 1 ? 'ticket' : 'tickets'}?`}
          onClose={() => setConfirming(undefined)}
          testid="approve-confirm"
          footer={
            <>
              <Button variant="secondary" onClick={() => setConfirming(undefined)}>
                Cancel
              </Button>
              <Button variant="primary" busy={busy} disabled={busy || n === 0} onClick={() => void approve()} data-testid="approve-confirm-go">
                Approve {n}
              </Button>
            </>
          }
        >
          <p className={s.lead}>Each ticket is approved on its own and records its own approval. One that cannot be approved stays where it is, and the result says why.</p>
          <ProblemNotice error={error} />
          <ul className={s.list}>
            {confirming.map((r) => (
              <li key={r.ticket} data-testid="approve-confirm-row" data-key={r.ticket}>
                <span className={s.key}>{r.ticket}</span> {r.what}
              </li>
            ))}
          </ul>
        </Dialog>
      )}
    </PickRows.Provider>
  )
}
