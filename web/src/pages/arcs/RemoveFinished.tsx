// Done · remove from focus (R409): a done or dropped arc still in a lane or
// a pause's exceptions, from a focus written before finished arcs left it
// by themselves. For a member at the arcs permission's edit level, it
// sends focus.change with the focus as it is, less that arc, and
// refreshes the arcs and the focus.
import { useState } from 'react'
import { api, ApiError, call } from '../../api/client'
import { invalidate } from '../../api/useApi'
import { problemOf } from '../../components/ProblemNotice'
import { arcsLevel, type ArcInfo, type Focus } from '../../lib/arcs'
import { bodyOf, draftOf, moveTo } from '../../lib/focusDraft'
import { problemText } from '../../lib/problem'
import { useSession } from '../../session'
import { Button } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import { arcKeys } from './data'

/** The viewer may take a finished arc out of the focus: a member, not a viewer, at the arcs permission's edit level. */
export function useMayRemoveFinished(ws: string): boolean {
  const m = useSession().membership(ws)
  return m?.access !== 'viewer' && arcsLevel(m?.access, m?.arcs) === 'edit'
}

/** A lane row's Done · remove from focus, for a done or dropped arc the focus still lists. */
export function RemoveFinished({ ws, focus, a }: { ws: string; focus: Focus; a: Pick<ArcInfo, 'key' | 'category'> }) {
  const toast = useToast()
  const [busy, setBusy] = useState(false)
  const run = async () => {
    setBusy(true)
    try {
      const d = moveTo(draftOf(focus), a.key, 'later')
      const less = { ...d, paused: d.paused.map((p) => ({ ...p, except: p.except.filter((e) => e !== a.key) })) }
      await call(() => api.PUT('/v1/workspaces/{ws}/focus', { params: { path: { ws } }, body: bodyOf(less, focus.version) }))
      toast(`${a.key} is out of the focus.`, 'success')
    } catch (e) {
      const why = e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail
      toast(`${a.key} stays in the focus: ${why}`, 'error')
    } finally {
      invalidate((k) => k === arcKeys.arcs(ws) || k === arcKeys.focus(ws))
      setBusy(false)
    }
  }
  return (
    <Button size="sm" busy={busy} onClick={() => void run()} aria-label={`Remove ${a.key} from the focus`} data-testid="arc-remove-finished">
      {a.category === 'closed' ? 'Dropped' : 'Done'} · remove from focus
    </Button>
  )
}
