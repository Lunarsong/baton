// Team's Connections view (BAT-38; part D of team-permissions.html, the grid
// with A's selection): every connection the viewer lists, against the six
// permissions. A click marks a cell pending (B's sign and soft ground); a
// row's select box ticks it, with a bar at its left edge; with rows ticked a
// column's top box and Change permissions… act on them alone. One bar at the
// foot holds the selection and the save: every pending change, those a
// filter hides too, Discard and Review. The review lists each connection's
// signs, says that a removal ends its live sessions now, and confirms each
// added power once; Save sends connection.update_batch, at most 50
// connections a time. A row the viewer may not change is locked (mayChange).
// All state is lib/grid.ts's.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, call } from '../../api/client'
import { Check, Info, Warning } from '../../icons'
import type { ConnectionRow } from '../../api/types'
import { GiveButton, PermissionConfirm } from '../../components/PermissionConfirm'
import { ProblemNotice } from '../../components/ProblemNotice'
import { SCOPE_ORDER, SCOPE_WORDS } from '../../lib/approvals'
import { cx } from '../../lib/cx'
import { plural } from '../../lib/format'
import { usePhone } from '../../lib/hooks'
import {
  ARCS_LEVELS, GRID_SCOPES, atOnceWords, LEVEL_CELL, LEVEL_HINTS, LEVEL_WORDS, SAVE_LIMIT, levelCellOf, scopeName, withLevel, type ArcsLevel, afterSave, andList, applyChoices, applyColumn, cellOf, choiceCount, choicesOff, claimRows, claimWords, columnState, conflictWords, conflicted, endsWords, giveOffer, givingTicks, heldWords, holdCounts,
  mayChange, noneWords, reviewLead, saveWords, sentence, tally, toggleCell, topBoxRows, updatesOf, type Changer, type Choice, type ItemResult, type Pending,
} from '../../lib/grid'
import { projectWords } from '../../lib/problem'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Alert } from '../../ui/Alert'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { Popover } from '../../ui/Popover'
import { SearchField } from '../../ui/SearchField'
import { Select } from '../../ui/Select'
import { useToast } from '../../ui/Toast'
import { Avatar } from '../../ui/Who'
import s from './Grid.module.css'

const name = (c: ConnectionRow) => `${c.agent} on ${c.host_label}`
/** A refused item's reason when the connection changed since it was read (version_conflict). */
const CHANGED = 'changed'
/** How far above the window's foot a toast may reach, in pixels: a bar ending within it lifts the toasts. */
const TOAST_ZONE = 120

/** A check box whose mixed state is drawn (indeterminate, which is also its accessible state). */
function Box({ on, mixed, label, onChange, disabled }: { on: boolean; mixed?: boolean; label?: string; onChange: () => void; disabled?: boolean }) {
  return (
    <input
      type="checkbox"
      checked={on}
      aria-label={label}
      disabled={disabled}
      ref={(el) => {
        if (el) el.indeterminate = !!mixed
      }}
      onChange={onChange}
    />
  )
}

export interface GridProps {
  /** Every connection the viewer lists, revoked ones left out. */
  rows: ConnectionRow[]
  viewer: Changer
  /** Workspaces to filter by, with their names. */
  workspaces: { key: string; name?: string }[]
  /** C's way in: tick the connections lacking this permission, with nothing filtered away. */
  give?: string
  onGiven: () => void
  /** Whether rows are those read after the last change's refetch: C's way in waits for them. */
  read: boolean
  /** After a save: read the connections again. */
  onSaved: () => void
}

export function Grid({ rows: all, viewer, workspaces, give, onGiven, read, onSaved }: GridProps) {
  const toast = useToast()
  const [q, setQ] = useState('')
  const [agent, setAgent] = useState('')
  const [ws, setWs] = useState('')
  const [perm, setPerm] = useState('')
  const [pending, setPending] = useState<Pending>({})
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set())
  const [tip, setTip] = useState('')
  const [choosing, setChoosing] = useState(false)
  const [reviewing, setReviewing] = useState(false)
  const [saved, setSaved] = useState<ReadonlySet<string>>(new Set())
  const [refused, setRefused] = useState<Record<string, string>>({})
  // The last save's items not changed: D29's alert above the grid.
  const [outcome, setOutcome] = useState<{ sent: number; done: number; codes: string[] }>()
  const may = (c: ConnectionRow) => mayChange(c, viewer)

  // The filters: search by agent or host, the agent, a workspace, and a
  // permission held ("has:") or lacking ("lacks:").
  const shown = useMemo(
    () =>
      all.filter((c) => {
        const text = `${c.agent} ${c.host_label}`.toLowerCase()
        if (q && !text.includes(q.toLowerCase())) return false
        if (agent && c.agent !== agent) return false
        if (ws && !(c.workspaces ?? []).includes(ws)) return false
        const [how, p] = perm.split(':')
        if (p && (how === 'has') !== (c.scopes ?? []).includes(p)) return false
        return true
      }),
    [all, q, agent, ws, perm],
  )
  const shownIds = useMemo(() => new Set(shown.map((c) => c.id)), [shown])
  const t = tally(all, shownIds, pending)
  const changeable = shown.filter(may)
  const tickedRows = all.filter((c) => ticked.has(c.id))

  // While the bar shows, the toasts rise above it, clear of its Review
  // (data-toast-lift): when the bar reaches the foot of the window, where
  // the toasts sit, --toast-lift is the height from the bar's top to the
  // window's foot; when the list is short and the bar ends higher, it is 0.
  const bar = useRef<HTMLDivElement>(null)
  const barShown = ticked.size > 0 || t.connections > 0
  useEffect(() => {
    const el = bar.current
    if (!barShown || !el) return
    const root = document.documentElement
    const place = () => {
      const r = el.getBoundingClientRect()
      const foot = window.innerHeight
      root.style.setProperty('--toast-lift', `${r.bottom > foot - TOAST_ZONE ? Math.max(0, Math.round(foot - r.top)) : 0}px`)
    }
    place()
    const ro = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(place)
    ro?.observe(el)
    if (el.parentElement) ro?.observe(el.parentElement)
    document.addEventListener('scroll', place, { capture: true, passive: true })
    window.addEventListener('resize', place)
    return () => {
      ro?.disconnect()
      document.removeEventListener('scroll', place, { capture: true })
      window.removeEventListener('resize', place)
      root.style.removeProperty('--toast-lift')
    }
  }, [barShown])

  // C's way in: every connection lacking the permission ticked, nothing
  // filtered away.
  // It opens from a single connection's Edit permissions (give) or from
  // this grid's own save of one connection (giving).
  const [giving, setGiving] = useState<string>()
  // The ticks the way in set, with the permission they lack: the selection
  // says so (D31) until the ticks change, each change being a new set.
  const [lacking, setLacking] = useState<{ p: string; ticks: ReadonlySet<string> }>()
  useEffect(() => {
    const p = give ?? giving
    if (!p || all.length === 0) return
    // Only the rows read after the save's refetch: before it, the connection just given p still lacks it.
    const ticks = givingTicks(all, p, may, read)
    if (!ticks) return
    setQ('')
    setAgent('')
    setWs('')
    setPerm('')
    const n = new Set(ticks)
    setTicked(n)
    setLacking({ p, ticks: n })
    setGiving(undefined)
    if (give) onGiven()
    // may reads viewer; the way in runs once per request, when the rows are read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [give, giving, all.length, read])

  const head = ticked.size > 0 ? `For the ${ticked.size} selected` : changeable.length < shown.length ? `For the ${changeable.length} you can change` : `For all ${shown.length} shown`
  const scopeWords = ticked.size > 0 ? `${ticked.size} selected` : changeable.length < shown.length ? `the ${changeable.length} you can change` : `all ${shown.length} shown`
  const topRows = topBoxRows(shown, all, ticked, may)
  const tickAll = changeable.length > 0 && changeable.every((c) => ticked.has(c.id))
  const tickSome = !tickAll && changeable.some((c) => ticked.has(c.id))
  const tick = (id: string) =>
    setTicked((x) => {
      const n = new Set(x)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  const toFix = t.none.length
  const sending = updatesOf(t)
  const over = t.connections - toFix > SAVE_LIMIT
  // The save bar's sub-line adds it to whichever message it shows.
  const overWords = `A save sends ${SAVE_LIMIT} connections; the rest stay pending for the next.`
  // The review: what this save sends, its changes a filter hides, and the agents gaining a power.
  const sentList = t.list.filter((ch) => sending.some((u) => u.id === ch.row.id))
  const powered = [...new Set(sending.filter((u) => u.confirm?.length).map((u) => u.handle))]
  // A row's pending signs in words ("+ attach and − decide"), and whether only refused rows are pending.
  const signsOf = (c: ConnectionRow) => {
    const ch = t.list.find((x) => x.row.id === c.id)
    return andList([...(ch?.added ?? []).map((p) => `+ ${scopeName(p)}`), ...(ch?.removed ?? []).map((p) => `− ${scopeName(p)}`)])
  }
  const onlyRefused = t.list.length > 0 && t.list.every((ch) => refused[ch.row.id])

  // Save: connection.update_batch, each item a connection.update of its own,
  // keyed by its index; a retry keeps the batch's key only for the same items.
  const idem = useIdemKey()
  const save = useSubmit(async () => {
    const list = t.list.filter((ch) => sending.some((u) => u.id === ch.row.id))
    try {
      const r = await call(() => api.POST('/v1/connections/updates', { body: { idempotency_key: idem.get(JSON.stringify(sending)), updates: sending as (typeof sending[number] & { scopes: (typeof SCOPE_ORDER)[number][] })[] } }))
      idem.settle()
      const results = (r.results ?? []) as ItemResult[]
      const done = results.filter((x) => x.status < 300)
      const doneList = list.filter((ch) => done.some((x) => x.key === ch.row.id))
      // "impl-1’s live session on box-a ended": each connection whose sessions the save ended.
      const ended = andList(
        doneList.flatMap((ch) => {
          const n = (done.find((x) => x.key === ch.row.id)?.ack as { sessions_ended?: number } | undefined)?.sessions_ended ?? 0
          return n ? [`${ch.row.agent}’s ${n === 1 ? 'live session' : `${n} live sessions`} on ${ch.row.host_label}`] : []
        }),
      )
      const changes = doneList.reduce((n, ch) => n + ch.added.length + ch.removed.length, 0)
      const hidden = doneList.filter((ch) => ch.hidden)
      // A connection that also lost a permission had its sessions ended: what it gained waits for the next.
      const atOnce = !!atOnceWords(doneList) && doneList.every((ch) => ch.added.length === 0 || !endsWords(ch))
      setPending(afterSave(pending, results, all))
      setSaved(new Set(done.map((x) => x.key)))
      const why: Record<string, string> = {}
      const codes: string[] = []
      for (const x of results.filter((x) => x.status >= 300)) {
        const p = x.problem as { detail?: string; title?: string; code?: string } | undefined
        why[x.key] = conflicted([x]).length ? CHANGED : (projectWords(p?.detail) || p?.title ||`refused (${x.status})`)
        codes.push(`${p?.code ?? x.status} · connection ${x.key}`)
      }
      setRefused(why)
      setOutcome(codes.length ? { sent: results.length, done: done.length, codes } : undefined)
      setReviewing(false)
      // C's way in only when the save was of one connection and it changed.
      const one = giveOffer(list, results)
      if (one) {
        // One connection given a permission: C's way in, to give it to others,
        // naming the live sessions the change ended, as Edit permissions does.
        const p = one.added[0]
        toast(
          <>
            {name(one.row)} now has {one.next.join(', ')}.{ended ? ` ${ended} ended.` : ''}{' '}
            <button type="button" className={s.linkBtn} onClick={() => setGiving(p)} data-testid="grid-give-to-others">
              Give {p} to others…
            </button>
          </>,
          'success',
        )
      } else if (done.length > 0) {
        const hiddenWords = hidden.length
          ? `, ${hidden.reduce((n, ch) => n + ch.added.length + ch.removed.length, 0)} of them on ${hidden.map((ch) => name(ch.row)).join(', ')}, which the filter hides`
          : ''
        toast(
          `${plural(done.length, 'connection')} changed, ${plural(changes, 'change')}${hiddenWords}.${ended ? ` ${ended} ended.` : ''}${atOnce ? ' What is added works at once.' : ''}`,
          'success',
        )
      }
      onSaved()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })

  const wsTiles = (c: ConnectionRow) => (
    <>
      {(c.workspaces ?? []).map((w) => (
        <span key={w} className={s.tile}>
          {w}
        </span>
      ))}
      {(c.workspaces_count ?? 0) > (c.workspaces ?? []).length && <span className={s.more}>+{(c.workspaces_count ?? 0) - (c.workspaces ?? []).length}</span>}
    </>
  )
  const lockWhy = (c: ConnectionRow) => {
    if ((c.workspaces_count ?? 0) > (c.workspaces ?? []).length) return 'Needs an operator: it lists more workspaces than this row names'
    const others = (c.workspaces ?? []).filter((w) => !viewer.isAdmin(w))
    return `Needs an admin of ${others.join(', ')} too`
  }

  // D29: the last save's connections not changed, among those still pending.
  const notChanged = all.filter((c) => refused[c.id] && t.list.some((ch) => ch.row.id === c.id))
  const oneNot = notChanged.length === 1
  const allChanged = notChanged.every((c) => refused[c.id] === CHANGED)
  // D30: why rows are locked, above the grid.
  const lockedShown = shown.filter((c) => !may(c) && !c.revoked_at)
  const cutLocked = lockedShown.filter((c) => (c.workspaces_count ?? 0) > (c.workspaces ?? []).length)
  const adminLocked = lockedShown.filter((c) => !cutLocked.includes(c) && (c.workspaces ?? []).some((w) => !viewer.isAdmin(w)))
  const agentsOf = (rows: ConnectionRow[]) => [...new Set(rows.map((c) => c.agent))]
  const lockNote = (() => {
    if (adminLocked.length + cutLocked.length === 0) return ''
    const parts = ['You change a connection’s permissions when you are an admin of every workspace it lists.']
    if (adminLocked.length) {
      const one = agentsOf(adminLocked).length === 1
      const others = andList([...new Set(adminLocked.flatMap((c) => (c.workspaces ?? []).filter((w) => !viewer.isAdmin(w))))])
      parts.push(`${andList(agentsOf(adminLocked))} also list${one ? 's' : ''} ${others}, so ${one ? 'it needs' : 'they need'} an admin of ${others} too, or an operator.`)
    }
    if (cutLocked.length) {
      const one = agentsOf(cutLocked).length === 1
      parts.push(`${andList(agentsOf(cutLocked))} list${one ? 's' : ''} more workspaces than ${one ? 'its row names, so it needs' : 'their rows name, so they need'} an operator.`)
    }
    return parts.join(' ')
  })()

  return (
    <div className={s.view} data-testid="team-grid">
      {outcome && notChanged.length > 0 && (
        <Alert tone="danger" className={s.outcome} testid="grid-outcome">
          <p>
            <b>
              {outcome.done} of {outcome.sent} changed. {andList(notChanged.map(name))} did not:
            </b>{' '}
            {allChanged ? (oneNot ? 'it changed since you read it.' : 'they changed since you read them.') : oneNot ? sentence(refused[notChanged[0].id]) : 'each row says why.'}
          </p>
          <p className={s.ofix}>
            {oneNot ? 'Its row shows it as it is now, with your change kept. Review it again to send it.' : 'Their rows show them as they are now, with your changes kept. Review them again to send them.'}
          </p>
          <details className={s.odetails}>
            <summary>Details</summary>
            {outcome.codes.join('; ')}
          </details>
        </Alert>
      )}
      {lockNote && (
        <p className={s.lockNote} data-testid="grid-lock-note">
          <LockGlyph />
          <span>{lockNote}</span>
        </p>
      )}
      <div className={s.tools}>
        <SearchField label="Search by agent or host" placeholder="Search by agent or host" value={q} onChange={setQ} className={s.search} testid="grid-search" />
        <Select label="Agent" hideLabel className={s.filter} value={agent} onChange={(e) => setAgent(e.target.value)} options={[{ value: '', label: 'Agent: any' }, ...[...new Set(all.map((c) => c.agent))].sort().map((a) => ({ value: a, label: `Agent: ${a}` }))]} data-testid="grid-agent" />
        <Select label="Workspace" hideLabel className={s.filter} value={ws} onChange={(e) => setWs(e.target.value)} options={[{ value: '', label: 'Workspace: any' }, ...workspaces.map((w) => ({ value: w.key, label: `Workspace: ${w.key}` }))]} data-testid="grid-workspace" />
        <Select
          label="Permission"
          hideLabel
          className={s.filter}
          value={perm}
          onChange={(e) => setPerm(e.target.value)}
          options={[{ value: '', label: 'Permission: any' }, ...SCOPE_ORDER.flatMap((p) => [{ value: `has:${p}`, label: `Has ${p}` }, { value: `lacks:${p}`, label: `Lacks ${p}` }])]}
          data-testid="grid-permission"
        />
        <span className={s.shown} data-testid="grid-shown">
          {shown.length} of {all.length} shown
        </span>
      </div>

      <div className={cx(s.grid)}>
        <div role="table" aria-label="Permissions of each connection">
          <div className={cx(s.gr, s.head, ticked.size > 0 && s.scoped)} role="row" data-testid="grid-head">
            <div className={s.gsel} role="columnheader">
              <Box
                on={tickAll}
                mixed={tickSome}
                label={`Select all ${changeable.length} shown`}
                disabled={changeable.length === 0}
                onChange={() => setTicked(tickAll ? new Set() : new Set([...ticked, ...changeable.map((c) => c.id)]))}
              />
            </div>
            <div className={s.gwho} role="columnheader">
              <span>Connection</span>
              <span className={s.gall} data-testid="grid-scope">
                {head}
              </span>
            </div>
            {GRID_SCOPES.map((p) => {
              // Claim's top box acts on the rows without write; the rest hold it by write (team-3.html).
              const rows = p === 'claim' ? claimRows(topRows, pending) : topRows
              const via = topRows.length - rows.length
              const st = columnState(rows, pending, p)
              const words = p === 'claim' && via > 0 ? `claim on the ${rows.length} ${ticked.size > 0 ? 'selected' : 'shown'} without write; ${via} ${via === 1 ? 'has' : 'have'} it through write` : `${p} on ${scopeWords}`
              return (
                <div key={p} className={s.gcell} role="columnheader" onMouseEnter={() => setTip(p)} onMouseLeave={() => setTip('')}>
                  <label className={s.topcheck} onFocus={() => setTip(p)} onBlur={() => setTip('')}>
                    <span>{p}</span>
                    <Box on={st === 'all'} mixed={st === 'some'} label={words} disabled={rows.length === 0} onChange={() => setPending(applyColumn(pending, rows, p))} />
                  </label>
                  {p === 'claim' && via > 0 && (
                    <span className={s.gviaHead} aria-hidden="true" data-testid="grid-claim-via">
                      {via} by write
                    </span>
                  )}
                  {tip === p && (
                    <span className={s.gtip} role="tooltip">
                      {words}
                    </span>
                  )}
                </div>
              )
            })}
            <div className={cx(s.gcell, s.garcs)} role="columnheader" data-testid="grid-arcs-head">
              <span className={s.topcheck}>projects</span>
            </div>
          </div>

          {shown.map((c) => {
            const locked = !may(c)
            const change = t.list.find((x) => x.row.id === c.id)
            const none = !!change && change.next.length === 0
            const why = change ? refused[c.id] : undefined
            return (
              <div key={c.id} className={cx(s.gr, ticked.has(c.id) && s.selected, locked && s.locked, (none || !!why) && s.problem)} role="row" data-testid="grid-row" data-host={c.host_label} data-agent={c.agent}>
                <div className={s.gsel} role="cell">
                  {locked ? (
                    <span className={s.lock} title={lockWhy(c)} data-testid="grid-lock">
                      <LockGlyph />
                      <span className="sr-only">{lockWhy(c)}</span>
                    </span>
                  ) : (
                    <Box on={ticked.has(c.id)} label={`Select ${name(c)}`} onChange={() => tick(c.id)} />
                  )}
                </div>
                <div className={s.gwho} role="rowheader">
                  <span className={s.cwho}>
                    <Avatar handle={c.agent} kind="agent" size={28} />
                    <b>{c.agent}</b>
                    <span className={s.on}>on {c.host_label}</span>
                    {why ? (
                      <Badge outline testid="grid-not-changed">
                        not changed
                      </Badge>
                    ) : (
                      saved.has(c.id) && (
                        <Badge testid="grid-changed">
                          changed just now
                        </Badge>
                      )
                    )}
                  </span>
                  <span className={s.cwss}>
                    {wsTiles(c)}
                    <span>{c.live_sessions ? plural(c.live_sessions, 'live session') : 'no live session'}</span>
                  </span>
                </div>
                {GRID_SCOPES.map((p) => {
                  const cell = cellOf(c, pending, p)
                  return (
                    <div key={p} className={cx(s.gcell, cell.sign === '+' && s.add, cell.sign === '−' && s.remove)} role="cell" data-scope={p} data-sign={cell.sign || undefined}>
                      {cell.byWrite ? (
                        // Claim by write (R85c) is no control: to change it, change write.
                        <span className={s.gvia} title="Claim by write: change write to change it" data-testid="grid-by-write">
                          <Check size={14} className={s.viaIcon} aria-hidden="true" />
                          <span className={s.plabel}>
                            claim<span className="sr-only">, by write</span>
                          </span>
                          <span className={s.viaWords} aria-hidden="true">
                            by write
                          </span>
                        </span>
                      ) : locked ? (
                        <span className={s.gm}>
                          <span className={s.gmark} aria-label={cell.on ? 'holds' : 'lacks'}>
                            {cell.on ? '✓' : '–'}
                          </span>
                          <span className={s.plabel}>{p}</span>
                        </span>
                      ) : (
                        <label className={s.cellcheck}>
                          <Box on={cell.on} label={`${p} for ${name(c)}${cell.sign === '+' ? ', added' : cell.sign === '−' ? ', taken away' : ''}`} onChange={() => setPending(toggleCell(pending, c, p))} />
                          <span className={s.plabel} aria-hidden="true">
                            {p}
                          </span>
                        </label>
                      )}
                      {cell.sign && (
                        <span className={s.sign} aria-hidden="true">
                          {cell.sign}
                        </span>
                      )}
                    </div>
                  )
                })}
                <ArcsCell c={c} locked={locked} pending={pending} onLevel={(l) => setPending(withLevel(pending, c, l))} />
                {none && (
                  <p className={s.gmsg} data-testid="grid-none">
                    <Warning size={14} aria-hidden="true" />
                    <span>{noneWords(name(c))}</span>
                  </p>
                )}
                {why && (
                  <p className={s.gmsg} data-testid="grid-conflict">
                    <Warning size={14} aria-hidden="true" />
                    <span>{conflictWords(why === CHANGED ? undefined : why, signsOf(c))}</span>
                  </p>
                )}
                {locked && !c.revoked_at && <span className="sr-only">{lockWhy(c)}</span>}
              </div>
            )
          })}
        </div>

        {/* The key and the save bar sit after the table, not inside it (BAT-40). */}
        <div className={s.gkey} data-testid="grid-key">
          <p>
            <b>by write</b>: claim comes with write; change write to change it. Untick write, and claim becomes a box, ticked, so it stays unless you untick it too.
          </p>
        </div>

        {barShown && (
          <div ref={bar} className={s.dbar} data-toast-lift="" data-testid="grid-bar">
            {ticked.size > 0 && (
              <div className={cx(s.part, s.selPart)} data-testid="grid-selection">
                <div className={s.what}>
                  {plural(ticked.size, 'connection')} selected
                  <span>{lacking?.ticks === ticked ? `Each lacks ${lacking.p}. Untick any to leave it out.` : tickedRows.map(name).join(', ')}</span>
                </div>
                <Button variant="ghost" onClick={() => setTicked(new Set())}>
                  Clear
                </Button>
                <Button variant="primary" aria-haspopup="dialog" onClick={() => setChoosing(true)} data-testid="grid-change">
                  Change permissions…
                </Button>
              </div>
            )}
            {t.connections > 0 && (
              <div className={s.part} data-testid="grid-save">
                <div className={s.what}>
                  {saveWords(t)}
                  <span>
                    {t.hiddenChanges > 0 ? (
                      <>
                        {t.hiddenChanges} hidden by the filter, on {t.hiddenRows.map(name).join(', ')}.{' '}
                        <button
                          type="button"
                          className={s.linkBtn}
                          onClick={() => {
                            setQ('')
                            setAgent('')
                            setWs('')
                            setPerm('')
                          }}
                          data-testid="grid-show-hidden"
                        >
                          Show them
                        </button>
                        {over && `. ${overWords}`}
                      </>
                    ) : toFix > 0 ? (
                      `A connection keeps at least one permission.${over ? ` ${overWords}` : ''}`
                    ) : over ? (
                      overWords
                    ) : onlyRefused ? (
                      `${andList(t.list.map((ch) => name(ch.row)))}, as ${t.list.length === 1 ? 'it is' : 'they are'} now.`
                    ) : (
                      'Nothing is saved until you review them.'
                    )}
                  </span>
                </div>
                <Button
                  variant="ghost"
                  onClick={() => {
                    setPending({})
                    setRefused({})
                    setOutcome(undefined)
                  }}
                  data-testid="grid-discard"
                >
                  Discard
                </Button>
                <Button variant={ticked.size > 0 ? undefined : 'primary'} aria-haspopup="dialog" disabled={toFix > 0} onClick={() => setReviewing(true)} data-testid="grid-review">
                  Review {plural(t.changes, 'change')}
                </Button>
              </div>
            )}
          </div>
        )}
      </div>

      {choosing && (
        <ChangeDialog
          rows={tickedRows.filter(may)}
          pending={pending}
          onClose={() => setChoosing(false)}
          onApply={(choices) => {
            setPending(applyChoices(pending, tickedRows.filter(may), choices))
            setTicked(new Set())
            setChoosing(false)
          }}
        />
      )}
      {reviewing && (
        <Dialog
          title={`Change ${plural(sending.length, 'connection')}?`}
          onClose={() => setReviewing(false)}
          testid="grid-review-dialog"
          className={s.change}
          footer={
            <>
              <Button onClick={() => setReviewing(false)}>Back</Button>
              <GiveButton busy={save.busy} disabled={sending.length === 0} onClick={() => void save.run()} data-testid="grid-save-now">
                Change {plural(sending.length, 'connection')}
              </GiveButton>
            </>
          }
        >
          <ProblemNotice error={save.error} />
          <p className={s.note} data-testid="grid-review-lead">
            {reviewLead(sentList)}
          </p>
          <ul className={s.review}>
            {sentList.map((ch) => (
              <li key={ch.row.id} data-testid="grid-review-row">
                <span className={s.rtop}>
                  <span className={s.cwho}>
                    <Avatar handle={ch.row.agent} kind="agent" size={20} />
                    <b>{ch.row.agent}</b>
                    <span className={s.on}>on {ch.row.host_label}</span>
                    {ch.hidden && <Badge outline>hidden by the filter</Badge>}
                  </span>
                  <span className={s.signs}>
                    {ch.added.map((p) => (
                      <span key={p} className={s.plus}>
                        + {scopeName(p)}
                      </span>
                    ))}
                    {ch.removed.map((p) => (
                      <span key={p} className={s.minus}>
                        − {scopeName(p)}
                      </span>
                    ))}
                  </span>
                </span>
                {claimWords(ch) && (
                  <span className={s.keeps} data-testid="grid-review-claim">
                    <Info size={14} className={s.keepsIcon} aria-hidden="true" />
                    <span>
                      <b>{claimWords(ch)!.lead}:</b> {claimWords(ch)!.rest}
                    </span>
                  </span>
                )}
                {endsWords(ch) && (
                  <span className={s.ends} data-testid="grid-review-ends">
                    <Warning size={14} className={s.endsIcon} aria-hidden="true" />
                    {endsWords(ch)}
                  </span>
                )}
              </li>
            ))}
          </ul>
          {over && <p className={s.note}>This save sends the first {SAVE_LIMIT} connections; the rest stay pending.</p>}
          {powered.length > 0 && <PermissionConfirm who={powered.length === 1 ? powered[0] : 'these agents'} powers={[...new Set(sending.flatMap((u) => u.confirm ?? []))]} />}
          {atOnceWords(sentList) && (
            <p className={cx(s.note, s.pnote)}>
              <Info size={14} className={s.endsIcon} aria-hidden="true" />
              {atOnceWords(sentList)}
            </p>
          )}
        </Dialog>
      )}
    </div>
  )
}

/** A's dialog: each permission, what it does, how many of the ticked rows hold it, and Leave as is, + Add or − Remove. Apply only marks cells. */
function ChangeDialog({ rows, pending, onClose, onApply }: { rows: ConnectionRow[]; pending: Pending; onClose: () => void; onApply: (c: Record<string, Choice>) => void }) {
  const [choices, setChoices] = useState<Record<string, Choice>>({})
  const counts = holdCounts(rows, pending)
  const n = choiceCount(rows, pending, choices)
  const words: Record<Choice, ReactNode> = { keep: 'Leave as is', add: '+ Add', remove: '− Remove' }
  return (
    <Dialog
      title={`Change permissions of ${plural(rows.length, 'connection')}`}
      onClose={onClose}
      testid="grid-change-dialog"
      className={s.change}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" disabled={n === 0} onClick={() => onApply(choices)} data-testid="grid-apply">
            Apply {plural(n, 'change')}
          </Button>
        </>
      }
    >
      <p className={s.note} data-testid="grid-change-lead">
        {andList(rows.map(name))}. Nothing is saved yet: Apply marks the changes in the grid, and the save bar reviews them with every other change.
      </p>
      <ul className={s.choices}>
        {SCOPE_ORDER.map((p) => {
          // + Add has nothing to do when every row holds it, − Remove when none does.
          const off = choicesOff(counts[p], rows.length)
          return (
            <li key={p} className={s.choice} data-scope={p}>
              <span className={s.cname}>
                <b>{p}</b>
                <span className={s.held}>{heldWords(counts[p], rows.length)}</span>
              </span>
              <span className={s.cwords}>{SCOPE_WORDS[p]}</span>
              <span className={s.seg} role="radiogroup" aria-label={p}>
                {(['keep', 'add', 'remove'] as Choice[]).map((c) => (
                  <label key={c} className={cx(s.segOpt, (choices[p] ?? 'keep') === c && s.segOn, c === 'remove' && s.segRemove, off[c] && s.segOff)}>
                    <input type="radio" name={`grid-${p}`} checked={(choices[p] ?? 'keep') === c} disabled={off[c]} onChange={() => setChoices({ ...choices, [p]: c })} />
                    {words[c]}
                  </label>
                ))}
              </span>
            </li>
          )
        })}
      </ul>
    </Dialog>
  )
}

/**
 * A row's Arcs cell (arcs plan, section 4; team-arcs-permission.html for an
 * agent): its level in words, "–" for none, as a button that opens the four
 * levels with what each allows; a pick marks the cell pending, as a click on
 * a box does. A row the viewer may not change shows the words alone.
 */
function ArcsCell({ c, locked, pending, onLevel }: { c: ConnectionRow; locked: boolean; pending: Pending; onLevel: (l: ArcsLevel) => void }) {
  const cell = levelCellOf(c, pending)
  // On a phone the Arcs cell has a row of its own, and its levels open from its left edge.
  const phone = usePhone()
  const words = LEVEL_CELL[cell.level]
  const label = `projects for ${name(c)}: ${LEVEL_WORDS[cell.level].toLowerCase()}${cell.sign ? `, was ${LEVEL_WORDS[cell.was].toLowerCase()}` : ''}`
  return (
    <div className={cx(s.gcell, s.garcs, cell.sign === '+' && s.add, cell.sign === '−' && s.remove)} role="cell" data-scope="arcs" data-sign={cell.sign || undefined} data-testid="grid-arcs">
      {locked ? (
        <span className={s.gm}>
          <span className={s.gmark}>{words || <span aria-label="No projects permission">–</span>}</span>
        </span>
      ) : (
        <Popover label={label} text={
            // The words are seen; the button's name is the label, which says whose level it is.
            <>
              <span className="sr-only">{label}</span>
              <span className={s.plabel} aria-hidden="true">
                projects
              </span>
              <span className={s.levelWords} aria-hidden="true">
                {words || '–'}
              </span>
            </>
          } variant="ghost" size="sm" align={phone ? 'start' : 'end'} className={s.levelBtn} panelClassName={s.levelPanel} fixed testid="grid-arcs-open">
          {(close) => (
            <fieldset className={s.levels}>
              <legend>
                <b>Projects permission</b> <span>for an agent, a level of its own</span>
              </legend>
              {ARCS_LEVELS.map((l) => (
                <label key={l} className={cx(s.level, cell.level === l && s.levelOn)}>
                  <input
                    type="radio"
                    name={`grid-arcs-${c.id}`}
                    checked={cell.level === l}
                    onChange={() => {
                      onLevel(l)
                      close()
                    }}
                  />
                  <span>
                    <b>{LEVEL_WORDS[l]}</b>
                    <span className={s.levelHint}>{LEVEL_HINTS[l]}</span>
                  </span>
                </label>
              ))}
            </fieldset>
          )}
        </Popover>
      )}
      {cell.sign && (
        <span className={s.sign} aria-hidden="true">
          {cell.sign}
        </span>
      )}
    </div>
  )
}

function LockGlyph() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <rect x="5" y="11" width="14" height="10" rx="2" />
      <path d="M8 11V7a4 4 0 0 1 8 0v4" />
    </svg>
  )
}
