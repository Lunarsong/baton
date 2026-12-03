// A list of names the Config page's cards edit (R391): labels, types and
// priorities. Each row carries the kit's Reorder and Remove; a removed row
// stays struck through with Undo until the card saves, an added row says
// "new", and a name listed twice says so on its own row, as does a problem
// the server names by the row's place (labels[4]). The rows' state is pure
// (rowsOf, addRow, removeRow, undoRow, moveRow, namesOf) and tested apart.
import { useState } from 'react'
import { cx } from '../lib/cx'
import { Button } from '../ui/Button'
import { Reorder, reorderKey, useAnnouncer } from '../ui/Reorder'
import s from './NameList.module.css'

export interface NameRow {
  id: number
  name: string
  added?: boolean
  removed?: boolean
}

/** The rows of a list as read. */
export function rowsOf(names: readonly string[]): NameRow[] {
  return names.map((name, id) => ({ id, name }))
}

/** The names the rows send: every row not removed, in order. */
export function namesOf(rows: readonly NameRow[]): string[] {
  return rows.filter((r) => !r.removed).map((r) => r.name)
}

/** The rows with a name added at the end; a blank name adds nothing. */
export function addRow(rows: readonly NameRow[], name: string): NameRow[] {
  const n = name.trim()
  if (!n) return [...rows]
  return [...rows, { id: Math.max(-1, ...rows.map((r) => r.id)) + 1, name: n, added: true }]
}

/** Removes a row: an added one goes, one read stays struck through until saved. */
export function removeRow(rows: readonly NameRow[], id: number): NameRow[] {
  return rows.flatMap((r) => (r.id !== id ? [r] : r.added ? [] : [{ ...r, removed: true }]))
}

/** Brings a removed row back. */
export function undoRow(rows: readonly NameRow[], id: number): NameRow[] {
  return rows.map((r) => (r.id === id ? { ...r, removed: false } : r))
}

/** Moves the row at one place to another. */
export function moveRow(rows: readonly NameRow[], from: number, to: number): NameRow[] {
  if (to < 0 || to >= rows.length || from === to) return [...rows]
  const out = [...rows]
  const [r] = out.splice(from, 1)
  out.splice(to, 0, r)
  return out
}

/** The rows that repeat a name an earlier kept row holds, by id. */
export function duplicateIds(rows: readonly NameRow[]): Set<number> {
  const seen = new Set<string>()
  const dup = new Set<number>()
  for (const r of rows) {
    if (r.removed) continue
    if (seen.has(r.name)) dup.add(r.id)
    seen.add(r.name)
  }
  return dup
}

/** The row a server's index names: the index-th row not removed. */
export function rowAt(rows: readonly NameRow[], index: number): NameRow | undefined {
  return rows.filter((r) => !r.removed)[index]
}

/** The changes a list holds against the names read: each added and removed name, and one for a new order. */
export function listChanges(before: readonly string[], after: readonly string[]): number {
  const left = [...after]
  let removed = 0
  for (const b of before) {
    const i = left.indexOf(b)
    if (i < 0) removed++
    else left.splice(i, 1)
  }
  const kept = after.filter((a) => before.includes(a))
  const order = before.filter((b) => after.includes(b)).join('\n') !== [...new Set(kept)].join('\n') ? 1 : 0
  return removed + left.length + order
}

export interface NameListProps {
  /** What one name is, in words: "label". */
  what: string
  rows: readonly NameRow[]
  onRows: (rows: NameRow[]) => void
  /** The server's problems by the row's place among the names sent. */
  problems?: ReadonlyMap<number, readonly string[]>
  /** The add field's placeholder and the add button's words. */
  placeholder: string
  addText: string
  disabled?: boolean
  /** False for names whose order means nothing, such as roles: no Reorder. */
  ordered?: boolean
  testid: string
}

export function NameList(p: NameListProps) {
  const [typed, setTyped] = useState('')
  const [announce, live] = useAnnouncer()
  const dup = duplicateIds(p.rows)
  const kept = p.rows.filter((r) => !r.removed)
  const add = () => {
    if (!typed.trim()) return
    p.onRows(addRow(p.rows, typed))
    setTyped('')
  }
  const move = (from: number) => (to: number) => p.onRows(moveRow(p.rows, from, to))
  return (
    <div className={s.wrap}>
      <ul className={s.list} data-testid={p.testid}>
        {p.rows.map((r, i) => {
          const place = r.removed ? -1 : kept.indexOf(r)
          const err = dup.has(r.id) ? [`The ${p.what} “${r.name}” is listed twice. Remove one.`] : place >= 0 ? (p.problems?.get(place) ?? []) : []
          const errId = `${p.testid}-err-${r.id}`
          return (
            <li key={r.id} className={s.slot} data-testid={`${p.testid}-row`} data-name={r.name} data-bad={err.length ? 'true' : undefined}>
              <div
                className={cx(s.item, r.added && s.changed, r.removed && s.gone, err.length > 0 && s.bad)}
                aria-describedby={err.length ? errId : undefined}
                onKeyDown={(e) => {
                  if (!r.removed && !p.disabled && p.ordered !== false) reorderKey(e, i, p.rows.length, r.name, move(i), announce)
                }}
              >
                <span className={s.n}>
                  {r.name}
                  {r.added && <span className={s.t}>new</span>}
                  {r.removed && <span className={s.t}>removed when you save</span>}
                </span>
                <span className={s.acts}>
                  {r.removed ? (
                    <Button variant="ghost" size="sm" disabled={p.disabled} aria-label={`Undo removing ${r.name}`} onClick={() => p.onRows(undoRow(p.rows, r.id))}>
                      Undo
                    </Button>
                  ) : (
                    <>
                      {!p.disabled && p.ordered !== false && <Reorder index={i} count={p.rows.length} name={r.name} onMove={move(i)} announce={announce} />}
                      <Button variant="ghost" size="sm" disabled={p.disabled} aria-label={`Remove ${r.name}`} onClick={() => p.onRows(removeRow(p.rows, r.id))}>
                        Remove
                      </Button>
                    </>
                  )}
                </span>
              </div>
              {err.length > 0 && (
                <p className={s.err} id={errId}>
                  {err.join(' ')}
                </p>
              )}
            </li>
          )
        })}
      </ul>
      <div className={s.add}>
        <input
          className={s.input}
          value={typed}
          placeholder={p.placeholder}
          aria-label={p.placeholder}
          disabled={p.disabled}
          onChange={(e) => setTyped(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
          data-testid={`${p.testid}-new`}
        />
        <Button onClick={add} disabled={p.disabled || !typed.trim()} data-testid={`${p.testid}-add`}>
          {p.addText}
        </Button>
      </div>
      {live}
    </div>
  )
}
