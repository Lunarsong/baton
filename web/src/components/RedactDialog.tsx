// Redact… (slice 4 plan, sections 4 and 6; D6; rulings 10 and 37;
// lint.html view 3), for a workspace's admins: the plan first
// (redaction.plan, a read), every place the text or file is kept by count and
// name, never the text itself; the other places holding the same words,
// rows and events, each a check box to add, but an event of an object no
// redaction changes (a lint rule, the config, a member) whose current value
// still holds them, whose box stays off until the object is edited (R165);
// and the older events holding
// what a field held before (R160), each with its place and the start of
// that earlier value so the admin can tell it, a check box to tick, and
// "Only the earlier values", which leaves the field's text now as it is;
// then a reason, which becomes the marker, and the
// word "redact" typed to confirm. Its one button takes the danger's words
// and names what it does. Applying is one command; done says what now reads
// as the marker; a text changed after the plan was read refuses
// (version_conflict) and nothing is redacted. A file's redaction removes its
// bytes and thumbnail and makes its name and metadata the marker; the notes
// and decision pictures that show it keep their text and show "Redacted" in
// its place. Where the old text may still be, in the database's own files and
// in copies made before, it says before Redact and after (OldText; BAT-32).
import { useEffect, useState } from 'react'
import { api, ApiError, call } from '../api/client'
import type { components } from '../api/schema'
import { invalidate } from '../api/useApi'
import { plural } from '../lib/format'
import { guard } from '../lib/guard'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useMe } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { Checkbox } from '../ui/Check'
import { Dialog } from '../ui/Dialog'
import { TextField } from '../ui/TextField'
import { lintKeepsBefore, oldTextBefore, StillHeld } from './OldText'
import { ProblemNotice } from './ProblemNotice'
import s from './RedactDialog.module.css'

export type RedactionTarget = components['schemas']['RedactionTarget']
type Plan = components['schemas']['RedactionPlanOut']
type Place = components['schemas']['RedactionPlace']
type Counts = components['schemas']['RedactionCounts']
type Occurrence = components['schemas']['RedactionOccurrence']

/** The word typed to confirm. */
export const CONFIRM_WORD = 'redact'

/**
 * An object no redaction changes, and its field, as its admin edits it: an
 * event of it waits, unticked, until the object no longer holds the words
 * (R165). A rule or allowed text is one while active; once removed, its
 * fields are targets of their own (R167). Each goes by the rule it is or
 * passes where the plan gives that, as no page shows its id.
 */
export function holdName(h: components['schemas']['RedactionHold'], rule?: string): string {
  switch (h.object) {
    case 'lint_rule':
      return `lint rule ${rule ?? h.id}’s ${h.field}`
    case 'lint_allow':
      return `${rule ? 'that allowed text' : `allowed text ${h.id}`}${h.field === 'pattern' ? '' : `’s ${h.field}`}`
    case 'config':
      return `${h.id}’s config`
    case 'member':
      return `member ${h.id}’s ${h.field}`
  }
}

/** A field's name in words: "reason" for a template's retire_reason. */
export function fieldName(field: string): string {
  return field === 'retire_reason' ? 'reason' : field.replace(/_/g, ' ')
}

/**
 * A place in words, after its ticket where it is on one. A template, lint rule
 * or allowed text is a place only once retired or removed, since no operation
 * changes it then (R167): "the retired template’s reason", "the removed lint
 * rule partner-name’s pattern" (R167-G3), "a removed allowed text for the rule
 * email". An agent's request goes by its key: "request PA-P3: an allowed text
 * for the rule email". Any other object is named with its field, as
 * "PA-7 entry body".
 */
export function placeName({ object, field = '', ticket, rule }: { object: string; field?: string; ticket?: string; rule?: string }): string {
  const f = fieldName(field)
  const allowed = `allowed text${rule ? ` for the rule ${rule}` : ''}`
  switch (object) {
    case 'template':
      return `the retired template’s ${f}`
    case 'lint_rule':
      return `the removed lint rule${rule ? ` ${rule}` : ''}’s ${f}`
    case 'lint_allow':
      return field === 'pattern' ? `a removed ${allowed}` : `the ${f} of a removed ${allowed}`
    case 'proposal':
      return `request${ticket ? ` ${ticket}` : ''}: ${rule && field === 'body.pattern' ? `an ${allowed}` : rule && field === 'body.reason' ? 'the allowed text’s reason' : `its ${f}`}`
  }
  return [ticket, object, field].filter(Boolean).join(' ')
}

const heldObjects = new Set(['template', 'lint_rule', 'lint_allow'])
const openSaid = guard('ui_redact_open_request', 'a request that still waits is offered without saying that it can then only be denied')

/**
 * A redaction's other occurrence in words: a row, by its place; an event
 * of a retired or removed object, by that object; an event of any other
 * object, or of an active rule or allowed text that names what to edit
 * first, by its object and field. A request still open says what becomes of it.
 */
export function occurrenceName(o: Pick<Occurrence, 'object' | 'field' | 'ticket' | 'rule' | 'open' | 'seq'> & { edit_first?: readonly unknown[] | null }): string {
  if (!o.seq) return `${placeName(o)}${o.open && !openSaid.off() ? ', still open: once redacted it can only be denied' : ''}`
  if (heldObjects.has(o.object) && !o.edit_first?.length) return `an event of ${placeName(o)}`
  if (o.object === 'proposal') return `an event of request ${o.ticket ?? ''}, ${fieldName(o.field)}`
  if (o.object === 'lint_allow' && o.rule) return `an event of an allowed text for the rule ${o.rule}, ${fieldName(o.field)}`
  return `${o.ticket ? `${o.ticket} ` : ''}an event of its ${objectWord(o.object)}, ${fieldName(o.field)}`
}

/** An object's kind as the pages call it. */
const objectWord = (object: string) => ({ proposal: 'request', lint_allow: 'allowed text' })[object] ?? object.replace(/_/g, ' ')

/**
 * Each other place's whole line: what it is, which characters of a longer text
 * (a rule's or an allowed text's own pattern is redacted whole), what goes with
 * it or has to be edited first. Lines that would read the same are numbered.
 */
export function occurrenceLines(os: readonly Occurrence[]): string[] {
  const whole = (o: Occurrence) => !o.seq && ((heldObjects.has(o.object) && o.field === 'pattern') || (!!o.rule && o.field === 'body.pattern'))
  const lines = os.map((o) =>
    [
      `${occurrenceName(o)}${o.span && !whole(o) ? `, characters ${o.span[0]} to ${o.span[1]}` : ''}`,
      o.seq && o.needs?.length && `with ${o.needs.map((n) => `its ${objectWord(n.object)}’s ${n.field}`).join(', ')}, which still holds the words`,
      o.edit_first?.length && `${o.edit_first.map((h) => holdName(h, o.rule)).join(', ')} still holds the words, which no redaction changes: ${holdFix(o.edit_first)}`,
    ]
      .filter(Boolean)
      .join('; '),
  )
  return lines.map((l, i) => (lines.filter((x) => x === l).length > 1 ? `${l} (${lines.slice(0, i + 1).filter((x) => x === l).length})` : l))
}

/** What takes the words out of the held objects: an active rule or allowed text is edited or removed. */
export function holdFix(holds: readonly components['schemas']['RedactionHold'][]): string {
  return holds.some((h) => h.object === 'lint_rule' || h.object === 'lint_allow') ? 'edit or remove it first' : 'edit it first'
}

/** The plan's places, grouped and counted in words: "3 events", "1 stored reply, emptied". */
export function placeLines(places: readonly Place[], counts: Counts): { n: number; what: string; where: string }[] {
  const by = new Map<string, Place[]>()
  for (const p of places) by.set(p.kind, [...(by.get(p.kind) ?? []), p])
  const words: Record<Place['kind'], [string, string]> = {
    row: ['place it is kept', 'places it is kept'],
    event: ['event', 'events'],
    copy: ['decision entry copied from an answer', 'decision entries copied from an answer'],
    response: ['stored reply to a retried request, emptied', 'stored replies to retried requests, emptied'],
    file: ['file whose bytes go', 'files whose bytes go'],
    thumbnail: ['thumbnail', 'thumbnails'],
  }
  const total: Partial<Record<Place['kind'], number>> = { row: counts.rows, event: counts.events, copy: counts.copies, response: counts.responses, file: counts.files }
  const out: { n: number; what: string; where: string }[] = []
  for (const kind of ['row', 'event', 'copy', 'response', 'file', 'thumbnail'] as const) {
    const ps = by.get(kind) ?? []
    const n = Math.max(total[kind] ?? 0, ps.length)
    if (n === 0) continue
    const where = ps
      .slice(0, 4)
      .map((p) => (p.object ? placeName({ ...p, object: p.object }) : (p.ticket ?? '')))
      .join('; ')
    out.push({ n, what: n === 1 ? words[kind][0] : words[kind][1], where })
  }
  if (counts.pictures > 0) out.push({ n: counts.pictures, what: counts.pictures === 1 ? 'decision picture, which shows “Redacted” in its place' : 'decision pictures, which show “Redacted” in their places', where: '' })
  return out
}

export interface RedactDialogProps {
  ws: string
  /** What to redact: a field of an object, or a file. */
  targets: RedactionTarget[]
  /** The title's subject: "PA-9's note", "Screenshot 09:02.png". */
  subject: string
  /** What the target is, in a sentence under the title. */
  about?: string
  onClose: () => void
  onDone?: () => void
}

export function RedactDialog({ ws, targets: first, subject, about, onClose, onDone }: RedactDialogProps) {
  const me = useMe()
  const [plan, setPlan] = useState<Plan>()
  const [planError, setPlanError] = useState<unknown>()
  const [also, setAlso] = useState<Set<number>>(new Set())
  const [earlier, setEarlier] = useState<Set<number>>(new Set())
  const [onlyEarlier, setOnlyEarlier] = useState(false)
  const [reason, setReason] = useState('')
  const [typed, setTyped] = useState('')
  const [done, setDone] = useState<components['schemas']['RedactionAck']>()
  const idem = useIdemKey()
  const file = first.some((t) => t.object === 'attachment')

  async function read() {
    setPlan(undefined)
    setPlanError(undefined)
    try {
      setPlan(await call(() => api.POST('/v1/workspaces/{ws}/redactions/plan', { params: { path: { ws } }, body: { targets: first } })))
    } catch (e) {
      setPlanError(e)
    }
  }
  useEffect(() => {
    void read()
    // The plan is read once, and again on request.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // A ticked occurrence in a row is another target; one in an event's
  // payload, and a ticked earlier value, is an event the apply makes the
  // marker (R160). An event whose object's row still holds the words goes
  // with that row's fields, its needs, so the event never reads the marker
  // while the row keeps them.
  const ticked = (plan?.occurrences ?? []).filter((_, i) => also.has(i))
  const named = new Set(first.map((t) => `${t.object}|${t.id}|${t.field}`))
  const extra: RedactionTarget[] = []
  for (const t of [...ticked.filter((o) => !o.seq), ...ticked.flatMap((o) => (o.seq ? (o.needs ?? []) : []))]) {
    const k = `${t.object}|${t.id}|${t.field}`
    if (named.has(k)) continue
    named.add(k)
    extra.push({ object: t.object as RedactionTarget['object'], id: t.id, field: t.field })
  }
  // The other places and earlier values that stay: those not ticked, but for a row that goes with a ticked event.
  const left = plan ? plan.occurrences_count - (plan.occurrences ?? []).filter((o, i) => also.has(i) || (!o.seq && named.has(`${o.object}|${o.id}|${o.field}`))).length + plan.earlier_count - earlier.size : 0
  const events = [...new Set([...ticked.filter((o) => !!o.seq).map((o) => o.seq!), ...earlier])]
  // Only the earlier values: each of the dialog's own targets with one of
  // its earlier values ticked leaves its text now as it is; the others are
  // left out (R160's B1-Q1).
  const ownTicked = new Set((plan?.earlier ?? []).filter((e) => earlier.has(e.seq)).map((e) => e.target))
  const own = onlyEarlier ? first.flatMap((t, i) => (ownTicked.has(i) ? [{ ...t, earlier_only: true }] : [])) : first
  const targets = [...own, ...extra]
  const places = targets.filter((t) => !('earlier_only' in t && t.earlier_only)).length + events.length
  const apply = useSubmit(async () => {
    if (!plan) return
    try {
      const r = await call(() => api.POST('/v1/workspaces/{ws}/redactions', { params: { path: { ws } }, body: { targets, reason: reason.trim(), as_of_seq: plan.as_of_seq, idempotency_key: idem.get(), ...(events.length ? { events } : {}) } }))
      idem.settle()
      setDone(r.redaction)
      invalidate(`workspace.storage:${ws}`)
      onDone?.()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  const conflict = apply.error instanceof ApiError && apply.error.code === 'version_conflict'
  const ready = !!plan && targets.length > 0 && places > 0 && reason.trim() !== '' && typed.trim().toLowerCase() === CONFIRM_WORD && !apply.busy
  const action = file ? 'Redact the file' : `Redact ${plural(places, 'place')}`
  const marker = `redacted by ${me.person.handle}, ${new Date().toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}: ${reason.trim() || '…'}`

  if (done) {
    return (
      <Dialog title="Redacted" onClose={onClose} wide testid="redact-dialog" footer={<Button onClick={onClose}>Close</Button>}>
        <Alert tone="success" testid="redact-done">
          <p>
            <b>
              {plural(places, 'place now reads', 'places now read')} “{done.marker}”.
            </b>
          </p>
          <p>
            {[plural(done.counts.rows, 'row'), plural(done.counts.events, 'event'), done.counts.copies ? plural(done.counts.copies, 'decision entry', 'decision entries') : '', done.counts.responses ? plural(done.counts.responses, 'stored reply', 'stored replies') : '', done.counts.files ? plural(done.counts.files, 'file') : '']
              .filter(Boolean)
              .join(', ')}
            . The record still verifies.
          </p>
        </Alert>
        <StillHeld ws={ws} left={left} keeps={done} allowed={(done.lint_allow_count ?? 0) > 0 || (plan?.occurrences ?? []).some((o) => !!o.rule && (o.object === 'lint_allow' || o.object === 'proposal'))} old={done.old_text} runsServer={!!me.person.operator} onLeave={onClose} />
      </Dialog>
    )
  }

  return (
    <Dialog
      title={`Redact ${file ? subject : `from ${subject}`}?`}
      onClose={onClose}
      wide
      dirty={(!!reason || !!typed) && !apply.busy}
      testid="redact-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel disabled={apply.busy}>
            Cancel
          </Button>
          {conflict ? (
            <Button
              onClick={() => {
                apply.setError(undefined)
                void read()
              }}
            >
              Read the plan again
            </Button>
          ) : (
            <Button variant="danger" disabled={!ready} busy={apply.busy} onClick={() => void apply.run()} data-testid="redact-apply">
              {action}
            </Button>
          )}
        </>
      }
    >
      {about && <p className={s.target}>{about}</p>}
      {file && <p className={s.target}>Its bytes and its thumbnail go, and its name and metadata read as the marker. Its size and hash stay, so the record still verifies and the same bytes can’t be attached again. The notes and decision pictures that show it keep their text and show “Redacted” in its place.</p>}
      {conflict ? (
        <Alert tone="danger" testid="redact-conflict">
          <p>
            <b>The text changed after this plan was read.</b> Nothing was redacted.
          </p>
          <p>Read the plan again, check the places, then redact.</p>
        </Alert>
      ) : (
        <ProblemNotice error={apply.error} />
      )}
      <ProblemNotice error={planError} title="The plan could not be read." />
      {apply.busy && (
        <p className={s.applying} role="status">
          Redacting {plural(places, 'place')}…
        </p>
      )}
      {!plan && !planError && <p className={s.muted}>Reading every place it is kept…</p>}
      {plan && (
        <>
          <h3 className={s.sub}>Where it is kept</h3>
          <ul className={s.places} data-testid="redact-places">
            {placeLines(plan.places ?? [], plan.counts).map((l, i) => (
              <li key={i}>
                <span className={s.n}>{l.n}</span>
                <span className={s.w}>
                  <b>{l.what}</b>
                  {l.where ? `: ${l.where}` : ''}
                </span>
              </li>
            ))}
          </ul>
          {(plan.observers ?? []).length > 0 && (
            <p className={s.observers} data-testid="redact-observers">
              It leaves {(plan.observers ?? []).map((o) => o.split(':')[0].replace(/^similar$/, 'similar tickets')).join(' and ')} at the same time.
            </p>
          )}
          {(plan.earlier ?? []).length > 0 && (
            <>
              <h3 className={s.sub}>What it held before</h3>
              <div className={s.also} data-testid="redact-earlier">
                {(plan.earlier ?? []).map((e) => (
                  <Checkbox
                    key={e.seq}
                    label={`${e.type}, ${new Date(e.at).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}, its ${e.place}: “${e.excerpt}”`}
                    checked={earlier.has(e.seq)}
                    onChange={(ev) =>
                      setEarlier((cur) => {
                        const next = new Set(cur)
                        if (ev.target.checked) next.add(e.seq)
                        else next.delete(e.seq)
                        return next
                      })
                    }
                  />
                ))}
                {plan.earlier_count > (plan.earlier ?? []).length && <p className={s.muted}>And {plan.earlier_count - (plan.earlier ?? []).length} more events.</p>}
                <Checkbox
                  label="Only the earlier values: leave what it says now as it is"
                  checked={onlyEarlier}
                  onChange={(ev) => setOnlyEarlier(ev.target.checked)}
                  data-testid="redact-only-earlier"
                />
                {onlyEarlier && <p className={s.muted}>What it says now stays; only the events ticked above change.</p>}
              </div>
            </>
          )}
          {(plan.occurrences ?? []).length > 0 && (
            <>
              <h3 className={s.sub}>The same words elsewhere</h3>
              <div className={s.also}>
                {occurrenceLines(plan.occurrences ?? []).map((line, i) => (
                  <Checkbox
                    key={i}
                    label={line}
                    disabled={!!plan.occurrences?.[i]?.edit_first?.length}
                    checked={also.has(i)}
                    onChange={(e) =>
                      setAlso((cur) => {
                        const next = new Set(cur)
                        if (e.target.checked) next.add(i)
                        else next.delete(i)
                        return next
                      })
                    }
                  />
                ))}
                {plan.occurrences_count > (plan.occurrences ?? []).length && <p className={s.muted}>And {plan.occurrences_count - (plan.occurrences ?? []).length} more places.</p>}
              </div>
            </>
          )}
          {lintKeepsBefore(plan) && (
            <p className={s.observers} data-testid="redact-lint">
              {lintKeepsBefore(plan)}
            </p>
          )}
          <div className={s.fields}>
            <TextField label="Why" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} hint={`In place of the words: ${marker}`} data-testid="redact-reason" />
            <div className={s.reach}>
              <p data-testid="redact-old-text">{oldTextBefore(plan.old_text.state, !!me.person.operator)}</p>
              <p>Baton can’t reach anyone who has already read it, or a browser’s own copy of a file it showed.</p>
            </div>
            <TextField label={`Type ${CONFIRM_WORD} to confirm`} value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" spellCheck={false} data-testid="redact-confirm" />
          </div>
        </>
      )}
    </Dialog>
  )
}
