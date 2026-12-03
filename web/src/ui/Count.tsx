import type { HTMLAttributes } from 'react'
import { cx } from '../lib/cx'
import s from './Count.module.css'

/**
 * What a count counts, which sets its tone (the blend's .count): quiet, a
 * plain number; waiting, things waiting on the viewer, tinted in the
 * accent; warning and danger, a full column or one over its limit, whose
 * words say so too; filled, the app bar's Decide count, the screen's one
 * filled count (R92). A count inside a page is tinted, never filled.
 */
export type CountTone = 'quiet' | 'waiting' | 'warning' | 'danger' | 'filled'

export interface CountProps extends Omit<HTMLAttributes<HTMLSpanElement>, 'children'> {
  n: number | string
  tone?: CountTone
  testid?: string
}

/** A count in a pill, beside a title, a tab or a nav item. "–" stands for a count not known yet. */
export function Count({ n, tone = 'quiet', testid, className, ...rest }: CountProps) {
  return (
    <span {...rest} className={cx(s.count, tone !== 'quiet' && s[tone], className)} data-tone={tone} data-testid={testid}>
      {n}
    </span>
  )
}
