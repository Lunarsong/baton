// The editor's map (workflow-editor.html, "Columns and moves"): the board's
// columns in board order, the moves between them drawn as arrows, the key in
// words, and the selected state's line (its moves as chips, Allow a move…,
// Move left and right, Remove…). The arrows are a picture only; the columns'
// names and the selected state's line say it in words.
import { useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react'
import type { Config, State } from '../../api/types'
import { CategoryShape, Close, Layout, Lock, Plus, Shield } from '../../icons'
import { plural } from '../../lib/format'
import { allows, humanOnly } from '../../lib/workflowDraft'
import { mapLayout, mapMoves, type Box, type Drawing } from '../../lib/workflowMap'
import { cx } from '../../lib/cx'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Panel } from '../../ui/Panel'
import { Popover, PopoverItem } from '../../ui/Popover'
import s from './Workflow.module.css'

export interface Column {
  state: State
  /** Added by the draft. */
  added: boolean
  /** Removed by the draft: shown, struck through, until the save. */
  gone: boolean
}

/** The map's columns: the draft's states, and each removed one where it stood. */
export function columnsOf(stored: Config, draft: Config): Column[] {
  const was = new Set((stored.workflow.states ?? []).map((x) => x.name))
  const out: Column[] = (draft.workflow.states ?? []).map((state) => ({ state, added: !was.has(state.name), gone: false }))
  const kept = new Set(out.map((c) => c.state.name))
  let at = 0
  for (const state of stored.workflow.states ?? []) {
    if (kept.has(state.name)) {
      at = out.findIndex((c) => c.state.name === state.name) + 1
      continue
    }
    out.splice(at, 0, { state, added: false, gone: true })
    at++
  }
  return out
}

/** "Doing, 3 tickets, limit 3, waits for a person’s approval". */
export function columnWords(label: string, count: number | undefined, wip: number | undefined, awaits: boolean): string {
  return [label, count === undefined ? undefined : count ? plural(count, 'ticket') : 'no tickets', wip ? `limit ${wip}` : undefined, awaits ? 'waits for a person’s approval' : undefined].filter(Boolean).join(', ')
}

function listWords(xs: string[]): string {
  return xs.length < 2 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')}, and ${xs[xs.length - 1]}`
}

export interface MapProps {
  stored: Config
  draft: Config
  counts: Record<string, number> | undefined
  sel: string
  label: (key: string) => string
  readOnly: boolean
  onSelect: (key: string) => void
  onAdd: () => void
  onAllow: (from: string, to: string) => void
  onStop: (from: string, to: string) => void
  onRules: (from: string, to: string) => void
  onShift: (key: string, by: -1 | 1) => void
  onRemove: (key: string) => void
  /**
   * A phone's Edit <state>, opening the state's own view in place of Move
   * left, Move right and Remove… (workflow-editor-phone.html).
   */
  onEdit?: (key: string) => void
  /** States with a problem that stops a save, drawn in the danger's tone. */
  bad?: ReadonlySet<string>
  /** The panel's title: "Columns and moves", or a proposal's. */
  title?: string
  /** Whose changes the drawing marks: "your changes", or "the proposal". */
  whose?: string
}

export function WorkflowMap(p: MapProps) {
  const { stored, draft, counts, sel, label, readOnly } = p
  const cols = columnsOf(stored, draft)
  const moves = mapMoves(stored, draft)
  const states = draft.workflow.states ?? []
  const lane = useRef<HTMLDivElement>(null)
  const [drawing, setDrawing] = useState<{ d: Drawing; w: number; h: number }>()
  const movesKey = JSON.stringify(moves) + sel + cols.map((c) => c.state.name + (c.state.label ?? '')).join()
  // The rules under the columns run lower the more there are: the lane's
  // foot grows to hold the lowest lock, line or label, so the key line
  // below never runs under them. A margin, so the lane's own size, which
  // the drawing is measured from, stays as it is.
  const svg = useRef<SVGSVGElement>(null)
  const [foot, setFoot] = useState(0)
  useLayoutEffect(() => {
    const el = lane.current
    const g = svg.current
    if (!el || !g || typeof g.getBBox !== 'function') return
    const b = g.getBBox()
    setFoot(Math.max(0, Math.ceil(b.y + b.height) + 8 - el.clientHeight))
  }, [drawing])

  useLayoutEffect(() => {
    const el = lane.current
    if (!el) return
    const draw = () => {
      const lr = el.getBoundingClientRect()
      const box: Record<string, Box> = {}
      let i = 0
      el.querySelectorAll<HTMLElement>(':scope > button[data-key]').forEach((c) => {
        const r = c.getBoundingClientRect()
        box[c.dataset.key!] = { l: r.left - lr.left, r: r.right - lr.left, t: r.top - lr.top, b: r.bottom - lr.top, i: i++ }
      })
      const stacked = getComputedStyle(el).gridAutoFlow.startsWith('row')
      setDrawing({ d: mapLayout(box, moves, sel, stacked, label), w: el.scrollWidth, h: el.scrollHeight })
    }
    draw()
    const ro = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(draw)
    ro?.observe(el)
    return () => ro?.disconnect()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [movesKey])

  const rails = moves.some((m) => m.from.length > 1)
  const selState = states.find((x) => x.name === sel)
  const index = states.findIndex((x) => x.name === sel)
  const targets = selState ? states.filter((t) => t.name !== sel && allows(draft, sel, t.name)) : []
  const others = selState ? states.filter((t) => t.name !== sel && !allows(draft, sel, t.name)) : []
  const wipOf = (key: string) => draft.columns?.[key]?.wip

  const onColKey = (e: KeyboardEvent, key: string) => {
    if (readOnly || !e.altKey || (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight')) return
    e.preventDefault()
    p.onShift(key, e.key === 'ArrowLeft' ? -1 : 1)
  }

  return (
    <Panel
      className={s.panel}
      title={p.title ?? 'Columns and moves'}
      icon={<Layout size={14} />}
      testid="wf-map"
      action={
        readOnly ? undefined : (
          <Button size="sm" icon={<Plus size={14} />} onClick={p.onAdd} data-testid="wf-add">
            Add a state
          </Button>
        )
      }
    >
      <div className={s['wf-map']}>
        <div
          ref={lane}
          className={cx(s['wf-lane'], !rails && s['no-rails'])}
          style={foot ? { marginBottom: foot } : undefined}
          role="group"
          aria-label="The board’s columns, in board order; select one to see and change its moves"
          data-testid="wf-lane"
        >
          {drawing && (
            <svg ref={svg} className={s['wf-svg']} width={drawing.w} height={drawing.h} aria-hidden="true" focusable="false" data-testid="wf-svg">
              {drawing.d.paths.map((x, i) => (
                <path key={`p${i}`} d={x.d} className={x.cls} />
              ))}
              {drawing.d.heads.map((x, i) => (
                <path key={`h${i}`} d={x.d} className={x.cls} />
              ))}
              {drawing.d.locks.map((x, i) => (
                <g key={`l${i}`}>
                  <circle cx={x.x} cy={x.y} r={8.5} className={cx('wf-lk', x.on && 'on')} />
                  <g transform={`translate(${x.x - 5.5} ${x.y - 6})`} className={cx('wf-lki', x.on && 'on')}>
                    <Lock size={11} />
                  </g>
                </g>
              ))}
              {drawing.d.texts.map((x, i) => (
                <text key={`t${i}`} x={x.x} y={x.y} textAnchor={x.anchor} className="wf-t" transform={x.rot ? `rotate(${x.rot} ${x.x} ${x.y})` : undefined}>
                  {x.text}
                </text>
              ))}
            </svg>
          )}
          {cols.map(({ state, added, gone }) => {
            const key = state.name
            const name = label(key)
            const n = counts?.[key]
            const wip = wipOf(key)
            const to = !!selState && key !== sel && allows(draft, sel, key)
            return (
              <button
                key={key}
                type="button"
                data-key={key}
                className={cx(s['wf-col'], to && s.to, added && s.new, gone && s.gone, p.bad?.has(key) && s.bad)}
                aria-pressed={key === sel}
                aria-label={gone ? `${name}, removed by ${p.whose ?? 'your changes'}` : columnWords(name, n, wip, !!state.awaits_human)}
                aria-keyshortcuts={readOnly ? undefined : 'Alt+ArrowLeft Alt+ArrowRight'}
                disabled={gone}
                onClick={() => p.onSelect(key)}
                onKeyDown={(e) => onColKey(e, key)}
              >
                <span className={s['wf-name']}>
                  <CategoryShape category={state.category} />
                  <span>{name}</span>
                </span>
                <span className={s['wf-key']}>{key}</span>
                <span className={s['wf-meta']}>
                  {n !== undefined && <span>{n ? plural(n, 'ticket') : 'no tickets'}</span>}
                  {wip ? <span className={cx(n !== undefined && n > wip && s.over)}>limit {wip}</span> : null}
                  {state.awaits_human && (
                    <span>
                      <Shield size={12} />
                      approval
                    </span>
                  )}
                </span>
                {added && (
                  <Badge className={s.badge} tone="accent" outline>
                    new
                  </Badge>
                )}
              </button>
            )
          })}
        </div>
      </div>
      <p className={s['wf-key-line']} aria-label="Key">
        <span>
          <svg className={s.k} viewBox="0 0 28 10" aria-hidden="true">
            <path d="M1 5H21" style={{ stroke: 'var(--border-strong)', strokeWidth: 1.6, fill: 'none' }} />
            <path d="M27 5l-7 4V1z" style={{ fill: 'var(--border-strong)' }} />
          </svg>
          a move
        </span>
        <span>
          <svg className={s.k} viewBox="0 0 28 10" aria-hidden="true">
            <path d="M1 5H21" style={{ stroke: 'var(--border-strong)', strokeWidth: 1.6, strokeDasharray: '5 4', fill: 'none' }} />
            <path d="M27 5l-7 4V1z" style={{ fill: 'var(--border-strong)' }} />
          </svg>
          <Lock size={12} />
          human only: a person makes it, in the web app
        </span>
        <span>
          <Shield size={12} />
          approval: tickets there wait for a person
        </span>
        {cols.some((c) => c.gone) && (
          <span>
            <svg className={s.k} viewBox="0 0 28 10" aria-hidden="true">
              <path d="M2 5H20" style={{ stroke: 'var(--text-faint)', strokeWidth: 2.4, strokeDasharray: '0 5', strokeLinecap: 'round', fill: 'none' }} />
            </svg>
            dotted: removed by {p.whose ?? 'your changes'}
          </span>
        )}
        <span>
          <svg className={s.k} viewBox="0 0 28 10" aria-hidden="true">
            <path d="M1 5H21" style={{ stroke: 'var(--text)', strokeWidth: 2, fill: 'none' }} />
            <path d="M27 5l-7 4V1z" style={{ fill: 'var(--text)' }} />
          </svg>
          heavier line: added by {p.whose ?? 'your changes'}
        </span>
        {rails && <span>Under the columns, one line is a rule several moves share, named at its target: how many moves, into which state</span>}
      </p>
      {selState && (
        <div className={s['wf-sel']} role="group" aria-label={`${label(sel)}, selected`} data-testid="wf-sel">
          <span className={s['wf-sel-name']}>{label(sel)}</span>
          <span className={s['wf-sel-lbl']}>{targets.length ? 'moves to' : 'moves nowhere yet'}</span>
          {targets.map((t) => {
            const ho = humanOnly(draft, sel, t.name)
            return (
              <span key={t.name} className={s.mchip}>
                <button type="button" aria-haspopup="dialog" aria-label={`Rules for ${label(sel)} → ${label(t.name)}${ho ? ', human only' : ''}`} onClick={() => p.onRules(sel, t.name)}>
                  {label(t.name)}
                  {ho && (
                    <span className={s.ho}>
                      <Lock size={12} />
                      human only
                    </span>
                  )}
                </button>
                {!readOnly && (
                  <button className={s.x} type="button" aria-label={`Stop allowing ${label(sel)} → ${label(t.name)}`} onClick={() => p.onStop(sel, t.name)}>
                    <Close size={14} />
                  </button>
                )}
              </span>
            )
          })}
          {!readOnly && others.length > 0 && (
            <Popover label="Allow a move…" variant="ghost" size="sm" icon={<Plus size={14} />} align="start" testid="wf-allow">
              {(close) =>
                others.map((t) => (
                  <PopoverItem
                    key={t.name}
                    onClick={() => {
                      close()
                      p.onAllow(sel, t.name)
                    }}
                  >
                    {label(t.name)}
                  </PopoverItem>
                ))
              }
            </Popover>
          )}
          {p.onEdit ? (
            <span className={s.end}>
              <Button size="sm" onClick={() => p.onEdit?.(sel)} data-testid="wf-edit">
                {readOnly ? `About ${label(sel)}` : `Edit ${label(sel)}`}
              </Button>
            </span>
          ) : !readOnly && (
            <span className={s.end}>
              <Button size="sm" aria-keyshortcuts="Alt+ArrowLeft" disabled={index <= 0} onClick={() => p.onShift(sel, -1)}>
                Move left
              </Button>
              <Button size="sm" aria-keyshortcuts="Alt+ArrowRight" disabled={index >= states.length - 1} onClick={() => p.onShift(sel, 1)}>
                Move right
              </Button>
              <Button size="sm" aria-haspopup="dialog" onClick={() => p.onRemove(sel)} data-testid="wf-remove">
                Remove…
              </Button>
            </span>
          )}
        </div>
      )}
      {selState && (
        <p className="sr-only" aria-live="polite">
          {`${label(sel)} selected, ${index + 1} of ${states.length}. ${columnWords('', counts?.[sel], wipOf(sel), false).replace(/^, /, '')}. `}
          {targets.length ? `Moves to ${listWords(targets.map((t) => label(t.name) + (humanOnly(draft, sel, t.name) ? ', human only' : '')))}.` : 'Moves nowhere yet.'}
        </p>
      )}
    </Panel>
  )
}
