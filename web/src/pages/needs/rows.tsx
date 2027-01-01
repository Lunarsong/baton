// The Dashboard's rows (slice 2c plan, section 6; needs.html and needs-phone.html):
// a row is a summary. The workspace's tile, the key and what waits, then what
// waiting costs ("blocks PB-4 · escalates Mon 12:00"), who asked or moved it
// and when; the row's link opens its detail (a decision's card, a ticket's
// review step, a request's or proposal's card, the question on its ticket).
// Only Mark answered…, Reply, Close, an item's check box, Assign… and
// Reclassify… act from a row, each a quiet button; nothing approves (R64,
// ruling 27). A row says
// the same at every width; only the wrapping differs. /owed and a role's
// page list the same rows.
import { createContext, useContext, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import { getEntry, needsKeys, needsSection, useConfig, useMembers, useTeamMembers, useTicket } from '../../api/queries'
import type { CheckRow, Config, EnrolmentRequestRow, EnrolmentRequestView, EntryView, ItemRow, MemberView, OwedLatest, OwedRow, Target, TicketView } from '../../api/types'
import { MadeActions } from '../../components/EndAllowed'
import { MadeAgentUndo, MadeAgentWords } from '../../components/MadeAgent'
import { useMoveFlow, type MoveSubject } from '../../components/MoveFlow'
import { invalidate, useApi } from '../../api/useApi'
import { Markdown } from '../../components/Markdown'
import { ProblemNotice, problemOf } from '../../components/ProblemNotice'
import { Check, Chevron, Clock, Layout as LayoutIcon, Note, Reply } from '../../icons'
import { cx } from '../../lib/cx'
import { TYPE_LABELS } from '../../lib/entries'
import { ago, atDayClock, dayClock } from '../../lib/format'
import { useOverflow } from '../../lib/hooks'
import { lookWords } from '../../lib/looks'
import { notMovedOf } from '../../lib/notMoved'
import { plainText } from '../../lib/markdown'
import { problemText } from '../../lib/problem'
import { categoryOf, eitherStateLabel, stateLabel } from '../../lib/workflow'
import { ARC_CLOSED, FIXED_BY, MERGED, alsoHoldsWords, arcStepsMeta, arcStepsWords, askWords, owedId, assignTarget, checkHref, checkKey, dueSoon, forWords, fyiMarkers, groupWords, isArcLine, leftText, overdueText, partyWords, refusedWords, reviewWords, rowHref, rowKey, rowTitle, satisfiedWords, sinceText, waitedText, SECTION_NAMES, type SectionName } from '../../lib/needs'
import { groupApprovalHead, projectLine, typeLine, type ArcBrief, type NeedsGroup } from '../../lib/needsGroup'
import { StepsLine } from '../../ui/StepsLine'
import { CoordChip } from '../../ui/CoordChip'
import { mayTakeLine } from '../../lib/coordinators'
import { requestRowLine } from '../../lib/approvals'
import { arcApprovalHead, arcApprovalState, arcRowHref, focusReason, whenWords, type NeedsPlace } from '../../lib/arcNeeds'
import { arcPhase, plannedWords } from '../../lib/arcPage'
import { arcWorkflowOf, dueWords, finishedWord } from '../../lib/arcs'
import { changeItems, draftOf, keepPlace, proposalHead, proposedFocus } from '../../lib/focusDraft'
import type { components } from '../../api/schema'
import { readPlanTally, useFocus } from '../arcs/data'
import { newKey } from '../../lib/useSubmit'
import { useSession } from '../../session'
import { Button, ButtonLink } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { useToast } from '../../ui/Toast'
import { Avatar, type WhoKind } from '../../ui/Who'
import { metaFacts } from '../../ui/MetaLine'
import { WorkspaceTile } from '../../ui/WorkspaceTile'
import { requestSentence } from '../approve/RequestRow'
import { AssignDialog } from '../ticket/AssignDialog'
import { DUPLICATE, MergeDialog, UnmergeDialog, unmergeTo } from '../ticket/Merge'
import { fixedReason, mergedWay, notDuplicateWords } from '../../lib/findRows'
import { answeredAsk, askedWords, AskedActions, readAnswer, replyAsk } from './asked'
import { useWordsAtPress, type RowWords } from '../../lib/answerWords'
import { GivenTo, QuestionMoved } from '../../components/AnswerWords'
import s from './Needs.module.css'
import { openKind } from '../../lib/needsOpen'
import { useOnRedaction } from '../../lib/redacted'
import { RowOpen, useHoldList, useInPlace } from './inPlace'
import { OpenDecision } from './OpenDecision'
import { OpenTicket } from './OpenTicket'
import { RowPick } from './ApproveSelected'

/** Each handle's kind, from the members of the workspaces named: a person is a circle, an agent a squircle. */
export function useKinds(wss: readonly string[]): (handle: string) => WhoKind {
  const read = useTeamMembers(wss.length ? wss : null)
  return useMemo(() => {
    const kinds = new Map<string, WhoKind>()
    for (const w of read.data ?? []) for (const m of w.members) kinds.set(m.handle, m.kind as WhoKind)
    return (h: string) => kinds.get(h)
  }, [read.data])
}

/** A workspace's tile in a row: its key drawn, its name heard and shown on hover (S6). */
export function RowTile({ ws }: { ws?: string }) {
  const { membership } = useSession()
  const name = ws ? (membership(ws)?.name ?? ws) : ''
  if (!ws) return <span className={s.tileBox} aria-hidden="true" />
  return (
    <span className={s.tileBox} title={name}>
      <WorkspaceTile ws={ws} />
      <span className="sr-only">{name}</span>
    </span>
  )
}

/** A face and a handle in a row's meta: "moved here by [R1] rev-1". */
function Face({ handle, kind }: { handle: string; kind: WhoKind }) {
  return (
    <span className={s.who}>
      <Avatar handle={handle} kind={kind} size={20} />
      {handle}
    </span>
  )
}

/**
 * The meta line's parts, each but the first led by its dot (drawn by CSS,
 * so the line's words read without it), so the dot wraps with the part
 * after it and a line never ends with one.
 */
function Meta({ children, noLead }: { children: ReactNode[]; /** A line never begins with a dot either. */ noLead?: boolean }) {
  return (
    <span className={cx(s.meta, noLead && s.noLead)} data-testid="needs-row-meta">
      {parts(children).map((p, i) => (
        <span key={i} className={s.part}>
          {i > 0 && <span className={s.dot} aria-hidden="true" data-meta-dot="" />}
          {p}
        </span>
      ))}
    </span>
  )
}

/** Overdue, or a request's last minutes, in words with its clock, in the warning's tone; null when neither. */
function due(r: OwedRow, now: number): ReactNode {
  if (r.overdue && r.due_at) {
    return (
      <span className={s.due} data-testid="needs-row-due">
        <Clock size={14} />
        {overdueText(r.due_at, now)}
      </span>
    )
  }
  if (r.due_at && dueSoon(r, now)) {
    return (
      <span className={s.due} data-testid="needs-row-due">
        <Clock size={14} />
        {leftText(r.due_at, now)}
      </span>
    )
  }
  return null
}

/** The row's meta: what waiting costs, then where it stands, who and when; typed says its type and state lead it, so an approval's state is not said again. */
function rowMeta(
  r: OwedRow,
  now: number,
  me: string,
  kindOf: (h: string) => WhoKind,
  request?: EnrolmentRequestRow,
  whole?: EnrolmentRequestView,
  nameOf?: (ws: string) => string,
  stateName: (key: string) => string = (key) => key,
  review?: { ask?: string; also?: string },
  typed = false,
): ReactNode[] {
  const late = due(r, now)
  // Whom a decision, approval or proposal is for (R406), after its time.
  const whom = forWords(r, me)
  const forFact = whom ? (
    <span key="for" className={cx(s.nw, r.for && s.forYou)} data-testid="needs-row-for">
      {whom}
    </span>
  ) : null
  const costs = (r.cost ?? '').split(' · ').filter(Boolean)
  const cost = costs.map((c, i) => (
    <span key={`c${i}`} className={s.cost}>
      {c}
    </span>
  ))
  switch (r.kind) {
    case 'decision':
      return [
        late,
        forFact,
        ...cost,
        r.looks ? (
          <span className={s.tag} key="looks">
            <LayoutIcon size={12} />
            {lookWords(r.looks)}
          </span>
        ) : null,
        r.decision_kind ?? null,
        r.by ? `asked by ${r.by}, ${ago(r.since, now)}` : ago(r.since, now),
      ]
    case 'ratification':
      return [late, ...cost, `answered ${ago(r.since, now)}`]
    case 'review': {
      // needs-3.html: when it goes stale, what it blocks, how long in its
      // state, what its writer asks, whose it is, and who else holds its role.
      const w = reviewWords(r, now, stateName)
      return [
        w.stale ? (
          <span className={s.due} data-testid="needs-row-due">
            <Clock size={14} />
            {w.stale}
          </span>
        ) : null,
        ...cost,
        w.age,
        review?.ask ? <span data-testid="needs-row-ask">{review.ask}</span> : null,
        w.whose ?? null,
        review?.also ? <span data-testid="needs-row-also">{review.also}</span> : null,
      ]
    }
    case 'approval':
      return [
        late,
        forFact,
        r.state && !typed ? `in ${stateName(r.state)}` : null,
        waitedText(r.since, now),
        r.urgency && r.urgency !== 'normal' ? r.urgency : null,
        r.by ? (
          <span className={s.nw}>
            moved here by <Face handle={r.by} kind={kindOf(r.by)} />
          </span>
        ) : null,
      ]
    case 'enrolment_request':
      // The request's own words where the requests read holds it, as Team's
      // and the Approve tab's rows say them, each workspace by its name and
      // the role asked there ("Project A as implementer", needs.html); its
      // time left leads.
      return [late, 'connection request', ...(request ? metaFacts(requestRowLine(request, now, whole, undefined, nameOf)).filter((f) => !/ left$|^expired$/.test(f)) : [`asked ${ago(r.since, now)}`])]
    case 'proposal':
      // A move's names its ticket by title (R244).
      return [late, forFact, r.operation === 'doc.save' ? 'document change' : 'proposal', r.title ?? null, r.by ? `by ${r.by}` : null, `asked ${ago(r.since, now)}`, r.reason && focusReason(r) === undefined ? `why: ${plainText(r.reason, { cut: r.truncated })}` : null]
    case 'question': {
      const whom = r.owed_by ? partyWords(r.owed_by, me) : ''
      const asker = r.by ? <Face handle={r.by} kind={kindOf(r.by)} /> : null
      const asked = whom ? (
        <span className={s.nw}>
          {asker} asked {whom}
        </span>
      ) : (
        <span>
          <span className={s.nw}>{asker} asked,</span> {unnamedWords(r.why)}
        </span>
      )
      return [...cost, asked, ago(r.since, now), correctedWords(r, now)]
    }
    case 'items':
      return [r.title ?? null, `the oldest ${sinceText(r.since, now)}`]
    case 'ticket': {
      const target = assignTarget(r)
      return [target ? `${target} has no assignee` : cost, r.by === me ? 'you added the wait' : r.by ? `added by ${r.by}` : null, sinceText(r.since, now)]
    }
    case 'external':
      return [r.by === me ? 'you asked' : r.by ? `${r.by} asked` : null, sinceText(r.since, now)]
    default:
      return [...cost, sinceText(r.since, now)]
  }
}

/** When a question's words last changed since it was asked: corrected, or a correction taken back (BAT-325). */
function correctedWords(r: OwedRow, now: number): string | null {
  if (r.taken_back) return `correction taken back ${dayClock(r.taken_back, now)}`
  return r.corrected ? `corrected ${dayClock(r.corrected, now)}` : null
}

/** Why a question that names no one is in this list (needs.get's why), after who asked it. */
export function unnamedWords(why: OwedRow['why']): string {
  switch (why) {
    case 'mentioned':
      return 'mentioning you'
    case 'coordinator':
      return 'naming no one; it waits on the coordinators'
    case 'responsible':
      return 'naming no one; you are responsible for it'
    case 'any_human':
      return 'naming no one'
  }
  return 'naming no one; you are assigned'
}

/** The row's meta parts, with nothing empty among them: a dot never leads a line. */
function parts(xs: ReactNode[]): ReactNode[] {
  return xs.filter((x) => x !== null && x !== undefined && x !== false && x !== '')
}

/**
 * One owed row. Its link covers the row; its actions sit above the link.
 * Unblock's items row lists the viewer's open items on the ticket with their
 * check boxes.
 */
export function OwedRowView({
  r,
  now,
  kindOf,
  onChanged,
  testid = 'needs-row',
  asked,
  readOnly,
  request,
  requestWhole,
  fresh,
}: {
  r: OwedRow
  now: number
  kindOf: (h: string) => WhoKind
  onChanged: () => void
  testid?: string
  /** It appeared at once from the live feed: marked new for a moment (R175). */
  fresh?: boolean
  asked?: boolean
  /** Someone else's row (an owed list of another person, an agent or a role): its words, and no action. */
  readOnly?: boolean
  /** A request row's request, from the requests read, for its words. */
  request?: EnrolmentRequestRow
  /** The request whole, once read, for the role it asks in each workspace. */
  requestWhole?: EnrolmentRequestView
}) {
  const { me, membership } = useSession()
  const handle = me?.person.handle ?? ''
  const key = rowKey(r)
  // An approval row names its state by its label, a ticket's or a project's,
  // read from its workspace's config, which every row of that workspace shares.
  const cfgRead = useConfig((r.kind === 'approval' || r.kind === 'review') && r.state ? r.workspace : undefined).data
  // A Decide or Approve row a coordinator may take too (BAT-D55 A), as the server names it.
  const mayTake = asked || readOnly ? undefined : mayTakeLine(r)
  // A Review row's ask reads the ticket's last hand-off, the read its review
  // step makes; its role's other holders read the workspace's members.
  const review = r.kind === 'review' && !asked
  const handoff = useTicket(review ? r.ticket : undefined).data?.current?.last_handoff
  const members = useMembers(review && r.owed_by?.startsWith('role:') ? r.workspace : undefined).data?.members
  const lines = review ? { ask: askWords(handoff, r.since), also: alsoHoldsWords(r.owed_by, members, handle) } : undefined
  // An approval is an arc's plan or outcome when it waits on the arcs approvers (R279, B-B3).
  const arc = !asked && arcApprovalState(r)
  const title = r.kind === 'enrolment_request' ? (request ? requestSentence(request) : r.what) : rowTitle(r, handle)
  // One of the viewer's questions, answered and waiting on them (R241), or open with a reply (R306).
  const answered = answeredAsk(r) || replyAsk(r)
  const type = useTypeLine(asked ? {} : r)
  // It opens in place (R471): a decision's card, a question's reply box, a ticket's summary.
  const ip = useInPlace()
  const id = owedId(r)
  const opens = ip && !asked && !readOnly ? openKind(r) : undefined
  const isOpen = !!opens && ip?.open === id
  const leaving = !!opens && !!ip?.leaving.has(id)
  // Closed with a draft in it, the item stays, hidden, until the row opens again.
  const drafted = !!opens && !!ip?.drafts.has(id)
  if (!asked && arcRowHref(r, arc)) return <ArcOwedRow r={r} arc={arc} now={now} testid={testid} fresh={fresh} readOnly={readOnly} />
  return (
    <li className={s.row} hidden={leaving || undefined} data-testid={testid} data-kind={r.kind} data-section={r.section} data-ticket={r.ticket} data-object={r.object} data-fresh={fresh ? '' : undefined} data-open-id={opens ? id : undefined} data-open={isOpen ? '' : undefined}>
      {!asked && !readOnly && <RowPick r={r} />}
      <RowTile ws={r.workspace} />
      <div className={s.main}>
        {!asked && <OverLine r={r} kind={r.section} />}
        {opens ? (
          <button type="button" className={s.title} aria-expanded={isOpen} aria-controls={isOpen ? `needs-open-${id}` : undefined} onClick={() => ip?.toggle(id)} data-open-title="" data-testid="needs-row-link">
            {key && <span className={s.key}>{key}</span>}
            <span className={s.txt}>{title}</span>
          </button>
        ) : (
          <Link className={s.title} to={rowHref(r, asked)} data-testid="needs-row-link">
            {key && <span className={s.key}>{key}</span>}
            <span className={s.txt}>{title}</span>
          </Link>
        )}
        {/* Someone else's row says whom it is for by owed_by: its for is theirs (R406). */}
        <Meta>{asked ? askedMeta(r, now, handle) : [type.meta, ...rowMeta(readOnly ? { ...r, for: undefined } : r, now, handle, kindOf, request, requestWhole, (ws) => membership(ws)?.name ?? ws, (st) => eitherStateLabel(cfgRead, st), lines, !!type.meta)]}</Meta>
        {type.below}
        {mayTake && (
          <p className={s.mayTake} data-testid="needs-may-take">
            <CoordChip /> {mayTake}
          </p>
        )}
        {/* An owed decision's or question's ticket under a project; a You asked row draws none (R300). */}
        {!asked && <ArcDetail r={r} />}
        {r.kind === 'question' && r.latest && !asked && !readOnly && <LatestLine l={r.latest} now={now} cut={r.truncated} />}
        {asked && answered && <AnswerLine r={r} />}
        {opens && (isOpen || leaving || drafted) && (
          <RowOpen id={id} kind={SECTION_NAMES[r.section as SectionName] ?? 'Open'} label={[key, String(title)].filter(Boolean).join(' ')} href={rowHref(r)} hidden={!isOpen}>
            {opens === 'decision' ? <OpenDecision id={id} decisionKey={r.object ?? ''} /> : <OpenTicket id={id} ticket={r.ticket ?? ''} ws={r.workspace} question={opens === 'question' && r.object ? { id: r.object, asker: r.by, at: r.since, text: r.what, cut: r.truncated, correction: r.correction, corrected: r.corrected } : undefined} approve={r.kind === 'approval'} />}
          </RowOpen>
        )}
      </div>
      {asked && answered ? <AskedActions r={r} onChanged={onChanged} /> : asked || readOnly ? <Go /> : <RowActions r={r} now={now} onChanged={onChanged} />}
    </li>
  )
}

/** Told when an arc's row shows, so the list can say where the arcs' tickets' updates are. */
export const ArcRowSeen = createContext<(() => void) | undefined>(undefined)

/** The section a row is listed in, its rows' ids in the section's whole order and its count, for an arc row's place ("1 of 2 to approve"). */
export const ArcRowSection = createContext<{ words: string; ids: readonly string[]; of: number } | undefined>(undefined)

/**
 * The Dashboard's read, for a row's project and type lines (R465, R472): the
 * read's arcs, and how the row is drawn, by kind or inside a project's
 * group. Other lists give none, and their rows draw neither line.
 */
export const NeedsRowLines = createContext<{ arcs: ReadonlyMap<string, ArcBrief>; group: NeedsGroup } | undefined>(undefined)

/** Over a row's title (R472, d15c): by kind, the project it belongs to, then its effort ("Gift cards › Gift card refunds"); in a project's group, its kind in small capitals, and its effort. */
function OverLine({ r, kind }: { r: { arc?: string; ticket?: string }; kind: SectionName }) {
  const lines = useContext(NeedsRowLines)
  if (!lines) return null
  const p = projectLine(r, lines.arcs)
  if (lines.group === 'project')
    return (
      <span className={s.over} data-testid="needs-row-kind">
        <span className={s.kindCaps}>{SECTION_NAMES[kind]}</span>
        {p?.effort && <span> · in {p.effort}</span>}
      </span>
    )
  if (!p) return null
  return (
    <span className={s.over} data-testid="needs-row-project">
      <b>{p.project}</b>
      {p.effort && <> › {p.effort}</>}
    </span>
  )
}

/** R465's line (d17b C4): a project's or an effort's steps on a line below the meta; a ticket's type and state leading the meta. */
function useTypeLine(r: { ticket?: string; ticket_type?: string; state?: string; workspace?: string }): { meta?: ReactNode; below?: ReactNode } {
  const lines = useContext(NeedsRowLines)
  const arc = !!r.ticket && !!lines?.arcs.has(r.ticket)
  const cfg = useConfig(lines && !arc && r.ticket_type && r.state ? r.workspace : undefined).data?.config
  const t = lines ? typeLine(r, lines.arcs, (st) => stateLabel(cfg, st)) : undefined
  if (!t) return {}
  const line = <StepsLine key="type" word={t.word} steps={t.steps} state={t.state} size="small" testid="needs-row-type" />
  return t.steps ? { below: <span className={s.typeLine}>{line}</span> } : { meta: line }
}

/** A decision's or a question's ticket, when a project holds it: "holds PA-6", "on PA-11". It reads nothing: the line over the title names the project. */
function ArcDetail({ r }: { r: OwedRow }) {
  const lines = useContext(NeedsRowLines)
  if ((r.kind !== 'decision' && r.kind !== 'question') || !r.ticket || !r.arc || r.arc === r.ticket) return null
  return (
    <Meta>
      {[
        <span key="arc" data-testid="needs-row-arc">
          {r.kind === 'decision' ? 'holds' : 'on'} <span className={s.key}>{r.ticket}</span>
          {/* A list with no arcs read names the project by its key. */}
          {!lines && (
            <>
              {' '}
              in <span className={s.key}>{r.arc}</span>
            </>
          )}
        </span>,
      ]}
    </Meta>
  )
}

/** A focus proposal's title, as its own page heads it: its one change ("At least 2 agents on PA-20 Gift cards"), else the count of its changes; with the proposer's reason (the Dashboard and the Arcs banner). */
export function useFocusHead(key: string | undefined, ws: string, now: number): { text: string; arc?: string; reason: string } | undefined {
  const p = useApi(key ? `needs.focus-proposal:${key}` : null, () => call(() => api.GET('/v1/proposals/{key}', { params: { path: { key: key! } } }))).data
  const focus = useFocus(key ? ws : undefined).data
  const body = p?.proposal.body as components['schemas']['FocusChangeBody'] | undefined
  const keys = useMemo(() => (body && focus ? focusArcKeys(focus, body) : []), [body, focus])
  // One arc's read failing fails them all: an arc with no category read would be placed "to Later" though dropped.
  const read = useApi(keys.length ? `needs.arc-heads:${keys.join(',')}` : null, async () =>
    new Map(await Promise.all(keys.map(async (k) => [k, await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: k } } })).then((t) => ({ title: t.ticket.title, category: t.ticket.category }))] as const))),
  ).data
  // The head places an arc only once its arcs' categories are read; until then there is none, and its callers say "a change to the focus" (R409).
  if (!body || !focus || (keys.length > 0 && !read)) return undefined
  return { ...focusHead(focus, body, keys, read, now), reason: p!.proposal.reason }
}

type HeadFocus = Parameters<typeof draftOf>[0]

/** Every arc the focus or the proposal names, each pause's exceptions too: the arcs its head may name. */
export function focusArcKeys(focus: HeadFocus, body: components['schemas']['FocusChangeBody']): string[] {
  return [...new Set([focus, body].flatMap((f) => [...(f.now ?? []), ...(f.next ?? []), ...(f.paused ?? [])].map((x) => x.arc).concat((f.paused ?? []).flatMap((p) => p.except ?? []))))]
}

/** A focus proposal's head from the focus and the proposal's body, each arc named with its title, a done or dropped one placed by that word as Change focus places it (R409). */
export function focusHead(focus: HeadFocus, body: components['schemas']['FocusChangeBody'], keys: readonly string[], arcs: ReadonlyMap<string, { title: string; category?: string }> | undefined, now: number): { text: string; arc?: string } {
  const items = changeItems(draftOf(focus), draftOf(proposedFocus(body)), (rel) => [rel.name, rel.date ? dueWords(rel.date, now) : ''].filter(Boolean).join(', '), (k) => finishedWord(arcs?.get(k)))
  const text = proposalHead(items, (k) => (arcs?.get(k)?.title ? `${k} ${arcs.get(k)!.title}` : k))
  return { text, arc: keys.find((k) => new RegExp(`(^| )${k}( |$)`).test(text)) }
}

/**
 * An arc's row under Approve (needs-me-phone.html): a plan to approve, an
 * outcome to accept, or a focus proposal. Each opens its page in full, the
 * arc's or the proposal's; nothing is approved from the list.
 */
function ArcOwedRow({ r, arc: isArc, now, testid, fresh, readOnly }: { r: OwedRow; arc: boolean; now: number; testid: string; fresh?: boolean; readOnly?: boolean }) {
  const cfg = useConfig(r.workspace).data
  const me = useSession().me?.person.handle ?? ''
  const reason = focusReason(r)
  const arc = isArc && r.ticket ? r.ticket : undefined
  const seen = useContext(ArcRowSeen)
  useEffect(() => seen?.(), [seen])
  const wf = cfg ? arcWorkflowOf(cfg) : undefined
  const phase = arc && wf ? arcPhase(wf.states ?? [], r.state ?? '') : undefined
  // A plan's tickets and live steps, counted as the arc's page counts them (R114), reading no row whole (R372).
  const tally = useApi(phase === 'plan-review' && arc && cfg ? `arc.plan.tally:${arc}` : null, () => readPlanTally(r.workspace, arc!, cfg!.config.arc_type || 'arc')).data
  const head = useFocusHead(reason !== undefined ? r.object : undefined, r.workspace, now)
  const late = due(r, now)
  const label = wf?.states?.find((x) => x.name === r.state)?.label || r.state
  // Its place in the section, which an arc's page shows on a phone in place of the crumbs.
  const section = useContext(ArcRowSection)
  const n = arc && section ? section.ids.indexOf(owedId(r)) + 1 : 0
  // Whom a plan or an outcome is for, as a ticket's row says it (BAT-245).
  const whom = arc ? forWords(readOnly ? { ...r, for: undefined } : r, me) : ''
  const forFact = whom ? (
    <span key="for" className={cx(s.nw, r.for && !readOnly && s.forYou)} data-testid="needs-row-for">
      {whom}
    </span>
  ) : null
  const place: NeedsPlace | undefined = n > 0 && section ? { n, of: section.of, words: section.words } : undefined
  const type = useTypeLine(r)
  // In its own project's group the group's head names the project: the row says what waits, not whose (d15c).
  const lines = useContext(NeedsRowLines)
  const own = arc && lines?.group === 'project' ? lines.arcs.get(arc) : undefined
  const ownGroup = own && !own.parent ? own : undefined
  return (
    <li className={s.row} data-testid={testid} data-kind={r.kind} data-section={r.section} data-ticket={r.ticket} data-object={r.object} data-arc-row={phase ?? 'focus'} data-fresh={fresh ? '' : undefined}>
      {/* A plan is approved on its own page: no checkbox, but its column, so the badges line up. */}
      {!readOnly && <RowPick r={r} />}
      <RowTile ws={r.workspace} />
      <div className={s.main}>
        <OverLine r={r} kind={r.section} />
        <Link className={s.title} to={arcRowHref(r, isArc)!} state={place ? { needs: place } : undefined} data-place={place ? `${place.n}/${place.of}` : undefined} data-testid="needs-row-link">
          {ownGroup ? (
            <span className={s.txt}>{groupApprovalHead(phase, ownGroup.steps)}</span>
          ) : arc ? (
            <span className={s.txt}>
              {phase ? arcApprovalHead(phase) : 'Approve'} <span className={s.key}>{arc}</span> {r.what}
            </span>
          ) : (
            <span className={s.txt}>
              {!head ? 'A change to the focus' : head.arc ? keepPlace(head.text).split(new RegExp(`(?<=^| )${head.arc}(?= |$)`)).flatMap((x, i) => (i ? [<span key={i} className={s.key}>{head.arc}</span>, x] : [x])) : keepPlace(head.text)}
            </span>
          )}
        </Link>
        {arc ? (
          <Meta>{phase === 'plan-review' ? [late, forFact, plannedWords(r.by, tally), `sent ${whenWords(r.since, now)}`] : [late, forFact, `In ${label} since ${whenWords(r.since, now)}`]}</Meta>
        ) : (
          <>
            <Meta>{[late, <span key="k" className={s.key}>{r.object}</span>, 'focus change', r.by ?? null, ago(r.since, now)]}</Meta>
            {reason && <Meta>{[<span key="why" data-testid="needs-row-why">{reason}</span>]}</Meta>}
          </>
        )}
        {type.below}
      </div>
      <Go />
    </li>
  )
}

/**
 * A You asked row's meta: a decision's "waiting on rev-1 · asked 2 h ago";
 * a question's "to impl-2 · asked 13:40", with "answered 14:05" once
 * answered (ask-choices.html question 1 B): when the answer was written,
 * "Tue 14:05" within the week, else its day, "22 Oct"; the asking says its
 * day the same way.
 */
function askedMeta(r: OwedRow, now: number, me: string): ReactNode[] {
  if (r.kind !== 'question') return [r.owed_by ? `waiting on ${partyWords(r.owed_by, me)}` : null, `asked ${ago(r.since, now)}`]
  return [
    r.owed_by ? `to ${partyWords(r.owed_by, me)}` : null,
    `asked ${dayClock(r.since, now)}`,
    correctedWords(r, now),
    r.state === 'answered' && r.answer ? (
      <span className={s.ans} key="ans">
        <Check size={14} />
        answered {dayClock(r.answer.written || r.answer.at, now)}
        {r.answer.corrected ? `, corrected ${dayClock(r.answer.corrected, now)}` : ''}
      </span>
    ) : replyAsk(r) && r.answer ? (
      `replied ${dayClock(r.answer.written || r.answer.at, now)}${r.answer.corrected ? `, corrected ${dayClock(r.answer.corrected, now)}` : ''}`
    ) : null,
  ]
}

/**
 * The answer to one of the viewer's questions: "impl-2’s answer: Yes.
 * Refunds are …". The row holds the answer's first 160 bytes and the
 * question's first 120 (R250), so it shows without reading more. Where
 * the line or the row's text is cut, More opens the answer whole in the
 * row, read with entry.get and drawn as the ticket draws it, and Less
 * closes it (R263); the row's title opens the ticket.
 */
function AnswerLine({ r }: { r: OwedRow }) {
  const a = r.answer!
  // An open question's newest reply (R306), read whole by its own entry.
  const reply = replyAsk(r) ? a.entry : undefined
  // Corrected (BAT-316), it is read by its correction.
  const by = a.correction ?? reply
  const [open, setOpen] = useState(false)
  const [whole, setWhole] = useState<EntryView>()
  const [error, setError] = useState<unknown>()
  const line = useRef<HTMLSpanElement>(null)
  const cut = useOverflow(line, [open, a.text])
  useOnRedaction(() => setWhole(undefined))
  useEffect(() => setWhole(undefined), [by])
  useEffect(() => {
    if (!open || whole || !r.ticket || !r.object) return
    let live = true
    readAnswer(r.ticket, r.object, by).then(
      (e) => live && setWhole(e),
      (e) => live && setError(e),
    )
    return () => {
      live = false
    }
  }, [open, whole, r.ticket, r.object, by])
  return (
    <div className={s.answer}>
      <div className={s.answerHead}>
        <span className={s.latest} data-testid="needs-answer">
          <Reply size={14} className={s.latestIcon} />
          <span className={s.latestWho}>
            {a.by}’s {reply ? 'reply' : 'answer'}:
          </span>
          {!open && a.text && (
            <span ref={line} className={s.latestText}>
              {plainText(a.text, { cut: r.truncated })}
            </span>
          )}
        </span>
        {(cut || r.truncated || open) && (
          <Button variant="link" size="sm" className={s.more} onClick={() => setOpen((o) => !o)} aria-expanded={open} data-testid="needs-answer-more">
            {open ? 'Less' : 'More'}
          </Button>
        )}
      </div>
      <GivenTo words={a.given_to} />
      {open && (
        <div className={s.answerWhole} data-testid="needs-answer-whole">
          <Markdown text={whole?.body ?? a.text ?? ''} headingBase={4} place={`${a.by}’s answer`} refs={whole?.refs} pictureSet={r.ticket} mentions={r.workspace} />
        </div>
      )}
      {error !== undefined && <ProblemNotice error={error} title="The answer could not be read." />}
    </div>
  )
}

/** How a mention or a reply, its correction (BAT-316), or that being taken back (BAT-325), was for the viewer. */
function toldAs(r: CheckRow): string {
  if (!r.corrects) return r.source === 'mention' ? 'mentioned you' : 'replied to you'
  const type = typeWord(r.corrects)
  const did = r.taken_back ? `${r.actor ?? 'Someone'} took back a correction of` : 'corrected'
  if (r.source === 'mention') return `${did} ${/^[aeiou]/.test(type) ? 'an' : 'a'} ${type} that mentions you`
  return `${did} ${r.corrects === 'question' ? 'a question you answered' : r.corrects === 'answer' ? 'an answer to you' : 'a reply to you'}`
}

/** An entry type in a sentence: "status", "hand-off". */
function typeWord(t: string): string {
  return (TYPE_LABELS[t] ?? t).toLowerCase()
}

/** A summary's field that mentions the viewer, in a sentence (R376): the description, the next step. */
function summaryFieldWord(field: string | undefined): string {
  return ({ goal: 'goal', status: 'status', next_step: 'next step', notes: 'description' } as Record<string, string>)[field ?? ''] ?? 'summary'
}

/** The one asked's newest entry since the question (replies-needs.html B): "Your status, 14:20: Done.", "Your status, Tue 14:20: Done." */
function LatestLine({ l, now, cut }: { l: OwedLatest; now: number; cut?: boolean }) {
  return (
    <span className={s.latest} data-testid="needs-latest">
      <Note size={14} className={s.latestIcon} />
      <span className={s.latestWho}>
        Your {typeWord(l.type)}, {dayClock(l.at, now)}:
      </span>
      {l.text && <span className={s.latestText}>{plainText(l.text, { cut })}</span>}
    </span>
  )
}

/** What acts from a row, and only that: Reply, Close, an item's box, Assign…. */
function RowActions({ r, now, onChanged }: { r: OwedRow; now: number; onChanged: () => void }) {
  switch (r.kind) {
    case 'question':
      return (
        <div className={s.acts}>
          {/* The one asked marks it answered with an entry already written (R209 item 2, replies-needs.html B): with one of
              theirs since, in one click; else the ticket opens on Mark answered…. */}
          {r.ticket && r.object && r.latest && <MarkLatest ticket={r.ticket} id={r.object} row={askedWords(r)} asker={r.by} latest={r.latest} now={now} onChanged={onChanged} />}
          {r.ticket && r.object && !r.latest && (
            <ButtonLink size="sm" to={`/t/${r.ticket}?answered=${encodeURIComponent(r.object)}`} icon={<Check size={14} />} data-testid="needs-mark-answered">
              Mark answered…<span className="sr-only">: {r.ticket}</span>
            </ButtonLink>
          )}
          <ButtonLink size="sm" to={rowHref(r)} icon={<Reply size={14} />} data-testid="needs-reply">
            Reply<span className="sr-only">: {r.ticket}</span>
          </ButtonLink>
        </div>
      )
    case 'actor':
    case 'role':
    case 'external':
      return r.ticket && r.waits?.[0] ? <CloseWait ticket={r.ticket} id={r.waits[0]} onChanged={onChanged} /> : <Go />
    case 'ticket':
      return assignTarget(r) && r.ticket && r.waits?.[0] ? <AssignTarget ticket={r.ticket} id={r.waits[0]} onChanged={onChanged} /> : <Go />
    case 'items':
      return r.ticket ? <MyItems ticket={r.ticket} onChanged={onChanged} /> : <Go />
    default:
      return <Go />
  }
}

function Go() {
  return <Chevron size={16} className={s.go} />
}

/** A question's move from the Dashboard: answered with the entry named, given to the words of entry read, or back to open; it returns the question's new version. */
export async function moveQuestion(ticket: string, id: string, to: 'answered' | 'open', version: number, answer?: string, read?: string): Promise<number> {
  const body = { state: to, expected_version: version, idempotency_key: newKey(), ...(answer ? { answer, as_read: read } : {}) }
  const out = await call(() => api.POST('/v1/tickets/{key}/entries/{id}/state', { params: { path: { key: ticket, id } }, body: body as never }))
  return out.entry.version
}

/**
 * Mark answered in one click (replies-needs.html B): the one asked's newest
 * entry since the question becomes its answer, the row leaves, and the
 * toast offers Undo, which takes the question back to open (whoever marked
 * it may, for 10 minutes).
 */
function MarkLatest({ ticket, id, row, asker, latest, now, onChanged }: { ticket: string; id: string; row: RowWords; asker?: string; latest: OwedLatest; now: number; onChanged: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const press = useWordsAtPress(row)
  const toast = useToast()
  const whose = asker ? `${asker}’s question` : 'The question'
  async function undo(version: number) {
    try {
      await moveQuestion(ticket, id, 'open', version)
      toast(`${whose} on ${ticket} is open again.`, 'info')
    } catch (e) {
      toast(`${whose} on ${ticket} stays answered: ${e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail}`, 'error')
    }
    invalidate(needsKeys.all)
    onChanged()
  }
  async function mark() {
    setBusy(true)
    setError(undefined)
    try {
      const q = await getEntry(ticket, id)
      const version = await moveQuestion(ticket, id, 'answered', q.version, latest.entry, press.read)
      press.done()
      toast(
        <UndoToast onUndo={() => undo(version)}>
          {whose} on {ticket} is answered by your {typeWord(latest.type)} of {dayClock(latest.at, now)}.
        </UndoToast>,
        'success',
      )
      invalidate(needsKeys.all)
      onChanged()
    } catch (e) {
      if (!press.refused(e)) setError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <Button size="sm" busy={busy} icon={<Check size={14} />} onClick={() => void mark()} data-testid="needs-mark-answered">
        Mark answered<span className="sr-only">: {ticket}, with your {typeWord(latest.type)} of {dayClock(latest.at, now)}</span>
      </Button>
      <QuestionMoved inRow moved={press.moved} then={`Nothing is marked yet: press Mark answered again if your ${typeWord(latest.type)} answers that.`} />
      {error !== undefined && <ProblemNotice error={error} />}
    </>
  )
}

/** A toast's words with Undo after them; Undo acts once. */
function UndoToast({ children, onUndo }: { children: ReactNode; onUndo: () => Promise<void> }) {
  const [state, setState] = useState<'ready' | 'busy' | 'done'>('ready')
  return (
    <span className={s.undoToast}>
      <span>{children}</span>
      <Button
        size="sm"
        variant="ghost"
        busy={state === 'busy'}
        disabled={state === 'done'}
        onClick={() => {
          setState('busy')
          void onUndo().finally(() => setState('done'))
        }}
        data-testid="toast-undo"
      >
        Undo
      </Button>
    </span>
  )
}

/** Close on an actor or role wait, or an outside event: the wait's version first, then wait.close. */
function CloseWait({ ticket, id, onChanged }: { ticket: string; id: string; onChanged: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const toast = useToast()
  async function close() {
    setBusy(true)
    setError(undefined)
    try {
      const { wait } = await call(() => api.GET('/v1/tickets/{key}/waits/{id}', { params: { path: { key: ticket, id } } }))
      await call(() => api.POST('/v1/tickets/{key}/waits/{id}/close', { params: { path: { key: ticket, id } }, body: { expected_version: wait.version, idempotency_key: newKey() } }))
      toast(`The wait on ${ticket} is closed.`, 'success')
      invalidate(needsKeys.all)
      onChanged()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className={s.acts}>
      <Button size="sm" busy={busy} onClick={() => void close()} data-testid="needs-close">
        Close<span className="sr-only"> the wait on {ticket}</span>
      </Button>
      {error !== undefined && <ProblemNotice error={error} />}
    </div>
  )
}

/** Assign… on a ticket wait whose target has no assignee (ruling 29): the look step's Assign dialog, for the target. */
function AssignTarget({ ticket, id, onChanged }: { ticket: string; id: string; onChanged: () => void }) {
  const [open, setOpen] = useState<{ t: TicketView; members: MemberView[] }>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  async function start() {
    setBusy(true)
    setError(undefined)
    try {
      const { wait } = await call(() => api.GET('/v1/tickets/{key}/waits/{id}', { params: { path: { key: ticket, id } } }))
      const target = wait.target
      const ws = target.split('-')[0]
      const [{ ticket: t }, members] = await Promise.all([
        call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: target } } })),
        call(() => api.GET('/v1/workspaces/{ws}/members', { params: { path: { ws }, query: { limit: 200 } } })).then((r) => r.members ?? []),
      ])
      setOpen({ t, members })
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className={s.acts}>
      <Button size="sm" busy={busy} aria-haspopup="dialog" onClick={() => void start()} data-testid="needs-assign">
        Assign…
      </Button>
      {error !== undefined && <ProblemNotice error={error} />}
      {open && (
        <AssignDialog
          t={open.t}
          members={open.members}
          onDone={() => {
            setOpen(undefined)
            invalidate(needsKeys.all)
            onChanged()
          }}
          onCancel={() => setOpen(undefined)}
          onReload={() => void start()}
        />
      )}
    </div>
  )
}

/** The viewer's open items on a ticket (Unblock's items row): real check boxes, what done means under each. */
function MyItems({ ticket, onChanged }: { ticket: string; onChanged: () => void }) {
  const list = useApi(`item.list:${ticket}:owner=me`, () => call(() => api.GET('/v1/tickets/{key}/items', { params: { path: { key: ticket }, query: { owner: 'me', state: 'open', limit: 20 } } })))
  const items = list.data?.items ?? []
  if (items.length === 0) return null
  return (
    <ul className={s.items} aria-label={`Your items on ${ticket}`} data-testid="needs-items">
      {items.map((it) => (
        <ItemTick key={it.id} ticket={ticket} it={it} onDone={() => {
          void list.reload()
          invalidate(needsKeys.all)
          onChanged()
        }} />
      ))}
    </ul>
  )
}

/** One item with its box: ticking sends item.update with the item's version. */
export function ItemTick({ ticket, it, onDone }: { ticket: string; it: ItemRow; onDone: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  // The box shows the tick at once; a refusal puts it back and says why.
  const [shown, setShown] = useState<boolean>()
  // A newer read of the item is the truth again.
  useEffect(() => setShown(undefined), [it.version])
  const done = shown ?? it.state === 'done'
  async function toggle() {
    const next = !done
    setShown(next)
    setBusy(true)
    setError(undefined)
    try {
      await call(() => api.PATCH('/v1/tickets/{key}/items/{id}', { params: { path: { key: ticket, id: it.id } }, body: { expected_version: it.version, state: next ? 'done' : 'open', idempotency_key: newKey() } }))
      onDone()
    } catch (e) {
      setShown(undefined)
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <li className={s.item} data-testid="item" data-id={it.id} data-state={it.state}>
      <Checkbox className={s.check} label={<span className={cx(done && s.itemDone)}>{it.text}</span>} checked={done} disabled={busy} onChange={() => void toggle()} data-testid="item-box" />
      {it.done_when && <span className={s.itemWhen}>Done when: {it.done_when}</span>}
      {error !== undefined && <ProblemNotice error={error} />}
    </li>
  )
}

/**
 * One Check or FYI row: what a default or an agent did, or news. Its link
 * opens the row's page (checkHref) and its chevron says so; a row with no
 * page is plain news, with no link, no hover and no chevron.
 */
/** member: a ticket's row under its line's Show, indented under the line, with no tile of its own. */
export function CheckRowView({ r, now, fresh, testid = 'needs-check-row', member, onChanged }: { r: CheckRow; now: number; fresh?: boolean; testid?: string; member?: boolean; onChanged?: (said?: string) => void }) {
  const reply = r.source === 'reply' || r.source === 'mention' || r.source === 'replied'
  const steps = isArcLine(r) && !!r.group && !!r.ticket
  const group = !!r.group && !!groupWords(r)
  // A claim's row names its ticket's state by its label, read from its
  // workspace's config. The hook runs before any return, so a row drawn
  // again as another kind keeps its hooks in order; only a plain row reads.
  const cfgRead = useConfig(!reply && !steps && !group && r.state ? r.workspace : undefined).data
  const type = useTypeLine(r)
  if (reply) return <ReplyRowView r={r} now={now} fresh={fresh} testid={testid} onChanged={onChanged} />
  if (steps) return <ArcStepsView r={r} fresh={fresh} testid={testid} onChanged={onChanged} />
  if (group) return <CheckGroupView r={r} now={now} fresh={fresh} testid={testid} onChanged={onChanged} />
  const href = checkHref(r)
  const key = checkKey(r)
  // A satisfied wait says what it waited on; its ticket's key leads. A
  // decision's answer or default says what was chosen and who chose it
  // (needs.html's Check rows), its question kept for the pointer. A refused
  // agent's row says what it tried and on what; its line, why, and where a
  // person can do it or that there is nothing to do.
  const satisfied = r.source === 'wait_satisfied'
  const made = r.source === 'agent_made'
  // A ticket filed as distinct from the person's leads with the ticket
  // filed and quotes the agent's because, or that ticket's title.
  const distinct = r.source === 'not_duplicate'
  const chose = chosenWords(r)
  const refused = refusedWords(r, (st) => eitherStateLabel(cfgRead, st))
  const words = (
    <>
      {key && <span className={s.key}>{key}</span>}
      <span className={s.txt} title={chose ? r.what : undefined}>
        {satisfied ? satisfiedWords(r) : distinct ? notDuplicateWords(r) : made ? <MadeAgentWords r={r} /> : (chose ?? refused?.title ?? r.what)}
      </span>
    </>
  )
  const why = refused?.tone ? (
    <span className={refused.tone === 'danger' ? s.whyD : s.whyW} data-testid="needs-row-why">
      {refused.why}
    </span>
  ) : (
    refused?.why
  )
  const source = refused
    ? [why, ...(refused.notes ?? []), refused.where]
    : [satisfied || made || (chose && r.source === 'answered_for_you') ? null : distinct ? (r.what ? `“${r.what}”` : null) : checkSource(r)]
  return (
    <li className={cx(s.row, member && s.member)} data-testid={testid} data-source={r.source} data-id={r.id} data-key={member ? r.ticket : undefined} data-fresh={fresh ? '' : undefined}>
      {member ? <span className={s.tileBox} aria-hidden="true" /> : <RowTile ws={r.workspace} />}
      <div className={s.main}>
        {!member && <OverLine r={r} kind="check" />}
        {href ? (
          <Link className={s.title} to={href}>
            {words}
          </Link>
        ) : (
          <span className={s.title}>{words}</span>
        )}
        <Meta>{[type.meta, ...source, r.count && r.count > 1 ? `${r.count} times` : null, ago(r.at, now)]}</Meta>
        {type.below}
      </div>
      {r.source === 'agent_answer' && r.object ? (
        <div className={s.acts}>
          <ButtonLink size="sm" variant="ghost" to={`/d/${r.object}?act=reclassify`} aria-haspopup="dialog" data-testid="needs-reclassify">
            Reclassify…
          </ButtonLink>
        </div>
      ) : r.source === FIXED_BY && r.ticket && r.target && r.object ? (
        <FixedByActions r={r} onChanged={onChanged} />
      ) : saidDone(r) ? (
        <SaidDoneActions r={r} onChanged={onChanged} />
      ) : mergedWay(r) && r.ticket && r.target ? (
        <MergedUndo r={r} onChanged={onChanged} />
      ) : r.source === 'workspace_made' ? (
        <MadeActions r={r} href={href} className={s.acts} rest={href && <Go />} />
      ) : r.source === 'agent_made' && r.object ? (
        <MadeAgentUndo r={r} className={s.acts} onChanged={onChanged} />
      ) : (
        href && <Go />
      )}
    </li>
  )
}

/**
 * Undo… on an agent's merge or unmerge (find-step plan, section 9): it
 * reads the ticket, then unmerges a merge, with the reason any unmerge
 * takes (R413.3), or merges an unmerged ticket into the row's target
 * again. A ticket moved since says so and opens nothing.
 */
function MergedUndo({ r, onChanged }: { r: CheckRow; onChanged?: (said?: string) => void }) {
  const way = mergedWay(r)
  const dup = r.ticket ?? ''
  const of = r.target ?? ''
  const ws = r.workspace || dup.replace(/-\d+$/, '')
  const cfg = useConfig(ws).data?.config
  const { isAdmin } = useSession()
  const [open, setOpen] = useState<{ version: number; to?: string }>()
  const [moved, setMoved] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  async function start() {
    setBusy(true)
    setError(undefined)
    setMoved('')
    try {
      const { ticket: t } = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: dup } } }))
      const merged = t.state === DUPLICATE
      // Merged since into another ticket: Undo… names it, and opens nothing.
      const elsewhere = merged && t.duplicate_of && t.duplicate_of !== of ? t.duplicate_of : ''
      const to = unmergeTo(cfg)
      if (elsewhere) setMoved(`${dup} is merged into ${elsewhere} now.`)
      else if (way === 'merge' && !merged) setMoved(`${dup} is not merged now: it is in ${stateLabel(cfg, t.state)}.`)
      else if (way === 'unmerge' && merged) setMoved(`${dup} is merged again already.`)
      else if (way === 'merge' && !to) setMoved(`${ws}'s workflow has no move from duplicate back to an open state.`)
      else setOpen({ version: t.version, to })
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  const done = () => {
    setOpen(undefined)
    onChanged?.()
  }
  return (
    <div className={s.acts}>
      <Button size="sm" busy={busy} aria-haspopup="dialog" onClick={() => void start()} data-testid="needs-merged-undo">
        Undo…
      </Button>
      {moved && (
        <span className={s.whyW} role="status" data-testid="needs-merged-moved">
          {moved}
        </span>
      )}
      {error !== undefined && <ProblemNotice error={error} />}
      {open && way === 'merge' && open.to && <UnmergeDialog ticket={dup} of={of} to={open.to} toLabel={stateLabel(cfg, open.to)} version={open.version} onDone={done} onClose={() => setOpen(undefined)} />}
      {open && way === 'unmerge' && <MergeDialog ticket={dup} version={open.version} ws={ws} of={of} admin={isAdmin(ws)} onDone={done} onClose={() => setOpen(undefined)} />}
    </div>
  )
}

/**
 * Close… and Not fixed on a ticket a done fixer may have fixed (find-step
 * plan, sections 6 and 9). Close… reads the ticket, then opens the usual
 * move dialog with its reason set to "Fixed by PA-7", which goes with
 * whichever move is picked, and the first move into a done state from here
 * in focus. With none (Basic reaches done only from approved), no move has
 * the focus, and a line says so (R453). Not fixed removes the fixed-by
 * link, the row's object, at the version a live link has: 1, as only its
 * removal changes it. Its note has Undo, which adds the link back with the
 * reason it was added with, read from its link.added event.
 */
function FixedByActions({ r, onChanged }: { r: CheckRow; onChanged?: (said?: string) => void }) {
  const fixed = r.ticket ?? ''
  const fixer = r.target ?? ''
  const ws = r.workspace || fixed.replace(/-\d+$/, '')
  const cfg = useConfig(ws).data?.config
  const toast = useToast()
  const [closing, setClosing] = useState<{ t: MoveSubject; targets: Target[]; focus?: string; note?: string }>()
  const [busy, setBusy] = useState<'close' | 'not'>()
  const [error, setError] = useState<unknown>()
  async function close() {
    setBusy('close')
    setError(undefined)
    try {
      const got = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: fixed } } }))
      const targets = got.next_transitions ?? []
      const finished = targets.find((x) => categoryOf(cfg, x.to) === 'done')
      // Before the workflow is read nothing is known of done: no focus, no line.
      const note = cfg && !finished && targets.length > 0 ? `No move from ${stateLabel(cfg, got.ticket.state)} leads to done here; pick one, or move it on first.` : undefined
      setClosing({ t: { key: fixed, version: got.ticket.version, from: got.ticket.state, title: got.ticket.title }, targets, focus: finished?.to, note })
    } catch (e) {
      setError(e)
    } finally {
      setBusy(undefined)
    }
  }
  // Not fixed's Undo: the fixed-by link again, with the reason it was added with.
  async function relink() {
    try {
      const reason = await fixedByReason(ws, fixed, r.object ?? '')
      await call(() => api.POST('/v1/tickets/{key}/links', { params: { path: { key: fixed } }, body: { kind: 'fixed-by', target: fixer, ...(reason ? { reason } : {}), idempotency_key: newKey() } }))
      toast(`${fixed} is linked as fixed by ${fixer} again.`, 'info')
    } catch (e) {
      toast(`${fixed} stays not linked as fixed by ${fixer}: ${e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail}`, 'error')
    }
    invalidate(needsKeys.all)
    onChanged?.()
  }
  async function notFixed() {
    setBusy('not')
    setError(undefined)
    try {
      await call(() => api.POST('/v1/tickets/{key}/links/{id}/remove', { params: { path: { key: fixed, id: r.object ?? '' } }, body: { expected_version: 1, idempotency_key: newKey() } }))
      // The toast says it to a screen reader too.
      toast(<UndoToast onUndo={relink}>{`${fixed} is not linked as fixed by ${fixer} now.`}</UndoToast>, 'success')
      invalidate(needsKeys.all)
      onChanged?.()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(undefined)
    }
  }
  return (
    <div className={s.acts}>
      <Button size="sm" busy={busy === 'close'} aria-haspopup="dialog" onClick={() => void close()} data-testid="needs-fixed-close">
        Close…
      </Button>
      <Button size="sm" variant="ghost" busy={busy === 'not'} onClick={() => void notFixed()} data-testid="needs-fixed-not">
        Not fixed
      </Button>
      {error !== undefined && <ProblemNotice error={error} />}
      {closing && <FixedClose cfg={cfg} {...closing} reason={fixedReason(fixer)} onConflict={(p) => setError(new ApiError(p))} onDone={() => setClosing(undefined)} onMoved={() => onChanged?.()} />}
    </div>
  )
}

/**
 * The reason a fixed-by link was added with: its link.added event's (the
 * event's object is the link), read from the fixed ticket's history a page
 * at a time.
 */
async function fixedByReason(ws: string, fixed: string, link: string): Promise<string | undefined> {
  let after = 0
  for (;;) {
    const out = await call(() => api.GET('/v1/workspaces/{ws}/events', { params: { path: { ws }, query: { after, wait: 0, limit: 500, ticket: fixed, full: true, types: ['link.added'] } } }))
    const added = (out.events ?? []).find((e) => e.object === link)
    const reason = (added?.data as { reason?: unknown } | undefined)?.reason
    if (added) return typeof reason === 'string' ? reason : undefined
    if (!out.has_more || !out.next_after || out.next_after <= after) return undefined
    after = out.next_after
  }
}

/** A person's said-done row: a behind row whose agent said the work is done (done_unmoved), on a ticket. */
export const saidDone = (r: Pick<CheckRow, 'source' | 'code' | 'ticket' | 'group'>) => r.source === 'behind' && r.code === 'done_unmoved' && !!r.ticket && !r.group

/**
 * Move it… and Not done on a said-done row (BAT-D50 B): the agent said the
 * work is done and the ticket is not in review. Move it… reads the ticket
 * and moves it into the first review state its moves from here reach,
 * through ticket.transition: the server decides, and the fields the move
 * needs are asked for in the move's dialog. With no move into review from
 * here (In review needs In progress first), the usual move dialog opens
 * with a line saying so. Not done takes the row from the viewer alone:
 * nothing changes on the ticket and the agent is told nothing.
 */
function SaidDoneActions({ r, onChanged }: { r: CheckRow; onChanged?: (said?: string) => void }) {
  const key = r.ticket ?? ''
  const ws = r.workspace || key.replace(/-\d+$/, '')
  const cfg = useConfig(ws).data?.config
  const toast = useToast()
  const [error, setError] = useState<unknown>()
  const [busy, setBusy] = useState<'move' | 'not'>()
  const move = useMoveFlow({
    config: cfg,
    onMoved: () => {
      invalidate(needsKeys.all)
      onChanged?.()
    },
    onConflict: (_t, p, kept) => void (!kept && setError(new ApiError(p))),
  })
  useHoldList(move.open)
  async function moveIt() {
    setBusy('move')
    setError(undefined)
    try {
      const got = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key } } }))
      const t: MoveSubject = { key, version: got.ticket.version, from: got.ticket.state, title: got.ticket.title }
      const targets = got.next_transitions ?? []
      const review = targets.find((x) => categoryOf(cfg, x.to) === 'review')
      if (review) move.move(t, review.to)
      else move.pick(t, targets, undefined, undefined, `No move from ${stateLabel(cfg, got.ticket.state)} leads to review here; pick one, or move it on first.`)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(undefined)
    }
  }
  async function notDone() {
    setBusy('not')
    setError(undefined)
    try {
      await call(() => api.POST('/v1/said-done/dismiss', { body: { id: r.id } }))
      toast(`Not done: ${key} stays where it is, and the row leaves your Check.`, 'success')
      invalidate(needsKeys.all)
      onChanged?.()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(undefined)
    }
  }
  return (
    <div className={s.acts}>
      <Button size="sm" busy={busy === 'move' || move.busy} aria-haspopup="dialog" onClick={() => void moveIt()} data-testid="needs-said-done-move">
        Move it…
      </Button>
      <Button size="sm" variant="ghost" busy={busy === 'not'} onClick={() => void notDone()} data-testid="needs-said-done-not">
        Not done
      </Button>
      {error !== undefined && <ProblemNotice error={error} />}
      {move.ui}
    </div>
  )
}

/** The usual move dialog, opened once with Close…'s reason; it leaves when the move is made or the dialog closes. */
function FixedClose({ cfg, t, targets, focus, note, reason, onConflict, onDone, onMoved }: { cfg: Config | undefined; t: MoveSubject; targets: Target[]; focus?: string; note?: string; reason: string; onConflict: (p: ApiError['problem']) => void; onDone: () => void; onMoved: () => void }) {
  const move = useMoveFlow({ config: cfg, onMoved, onConflict: (_t, p, kept) => void (!kept && onConflict(p)) })
  useHoldList(move.open)
  const opened = useRef(false)
  useEffect(() => {
    move.pick(t, targets, focus, reason, note)
    // Once, as it mounts.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  useEffect(() => {
    if (move.open) opened.current = true
    else if (opened.current) onDone()
  }, [move.open, onDone])
  return <>{move.ui}</>
}

/**
 * An arc's Check line (R408; design-work arc-step-tickets, check-B): a
 * building arc whose open steps have no ticket, "PA-2 · 12 steps have no
 * ticket · make tickets from them or settle them", and under it the arc's
 * title, its state and whose agent planned or holds it. Its words and Show
 * open the arc at its plan; Acknowledge moves the line's own marker, which holds until
 * the count of those steps rises. An arc whose every ticket is closed has the
 * same line, in the server's words, which name the state to move it to and
 * open the arc's page (BAT-283). On a phone both sit under the words, as
 * a group line's do.
 */
function ArcStepsView({ r, fresh, testid, onChanged }: { r: CheckRow; fresh?: boolean; testid: string; onChanged?: (said?: string) => void }) {
  const type = useTypeLine(r)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const toast = useToast()
  const titleId = useId()
  const lineEl = useRef<HTMLLIElement>(null)
  const got = useConfig(r.workspace).data
  const label = (st: string) => (got && arcWorkflowOf(got).states?.find((x) => x.name === st)?.label) || st
  const me = useSession().me?.person.handle
  const closed = r.source === ARC_CLOSED
  const words = closed ? r.what : arcStepsWords(r.count ?? 0)
  const said = `Acknowledged: ${r.ticket} · ${words}.`
  async function acknowledge() {
    setBusy(true)
    setError(undefined)
    try {
      await call(() => api.POST('/v1/read-markers', { body: { scope: 'check', group: r.group, at: r.at, id: r.id } }))
      // The line leaves, as a group's does: the focus moves to the next
      // line, else the one before, else the page's heading.
      const li = lineEl.current
      const lines = Array.from(li?.parentElement?.children ?? []).filter((e) => e === li || e.hasAttribute('data-testid'))
      const i = li ? lines.indexOf(li) : -1
      const to = lines[i + 1] ?? lines[i - 1]
      ;(to?.querySelector<HTMLElement>('a[href], button') ?? document.querySelector<HTMLElement>('h1'))?.focus()
      invalidate(needsKeys.all)
      onChanged?.(said)
    } catch (e) {
      setError(e)
      toast('The line could not be acknowledged.', 'error')
    } finally {
      setBusy(false)
    }
  }
  return (
    <li ref={lineEl} className={s.row} data-testid={testid} data-source={r.source} data-id={r.id} data-group={r.group} data-count={r.count} data-fresh={fresh ? '' : undefined}>
      <RowTile ws={r.workspace} />
      <div className={s.main}>
        <OverLine r={r} kind="check" />
        <Link className={s.title} id={titleId} to={checkHref(r) ?? `/t/${r.ticket}`} data-testid="needs-arc-title">
          <span className={s.key}>{r.ticket}</span>
          <span className={s.txt}>{words}</span>
        </Link>
        <Meta>{arcStepsMeta(r, label, me)}</Meta>
        {type.below}
        <ProblemNotice error={error} />
      </div>
      <div className={s.acts}>
        <ButtonLink size="sm" variant="link" className={s.groupShow} to={checkHref(r) ?? `/t/${r.ticket}`} aria-describedby={titleId} data-testid="needs-arc-show">
          Show<span className="sr-only">{closed ? ` ${r.ticket}` : ` the plan of ${r.ticket}`}</span>
        </ButtonLink>
        <Button variant="ghost" size="sm" className={s.groupAck} busy={busy} onClick={() => void acknowledge()} aria-label={closed ? `Acknowledge ${r.ticket}, whose every ticket is closed` : `Acknowledge ${r.ticket}'s steps with no ticket`} aria-describedby={titleId} data-testid="needs-arc-acknowledge">
          Acknowledge
        </Button>
      </div>
    </li>
  )
}

/**
 * A Check group's line (R403; design-work check-noise B): one agent's
 * tickets in one situation as one line, its words said of them all, with
 * Show, which opens its tickets under it as the board's Not moved list
 * does (each its key, title, state and why, opening the ticket), and its
 * own Acknowledge, which moves the group's marker and leaves the other
 * lines. On a phone both sit under the words.
 */
function CheckGroupView({ r, now, fresh, testid, onChanged }: { r: CheckRow; now: number; fresh?: boolean; testid: string; onChanged?: (said?: string) => void }) {
  const [members, setMembers] = useState<CheckRow[]>()
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState<'show' | 'ack'>()
  const [error, setError] = useState<unknown>()
  const toast = useToast()
  const listId = useId()
  // Show and Acknowledge are described by the line's words, so two lines
  // of as many tickets say whose they are.
  const titleId = useId()
  const lineEl = useRef<HTMLLIElement>(null)
  const cfg = useConfig(r.workspace).data?.config
  async function tickets() {
    const got: CheckRow[] = []
    let cursor: string | undefined
    for (let i = 0; i < 10; i++) {
      const page = await needsSection({ section: 'check', group: r.group, limit: 50, cursor })
      got.push(...(page?.checks ?? []))
      cursor = page?.next_cursor
      if (!cursor) break
    }
    return got
  }
  // A ticket joining or leaving an open line (its newest id or its count
  // changes) reads its tickets again; the line stays open.
  useEffect(() => {
    if (!open) return
    let live = true
    tickets().then(
      (got) => live && setMembers(got),
      (e: unknown) => live && setError(e),
    )
    return () => {
      live = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [r.id, r.count])
  const w = groupWords(r)
  if (!w) return null
  const them = `the ${r.count ?? 0} tickets`
  const said = `Acknowledged: ${w.title}.`
  async function show() {
    if (open) {
      setOpen(false)
      return
    }
    setBusy('show')
    setError(undefined)
    try {
      setMembers(await tickets())
      setOpen(true)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(undefined)
    }
  }
  async function acknowledge() {
    setBusy('ack')
    setError(undefined)
    try {
      await call(() => api.POST('/v1/read-markers', { body: { scope: 'check', group: r.group, at: r.at, id: r.id } }))
      // The line leaves: the focus moves to the next line, else the one
      // before, else the page's heading, and the page's status region says
      // what was acknowledged, as the section's Acknowledge says it.
      const li = lineEl.current
      const lines = Array.from(li?.parentElement?.children ?? []).filter((e) => e === li || e.hasAttribute('data-testid'))
      const i = li ? lines.indexOf(li) : -1
      const to = lines[i + 1] ?? lines[i - 1]
      ;(to?.querySelector<HTMLElement>('a[href], button') ?? document.querySelector<HTMLElement>('h1'))?.focus()
      invalidate(needsKeys.all)
      onChanged?.(said)
    } catch (e) {
      setError(e)
      toast('The group could not be acknowledged.', 'error')
    } finally {
      setBusy(undefined)
    }
  }
  const rows = notMovedOf(members ?? [], cfg)
  // A find step's line (merged, fixed_by) lists its tickets' own rows, each with its own action;
  // so does one agent's said-done line, each ticket with Move it… and Not done.
  const find = r.source === MERGED || r.source === FIXED_BY || r.code === 'done_unmoved'
  return (
    <>
      <li ref={lineEl} className={s.row} data-testid={testid} data-source={r.source} data-id={r.id} data-group={r.group} data-count={r.count} data-fresh={fresh ? '' : undefined}>
        <RowTile ws={r.workspace} />
        <div className={s.main}>
          <OverLine r={r} kind="check" />
          <span className={s.title}>
            <span className={s.txt} id={titleId}>
              {w.title}
            </span>
          </span>
          <Meta>
            {[
              <span key="why" className={s.whyW} data-testid="needs-row-why">
                {w.why}
              </span>,
              ...(w.notes ?? []),
              w.where,
              ago(r.at, now),
            ]}
          </Meta>
          <ProblemNotice error={error} />
        </div>
        <div className={s.acts}>
          <Button variant="link" size="sm" className={s.groupShow} busy={busy === 'show'} aria-expanded={open} aria-controls={listId} aria-describedby={titleId} onClick={() => void show()} data-testid="needs-group-show">
            {open ? 'Hide' : 'Show'}
            <span className="sr-only"> {them}</span>
            <span className={s.groupCaret} aria-hidden="true">
              {open ? '▴' : '▾'}
            </span>
          </Button>
          <Button variant="ghost" size="sm" className={s.groupAck} busy={busy === 'ack'} onClick={() => void acknowledge()} aria-label={`Acknowledge ${them}`} aria-describedby={titleId} data-testid="needs-group-acknowledge">
            Acknowledge
          </Button>
        </div>
      </li>
      {open && (
        <li className={s.groupList}>
          <ul className={s.rows} id={listId} aria-label={w.title} data-testid="needs-group-tickets">
            {find && (members ?? []).map((m) => <CheckRowView key={m.id} r={m} now={now} member testid="needs-group-ticket" onChanged={onChanged} />)}
            {!find && rows.map((m) => (
              <li key={m.key} className={cx(s.row, s.member)} data-testid="needs-group-ticket" data-key={m.key}>
                <span className={s.tileBox} aria-hidden="true" />
                <div className={s.main}>
                  <Link className={s.title} to={`/t/${m.key}`} title={m.move}>
                    <span className={s.key}>{m.key}</span>
                    <span className={s.txt}>{m.title}</span>
                  </Link>
                  <Meta>{[m.state, m.why]}</Meta>
                </div>
                <Go />
              </li>
            ))}
          </ul>
        </li>
      )}
    </>
  )
}

/**
 * A reply on a ticket the viewer filed, under FYI (R241, ask-choices.html
 * question 2 C): the ticket's title, "you filed it · a reply at 15:10", the
 * reply's words, then Open, which opens the entry, and Mark read, which
 * moves the workspace's fyi marker to it, as Dismiss does: it clears this
 * row and the workspace's older FYI rows. An entry that mentions the viewer
 * (BAT-67; R254) is drawn the same, "mentioned you at 15:10".
 */
function ReplyRowView({ r, now, fresh, testid, onChanged }: { r: CheckRow; now: number; fresh?: boolean; testid: string; onChanged?: () => void }) {
  const type = useTypeLine(r)
  // A reply row without an actor is Baton's own note: the system has no
  // actor row, so no handle. A lapsed claim's note makes no row.
  const byBaton = r.source === 'reply' && !r.actor
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const href = checkHref(r) ?? '/'
  async function markRead() {
    setBusy(true)
    setError(undefined)
    try {
      for (const m of fyiMarkers([r])) await call(() => api.POST('/v1/read-markers', { body: { scope: 'fyi', workspace: m.workspace, seq: m.seq } }))
      invalidate(needsKeys.all)
      onChanged?.()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <li className={s.row} data-testid={testid} data-source={r.source} data-id={r.id} data-fresh={fresh ? '' : undefined}>
      <RowTile ws={r.workspace} />
      <div className={s.main}>
        <OverLine r={r} kind="check" />
        <Link className={s.title} to={href}>
          {r.ticket && <span className={s.key}>{r.ticket}</span>}
          <span className={s.txt}>{r.title ?? plainText(r.what, { cut: r.truncated })}</span>
        </Link>
        <Meta noLead>{[type.meta, ...(r.source === 'mention' || r.source === 'replied' ? [`${toldAs(r)} ${atDayClock(r.at, now)}`] : ['you filed it', `${byBaton ? 'a note' : 'a reply'} ${atDayClock(r.at, now)}`])]}</Meta>
        <span className={s.latest} data-testid="needs-reply-words">
          <Note size={14} className={s.latestIcon} />
          <span className={s.latestWho}>
            {byBaton
              ? 'Baton:'
              : r.taken_back
              ? 'This holds again:' // the words of whoever wrote them, not of who took the correction back
              : r.entry_type === 'summary'
              ? `${r.actor ?? 'Someone'} in the ${summaryFieldWord(r.section)}:`
              : r.entry_type === 'step'
                ? `${r.actor ?? 'Someone'} in ${r.step ? `“${r.step}”` : 'a step'}:`
                : `${r.actor ?? 'Someone'}’s ${typeWord(r.entry_type ?? 'note')}:`}
          </span>
          <span className={s.latestText}>{plainText(r.what, { cut: r.truncated })}</span>
        </span>
        {error !== undefined && <ProblemNotice error={error} />}
      </div>
      <div className={s.acts}>
        <ButtonLink size="sm" to={href} data-testid="needs-open">
          Open<span className="sr-only">: {r.ticket}</span>
        </ButtonLink>
        <Button size="sm" busy={busy} onClick={() => void markRead()} data-testid="needs-mark-read">
          Mark read<span className="sr-only">: {r.ticket}</span>
        </Button>
      </div>
    </li>
  )
}

/**
 * What a decision's answer or default chose, as a Check row's words:
 * "Took its default: B, Round per line", "impl-1 answered for you: A,
 * Keep the old coupon table for 30 days". Undefined for any other row.
 */
export function chosenWords(r: Pick<CheckRow, 'source' | 'option' | 'answer' | 'actor' | 'truncated'>): string | undefined {
  if (!r.option && !r.answer) return undefined
  const what = [r.option, r.answer].filter(Boolean).join(', ')
  switch (r.source) {
    case 'default_applied':
      return `Took its default: ${what}`
    case 'agent_answer':
    case 'answered_for_you':
    case 'delegation_resolved':
      return `${r.actor ?? 'Someone'} answered for you: ${what}`
    default:
      return undefined
  }
}

/** A Check or FYI row's kind, in words. */
function checkSource(r: CheckRow): string {
  switch (r.source) {
    case 'default_applied':
      return 'took its default'
    case 'delegation_resolved':
      return 'a delegation resolved'
    case 'agent_answer':
    case 'merged':
      return 'an agent you answer for'
    case 'answered_for_you':
      return 'answered for you'
    case 'grant_used':
      return 'a grant was used'
    case 'workspace_made':
      return 'you were made its admin'
    // A refused agent's row says why in its own words (refusedWords).
    // FYI: news about the viewer's own work (needs.html's FYI rows).
    case 'moot':
      return 'your decision is moot'
    case 'superseded':
      return 'your decision was superseded'
    case 'overridden':
      return 'your decision was overridden'
    case 'stood':
      return 'the answer stood'
    case 'item_dropped':
      return 'your item was dropped: the ticket closed'
    default:
      return ''
  }
}

