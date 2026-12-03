// The members typing "@" offers in a text on a workspace's tickets (BAT-67):
// the composer's text, the summary's fields, a new ticket's and a move's,
// and the Ask dialog's question all offer the same people and agents.
import { useMemo } from 'react'
import { useMembers } from '../api/queries'
import type { MemberView } from '../api/types'
import { useSession } from '../session'
import { mentionable } from './mentions'

/** ws's members, people and agents, the signed-in writer left out; none while ws is unknown. */
export function useMentionable(ws: string | undefined): MemberView[] {
  const members = useMembers(ws)
  const self = useSession().me?.person.handle
  return useMemo(() => mentionable(members.data?.members, self), [members.data, self])
}
