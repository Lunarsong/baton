// A person's own view choices (the Dashboard's grouping, which steps fold),
// saved through me.update. A choice shows at once, so the next can come
// before this one is stored: saves go one at a time, in the order they were
// made, each against the account's version as the last one left it. A save
// the account has moved past (changed in another tab, say) reads the version
// again and goes once more: the newest choice is the one that stands. A
// save waits only for those of its own session: one whose person has signed
// out may never settle (sameTurn), and one still behind it is never sent.
import { api, ApiError, call, isSomeoneElse } from '../api/client'
import type { PersonView } from '../api/types'
import { thisSession } from './heldSend'

export type ViewChange = { needs_group: 'kind' | 'project' } | { fold_steps: 'finished' | 'all_but_active' | 'workspace' }

let last: Promise<unknown> = Promise.resolve()
let left: { handle: string; version: number } | undefined
let still = thisSession()

/** Saves one view choice of person, after those made before it. A refusal throws, as any write's does. */
export function saveView(person: Pick<PersonView, 'handle' | 'version'>, change: ViewChange): Promise<void> {
  if (!still()) {
    last = Promise.resolve()
    left = undefined
    still = thisSession()
  }
  const here = still
  const send = async (version: number) => {
    const out = await call(() => api.PATCH('/v1/me', { body: { expected_version: version, ...change } }))
    if (out?.person) left = { handle: out.person.handle, version: out.person.version }
  }
  const mine = last.then(async () => {
    if (!here()) await new Promise(() => {})
    try {
      await send(left?.handle === person.handle ? Math.max(left.version, person.version) : person.version)
    } catch (e) {
      if (!(e instanceof ApiError && e.code === 'version_conflict')) throw e
      const now = await call(() => api.GET('/v1/auth/session'))
      if (isSomeoneElse(person.handle, now.person.handle)) throw e
      await send(now.person.version)
    }
  })
  last = mine.catch(() => {})
  return mine
}
