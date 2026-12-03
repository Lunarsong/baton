// Shape this away from New arc (R347): on an idea's page and in the arcs
// lists. It is the person's move out of the arc workflow's first state that
// hands the idea to a planner, found by its shape (shapeMove, R233), at the
// arcs permission's edit level. It acts at once, with New arc's toast, and
// refreshes the arcs and the focus.
import { useState } from 'react'
import { api, ApiError, call } from '../../api/client'
import { useConfig } from '../../api/queries'
import { invalidate } from '../../api/useApi'
import { problemOf } from '../../components/ProblemNotice'
import { Handoff } from '../../icons'
import { shapeMove, type ArcMove } from '../../lib/arcActions'
import { arcsLevel, arcWorkflowOf } from '../../lib/arcs'
import { problemText } from '../../lib/problem'
import { useSession } from '../../session'
import { Button } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import { arcKeys } from './data'

/** Shape this for an arc in state, where the viewer may send it: a member at the arcs permission's edit level, the arc in the workflow's first state. */
export function useShapeMove(ws: string): (state: string | undefined) => ArcMove | undefined {
  const cfg = useConfig(ws).data
  const m = useSession().membership(ws)
  const edit = m?.access !== 'viewer' && arcsLevel(m?.access, m?.arcs) === 'edit'
  const flow = cfg ? arcWorkflowOf(cfg) : undefined
  return (state) => (edit && flow && state === flow.initial ? shapeMove(flow, state) : undefined)
}

/** Sends Shape this; resolves true once it is sent, and toasts either way. */
export function useShapeThis(ws: string) {
  const toast = useToast()
  const [busy, setBusy] = useState<string>()
  const run = async (key: string, move: ArcMove, version?: number): Promise<boolean> => {
    setBusy(key)
    try {
      // A list's row carries no version: the arc is read first, as the move needs it.
      const v = version ?? (await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key } } }))).ticket.version
      await call(() =>
        api.POST('/v1/tickets/{key}/transition', {
          params: { path: { key } },
          body: { to: move.to, expected_version: v, idempotency_key: `arc-shape-${key}-${Date.now()}` },
        }),
      )
      invalidate((k) => k === arcKeys.arcs(ws) || k === arcKeys.focus(ws))
      toast(`${key} waits for a planner.`, 'success')
      return true
    } catch (e) {
      // Refused, perhaps as someone else moved it a moment ago: the lists are read again either way.
      invalidate((k) => k === arcKeys.arcs(ws) || k === arcKeys.focus(ws))
      const why = e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail
      toast(`Shape this was refused for ${key}: ${why}`, 'error')
      return false
    } finally {
      setBusy(undefined)
    }
  }
  return { busy, run }
}

/** A list row's Shape this: small, beside the row's other actions. */
export function ShapeThis({ ws, arc, move }: { ws: string; arc: string; move: ArcMove }) {
  const s = useShapeThis(ws)
  return (
    <Button size="sm" icon={<Handoff size={14} />} busy={s.busy === arc} onClick={() => void s.run(arc, move)} aria-label={`Shape this: ${arc}`} data-testid="arc-shape">
      Shape this
    </Button>
  )
}
