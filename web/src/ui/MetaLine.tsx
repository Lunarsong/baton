import { Children, isValidElement, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './MetaLine.module.css'

/**
 * A line of short facts, "PA · process · asked by impl-1, 1 min ago"
 * (round 3, R3-40). Each fact keeps its line, so a wrap falls only between
 * facts, never inside a handle or between a number and its unit; and no
 * line starts or ends with its dot: the dot leads each fact after the
 * first, and the one that would start a wrapped line is cut off at the
 * line's edge, as the kit table's meta cells keep theirs (R2-14). The dots
 * are words too, so a screen reader and a copy hear "PA · process".
 * A fact given as an element with data-only="phone" shows on a phone only
 * (Decide's urgency, which a desktop row shows as its badge).
 */
export function MetaLine({ children, className, testid }: { children: ReactNode; className?: string; testid?: string }) {
  const facts = Children.toArray(children).filter((c) => c !== '')
  return (
    <span className={cx(s.line, className)} data-testid={testid}>
      <span className={s.facts}>
        {facts.map((f, i) => (
          <span key={i} className={cx(s.fact, isValidElement(f) && (f.props as Record<string, unknown>)['data-only'] === 'phone' && s.phoneOnly)}>
            {i > 0 && <span className={s.dot}> · </span>}
            {f}
          </span>
        ))}
      </span>
    </span>
  )
}

/** A line already joined with " · " (a server's or a helper's), as MetaLine's facts. */
export function metaFacts(line: string): string[] {
  return line.split(' · ').filter(Boolean)
}
