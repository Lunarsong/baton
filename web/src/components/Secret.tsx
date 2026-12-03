import { useState, type ReactNode } from 'react'
import { Check, Copy } from '../icons'
import { cx } from '../lib/cx'
import { Button } from '../ui/Button'
import s from './Secret.module.css'

/**
 * A secret or command shown once (an enrolment code, a personal token, an
 * invitation link), with a copy button. The server never shows it again.
 */
export function Secret({
  label,
  value,
  testId,
  oneLine,
  lines,
  onCopied,
}: {
  label: string
  value: string
  testId?: string
  /** A command: kept on one line, scrolling sideways, so it is never broken at a hyphen. */
  oneLine?: boolean
  /** A message of several lines: its line breaks are kept. */
  lines?: boolean
  onCopied?: () => void
}) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      onCopied?.()
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // Clipboard access can be refused; the value stays selectable.
    }
  }
  return (
    <div className={s.secret}>
      <div className={s.label}>{label}</div>
      {/* A one-line value and Copy share one row at the control's height (round 2, R2-85). */}
      <div className={cx(s.row, oneLine && s.rowOne)}>
        <code className={cx(s.value, oneLine && s.oneLine, lines && s.lines)} data-testid={testId} tabIndex={oneLine ? 0 : undefined}>
          {value}
        </code>
        <Button size={oneLine ? 'md' : 'sm'} icon={copied ? <Check /> : <Copy />} onClick={copy} aria-label={`Copy ${label.toLowerCase()}`}>
          {copied ? 'Copied' : 'Copy'}
        </Button>
      </div>
    </div>
  )
}

/** The note that goes with every secret shown once. */
export function ShownOnce({ children }: { children?: ReactNode }) {
  return <p className={s.once}>{children ?? 'Shown once: copy it now. Baton keeps only its hash.'}</p>
}
