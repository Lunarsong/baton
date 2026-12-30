// The decision page's dialogs (slice 2b plan, sections 2 and 6): Reclassify
// to a stricter kind, Withdraw with a reason, Amend before the first
// answer, Reopen a moot decision. Each sends the decision's version, and a
// refusal stays in the dialog with what to do.
import { useEffect, useState, type FormEvent } from 'react'
import { api, call } from '../../api/client'
import type { DecisionKind, DecisionReclassifyOut, DecisionView } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { invalidate } from '../../api/useApi'
import { RedactedUnder } from '../../components/RedactedUnder'
import { fromLocalInput, parseTicketKeys, stricterKinds, TEXT_MAX_BYTES, toLocalInput, URGENCIES, whoAnswersText, holdsKind, type Viewer } from '../../lib/decisions'
import { overRedacted, redactedUnder, saidRedacted } from '../../lib/redacted'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { Select } from '../../ui/Select'
import { TextArea, TextField } from '../../ui/TextField'
import { limitText } from '../../lib/format'

interface Common {
  d: DecisionView
  onClose: () => void
  onDone: (what: string) => void
}

export function ReclassifyDialog({ d, kinds, viewer, onClose, onDone }: Common & { kinds: DecisionKind[]; viewer: Viewer }) {
  const choices = stricterKinds(kinds, d.kind).filter((k) => holdsKind(k, viewer))
  const [kind, setKind] = useState(choices[0]?.name ?? '')
  const idem = useIdemKey()
  const submit = useSubmit(async () => {
    try {
      const r: DecisionReclassifyOut = await call(() => api.POST('/v1/decisions/{key}/reclassify', { params: { path: { key: d.key } }, body: { expected_version: d.version, kind, idempotency_key: idem.get() } }))
      idem.settle()
      onDone(r.successor ? `${d.key} is reclassified: ${r.successor.key} asks it again as ${kind}, in your name, and its answer is out of force.` : `${d.key} is now a ${kind} decision.`)
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  const k = kinds.find((x) => x.name === kind)
  const answered = d.state === 'answered' || d.state === 'defaulted'
  return (
    <Dialog
      // One word for a kind's change, as the page's button says (round 1, R1-32).
      title={`Change the kind of ${d.key}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" busy={submit.busy} disabled={!kind} onClick={() => void submit.run()} data-testid="reclassify-send">
            Change kind
          </Button>
        </>
      }
    >
      <ProblemNotice error={submit.error} />
      <p>
        Now <strong>{d.kind}</strong>. A stricter kind only.
        {answered ? ' Its answer leaves force at once: a new decision of the stricter kind asks the same question in your name, with the old answer as its recommendation, and blocks the tickets it had unblocked.' : ''}
      </p>
      <Select label="Stricter kind" value={kind} onChange={(e) => setKind(e.target.value)} options={choices.map((x) => x.name)} data-testid="reclassify-kind" />
      {k && <p>Who can answer: {whoAnswersText(k)}.</p>}
    </Dialog>
  )
}

export function WithdrawDialog({ d, onClose, onDone }: Common) {
  const [reason, setReason] = useState('')
  const [checked, setChecked] = useState(false)
  const idem = useIdemKey()
  const tooLong = [...reason].length > 300
  const submit = useSubmit(async () => {
    try {
      const r = await call(() => api.POST('/v1/decisions/{key}/withdraw', { params: { path: { key: d.key } }, body: { expected_version: d.version, reason, idempotency_key: idem.get() } }))
      idem.settle()
      onDone(`${d.key} is withdrawn.${r.restored ? ` ${r.restored}'s answer is in force again.` : ''}`)
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (reason.trim() && !tooLong) void submit.run()
  }
  return (
    <Dialog
      title={`Withdraw ${d.key}`}
      onClose={onClose}
      dirty={reason.trim() !== '' && !submit.busy}
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="withdraw" variant="danger" busy={submit.busy}>
            Withdraw
          </Button>
        </>
      }
    >
      <form id="withdraw" onSubmit={onSubmit} noValidate>
        <ProblemNotice error={submit.error} />
        <p>Its waits are cancelled, so the tickets it blocks are free to move.</p>
        <TextArea
          label="Why"
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          rows={3}
          error={checked && !reason.trim() ? 'Say why.' : tooLong ? 'At most 300 characters.' : undefined}
          data-testid="withdraw-reason"
        />
      </form>
    </Dialog>
  )
}

export function AmendDialog({ d, kinds, onClose, onDone }: Common & { kinds: DecisionKind[] }) {
  const [question, setQuestion] = useState(d.question)
  const [kind, setKind] = useState(d.kind)
  const [urgency, setUrgency] = useState(d.urgency)
  const [blocks, setBlocks] = useState((d.blocks ?? []).join(', '))
  const [deadline, setDeadline] = useState(d.default ? toLocalInput(d.default.deadline) : '')
  const [context, setContext] = useState(d.context ?? '')
  // What was read when it opened, which says what the person changed.
  const [was, setWas] = useState(d)
  const [redacted, setRedacted] = useState(false)
  useEffect(() => {
    const now = { question: d.question, context: d.context ?? '' }
    const before = { question: was.question, context: was.context ?? '' }
    if (d.version !== was.version || (now.question === before.question && now.context === before.context)) return
    const r = redactedUnder(before, now, { question, context })
    setWas(d)
    setQuestion(r.draft.question)
    setContext(r.draft.context)
    if (r.told) setRedacted(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a read that arrives does this, never what is typed
  }, [d])
  const idem = useIdemKey()
  const choices = [d.kind, ...stricterKinds(kinds, d.kind).map((k) => k.name)]
  const submit = useSubmit(async () => {
    const body: Record<string, unknown> = { expected_version: d.version }
    const fields: Record<string, unknown> = {}
    if (question !== was.question) body.question = question
    if (kind !== d.kind) body.kind = kind
    if (urgency !== d.urgency) fields.urgency = urgency
    if (context !== (was.context ?? '')) fields.context = context
    const keys = parseTicketKeys(blocks)
    if (keys.join(',') !== (d.blocks ?? []).join(',')) fields.blocks = keys
    const dl = fromLocalInput(deadline)
    if (d.default && dl !== undefined && dl !== d.default.deadline) fields.default = { ...d.default, deadline: dl }
    if (Object.keys(fields).length) body.fields = fields
    if (Object.keys(body).length === 1) return onClose()
    Object.assign(body, overRedacted(body.question !== undefined && was.question, fields.context !== undefined && was.context))
    body.idempotency_key = idem.get()
    try {
      const r = await call(() => api.PATCH('/v1/decisions/{key}', { params: { path: { key: d.key } }, body }))
      idem.settle()
      onDone(`${d.key} is amended (version ${r.decision.version}).`)
    } catch (e) {
      idem.settle(e)
      if (!saidRedacted(e)) throw e
      setRedacted(true)
      invalidate((k) => k.startsWith('decision.'))
    }
  })
  return (
    <Dialog
      title={`Amend ${d.key}`}
      onClose={onClose}
      wide
      dirty={(question !== was.question || context !== (was.context ?? '')) && !submit.busy}
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="primary" busy={submit.busy} onClick={() => void submit.run()} data-testid="amend-send">
            Amend
          </Button>
        </>
      }
    >
      <ProblemNotice error={submit.error} />
      <p>Before its first answer only. An answer to the older text is then refused, and its readers are told it changed.</p>
      <TextArea label="Question" value={question} onChange={(e) => setQuestion(e.target.value)} rows={3} hint={limitText(300 - [...question].length, 300)} />
      <Select label="Kind (can only get stricter)" value={kind} onChange={(e) => setKind(e.target.value)} options={choices} />
      <Select label="Urgency" value={urgency} onChange={(e) => setUrgency(e.target.value as typeof urgency)} options={URGENCIES} />
      <TextField label="Blocks" value={blocks} onChange={(e) => setBlocks(e.target.value)} hint="Ticket keys, separated by commas: each gets a decision wait; one removed has its wait cancelled." />
      {d.default && <TextField label="Deadline" type="datetime-local" value={deadline} onChange={(e) => setDeadline(e.target.value)} />}
      <MarkdownEditor apiField="decision.amend fields.context" label="Context" value={context} onChange={setContext} rows={4} maxBytes={TEXT_MAX_BYTES} hint="Behind Details on the card." testId="amend-context" />
      <RedactedUnder told={redacted} />
    </Dialog>
  )
}

export function ReopenDialog({ d, now, onClose, onDone }: Common & { now: number }) {
  const [blocks, setBlocks] = useState('')
  const [reason, setReason] = useState('')
  const passed = !!d.default && d.default.deadline <= now
  const [deadline, setDeadline] = useState(passed ? toLocalInput(now + 86_400_000) : '')
  const [checked, setChecked] = useState(false)
  const idem = useIdemKey()
  const keys = parseTicketKeys(blocks)
  const submit = useSubmit(async () => {
    const body: Record<string, unknown> = { expected_version: d.version, blocks: keys, idempotency_key: idem.get() }
    if (reason) body.reason = reason
    const dl = fromLocalInput(deadline)
    if (passed && dl !== undefined) body.deadline = dl
    try {
      const r = await call(() => api.POST('/v1/decisions/{key}/reopen', { params: { path: { key: d.key } }, body: body as never }))
      idem.settle()
      onDone(`${d.key} is open again, blocking ${(r.waits_created ?? []).map((w) => w.ticket).join(', ') || 'no ticket'}.`)
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (keys.length > 0) void submit.run()
  }
  return (
    <Dialog
      title={`Reopen ${d.key}`}
      onClose={onClose}
      dirty={reason.trim() !== '' && !submit.busy}
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="reopen" variant="primary" busy={submit.busy}>
            Reopen
          </Button>
        </>
      }
    >
      <form id="reopen" onSubmit={onSubmit} noValidate>
        <ProblemNotice error={submit.error} />
        <p>It became moot when the last ticket it blocked closed. Reopening asks it again, blocking the open tickets you name.</p>
        <TextField label="Blocks" value={blocks} onChange={(e) => setBlocks(e.target.value)} hint="Open ticket keys, separated by commas." error={checked && keys.length === 0 ? 'Name at least one open ticket.' : undefined} data-testid="reopen-blocks" />
        {passed && <TextField label="New deadline" type="datetime-local" value={deadline} onChange={(e) => setDeadline(e.target.value)} hint="Its deadline has passed." />}
        <TextArea label="Why (optional)" value={reason} onChange={(e) => setReason(e.target.value)} rows={2} />
      </form>
    </Dialog>
  )
}
