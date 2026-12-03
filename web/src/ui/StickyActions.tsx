import type { ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './StickyActions.module.css'

/**
 * A long form's Cancel and submit row (round 3, R3-11): on a phone it stays
 * at the bottom of the screen while the form scrolls under it, on the Send
 * bar's surface and clear of the home indicator, so the person need not
 * scroll past every optional field to submit; a focused field scrolls
 * clear of it. On a desktop it is the form's own row, where it was.
 */
export function StickyActions({ className, children, testid }: { className?: string; children: ReactNode; testid?: string }) {
  return (
    <div className={cx(className, s.sticky)} data-sticky-actions="" data-testid={testid}>
      {children}
    </div>
  )
}
