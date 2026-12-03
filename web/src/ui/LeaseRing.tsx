import { leaseFill, leaseWords } from '../lib/claims'
import { cx } from '../lib/cx'
import s from './LeaseRing.module.css'

/**
 * A claim's lease (BAT-D43): the time left in words, always, beside a small
 * ring that empties as the lease runs down. Renewals refill it every third
 * of the lease; when they stop, the words say "not renewing" and the ring
 * and words take the warning's tone, so colour is never the only signal.
 *
 * - `expiresAt`: when the lease runs out, in UTC milliseconds.
 * - `leaseS`: the lease's length in seconds, which a full ring stands for.
 * - `notRenewing`: its holder has missed two renewals.
 * - `now`: the clock the words are read against, so a list ticks together.
 * - `className`: placement from the caller.
 * - `long`: "13 min left", as the ticket's line says it, where the card says "13 min".
 */
export function LeaseRing({ expiresAt, leaseS, notRenewing, now, className, long }: { expiresAt: number; leaseS: number; notRenewing?: boolean; now: number; className?: string; long?: boolean }) {
  const w = leaseWords({ expires_at: expiresAt, not_renewing: notRenewing }, now, long)
  const fill = leaseFill(expiresAt, leaseS, now)
  return (
    <span className={cx(s.lease, w.low && s.low, className)} title={w.title} data-testid="lease">
      <LeaseMark fill={fill} />
      <span className="sr-only">Lease: </span>
      {w.text}
    </span>
  )
}

/**
 * The lease's ring alone, `fill` of 100 full, for a caller that says the
 * words itself (the board card's held chip, BAT-138); `low` takes the
 * warning's tone.
 */
export function LeaseMark({ fill, low, className }: { fill: number; low?: boolean; className?: string }) {
  return (
    <svg className={cx(s.ring, low && s.low, className)} viewBox="0 0 16 16" aria-hidden="true" focusable="false">
      <circle className={s.track} cx="8" cy="8" r="6" />
      <circle className={s.arc} cx="8" cy="8" r="6" pathLength={100} strokeDasharray={`${fill} 100`} data-fill={fill} />
    </svg>
  )
}
