// The dialog a row's menu opens before it undoes anything (R161;
// ticket-2c.html's Cancel…, Withdraw…, Remove and Drop…): the kit's dialog,
// what it acts on and what acting does, then, for Cancel…, Withdraw… and
// Drop…, the reason, which is required: the action, a danger button, stays
// off until the field has words. The other button keeps what it would undo
// and sends nothing; with words typed, it asks first whether to discard
// them. The block that opens it renders it once, after its rows, never
// inside one, so a row that moves while it is open cannot take the dialog
// out of the top layer. A send refused because the row changed meanwhile
// (a version conflict, or a wait already closed) reads the row again and
// says what happened in words: with nothing left to undo, Close is the
// only button; else the action sends at the version read.
import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { ApiError } from '../../api/client'
import { ProblemNotice } from '../../components/ProblemNotice'
import { reasonReady, REASON_MAX } from '../../lib/undo'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { TextArea } from '../../ui/TextField'
import s from './UndoDialog.module.css'

/** What a refusal meant, the row read again: in words, and whether anything is left to undo. */
export interface Meanwhile {
  words: string
  /** Nothing is left to undo: the dialog offers only Close. */
  gone: boolean
}

/** A refusal that says the row changed while the dialog was open: a version conflict, or a wait no longer open. */
export function changedMeanwhile(e: unknown): e is ApiError {
  return e instanceof ApiError && (e.problem.code === 'version_conflict' || e.problem.code === 'invalid_reference')
}

export interface UndoDialogProps {
  title: string
  /** What it acts on, in one line. */
  subject: ReactNode
  /** What acting does. */
  what: ReactNode
  /** The reason's label ("Why cancel it?"); none for an act that takes no reason. */
  reasonLabel?: string
  /** Whom the reason stays with: "the wait", "the item". */
  keptWith?: string
  /** The button that sends nothing: "Keep the wait". */
  keep: string
  /** The action's button: "Cancel the wait". */
  act: string
  testid: string
  /** Where focus goes when the dialog closes and the row's "…" that opened it is gone. */
  returnFocus?: () => HTMLElement | null | undefined
  /** Sends, with the reason (empty when none is asked) and the dialog's idempotency key. */
  onSend: (reason: string, idempotencyKey: string) => Promise<void>
  /** A send refused as changed meanwhile: the block reads the row again and says what happened. */
  onRefused?: (e: ApiError) => Promise<Meanwhile | undefined>
  onClose: () => void
}

export function UndoDialog({ title, subject, what, reasonLabel, keptWith, keep, act, testid, returnFocus, onSend, onRefused, onClose }: UndoDialogProps) {
  const [reason, setReason] = useState('')
  const [meanwhile, setMeanwhile] = useState<Meanwhile>()
  const idem = useIdemKey()
  const send = useSubmit(async () => {
    setMeanwhile(undefined)
    try {
      await onSend(reason.trim(), idem.get())
      idem.settle()
    } catch (e) {
      idem.settle(e)
      const read = onRefused && changedMeanwhile(e) ? await onRefused(e).catch(() => undefined) : undefined
      if (!read) throw e
      setMeanwhile(read)
    }
  })
  const gone = !!meanwhile?.gone
  // The action went with what it would undo: Close, the one button left, has the focus.
  useEffect(() => {
    if (gone) document.querySelector<HTMLElement>(`[data-testid="${testid}-close"]`)?.focus()
  }, [gone, testid])
  const ready = !reasonLabel || reasonReady(reason)
  function submit(e: FormEvent) {
    e.preventDefault()
    if (ready && !send.busy && !gone) void send.run()
  }
  const form = `${testid}-form`
  return (
    <Dialog
      title={title}
      onClose={onClose}
      dirty={!!reasonLabel && reason.trim() !== '' && !send.busy && !gone}
      testid={testid}
      returnFocus={returnFocus}
      footer={
        gone ? (
          <Button variant="primary" onClick={onClose} data-testid={`${testid}-close`}>
            Close
          </Button>
        ) : (
          <>
            <Button onClick={onClose} data-dialog-cancel data-testid={`${testid}-keep`}>
              {keep}
            </Button>
            <Button type="submit" form={form} variant="danger" busy={send.busy} disabled={!ready} data-testid={`${testid}-send`}>
              {act}
            </Button>
          </>
        )
      }
    >
      <form id={form} onSubmit={submit} noValidate className={s.form}>
        <ProblemNotice error={send.error} />
        {meanwhile && (
          <Alert tone={gone ? 'info' : 'warning'} testid={`${testid}-meanwhile`}>
            {meanwhile.words}
          </Alert>
        )}
        <p className={s.subject} data-testid={`${testid}-subject`}>
          {subject}
        </p>
        {!gone && <p className={s.what}>{what}</p>}
        {reasonLabel && !gone && (
          <TextArea
            label={reasonLabel}
            name="reason"
            rows={3}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            maxLength={REASON_MAX}
            hint={`Required. It is kept with ${keptWith ?? 'it'}.`}
            data-testid={`${testid}-reason`}
          />
        )}
      </form>
    </Dialog>
  )
}
