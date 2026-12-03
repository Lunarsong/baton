// A the Dashboard section a busy server left unread (R225).
import type { ReactNode } from 'react'
import { guard } from '../../lib/guard'
import { UNREAD_LINE } from '../../lib/needs'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import s from './Needs.module.css'

const unreadWarns = guard('ui_needs_unread_warning', "an unread section wears an empty section's dashed frame and muted words, so at a glance it reads as empty")

/**
 * An unread section's one line: the kit's warning notice, a solid frame
 * with the warning icon, the section's name and UNREAD_LINE in the page's
 * own words, and Retry, a button, which reads the section alone. Beside an
 * empty section's dashed line and muted words it reads as a warning, never
 * as "nothing here".
 */
export function UnreadSection({ nameId, name, mark, busy, onRetry }: { nameId: string; name: string; mark: ReactNode; busy: boolean; onRetry: () => void }) {
  if (unreadWarns.off()) {
    return (
      <p className={s.empty}>
        <span className={s.mark}>{mark}</span>
        <b id={nameId}>{name}</b>
        {UNREAD_LINE}
        <Button variant="link" size="sm" className={s.endBtn} busy={busy} onClick={onRetry} data-testid="needs-retry">
          Retry
        </Button>
      </p>
    )
  }
  return (
    <Alert
      tone="warning"
      role="none"
      className={s.unread}
      testid="needs-unread"
      action={
        <Button size="sm" busy={busy} onClick={onRetry} data-testid="needs-retry">
          Retry
        </Button>
      }
    >
      <p>
        <b id={nameId}>{name}</b> {UNREAD_LINE}
      </p>
    </Alert>
  )
}
