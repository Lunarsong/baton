import type { HTMLAttributes, ReactNode } from 'react'
import { Check, Info, Warning } from '../icons'
import { cx } from '../lib/cx'
import { Spinner } from './Spinner'
import s from './Alert.module.css'

export type AlertTone = 'info' | 'success' | 'warning' | 'danger' | 'neutral'

export interface AlertProps extends Omit<HTMLAttributes<HTMLDivElement>, 'title' | 'role'> {
  tone?: AlertTone
  /** A bold first line. */
  title?: ReactNode
  children?: ReactNode
  /**
   * alert for a failure, status for news (the default by tone: danger is
   * an alert, the rest a status); none for a notice that is part of the
   * page from the start.
   */
  role?: 'alert' | 'status' | 'none'
  className?: string
  testid?: string
  /** Extra controls after the text, such as Try again. */
  action?: ReactNode
  /** Something still under way, such as waiting for a device: a spinner in place of the icon. */
  busy?: boolean
}

/**
 * A notice in the kit (audit F11, critique C-11): a 16-pixel icon on the
 * first line, an optional bold title, the text, a tinted 1-pixel border.
 * Its tone is never the only signal: the icon and the words say it too.
 * Words a person or a device wrote are quoted with a left bar elsewhere,
 * never in an Alert.
 */
export function Alert({ tone = 'info', title, children, role, className, testid, action, busy, ...rest }: AlertProps) {
  const Icon = tone === 'success' ? Check : tone === 'danger' || tone === 'warning' ? Warning : Info
  const r = role ?? (tone === 'danger' ? 'alert' : 'status')
  return (
    <div {...rest} className={cx(s.alert, s[tone], className)} role={r === 'none' ? undefined : r} data-tone={tone} data-testid={testid}>
      {busy ? (
        <span className={s.icon}>
          <Spinner size={16} label="" />
        </span>
      ) : (
        <Icon size={16} className={s.icon} />
      )}
      <div className={s.body}>
        {title && <p className={s.title}>{title}</p>}
        {children}
        {action && <div className={s.action}>{action}</div>}
      </div>
    </div>
  )
}
