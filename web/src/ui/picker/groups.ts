// The picker's groups from a workspace's members (BAT-226): Agents, each
// with its role ("impl-2 · implementer"); People, each with name and
// handle ("Sam Rivera · sam"); Roles, each with who holds it
// ("coordinator · 1 agent"). Each group runs A to Z by handle (roles by
// label), byte order as the server sends members, so a name sits in the
// same place in every picker.
import type { MemberView } from '../../api/types'
import type { PickerGroup, PickerGroupKind, PickerOption } from './types'

export const GROUP_TITLES: Record<PickerGroupKind, string> = { agents: 'Agents', people: 'People', roles: 'Roles', values: 'Values' }

export interface MemberGroupsOptions {
  /** The groups to draw, in the picker's order whatever order they come in; all three when absent. */
  kinds?: readonly PickerGroupKind[]
  /** Who may hold the choice (a writer, say); everyone when absent. Roles count only them. */
  canHold?: (m: MemberView) => boolean
  /** Values chosen now: a member among them stays listed though canHold leaves them out. */
  keep?: readonly string[]
}

const byValue = (a: PickerOption, b: PickerOption) => (a.value < b.value ? -1 : a.value > b.value ? 1 : 0)
const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** Agents, People and Roles (those asked for, in that order) from members; a group with no row is left out. */
export function memberGroups(members: readonly MemberView[], o: MemberGroupsOptions = {}): PickerGroup[] {
  const kinds = o.kinds ?? ['agents', 'people', 'roles']
  const keep = new Set(o.keep ?? [])
  const listed = members.filter((m) => !o.canHold || o.canHold(m) || keep.has(m.handle))
  const holders = members.filter((m) => !o.canHold || o.canHold(m))
  const rows: Record<PickerGroupKind, PickerOption[]> = {
    agents: listed.filter((m) => m.kind === 'agent').map((m) => ({ value: m.handle, label: m.handle, detail: (m.roles ?? []).join(', ') || undefined })),
    // A person whose name is the handle shows it once.
    people: listed.filter((m) => m.kind !== 'agent').map((m) => ({ value: m.handle, label: m.display_name || m.handle, detail: m.display_name && m.display_name !== m.handle ? m.handle : undefined })),
    roles: [...new Set(holders.flatMap((m) => m.roles ?? []))].map((r) => {
      const held = holders.filter((m) => (m.roles ?? []).includes(r))
      const agents = held.filter((m) => m.kind === 'agent').length
      const people = held.length - agents
      const words = [agents ? count(agents, 'agent', 'agents') : '', people ? count(people, 'person', 'people') : ''].filter(Boolean).join(', ')
      return { value: `role:${r}`, label: r, detail: words }
    }),
    values: [],
  }
  return (['agents', 'people', 'roles'] as const)
    .filter((k) => kinds.includes(k) && rows[k].length > 0)
    .map((k) => ({ kind: k, title: GROUP_TITLES[k], options: rows[k].sort(byValue) }))
}
