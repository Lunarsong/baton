// Adding a wait, an item and a link (slice 2c plan, section 6;
// ticket-2c.html's composers), each from its block: the kit's dialog with
// its Select and fields. A wait or a link that would close a loop is
// refused in the kit's danger notice with its path and the fix, and nothing
// is stored (I21). Blocks and is blocked by add a wait, which shows under
// Waits; is a child of and is the parent of set a parent (R149).
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { api, call } from '../../api/client'
import { needsKeys } from '../../api/queries'
import type { CurrentView, MemberView } from '../../api/types'
import { invalidate, reread, useApi } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { RedactedUnder } from '../../components/RedactedUnder'
import { overRedacted, saidRedacted } from '../../lib/redacted'
import { plural } from '../../lib/format'
import { plainText } from '../../lib/markdown'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { Disclosure } from '../../ui/Disclosure'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { Select } from '../../ui/Select'
import { TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { noteUnknownMentions } from '../../lib/mentions'
import { noteWaitLoops } from '../../lib/waitLoops'
import f from '../Forms.module.css'
import tf from '../../ui/TextField.module.css'

/** A ticket's key as a person types it, upper-cased. */
export const TICKET_KEY = /^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$/

/** A question as Add wait offers it: its plain words (R283), cut at 60 characters, and whom it asks. */
function questionOption(excerpt: string, addressee: string | undefined, cut?: boolean): string {
  const words = plainText(excerpt, { cut })
  return `${words.slice(0, 60)}${words.length > 60 ? '…' : ''} (to ${addressee})`
}

/** The members a wait or an item may name, people first. */
function memberOptions(members: readonly MemberView[], me: string, empty: string) {
  const sorted = [...members].sort((a, b) => Number(a.kind === 'agent') - Number(b.kind === 'agent') || a.handle.localeCompare(b.handle))
  return [{ value: '', label: empty }, ...sorted.map((m) => ({ value: m.handle, label: m.handle === me ? `${m.handle} (you)` : m.kind === 'agent' ? `${m.handle} (agent)` : m.handle }))]
}

/** The roles some member holds. */
function roleOptions(members: readonly MemberView[], empty: string) {
  const roles = [...new Set(members.flatMap((m) => m.roles ?? []))].sort()
  return [{ value: '', label: empty }, ...roles.map((r) => ({ value: r, label: `Role ${r}` }))]
}

type WaitKind = 'ticket' | 'actor' | 'role' | 'question' | 'external'

/** Add a wait: on a ticket, a person or agent, a role, an addressed question, or an outside event. */
export function AddWaitDialog({ ticket, members, me, cur, onDone, onClose }: { ticket: string; members: readonly MemberView[]; me: string; cur: CurrentView | undefined; onDone: () => void; onClose: () => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const formId = useId()
  const [kind, setKind] = useState<WaitKind>('ticket')
  const [target, setTarget] = useState('')
  const [reason, setReason] = useState('')
  const [ref, setRef] = useState('')
  const [event, setEvent] = useState('')
  const [status, setStatus] = useState('')
  const [checked, setChecked] = useState(false)
  // A question wait needs an addressed open question of this ticket.
  const questions = (cur?.open_questions ?? []).filter((q) => !!q.addressee)
  const t = target.trim()
  const problem =
    kind === 'external'
      ? !ref.trim() || !event.trim()
        ? 'Name what the event concerns and its type.'
        : ''
      : !t
        ? 'Choose what it waits on.'
        : kind === 'ticket' && !TICKET_KEY.test(t)
          ? 'A ticket key, such as PA-13.'
          : kind === 'ticket' && t === ticket
            ? 'A ticket cannot wait on itself.'
            : ''
  const submit = useSubmit(async () => {
    setChecked(true)
    if (problem) return
    const body = {
      kind,
      ...(kind === 'external' ? { condition: { ref: ref.trim(), event: event.trim(), ...(status.trim() ? { status: status.trim() } : {}) } } : { target: t }),
      ...(reason.trim() ? { reason: reason.trim() } : {}),
      idempotency_key: idem.get(),
    }
    try {
      const out = await call(() => api.POST('/v1/tickets/{key}/waits', { params: { path: { key: ticket } }, body }))
      idem.settle()
      toast(out.existing ? 'That wait was already open.' : out.already_satisfied ? `${t} is done already: the wait is met.` : 'The wait is added.', 'success')
      invalidate(needsKeys.all)
      onDone()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    void submit.run()
  }
  return (
    <Dialog
      title="Add a wait"
      onClose={onClose}
      dirty={!!(target || reason || ref || event) && !submit.busy}
      testid="add-wait"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant="primary" busy={submit.busy} data-testid="add-wait-send">
            Add the wait
          </Button>
        </>
      }
    >
      <form id={formId} onSubmit={onSubmit} noValidate className={f.form}>
        <ProblemNotice error={submit.error} />
        <Select
          label="Waits on"
          value={kind}
          onChange={(e) => {
            setKind(e.target.value as WaitKind)
            setTarget('')
          }}
          options={[
            { value: 'ticket', label: 'A ticket' },
            { value: 'actor', label: 'A person or agent' },
            { value: 'role', label: 'A role' },
            ...(questions.length ? [{ value: 'question', label: 'A question' }] : []),
            { value: 'external', label: 'An outside event' },
          ]}
          data-testid="add-wait-kind"
        />
        {kind === 'ticket' && <TextField label="Ticket" placeholder="PA-13" value={target} onChange={(e) => setTarget(e.target.value.toUpperCase())} error={checked ? problem || undefined : undefined} data-testid="add-wait-target" />}
        {kind === 'actor' && <Select label="Person or agent" value={target} onChange={(e) => setTarget(e.target.value)} options={memberOptions(members, me, 'Choose who')} error={checked ? problem || undefined : undefined} data-testid="add-wait-target" />}
        {kind === 'role' && <Select label="Role" value={target} onChange={(e) => setTarget(e.target.value)} options={roleOptions(members, 'Choose a role')} error={checked ? problem || undefined : undefined} data-testid="add-wait-target" />}
        {kind === 'question' && (
          <Select
            label="Question"
            value={target}
            onChange={(e) => setTarget(e.target.value)}
            options={[{ value: '', label: 'Choose a question' }, ...questions.map((q) => ({ value: q.id, label: questionOption(q.excerpt, q.addressee, q.truncated) }))]}
            data-testid="add-wait-target"
          />
        )}
        {kind === 'external' && (
          <>
            <TextField label="What it concerns" hint="A commit, a build or a pull request." value={ref} onChange={(e) => setRef(e.target.value)} error={checked && !ref.trim() ? problem : undefined} data-testid="add-wait-ref" />
            <TextField label="The event" placeholder="build.finished" value={event} onChange={(e) => setEvent(e.target.value)} data-testid="add-wait-event" />
            <TextField label="Its status (optional)" placeholder="passed" value={status} onChange={(e) => setStatus(e.target.value)} />
          </>
        )}
        <TextField label="Why (optional)" maxLength={200} value={reason} onChange={(e) => setReason(e.target.value)} data-testid="add-wait-reason" />
      </form>
    </Dialog>
  )
}

/** Add an item: its words, its owner (a member or a role), and what done means. */
export function AddItemDialog({ ticket, members, me, onDone, onClose }: { ticket: string; members: readonly MemberView[]; me: string; onDone: () => void; onClose: () => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const formId = useId()
  const [text, setText] = useState('')
  const [owner, setOwner] = useState('')
  const [doneWhen, setDoneWhen] = useState('')
  const [checked, setChecked] = useState(false)
  const problem = !text.trim() ? 'Say what the item is.' : ''
  const roles = [...new Set(members.flatMap((m) => m.roles ?? []))].sort()
  const owners = [...memberOptions(members, me, 'No owner').slice(0), ...roles.map((r) => ({ value: `role:${r}`, label: `Role ${r}` }))]
  const submit = useSubmit(async () => {
    setChecked(true)
    if (problem) return
    try {
      const out = await call(() =>
        api.POST('/v1/tickets/{key}/items', {
          params: { path: { key: ticket } },
          body: { text: text.trim(), ...(owner ? { owner } : {}), ...(doneWhen.trim() ? { done_when: doneWhen.trim() } : {}), idempotency_key: idem.get() },
        }),
      )
      idem.settle()
      toast(out.existing ? 'That item was already open.' : (out.similar ?? []).length ? `The item is added; ${plural((out.similar ?? []).length, 'similar item')} open already.` : 'The item is added.', 'success')
      noteUnknownMentions(toast, out)
      invalidate(needsKeys.all)
      onDone()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  return (
    <Dialog
      title="Add an item"
      onClose={onClose}
      dirty={!!(text || doneWhen) && !submit.busy}
      testid="add-item"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant="primary" busy={submit.busy} data-testid="add-item-send">
            Add the item
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className={f.form}
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          void submit.run()
        }}
      >
        <ProblemNotice error={submit.error} />
        <TextField label="Item" maxLength={200} value={text} onChange={(e) => setText(e.target.value)} error={checked ? problem || undefined : undefined} data-testid="add-item-text" />
        <Select label="Owner" value={owner} onChange={(e) => setOwner(e.target.value)} options={owners} data-testid="add-item-owner" />
        <TextField label="Done when (optional)" maxLength={200} hint="An agent’s done needs evidence, or it shows “done · no evidence”." value={doneWhen} onChange={(e) => setDoneWhen(e.target.value)} data-testid="add-item-when" />
      </form>
    </Dialog>
  )
}

/** A step's detail: at most 4,096 bytes of UTF-8 (BAT-143). */
const DETAIL_MAX = 4096

/** What an item edit changes: only the fields that differ from the item's. */
/** A step's detail as item.update saves it (itemChanges): its trailing space dropped. */
export function savedDetail(detail: string): string {
  return detail.trim() ? detail.replace(/\s+$/, '') : ''
}

/** Whether a step's detail, as it will be saved, is over its cap in bytes (R379). */
export function detailOver(detail: string): boolean {
  return new TextEncoder().encode(savedDetail(detail)).length > DETAIL_MAX
}

export function itemChanges(was: { text: string; done_when?: string; owner?: string; detail?: string }, now: { text: string; doneWhen: string; owner: string; detail?: string }): { text?: string; done_when?: string; owner?: string; detail?: string } {
  const out: { text?: string; done_when?: string; owner?: string; detail?: string } = {}
  // A step's detail is Markdown: its trailing space is dropped, and space alone clears it (BAT-143).
  const detail = savedDetail(now.detail ?? '')
  if (now.detail !== undefined && detail !== (was.detail ?? '')) out.detail = detail
  if (now.text.trim() !== was.text) out.text = now.text.trim()
  if (now.doneWhen.trim() !== (was.done_when ?? '')) out.done_when = now.doneWhen.trim()
  if (now.owner && now.owner !== (was.owner ?? '')) out.owner = now.owner
  return out
}

/**
 * Edit an item (BAT-65): its words, what done means, and its owner, a
 * member or a role. It reads the item whole first, since a row's text may
 * be cut, and sends only what changed, against the version it read. As
 * a plan's step (BAT-143) it is "Edit the step": Step, Done when, and the
 * step's Detail folded, the house Markdown editor when opened; no owner.
 */
export function EditItemDialog({ ticket, id, members, me, step, onDone, onClose }: { ticket: string; id: string; members: readonly MemberView[]; me: string; step?: boolean; onDone: () => void; onClose: () => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const formId = useId()
  const item = useApi(`item.get:${ticket}:${id}`, () => call(() => api.GET('/v1/tickets/{key}/items/{id}', { params: { path: { key: ticket, id } } })))
  const it = item.data?.item
  const [text, setText] = useState<string>()
  const [owner, setOwner] = useState<string>()
  const [doneWhen, setDoneWhen] = useState<string>()
  const [detail, setDetail] = useState<string>()
  const [checked, setChecked] = useState(false)
  // The item read again at the same version with other words was redacted:
  // what the person has not changed follows it, and the rest is theirs.
  const began = useRef(it)
  const [redacted, setRedacted] = useState(false)
  useEffect(() => {
    const was = began.current
    began.current = it
    if (!it || it.version !== was?.version) return
    if ((text !== undefined && it.text !== was.text) || (doneWhen !== undefined && it.done_when !== was.done_when) || (detail !== undefined && it.detail !== was.detail)) setRedacted(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a read that arrives does this, never what is typed
  }, [it])
  const shownText = text ?? it?.text ?? ''
  const shownDetail = detail ?? it?.detail ?? ''
  const over = detailOver(shownDetail)
  const detailHint = useId()
  const shownOwner = owner ?? it?.owner ?? ''
  const shownWhen = doneWhen ?? it?.done_when ?? ''
  const problem = !shownText.trim() ? (step ? 'Say what the step is.' : 'Say what the item is.') : ''
  const roles = [...new Set(members.flatMap((m) => m.roles ?? []))].sort()
  // An owner is changed, never cleared: "No owner" shows only while it has none.
  const owners = [...memberOptions(members, me, 'No owner').slice(it?.owner ? 1 : 0), ...roles.map((r) => ({ value: `role:${r}`, label: `Role ${r}` }))]
  if (shownOwner && !owners.some((o) => o.value === shownOwner)) owners.push({ value: shownOwner, label: shownOwner === 'ticket:holder' ? 'The holder' : shownOwner.startsWith('role:') ? `Role ${shownOwner.slice(5)}` : shownOwner })
  const changes = it ? itemChanges(it, { text: shownText, doneWhen: shownWhen, owner: step ? '' : shownOwner, detail: step ? shownDetail : undefined }) : {}
  const submit = useSubmit(async () => {
    setChecked(true)
    if (problem || over || !it) return
    if (Object.keys(changes).length === 0) {
      onClose()
      return
    }
    try {
      const out = await call(() => api.PATCH('/v1/tickets/{key}/items/{id}', { params: { path: { key: ticket, id } }, body: { expected_version: it.version, fields: changes, idempotency_key: idem.get(), ...overRedacted(...Object.keys(changes).map((k) => (it as Record<string, unknown>)[k])) } }))
      idem.settle()
      toast(step ? 'The step is saved.' : 'The item is saved.', 'success')
      noteUnknownMentions(toast, out)
      invalidate(needsKeys.all)
      onDone()
    } catch (e) {
      idem.settle(e)
      if (!saidRedacted(e)) throw e
      setRedacted(true)
      await reread(`item.get:${ticket}:${id}`)
    }
  })
  return (
    <Dialog
      title={step ? 'Edit the step' : 'Edit the item'}
      onClose={onClose}
      dirty={Object.keys(changes).length > 0 && !submit.busy}
      testid="edit-item"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant="primary" busy={submit.busy} disabled={!it} data-testid="edit-item-send">
            {step ? 'Save the step' : 'Save the item'}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className={f.form}
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          void submit.run()
        }}
      >
        <ProblemNotice error={item.error ?? submit.error} />
        <TextField label={step ? 'Step' : 'Item'} maxLength={200} value={shownText} disabled={!it} onChange={(e) => setText(e.target.value)} error={checked ? problem || undefined : undefined} data-testid="edit-item-text" />
        {!step && <Select label="Owner" value={shownOwner} disabled={!it} onChange={(e) => setOwner(e.target.value)} options={owners} data-testid="edit-item-owner" />}
        <TextField label="Done when (optional)" maxLength={200} hint="An agent’s done needs evidence, or it shows “done · no evidence”." value={shownWhen} disabled={!it} onChange={(e) => setDoneWhen(e.target.value)} data-testid="edit-item-when" />
        {step && (
          <Disclosure summary="Detail (optional)" testid="edit-item-detail" open={checked && over ? true : undefined}>
            {/* The hint above the editor, as drawn (R379). */}
            <p id={detailHint} className={tf.hint} data-testid="edit-item-detail-hint">
              Markdown, for whoever wants the technical notes. The step above stays a plain outcome.
            </p>
            <MarkdownEditor
              apiField="item.update fields.detail"
              label="Detail"
              hideLabel
              aria-describedby={detailHint}
              value={shownDetail}
              onChange={setDetail}
              disabled={!it}
              maxBytes={DETAIL_MAX}
              rows={10}
              error={checked && over ? `At most ${DETAIL_MAX.toLocaleString('en-GB')} bytes; shorten it, or put the rest in the ticket made from the step.` : undefined}
              testId="edit-item-detail-text"
            />
          </Disclosure>
        )}
        <RedactedUnder told={redacted} />
      </form>
    </Dialog>
  )
}

type LinkKind = 'child-of' | 'parent-of' | 'blocks' | 'blocked-by' | 'duplicates' | 'relates-to' | 'supersedes' | 'external'

/** Add a link: a parent or a child, what it blocks or waits on, a duplicate, a relation, what it replaces, or a page. */
export function AddLinkDialog({ ticket, onDone, onClose }: { ticket: string; onDone: () => void; onClose: () => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const formId = useId()
  const [kind, setKind] = useState<LinkKind>('relates-to')
  const [target, setTarget] = useState('')
  const [url, setUrl] = useState('')
  const [urlKind, setUrlKind] = useState('pull_request')
  const [checked, setChecked] = useState(false)
  const t = target.trim()
  const problem =
    kind === 'external'
      ? !/^https?:\/\/\S+$/.test(url.trim())
        ? 'An http or https address.'
        : ''
      : !TICKET_KEY.test(t)
        ? 'A ticket key, such as PA-3.'
        : t === ticket
          ? 'A ticket cannot link to itself.'
          : ''
  const submit = useSubmit(async () => {
    setChecked(true)
    if (problem) return
    const body = kind === 'external' ? { kind, url: url.trim(), url_kind: urlKind as 'pull_request', idempotency_key: idem.get() } : { kind, target: t, idempotency_key: idem.get() }
    try {
      const out = await call(() => api.POST('/v1/tickets/{key}/links', { params: { path: { key: ticket } }, body }))
      idem.settle()
      toast(kind === 'blocks' || kind === 'blocked-by' ? 'The wait is added; it shows under Waits.' : kind === 'child-of' || kind === 'parent-of' ? 'The parent is set.' : 'The link is added.', 'success')
      noteWaitLoops(toast, out)
      invalidate(needsKeys.all)
      onDone()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  return (
    <Dialog
      title="Add a link"
      onClose={onClose}
      dirty={!!(target || url) && !submit.busy}
      testid="add-link"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant="primary" busy={submit.busy} data-testid="add-link-send">
            Add the link
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className={f.form}
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          void submit.run()
        }}
      >
        <ProblemNotice error={submit.error} />
        <Select
          label="This ticket"
          value={kind}
          onChange={(e) => setKind(e.target.value as LinkKind)}
          options={[
            { value: 'child-of', label: 'is a child of' },
            { value: 'parent-of', label: 'is the parent of' },
            { value: 'blocks', label: 'blocks' },
            { value: 'blocked-by', label: 'is blocked by' },
            { value: 'duplicates', label: 'duplicates' },
            { value: 'relates-to', label: 'relates to' },
            { value: 'supersedes', label: 'supersedes' },
            { value: 'external', label: 'links to a page' },
          ]}
          data-testid="add-link-kind"
        />
        {kind === 'external' ? (
          <>
            <TextField label="Address" kind="urls" placeholder="https://" value={url} onChange={(e) => setUrl(e.target.value)} error={checked ? problem || undefined : undefined} data-testid="add-link-url" />
            <Select
              label="What it is"
              value={urlKind}
              onChange={(e) => setUrlKind(e.target.value)}
              options={[
                { value: 'pull_request', label: 'A pull request' },
                { value: 'commit', label: 'A commit' },
                { value: 'branch', label: 'A branch' },
                { value: 'build', label: 'A build' },
                { value: 'ci_run', label: 'A CI run' },
              ]}
            />
          </>
        ) : (
          <TextField label="Ticket" placeholder="PA-3" value={target} onChange={(e) => setTarget(e.target.value.toUpperCase())} error={checked ? problem || undefined : undefined} data-testid="add-link-target" />
        )}
        {(kind === 'blocks' || kind === 'blocked-by') && <p className={f.muted}>Blocks and is blocked by add a wait, which shows under Waits.</p>}
      </form>
    </Dialog>
  )
}
