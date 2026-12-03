import type { ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './Badge.module.css'

export type Tone = 'neutral' | 'accent' | 'success' | 'warning' | 'danger'

/**
 * A short label. Its tone is never the only signal: the text says it too.
 * An outline badge is a name rather than a state, such as a ticket's label.
 */
export function Badge({ tone = 'neutral', outline, children, title, label, className, testid }: { tone?: Tone; outline?: boolean; children: ReactNode; title?: string; label?: string; className?: string; testid?: string }) {
  return (
    <span className={cx(s.badge, s[tone], outline && s.outline, className)} title={title} role={label ? 'img' : undefined} aria-label={label} data-testid={testid}>
      {children}
    </span>
  )
}

/**
 * One tone per state word, whichever page draws it (round 3, R3-38;
 * colour kept for meaning, R110 as R122 keeps it): a state that waits
 * ("open", "pending", "delegated") is the neutral outline in every meta
 * row and stream head; a settled one is the success
 * tint; one that ran out without being acted on is a warning. The accent
 * is kept for the marks that say something waits on the viewer ("handed to
 * you", "for you to confirm", "to ratify"), which are not states.
 */
export function stateLook(state: string): { tone: Tone; outline?: boolean } {
  switch (state) {
    case 'open':
    case 'pending':
    case 'delegated':
      return { tone: 'neutral', outline: true }
    case 'answered':
    case 'resolved':
    case 'approved':
    case 'defaulted':
      return { tone: 'success' }
    case 'pickup_expired':
      return { tone: 'warning' }
    default:
      return { tone: 'neutral' }
  }
}
