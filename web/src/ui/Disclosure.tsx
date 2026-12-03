import type { DetailsHTMLAttributes, ReactNode } from 'react'
import { Chevron } from '../icons'
import { cx } from '../lib/cx'
import s from './Disclosure.module.css'

export interface DisclosureProps extends Omit<DetailsHTMLAttributes<HTMLDetailsElement>, 'onToggle' | 'children'> {
  /** What opens, in words: the summary's text after the chevron. */
  summary: ReactNode
  children: ReactNode
  /** No border of its own: inside a card or a dialog that already has one. */
  plain?: boolean
  /** No outer margin: inside a stack that spaces its own items. */
  flush?: boolean
  /** A small summary in the muted 12-pixel words: a notice's Details. */
  compact?: boolean
  testid?: string
  onToggle?: (open: boolean) => void
}

/** The chevron a disclosure turns, for a show-more button that is not a <details> (audit C06). */
export function DisclosureChevron({ open, size = 14 }: { open: boolean; size?: number }) {
  return <Chevron size={size} className={cx(s.chevron, open && s.chevronOpen)} />
}

/**
 * Something that opens (audit F13): a native <details> whose summary has a
 * chevron that turns down when open, a hover background, and a 44-pixel
 * height on a phone, so it never reads as an empty field or a label. Other
 * attributes (data-*, aria-*) go on the <details>.
 */
export function Disclosure({ summary, children, plain, flush, compact, className, testid, onToggle, ...rest }: DisclosureProps) {
  return (
    <details
      {...rest}
      className={cx(s.disclosure, plain && s.plain, flush && s.flush, compact && s.compact, className)}
      data-testid={testid}
      onToggle={onToggle ? (e) => onToggle((e.currentTarget as HTMLDetailsElement).open) : undefined}
    >
      <summary className={s.summary}>
        <Chevron size={compact ? 12 : 14} className={s.chevron} />
        <span className={s.text}>{summary}</span>
      </summary>
      <div className={s.content}>{children}</div>
    </details>
  )
}
