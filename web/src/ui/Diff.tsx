// Diff: two versions side by side (templates.md, The kit's two parts, to
// 2d's plan's spec; built here first, and the follow-up's proposal card
// adopts it). Mono lines, each marked + or − in words for a screen reader
// ("added", "removed") as well as by tone; a changed line shows as its old
// line then its new one; unchanged parts fold to "3 unchanged fields". Two
// columns on a desktop (before and after), one on a phone, each change's
// old line over its new one. A long diff ends with "And n more changes"
// and Show all.
//
// Props:
//
//   changes    DiffChange[]        rows in order, unchanged ones included (lib/diff)
//   label      string              the table's or list's name
//   unit       [string, string]    what a folded row counts: ['line', 'lines'] by default
//   limit      number              changes shown before Show all (default 20)
//   layout     'auto' | 'two' | 'one'  auto (default): two columns, one on a phone
//   paths      boolean             a first column naming each row's path
//   beforeLabel, afterLabel string  the columns' heads ("Before", "After")
//   empty      string              what an empty diff says ("No changes")
//   testId     string              data-testid on the table or list
import { useState } from 'react'
import { cx } from '../lib/cx'
import { isChange, type DiffChange } from '../lib/diff'
import { usePhone } from '../lib/hooks'
import { Button } from './Button'
import s from './Diff.module.css'

export type { DiffChange }

export interface DiffProps {
  changes: readonly DiffChange[]
  label: string
  unit?: [string, string]
  limit?: number
  layout?: 'auto' | 'two' | 'one'
  paths?: boolean
  beforeLabel?: string
  afterLabel?: string
  empty?: string
  testId?: string
  className?: string
}

type Row = { fold: number } | { change: DiffChange }

/** Rows with each run of unchanged ones folded, cut after limit changes. */
export function diffRows(changes: readonly DiffChange[], limit: number): { rows: Row[]; more: number } {
  const rows: Row[] = []
  let same = 0
  let shown = 0
  let more = 0
  for (const c of changes) {
    if (!isChange(c)) {
      same++
      continue
    }
    if (shown >= limit) {
      more++
      continue
    }
    if (same) rows.push({ fold: same })
    same = 0
    rows.push({ change: c })
    shown++
  }
  if (same && more === 0) rows.push({ fold: same })
  return { rows, more }
}

function Sign({ plus }: { plus: boolean }) {
  return (
    <>
      <span className={s.sign} aria-hidden="true">
        {plus ? '+' : '−'}
      </span>
      <span className="sr-only">{plus ? 'added: ' : 'removed: '}</span>
    </>
  )
}

export function Diff({ changes, label, unit = ['line', 'lines'], limit = 20, layout = 'auto', paths, beforeLabel = 'Before', afterLabel = 'After', empty = 'No changes', testId, className }: DiffProps) {
  const phone = usePhone()
  const [all, setAll] = useState(false)
  const { rows, more } = diffRows(changes, all ? Number.POSITIVE_INFINITY : limit)
  const one = layout === 'one' || (layout === 'auto' && phone)
  const foldText = (n: number) => `${n} unchanged ${n === 1 ? unit[0] : unit[1]}`
  if (!changes.some(isChange)) return <p className={cx(s.empty, className)} data-testid={testId}>{empty}</p>
  const foot =
    more > 0 ? (
      <div className={s.foot}>
        <span>
          And {more} more {more === 1 ? 'change' : 'changes'}
        </span>
        <Button variant="ghost" size="sm" onClick={() => setAll(true)}>
          Show all
        </Button>
      </div>
    ) : null
  if (one) {
    return (
      <div className={className}>
        <ul className={s.one} aria-label={label} data-testid={testId} data-layout="one-column">
          {rows.map((r, i) =>
            'fold' in r ? (
              <li key={i} className={s.foldLine}>
                {foldText(r.fold)}
              </li>
            ) : (
              <li key={i}>
                {paths && r.change.path && <span className={s.pathLine}>{r.change.path}</span>}
                {r.change.before !== undefined && (
                  <code className={cx(s.line, s.minus)} data-sign="-">
                    <Sign plus={false} />
                    {r.change.before}
                  </code>
                )}
                {r.change.after !== undefined && (
                  <code className={cx(s.line, s.plus)} data-sign="+">
                    <Sign plus />
                    {r.change.after}
                  </code>
                )}
              </li>
            ),
          )}
        </ul>
        {foot}
      </div>
    )
  }
  const cols = paths ? 3 : 2
  return (
    <div className={className}>
      <table className={s.diff} aria-label={label} data-testid={testId} data-layout="two-columns">
        <thead>
          <tr>
            {paths && (
              <th scope="col" className={s.path}>
                Path
              </th>
            )}
            <th scope="col">− {beforeLabel}</th>
            <th scope="col">+ {afterLabel}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) =>
            'fold' in r ? (
              <tr key={i} className={s.fold}>
                <td colSpan={cols}>{foldText(r.fold)}</td>
              </tr>
            ) : (
              <tr key={i}>
                {paths && (
                  <td>
                    <code>{r.change.path}</code>
                  </td>
                )}
                <td className={r.change.before !== undefined ? s.minus : undefined} data-sign={r.change.before !== undefined ? '-' : undefined}>
                  {r.change.before !== undefined ? (
                    <code>
                      <Sign plus={false} />
                      {r.change.before}
                    </code>
                  ) : (
                    <span className={s.none}>(none)</span>
                  )}
                </td>
                <td className={r.change.after !== undefined ? s.plus : undefined} data-sign={r.change.after !== undefined ? '+' : undefined}>
                  {r.change.after !== undefined ? (
                    <code>
                      <Sign plus />
                      {r.change.after}
                    </code>
                  ) : (
                    <span className={s.none}>(removed)</span>
                  )}
                </td>
              </tr>
            ),
          )}
        </tbody>
      </table>
      {foot}
    </div>
  )
}
