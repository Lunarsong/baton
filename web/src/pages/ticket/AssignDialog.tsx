// Assigning a ticket from the board's in-place panel (the owner's report
// F2): the kit's dialog with the grouped picker as Edit details has it
// (Agents and People, BAT-226), and Save, which sends the assignees alone
// with the ticket's version through the same ticket.update as Edit
// details. A version conflict says who changed the ticket and offers to
// read it again.
import { useId, useState, type FormEvent } from 'react'
import { api, ApiError, call } from '../../api/client'
import type { MemberView, TicketView } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { conflictText } from '../../lib/problem'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { useToast } from '../../ui/Toast'
import { memberGroups } from '../../ui/picker/groups'
import { GroupedPicker } from '../../ui/picker/Picker'
import s from '../Ticket.module.css'

export interface AssignDialogProps {
  t: TicketView
  members: readonly MemberView[]
  /** Saved: the ticket and the board read it again. */
  onDone: () => void
  onCancel: () => void
  /** A version conflict's Reload. */
  onReload: () => void
  returnFocus?: () => HTMLElement | null | undefined
}

export function AssignDialog({ t, members, onDone, onCancel, onReload, returnFocus }: AssignDialogProps) {
  const toast = useToast()
  const idem = useIdemKey()
  const before = t.assignees ?? []
  const [assignees, setAssignees] = useState<string[]>(before)
  const same = (a: readonly string[], b: readonly string[]) => JSON.stringify([...a].sort()) === JSON.stringify([...b].sort())
  const dirty = !same(assignees, before)
  const formId = useId()

  const submit = useSubmit(async () => {
    if (!dirty) {
      onCancel()
      return
    }
    try {
      await call(() => api.PATCH('/v1/tickets/{key}', { params: { path: { key: t.key } }, body: { expected_version: t.version, assignees, idempotency_key: idem.get() } }))
      idem.settle()
      toast(assignees.length ? `${t.key} assigned to ${assignees.join(', ')}.` : `${t.key} has no assignee now.`, 'success')
      onDone()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  const conflict = submit.error instanceof ApiError && submit.error.code === 'version_conflict'

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    void submit.run()
  }

  // Each member who may hold work, as Edit details lists them, and anyone
  // assigned now: a viewer still listed, one gone a chip that says so.
  const groups = memberGroups(members, { kinds: ['agents', 'people'], canHold: (m) => m.access !== 'viewer', keep: before })

  return (
    <Dialog
      title={`Assign ${t.key}`}
      onClose={onCancel}
      dirty={dirty && !submit.busy}
      returnFocus={returnFocus}
      initialFocus='[data-testid="picker-open"]'
      testid="assign-form"
      footer={
        <>
          <Button onClick={onCancel} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant="primary" busy={submit.busy} data-testid="assign-save">
            Save
          </Button>
        </>
      }
    >
      <form id={formId} onSubmit={onSubmit} noValidate>
        {conflict ? (
          <div role="alert" className={s.conflict}>
            <p>{conflictText(t.key, (submit.error as ApiError).problem)}</p>
            <Button
              onClick={() => {
                submit.setError(undefined)
                onReload()
                onCancel()
              }}
            >
              Reload {t.key}
            </Button>
          </div>
        ) : (
          <ProblemNotice error={submit.error} />
        )}
        <GroupedPicker label="Assignees" groups={groups} multi value={assignees} onChange={setAssignees} placeholder="Search agents and people" testid="assignees-picker" />
      </form>
    </Dialog>
  )
}
