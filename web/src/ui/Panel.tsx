import type { ReactNode, Ref } from 'react'
import { cx } from '../lib/cx'
import { Count } from './Count'
import s from './Panel.module.css'

export interface PanelProps {
  /** The panel's name in its head ("Decisions"); without one the panel has no head. */
  title?: ReactNode
  /** A quiet icon before the title. */
  icon?: ReactNode
  /** A count after the title: the kit's quiet Count, or its accent tint when it marks what waits on the viewer. */
  count?: number
  countOn?: boolean
  countTitle?: string
  countTestid?: string
  /** One quiet action at the head's right ("+ Ask"). */
  action?: ReactNode
  /** A muted note at the head's right, in place of an action ("Oldest first"). */
  note?: ReactNode
  /** The heading level of the title: 2 by default. */
  level?: 2 | 3
  /** The region's name when the panel has no title. */
  label?: string
  id?: string
  testid?: string
  className?: string
  /** data-* attributes on the panel. */
  data?: Record<string, string | undefined>
  /** The panel's element, for a block that places focus in it. */
  ref?: Ref<HTMLElement>
  children?: ReactNode
}

/**
 * The blend's panel (.panel, .panel-head): a surface on the hairline at the
 * panel radius and --elev-1, with an optional head of 48 pixels (a quiet
 * icon, the title in the panel head's role, 15 / 22 at 800, a count, and
 * one quiet action at its right) over a hairline. The ticket's summary,
 * decisions, at a glance and details are panels, as the blend's ticket
 * draws them; their rows bring their own padding.
 */
export function Panel({ title, icon, count, countOn, countTitle, countTestid, action, note, level = 2, label, id, testid, className, data, ref, children }: PanelProps) {
  const H = level === 3 ? 'h3' : 'h2'
  const headId = id ? `${id}-title` : undefined
  const dataAttrs = Object.fromEntries(Object.entries(data ?? {}).map(([k, v]) => [`data-${k}`, v]))
  return (
    <section ref={ref} className={cx(s.panel, className)} aria-label={title ? undefined : label} aria-labelledby={title && headId ? headId : undefined} id={id} data-testid={testid} {...dataAttrs}>
      {title && (
        <div className={s.head}>
          {icon && (
            <span className={s.icon} aria-hidden="true">
              {icon}
            </span>
          )}
          <H className={s.title} id={headId} aria-label={typeof title === 'string' && count !== undefined && count > 0 ? `${title}, ${count}` : undefined}>
            {/* "Decisions, 2" to a screen reader: a title in words is named
                with its count after a comma; a hidden comma beside the
                words would be a box of its own, heard after a space. */}
            {title}
            {typeof title !== 'string' && count !== undefined && count > 0 && <span className="sr-only">, </span>}
            {count !== undefined && count > 0 && (
              <span title={countTitle} className={s.countBox}>
                <Count n={count} tone={countOn ? 'waiting' : 'quiet'} testid={countTestid} />
              </span>
            )}
          </H>
          {action && <span className={s.action}>{action}</span>}
          {note && !action && <span className={s.note}>{note}</span>}
        </div>
      )}
      {children}
    </section>
  )
}
