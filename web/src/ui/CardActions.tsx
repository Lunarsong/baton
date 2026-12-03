import type { ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './CardActions.module.css'

/**
 * A card's actions, by the kit table's rule for a row's (round 3, R3-06;
 * R1-21): at the card's end, right-aligned, secondaries first and the
 * quiet danger last (a ghost Revoke, muted until pointed at), one row
 * where they fit. A connection's, a grant's and a request's cards share it.
 */
export function CardActions({ children, className, testid }: { children: ReactNode; className?: string; testid?: string }) {
  return (
    <div className={cx(s.actions, className)} data-testid={testid}>
      {children}
    </div>
  )
}
