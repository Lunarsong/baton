// Decide's Approve tab (slice 2b follow-up plan, section 6; slice 2c plan,
// section 6; decision-2c.html's Approve tab): the Approve source the Dashboard
// reads, in its order: tickets waiting for the caller's approval, and the
// enrolment requests and proposals the caller could approve, each row
// saying what it is ("impl-4 on box-k · PA implementer · read, write · 7
// min left"). A ticket's row says Review and opens its review step, which
// shows the work and sends nothing on open; it never joins a batch (ruling
// 27). A request's row opens it on /approve/:id, a proposal's on /p/:key.
// The tab is the whole queue (R63): ten rows, then the rest in place. On a
// phone it is the same list, as decision-2c.html draws it at 390 (R161):
// nothing is approved from a row, which opens a ticket's review step, or a
// request's or proposal's card (R64). Batch mode stacks the requests' and proposals' cards as
// 2b's does for decisions: one Send, one 10-second undo, then each card's
// own result; each item is its own command with its own key.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { EnrolmentRequestView, OwedRow, ProposalRow, ProposalView } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { proposalRefused, requestRefused } from '../../lib/newAgent'
import { proposalTitle, approveBody, approveProblem, approveQueue, batchOutcomeText, blockedText, initialGrant, operationLabel, proposalApproveProblem, proposalAsks, proposalLine, type ApproveItem } from '../../lib/approvals'
import { ApiError } from '../../api/client'
import { cx } from '../../lib/cx'
import { guard } from '../../lib/guard'
import { answerNotices } from '../../lib/answerNotices'
import { cardShows, heldDraft, signingOut, thisSession, tookDraft } from '../../lib/heldSend'
import { plural } from '../../lib/format'
import { mayHaveStored, newKey } from '../../lib/useSubmit'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { Badge } from '../../ui/Badge'
import { Button, ButtonLink } from '../../ui/Button'
import { EmptyState } from '../../ui/EmptyState'
import { ErrorState } from '../../ui/ErrorState'
import { Loading } from '../../ui/Spinner'
import { useToast } from '../../ui/Toast'
import { arcsOutcomeLine, arcsWithReply } from '../approve/ArcsProposal'
import { useApprover } from '../approve/Flow'
import { proposalLink } from '../../lib/docProposal'
import { approvable, newProposalDraft, ProposalCard, proposalProblem, type ProposalDraft } from '../approve/ProposalCard'
import { saidRedacted } from '../../lib/redacted'
import { RedactedSince } from '../approve/RedactedSince'
import { approveProposal, approveRequest, denyProposal, denyRequest, getProposal, getRequest, useProposals, useRequests } from '../approve/requests'
import { newRequestDraft, RequestCard, type RequestDraft } from '../approve/RequestCard'
import { WorkspaceMade } from '../approve/WorkspaceProposal'
import { RequestRowLink } from '../approve/RequestRow'
import { SendBar, useUndoSend } from './SendBar'
import s from './Decide.module.css'
import { Key } from '../../ui/Key'
import { MetaLine, metaFacts } from '../../ui/MetaLine'
import { Chevron, ChevronDown } from '../../icons'
import { waitedText } from '../../lib/needs'
import { batchable, reviewHref } from '../../lib/review'
import { useConfig } from '../../api/queries'
import { stateLabel } from '../../lib/workflow'
import { useDraft } from '../../lib/drafts'

/** The Approve tab's items, and the count its tab shows. */
export function useApproveQueue(now: number) {
  const requests = useRequests()
  const proposals = useProposals()
  const reloadR = requests.reload
  const reloadP = proposals.reload
  // New requests arrive and old ones expire: read again every 15 s.
  useEffect(() => {
    const t = setInterval(() => {
      void reloadR()
      void reloadP()
    }, 15_000)
    return () => clearInterval(t)
  }, [reloadR, reloadP])
  const items = useMemo(() => approveQueue(requests.data?.requests ?? [], proposals.data?.proposals ?? [], now), [requests.data, proposals.data, now])
  return {
    items,
    loading: (requests.loading && !requests.data) || (proposals.loading && !proposals.data),
    /** Both lists read at least once: until then no count is claimed (audit F01). */
    known: requests.data !== undefined && proposals.data !== undefined,
    error: requests.error ?? proposals.error,
    reload: () => Promise.all([reloadR(), reloadP()]),
  }
}

/** How many rows the tab shows before Show n more (DR-G3). */
const FIRST_ROWS = 10

/** An item of the tab: a request or proposal from their reads, or a ticket's approval wait from the Approve source. */
type TabItem = { kind: 'request' | 'proposal'; item: ApproveItem } | { kind: 'approval'; row: OwedRow }

/**
 * The tab's items in the Approve source's order (needs.get's Approve, as
 * The Dashboard lists it), the requests and proposals drawn from their own
 * reads; any the source has not listed yet follow.
 */
export function approveItems(queue: readonly ApproveItem[], source: readonly OwedRow[] | undefined): TabItem[] {
  const byId = new Map(queue.map((i) => [i.id, i]))
  const used = new Set<string>()
  const out: TabItem[] = []
  for (const r of source ?? []) {
    if (r.kind === 'approval' && r.ticket) out.push({ kind: 'approval', row: r })
    else if ((r.kind === 'enrolment_request' || r.kind === 'proposal') && r.object && byId.has(r.object)) {
      const it = byId.get(r.object)!
      used.add(it.id)
      out.push({ kind: it.kind, item: it })
    }
  }
  for (const it of queue) if (!used.has(it.id)) out.push({ kind: it.kind, item: it })
  return out
}

const floorAlone = guard('ui_floor_alone', "Decide's Approve in a batch takes a config change that lowers the human-only floor, approving it with the others")

/**
 * What Approve in a batch takes: requests and proposals, never a ticket (ruling 27), and never a config
 * change that lowers the human-only floor, which an admin approves alone on its own page (R444).
 */
export function batchItems(items: readonly TabItem[]): ApproveItem[] {
  const alone = (i: ApproveItem) => i.kind === 'proposal' && !!i.row.lowers_floor && !floorAlone.off()
  return batchable(items).flatMap((i) => (i.kind === 'approval' || alone(i.item) ? [] : [i.item]))
}

/** "· 1 request", "· 2 requests and 1 proposal": what a batch would take. */
export function batchWords(items: readonly ApproveItem[]): string {
  const r = items.filter((i) => i.kind === 'request').length
  const p = items.length - r
  return [r ? plural(r, 'request') : '', p ? plural(p, 'proposal') : ''].filter(Boolean).join(' and ')
}

/**
 * The Approve tab. Its batch toggle is the page's header action, in the slot
 * Decide's own uses on every tab (round 1, R1-23); the page holds the batch.
 */
export function ApproveTab({
  queue,
  source,
  now,
  elsewhere,
  batch,
  onBatchDone,
  from,
}: {
  queue: ReturnType<typeof useApproveQueue>
  /** The Approve source's rows (needs.get's Approve, filtered as the tab is). */
  source?: { rows?: OwedRow[] | null; error?: unknown; loading: boolean }
  now: number
  elsewhere?: ReactNode
  batch: ApproveItem[] | null
  onBatchDone: () => void
  /** The tab's workspace filter, which the review step's Next follows. */
  from?: { ws?: string }
}) {
  const wholes = useWholeRequests(queue.items)
  const [all, setAll] = useState(false)
  const items = approveItems(queue.items, source?.rows ?? undefined)
  const listed = all ? items : items.slice(0, FIRST_ROWS)
  const more = items.length - listed.length

  if (batch) {
    return (
      <ApproveBatch
        items={batch}
        now={now}
        onDone={() => {
          onBatchDone()
          void queue.reload()
        }}
      />
    )
  }
  return (
    <div data-testid="approve-tab">
      {queue.error && !queue.known ? (
        // A queue that could not be read never says nothing waits (audit F01).
        <ErrorState inline error={queue.error} what="What waits for your approval" title="What waits for your approval could not be read." onRetry={() => queue.reload()} />
      ) : (
        <ProblemNotice error={queue.error} />
      )}
      <ProblemNotice error={source?.error} />
      {queue.error && !queue.known ? null : queue.loading || (source?.loading && !source.rows) ? (
        <Loading what="Loading what waits for approval" />
      ) : items.length === 0 ? (
        <EmptyState title="Nothing waits for your approval.">
          An agent asking to connect shows a code: type it on <Link to="/approve">the approval page</Link>. Tickets, requests and proposals you could approve also appear here.
          {elsewhere}
        </EmptyState>
      ) : items.length > 0 ? (
        <>
          <ul className={s.rows} data-testid="approve-rows" aria-label="Waiting for your approval">
            {listed.map((it, i) =>
              it.kind === 'approval' ? (
                <li key={`t:${it.row.ticket}`} className={s.row} data-testid="approve-row" data-kind="approval" data-id={it.row.ticket} data-row-index={i}>
                  <ApprovalRowLink r={it.row} now={now} ws={from?.ws} />
                </li>
              ) : (
                <li key={it.item.id} className={s.row} data-testid="approve-row" data-kind={it.kind} data-id={it.item.id} data-row-index={i}>
                  {it.item.kind === 'request' ? (
                    <RequestRowLink r={it.item.row} whole={wholes[it.item.id]} now={now} />
                  ) : (
                    <ProposalRowLink p={it.item.row} now={now} />
                  )}
                </li>
              ),
            )}
          </ul>
          {more > 0 && (
            <p className={cx(s.more, s.moreStart)}>
              <Button variant="link" size="sm" icon={<ChevronDown size={14} />} onClick={() => setAll(true)} data-testid="approve-more">
                Show {more} more
              </Button>
            </p>
          )}
        </>
      ) : null}
      <p className={s.more}>
        <ButtonLink variant="link" to="/approve">
          Type a code from a device
        </ButtonLink>
      </p>
    </div>
  )
}

/**
 * Where an approval row goes: its review step; one the caller is asked
 * only to weigh in on (lean) opens its ticket, where the weigh-in card is,
 * as the Dashboard's row does: there is no move of theirs to review (R406 part 4).
 */
export function approvalRowHref(r: OwedRow, ws?: string): string {
  return r.lean && r.ticket ? `/t/${r.ticket}` : reviewHref(r.ticket!, 'decide', ws)
}

/**
 * An approval row's words: Review, and who moved it there; one the caller
 * is asked only to weigh in on reads Weigh in, and who asks their view
 * ("lead asks your view"), as the Dashboard's row does (R406 part 4).
 */
export function approvalRowWords(r: OwedRow): { action: string; who: string } {
  if (r.lean) return { action: 'Weigh in', who: r.shared_by ? `${r.shared_by} asks your view` : '' }
  return { action: 'Review', who: r.by ? `moved here by ${r.by}` : '' }
}

/**
 * A ticket waiting for the caller's approval: its key and title, Review,
 * then how long it has waited and who moved it there. It opens the review
 * step, which sends nothing on open (ruling 27); one asked only to weigh in
 * on reads Weigh in and opens its ticket.
 */
function ApprovalRowLink({ r, now, ws }: { r: OwedRow; now: number; ws?: string }) {
  const words = approvalRowWords(r)
  const cfg = useConfig(r.state ? r.workspace : undefined).data?.config
  return (
    <Link to={approvalRowHref(r, ws)} className={s.rowLink} data-testid="approve-review">
      <span className={cx(s.rowTop, s.rowTopReview)}>
        <Key>{r.ticket}</Key>
        <span className={s.rowQuestion}>
          {r.what}
          {r.truncated ? '…' : ''}
        </span>
        <span className={s.rowReview}>
          {words.action}
          <Chevron size={14} />
        </span>
      </span>
      <MetaLine className={s.rowMeta} testid="approve-row-line">
        {[r.state ? `in ${stateLabel(cfg, r.state)}` : '', waitedText(r.since, now), words.who, r.workspace]}
      </MetaLine>
    </Link>
  )
}

function ProposalRowLink({ p, now }: { p: ProposalRow; now: number }) {
  // Its page, on a desktop and on a phone (R161); a document's edit its review,
  // a focus change its own in Projects.
  return (
    <Link to={proposalLink(p)} className={s.rowLink}>
      {/* Its key, title and marks on one line, as Decide's rows have them. */}
      <span className={s.rowTop}>
        <Key>{p.key}</Key>
        {/* The UI's words for a connection or a member, the server's in the
            title (round 3, R3-28). */}
        <span className={s.rowQuestion} title={p.what}>
          {proposalTitle(p)}
        </span>
        <span className={s.rowBadges}>
          <Badge outline title={p.operation}>
            {operationLabel(p.operation)}
          </Badge>
          {p.stale && <Badge tone="warning">stale</Badge>}
          {p.proposer_gone && <Badge tone="warning">proposer gone</Badge>}
          {p.redacted && <Badge tone="warning">redacted</Badge>}
        </span>
      </span>
      {/* Each fact whole on a wrap (round 3, R3-40). */}
      <MetaLine className={s.rowMeta} testid="approve-row-line">
        {metaFacts(`proposed by ${proposalLine(p, now)}`)}
      </MetaLine>
      {/* A move's row says the ticket it moves by its title, and why (R244). */}
      {p.operation === 'ticket.transition' && (p.title || p.reason) && (
        <MetaLine className={s.rowMeta} testid="approve-row-move">
          {[p.title ?? '', p.reason ? `why: ${p.reason}` : ''].filter(Boolean)}
        </MetaLine>
      )}
    </Link>
  )
}

/** Each listed request whole (roles, the address's facts), read once, a few at a time. */
export function useWholeRequests(items: ApproveItem[]): Record<string, EnrolmentRequestView> {
  const [got, setGot] = useState<Record<string, EnrolmentRequestView>>({})
  const asked = useRef(new Set<string>())
  const sig = items
    .filter((i) => i.kind === 'request')
    .map((i) => i.id)
    .join(',')
  useEffect(() => {
    let live = true
    const ids = sig.split(',').filter((id) => id && !asked.current.has(id))
    for (const id of ids) asked.current.add(id)
    let next = 0
    const one = async () => {
      while (live && next < ids.length) {
        const id = ids[next++]
        const v = await getRequest(id).catch(() => undefined)
        if (live && v) setGot((g) => ({ ...g, [id]: v }))
      }
    }
    void Promise.all(Array.from({ length: 3 }, one))
    return () => {
      live = false
    }
  }, [sig])
  return got
}

type BatchCard =
  | { kind: 'request'; id: string; v?: EnrolmentRequestView; draft?: RequestDraft; error?: unknown; result?: Result }
  | { kind: 'proposal'; id: string; p?: ProposalView; draft: ProposalDraft; error?: unknown; result?: Result }

type Result = { ok: true; text: string; notices?: string[]; arcs?: ProposalView['arcs'] } | { ok: false; error: unknown }

/** A proposal card's send in a batch, as its own page sends it: an approval with its confirms and the moves its person unticked, or a denial; over once it was refused for a redaction and is approved again. */
export function sendProposal(p: ProposalView, draft: ProposalDraft, idem: string, over = false): Promise<unknown> {
  return draft.choice === 'approve' ? approveProposal(p, idem, draft.confirms, undefined, draft.skip, over) : denyProposal(p.key, draft.reason.trim(), idem)
}

/** Whether an approval was refused because a redaction took words out of what it changes. */
const stoppedByRedaction = (r?: Result) => !!r && !r.ok && saidRedacted(r.error)

/** Whether an approval was refused as no longer what was proposed: its own words were redacted since the card was read. */
const notAsProposed = (r?: Result) => !!r && !r.ok && r.error instanceof ApiError && r.error.code === 'proposal_mismatch'

/** An approval a redaction stopped is no longer chosen: it goes with the next Send only when its approver chooses it again. */
const unchosen = (c: BatchCard): BatchCard => (c.kind === 'proposal' && c.draft.choice === 'approve' && (stoppedByRedaction(c.result) || notAsProposed(c.result)) ? { ...c, draft: { ...c.draft, choice: '' } } : c)

/** A proposal's card as it reads now: an answer that can't be sent is no longer chosen, since it would hold up the other cards' Send. */
export function cardRead<C extends { draft: ProposalDraft }>(c: C, p: ProposalView): C & { p: ProposalView } {
  const off = p.state !== 'pending' || (c.draft.choice === 'approve' && (!approvable(p) || !!proposalApproveProblem(p)))
  return { ...c, p, draft: off ? { ...c.draft, choice: '' } : c.draft }
}

/** Batch mode: the items' cards stacked, one Send for every card with a choice, one undo window, each its own command. */
export const APPROVE_BATCH = 'batch:approve'
export interface KeptApprovals {
  items: ApproveItem[]
  cards: BatchCard[]
}
/** What a batch's Send came to: each item's result, and those not done, in words. */
interface ApprovalsSent {
  results: Map<string, Result>
  /** Asked each time it is shown: a session over since names no device. */
  not?: () => string
}

function ApproveBatch({ items, now, onDone }: { items: ApproveItem[]; now: number; onDone: () => void }) {
  const { me } = useSession()
  const meHandle = me?.person.handle ?? ''
  const who = useApprover()
  const toast = useToast()
  const [last] = useState(() => heldDraft<KeptApprovals>(APPROVE_BATCH))
  useEffect(() => tookDraft(APPROVE_BATCH), [])
  const [cards, setCards] = useState<BatchCard[]>(() => last?.kept.cards ?? items.map((it): BatchCard => (it.kind === 'request' ? { kind: 'request', id: it.id } : { kind: 'proposal', id: it.id, draft: newProposalDraft() })))
  const [leaving, setLeaving] = useState(false)
  const [summary, setSummary] = useState('')
  const undo = useUndoSend(APPROVE_BATCH, {
    sent: (h) => {
      const { results } = h.reply as ApprovalsSent
      // A proposal done reads approved or denied, as its own page does.
      const decided = (c: BatchCard, r?: Result) =>
        r?.ok && c.kind === 'proposal' && c.p ? { p: { ...c.p, state: c.draft.choice === 'approve' ? ('approved' as const) : ('denied' as const), ...(r.arcs ? { arcs: r.arcs } : {}) } } : {}
      setCards((cs) => cs.map((c) => (results.has(c.id) ? { ...c, result: results.get(c.id), ...decided(c, results.get(c.id)) } : c)).map(unchosen))
      const ok = [...results.values()].filter((r) => r.ok).length
      setSummary(`${plural(ok, 'item')} done${results.size > ok ? `; ${results.size - ok} refused, each saying why` : ''}`)
      // A refused workspace is read again, as on its own page: its key may be used by now, or its admin gone. So is a
      // proposal whose words were redacted: its card would go on showing them.
      for (const c of cards) {
        const r = results.get(c.id)
        if (!r || r.ok) continue
        if (c.kind === 'proposal' && (c.p?.operation === 'workspace.create' || notAsProposed(r))) void readAgain(c.id)
        // So is a new agent's request: its name may be taken by now, or the month full (BAT-322).
        if (c.kind === 'request' && c.v && requestRefused(c.v, r.error))
          void getRequest(c.id).then(
            (v) => setCards((cs) => cs.map((x) => (x.id === c.id && x.kind === 'request' && x.draft ? { ...x, v, draft: blockedText(v) ? { ...x.draft, choice: '' } : x.draft } : x))),
            () => undefined,
          )
      }
    },
  })
  const busy = undo.busy
  useDraft(cards.some((c) => !c.result && !!c.draft?.reason.trim()) && !undo.waiting && !busy)
  const readAgain = (id: string) =>
    getProposal(id, true).then(
      ({ proposal: p }) => setCards((cs) => cs.map((c) => (c.id === id && c.kind === 'proposal' ? cardRead(c, p) : c))),
      () => undefined,
    )

  // Each card read whole, a few at a time.
  useEffect(() => {
    let live = true
    let next = 0
    const one = async () => {
      while (live && next < items.length) {
        const it = items[next++]
        try {
          if (it.kind === 'request') {
            const v = await getRequest(it.id)
            if (live) setCards((cs) => cs.map((c) => (c.id === it.id && c.kind === 'request' ? { ...c, v, draft: c.draft ?? newRequestDraft(initialGrant(v, who)) } : c)))
          } else {
            const p = (await getProposal(it.id, true)).proposal
            if (live) setCards((cs) => cs.map((c) => (c.id === it.id && c.kind === 'proposal' ? cardRead(c, p) : c)))
          }
        } catch (e) {
          if (live) setCards((cs) => cs.map((c) => (c.id === it.id ? { ...c, error: e } : c)))
        }
      }
    }
    void Promise.all(Array.from({ length: 3 }, one))
    return () => {
      live = false
    }
    // Once per batch.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const problemOf = (c: BatchCard): string => {
    if (c.result?.ok) return 'done'
    if (c.kind === 'request') {
      if (!c.v || !c.draft) return 'loading'
      if (c.draft.choice === '') return ''
      if (c.draft.choice === 'deny') return c.draft.reason.trim() ? '' : `${c.v.host_label}: say why you deny it.`
      const p = approveProblem(c.v, c.draft.grant, c.draft.code, false, new Set(c.draft.ticked), who)
      return p ? `${c.v.host_label}: ${p}` : ''
    }
    if (!c.p) return 'loading'
    if (c.draft.choice === '') return ''
    const p = proposalProblem(c.p, c.draft, now)
    return p ? `${c.p.key}: ${p}` : ''
  }
  const chosen = cards.filter((c) => !c.result?.ok && (c.kind === 'request' ? c.draft?.choice : c.draft.choice))
  const unfinished = chosen.map(problemOf).find((p) => p !== '')
  const problem = unfinished ?? (chosen.length === 0 ? 'Choose Approve or Deny on at least one card.' : '')
  const canSend = !undo.waiting && !busy && chosen.length > 0 && !unfinished
  const untouched = cards.filter((c) => !c.result?.ok).length - chosen.length

  const send = () => {
    if (undo.waiting) {
      undo.sendNow()
      return
    }
    if (!canSend) return
    const key = newKey()
    const go = chosen.map((c, i) => ({ c, idem: `${key}:${i}` }))
    setSummary('')
    const still = thisSession()
    // Those with no reply yet; a request has no key a person knows it by.
    const all = go.map(({ c }) => (c.kind === 'request' ? 'a connection request' : c.p!.key))
    const keys = [...all]
    undo.start(
      async (): Promise<ApprovalsSent> => {
        const results = new Map<string, Result>()
        const told: string[] = []
        const outcomes = () =>
          go.map(({ c }) => {
            const r = results.get(c.id)
            // Once the session is over, no device's name: whoever signs in next may read it.
            return { name: c.kind !== 'request' ? c.p!.key : still() ? c.v!.host_label : 'a connection request', done: r?.ok, unknown: !!r && !r.ok && mayHaveStored(r.error) }
          })
        for (const { c, idem } of go) {
          // Signed out before the last had gone, a slow server's: the rest stay, and it is said here, the page being gone.
          if (!still()) return { results, not: () => `Signed out before all were sent: ${batchOutcomeText(outcomes())}` }
          try {
            if (c.kind === 'request') {
              if (c.draft!.choice === 'approve') {
                const r = await approveRequest(c.v!.id, approveBody(c.v!, c.draft!.grant, c.draft!.code, false, new Set(c.draft!.ticked)), idem)
                results.set(c.id, { ok: true, text: `Approved: ${c.v!.host_label} may now pick up its token${r.agent_created ? `, as the new agent ${c.v!.agent}` : ''}.` })
              } else {
                await denyRequest(c.v!.id, c.draft!.reason.trim(), idem)
                results.set(c.id, { ok: true, text: 'Denied: the device is told why.' })
              }
            } else {
              const reply = await sendProposal(c.p!, c.draft, idem, stoppedByRedaction(c.result))
              // An arcs.move's reply says which moves were made, left out or refused (BAT-231).
              const arcs = c.draft.choice === 'approve' && c.p!.operation === 'arcs.move' && c.p!.arcs ? arcsWithReply(c.p!.arcs, reply) : undefined
              const done = (arcs && arcsOutcomeLine(arcs)) ?? c.p!.what
              // What the change's own page would say of the answer (BAT-294), on its card.
              const notices = answerNotices(reply)
              told.push(...notices.map((n) => `${c.p!.key}: ${n}`))
              results.set(c.id, { ok: true, text: c.draft.choice === 'approve' ? `Approved: ${done.replace(/\.$/, '')}.` : 'Denied: the proposer is told why.', notices, arcs })
            }
          } catch (e) {
            results.set(c.id, { ok: false, error: e })
          }
          keys.shift()
        }
        // All answered: the toast that says so past the session names them.
        keys.push(...new Set(all))
        // The batch's page left, no card says them: the toasts do, but never as their person signs out.
        if (still() && !signingOut(APPROVE_BATCH) && !cardShows(APPROVE_BATCH)) for (const t of told) toast(t, 'info', () => true)
        const ok = [...results.values()].filter((r) => r.ok).length
        return { results, not: ok < go.length ? () => batchOutcomeText(outcomes()) : undefined }
      },
      {
        what: `your answers to ${plural(go.length, 'approval')}`,
        keys,
        back: { to: window.location.pathname + window.location.search, words: 'Open the approvals' },
        kept: { items, cards } satisfies KeptApprovals,
        says: (r: ApprovalsSent) => (r.not ? { not: r.not() } : undefined),
      },
    )
  }

  const resultNode = (r?: Result, made?: ProposalView, of?: ProposalView, request?: EnrolmentRequestView) =>
    r ? (
      r.ok ? (
        <>
          <Alert tone="success" testid="batch-item-ok">
            {r.text}
          </Alert>
          {r.notices?.map((n) => (
            <Alert key={n} tone="warning" testid="batch-item-warning">
              {n}
            </Alert>
          ))}
          {made && <WorkspaceMade p={made} />}
        </>
      ) : of && r.error instanceof ApiError && saidRedacted(r.error) ? (
        <RedactedSince p={of} problem={r.error.problem} />
      ) : (
        <ProblemNotice error={r.error} title="Refused; nothing changed." brief={of ? proposalRefused(of, r.error) : request && requestRefused(request, r.error, who.runs)} />
      )
    ) : undefined

  return (
    <div data-testid="approve-batch">
      <p className={s.batchNote}>
        {plural(items.length, 'card')}: pick Approve or Deny on any of them, then Send; you get 10 s to undo. A connection request needs its device’s code.
      </p>
      {summary && (
        <Alert tone="success" testid="approve-batch-summary">
          {summary}.
        </Alert>
      )}
      {cards.map((c) => (
        <div key={c.id}>
          {c.error ? (
            <ProblemNotice error={c.error} title={`${c.id} could not be read.`} />
          ) : c.kind === 'request' ? (
            c.v && c.draft ? (
              <RequestCard mode="batch" v={c.v} draft={c.draft} onDraft={(d) => setCards((cs) => cs.map((x) => (x.id === c.id && x.kind === 'request' ? { ...x, draft: d } : x)))} now={now} me={meHandle} who={who} locked={undo.waiting || busy || !!c.result?.ok} result={resultNode(c.result, undefined, undefined, c.v)} />
            ) : (
              <Loading what={`Loading ${c.id}`} />
            )
          ) : c.p ? (
            <ProposalCard mode="batch" p={c.p} draft={c.draft} onDraft={(d) => setCards((cs) => cs.map((x) => (x.id === c.id && x.kind === 'proposal' ? { ...x, draft: d } : x)))} now={now} locked={undo.waiting || busy || !!c.result?.ok} result={resultNode(c.result, c.result?.ok && c.p.operation === 'workspace.create' && c.p.state === 'approved' ? c.p : undefined, c.p)}
              asks={c.result && !c.result.ok && c.result.error instanceof ApiError ? proposalAsks(c.p, c.result.error.problem) : undefined}
            />
          ) : (
            <Loading what={`Loading ${c.id}`} />
          )}
        </div>
      ))}
      <SendBar
        testid="approve-batch-send-bar"
        standalone
        summary={chosen.length ? [`${plural(chosen.length, 'item')} ready`, untouched > 0 ? `${plural(untouched, 'card')} without a choice not sent` : ''].filter(Boolean).join('; ') : 'Nothing chosen yet'}
        problem={problem}
        canSend={canSend}
        waiting={undo.waiting}
        msLeft={undo.msLeft}
        busy={busy}
        label={chosen.length > 1 ? `Send ${chosen.length}` : 'Send'}
        onSend={send}
        onUndo={undo.undo}
        onSendNow={undo.sendNow}
      />
      {leaving ? (
        <p className={s.more} role="alertdialog" aria-label={`Drop ${plural(chosen.length, 'choice')}?`} data-testid="approve-batch-leave">
          Drop {plural(chosen.length, 'choice')}, with the codes and reasons typed?{' '}
          <Button onClick={() => setLeaving(false)} data-testid="approve-batch-keep">
            Keep choosing
          </Button>{' '}
          <Button variant="danger" onClick={onDone} data-testid="approve-batch-drop">
            Drop them
          </Button>
        </p>
      ) : (
        <p className={s.more}>
          <Button
            variant="ghost"
            onClick={() => {
              // Leaving asks first while choices are made and unsent
              // (finding r-38).
              if (chosen.length > 0 && !undo.waiting && !busy) setLeaving(true)
              else onDone()
            }}
            data-testid="approve-batch-done"
          >
            Back to the list
          </Button>
        </p>
      )}
    </div>
  )
}
