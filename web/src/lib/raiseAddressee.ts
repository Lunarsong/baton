// Whom a decision is raised to (ruling R94, BAT-226): the grouped picker's
// Agents, People and Roles of members who can write, the raiser among them
// (marked "you"), then "Any human" after the groups.
import type { MemberView } from '../api/types'
import { memberGroups } from '../ui/picker/groups'
import type { PickerExtra, PickerGroup } from '../ui/picker/types'

/** The addressee that asks every person who can answer. */
export const ANY_HUMAN = 'any_human'

/** Raise a decision's Addressed to: its groups, and Any human after them. */
export function raiseAddressees(members: readonly MemberView[]): { groups: PickerGroup[]; extra: PickerExtra } {
  return { groups: memberGroups(members, { canHold: (m) => m.access !== 'viewer' }), extra: { value: ANY_HUMAN, label: 'Any human' } }
}
