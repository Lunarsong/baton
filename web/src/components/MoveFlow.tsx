// A move, as the board's drop, the move picker (m) and the ticket page's
// buttons run it (plan section 6): the server decides. Missing fields open
// a dialog that asks for exactly those fields, typed from the config, and
// resends; transition_not_allowed shows the allowed targets; a version
// conflict refreshes and says who changed the ticket, in the dialog when it
// holds typed text, which stays (lib/moveConflict); open waits (409
// blocked) list each wait and offer the recorded confirmation. A refusal
// cut to its 1.5 KB envelope lists only the fields or moves that fit, so
// the dialog then takes them from ticket.get's next_transitions, which
// lists every one, or says how many more there are (finding budgets-07).
// Slice 2a: a required summary field (summary.goal into ready) or a
// summary edit the edge requires is asked for in the same dialog and sent
// as the move's summary edit, with the summary's own version; a move that
// needs a hand-off first says so and opens the composer; open findings and
// questions (409 blocked) are listed with who may close them, and only
// open waits offer the recorded confirmation. Slice 2b: a decision wait
// links its decision, whose page has the card to answer it. A column at its WIP limit
// (409 wip_limit_reached) lists the tickets in it and offers the human the
// recorded confirmation to move past it (design 4.2).
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call, type ProblemDoc } from '../api/client'
import { getSummary, needsKeys, useDecisionQueue } from '../api/queries'
import { invalidate, wrote } from '../api/useApi'
import { wsOfTicket } from '../lib/current'
import { andWords } from '../lib/decisions'
import type { Config, Target, TicketTransitionOut, TicketView } from '../api/types'
import { useToast } from '../ui/Toast'
import { noteAnswer } from '../lib/answerNotices'
import { fieldLabel, plural } from '../lib/format'
import { guard } from '../lib/guard'
import { moveConflict, type MoveConflict } from '../lib/moveConflict'
import { allowedOf, allowedText, omittedOf, pendingText, violationText } from '../lib/problem'
import { categoryOf, checkInputs, configTargets, dialogParts, emptyInput, missingFields, moveExtra, movedText, moveName, needsFromNext, oneOfWords, stateLabel, summaryLabel, summarySpec, type FieldInput as Value, type FieldSpec } from '../lib/workflow'
import { CategoryShape } from '../icons'
import { Alert } from '../ui/Alert'
import { Button, ButtonLink } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { Picker } from '../ui/Picker'
import { TextArea } from '../ui/TextField'
import { FieldInput } from './FieldInputs'
import { ProblemNotice, violationLabel } from './ProblemNotice'
import { RedactedUnder } from './RedactedUnder'
import { ReviewSheet } from './ReviewSheet'
import { asksOf, type Ask } from './StillToDo'
import { useSession } from '../session'
import { OthersInMove } from '../pages/ticket/Handoff'
import type { ReviewDone, ReviewOpen, ReviewOutcome } from './ReviewStep'
import { UNREAD, viewerMoves, type Approval } from '../lib/approvalCall'
import { marked, overRedacted, saidRedacted, useOnRedaction } from '../lib/redacted'
import { dropAction, type ReviewFrom } from '../lib/review'
import { reviewConfirmable } from '../lib/approvals'
import s from './MoveFlow.module.css'

const formRedacted = guard('ui_move_form_redacted', 'a move’s form goes on showing words a redaction took out of the summary, and what was typed in it is lost when the redaction has the move refused')
const conflictKept = guard('ui_move_conflict_kept', 'a move refused because the ticket changed closes its dialog, and what was typed in it is lost')

export interface MoveSubject {
  key: string
  version: number
  /** The ticket's state now. */
  from: string
  title?: string
}

interface Extra {
  fields?: Record<string, unknown>
  reason?: string
  confirm_open_waits?: boolean
  confirm_wip?: boolean
  confirm_review?: boolean
  summary?: Record<string, unknown> & { expected_version: number }
  /** What the approver still wants of the ticket: each an open item from the approval on. */
  asks?: Ask[]
}

/** What was typed in the fields dialog over a review step when the ticket changed: the step's next Approve asks with it filled in. */
interface KeptFields {
  values: Record<string, Value>
  /** The summary's words the form was filled from. */
  base?: Record<string, Value>
  conflict?: MoveConflict
}

type Step =
  | { kind: 'idle' }
  | { kind: 'pick'; t: MoveSubject; targets: Target[]; focus?: string; reason?: string; note?: string; conflict?: MoveConflict }
  | { kind: 'held'; t: MoveSubject; to: string; target?: Target; reason?: string }
  | { kind: 'review'; open: ReviewOpen; done?: ReviewDone; problem?: unknown; kept?: KeptFields }
  | { kind: 'fields'; t: MoveSubject; to: string; specs: FieldSpec[]; extra: Extra; problem?: unknown; more?: number; summaryVersion?: number; initial?: Record<string, string>; kept?: KeptFields; editNeeded?: boolean; conflict?: MoveConflict; read?: Record<string, string>; told?: boolean }
  | { kind: 'refused'; t: MoveSubject; to: string; problem: ProblemDoc; allowed?: Target[]; more?: number }
  | { kind: 'blocked'; t: MoveSubject; to: string; problem: ProblemDoc; extra: Extra; conflict?: MoveConflict }
  | { kind: 'wip'; t: MoveSubject; to: string; problem: ProblemDoc; extra: Extra; conflict?: MoveConflict }
  | { kind: 'unreviewed'; t: MoveSubject; to: string; problem: ProblemDoc; extra: Extra; conflict?: MoveConflict }

export interface MoveFlowOptions {
  config: Config | undefined
  /** The workflow the ticket moves by where that is not config's own: a project's, the projects'. */
  movesBy?: Pick<Config, 'workflow'>
  onMoved: (t: MoveSubject, to: string, out: TicketTransitionOut) => void
  /**
   * The ticket changed since it was read, so the move was refused: the page
   * reads it again. kept says the dialog stays open with what was typed and
   * says who changed the ticket, so the page neither says it nor closes it.
   */
  onConflict: (t: MoveSubject, p: ProblemDoc, kept: boolean) => void
  /** The move needs a hand-off first (422 handoff_required): the ticket page opens the composer. */
  onHandoff?: (t: MoveSubject, to: string) => void
  /**
   * How many tickets each column holds, when the page already draws them
   * (the board): a full column's target then says so before it is picked
   * (round 3, R3-19). The ticket page has none, and says the limit.
   */
  counts?: Record<string, number>
  /** The review step takes the ticket panel's place, at its width (DC-G2). */
  inPeek?: boolean
  /**
   * The approval waiting on the viewer for a ticket, if any: a drop, a
   * pick or a button onto one of its edges opens the review step instead of
   * sending the move (ruling 27). UNREAD while the workflow is unread: a
   * move that may approve then waits for it, sending nothing.
   */
  approval?: (t: MoveSubject) => Approval
  /** The workflow's read: a move held for it says when the read failed, and reads it again. */
  configRead?: { error?: unknown; loading?: boolean; reload: () => Promise<void> }
  /** The list a review opened here follows for Next, and its workspace. */
  reviewFrom?: { from: ReviewFrom; ws?: string }
  /**
   * The list Back goes to is this page (the board under its review step):
   * Back closes the step, as × does, rather than following its link to
   * the page already open.
   */
  reviewBackCloses?: boolean
  /** The review step closed: the page drops the address that opened it. */
  onReviewClosed?: () => void
  /**
   * A move the page asks for in its own dialog (a project's Drop…, which
   * asks why): picked from the list, the picker closes and the page opens
   * that dialog; true when it took the move.
   */
  opens?: (t: MoveSubject, to: string) => boolean
}

export function useMoveFlow(o: MoveFlowOptions) {
  const [step, setStep] = useState<Step>({ kind: 'idle' })
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  // A move sent from the review step: when it is made, through whatever
  // dialog it needed, the step says what the edge taken did and offers the
  // next; a dialog closed without moving goes back to the step (ruling 27).
  const reviewing = useRef<{ open: ReviewOpen; to: string; label?: string; outcome: ReviewOutcome; told?: string[]; toDo?: number; kept?: KeptFields } | undefined>(undefined)
  // The decisions the viewer asked of someone else, as the server's rows
  // say (asked; ruling 30): a blocked move names who they wait on.
  const queue = useDecisionQueue()
  const asked = new Set((queue.data?.decisions ?? []).filter((x) => x.asked).map((x) => x.key))
  const { me } = useSession()
  // The form over a summary lets go of the words a redaction took out of it.
  useOnRedaction(() => {
    if (formRedacted.off() || step.kind !== 'fields' || !step.specs.some((sp) => sp.kind === 'summary')) return
    const key = step.t.key
    void getSummary(key).then(
      (sum) => setStep((cur) => (cur.kind === 'fields' && cur.t.key === key ? { ...cur, ...readOf(cur, sum) } : cur)),
      () => undefined,
    )
  })

  async function send(t: MoveSubject, to: string, extra: Extra = {}) {
    setBusy(true)
    try {
      const out = await call(() =>
        api.POST('/v1/tickets/{key}/transition', {
          params: { path: { key: t.key } },
          body: { expected_version: t.version, to, ...extra },
        }),
      )
      const rv = reviewing.current
      reviewing.current = undefined
      // A move onto another state, picked from a refusal inside the step, did neither.
      setStep(rv ? { kind: 'review', open: rv.open, done: rv.to === to ? { outcome: rv.outcome, to, label: rv.label, told: rv.told, toDo: rv.toDo } : { outcome: 'moved', to } } : { kind: 'idle' })
      // What waits on the viewer may have changed: the counts and the Dashboard
      // read again. The reads this write starts show its events, which then
      // come live and read nothing again (R375).
      wrote(wsOfTicket(t.key), out.event_seq)
      invalidate(needsKeys.all)
      // What was done, and no more: a check still to come is History's line,
      // not a worry in the moment of success (round 2, R2-33).
      toast(movedText(o.movesBy ?? o.config, t.key, to, out.questions), 'success')
      noteAnswer(toast, out)
      o.onMoved(t, to, out)
    } catch (e) {
      if (!(e instanceof ApiError)) {
        setStep(backToReview())
        toast(String(e), 'error')
        return
      }
      const p = e.problem
      const inFields = step.kind === 'fields'
      // A refusal cut to its envelope: ticket.get's next_transitions list
      // every field each move needs and every move allowed.
      const cut = omittedOf(p) > 0 || omittedOf(p, 'allowed') > 0
      const next = cut
        ? await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: t.key } } }))
            .then((r) => (r.ticket.state === t.from ? (r.next_transitions ?? undefined) : undefined))
            .catch(() => undefined)
        : undefined
      if (p.code === 'required_fields_missing' || p.code === 'summary_edit_required') {
        let specs = missingFields(o.config, (p.violations ?? []).filter((v) => v.code === 'required_fields_missing'))
        let more = 0
        if (omittedOf(p) > 0) {
          const whole = needsFromNext(o.config, next, to, p.violations)
          if (whole && whole.length >= specs.length) specs = whole
          else more = omittedOf(p)
        }
        // A summary edit the edge requires: the status and next step, as
        // they stand, to be brought up to date.
        const editNeeded = p.code === 'summary_edit_required' || (p.violations ?? []).some((v) => v.code === 'summary_edit_required')
        if (editNeeded) for (const f of ['status', 'next_step']) if (!specs.some((sp) => sp.path === `summary.${f}`)) specs.push(summarySpec(f)!)
        if (specs.length > 0) {
          let summaryVersion = step.kind === 'fields' ? step.summaryVersion : undefined
          let initial = step.kind === 'fields' ? step.initial : undefined
          if (specs.some((sp) => sp.kind === 'summary') && summaryVersion === undefined) {
            const sum = await getSummary(t.key).catch(() => undefined)
            summaryVersion = sum?.version
            if (sum && editNeeded) initial = { 'summary.status': sum.status, 'summary.next_step': sum.next_step }
          }
          const kept = reviewing.current?.kept
          setStep({ kind: 'fields', t, to, specs, extra, problem: inFields ? e : undefined, more, summaryVersion, initial, kept, conflict: kept?.conflict, editNeeded })
          return
        }
      }
      if (saidRedacted(e) && extra.summary && !formRedacted.off()) {
        // What was typed stays, in the form it was typed in or one of its fields alone, and the writer is told that it may hold the words taken out.
        const sum = await getSummary(t.key).catch(() => undefined)
        const own = Object.entries(extra.summary).filter(([k]) => summarySpec(k))
        const form: Extract<Step, { kind: 'fields' }> = {
          kind: 'fields', t, to, extra, summaryVersion: extra.summary.expected_version, specs: own.map(([k]) => summarySpec(k)!), kept: { values: Object.fromEntries(own.map(([k, v]) => [`summary.${k}`, v as string])) },
        }
        setStep((cur) => {
          const f = cur.kind === 'fields' ? cur : form
          return { ...f, problem: undefined, told: true, ...(sum && readOf(f, sum)) }
        })
        return
      }
      if (p.code === 'handoff_required' && o.onHandoff) {
        reviewing.current = undefined
        setStep({ kind: 'idle' })
        toast(`${t.key} needs a hand-off before it moves to ${stateLabel(o.config, to)}: add one, then move it again.`, 'info')
        o.onHandoff(t, to)
        return
      }
      if (p.code === 'version_conflict') {
        // A dialog that holds typed text stays, over a review step too.
        const stays = keptThrough(step, t, p)
        // Over a review step only in another state, where nothing more is sent: else the step shows the ticket as it is before Approve is pressed again.
        if (stays && (!reviewing.current || stays.conflict?.moved)) {
          setStep(stays)
          o.onConflict(t, p, true)
          return
        }
        // The review step stays, saying who changed the ticket; its next read shows the ticket as it is.
        if (reviewing.current) {
          const rv = reviewing.current
          reviewing.current = undefined
          setStep({ kind: 'review', open: rv.open, problem: e, kept: rv.kept && { values: rv.kept.values, conflict: stays?.conflict } })
          o.onConflict(t, p, false)
          return
        }
        setStep({ kind: 'idle' })
        o.onConflict(t, p, false)
        return
      }
      if (p.code === 'blocked') {
        setStep({ kind: 'blocked', t, to, problem: p, extra })
        return
      }
      if (p.code === 'wip_limit_reached' && !extra.confirm_wip) {
        setStep({ kind: 'wip', t, to, problem: p, extra })
        return
      }
      // A required review and nothing else, and its who_can names the viewer (R303).
      if (!extra.confirm_review && !reviewing.current && reviewConfirmable(p, me?.person.handle)) {
        setStep({ kind: 'unreviewed', t, to, problem: p, extra })
        return
      }
      if (inFields && (p.code === 'validation_failed' || p.code === 'redaction_lint')) {
        setStep({ ...(step as Extract<Step, { kind: 'fields' }>), problem: e })
        return
      }
      if (reviewing.current && p.code !== 'transition_not_allowed') {
        const rv = reviewing.current
        reviewing.current = undefined
        setStep({ kind: 'review', open: rv.open, problem: e })
        return
      }
      const left = omittedOf(p, 'allowed')
      setStep({ kind: 'refused', t, to, problem: p, allowed: left > 0 ? next : undefined, more: left > 0 && !next ? left : 0 })
    } finally {
      setBusy(false)
    }
  }

  /** The dialog st as it stays through a version conflict on t, or undefined when it holds nothing typed. */
  function keptThrough(st: Step, t: MoveSubject, p: ProblemDoc): Extract<Step, { conflict?: MoveConflict }> | undefined {
    if (conflictKept.off()) return undefined
    const got = moveConflict(t, p, o.movesBy ?? o.config)
    switch (st.kind) {
      case 'pick':
        return st.reason?.trim() ? { ...st, t: got.t, conflict: got.conflict } : undefined
      case 'fields':
        return { ...st, t: got.t, problem: undefined, summaryVersion: got.summaryVersion ?? st.summaryVersion, conflict: got.conflict }
      case 'blocked':
      case 'wip':
      case 'unreviewed': {
        const { fields, reason, summary } = st.extra
        if (!fields && !reason && !summary) return undefined
        const extra = summary && got.summaryVersion !== undefined ? { ...st.extra, summary: { ...summary, expected_version: got.summaryVersion } } : st.extra
        return { ...st, t: got.t, extra, conflict: got.conflict }
      }
      default:
        return undefined
    }
  }

  /**
   * A move onto an edge that would close the viewer's approval wait opens
   * the review step instead (ruling 27); any other is sent. While the
   * workflow is unread, a move that may approve waits for it (target, when
   * the server's, says whether the edge is human-only).
   */
  function moveOrReview(t: MoveSubject, to: string, target?: Target, reason?: string) {
    if (o.opens?.(t, to)) {
      setStep({ kind: 'idle' })
      return
    }
    const act = dropAction(o.approval?.(t), to, target)
    if (act.kind === 'hold') {
      setStep({ kind: 'held', t, to, target, reason })
      return
    }
    if (act.kind === 'review') {
      // From a refusal inside a review step, the step keeps the list it came from.
      const came = reviewing.current?.open
      reviewing.current = undefined
      setStep({ kind: 'review', open: { key: t.key, from: came?.from ?? o.reviewFrom?.from ?? 'needs', ws: came ? came.ws : o.reviewFrom?.ws, rejectTo: act.start === 'reject' ? act.to : undefined } })
      return
    }
    void send(t, to, reason === undefined ? {} : { reason })
  }

  // A held move goes on once the workflow is read: to the review step when
  // it approves, else to the server.
  const held = step.kind === 'held' ? step : undefined
  const readNow = held !== undefined && o.approval?.(held.t) !== UNREAD
  useEffect(() => {
    if (!held || !readNow) return
    setStep({ kind: 'idle' })
    moveOrReview(held.t, held.to, held.target, held.reason)
    // Once for each held move, when the workflow it waits for is read.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [held, readNow])

  const api_ = {
    busy,
    /** Moves t to a state, with a reason when one is given; the server decides, and the dialogs follow its answer. A move onto an approving edge opens the review step. */
    move: (t: MoveSubject, to: string, reason?: string) => moveOrReview(t, to, undefined, reason),
    /**
     * Opens the move picker (m): the targets given (the ticket page has the
     * server's next_transitions), or those the config allows, without the
     * fields they need, until the server's next_transitions for the ticket
     * replace them. focus names the state a ?move= link asked for: its
     * item takes the focus when it is listed, else the dialog's title does,
     * so Enter alone moves nowhere the link did not name. note is one line
     * above the moves.
     */
    pick: (t: MoveSubject, targets?: Target[], focus?: string, reason?: string, note?: string) => {
      // A reason given (the Dashboard's Close… on a fixed ticket: "Fixed by
      // PA-7") is shown to edit, and sent with whichever state is picked.
      setStep({ kind: 'pick', t, targets: targets ?? configTargets(o.config, t.from), focus, reason, note })
      if (targets) return
      void call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: t.key } } }))
        .then((r) => {
          const next = r.next_transitions
          if (!next || r.ticket.state !== t.from) return
          setStep((cur) => (cur.kind === 'pick' && cur.t.key === t.key ? { ...cur, targets: next } : cur))
        })
        .catch(() => {
          // The config's targets stay; a move still asks the server.
        })
    },
    /**
     * Opens the ticket's review step (ruling 27): every way to approve a
     * ticket comes here, and opening it sends nothing. Approve and Reject…
     * are its own; the move they send goes through the move's own flow, so
     * the fields it needs, the blocked and WIP dialogs and the human-only
     * floor are the move's own.
     */
    review: (open: ReviewOpen) => {
      reviewing.current = undefined
      setStep({ kind: 'review', open })
    },
    /** Closes the review step, as × does, when the page's address no longer names it. */
    closeReview: () => {
      reviewing.current = undefined
      setStep((cur) => (cur.kind === 'review' ? { kind: 'idle' } : cur))
    },
    /** The review step is open: the ticket panel gives it its place. */
    reviewing: step.kind === 'review',
    /** The ticket the open review step shows. */
    reviewingKey: step.kind === 'review' ? step.open.key : undefined,
    open: step.kind !== 'idle',
    ui: null as ReactNode,
  }
  /** Where a dialog closed without moving goes: back to the review step it came from, else nowhere. */
  function backToReview(): Step {
    const rv = reviewing.current
    reviewing.current = undefined
    return rv ? { kind: 'review', open: rv.open } : { kind: 'idle' }
  }
  const close = () => setStep(backToReview())
  // A dialog opened by its key (m) goes back to the ticket's Move or the
  // board's card when it closes, not to the page's top (round 3, R3-12).
  const opener = (key: string) => () => document.querySelector<HTMLElement>(`[data-card-link="${CSS.escape(key)}"]`) ?? document.querySelector<HTMLElement>('[data-testid="move-ticket"]')

  switch (step.kind) {
    case 'pick': {
      const pk = step
      // A ?move= link's state has the focus when it is listed; else the title does (review round 2, N3).
      const named = pk.focus === undefined ? undefined : pk.targets.some((x) => x.to === pk.focus) ? `[data-item="${CSS.escape(pk.focus)}"]` : 'header h2'
      api_.ui = (
        <Dialog title={`Move ${pk.t.key}`} onClose={close} dirty={!!pk.reason?.trim()} returnFocus={opener(pk.t.key)} initialFocus={named}>
          {pk.t.title && <p className={s.subject}>{pk.t.title}</p>}
          <ConflictNotice conflict={pk.conflict} />
          {!pk.conflict?.moved && <p className={s.from}>Now in {stateLabel(o.config, pk.t.from)}.</p>}
          {pk.reason !== undefined && (
            <TextArea
              label="Reason"
              name="reason"
              rows={2}
              value={pk.reason}
              onChange={(e) => {
                const v = e.target.value
                setStep((cur) => (cur.kind === 'pick' ? { ...cur, reason: v } : cur))
              }}
              hint="It is kept with the move."
              data-testid="move-reason"
            />
          )}
          {pk.note && (
            <p className={s.from} data-testid="move-note">
              {pk.note}
            </p>
          )}
          {pk.conflict?.moved ? null : pk.targets.length === 0 ? (
            <p>The workflow allows no move from {stateLabel(o.config, pk.t.from)}.</p>
          ) : (
            <Picker
              label="Target state"
              items={pk.targets.map((x) => targetItem(o.config, pk.t.from, x, o.counts, o.approval?.(pk.t)))}
              onPick={(to) => moveOrReview(pk.t, to, pk.targets.find((x) => x.to === to), pk.reason?.trim() || undefined)}
            />
          )}
          <OthersInMove ticket={pk.t.key} />
        </Dialog>
      )
      break
    }
    case 'held': {
      // A move that may approve, while the workflow is unread: nothing is
      // sent until it is read; then the move goes on by itself (review
      // round 2, B1).
      const hd = step
      const read = o.configRead
      const failed = read?.error !== undefined && !read.loading
      api_.ui = (
        <Dialog
          title={failed ? `${hd.t.key} was not moved` : `Moving ${hd.t.key} to ${stateLabel(o.config, hd.to)}`}
          onClose={close}
          returnFocus={opener(hd.t.key)}
          initialFocus="[data-keep]"
          footer={
            <>
              <Button onClick={close} data-keep>
                Cancel
              </Button>
              {read?.error !== undefined && (
                <Button variant="primary" busy={!!read.loading} onClick={() => void read.reload()} data-testid="move-held-retry">
                  Try again
                </Button>
              )}
            </>
          }
        >
          <p data-testid="move-held" data-failed={failed ? '' : undefined}>
            {failed
              ? `The workflow could not be read, so nothing was sent: a move onto ${stateLabel(o.config, hd.to)} may approve ${hd.t.key}, and approving opens the review step first.`
              : `${hd.t.key} moves once the workflow is read: a move onto ${stateLabel(o.config, hd.to)} may approve it, and approving opens the review step first.`}
          </p>
          {failed && <ProblemNotice error={read.error} />}
        </Dialog>
      )
      break
    }
    case 'review': {
      const rv = step
      const subjectOf = (tv: TicketView): MoveSubject => ({ key: tv.key, version: tv.version, from: tv.state, title: tv.title })
      api_.ui = (
        <ReviewSheet
          open={rv.open}
          busy={busy}
          done={rv.done}
          problem={rv.problem}
          inPeek={o.inPeek}
          backCloses={o.reviewBackCloses}
          onSend={(tv, target, outcome, reason, told, draft) => {
            const asks = draft && asksOf(draft)
            // A dialog over the step closes back to it: what was ticked and written is there again.
            reviewing.current = { open: { ...rv.open, asks: draft }, to: target.to, label: target.label ?? undefined, outcome, told, toDo: asks?.length, kept: rv.kept }
            void send(subjectOf(tv), target.to, { ...(reason === undefined ? {} : { reason }), ...(asks && { asks }) })
          }}
          onClose={() => {
            reviewing.current = undefined
            setStep({ kind: 'idle' })
            o.onReviewClosed?.()
          }}
        />
      )
      break
    }
    case 'fields':
      api_.ui = (
        <FieldsDialog
          step={step}
          toName={stateLabel(o.movesBy ?? o.config, step.to)}
          busy={busy}
          onClose={close}
          onSubmit={(extra, values, base) => {
            if (reviewing.current) reviewing.current.kept = { values, base }
            void send(step.t, step.to, { ...step.extra, ...extra })
          }}
        />
      )
      break
    case 'refused': {
      const allowed = step.allowed ?? allowedOf(step.problem)
      const notAllowed = step.problem.code === 'transition_not_allowed'
      api_.ui = (
        <Dialog title={`${step.t.key} was not moved`} onClose={close} returnFocus={opener(step.t.key)}>
          <ProblemNotice error={new ApiError(step.problem)} />
          {notAllowed && (
            <>
              <h3 className={s.allowedTitle}>Allowed moves from {stateLabel(o.config, step.t.from)}</h3>
              <p className={s.allowedText} data-testid="allowed-targets">
                {allowedText(allowed, (key) => stateLabel(o.config, key))}
                {step.more ? `; and ${step.more} more` : ''}
              </p>
              {allowed.length > 0 && (
                // A pick onto an approving edge opens the review step, as a drop or the picker's does (R64; ruling 27).
                <Picker label="Allowed moves" items={allowed.map((x) => targetItem(o.config, step.t.from, x, o.counts, o.approval?.(step.t)))} onPick={(to) => moveOrReview(step.t, to, allowed.find((x) => x.to === to))} />
              )}
            </>
          )}
        </Dialog>
      )
      break
    }
    case 'blocked': {
      // Built from the blockers themselves, one section per kind (audit F08):
      // the decisions to answer, any other open waits, the column's WIP
      // limit, then whatever else must be closed. Words, never raw codes.
      const p = step.problem
      const waits = Array.isArray(p.waits) ? (p.waits as BlockedWait[]) : []
      const decisions = waits.filter((w) => w.kind === 'decision' && w.target)
      const otherWaits = waits.filter((w) => !(w.kind === 'decision' && w.target))
      const violations = p.violations ?? []
      const wipHit = violations.some((v) => v.field === 'wip')
      const wip = (p.wip ?? {}) as WipFacts
      const wipTickets = Array.isArray(p.tickets) ? (p.tickets as string[]) : []
      // Open findings and questions (slice 2a), and anything else: closed by
      // resolving, declining or answering them, never confirmed past.
      const others = violations.filter((v) => !(v.code === 'blocked' && v.field === 'waits') && v.field !== 'wip')
      const passable = (waits.length > 0 || wipHit) && others.length === 0
      // What a move past them skips, in words (round 2, R2-65).
      const skipped = andList([decisions.length > 0 ? plural(decisions.length, 'open decision') : '', otherWaits.length > 0 ? plural(otherWaits.length, 'other open wait') : '', wipHit ? 'the WIP limit' : ''].filter(Boolean))
      api_.ui = (
        <Dialog
          title={`${step.t.key} is blocked`}
          onClose={close}
          returnFocus={opener(step.t.key)}
          // The safe answer has the focus (round 1, R1-40).
          initialFocus="[data-keep]"
          footer={
            <>
              <Button onClick={close} data-keep>
                Cancel
              </Button>
              {passable && !step.conflict?.moved && (
                <Button
                  variant="danger"
                  busy={busy}
                  onClick={() => void send(step.t, step.to, { ...step.extra, ...(waits.length > 0 ? { confirm_open_waits: true } : {}), ...(wipHit ? { confirm_wip: true } : {}) })}
                >
                  Move anyway (recorded)
                </Button>
              )}
            </>
          }
        >
          <ConflictNotice conflict={step.conflict} />
          <p className={s.subject}>
            {step.t.key} cannot move to {stateLabel(o.config, step.to)} yet.
          </p>
          {waits.length > 0 && (
            // Every wait that holds the move, of every kind, each with what it
            // is and who owes it (ticket-2c.html's move dialog): a decision
            // asked of someone else says "waiting on pat", the server's word
            // (ruling 30); the rest say "owed by".
            <ul className={s.waitRows} data-testid="blocked-waits">
              {waits.map((w) => {
                const owes = owedWords(w.owed_by, me?.person.handle ?? '')
                return (
                  <li key={w.id} className={s.waitRow} data-testid="blocked-wait" data-kind={w.kind} data-target={w.target}>
                    <span className={s.waitWhat}>
                      <span className={s.waitKind}>{WAIT_KIND_WORDS[w.kind] ?? w.kind}</span>
                      {w.kind === 'decision' && w.target ? (
                        <Link className={s.waitKey} to={`/d/${w.target}`}>
                          {w.target}
                        </Link>
                      ) : w.kind === 'ticket' && w.target ? (
                        <Link className={s.waitKey} to={`/t/${w.target}`}>
                          {w.target}
                        </Link>
                      ) : (
                        <span>{w.kind === 'question' ? 'a question' : w.kind === 'approval' ? `approval in ${w.target}` : w.target}</span>
                      )}
                    </span>
                    <span className={s.from}>{owes ? `${w.kind === 'decision' ? 'waiting on' : 'owed by'} ${owes}` : ''}</span>
                    {w.kind === 'decision' && w.target && (
                      <ButtonLink size="sm" variant={asked.has(w.target) ? 'link' : 'secondary'} to={`/d/${w.target}`} onClick={close} data-testid="blocked-answer" className={s.waitAct}>
                        {asked.has(w.target) ? 'Answer it yourself…' : 'Answer'}
                      </ButtonLink>
                    )}
                    {w.kind === 'question' && w.target && (
                      <ButtonLink size="sm" to={`/t/${step.t.key}?reply=${encodeURIComponent(w.target)}`} onClick={close} data-testid="blocked-reply" className={s.waitAct}>
                        Reply
                      </ButtonLink>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
          {wipHit && (
            <section className={s.blocker} data-testid="blocked-wip">
              <p>
                {stateLabel(o.config, wip.state ?? step.to)} holds {plural(wip.count ?? wipTickets.length, 'ticket')}; its WIP limit is {wip.limit ?? '?'}.
              </p>
              {wipTickets.length > 0 && <TicketRows keys={wipTickets} />}
            </section>
          )}
          {others.length > 0 && (
            <section className={s.blocker} data-testid="blocked-open">
              <ul className={s.waits}>
                {others.map((v, i) => (
                  <li key={i}>{violationText(v) || violationLabel(v.field ?? v.code ?? '')}</li>
                ))}
              </ul>
              <p className={s.from}>{othersAdvice(others)}</p>
            </section>
          )}
          {passable && (
            <p className={s.from} data-testid="blocked-anyway">
              {waits.length > 0 ? 'Close, answer or reply to the ones that are yours first, or move anyway' : 'You may move it anyway'}: the move records that you skipped {skipped}.
            </p>
          )}
        </Dialog>
      )
      break
    }
    case 'wip': {
      const wip = (step.problem.wip ?? {}) as { state?: string; limit?: number; count?: number }
      const tickets = Array.isArray(step.problem.tickets) ? (step.problem.tickets as string[]) : []
      const column = stateLabel(o.config, wip.state ?? step.to)
      api_.ui = (
        <Dialog
          title={`${column} is at its WIP limit`}
          onClose={close}
          returnFocus={opener(step.t.key)}
          initialFocus="[data-keep]"
          footer={
            <>
              <Button onClick={close} data-keep>
                Cancel
              </Button>
              <Button variant="danger" busy={busy} disabled={step.conflict?.moved} onClick={() => void send(step.t, step.to, { ...step.extra, confirm_wip: true })}>
                Move anyway
              </Button>
            </>
          }
        >
          <ConflictNotice conflict={step.conflict} />
          <p data-testid="wip-limit">
            {column} holds {plural(wip.count ?? tickets.length, 'ticket')}; its WIP limit is {wip.limit ?? '?'}.
          </p>
          {tickets.length > 0 && <TicketRows keys={tickets} testid="wip-tickets" />}
          <p className={s.from}>Move one of these on first, or move {step.t.key} anyway: the move records that you skipped the limit.</p>
        </Dialog>
      )
      break
    }
    case 'unreviewed': {
      api_.ui = (
        <Dialog
          title={`${step.t.key} needs a review first`}
          onClose={close}
          returnFocus={opener(step.t.key)}
          initialFocus="[data-keep]"
          footer={
            <>
              <Button onClick={close} data-keep>
                Cancel
              </Button>
              <Button variant="danger" busy={busy} disabled={step.conflict?.moved} onClick={() => void send(step.t, step.to, { ...step.extra, confirm_review: true })}>
                Move without that review
              </Button>
            </>
          }
        >
          <ConflictNotice conflict={step.conflict} />
          <p data-testid="review-required">
            Moving {step.t.key} to {stateLabel(o.config, step.to)} needs a READY review from someone who has not held it since its work began.
          </p>
          <p className={s.from}>Ask someone else to review it first, or move it without that review: the move records that you did.</p>
        </Dialog>
      )
      break
    }
  }
  return api_
}

/**
 * The tickets in a full column, each one row and one link with its key and
 * title, as the board's card names it (round 2, R2-23): a 24-pixel target on
 * a desktop and 44 on a phone. The titles are read once the dialog opens.
 */
function TicketRows({ keys, testid }: { keys: string[]; testid?: string }) {
  const [titles, setTitles] = useState<Record<string, string>>({})
  useEffect(() => {
    let live = true
    void Promise.all(
      keys.slice(0, 20).map((k) =>
        call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: k } } }))
          .then((r) => [k, r.ticket.title] as const)
          .catch(() => [k, ''] as const),
      ),
    ).then((xs) => live && setTitles(Object.fromEntries(xs)))
    return () => {
      live = false
    }
  }, [keys])
  return (
    <ul className={s.ticketRows} data-testid={testid}>
      {keys.map((k) => (
        <li key={k}>
          <Link to={`/t/${k}`} className={s.ticketRow}>
            <span className={s.ticketKey}>{k}</span>
            {titles[k] && <span className={s.ticketTitle}>{titles[k]}</span>}
          </Link>
        </li>
      ))}
    </ul>
  )
}

interface WipFacts {
  state?: string
  limit?: number
  count?: number
}

/** "PA-D12", "PA-D12 and PA-D15", "PA-D12, PA-D15 and PA-D16". */
function andList(xs: string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}

/** What to do about blockers that cannot be passed: findings, questions, or anything else. */
function othersAdvice(others: { code?: string; field?: string; detail?: string }[]): string {
  const text = others.map((v) => `${v.field ?? ''} ${v.detail ?? ''}`.toLowerCase()).join(' ')
  const findings = text.includes('finding')
  const questions = text.includes('question')
  if (findings && questions) return 'Resolve or decline the findings and answer the questions in the entries below, then move it again.'
  if (findings) return 'Resolve or decline the findings in the entries below, then move it again.'
  if (questions) return 'Answer the questions in the entries below, then move it again.'
  return 'Close what is listed, then move it again.'
}

interface BlockedWait {
  id: string
  kind: string
  target?: string
  /** Who owes it: its party (a handle, role:<label> or any_human) and the actors now able to act. */
  owed_by?: { party?: string; role?: string; actors?: string[]; parties?: string[] }
}

/** A wait's kind in the move dialog, as the ticket's Waits names it. */
const WAIT_KIND_WORDS: Record<string, string> = {
  decision: 'Decision',
  ticket: 'Ticket',
  question: 'Question',
  approval: 'Approval',
  actor: 'Person',
  role: 'Role',
  external: 'Outside event',
}

/** Who owes a blocked wait, in words: "pat", "role reviewer: rev-1", "you", "any person"; a decision asking several, each: "lead and role designer" (R406). */
export function owedWords(o: BlockedWait['owed_by'], me: string): string {
  if (!o) return ''
  if (o.parties && o.parties.length > 1) return andWords(o.parties.map((p) => (p === me ? 'you' : p === 'any_human' ? 'any person' : p.startsWith('role:') ? `role ${p.slice(5)}` : p)))
  const party = o.party ?? (o.role ? `role:${o.role}` : '')
  const actors = (o.actors ?? []).map((a) => (a === me ? 'you' : a))
  if (party.startsWith('role:')) return `role ${party.slice(5)}${actors.length ? `: ${actors.join(', ')}` : ''}`
  if (party === 'any_human') return 'any person'
  if (party) return party === me ? 'you' : party
  return actors.join(', ')
}

export function targetItem(config: Config | undefined, from: string, x: Target, counts?: Record<string, number>, approval?: Approval) {
  const notes: string[] = []
  // A move that approves or rejects opens the review step first (ruling 27; DR-G4).
  if (approval && approval !== UNREAD && viewerMoves(approval).some((a) => a.to === x.to)) notes.push('opens the review step')
  if (x.human_only) notes.push('human-only')
  if (x.roles?.length) notes.push(`role ${x.roles.join(' or ')}`)
  const needs = (x.needs ?? []).map((n) => (n === 'reason' ? 'a reason' : fieldLabel(n).toLowerCase()))
  if (needs.length) notes.push(`needs ${needs.join(', ')}`)
  const sets = (x.needs_one_of ?? []).filter((set): set is string[] => !!set?.length)
  if (sets.length) notes.push(`needs ${oneOfWords(sets, (p) => fieldLabel(p).toLowerCase())}`)
  // The column's own limit, for every target that has one: with the
  // board's counts, whether it is full before it is picked (round 3,
  // R3-19); without them, the limit itself, checked as they move (R2-33).
  const limit = config?.columns?.[x.to]?.wip
  const n = counts?.[x.to]
  if (limit) {
    if (n === undefined) notes.push(`WIP limit ${limit}, checked when you move`)
    else if (n > limit) notes.push(`${stateLabel(config, x.to)} is over its limit (${n} of ${limit}): moving asks first`)
    else if (n === limit) notes.push(`${stateLabel(config, x.to)} is full (${n} of ${limit}): moving asks first`)
    else notes.push(`WIP limit ${limit}, ${n} there now`)
  }
  // The server's pending "wip" guard is the per-person limits slice 3 adds,
  // not the column's; the picker says the column's (round 3, R3-20).
  const other = (x.pending ?? []).filter((g) => !/wip/i.test(g))
  if (other.length) notes.push(`checked when you move: ${pendingText(other)}`)
  // The target state's shape before its name, as the blend's menu draws an item's mark.
  const category = categoryOf(config, x.to)
  return { id: x.to, label: moveName(config, from, x.to), detail: notes.join(' · ') || undefined, icon: category ? <CategoryShape category={category} size={14} /> : undefined }
}

/** Who changed the ticket while the dialog held typed text, and, of a changed summary, how the fields it asks for (asked) read now. */
export function ConflictNotice({ conflict, asked = [] }: { conflict: MoveConflict | undefined; asked?: readonly string[] }) {
  if (!conflict) return null
  const now = asked.filter((f) => conflict.now?.[f])
  return (
    <Alert tone="warning" role="alert" testid="move-conflict">
      {conflict.text}{' '}
      <Link to={`/t/${conflict.key}`} target="_blank" rel="noopener">
        Open {conflict.key} in a new tab
      </Link>
      {now.map((f) => (
        <p key={f}>
          {summaryLabel(f)} now: {conflict.now?.[f]}
        </p>
      ))}
    </Alert>
  )
}

/** What a move's form asks of the summary, as it reads after a redaction: the fields', and those its conflict's notice shows. */
function readOf(st: Extract<Step, { kind: 'fields' }>, sum: { status: string; next_step: string; goal: string; notes?: string }) {
  const now = (f: string) => String((sum as Record<string, unknown>)[f] ?? '')
  const conflict = st.conflict?.now && { ...st.conflict, now: Object.fromEntries(Object.keys(st.conflict.now).map((f) => [f, now(f)])) }
  return { read: Object.fromEntries(st.specs.flatMap((sp) => (sp.kind === 'summary' ? [[sp.path, now(sp.name)]] : []))), ...(conflict ? { conflict } : {}) }
}

function FieldsDialog({
  step,
  toName,
  busy,
  onClose,
  onSubmit,
}: {
  step: Extract<Step, { kind: 'fields' }>
  /** The target state by its label (stateLabel). */
  toName: string
  busy: boolean
  onClose: () => void
  onSubmit: (extra: Extra, values: Record<string, Value>, base: Record<string, Value>) => void
}) {
  const [values, setValues] = useState<Record<string, Value>>(() => Object.fromEntries(step.specs.map((sp) => [sp.path, step.kept?.values[sp.path] ?? step.initial?.[sp.path] ?? emptyInput(sp)])))
  // Text kept from before is typed text: closing asks before it goes.
  const [start, setStart] = useState(() => (step.kept ? undefined : values))
  // The summary's words the form was filled from: read again after a redaction, or as the form comes back, what nobody typed over follows them.
  const [base, setBase] = useState<Record<string, Value>>(() => step.kept?.base ?? step.initial ?? {})
  const [under, setUnder] = useState(false)
  const read = step.read ?? (step.kept?.base && step.initial)
  useLayoutEffect(() => {
    if (!read) return
    const left = Object.fromEntries(Object.entries(read).filter(([k]) => k in base && values[k] === base[k]))
    if (Object.keys(read).some((k) => !(k in left) && values[k] && read[k] !== base[k] && marked(read[k]))) setUnder(true)
    setBase({ ...base, ...read })
    setValues({ ...values, ...left })
    setStart((st) => st && { ...st, ...left })
    // Once for each read, on what the form holds then.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [read])
  const told = under || !!step.told
  const [checked, setChecked] = useState(false)
  // A field of a state's sets is needed only while no set is filled (R208).
  const errors = checkInputs(step.specs, values, fieldLabel)
  const valid = Object.values(errors).every((e) => e === '')
  const { plain, groups } = dialogParts(step.specs)
  const named = (sp: FieldSpec) => (sp.kind === 'reason' ? 'a reason' : sp.kind === 'summary' ? summaryLabel(sp.name).toLowerCase() : fieldLabel(sp.name))
  const input = (sp: FieldSpec) => (
    <FieldInput
      key={sp.path}
      spec={sp}
      ws={wsOfTicket(step.t.key)}
      label={sp.kind === 'summary' ? summaryLabel(sp.name) : undefined}
      value={values[sp.path]}
      onChange={(v) => setValues((xs) => ({ ...xs, [sp.path]: v }))}
      error={checked ? errors[sp.path] || undefined : undefined}
    />
  )

  function submit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (!valid || step.conflict?.moved) return
    const got = moveExtra(step.specs, values)
    const fields: Record<string, unknown> = { ...(step.extra.fields ?? {}), ...got.fields }
    const summary = Object.keys(got.summary).length && step.summaryVersion ? { ...(step.extra.summary ?? {}), ...got.summary, expected_version: step.summaryVersion, ...(told ? { over_redacted: true } : overRedacted(...Object.keys(got.summary).map((k) => base[`summary.${k}`]))) } : step.extra.summary
    onSubmit({ ...(Object.keys(fields).length ? { fields } : {}), ...(got.reason !== undefined ? { reason: got.reason } : {}), ...(summary ? { summary } : {}) }, values, base)
  }

  // "one more field: Summary goal; and Merged revision, or Result ref"
  const n = plain.length
  const sets = (g: { sets: FieldSpec[][] }) => oneOfWords(g.sets.map((set) => set.map((sp) => sp.path)), fieldLabel)
  const needs = [n ? `${n === 1 ? 'one more field' : `${n} more fields`}: ${plain.map(named).join(', ')}` : '', ...groups.map((g) => `${n ? 'and ' : ''}${sets(g)}`)].filter(Boolean).join('; ')
  return (
    <Dialog
      title={`Move ${step.t.key} to ${toName}`}
      onClose={onClose}
      fill
      dirty={(!start || JSON.stringify(values) !== JSON.stringify(start)) && !busy}
      wide={step.specs.some((sp) => sp.kind === 'table')}
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="move-fields" variant="primary" busy={busy} disabled={step.conflict?.moved}>
            Move to {toName}
          </Button>
        </>
      }
    >
      <form id="move-fields" onSubmit={submit} noValidate data-testid="missing-fields">
        <p>
          {step.editNeeded ? 'This move needs a summary edit: bring the status and next step up to date. ' : ''}
          This move needs {needs}
          {step.more ? `, and ${step.more} more the server did not list; it asks for them once these are sent` : ''}.
        </p>
        <ConflictNotice conflict={step.conflict} asked={step.specs.flatMap((sp) => (sp.kind === 'summary' ? [sp.name] : []))} />
        <RedactedUnder told={told} />
        <ProblemNotice error={step.problem} />
        {plain.map(input)}
        {groups.map((g) => (
          <div key={g.key} role="group" aria-label={`One set is enough: ${sets(g)}`} data-testid="field-sets">
            {g.sets.map((set, i) => (
              <Fragment key={i}>
                {i > 0 && <p className={s.or}>or</p>}
                {set.map(input)}
              </Fragment>
            ))}
          </div>
        ))}
      </form>
    </Dialog>
  )
}
