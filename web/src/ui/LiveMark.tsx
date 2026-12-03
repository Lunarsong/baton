import type { FeedStatus } from '../lib/feed'
import { cx } from '../lib/cx'
import { clock } from '../lib/format'
import s from './LiveMark.module.css'

/**
 * Whether a page is still updating itself (round 1, R1-36): one mark on
 * the board, a ticket and Decide. Each state has its own dot shape and
 * words: Live; Reconnecting · as of 01:58; Not live · as of 01:58 when the
 * feed has stopped; Connecting… before its first answer.
 */
export function LiveMark({ status, now = Date.now(), className, testid = 'live-mark', quiet, failed, archived }: { status: FeedStatus; now?: number; className?: string; testid?: string; quiet?: boolean; failed?: boolean; archived?: boolean }) {
  // A page whose read failed never claims to be live beside the failure
  // (round 2, R2-49): the mark shows the stopped state.
  if (failed && status.state === 'live') status = { ...status, state: 'stopped' }
  // Nothing followed, nothing to report (round 3, R3-32).
  if (status.state === 'idle') return null
  const asOf = status.asOf ? ` · as of ${clock(status.asOf)}` : ''
  const text =
    status.state === 'live'
      ? 'Live'
      : status.state === 'reconnecting'
        ? `Reconnecting${asOf || '…'}`
        : status.state === 'stopped'
          ? // In an archived workspace the stopped feed is the archive: the mark says so (R397).
            archived
            ? 'Archived'
            : `Not live · as of ${clock(status.asOf ?? now)}`
          : 'Connecting…'
  return (
    // quiet: a second mark for the same feed (the ticket's History) looks the
    // same but is not a live region, so a change is said once (R2-49).
    <span className={cx(s.mark, s[status.state], className)} role={quiet ? undefined : 'status'} data-testid={testid} data-state={status.state}>
      <span className={s.dot} aria-hidden="true" />
      {text}
    </span>
  )
}

/**
 * A list read again on a timer, not from the feed (the Approve tab's queue,
 * every 15 s): the mark's look with a hollow dot, so it never claims to be
 * live (round 2, R2-49).
 */
export function PolledMark({ every, className, testid }: { every: string; className?: string; testid?: string }) {
  return (
    <span className={cx(s.mark, s.polled, className)} data-testid={testid}>
      <span className={s.dot} aria-hidden="true" />
      Checked every {every}
    </span>
  )
}
