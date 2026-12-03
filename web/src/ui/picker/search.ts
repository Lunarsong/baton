// The picker's search (BAT-226): the words match a row's handle, name or
// role, in every group at once; a group with no match hides.
import type { PickerGroup, PickerOption } from './types'

const norm = (q: string) => q.trim().toLowerCase()

/** Whether a row matches the words: its value, its label, or (for a member) its role or handle beside the name. A role's count is not searched. */
export function matches(o: PickerOption, q: string): boolean {
  const w = norm(q)
  if (!w) return true
  const hay = [o.value, o.label, o.value.startsWith('role:') ? '' : (o.detail ?? '')]
  return hay.some((h) => h.toLowerCase().includes(w))
}

/** The groups with only their matching rows, and no group left empty; the groups themselves for no words. */
export function filterGroups(groups: PickerGroup[], q: string): PickerGroup[] {
  if (!norm(q)) return groups
  return groups.map((g) => ({ ...g, options: g.options.filter((o) => matches(o, q)) })).filter((g) => g.options.length > 0)
}
