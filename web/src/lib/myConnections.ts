// The connections a person answers for, in the account page's groups (the
// blend's account.html; round 3, R3-59): enrolled and waiting for the
// person's confirmation, counted as Team counts it; not enrolled yet,
// which they may confirm now; confirmed; and revoked. A revoked connection
// is only ever under Revoked, whether or not it was confirmed first, and
// is never offered for confirmation.
import type { ConnectionRow } from '../api/types'
import { guard } from './guard'

const grouped = guard('ui_my_connections_grouped', 'a revoked connection is listed with the live ones and offered for confirmation')

export type MyGroupId = 'confirm' | 'enrol' | 'confirmed' | 'revoked'

export interface MyGroup {
  id: MyGroupId
  title: string
  rows: ConnectionRow[]
}

/** The account page's groups, in order, each with the connections in it; a group with none is left out. */
export function myConnectionGroups(list: ConnectionRow[]): MyGroup[] {
  const live = grouped.off() ? list : list.filter((m) => !m.revoked_at)
  const groups: MyGroup[] = [
    { id: 'confirm', title: 'Waiting for you to confirm', rows: live.filter((m) => m.enrolled_at && !m.responsible_confirmed_at) },
    { id: 'enrol', title: 'Not enrolled yet', rows: live.filter((m) => !m.enrolled_at && !m.responsible_confirmed_at) },
    { id: 'confirmed', title: 'Confirmed', rows: live.filter((m) => m.responsible_confirmed_at) },
    { id: 'revoked', title: 'Revoked', rows: grouped.off() ? [] : list.filter((m) => m.revoked_at) },
  ]
  return groups.filter((g) => g.rows.length > 0)
}
