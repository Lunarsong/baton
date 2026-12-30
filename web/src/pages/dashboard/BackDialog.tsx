// Send back and Reopen's confirm (BAT-249): the tickets chosen, from the
// rows already read, and one reason for every move; Reopen's is one ticket.
// Finished and the ticket's Approved by review banner open it.
import { useState } from 'react'
import { ConflictNotice } from '../../components/MoveFlow'
import { ProblemNotice } from '../../components/ProblemNotice'
import type { BackKind } from '../../lib/finished'
import type { MoveConflict } from '../../lib/moveConflict'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { TextField } from '../../ui/TextField'
import s from '../needs/ApproveSelected.module.css'

// The words, and Send back's for one ticket.
const WORDS: Record<BackKind, { verb: string; lead: string; one?: string; hint: string }> = {
  send: {
    verb: 'Send back',
    lead: 'Each ticket goes back to review on its own, with this reason. One that cannot be sent back stays where it is, and the result says why.',
    one: 'The ticket goes back to review with this reason. If it cannot be sent back, it stays where it is, and the result says why.',
    hint: 'Its agents read it on the ticket.',
  },
  reopen: {
    verb: 'Reopen',
    lead: 'The ticket reopens with this reason. If it cannot reopen, it stays where it is, and the result says why.',
    hint: 'Its agents read it on the ticket.',
  },
}

export function BackDialog(p: { kind: BackKind; rows: readonly { ticket: string; title: string }[]; busy: boolean; error?: unknown; conflict?: MoveConflict; onCancel: () => void; onGo: (reason: string) => void }) {
  const [reason, setReason] = useState('')
  const n = p.rows.length
  const w = { ...WORDS[p.kind], ...(n === 1 && WORDS[p.kind].one ? { lead: WORDS[p.kind].one } : {}) }
  const ok = reason.trim().length > 0
  return (
    <Dialog
      title={`${w.verb} ${n === 1 ? p.rows[0]!.ticket : `${n} tickets`}?`}
      onClose={p.onCancel}
      dirty={reason.trim() !== '' && !p.busy}
      testid="back-confirm"
      footer={
        <>
          <Button variant="secondary" onClick={p.onCancel} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="primary" busy={p.busy} disabled={p.busy || n === 0 || !ok || p.conflict?.moved} onClick={() => p.onGo(reason.trim())} data-testid="back-confirm-go">
            {n === 1 ? w.verb : `${w.verb} ${n}`}
          </Button>
        </>
      }
    >
      <p className={s.lead}>{w.lead}</p>
      <ConflictNotice conflict={p.conflict} />
      <ProblemNotice error={p.error} />
      <TextField label="Reason" hint={w.hint} value={reason} onChange={(e) => setReason(e.target.value)} required data-testid="back-reason" />
      <ul className={s.list}>
        {p.rows.map((r) => (
          <li key={r.ticket} data-testid="back-confirm-row" data-key={r.ticket}>
            <span className={s.key}>{r.ticket}</span> {r.title}
          </li>
        ))}
      </ul>
    </Dialog>
  )
}
