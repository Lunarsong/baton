// A ticket from a step (R408): Make one opens a small dialog with the
// title prefilled from the step, which ticket.create makes under the arc
// with fields.from_item the step; Make a ticket for each step… makes one
// from every open step that has none, in one command (item.make_tickets).
import { useState } from 'react'
import { api, call } from '../../api/client'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { plural } from '../../lib/format'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { itemsKey } from '../ticket/ItemsBlock'
import s from './ArcActions.module.css'

/** The step a ticket is made from: its id, its number in the plan and its text. */
export interface StepRef {
  id: string
  n: number
  text: string
}

const refresh = (arc: string) => {
  invalidate(`arc.children:${arc}`)
  invalidate(itemsKey(arc))
}

/** Make one: the title prefilled from the step and editable; the ticket is made under the arc, from the step. */
export function MakeOneDialog({ ws, arc, step, onClose }: { ws: string; arc: string; step: StepRef; onClose: () => void }) {
  const toast = useToast()
  const [title, setTitle] = useState(step.text)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [idem] = useState(() => `step-ticket-${step.id}-${Date.now()}`)
  const send = async () => {
    setBusy(true)
    setError(undefined)
    try {
      const r = await call(() =>
        api.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws } }, body: { title: title.trim(), parent: arc, fields: { from_item: step.id }, idempotency_key: idem } }),
      )
      refresh(arc)
      toast(`${r.ticket.key} is made from step ${step.n}.`, 'success')
      onClose()
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }
  return (
    <Dialog
      title={`Make a ticket from step ${step.n}`}
      onClose={onClose}
      dirty={title !== step.text && !busy}
      testid="arc-make-one"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" busy={busy} disabled={!title.trim()} onClick={() => void send()} data-testid="arc-make-one-confirm">
            Make ticket
          </Button>
        </>
      }
    >
      <p className={s.dlgSub}>{step.text}</p>
      <TextField label="Title" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} data-testid="arc-make-one-title" />
      <p className={s.dlgNote}>
        It is made under {arc}, from step {step.n}.
      </p>
      {error !== undefined && <ProblemNotice error={error} />}
    </Dialog>
  )
}

/** Make a ticket for each step…: one from every open step that has none, each titled from its step, in one command. */
export function MakeAllDialog({ arc, steps, onClose }: { arc: string; steps: number; onClose: () => void }) {
  const toast = useToast()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [idem] = useState(() => `step-tickets-${arc}-${Date.now()}`)
  const send = async () => {
    setBusy(true)
    setError(undefined)
    try {
      const r = await call(() => api.POST('/v1/tickets/{key}/items/tickets', { params: { path: { key: arc } }, body: { idempotency_key: idem } }))
      refresh(arc)
      const n = r.tickets?.length ?? 0
      toast(n ? `${plural(n, 'ticket')} made under ${arc}.` : `Every step of ${arc} has a ticket already.`, 'success')
      onClose()
    } catch (e) {
      setError(e)
      setBusy(false)
    }
  }
  return (
    <Dialog
      title="Make a ticket for each step?"
      onClose={onClose}
      testid="arc-make-all"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" busy={busy} onClick={() => void send()} data-testid="arc-make-all-confirm">
            Make {plural(steps, 'ticket')}
          </Button>
        </>
      }
    >
      <p>
        A ticket is made under {arc} from {steps === 1 ? 'the step' : `each of the ${steps} steps`} with none, titled from its step. Rename or split each on its own page.
      </p>
      {error !== undefined && <ProblemNotice error={error} />}
    </Dialog>
  )
}
