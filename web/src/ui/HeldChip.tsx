import { cx } from '../lib/cx'
import { LeaseMark } from './LeaseRing'
import s from './HeldChip.module.css'

/**
 * A claim's held chip (BAT-138; the owner's BAT-D81, option C): the lease's
 * ring and its words ("held · 12 min"), the ring and words in the warning's
 * tone once renewals stop ("not renewing"). The board card and a building
 * arc's ticket row draw it.
 *
 * - `text`: the chip's words.
 * - `fill`: how full the ring is, 0 to 100 (leaseFill).
 * - `low`: renewals have stopped.
 * - `label`: its hover text and accessible name, for a caller that does not
 *   name it from a mark around it.
 */
export function HeldChip({ text, fill, low, label, testid }: { text: string; fill: number; low?: boolean; label?: string; testid?: string }) {
  return (
    <span className={cx(s.held, low && s.low)} role={label ? 'img' : undefined} aria-label={label} title={label} data-low={low ? '' : undefined} data-testid={testid}>
      <LeaseMark fill={fill} low={low} />
      <span>{text}</span>
    </span>
  )
}
