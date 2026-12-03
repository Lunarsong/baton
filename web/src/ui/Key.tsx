import type { ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './Key.module.css'

/**
 * A ticket's or a decision's key ("PA-7", "PA-D1") in a line of the
 * interface (round 2, R2-48): the blend's key role, JetBrains Mono at 12
 * and 500, muted, the same on every page, whatever the line around it.
 * Inside a link it takes the link's colour on hover. Crumbs and running
 * text keep the sans face. ShortId is the same idea for an opaque id.
 */
export function Key({ children, className }: { children: ReactNode; className?: string }) {
  return <span className={cx(s.key, className)}>{children}</span>
}
