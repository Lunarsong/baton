import type { ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './EmptyState.module.css'

/**
 * Nothing to show, and what to do about it. Its title is a sentence that
 * ends with a full stop ("Nothing to decide.", "No tokens yet."), on every
 * page (round 1, R1-57); the text under it says what comes next.
 */
export function EmptyState({ title, children, action, className, testid }: { title: ReactNode; children?: ReactNode; action?: ReactNode; className?: string; testid?: string }) {
  return (
    <div className={cx(s.empty, className)} data-testid={testid}>
      <p className={s.title}>{title}</p>
      {children && <div className={s.text}>{children}</div>}
      {action && <div className={s.action}>{action}</div>}
    </div>
  )
}
