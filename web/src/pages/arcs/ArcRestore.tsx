// Restore on a dropped project (the owner's BAT-D56 B, B-arc-* and
// A-dialog-*): a band under the state strip says who dropped it, when and
// why, and where Restore goes, the server's restore_to. It holds "Restore
// to <state>…" and, for a person, "Restore elsewhere…", marked people
// only: every other move out of the closed state that next_transitions
// offers. Each opens one dialog that names the target, asks why and says
// what stays ended.
import { useState } from 'react'
import { api, call } from '../../api/client'
import type { components } from '../../api/schema'
import { useApi } from '../../api/useApi'
import { Note, Undo } from '../../icons'
import type { ArcMove } from '../../lib/arcActions'
import { useNow } from '../../lib/hooks'
import { bandLine, bandTitle, dropOf, restoreDialog } from '../../lib/restore'
import { Button } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import { MoveDialog } from './ArcActions'
import s from './ArcRestore.module.css'

type S = components['schemas']
type Wf = { states?: { name: string; label?: string; category: string }[] | null }

export function ArcDroppedBand({ t, ws, wf, targets, restoreTo, canWrite, onMove }: { t: S['TicketView']; ws: string; wf: Wf; targets: readonly { to: string }[]; restoreTo: string | undefined; canWrite: boolean; onMove: () => void }) {
  const now = useNow()
  const toast = useToast()
  const [move, setMove] = useState<ArcMove>()
  const [menu, setMenu] = useState(false)
  const states = wf.states ?? []
  const here = states.find((x) => x.name === t.state)
  const closed = here?.category === 'closed'
  const events = useApi(closed ? `arc.dropped:${t.key}:${t.version}` : null, () =>
    call(() => api.GET('/v1/workspaces/{ws}/events', { params: { path: { ws }, query: { wait: 0, limit: 200, ticket: t.key, full: true, types: ['ticket.transitioned'] } } })).then((r) => r.events ?? []),
  )
  if (!closed) return null
  const labelOf = (name: string) => states.find((x) => x.name === name)?.label || name
  const to = restoreTo || targets[0]?.to
  const others = canWrite ? targets.filter((x) => x.to !== to) : []
  const open = (name: string) => (setMenu(false), setMove({ to: name, label: labelOf(name) }))
  const words = move && restoreDialog(t.key, move.label)
  return (
    <>
      <section className={s.band} aria-label={`${here.label || t.state} project`} data-testid="arc-dropped-band">
        <div className={s.body}>
          <p className={s.title} data-testid="arc-dropped-title">
            {bandTitle(events.data ? dropOf(events.data, t.state) : undefined, here.label || t.state, now)}
          </p>
          {to && <p className={s.line}>{bandLine(labelOf(to))}</p>}
        </div>
        {canWrite && to && (
          <div className={s.end}>
            {others.length > 0 && (
              <span className={s.rel}>
                <button type="button" className={s.link} aria-expanded={menu} onClick={() => setMenu(!menu)} data-testid="arc-restore-elsewhere">
                  Restore elsewhere…
                </button>
                <span className={s.po}>people only</span>
                {menu && (
                  <div className={s.menu} role="menu" data-testid="arc-restore-menu">
                    <div className={s.menuHead}>Restore to another state · people only</div>
                    {others.map((o) => (
                      <button key={o.to} type="button" role="menuitem" onClick={() => open(o.to)}>
                        {labelOf(o.to)}
                      </button>
                    ))}
                  </div>
                )}
              </span>
            )}
            <Button variant="primary" onClick={() => open(to)} data-testid="arc-restore">
              Restore to {labelOf(to)}…
            </Button>
          </div>
        )}
      </section>
      {move && words && (
        <MoveDialog
          t={t}
          open={{ kind: 'back', move, title: words.title, ask: 'Why?', words: words.words, marks: [<Undo size={14} />, <Note size={14} />], send: words.send }}
          place={undefined}
          onClose={() => setMove(undefined)}
          onDone={() => {
            setMove(undefined)
            toast(`Restored to ${move.label}. Claims and waits the drop ended stay ended.`, 'success')
            onMove()
          }}
        />
      )}
    </>
  )
}
