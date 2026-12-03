// The member dialog's access choices (plan section 6): an agent's access is
// always agent, and a human's never is, so the dialog offers only what the
// server would accept for the member named.
import { guard } from './guard'

const accessByKind = guard('ui_access_by_kind', "the member dialog offers every access level whatever the member's kind, and starts an agent at member")

export type Access = 'admin' | 'member' | 'viewer' | 'agent'

const all: Access[] = ['admin', 'member', 'viewer', 'agent']

/** The access levels the dialog offers for a member of kind (unknown while it is being typed). */
export function accessChoices(kind: string | undefined): Access[] {
  if (accessByKind.off()) return all
  if (kind === 'agent') return ['agent']
  if (kind === 'human') return ['admin', 'member', 'viewer']
  return all
}

/** The access to show for kind: the one chosen when it is offered, else the first that is. */
export function accessFor(kind: string | undefined, chosen: Access): Access {
  const choices = accessChoices(kind)
  return choices.includes(chosen) ? chosen : choices[0]
}
