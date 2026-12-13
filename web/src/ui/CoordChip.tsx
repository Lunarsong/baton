import { cx } from '../lib/cx'
import s from './CoordChip.module.css'

/**
 * The coordinator's mark (the owner's BAT-D55 A): a muted "coordinator"
 * word chip beside an agent's name, wherever an agent acted for people as
 * a coordinator, or is named one; `admin` draws Team's amber "Admin" chip
 * for an agent holding Admin instead.
 */
export function CoordChip({ admin, testid }: { admin?: boolean; testid?: string }) {
  return (
    <span className={cx(s.chip, admin && s.admin)} data-testid={testid ?? (admin ? 'admin-chip' : 'coord-chip')}>
      {admin ? 'Admin' : 'coordinator'}
    </span>
  )
}
