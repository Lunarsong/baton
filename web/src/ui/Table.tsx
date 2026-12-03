import { Children, Fragment, isValidElement, type ReactNode } from 'react'
import { ProblemNotice } from '../components/ProblemNotice'
import { cx } from '../lib/cx'
import { Button, ButtonLink } from './Button'
import { ErrorState } from './ErrorState'
import s from './Table.module.css'

export interface Column<T> {
  key: string
  header: ReactNode
  /** The cell's label when a phone shows rows as stacked cards. */
  label?: string
  render: (row: T) => ReactNode
  className?: string
  /**
   * How a phone lists the cell (audit F15): primary, the item's title;
   * meta, one short chip on a shared line ("agent · implementer"); actions,
   * a trailing row of buttons. Without one, the cell keeps its label.
   * An actions column sits at the right on every row, as narrow as its
   * buttons, its danger action last (round 1, R1-21).
   */
  role?: 'primary' | 'meta' | 'actions'
  /** A meta cell that is a control, not a fact (Team's "Show connections"): no dot points at it on a phone. */
  control?: boolean
}

export interface TableProps<T> {
  columns: Column<T>[]
  rows: T[]
  rowKey: (row: T) => string
  caption?: ReactNode
  /** The caption names the table for screen readers only, where the page's tabs already say what it lists. */
  captionHidden?: boolean
  empty?: ReactNode
  rowClass?: (row: T) => string | undefined
  /**
   * What a row opens to, when it is open (an agent's connections on Team):
   * a full-width row right under it, joined to it on a phone.
   */
  detail?: (row: T) => ReactNode
  /** data-testid on each row, and its key in data-row. */
  rowTestId?: string
  /** A row's id, for a link to it (Team's rows from the Agents strip, R102). */
  rowId?: (row: T) => string
  /**
   * A press anywhere on a row that is not one of its controls (Team's rows,
   * which open to their detail, as the blend's do). It is the mouse's way only:
   * the row's own control (a disclosure button) is the keyboard's.
   */
  onRowClick?: (row: T) => void
  /**
   * The list could not be read: with no rows it stands in for the table
   * (ui/ErrorState, never the empty state, which would say nothing exists);
   * with rows from an earlier read it says they may be out of date.
   */
  error?: unknown
  /** What the list is, as a person names it ("Your tokens"), for the error. */
  what?: string
  /** Reads the list again: Try again. */
  onRetry?: () => unknown
}

/**
 * Whether a cell's content is only quiet actions (ghost or link buttons,
 * plain links, words): on a phone they sit at the card's top right rather
 * than a ruled row (round 2, R2-84). Read from the elements' variant props.
 */
export function quietActions(node: ReactNode): boolean {
  let quiet = true
  const walk = (n: ReactNode) => {
    Children.forEach(n, (c) => {
      if (!isValidElement(c)) return
      const props = c.props as { variant?: string; children?: ReactNode }
      // A kit button with no variant is a secondary.
      const variant = props.variant ?? (c.type === Button || c.type === ButtonLink ? 'secondary' : undefined)
      if (variant !== undefined && variant !== 'ghost' && variant !== 'link') quiet = false
      walk(props.children)
    })
  }
  walk(node)
  return quiet
}

/** The kit buttons in a cell, each with its look: quiet (ghost or link) or not, and a danger tone. */
function actionItems(node: ReactNode): { quiet: boolean; danger: boolean }[] {
  const items: { quiet: boolean; danger: boolean }[] = []
  const walk = (n: ReactNode) => {
    Children.forEach(n, (c) => {
      if (!isValidElement(c)) return
      const props = c.props as { variant?: string; children?: ReactNode; 'data-tone'?: string }
      const variant = props.variant ?? (c.type === Button || c.type === ButtonLink ? 'secondary' : undefined)
      if (variant === undefined) return walk(props.children)
      items.push({ quiet: variant === 'ghost' || variant === 'link', danger: props['data-tone'] === 'danger' })
    })
  }
  walk(node)
  return items
}

/**
 * Where a phone card puts a row's actions (round 2, R2-84; round 3, R3-06):
 * one quiet action (a ghost Disable, a link) at the card's top right,
 * "quiet"; a quiet danger beside others (Edit, then Remove; Make operator
 * and Password reset link, then Disable) at the top right, the others in
 * one trailing row, "split"; otherwise one trailing row.
 */
export function actionsLayout(node: ReactNode): 'quiet' | 'split' | undefined {
  const items = actionItems(node)
  if (quietActions(node) && items.length <= 1) return 'quiet'
  if (items.length > 1 && items.filter((i) => i.quiet && i.danger).length === 1) return 'split'
  return undefined
}

/**
 * The kit's head style for a table drawn by hand (round 2, R2-55): one
 * table look on every page, without the kit table's frame.
 */
export const plainTable = s.plain

/**
 * A table that becomes a list below 700 pixels (plan section 6; audit F15):
 * each row a card led by its primary cell, its meta cells on one line, its
 * actions at the end, and any other cell under its label.
 */
/** Whether a press on a row landed on one of its controls, or ends a text selection. */
function onControl(e: MouseEvent): boolean {
  const t = e.target as Element | null
  if (t?.closest('a, button, input, select, textarea, label, summary, [role="button"], [role="radio"], [role="checkbox"]')) return true
  return !!window.getSelection()?.toString()
}

export function Table<T>({ columns, rows, rowKey, caption, captionHidden, empty, rowClass, detail, rowTestId, rowId, onRowClick, error, what = 'The list', onRetry }: TableProps<T>) {
  if (error && rows.length === 0) return <ErrorState error={error} what={what} onRetry={onRetry} inline />
  if (rows.length === 0 && empty) return <>{empty}</>
  return (
    <>
      {error ? <ProblemNotice error={error} title={`${what} could not be read again; it shows what was read before.`} /> : null}
      {/* A table wider than its frame scrolls inside it, with a soft
          shadow at the edge that has more (round 3, R3-01; R1-51). */}
      <div className={s.wrap}>
      <table className={s.table}>
        {caption && <caption className={cx(s.caption, captionHidden && 'sr-only')}>{caption}</caption>}
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c.key} scope="col" className={c.className} data-role={c.role}>
                {/* A column with no visible header (actions) still names
                    itself to screen readers. */}
                {c.header === '' && c.label ? <span className="sr-only">{c.label}</span> : c.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const more = detail?.(r)
            const cells = columns.map((c) => c.render(r))
            const act = columns.findIndex((c) => c.role === 'actions')
            const has = act >= 0 && cells[act] !== null && cells[act] !== undefined && cells[act] !== false
            const layout = has ? actionsLayout(cells[act]) : undefined
            return (
              <Fragment key={rowKey(r)}>
                <tr
                  id={rowId?.(r)}
                  className={cx(rowClass?.(r), more ? s.opened : undefined)}
                  data-testid={rowTestId}
                  data-row={rowTestId ? rowKey(r) : undefined}
                  data-quiet-actions={layout === 'quiet' ? '' : undefined}
                  data-split-actions={layout === 'split' ? '' : undefined}
                  data-clickable={onRowClick ? '' : undefined}
                  onClick={onRowClick ? (e) => !onControl(e.nativeEvent) && onRowClick(r) : undefined}
                >
                  {columns.map((c, i) => (
                    <td key={c.key} className={c.className} data-label={c.label ?? (typeof c.header === 'string' ? c.header : '')} data-role={c.role} data-control={c.control ? '' : undefined}>
                      {cells[i]}
                    </td>
                  ))}
                </tr>
                {more ? (
                  <tr className={s.detail} data-detail-of={rowKey(r)}>
                    {/* The detail fits the frame and never widens the table
                        (round 3, R3-01). */}
                    <td colSpan={columns.length}>
                      <div className={s.detailFit}>{more}</div>
                    </td>
                  </tr>
                ) : null}
              </Fragment>
            )
          })}
        </tbody>
      </table>
      </div>
    </>
  )
}
