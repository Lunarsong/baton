import { leaseFill } from '../../lib/claims'
import { cx } from '../../lib/cx'
import type { RowWho } from '../../lib/arcPage'
import { HeldChip } from '../../ui/HeldChip'
import { Avatar } from '../../ui/Who'
import s from './RowWho.module.css'

/**
 * Who works on a building arc's ticket row (BAT-156, option A), drawn just
 * left of its state: the holder's face and the board card's held chip
 * (HeldChip: "held · 12 min" beside its lease ring, warning-toned and "not
 * renewing" once renewals stop), the assignees' faces when nobody holds it, or
 * "waits on any person" for a wait owed by a party. Its words for hover
 * and the accessible name say who, where, whose agent and the time left;
 * it sits above the row's stretched link so the hover text shows.
 */
export function RowWhoMark({ who, now }: { who: RowWho; now: number }) {
  const common = { role: 'img', 'aria-label': who.label, title: who.label, 'data-testid': 'arc-row-who', 'data-who': who.kind } as const
  if (who.kind === 'waits') {
    return (
      <span className={cx(s.who, s.chip, s.plain)} {...common}>
        {who.text}
      </span>
    )
  }
  if (who.kind === 'assigned') {
    return (
      <span className={s.who} {...common}>
        {who.faces.map((f) => (
          <Avatar key={f.handle} handle={f.handle} kind={f.agent ? 'agent' : 'human'} size={20} />
        ))}
      </span>
    )
  }
  const h = who.holder
  return (
    <span className={s.who} {...common}>
      <Avatar handle={h.actor} kind={h.human ? 'human' : 'agent'} size={20} />
      <HeldChip text={who.text} fill={leaseFill(h.expiresAt, h.leaseS, now)} low={who.low} />
    </span>
  )
}
