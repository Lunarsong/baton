// One request's or one proposal's send (ruling R92; round 1, R1-26): its
// card, Approve as the Send bar's one primary with Deny… beside it, the
// 10-second undo, then what became of it. /approve/:id and /p/:key show it
// as their page, on a desktop and on a phone, where Decide's Approve tab
// is a list whose rows open these pages (decision-2c.html; R161). The page
// holds what is shown (the item, its draft, what was done); the flow holds
// the send.
import { useEffect, useMemo, useState, type Dispatch, type SetStateAction, useRef } from 'react'
import { ApiError } from '../../api/client'
import { usePeople } from '../../api/queries'
import type { EnrolmentRequestView, ProposalView } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { approveBody, approveStop, blockedText, initialGrant, isArcScope, levelOf, onlyDenyText, powerName, proposalApproveProblem, proposalAsks, redactedStop, requestLine, requestState, sortScopes, warnings, type ApprovalEdit, type Approver } from '../../lib/approvals'
import { actorShort, clock, clockSeconds, plural } from '../../lib/format'
import { proposalRefused, requestRefused, runners } from '../../lib/newAgent'
import { newKey } from '../../lib/useSubmit'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { useToast } from '../../ui/Toast'
import { noteAnswer } from '../../lib/answerNotices'
import { cardShows, heldDraft, signingOut, thisSession, tookDraft, type Hold } from '../../lib/heldSend'
import { SendBar, useUndoSend } from '../decide/SendBar'
import { proposalHeading } from '../../lib/proposalWhy'
import { saidRedacted } from '../../lib/redacted'
import { arcsApproveLine, arcsOutcomeLine } from './ArcsProposal'
import { approvable, chooseFor, newProposalDraft, ProposalCard, proposalProblem, proposalState, type ProposalDraft } from './ProposalCard'
import { newRequestDraft, RequestCard, type CodeFrom, type RequestDraft } from './RequestCard'
import { RedactedSince } from './RedactedSince'
import { WorkspaceMade } from './WorkspaceProposal'
import { approveProposal, approveRequest, denyProposal, denyRequest, getProposal, getRequest } from './requests'
import d from '../decide/Decide.module.css'
import { useDraft } from '../../lib/drafts'

/** What became of a request after Send. */
export type After = { kind: 'approved'; at: number; connection: string } | { kind: 'denied'; reason: string }

/** Who approves, from the session. */
export function useApprover(): Approver {
  const { me, isAdmin } = useSession()
  // Whom an admin asks for what they can't do; nobody else is told, and person.list refuses a plain member.
  const people = usePeople(!!me && !me.person.operator && (me.memberships ?? []).some((m) => m.access === 'admin')).data?.people
  return useMemo(
    () => ({
      operator: !!me?.person.operator,
      admin: isAdmin,
      runs: runners(people ?? []),
    }),
    [me, isAdmin, people],
  )
}

/**
 * A request's first draft: approving is the Send bar's (ruling R92); one
 * that cannot be approved starts at Deny, and so does one this viewer can
 * only deny (R3-33).
 */
export function firstRequestDraft(v: EnrolmentRequestView, who: Approver, code: string, from: CodeFrom): RequestDraft {
  const last = heldDraft<RequestDraft>(`request:${v.id}`)
  if (last) return last.kept
  return newRequestDraft(initialGrant(v, who), code, from, onlyDenied(v, who) ? 'deny' : 'approve')
}

/** Whether all this viewer can do with the request is deny it. */
const onlyDenied = (v: EnrolmentRequestView, who?: Approver) => !!(blockedText(v) || onlyDenyText(v, who))

/** Whether a request is done, so its next step shows: collected or denied, or closed before any send. */
export function requestDone(v: EnrolmentRequestView, after: After | undefined, now: number): boolean {
  const state = requestState(v, now)
  return after ? !!v.collected_at || after.kind === 'denied' : state !== 'pending' && state !== 'approved'
}

export interface RequestFlowProps {
  view: EnrolmentRequestView
  setView: (v: EnrolmentRequestView) => void
  draft: RequestDraft
  setDraft: (d: RequestDraft) => void
  after?: After
  setAfter: (a: After) => void
  now: number
}

/** A request's card and its Send bar, at the card's foot. */
export function RequestFlow({ view, setView, draft, setDraft, after, setAfter, now }: RequestFlowProps) {
  const { me } = useSession()
  const who = useApprover()
  const id = `request:${view.id}`
  const [sendError, setSendError] = useState<unknown>(() => heldDraft(id)?.error)
  useEffect(() => tookDraft(id), [id])
  const readAgain = () =>
    getRequest(view.id).then(
      (v) => (setView(v), v),
      () => undefined,
    )
  const undo = useUndoSend(id, {
    sent: (h) => {
      setAfter(h.reply as After)
      void readAgain()
    },
    refused: (h) => {
      setSendError(h.error)
      if (!(h.error instanceof ApiError)) return
      // A request decided or moved meanwhile, or a new agent's that can't be approved as it was read (BAT-322): read it again.
      if (['version_conflict', 'request_closed'].includes(h.error.problem.code)) void readAgain()
      else if (requestRefused(view, h.error))
        void readAgain().then((v) => {
          if (v?.state === 'pending' && onlyDenied(v, who)) setDraft({ ...draft, choice: 'deny' })
        })
    },
  })
  const busy = undo.busy
  useDraft(draft.reason.trim() !== '' && !undo.waiting && !busy && !after)

  // After an approval, the device's pickup: read again every 2 s until it
  // collected its token, or its time to do so ran out.
  const approvedId = after?.kind === 'approved' ? view.id : undefined
  const collected = view.collected_at
  const pickupBy = view.pickup_by
  useEffect(() => {
    if (!approvedId || collected) return
    const t = setInterval(() => {
      // Past the pickup's deadline nothing more can happen: stop asking
      // (finding r-20).
      if (pickupBy && Date.now() >= pickupBy + 2_000) {
        clearInterval(t)
        return
      }
      void getRequest(approvedId).then(
        (v) => setView(v),
        () => undefined,
      )
    }, 2_000)
    return () => clearInterval(t)
  }, [approvedId, collected, pickupBy, setView])

  const state = requestState(view, now)
  const denying = draft.choice === 'deny'
  const stop = denying ? (draft.reason.trim() ? undefined : { text: 'Say why: the device is shown it.' }) : approveStop(view, draft.grant, draft.code, draft.codeFrom === 'link', new Set(draft.ticked), who)
  const problem = stop?.text ?? ''
  // What was asked for and is not granted, named in the bar (round 1, R1-44).
  // A request that extends the host's connection grants no scope (BAT-25).
  // An arcs level lowered is narrowed, not dropped (R220).
  const dropped = view.extends ? [] : (view.scopes ?? []).filter((sc) => !draft.grant.scopes.includes(sc) && !(isArcScope(sc) && levelOf(draft.grant.scopes) !== 'none')).map(powerName)
  const added = draft.grant.workspaces.filter((w) => w.on).map((w) => `${w.workspace} ${w.role}`).join(', ')
  const summary = denying
    ? `Deny ${view.agent} on ${view.host_label}`
    : view.extends
    ? `Approve ${view.agent} on ${view.host_label} · adds ${added} to its connection`
    : `Approve ${requestLine({ ...view, workspaces: [], scopes: draft.grant.scopes }, now, { workspaces: draft.grant.workspaces.filter((w) => w.on).map((w) => ({ workspace: w.workspace, role: w.role })), workspaces_count: view.workspaces_count }).replace(/ · [^·]+$/, '')}${dropped.length ? ` · ${dropped.join(', ')} not granted` : ''}`
  // A phone's bar, when nothing stops Approve, says what is granted; the
  // title above names the agent and the host (round 2, R2-64).
  const phoneSummary = denying
    ? `Deny ${view.agent} on ${view.host_label}`
    : view.extends
    ? `Adds ${added} to its connection`
    : [sortScopes(draft.grant.scopes).map(powerName).join(', ') || 'no permission', dropped.length ? `${dropped.join(', ')} not granted` : '', draft.grant.workspaces.filter((w) => w.on).map((w) => `${w.workspace} ${w.role}`).join(', ')].filter(Boolean).join(' · ')
  const shown = warnings(view, draft.grant, draft.codeFrom === 'link')
  const ticked = shown.filter((w) => draft.ticked.includes(w.tick)).length
  // The warnings still to tick, in four words on every width (the card
  // lists them; round 3, R3-15), as a link to the first one (R3-30).
  const tickCase = !!problem && !denying && shown.length > ticked && problem.startsWith('Tick')
  const tickLine = ticked ? `${ticked} of ${shown.length} checked` : `Tick ${plural(shown.length, 'warning')} first`
  // A phone's bar draws what stops Approve whole in its two lines: in its
  // short words where the sentence is longer (decision-phone.html's
  // Approve screen); the card above says it whole.
  const short = tickCase ? undefined : stop?.short
  const toWarnings = () => {
    const first = document.querySelector<HTMLInputElement>('[data-testid="request-card"] [data-tick] input:not(:checked)')
    first?.closest('[data-tick]')?.scrollIntoView({ block: 'center' })
    first?.focus({ preventScroll: true })
  }

  const send = () => {
    if (undo.waiting) {
      undo.sendNow()
      return
    }
    if (problem || busy) return
    const choice = denying ? 'deny' : 'approve'
    const body = approveBody(view, draft.grant, draft.code, draft.codeFrom === 'link', new Set(draft.ticked))
    const reason = draft.reason.trim()
    const key = newKey()
    setSendError(undefined)
    undo.start(
      (): Promise<After> => (choice === 'approve' ? approveRequest(view.id, body, key).then((r) => ({ kind: 'approved', at: Date.now(), connection: r.connection.id })) : denyRequest(view.id, reason, key).then(() => ({ kind: 'denied', reason }))),
      // A request has no key a person knows it by.
      { what: `your ${choice === 'approve' ? 'approval' : 'denial'} of ${view.host_label}’s connection request`, keys: ['a connection request'], back: { to: `/approve/${view.id}`, words: 'Open the request' }, kept: draft },
    )
  }

  return (
    <RequestCard
      v={view}
      draft={draft}
      onDraft={setDraft}
      now={now}
      me={me?.person.handle ?? ''}
      who={who}
      mode="page"
      locked={undo.waiting || busy || !!after}
      result={<RequestOutcome v={view} after={after} now={now} error={sendError} runs={who.runs} />}
      footer={(deny) =>
        state === 'pending' && !after ? (
          <SendBar
            testid="approve-send-bar"
            summary={summary}
            phoneSummary={phoneSummary}
            problem={tickCase ? tickLine : problem}
            short={short}
            onProblem={tickCase ? toWarnings : undefined}
            secondary={deny}
            canSend={!problem && !busy}
            waiting={undo.waiting}
            msLeft={undo.msLeft}
            busy={busy}
            label={denying ? 'Deny' : 'Approve'}
            tone={denying ? 'danger' : 'primary'}
            onSend={send}
            onUndo={undo.undo}
            onSendNow={undo.sendNow}
          />
        ) : undefined
      }
    />
  )
}

/** What became of the request: approved and waiting, collected, denied, expired, or a refusal. */
function RequestOutcome({ v, after, now, error, runs }: { v: EnrolmentRequestView; after?: After; now: number; error: unknown; runs?: readonly string[] }) {
  const state = requestState(v, now)
  if (error) return <ProblemNotice error={error} title={v.state === 'pending' ? 'Nothing was granted.' : undefined} brief={requestRefused(v, error, runs)} />
  if (state === 'pickup_expired')
    return (
      <Alert tone="warning" testid="request-pickup-expired">
        {v.host_label} did not pick its token up by {clock(v.pickup_by ?? now)}. The connection {v.host_label} exists for {v.agent} with no token: on Team, under {v.agent}, reissue its code to enrol it by hand, or revoke it.
      </Alert>
    )
  if (state === 'approved' || after?.kind === 'approved') {
    if (v.collected_at)
      return (
        <Alert tone="success" testid="request-collected">
          {v.host_label} collected its token at <span className={d.nowrap}>{clockSeconds(v.collected_at)}</span>. It is enrolled as {v.agent}
          {v.granted ? ` with ${sortScopes(v.granted.scopes ?? []).join(', ')}` : ''}.
        </Alert>
      )
    return (
      <Alert tone="info" busy testid="request-waiting">
        Waiting for {v.host_label} to pick up its token… The device checks every few seconds; it has until {clock(v.pickup_by ?? Math.max(v.expires_at, (v.decided?.at ?? now) + 120_000))}.
      </Alert>
    )
  }
  if (state === 'denied' || after?.kind === 'denied')
    return (
      <Alert tone="neutral" testid="request-denied">
        The device is told: “{v.deny_reason ?? (after?.kind === 'denied' ? after.reason : '')}”
      </Alert>
    )
  if (state === 'expired')
    return (
      <Alert tone="neutral" testid="request-expired">
        To let it in, ask the device to ask again: it gets a new code.
      </Alert>
    )
  return null
}

/** The workspace a proposal's key names: "PA" for PA-P3. */
export function proposalWorkspace(key: string): string {
  return /^(.+)-P\d+$/.exec(key)?.[1] ?? ''
}

/**
 * A proposal's first draft: approving is the Send bar's (ruling R92); one
 * that cannot be approved starts at Deny.
 */
export function firstProposalDraft(p: ProposalView): ProposalDraft {
  const last = keptProposal(p.key)
  if (last) return last.kept.draft
  return chooseFor(p, newProposalDraft(), approvable(p) && !proposalApproveProblem(p) ? 'approve' : 'deny')
}

/** A proposal's answer as its Send left it, for the page that opens on it next. */
interface KeptProposal {
  draft: ProposalDraft
  edit?: ApprovalEdit
  /** What else its page needs back: a document's editor. */
  page?: unknown
}
const proposalId = (key: string, as = '') => `proposal:${key}${as && `:${as}`}`
export const keptProposal = (key: string, as?: string) => heldDraft<KeptProposal>(proposalId(key, as))

export interface ProposalFlowProps {
  p: ProposalView
  setP: Dispatch<SetStateAction<ProposalView | undefined>>
  draft: ProposalDraft
  setDraft: (d: ProposalDraft) => void
  /** Sent from here: the next step follows the outcome (round 2, R2-78). */
  onActed: () => void
  now: number
}

/**
 * Approving or denying one proposal through the Send bar's 10-second undo:
 * the proposal's page and the workflow editor's review of a config.change
 * proposal (slice 2d plan, section 6) send through it. page is what the
 * page opened on it next needs back; as tells two answers on one page apart.
 */
export function useProposalSend({ p, setP, draft, onActed, now, edit, page, as, setDraft }: Omit<ProposalFlowProps, 'setDraft'> & Partial<Pick<ProposalFlowProps, 'setDraft'>> & { edit?: ApprovalEdit; page?: unknown; as?: string }) {
  const id = proposalId(p.key, as)
  const toast = useToast()
  const [error, setError] = useState<unknown>(() => heldDraft(id)?.error)
  useEffect(() => tookDraft(id), [id])
  // The proposal read again after its Send: the bar stays busy till then.
  const [reading, setReading] = useState(false)
  // The changes on screen when Approve was pressed stay through the send:
  // the server lists none for an approved proposal (round 1, R1-29).
  const readAgain = (shown?: Pick<ProposalView, 'changes' | 'diff'>) =>
    getProposal(p.key, true).then((r) => setP(r.proposal.changes?.length || !shown?.changes?.length ? r.proposal : { ...r.proposal, changes: shown.changes, diff: shown.diff }))
  const pressed = useRef<Hold>(undefined)
  const undo = useUndoSend(id, {
    sent: (h) => {
      if (h !== pressed.current) onActed()
      setReading(true)
      void readAgain(p)
        .catch(setError)
        .finally(() => setReading(false))
    },
    refused: (h) => {
      setError(h.error)
      if (h.error instanceof ApiError && (['version_conflict', 'request_closed', 'proposal_mismatch'].includes(h.error.problem.code) || p.operation === 'workspace.create')) void readAgain().catch(() => undefined)
    },
  })
  const busy = undo.busy || reading
  // A reason typed is kept, but while it is sent (BAT-314).
  useDraft(draft.reason.trim() !== '' && !undo.waiting && !busy && p.state === 'pending')
  // An operator may read and deny any proposal, but approving runs the
  // operation as its own access requires (R88): the server says whether
  // this viewer may, by the rule the approval runs (R281).
  const cannotApprove = proposalApproveProblem(p)
  // Redacted while its page was open: an approval chosen before, unless it is on its way, becomes the denial that is left.
  const turns = !!setDraft && !!redactedStop(p) && draft.choice === 'approve' && !undo.waiting && !busy
  useEffect(() => {
    if (turns) setDraft?.(chooseFor(p, draft, 'deny'))
    // Once, as it turns.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [turns])
  const state = proposalState(p, now)
  const problem = draft.choice === 'approve' && cannotApprove ? cannotApprove : proposalProblem(p, draft, now)

  const send = () => {
    if (undo.waiting) {
      undo.sendNow()
      return
    }
    if (problem || busy) return
    const choice = draft.choice
    const reason = draft.reason.trim()
    const idem = newKey()
    const still = thisSession()
    const edited = edit
    // Told that a redaction took words out of what it changes, and Approve pressed again.
    const over = saidRedacted(error)
    setError(undefined)
    pressed.current = undo.start(
      // A person's edits, as they stood when Approve was pressed (R348's countdown).
      async () => {
        const reply = await (choice === 'approve' ? approveProposal(p, idem, draft.confirms, edited, draft.skip, over) : denyProposal(p.key, reason, idem))
        // As the page that makes the change itself says it (BAT-294); past the session, or as it is signed out, to nobody.
        // Its page left, each stays until it is closed: "Sent" comes over them on a phone.
        if (still() && !signingOut(id)) noteAnswer(cardShows(id) ? toast : (t) => toast(t, 'info', () => true), reply)
        // Whatever page is open by now: what it changed is read again.
        onActed()
        return reply
      },
      {
        what: `your ${choice === 'approve' ? 'approval' : 'denial'} of ${p.key}`,
        keys: [p.key],
        back: { to: window.location.pathname + window.location.search, words: `Open ${p.key}` },
        kept: { draft, edit: edited, page } satisfies KeptProposal,
      },
    )
  }
  return { cannotApprove, state, problem, send, undo, busy, error, clearError: () => setError(undefined) }
}

/** A proposal's card and its Send bar, at the card's foot. */
export function ProposalFlow({ p, setP, draft, setDraft, onActed, now }: ProposalFlowProps) {
  const { cannotApprove, state, problem, send, undo, busy, error } = useProposalSend({ p, setP, draft, setDraft, onActed, now })

  return (
    <ProposalCard
      p={p}
      draft={draft}
      onDraft={setDraft}
      now={now}
      locked={undo.waiting || busy}
      linkKey={false}
      mode="page"
      cannotApprove={cannotApprove}
      asks={error instanceof ApiError ? proposalAsks(p, error.problem) : undefined}
      result={<ProposalOutcome p={p} now={now} error={error} />}
      footer={(deny) =>
        state === 'pending' ? (
          <SendBar
            testid="proposal-send-bar"
            secondary={deny}
            // The change in the title's words (round 2, R2-41).
            summary={draft.choice === 'deny' ? `Deny ${p.key}` : `Approve: ${arcsApproveLine(p, draft.skip) ?? titleWords(p)}`}
            problem={problem}
            canSend={!problem && !busy}
            waiting={undo.waiting}
            msLeft={undo.msLeft}
            busy={busy}
            label={draft.choice === 'deny' ? 'Deny' : 'Approve'}
            tone={draft.choice === 'deny' ? 'danger' : 'primary'}
            onSend={send}
            onUndo={undo.undo}
            onSendNow={undo.sendNow}
          />
        ) : undefined
      }
    />
  )
}

/** The proposal's heading as words inside a sentence: "add label web-ui". */
function titleWords(p: ProposalView): string {
  const t = proposalHeading(p)
  return `${t[0].toLowerCase()}${t.slice(1)}`
}

/** What became of a proposal: approved (and, for a connection, whether its code was collected), denied, withdrawn, expired, or a refusal. */
export function ProposalOutcome({ p, now, error, edited }: { p: ProposalView; now: number; error?: unknown; edited?: boolean }) {
  return (
    <>
      <Outcome p={p} now={now} error={error} edited={edited} />
      {p.operation === 'workspace.create' && p.state === 'approved' && <WorkspaceMade p={p} />}
    </>
  )
}

function Outcome({ p, now, error, edited }: { p: ProposalView; now: number; error?: unknown; edited?: boolean }) {
  const state = proposalState(p, now)
  const by = p.decided?.by?.handle
  if (error instanceof ApiError && saidRedacted(error)) return <RedactedSince p={p} problem={error.problem} edited={edited} />
  if (error) return <ProblemNotice error={error} title={state === 'pending' ? 'Nothing changed.' : undefined} brief={proposalRefused(p, error)} />
  if (state === 'approved')
    return (
      <Alert tone="success" testid="proposal-approved" title={p.operation === 'workspace.create' ? proposalHeading(p) : p.what}>
        Approved{by ? ` by ${by}` : ''}
        {p.decided ? ` at ${clock(p.decided.at)}` : ''}: {(arcsOutcomeLine(p.arcs) ?? titleWords(p)).replace(/\.$/, '')}.
        {p.operation === 'connection.add' ? (p.collected_at ? ` The proposer collected the connection's enrolment code at ${clock(p.collected_at)}.` : ' The proposer collects the enrolment code: you never see it.') : ''}
      </Alert>
    )
  if (state === 'denied')
    return (
      <Alert tone="neutral" testid="proposal-denied">
        Denied{by ? ` by ${by}` : ''}. {actorShort(p.proposed.by)} is told: “{p.deny_reason}”
      </Alert>
    )
  if (state === 'withdrawn')
    return (
      <Alert tone="neutral" testid="proposal-withdrawn">
        Withdrawn by its proposer{p.decided ? ` at ${clock(p.decided.at)}` : ''}.
      </Alert>
    )
  if (state === 'expired')
    return (
      <Alert tone="neutral" testid="proposal-expired">
        It expired at {clock(p.expires_at)}, 7 days after it was proposed, so nothing changed.
      </Alert>
    )
  return null
}
