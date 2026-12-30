// Merge and unmerge on the ticket page (find step, R425 option B; design
// work find, 1280-block-B and 1280-dup-B). Mark as duplicate of… in the
// Similar section's head opens MergeDialog, in AddDialogs' pattern: the
// ticket it goes into (a Similar row, or another by key), what moves, an
// optional reason and one primary action (R92); it calls
// ticket.mark_duplicate at the version read. A Check row's merged line
// names the other ticket in target, which MergeDialog takes as `of`.
// Each refusal reads in plain words, one sentence per code, naming the
// ticket refused, which what moves then names no more (R453);
// duplicate_state_missing's Open Config, for an admin, carries the
// refusal's prepared change to Config's workflow card (lib/prepared).
// A duplicate's page carries DuplicateBanner across its top, in the
// archived workspace's style (components/Archived.tsx): which ticket it
// went into, who merged it and when, what is there now, and Unmerge…, the
// move from duplicate back to an open state with a reason, in UndoDialog.
// Unmerges go in the reverse order of the merges (R437): a refusal says
// so, naming the ticket to unmerge first.
import { useId, useState } from 'react'
import { Link } from 'react-router'
import { api, call, type ProblemDoc } from '../../api/client'
import { needsKeys } from '../../api/queries'
import type { Config, FeedEvent } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice, problemOf } from '../../components/ProblemNotice'
import { Copy } from '../../icons'
import { actorShort, ago } from '../../lib/format'
import { preparedOf, preparedState } from '../../lib/prepared'
import { conflictText } from '../../lib/problem'
import type { ShownRow } from '../../lib/similar'
import { noteWaitLoops } from '../../lib/waitLoops'
import { stateLabel } from '../../lib/workflow'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Button, ButtonLink } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { Select } from '../../ui/Select'
import { TextArea, TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { TICKET_KEY } from './AddDialogs'
import { UndoDialog } from './UndoDialog'
import f from '../Forms.module.css'
import s from './Merge.module.css'

/** The state a merge moves a ticket into. */
export const DUPLICATE = 'duplicate'
/** A merge's reason, at most (ticket.mark_duplicate). */
export const MERGE_REASON_MAX = 200
/** The Select's choice for a ticket named by key. */
const OTHER = '_other'

/**
 * The open state an unmerge moves a duplicate into: an edge out of
 * duplicate into a state that is neither done nor closed, ready first.
 */
export function unmergeTo(cfg: Config | undefined): string | undefined {
  const wf = cfg?.workflow
  if (!wf) return undefined
  const open = (name: string) => {
    const c = wf.states?.find((st) => st.name === name)?.category
    return !!c && c !== 'done' && c !== 'closed'
  }
  const to = (wf.transitions ?? []).filter((e) => e.from?.includes(DUPLICATE) && open(e.to)).map((e) => e.to)
  return to.includes('ready') ? 'ready' : to[0]
}

/**
 * Whether a ticket may be merged, so its page offers Mark as duplicate of…:
 * an open one, never an arc or a design document (R414).
 */
export function mergeable(t: { type: string; category?: string }, cfg: Config | undefined): boolean {
  if (t.category === 'done' || t.category === 'closed') return false
  return t.type !== (cfg?.arc_type || 'arc') && t.type !== (cfg?.design_type || 'design')
}

/** The merge that made key a duplicate: the latest ticket.merged on it in its history. */
export function mergedEvent(events: readonly FeedEvent[], key: string): FeedEvent | undefined {
  for (let i = events.length - 1; i >= 0; i--) {
    const e = events[i]!
    if (e.type === 'ticket.merged' && e.object === key) return e
  }
  return undefined
}

/**
 * A refusal of ticket.mark_duplicate in plain words, one sentence per code
 * it lists (and a stale version): what stopped ticket going into of, and
 * what to do. undefined for any other code, which reads in the API's words.
 * Agents alone meet merge_not_allowed, open_question_to_person and the
 * claim codes; they read in words too.
 */
export function mergeRefusalWords(p: ProblemDoc, ticket: string, of: string, ws: string, admin?: boolean): string | undefined {
  switch (p.code) {
    case 'duplicate_state_missing':
      return `${ws}'s workflow has no duplicate state, so ${ticket} cannot be merged. ${admin ? 'Add the duplicate state, with the move back to ready that unmerges, on Config.' : `Ask an admin of ${ws} to add the duplicate state, with the move back to ready that unmerges, on Config.`}`
    case 'invalid_reference':
      return `${ticket} can’t go into ${of}: ${ws} has no such ticket, or ${of} sits under ${ticket}. Pick another open ticket.`
    case 'duplicate_of_closed':
      return `${of} is done or closed, so nothing is merged into it. Pick an open ticket, or reopen ${of} first.`
    case 'merge_kind':
      return `${ticket} or ${of} is a project or a design document, and those are never merged. Link the two with “relates to” instead.`
    case 'dependency_cycle':
      return `Merging ${ticket} into ${of} would close a loop of waits or links back to ${of}. Pick another ticket, or first remove the wait or link that closes it.`
    case 'too_many_waits':
      return `The merge would give ${of} more open waits than a ticket may have. Close some of them first, or pick another ticket.`
    case 'too_many_items':
      return `The merge would give ${of} more open items than a ticket may have. Close or drop some of them first, or pick another ticket.`
    case 'too_many_links':
      return `The merge would give ${of} more links than a ticket may have. Remove some of them first, or pick another ticket.`
    case 'ticket_closed':
      return `${ticket} is done or closed already, and only an open ticket is merged.`
    case 'merge_not_allowed':
      return `Agents may not merge tickets in ${ws}, so ${ticket} stays as it is. A person merges it here.`
    case 'open_question_to_person':
      return `${ticket} has an open question for a person, which a merge would close, so an agent may not merge it. A person merges it here.`
    case 'claim_required':
      return `Merging ${ticket} needs your claim on it. Claim it first, then merge it.`
    case 'not_holder':
      return `Another session holds the claim on ${ticket}, so it stays as it is. Merge it once the claim is released.`
    case 'claim_lost':
      return `Your claim on ${ticket} was taken over, so it stays as it is. Read the ticket again before you merge it.`
    case 'claim_expired':
      return `Your claim on ${ticket} ran out, so it stays as it is. Claim it again, then merge it.`
    case 'version_conflict':
      return `${conflictText(ticket, p)} Reload the page, then merge it again.`
    default:
      return undefined
  }
}

export interface MergeDialogProps {
  /** The duplicate. */
  ticket: string
  /** Its version as read. */
  version: number
  ws: string
  /** The Similar section's rows: the tickets it may go into. */
  rows?: readonly ShownRow[]
  /** The ticket it goes into, chosen already (a Check row's target). */
  of?: string
  /** An admin of ws, who may add the duplicate state on Config. */
  admin?: boolean
  onDone: () => void
  onClose: () => void
}

export function MergeDialog({ ticket, version, ws, rows = [], of: preset, admin, onDone, onClose }: MergeDialogProps) {
  const toast = useToast()
  const idem = useIdemKey()
  const formId = useId()
  // Arcs and design documents are never merged, either way round (R414).
  const keys = rows.filter((r) => !r.kind || r.kind === 'ticket').map((r) => ({ value: r.key, label: `${r.key} ${r.title}` }))
  if (preset && !keys.some((k) => k.value === preset)) keys.unshift({ value: preset, label: preset })
  const [pick, setPick] = useState(preset ?? keys[0]?.value ?? OTHER)
  const [other, setOther] = useState('')
  const [reason, setReason] = useState('')
  const [checked, setChecked] = useState(false)
  // The ticket the last refusal was of: its words name it, and what moves no longer does.
  const [refusedOf, setRefusedOf] = useState('')
  const of = (pick === OTHER ? other : pick).trim().toUpperCase()
  const problem = !TICKET_KEY.test(of) ? 'A ticket key, such as PA-4.' : of === ticket ? 'A ticket cannot be a duplicate of itself.' : ''
  const submit = useSubmit(async () => {
    setChecked(true)
    if (problem) return
    try {
      const out = await call(() =>
        api.POST('/v1/tickets/{key}/duplicate', {
          params: { path: { key: ticket } },
          body: { of, expected_version: version, ...(reason.trim() ? { reason: reason.trim() } : {}), idempotency_key: idem.get() },
        }),
      )
      idem.settle()
      toast(`${ticket} is merged into ${out.of}.`, 'success')
      noteWaitLoops(toast, out)
      invalidate(needsKeys.all)
      onDone()
    } catch (e) {
      idem.settle(e)
      setRefusedOf(of)
      throw e
    }
  })
  const refusal = submit.error ? problemOf(submit.error) : undefined
  const code = refusal?.code
  // The refusal's prepared change, which Open Config carries to the workflow card.
  const prepared = code === 'duplicate_state_missing' ? preparedOf(refusal!, ws) : undefined
  const into = of && !problem && !(refusal && of === refusedOf) ? of : 'the other ticket'
  return (
    <Dialog
      title={`Mark ${ticket} as a duplicate`}
      onClose={onClose}
      // The reason alone: a ticket picked is no text, and a refusal's Open Config is a link that leaves.
      dirty={reason.trim() !== '' && !submit.busy}
      testid="merge"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant="primary" busy={submit.busy} data-testid="merge-send">
            Mark as duplicate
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
        <ProblemNotice
          error={submit.error}
          brief={refusal ? mergeRefusalWords(refusal, ticket, refusedOf, ws, admin) : undefined}
          action={
            code === 'duplicate_state_missing' && admin ? (
              <ButtonLink size="sm" to={`/w/${ws}/admin/config#workflow`} state={prepared ? preparedState(prepared) : undefined} data-testid="merge-open-config">
                Open Config
              </ButtonLink>
            ) : undefined
          }
        />
        <Select
          label="Duplicate of"
          value={pick}
          onChange={(e) => setPick(e.target.value)}
          options={[...keys, { value: OTHER, label: 'Another ticket…' }]}
          error={checked && pick !== OTHER ? problem || undefined : undefined}
          data-testid="merge-of"
        />
        {pick === OTHER && (
          <TextField label="Ticket" placeholder="PA-4" value={other} onChange={(e) => setOther(e.target.value.toUpperCase())} error={checked ? problem || undefined : undefined} data-testid="merge-other" />
        )}
        <div className={s.moves} data-testid="merge-what">
          <p>
            {ticket}’s waits, items, decisions and children move to {into}, and what waits on {ticket} waits on {into}. Its open questions close, listed in a note on {into}. {ticket} moves to duplicate.
          </p>
          <p className={f.muted}>Unmerge… on {ticket} returns what the merge moved, unless it has changed since.</p>
        </div>
        <TextArea label="Why is it a duplicate?" name="reason" rows={2} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={MERGE_REASON_MAX} hint="Optional. It is kept with the merge." data-testid="merge-reason" />
      </form>
    </Dialog>
  )
}

export interface DuplicateBannerProps {
  /** The duplicate. */
  ticket: string
  /** The ticket it went into. */
  of: string
  version: number
  /** The ticket's history: the merge's who and when. */
  events: readonly FeedEvent[]
  now: number
  cfg?: Config
  canWrite: boolean
  onDone: () => void
}

/**
 * A duplicate's banner across the top of its page (R425 option B, 6c):
 * "PA-5 is a duplicate of PA-4: merged by impl-1 just now. Its waits,
 * items and links are on PA-4 now.", with Unmerge… for a writer.
 */
export function DuplicateBanner({ ticket, of, version, events, now, cfg, canWrite, onDone }: DuplicateBannerProps) {
  const [open, setOpen] = useState(false)
  const merged = mergedEvent(events, ticket)
  const to = unmergeTo(cfg)
  return (
    <div className={s.banner} data-testid="duplicate-banner">
      <Copy size={16} className={s.icon} />
      <span className={s.words}>
        <b>
          {ticket} is a duplicate of <Link to={`/t/${of}`}>{of}</Link>
        </b>
        {merged ? `: merged by ${actorShort(merged.actor)} ${ago(merged.at, now)}.` : '.'} Its waits, items and links are on {of} now.
      </span>
      {canWrite && to && (
        <Button size="sm" onClick={() => setOpen(true)} data-testid="unmerge">
          Unmerge…
        </Button>
      )}
      {open && to && (
        <UnmergeDialog
          ticket={ticket}
          of={of}
          to={to}
          toLabel={stateLabel(cfg, to)}
          version={version}
          onDone={() => {
            setOpen(false)
            onDone()
          }}
          onClose={() => setOpen(false)}
        />
      )}
    </div>
  )
}

export interface UnmergeDialogProps {
  /** The duplicate. */
  ticket: string
  /** The ticket it went into. */
  of: string
  /** The open state it moves to (unmergeTo). */
  to: string
  /** That state as people read it (stateLabel). */
  toLabel: string
  /** Its version as read. */
  version: number
  onDone: () => void
  onClose: () => void
}

/**
 * Unmerge…'s dialog, from a duplicate's banner or a merged Check row's
 * Undo…: the move from duplicate back to an open state, named by its label,
 * with its required reason (R413.3), at the version read.
 */
export function UnmergeDialog({ ticket, of, to, toLabel, version, onDone, onClose }: UnmergeDialogProps) {
  const toast = useToast()
  return (
    <UndoDialog
      title={`Unmerge ${ticket}`}
      subject={`${ticket}, a duplicate of ${of}`}
      what={`${ticket} moves to ${toLabel}. What the merge moved to ${of} comes back, unless it has changed since; the questions it closed stay closed, and a note on ${ticket} lists what stays on ${of}.`}
      reasonLabel="Why unmerge it?"
      keptWith="the move"
      keep="Keep it merged"
      act="Unmerge"
      testid="unmerge-dialog"
      onSend={async (reason, idempotencyKey) => {
        const out = await call(() =>
          api.POST('/v1/tickets/{key}/transition', { params: { path: { key: ticket } }, body: { to, reason, expected_version: version, idempotency_key: idempotencyKey } }),
        )
        toast(`${ticket} is unmerged from ${of}.`, 'success')
        noteWaitLoops(toast, out)
        invalidate(needsKeys.all)
        onDone()
      }}
      onClose={onClose}
    />
  )
}
