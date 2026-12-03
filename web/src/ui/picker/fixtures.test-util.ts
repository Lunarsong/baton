// Members for the picker's tests: Project A's world, with a person whose
// name sorts before her handle (zed, "Aaron Zed") and a viewer.
import type { MemberView } from '../../api/types'

const m = (handle: string, kind: 'human' | 'agent', display_name: string, roles: string[], access: MemberView['access'] = kind === 'agent' ? 'agent' : 'member'): MemberView => ({ handle, kind, display_name, roles, access, version: 1 })

export const members: MemberView[] = [
  m('rev-1', 'agent', 'rev-1', ['reviewer']),
  m('impl-2', 'agent', 'impl-2', ['implementer']),
  m('lead', 'human', 'Lead', ['owner'], 'admin'),
  m('plan-1', 'agent', 'plan-1', ['coordinator']),
  m('zed', 'human', 'Aaron Zed', ['designer']),
  m('impl-1', 'agent', 'impl-1', ['implementer']),
  m('sam', 'human', 'Sam Rivera', ['designer']),
  m('vic', 'human', 'Vic Viewer', [], 'viewer'),
]
